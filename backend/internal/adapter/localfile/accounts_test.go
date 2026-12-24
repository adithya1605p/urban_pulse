package localfile

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

func TestAccountsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "accounts.json")
	if accounts, err := LoadAccounts(path); err != nil || len(accounts.Users) != 0 {
		t.Fatalf("missing file must load empty: %+v %v", accounts, err)
	}
	now := time.Date(2026, 12, 22, 3, 30, 0, 0, time.UTC)
	want := Accounts{
		Users: []domain.User{{ID: "usr_1", Username: "ward.op", PasswordHash: "$argon2id$v=19$m=64,t=1,p=1$x$y",
			Role: domain.RoleWardOperator, AssignedWardID: "GHMC-WARD-101", Active: true, AuthVersion: 1, CreatedAt: now, UpdatedAt: now}},
		Audit: []domain.AuthAuditEvent{{ID: "evt", Kind: domain.AuditAccountCreated, ActorID: "adminctl", SubjectID: "usr_1", OccurredAt: now}},
	}
	if err := SaveAccounts(path, want); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("accounts file must be owner-only, got %v %v", info.Mode(), err)
		}
	}
	got, err := LoadAccounts(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Users) != 1 || got.Users[0] != want.Users[0] || len(got.Audit) != 1 || got.Audit[0] != want.Audit[0] {
		t.Fatalf("round trip mismatch: %+v", got)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("temporary files must not remain: %v", entries)
	}
}

func TestLoadAccountsRejectsInvalidContent(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"version":   `{"schemaVersion":"2","users":[]}`,
		"json":      `{`,
		"bad scope": `{"schemaVersion":"1","users":[{"id":"usr_1","username":"admin.one","passwordHash":"h","role":"ADMIN","assignedWardId":"W","active":true,"authVersion":1,"createdAt":"2026-12-22T03:30:00Z","updatedAt":"2026-12-22T03:30:00Z"}]}`,
		"too large": `{"schemaVersion":"1","users":[],"pad":"` + strings.Repeat("x", maxAccountsFileBytes) + `"}`,
	}
	for name, content := range cases {
		path := filepath.Join(dir, name+".json")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadAccounts(path); err == nil {
			t.Fatalf("%s: expected error", name)
		}
	}
}
