package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

var (
	// ErrInvalidCredentials is the only login failure a caller may reveal.
	// It does not say whether the account exists or is disabled.
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUnauthenticated    = errors.New("unauthenticated")
	ErrUnavailable        = errors.New("auth dependency unavailable")
)

// RateLimitError tells the caller when another login attempt is allowed.
type RateLimitError struct{ RetryAfter time.Duration }

func (e *RateLimitError) Error() string { return "too many login attempts" }

// RetryAfterSeconds rounds up so clients never retry early.
func (e *RateLimitError) RetryAfterSeconds() int {
	seconds := int(math.Ceil(e.RetryAfter.Seconds()))
	if seconds < 1 {
		return 1
	}
	return seconds
}

type Config struct {
	// SessionTTL is the absolute session lifetime (proposal: 8 hours).
	SessionTTL time.Duration
	// AccountFailureLimit and ClientFailureLimit cap failed attempts per
	// account and per client address within FailureWindow.
	AccountFailureLimit int
	ClientFailureLimit  int
	FailureWindow       time.Duration
	// MaxConcurrentHashes bounds Argon2id memory: each verification uses
	// about 19 MiB with the default parameters.
	MaxConcurrentHashes int
	Params              Argon2Params
	Now                 func() time.Time
}

func DefaultConfig() Config {
	return Config{
		SessionTTL:          8 * time.Hour,
		AccountFailureLimit: 10,
		ClientFailureLimit:  50,
		FailureWindow:       15 * time.Minute,
		MaxConcurrentHashes: 2,
		Params:              DefaultArgon2Params,
		Now:                 time.Now,
	}
}

type Service struct {
	store     ports.AuthStore
	cfg       Config
	dummyHash string
	hashSlots chan struct{}
}

func NewService(store ports.AuthStore, cfg Config) (*Service, error) {
	if store == nil || cfg.Now == nil || cfg.SessionTTL <= 0 || cfg.SessionTTL > 24*time.Hour ||
		cfg.AccountFailureLimit < 1 || cfg.ClientFailureLimit < 1 || cfg.FailureWindow <= 0 ||
		cfg.MaxConcurrentHashes < 1 {
		return nil, errors.New("invalid auth service configuration")
	}
	if err := cfg.Params.validate(); err != nil {
		return nil, err
	}
	// Unknown usernames are verified against this hash so the response time
	// does not reveal whether an account exists.
	filler, err := NewToken()
	if err != nil {
		return nil, err
	}
	dummy, err := HashPassword(filler, cfg.Params)
	if err != nil {
		return nil, err
	}
	return &Service{store: store, cfg: cfg, dummyHash: dummy, hashSlots: make(chan struct{}, cfg.MaxConcurrentHashes)}, nil
}

// Actor is the authenticated caller attached to a private request. It never
// carries the password hash or the session token.
type Actor struct {
	UserID         string
	Username       string
	Role           domain.Role
	AssignedWardID string
	AuthVersion    int64
	SessionDigest  string
	CSRFToken      string
	ExpiresAt      time.Time
}

type LoginRequest struct {
	Username string
	Password string
	// ClientAddress is the caller address as resolved by trusted transport;
	// empty disables the per-client limit.
	ClientAddress string
	// PreviousToken, when present, is revoked after a successful login so
	// sessions rotate.
	PreviousToken string
}

type LoginResult struct {
	Actor Actor
	Token string
}

func (s *Service) Login(ctx context.Context, request LoginRequest) (LoginResult, error) {
	now := s.cfg.Now().UTC()
	username, usernameErr := domain.NormalizeUsername(request.Username)
	accountKey := rateKey("account", strings.ToLower(strings.TrimSpace(request.Username)))
	if usernameErr == nil {
		accountKey = rateKey("account", username)
	}
	keys := []limitedKey{{accountKey, s.cfg.AccountFailureLimit}}
	if request.ClientAddress != "" {
		keys = append(keys, limitedKey{rateKey("client", request.ClientAddress), s.cfg.ClientFailureLimit})
	}
	if err := s.checkRate(ctx, keys, now); err != nil {
		return LoginResult{}, err
	}

	if err := s.acquireHashSlot(ctx); err != nil {
		return LoginResult{}, err
	}
	user, verifyErr := s.verify(ctx, username, usernameErr, request.Password)
	<-s.hashSlots
	if verifyErr != nil {
		if !errors.Is(verifyErr, ErrInvalidCredentials) {
			return LoginResult{}, verifyErr
		}
		for _, key := range keys {
			if _, err := s.store.RecordLoginFailure(ctx, key.key, now, s.cfg.FailureWindow); err != nil {
				return LoginResult{}, unavailable(err)
			}
		}
		return LoginResult{}, ErrInvalidCredentials
	}
	if err := s.store.ClearLoginFailures(ctx, accountKey); err != nil {
		return LoginResult{}, unavailable(err)
	}

	token, err := NewToken()
	if err != nil {
		return LoginResult{}, err
	}
	csrf, err := NewToken()
	if err != nil {
		return LoginResult{}, err
	}
	session := domain.Session{
		Digest: TokenDigest(token), UserID: user.ID, AuthVersion: user.AuthVersion, CSRFToken: csrf,
		CreatedAt: now, ExpiresAt: now.Add(s.cfg.SessionTTL),
	}
	if err := s.store.CreateSession(ctx, session); err != nil {
		return LoginResult{}, unavailable(err)
	}
	if WellFormedToken(request.PreviousToken) {
		if err := s.store.RevokeSession(ctx, TokenDigest(request.PreviousToken), now); err != nil {
			return LoginResult{}, unavailable(err)
		}
	}
	s.audit(ctx, domain.AuditLoginSucceeded, user.ID, user.ID, now)
	return LoginResult{Actor: actorFor(user, session), Token: token}, nil
}

