package memory

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

// AuthStore is the process-local auth adapter for tests and APP_ENV=local.
// It is never a production fallback: sessions and accounts vanish on restart.
type AuthStore struct {
	mu          sync.Mutex
	users       map[string]domain.User
	usernames   map[string]string
	sessions    map[string]domain.Session
	loginWindow map[string]ports.LoginWindow
	audit       []domain.AuthAuditEvent
}

var _ ports.AuthStore = (*AuthStore)(nil)

func NewAuthStore() *AuthStore {
	return &AuthStore{
		users:       make(map[string]domain.User),
		usernames:   make(map[string]string),
		sessions:    make(map[string]domain.Session),
		loginWindow: make(map[string]ports.LoginWindow),
	}
}

func (s *AuthStore) CreateUser(ctx context.Context, user domain.User) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := user.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[user.ID]; ok {
		return ports.ErrAccountExists
	}
	if _, ok := s.usernames[user.Username]; ok {
		return ports.ErrUsernameTaken
	}
	s.users[user.ID] = user
	s.usernames[user.Username] = user.ID
	return nil
}

func (s *AuthStore) UserByID(ctx context.Context, id string) (domain.User, error) {
	if err := ctx.Err(); err != nil {
		return domain.User{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.users[id]
	if !ok {
		return domain.User{}, ports.ErrAccountNotFound
	}
	return user, nil
}

func (s *AuthStore) UserByUsername(ctx context.Context, normalized string) (domain.User, error) {
	if err := ctx.Err(); err != nil {
		return domain.User{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.usernames[normalized]
	if !ok {
		return domain.User{}, ports.ErrAccountNotFound
	}
	return s.users[id], nil
}

func (s *AuthStore) ListUsers(ctx context.Context, limit int) ([]domain.User, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit < 1 || limit > 1000 {
		return nil, ports.ErrInvalidLimit
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	users := s.sortedUsers()
	if len(users) > limit {
		users = users[:limit]
	}
	for i := range users {
		users[i].PasswordHash = ""
	}
	return users, nil
}

// ExportUsers returns every stored user including hashes, for persisting
// the local accounts file. It is not part of the auth port.
func (s *AuthStore) ExportUsers() []domain.User {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sortedUsers()
}

func (s *AuthStore) sortedUsers() []domain.User {
	users := make([]domain.User, 0, len(s.users))
	for _, user := range s.users {
		users = append(users, user)
	}
	sort.Slice(users, func(i, j int) bool { return users[i].ID < users[j].ID })
	return users
}

// UpdateUser replaces a stored profile. It exists for local tooling and tests
// that exercise authVersion changes; usernames are immutable here.
func (s *AuthStore) UpdateUser(ctx context.Context, user domain.User) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := user.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.users[user.ID]
	if !ok {
		return ports.ErrAccountNotFound
	}
	if current.Username != user.Username {
		return domain.ErrInvalidUserRecord
	}
	s.users[user.ID] = user
	return nil
}

func (s *AuthStore) CreateSession(ctx context.Context, session domain.Session) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := session.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sessions[session.Digest]; ok {
		return ports.ErrSessionExists
	}
	s.sessions[session.Digest] = session
	return nil
}

func (s *AuthStore) SessionByDigest(ctx context.Context, digest string) (domain.Session, error) {
	if err := ctx.Err(); err != nil {
		return domain.Session{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[digest]
	if !ok {
		return domain.Session{}, ports.ErrSessionNotFound
	}
	return session, nil
}

func (s *AuthStore) RevokeSession(ctx context.Context, digest string, at time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[digest]
	if !ok || session.RevokedAt != nil {
		return nil
	}
	revokedAt := at.UTC()
	session.RevokedAt = &revokedAt
	s.sessions[digest] = session
	return nil
}

func (s *AuthStore) LoginWindow(ctx context.Context, key string, now time.Time) (ports.LoginWindow, error) {
	if err := ctx.Err(); err != nil {
		return ports.LoginWindow{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	window, ok := s.loginWindow[key]
	if !ok || !now.Before(window.EndsAt) {
		return ports.LoginWindow{}, nil
	}
	return window, nil
}

func (s *AuthStore) RecordLoginFailure(ctx context.Context, key string, now time.Time, length time.Duration) (ports.LoginWindow, error) {
	if err := ctx.Err(); err != nil {
		return ports.LoginWindow{}, err
	}
	if length <= 0 {
		return ports.LoginWindow{}, ports.ErrInvalidLimit
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	window, ok := s.loginWindow[key]
	if !ok || !now.Before(window.EndsAt) {
		window = ports.LoginWindow{EndsAt: now.Add(length)}
	}
	window.Failures++
	s.loginWindow[key] = window
	return window, nil
}

func (s *AuthStore) ClearLoginFailures(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.loginWindow, key)
	return nil
}

func (s *AuthStore) AppendAuthAudit(ctx context.Context, event domain.AuthAuditEvent) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.audit = append(s.audit, event)
	return nil
}

// AuditEvents returns a copy of recorded audit events for tests.
func (s *AuthStore) AuditEvents() []domain.AuthAuditEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]domain.AuthAuditEvent(nil), s.audit...)
}
