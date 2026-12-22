package domain

import (
	"errors"
	"strings"
	"time"
)

// Role is a backend account role. Visitors have no session and no role.
type Role string

const (
	RoleWardOperator Role = "WARD_OPERATOR"
	RoleAdmin        Role = "ADMIN"
)

var (
	ErrInvalidRole       = errors.New("invalid account role")
	ErrInvalidWardScope  = errors.New("invalid ward scope for role")
	ErrInvalidUsername   = errors.New("invalid username")
	ErrInvalidUserRecord = errors.New("invalid user record")
	ErrInvalidSession    = errors.New("invalid session record")
)

const (
	MinUsernameLength = 3
	MaxUsernameLength = 64
)

// ValidateRoleScope enforces the account scope invariant: a WARD_OPERATOR
// always carries one verified ward and an ADMIN carries none. Whether the
// ward is verified is checked against the approved catalog by the caller.
func ValidateRoleScope(role Role, assignedWardID string) error {
	switch role {
	case RoleWardOperator:
		if strings.TrimSpace(assignedWardID) == "" || assignedWardID != strings.TrimSpace(assignedWardID) {
			return ErrInvalidWardScope
		}
		if strings.HasPrefix(assignedWardID, "DEMO-WARD-") {
			// Virtual demo wards are never assigned to a real operator.
			return ErrInvalidWardScope
		}
	case RoleAdmin:
		if assignedWardID != "" {
			return ErrInvalidWardScope
		}
	default:
		return ErrInvalidRole
	}
	return nil
}

// NormalizeUsername applies the documented username policy: surrounding
// space is removed, ASCII letters are lowercased, and only a-z, 0-9, '.',
// '_' and '-' are accepted, 3-64 characters, starting with a letter or digit.
// Non-ASCII input is rejected instead of folded so look-alike names cannot
// collide or impersonate each other.
func NormalizeUsername(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if len(value) < MinUsernameLength || len(value) > MaxUsernameLength {
		return "", ErrInvalidUsername
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		case (c == '.' || c == '_' || c == '-') && i > 0:
		default:
			return "", ErrInvalidUsername
		}
	}
	return value, nil
}

// User is the private account record. PasswordHash is an encoded Argon2id
// string and must never leave the auth boundary.
type User struct {
	ID             string
	Username       string
	PasswordHash   string
	Role           Role
	AssignedWardID string
	Active         bool
	AuthVersion    int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (u User) Validate() error {
	if strings.TrimSpace(u.ID) == "" || u.PasswordHash == "" || u.AuthVersion < 1 ||
		u.CreatedAt.IsZero() || u.UpdatedAt.Before(u.CreatedAt) {
		return ErrInvalidUserRecord
	}
	normalized, err := NormalizeUsername(u.Username)
	if err != nil || normalized != u.Username {
		return ErrInvalidUsername
	}
	return ValidateRoleScope(u.Role, u.AssignedWardID)
}

// Session is the server-side session record keyed by the SHA-256 digest of
// the opaque cookie token. The token itself is never stored.
type Session struct {
	Digest      string
	UserID      string
	AuthVersion int64
	CSRFToken   string
	CreatedAt   time.Time
	ExpiresAt   time.Time
	RevokedAt   *time.Time
}

func (s Session) Validate() error {
	if len(s.Digest) != 64 || strings.ToLower(s.Digest) != s.Digest || s.UserID == "" ||
		s.AuthVersion < 1 || s.CSRFToken == "" || s.CreatedAt.IsZero() || !s.ExpiresAt.After(s.CreatedAt) {
		return ErrInvalidSession
	}
	return nil
}

// ActiveAt reports whether the session is usable at now. Storage TTL deletion
// is delayed, so expiry is always enforced here as well.
func (s Session) ActiveAt(now time.Time) bool {
	return s.RevokedAt == nil && now.Before(s.ExpiresAt)
}

// AuthAuditKind names restricted account audit events.
type AuthAuditKind string

const (
	AuditAccountCreated AuthAuditKind = "ACCOUNT_CREATED"
	AuditLoginSucceeded AuthAuditKind = "LOGIN_SUCCEEDED"
	AuditLogout         AuthAuditKind = "LOGOUT"
)

// AuthAuditEvent never carries passwords, tokens, digests or contact details.
type AuthAuditEvent struct {
	ID         string
	Kind       AuthAuditKind
	ActorID    string
	SubjectID  string
	OccurredAt time.Time
}
