// Package authtest holds the behavioral contract every ports.AuthStore
// adapter must pass. Memory and DynamoDB adapters run the same suite.
package authtest

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

var now = time.Date(2026, 12, 22, 3, 30, 0, 0, time.UTC)

func user(id, username string) domain.User {
	return domain.User{ID: id, Username: username, PasswordHash: "$argon2id$v=19$m=64,t=1,p=1$c2FsdHNhbHRzYWx0c2FsdA$a2V5", Role: domain.RoleAdmin,
		Active: true, AuthVersion: 1, CreatedAt: now, UpdatedAt: now}
}

func session(digestChar string) domain.Session {
	return domain.Session{Digest: strings.Repeat(digestChar, 64), UserID: "usr_1", AuthVersion: 1, CSRFToken: "csrf-" + digestChar,
		CreatedAt: now, ExpiresAt: now.Add(8 * time.Hour)}
}

// Run executes the contract against fresh stores from newStore.
func Run(t *testing.T, newStore func(t *testing.T) ports.AuthStore) {
	t.Run("users", func(t *testing.T) { testUsers(t, newStore(t)) })
	t.Run("concurrent username reservation", func(t *testing.T) { testConcurrentReservation(t, newStore(t)) })
	t.Run("sessions", func(t *testing.T) { testSessions(t, newStore(t)) })
	t.Run("login windows", func(t *testing.T) { testLoginWindows(t, newStore(t)) })
	t.Run("audit", func(t *testing.T) {
		store := newStore(t)
		if err := store.AppendAuthAudit(context.Background(), domain.AuthAuditEvent{ID: "evt_1", Kind: domain.AuditAccountCreated,
			ActorID: "adminctl", SubjectID: "usr_1", OccurredAt: now}); err != nil {
			t.Fatal(err)
		}
	})
}

func testUsers(t *testing.T, store ports.AuthStore) {
	ctx := context.Background()
	operator := user("usr_2", "ward.op")
	operator.Role, operator.AssignedWardID = domain.RoleWardOperator, "GHMC-WARD-101"
	for _, u := range []domain.User{user("usr_1", "admin.one"), operator} {
		if err := store.CreateUser(ctx, u); err != nil {
			t.Fatalf("CreateUser(%s): %v", u.ID, err)
		}
	}
	if err := store.CreateUser(ctx, user("usr_9", "admin.one")); !errors.Is(err, ports.ErrUsernameTaken) {
		t.Fatalf("duplicate username error = %v", err)
	}
	if err := store.CreateUser(ctx, user("usr_1", "admin.other")); !errors.Is(err, ports.ErrAccountExists) {
		t.Fatalf("duplicate ID error = %v", err)
	}
	// A failed creation must not leave a reservation behind.
	if _, err := store.UserByUsername(ctx, "admin.other"); !errors.Is(err, ports.ErrAccountNotFound) {
		t.Fatalf("failed creation left a reservation: %v", err)
	}
	if err := store.CreateUser(ctx, user("usr_3", "Not.Normalized")); err == nil {
		t.Fatal("invalid user must be rejected")
	}
	got, err := store.UserByUsername(ctx, "ward.op")
	if err != nil || got != operator {
		t.Fatalf("UserByUsername = %+v, %v; want %+v", got, err, operator)
	}
	got, err = store.UserByID(ctx, "usr_1")
	if err != nil || got != user("usr_1", "admin.one") {
		t.Fatalf("UserByID = %+v, %v", got, err)
	}
	if _, err := store.UserByID(ctx, "usr_missing"); !errors.Is(err, ports.ErrAccountNotFound) {
		t.Fatalf("missing ID error = %v", err)
	}
	list, err := store.ListUsers(ctx, 10)
	if err != nil || len(list) != 2 || list[0].ID != "usr_1" || list[1].ID != "usr_2" {
		t.Fatalf("ListUsers = %+v, %v", list, err)
	}
	for _, listed := range list {
		if listed.PasswordHash != "" {
			t.Fatal("ListUsers must never return password hashes")
		}
	}
	if list[1].AssignedWardID != "GHMC-WARD-101" || list[1].Role != domain.RoleWardOperator || !list[1].Active {
		t.Fatalf("ListUsers lost safe fields: %+v", list[1])
	}
	if limited, err := store.ListUsers(ctx, 1); err != nil || len(limited) != 1 {
		t.Fatalf("bounded ListUsers = %+v, %v", limited, err)
	}
	if _, err := store.ListUsers(ctx, 0); !errors.Is(err, ports.ErrInvalidLimit) {
		t.Fatalf("unbounded ListUsers error = %v", err)
	}
}

