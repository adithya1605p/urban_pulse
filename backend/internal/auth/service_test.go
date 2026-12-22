package auth

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/adapter/memory"
	"github.com/adithya1605p/urban_pulse/internal/domain"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type fixture struct {
	store   *memory.AuthStore
	service *Service
	clock   *fakeClock
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	clock := &fakeClock{now: time.Date(2026, 12, 22, 3, 30, 0, 0, time.UTC)}
	store := memory.NewAuthStore()
	cfg := DefaultConfig()
	cfg.Params = testParams
	cfg.Now = clock.Now
	cfg.AccountFailureLimit = 3
	cfg.ClientFailureLimit = 5
	service, err := NewService(store, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return fixture{store: store, service: service, clock: clock}
}

func (f fixture) addUser(t *testing.T, id, username string, role domain.Role, ward string) domain.User {
	t.Helper()
	hash, err := HashPassword(testPassword, testParams)
	if err != nil {
		t.Fatal(err)
	}
	now := f.clock.Now()
	user := domain.User{ID: id, Username: username, PasswordHash: hash, Role: role, AssignedWardID: ward,
		Active: true, AuthVersion: 1, CreatedAt: now, UpdatedAt: now}
	if err := f.store.CreateUser(context.Background(), user); err != nil {
		t.Fatal(err)
	}
	return user
}

func TestLoginCreatesDigestKeyedSession(t *testing.T) {
	f := newFixture(t)
	f.addUser(t, "usr_1", "operator.one", domain.RoleWardOperator, "WARD-1")
	result, err := f.service.Login(context.Background(), LoginRequest{Username: " Operator.One ", Password: testPassword, ClientAddress: "10.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	if !WellFormedToken(result.Token) {
		t.Fatal("login must return an opaque token")
	}
	actor := result.Actor
	if actor.UserID != "usr_1" || actor.Role != domain.RoleWardOperator || actor.AssignedWardID != "WARD-1" ||
		actor.CSRFToken == "" || !actor.ExpiresAt.Equal(f.clock.Now().Add(8*time.Hour)) {
		t.Fatalf("unexpected actor %+v", actor)
	}
	stored, err := f.store.SessionByDigest(context.Background(), TokenDigest(result.Token))
	if err != nil {
		t.Fatalf("session must be stored by token digest: %v", err)
	}
	if stored.Digest == result.Token || stored.CSRFToken == result.Token {
		t.Fatal("the raw session token must never be stored")
	}
	events := f.store.AuditEvents()
	if len(events) != 1 || events[0].Kind != domain.AuditLoginSucceeded || events[0].SubjectID != "usr_1" {
		t.Fatalf("audit events = %+v", events)
	}
}

func TestLoginFailuresAreGeneric(t *testing.T) {
	f := newFixture(t)
	disabled := f.addUser(t, "usr_2", "disabled.user", domain.RoleAdmin, "")
	disabled.Active = false
	disabled.AuthVersion = 2
	if err := f.store.UpdateUser(context.Background(), disabled); err != nil {
		t.Fatal(err)
	}
	f.addUser(t, "usr_3", "admin.user", domain.RoleAdmin, "")
	cases := []LoginRequest{
		{Username: "missing.user", Password: testPassword},
		{Username: "admin.user", Password: "wrong password value"},
		{Username: "disabled.user", Password: testPassword},
		{Username: "x", Password: testPassword},
		{Username: "admin.user", Password: ""},
	}
	for _, request := range cases {
		_, err := f.service.Login(context.Background(), request)
		if !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("Login(%q) error = %v, want ErrInvalidCredentials", request.Username, err)
		}
	}
}

func TestLoginRateLimitPerAccount(t *testing.T) {
	f := newFixture(t)
	f.addUser(t, "usr_1", "admin.user", domain.RoleAdmin, "")
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if _, err := f.service.Login(ctx, LoginRequest{Username: "admin.user", Password: "wrong password value"}); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	_, err := f.service.Login(ctx, LoginRequest{Username: "ADMIN.user", Password: testPassword})
	var limited *RateLimitError
	if !errors.As(err, &limited) {
		t.Fatalf("correct password while locked must still be rate limited, got %v", err)
	}
	if limited.RetryAfterSeconds() != 900 {
		t.Fatalf("retry after = %d, want 900", limited.RetryAfterSeconds())
	}
	f.clock.Advance(5 * time.Minute)
	if _, err := f.service.Login(ctx, LoginRequest{Username: "admin.user", Password: testPassword}); !errors.As(err, &limited) || limited.RetryAfterSeconds() != 600 {
		t.Fatalf("retry after should shrink to 600, got %v", err)
	}
	f.clock.Advance(10 * time.Minute)
	if _, err := f.service.Login(ctx, LoginRequest{Username: "admin.user", Password: testPassword}); err != nil {
		t.Fatalf("login after window must succeed: %v", err)
	}
}

func TestLoginSuccessClearsAccountFailures(t *testing.T) {
	f := newFixture(t)
	f.addUser(t, "usr_1", "admin.user", domain.RoleAdmin, "")
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		_, _ = f.service.Login(ctx, LoginRequest{Username: "admin.user", Password: "wrong password value"})
	}
	if _, err := f.service.Login(ctx, LoginRequest{Username: "admin.user", Password: testPassword}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		_, _ = f.service.Login(ctx, LoginRequest{Username: "admin.user", Password: "wrong password value"})
	}
	if _, err := f.service.Login(ctx, LoginRequest{Username: "admin.user", Password: testPassword}); err != nil {
		t.Fatalf("failures before a success must not count afterwards: %v", err)
	}
}