// verify always performs exactly one Argon2id verification.
func (s *Service) verify(ctx context.Context, username string, usernameErr error, password string) (domain.User, error) {
	if usernameErr != nil {
		_ = VerifyPassword(password, s.dummyHash)
		return domain.User{}, ErrInvalidCredentials
	}
	user, err := s.store.UserByUsername(ctx, username)
	if errors.Is(err, ports.ErrAccountNotFound) {
		_ = VerifyPassword(password, s.dummyHash)
		return domain.User{}, ErrInvalidCredentials
	}
	if err != nil {
		return domain.User{}, unavailable(err)
	}
	if err := VerifyPassword(password, user.PasswordHash); err != nil {
		if errors.Is(err, ErrPasswordMismatch) {
			return domain.User{}, ErrInvalidCredentials
		}
		// A corrupt stored hash is an operational fault, but the caller still
		// sees only the generic failure.
		return domain.User{}, ErrInvalidCredentials
	}
	if !user.Active || user.Validate() != nil {
		return domain.User{}, ErrInvalidCredentials
	}
	return user, nil
}

// Authenticate resolves a session cookie to the current actor. The live
// account record is re-read every time so disabling an account or changing
// its role or ward (which bumps authVersion) ends sessions immediately.
func (s *Service) Authenticate(ctx context.Context, token string) (Actor, error) {
	if !WellFormedToken(token) {
		return Actor{}, ErrUnauthenticated
	}
	now := s.cfg.Now().UTC()
	session, err := s.store.SessionByDigest(ctx, TokenDigest(token))
	if errors.Is(err, ports.ErrSessionNotFound) {
		return Actor{}, ErrUnauthenticated
	}
	if err != nil {
		return Actor{}, unavailable(err)
	}
	if !session.ActiveAt(now) {
		return Actor{}, ErrUnauthenticated
	}
	user, err := s.store.UserByID(ctx, session.UserID)
	if errors.Is(err, ports.ErrAccountNotFound) {
		return Actor{}, ErrUnauthenticated
	}
	if err != nil {
		return Actor{}, unavailable(err)
	}
	if !user.Active || user.AuthVersion != session.AuthVersion || user.Validate() != nil {
		return Actor{}, ErrUnauthenticated
	}
	return actorFor(user, session), nil
}

// Logout revokes the actor's session. It is idempotent.
func (s *Service) Logout(ctx context.Context, actor Actor) error {
	now := s.cfg.Now().UTC()
	if err := s.store.RevokeSession(ctx, actor.SessionDigest, now); err != nil {
		return unavailable(err)
	}
	s.audit(ctx, domain.AuditLogout, actor.UserID, actor.UserID, now)
	return nil
}

// ValidCSRF checks the X-CSRF-Token value against the session's token.
func ValidCSRF(actor Actor, presented string) bool {
	return actor.CSRFToken != "" && EqualTokens(actor.CSRFToken, presented)
}

type limitedKey struct {
	key   string
	limit int
}

func (s *Service) checkRate(ctx context.Context, keys []limitedKey, now time.Time) error {
	var longest time.Duration
	for _, key := range keys {
		window, err := s.store.LoginWindow(ctx, key.key, now)
		if err != nil {
			return unavailable(err)
		}
		if window.Failures >= key.limit {
			if wait := window.EndsAt.Sub(now); wait > longest {
				longest = wait
			}
		}
	}
	if longest > 0 {
		return &RateLimitError{RetryAfter: longest}
	}
	return nil
}

func (s *Service) acquireHashSlot(ctx context.Context) error {
	select {
	case s.hashSlots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// audit is best effort for session events; a lost login audit must not lock
// users out. Account changes audit synchronously in the accounts package.
func (s *Service) audit(ctx context.Context, kind domain.AuthAuditKind, actorID, subjectID string, at time.Time) {
	id, err := NewEventID()
	if err != nil {
		return
	}
	_ = s.store.AppendAuthAudit(ctx, domain.AuthAuditEvent{ID: id, Kind: kind, ActorID: actorID, SubjectID: subjectID, OccurredAt: at})
}

// NewEventID returns an opaque random identifier for audit records.
func NewEventID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate event ID: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

// rateKey hashes the account name or address so counters never store them
// in clear.
func rateKey(kind, value string) string {
	sum := sha256.Sum256([]byte(kind + "\x00" + value))
	return kind + ":" + hex.EncodeToString(sum[:])
}

func actorFor(user domain.User, session domain.Session) Actor {
	return Actor{
		UserID: user.ID, Username: user.Username, Role: user.Role, AssignedWardID: user.AssignedWardID,
		AuthVersion: user.AuthVersion, SessionDigest: session.Digest, CSRFToken: session.CSRFToken,
		ExpiresAt: session.ExpiresAt,
	}
}

func unavailable(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return fmt.Errorf("%w: %v", ErrUnavailable, err)
}