func testConcurrentReservation(t *testing.T, store ports.AuthStore) {
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results <- store.CreateUser(context.Background(), user(fmt.Sprintf("usr_race_%d", i), "same.name"))
		}(i)
	}
	wg.Wait()
	close(results)
	created := 0
	for err := range results {
		switch {
		case err == nil:
			created++
		case errors.Is(err, ports.ErrUsernameTaken):
		default:
			t.Fatalf("unexpected race error: %v", err)
		}
	}
	if created != 1 {
		t.Fatalf("exactly one concurrent reservation must win, got %d", created)
	}
}

func testSessions(t *testing.T, store ports.AuthStore) {
	ctx := context.Background()
	s := session("a")
	if err := store.CreateSession(ctx, s); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateSession(ctx, s); !errors.Is(err, ports.ErrSessionExists) {
		t.Fatalf("duplicate session error = %v", err)
	}
	got, err := store.SessionByDigest(ctx, s.Digest)
	if err != nil || got.UserID != s.UserID || got.CSRFToken != s.CSRFToken || !got.ExpiresAt.Equal(s.ExpiresAt) ||
		!got.CreatedAt.Equal(s.CreatedAt) || got.AuthVersion != 1 || got.RevokedAt != nil {
		t.Fatalf("SessionByDigest = %+v, %v", got, err)
	}
	first := now.Add(time.Minute)
	if err := store.RevokeSession(ctx, s.Digest, first); err != nil {
		t.Fatal(err)
	}
	if err := store.RevokeSession(ctx, s.Digest, now.Add(time.Hour)); err != nil {
		t.Fatalf("second revocation must be a no-op: %v", err)
	}
	got, err = store.SessionByDigest(ctx, s.Digest)
	if err != nil || got.RevokedAt == nil || !got.RevokedAt.Equal(first) {
		t.Fatalf("revocation time must be the first one: %+v %v", got, err)
	}
	if err := store.RevokeSession(ctx, strings.Repeat("b", 64), now); err != nil {
		t.Fatalf("revoking a missing session must be a no-op: %v", err)
	}
	if _, err := store.SessionByDigest(ctx, strings.Repeat("b", 64)); !errors.Is(err, ports.ErrSessionNotFound) {
		t.Fatalf("missing session error = %v", err)
	}
	invalid := session("c")
	invalid.Digest = "short"
	if err := store.CreateSession(ctx, invalid); err == nil {
		t.Fatal("invalid session must be rejected")
	}
}

func testLoginWindows(t *testing.T, store ports.AuthStore) {
	ctx := context.Background()
	key := "account:" + strings.Repeat("f", 64)
	if window, err := store.LoginWindow(ctx, key, now); err != nil || window.Failures != 0 {
		t.Fatalf("empty window = %+v, %v", window, err)
	}
	for i := 1; i <= 3; i++ {
		window, err := store.RecordLoginFailure(ctx, key, now.Add(time.Duration(i)*time.Minute), 15*time.Minute)
		if err != nil || window.Failures != i || !window.EndsAt.Equal(now.Add(16*time.Minute)) {
			t.Fatalf("failure %d = %+v, %v", i, window, err)
		}
	}
	if window, err := store.LoginWindow(ctx, key, now.Add(10*time.Minute)); err != nil || window.Failures != 3 {
		t.Fatalf("active window = %+v, %v", window, err)
	}
	if window, err := store.LoginWindow(ctx, key, now.Add(16*time.Minute)); err != nil || window.Failures != 0 {
		t.Fatalf("expired window must read empty: %+v, %v", window, err)
	}
	window, err := store.RecordLoginFailure(ctx, key, now.Add(17*time.Minute), 15*time.Minute)
	if err != nil || window.Failures != 1 || !window.EndsAt.Equal(now.Add(32*time.Minute)) {
		t.Fatalf("expired window must restart: %+v, %v", window, err)
	}
	if err := store.ClearLoginFailures(ctx, key); err != nil {
		t.Fatal(err)
	}
	if err := store.ClearLoginFailures(ctx, key); err != nil {
		t.Fatalf("clearing twice must succeed: %v", err)
	}
	if window, err := store.LoginWindow(ctx, key, now.Add(17*time.Minute)); err != nil || window.Failures != 0 {
		t.Fatalf("cleared window = %+v, %v", window, err)
	}

	// Concurrent failures must all be counted.
	other := "client:" + strings.Repeat("e", 64)
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := store.RecordLoginFailure(ctx, other, now, 15*time.Minute); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if window, _ := store.LoginWindow(ctx, other, now); window.Failures != 10 {
		t.Fatalf("concurrent failures counted %d, want 10", window.Failures)
	}
}
