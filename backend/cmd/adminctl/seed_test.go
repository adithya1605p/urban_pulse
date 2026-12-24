package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adithya1605p/urban_pulse/internal/adapter/localfile"
	"github.com/adithya1605p/urban_pulse/internal/adapter/memory"
	"github.com/adithya1605p/urban_pulse/internal/auth"
	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

const seedPassword = "correct horse battery staple"

func runSeed(t *testing.T, stdin string, args ...string) (string, string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	err := run(append([]string{"seed"}, args...), strings.NewReader(stdin), &out, &errOut)
	return out.String(), errOut.String(), err
}

func TestSeedAdminWritesHashedAccount(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".local", "accounts.json")
	out, errOut, err := runSeed(t, seedPassword+"\n", "--accounts", path, "--username", "Admin.One", "--role", "ADMIN", "--password-stdin")
	if err != nil {
		t.Fatalf("seed: %v (%s)", err, errOut)
	}
	if !strings.Contains(out, "username=admin.one role=ADMIN ward=none") || strings.Contains(out+errOut, seedPassword) {
		t.Fatalf("unexpected output %q / %q", out, errOut)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), seedPassword) {
		t.Fatal("accounts file must not contain the plaintext password")
	}
	accounts, err := localfile.LoadAccounts(path)
	if err != nil || len(accounts.Users) != 1 || len(accounts.Audit) != 1 {
		t.Fatalf("accounts = %+v, %v", accounts, err)
	}
	user := accounts.Users[0]
	if user.Role != domain.RoleAdmin || !strings.HasPrefix(user.PasswordHash, "$argon2id$v=19$m=19456,t=2,p=1$") ||
		auth.VerifyPassword(seedPassword, user.PasswordHash) != nil {
		t.Fatalf("stored user %+v", user)
	}
	if accounts.Audit[0].ActorID != seedActor || accounts.Audit[0].Kind != domain.AuditAccountCreated {
		t.Fatalf("audit %+v", accounts.Audit[0])
	}

	// A second account is appended; a duplicate username is refused and the
	// file is left unchanged.
	if _, _, err := runSeed(t, seedPassword+"\n", "--accounts", path, "--username", "admin.two", "--role", "ADMIN", "--password-stdin"); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	if _, _, err := runSeed(t, seedPassword+"\n", "--accounts", path, "--username", "ADMIN.TWO", "--role", "ADMIN", "--password-stdin"); err == nil {
		t.Fatal("duplicate username must be refused")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("a failed seed must not rewrite the accounts file")
	}
	if accounts, _ := localfile.LoadAccounts(path); len(accounts.Users) != 2 {
		t.Fatalf("expected two accounts, got %d", len(accounts.Users))
	}
}

func TestSeedRejectsUnsafeRequests(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "accounts.json")
	cases := map[string][]string{
		"operator without catalog": {"--accounts", path, "--username", "ward.op", "--role", "WARD_OPERATOR", "--ward", "W-1", "--password-stdin"},
		"admin with ward":          {"--accounts", path, "--username", "admin.x", "--role", "ADMIN", "--ward", "W-1", "--password-stdin"},
		"unknown role":             {"--accounts", path, "--username", "user.x", "--role", "VISITOR", "--password-stdin"},
		"missing accounts":         {"--username", "admin.x", "--role", "ADMIN", "--password-stdin"},
		"both targets":             {"--accounts", path, "--auth-table", "urbanpulse-dev-auth", "--username", "admin.x", "--role", "ADMIN", "--password-stdin"},
		"weak password":            {"--accounts", path, "--username", "admin.x", "--role", "ADMIN", "--password-stdin"},
	}
	for name, args := range cases {
		stdin := seedPassword + "\n"
		if name == "weak password" {
			stdin = "short\n"
		}
		if _, _, err := runSeed(t, stdin, args...); err == nil {
			t.Fatalf("%s: expected an error", name)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("rejected seeds must not create the accounts file")
	}
	if _, _, err := runSeed(t, "", "--accounts", path, "--username", "admin.x", "--role", "ADMIN"); err == nil ||
		!strings.Contains(err.Error(), "--password-stdin") {
		t.Fatalf("non-terminal stdin without --password-stdin must be refused, got %v", err)
	}
}

func TestSeedAuthTableUsesDurableStore(t *testing.T) {
	store := memory.NewAuthStore()
	var opened string
	original := newDynamoAuthStore
	newDynamoAuthStore = func(_ context.Context, table string) (ports.AuthStore, error) {
		opened = table
		return store, nil
	}
	t.Cleanup(func() { newDynamoAuthStore = original })

	out, _, err := runSeed(t, seedPassword+"\n", "--auth-table", "urbanpulse-dev-auth", "--username", "first.admin", "--role", "ADMIN", "--password-stdin")
	if err != nil {
		t.Fatal(err)
	}
	if opened != "urbanpulse-dev-auth" || !strings.Contains(out, "username=first.admin") || strings.Contains(out, seedPassword) {
		t.Fatalf("unexpected seed result: table=%q out=%q", opened, out)
	}
	user, err := store.UserByUsername(context.Background(), "first.admin")
	if err != nil || user.Role != domain.RoleAdmin {
		t.Fatalf("seeded user = %+v, %v", user, err)
	}
	if err := auth.VerifyPassword(seedPassword, user.PasswordHash); err != nil {
		t.Fatal("stored hash must verify the seeded password")
	}
	if events := store.AuditEvents(); len(events) != 1 || events[0].ActorID != "adminctl" {
		t.Fatalf("seed must audit the creation: %+v", events)
	}
}
