package accounts

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/adapter/memory"
	"github.com/adithya1605p/urban_pulse/internal/auth"
	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

var testParams = auth.Argon2Params{MemoryKiB: 64, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32}

const password = "correct horse battery staple"

func newService(t *testing.T, store *memory.AuthStore) *Service {
	t.Helper()
	verified := func(ward string) bool { return ward == "GHMC-WARD-101" }
	now := func() time.Time { return time.Date(2026, 12, 22, 3, 30, 0, 0, time.UTC) }
	service, err := NewService(store, verified, testParams, now)
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func TestCreateAccount(t *testing.T) {
	store := memory.NewAuthStore()
	service := newService(t, store)
	ctx := context.Background()
	summary, err := service.Create(ctx, CreateRequest{Username: " Ward.Op ", Password: password,
		Role: domain.RoleWardOperator, AssignedWardID: "GHMC-WARD-101", ActorID: "adminctl"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(summary.ID, "usr_") || summary.Username != "ward.op" || !summary.Active {
		t.Fatalf("unexpected summary %+v", summary)
	}
	user, err := store.UserByUsername(ctx, "ward.op")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(user.PasswordHash, password) || auth.VerifyPassword(password, user.PasswordHash) != nil {
		t.Fatal("stored hash must verify and not contain the password")
	}
	events := store.AuditEvents()
	if len(events) != 1 || events[0].Kind != domain.AuditAccountCreated || events[0].ActorID != "adminctl" || events[0].SubjectID != summary.ID {
		t.Fatalf("audit = %+v", events)
	}

	if _, err := service.Create(ctx, CreateRequest{Username: "WARD.OP", Password: password, Role: domain.RoleAdmin, ActorID: "adminctl"}); !errors.Is(err, ports.ErrUsernameTaken) {
		t.Fatalf("duplicate normalized username error = %v", err)
	}
}

func TestCreateAccountRejectsUnsafeInput(t *testing.T) {
	service := newService(t, memory.NewAuthStore())
	cases := map[string]struct {
		request CreateRequest
		want    error
	}{
		"unverified ward":  {CreateRequest{Username: "op.two", Password: password, Role: domain.RoleWardOperator, AssignedWardID: "GHMC-WARD-999", ActorID: "a"}, ErrWardNotVerified},
		"demo ward":        {CreateRequest{Username: "op.two", Password: password, Role: domain.RoleWardOperator, AssignedWardID: "DEMO-WARD-1", ActorID: "a"}, domain.ErrInvalidWardScope},
		"operator no ward": {CreateRequest{Username: "op.two", Password: password, Role: domain.RoleWardOperator, ActorID: "a"}, domain.ErrInvalidWardScope},
		"admin with ward":  {CreateRequest{Username: "admin.two", Password: password, Role: domain.RoleAdmin, AssignedWardID: "GHMC-WARD-101", ActorID: "a"}, domain.ErrInvalidWardScope},
		"unknown role":     {CreateRequest{Username: "admin.two", Password: password, Role: "VISITOR", ActorID: "a"}, domain.ErrInvalidRole},
		"bad username":     {CreateRequest{Username: "a b", Password: password, Role: domain.RoleAdmin, ActorID: "a"}, domain.ErrInvalidUsername},
		"weak password":    {CreateRequest{Username: "admin.two", Password: "short", Role: domain.RoleAdmin, ActorID: "a"}, auth.ErrWeakPassword},
	}
	for name, tc := range cases {
		if _, err := service.Create(context.Background(), tc.request); !errors.Is(err, tc.want) {
			t.Fatalf("%s: error = %v, want %v", name, err, tc.want)
		}
	}
}

func TestListReturnsSafeSummaries(t *testing.T) {
	store := memory.NewAuthStore()
	service := newService(t, store)
	for _, name := range []string{"admin.b", "admin.a"} {
		if _, err := service.Create(context.Background(), CreateRequest{Username: name, Password: password, Role: domain.RoleAdmin, ActorID: "adminctl"}); err != nil {
			t.Fatal(err)
		}
	}
	list, err := service.List(context.Background(), 1)
	if err != nil || len(list) != 1 {
		t.Fatalf("bounded list = %v, %v", list, err)
	}
	if _, err := service.List(context.Background(), 0); !errors.Is(err, ports.ErrInvalidLimit) {
		t.Fatalf("unbounded list error = %v", err)
	}
}