func TestLoginRateLimitPerClient(t *testing.T) {
	f := newFixture(t)
	f.addUser(t, "usr_1", "admin.user", domain.RoleAdmin, "")
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		name := "spray" + strings.Repeat("x", i)
		_, _ = f.service.Login(ctx, LoginRequest{Username: name, Password: "wrong password value", ClientAddress: "192.0.2.9"})
	}
	var limited *RateLimitError
	if _, err := f.service.Login(ctx, LoginRequest{Username: "admin.user", Password: testPassword, ClientAddress: "192.0.2.9"}); !errors.As(err, &limited) {
		t.Fatalf("client over its limit must be rate limited, got %v", err)
	}
	if _, err := f.service.Login(ctx, LoginRequest{Username: "admin.user", Password: testPassword, ClientAddress: "192.0.2.10"}); err != nil {
		t.Fatalf("another client must not be affected: %v", err)
	}
}

func TestAuthenticateLifecycle(t *testing.T) {
	f := newFixture(t)
	user := f.addUser(t, "usr_1", "operator.one", domain.RoleWardOperator, "WARD-1")
	ctx := context.Background()
	login, err := f.service.Login(ctx, LoginRequest{Username: "operator.one", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := f.service.Authenticate(ctx, login.Token)
	if err != nil || actor.UserID != user.ID || actor.CSRFToken != login.Actor.CSRFToken {
		t.Fatalf("authenticate: %+v %v", actor, err)
	}
	for _, token := range []string{"", "not-a-token", strings.Repeat("A", 43)} {
		if _, err := f.service.Authenticate(ctx, token); !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("Authenticate(%q) = %v", token, err)
		}
	}

	// A ward change bumps authVersion and ends existing sessions at once.
	user.AssignedWardID = "WARD-2"
	user.AuthVersion = 2
	if err := f.store.UpdateUser(ctx, user); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Authenticate(ctx, login.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("stale authVersion must be rejected, got %v", err)
	}

	second, err := f.service.Login(ctx, LoginRequest{Username: "operator.one", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	f.clock.Advance(8*time.Hour - time.Second)
	if _, err := f.service.Authenticate(ctx, second.Token); err != nil {
		t.Fatalf("session should be valid just before expiry: %v", err)
	}
	f.clock.Advance(time.Second)
	if _, err := f.service.Authenticate(ctx, second.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("expired session must be rejected even before TTL deletion, got %v", err)
	}
}

func TestDisabledAccountEndsSession(t *testing.T) {
	f := newFixture(t)
	user := f.addUser(t, "usr_1", "admin.user", domain.RoleAdmin, "")
	ctx := context.Background()
	login, err := f.service.Login(ctx, LoginRequest{Username: "admin.user", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	user.Active = false
	if err := f.store.UpdateUser(ctx, user); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Authenticate(ctx, login.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("disabled account session must be rejected, got %v", err)
	}
}

func TestLogoutAndRotation(t *testing.T) {
	f := newFixture(t)
	f.addUser(t, "usr_1", "admin.user", domain.RoleAdmin, "")
	ctx := context.Background()
	first, err := f.service.Login(ctx, LoginRequest{Username: "admin.user", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.service.Login(ctx, LoginRequest{Username: "admin.user", Password: testPassword, PreviousToken: first.Token})
	if err != nil {
		t.Fatal(err)
	}
	if second.Token == first.Token || second.Actor.CSRFToken == first.Actor.CSRFToken {
		t.Fatal("login must rotate the session and CSRF token")
	}
	if _, err := f.service.Authenticate(ctx, first.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("previous session must be revoked on login, got %v", err)
	}
	actor, err := f.service.Authenticate(ctx, second.Token)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.Logout(ctx, actor); err != nil {
		t.Fatal(err)
	}
	if err := f.service.Logout(ctx, actor); err != nil {
		t.Fatalf("logout must be idempotent: %v", err)
	}
	if _, err := f.service.Authenticate(ctx, second.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("logged-out session must be rejected, got %v", err)
	}
}

func TestValidCSRF(t *testing.T) {
	actor := Actor{CSRFToken: "token-value"}
	if !ValidCSRF(actor, "token-value") || ValidCSRF(actor, "") || ValidCSRF(actor, "token-valuf") || ValidCSRF(Actor{}, "") {
		t.Fatal("CSRF validation mismatch")
	}
}

func TestNewServiceRejectsUnsafeConfig(t *testing.T) {
	cfg := DefaultConfig()
	cfg.SessionTTL = 48 * time.Hour
	if _, err := NewService(memory.NewAuthStore(), cfg); err == nil {
		t.Fatal("sessions longer than a day must be rejected")
	}
	cfg = DefaultConfig()
	cfg.Params.MemoryKiB = 1 << 30
	if _, err := NewService(memory.NewAuthStore(), cfg); err == nil {
		t.Fatal("unbounded Argon2 memory must be rejected")
	}
}
