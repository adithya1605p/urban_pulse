package ports

import (
	"context"
	"errors"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

var (
	ErrAccountNotFound = errors.New("account not found")
	ErrUsernameTaken   = errors.New("username already reserved")
	ErrAccountExists   = errors.New("account already exists")
	ErrSessionNotFound = errors.New("session not found")
	ErrSessionExists   = errors.New("session already exists")
)

// LoginWindow is the state of one bounded login-failure counter.
type LoginWindow struct {
	Failures int
	EndsAt   time.Time
}

// AuthStore is the durable auth port. The DynamoDB adapter maps it to the
// auth table keys USER#id/PROFILE, USERNAME#name/RESERVATION, USERS/id,
// SESSION#digest/META, LOGINRATE#key/bucket and AUTH_AUDIT#YYYYMM. Reads of
// users and sessions must be strongly consistent. The processor never uses
// this port.
type AuthStore interface {
	// CreateUser reserves the normalized username and writes the profile in
	// one conditional transaction.
	CreateUser(ctx context.Context, user domain.User) error
	UserByID(ctx context.Context, id string) (domain.User, error)
	UserByUsername(ctx context.Context, normalized string) (domain.User, error)
	// ListUsers returns at most limit users ordered by ID, read from the
	// safe USERS pointers. PasswordHash is always empty in the result.
	ListUsers(ctx context.Context, limit int) ([]domain.User, error)

	// CreateSession writes a session only if its digest is absent.
	CreateSession(ctx context.Context, session domain.Session) error
	SessionByDigest(ctx context.Context, digest string) (domain.Session, error)
	// RevokeSession is idempotent; revoking a missing session is not an error.
	RevokeSession(ctx context.Context, digest string, at time.Time) error

	// LoginWindow returns the current failure window for a hashed key. An
	// expired or missing window has zero failures.
	LoginWindow(ctx context.Context, key string, now time.Time) (LoginWindow, error)
	// RecordLoginFailure increments the window, starting a new one of the
	// given length when the current one is missing or expired.
	RecordLoginFailure(ctx context.Context, key string, now time.Time, window time.Duration) (LoginWindow, error)
	ClearLoginFailures(ctx context.Context, key string) error

	AppendAuthAudit(ctx context.Context, event domain.AuthAuditEvent) error
}
