package memory

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/adapter/authtest"
	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

var authNow = time.Date(2026, 12, 22, 3, 30, 0, 0, time.UTC)

func testUser(id, username string) domain.User {
	return domain.User{ID: id, Username: username, PasswordHash: "$argon2id$placeholder", Role: domain.RoleAdmin,
		Active: true, AuthVersion: 1, CreatedAt: authNow, UpdatedAt: authNow}
}

func TestAuthStoreUsersAreUniqueByIDAndUsername(t *testing.T) {
	store := NewAuthStore()
	ctx := context.Background()
	if err := store.CreateUser(ctx, testUser("usr_1", "admin.one")); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateUser(ctx, testUser("usr_2", "admin.one")); !errors.Is(err, ports.ErrUsernameTaken) {
		t.Fatalf("duplicate username error = %v", err)
	}
	if err := store.CreateUser(ctx, testUser("usr_1", "admin.two")); !errors.Is(err, ports.ErrAccountExists) {
		t.Fatalf("duplicate ID error = %v", err)
	}
	if err := store.CreateUser(ctx, testUser("usr_3", "Admin.Three")); !errors.Is(err, domain.ErrInvalidUsername) {
		t.Fatalf("unnormalized username must be rejected, got %v", err)
	}
	if _, err := store.UserByUsername(ctx, "admin.two"); !errors.Is(err, ports.ErrAccountNotFound) {
		t.Fatalf("missing username error = %v", err)
	}
	user, err := store.UserByID(ctx, "usr_1")
	if err != nil || user.Username != "admin.one" {
		t.Fatalf("UserByID = %+v, %v", user, err)
	}
	renamed := user
	renamed.Username = "admin.renamed"
	if err := store.UpdateUser(ctx, renamed); err == nil {
		t.Fatal("username must be immutable through UpdateUser")
	}
}

func TestAuthStoreSessions(t *testing.T) {
	store := NewAuthStore()
	ctx := context.Background()
	session := domain.Session{Digest: strings.Repeat("a", 64), UserID: "usr_1", AuthVersion: 1, CSRFToken: "csrf",
		CreatedAt: authNow, ExpiresAt: authNow.Add(time.Hour)}
	if err := store.CreateSession(ctx, session); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateSession(ctx, session); !errors.Is(err, ports.ErrSessionExists) {
		t.Fatalf("duplicate session error = %v", err)
	}
	if err := store.RevokeSession(ctx, session.Digest, authNow.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := store.RevokeSession(ctx, session.Digest, authNow.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	stored, err := store.SessionByDigest(ctx, session.Digest)
	if err != nil || stored.RevokedAt == nil || !stored.RevokedAt.Equal(authNow.Add(time.Minute)) {
		t.Fatalf("first revocation time must be kept: %+v %v", stored, err)
	}
	if err := store.RevokeSession(ctx, strings.Repeat("b", 64), authNow); err != nil {
		t.Fatalf("revoking a missing session must be a no-op: %v", err)
	}
	if _, err := store.SessionByDigest(ctx, strings.Repeat("b", 64)); !errors.Is(err, ports.ErrSessionNotFound) {
		t.Fatalf("missing session error = %v", err)
	}
	bad := session
	bad.Digest = "short"
	if err := store.CreateSession(ctx, bad); !errors.Is(err, domain.ErrInvalidSession) {
		t.Fatalf("invalid session error = %v", err)
	}
}

func TestAuthStoreLoginWindows(t *testing.T) {
	store := NewAuthStore()
	ctx := context.Background()
	for i := 1; i <= 3; i++ {
		window, err := store.RecordLoginFailure(ctx, "account:k", authNow.Add(time.Duration(i)*time.Minute), 15*time.Minute)
		if err != nil || window.Failures != i || !window.EndsAt.Equal(authNow.Add(16*time.Minute)) {
			t.Fatalf("failure %d window = %+v, %v", i, window, err)
		}
	}
	if window, _ := store.LoginWindow(ctx, "account:k", authNow.Add(16*time.Minute)); window.Failures != 0 {
		t.Fatalf("expired window must read as empty, got %+v", window)
	}
	window, _ := store.RecordLoginFailure(ctx, "account:k", authNow.Add(17*time.Minute), 15*time.Minute)
	if window.Failures != 1 {
		t.Fatalf("expired window must restart, got %+v", window)
	}
	if err := store.ClearLoginFailures(ctx, "account:k"); err != nil {
		t.Fatal(err)
	}
	if window, _ := store.LoginWindow(ctx, "account:k", authNow.Add(17*time.Minute)); window.Failures != 0 {
		t.Fatalf("cleared window = %+v", window)
	}
}

func TestAuthStoreContract(t *testing.T) {
	authtest.Run(t, func(*testing.T) ports.AuthStore { return NewAuthStore() })
}
