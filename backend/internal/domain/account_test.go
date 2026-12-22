package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestNormalizeUsername(t *testing.T) {
	valid := map[string]string{
		"  Ward.Operator-01 ": "ward.operator-01",
		"admin":               "admin",
		"a_b":                 "a_b",
	}
	for input, want := range valid {
		got, err := NormalizeUsername(input)
		if err != nil || got != want {
			t.Fatalf("NormalizeUsername(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, input := range []string{"", "ab", ".admin", "-admin", "ad min", "admin@x", "admіn", "ädmin",
		strings.Repeat("a", MaxUsernameLength+1)} {
		if _, err := NormalizeUsername(input); !errors.Is(err, ErrInvalidUsername) {
			t.Fatalf("NormalizeUsername(%q) error = %v, want ErrInvalidUsername", input, err)
		}
	}
}

func TestValidateRoleScope(t *testing.T) {
	cases := []struct {
		role Role
		ward string
		want error
	}{
		{RoleAdmin, "", nil},
		{RoleAdmin, "WARD-1", ErrInvalidWardScope},
		{RoleWardOperator, "WARD-1", nil},
		{RoleWardOperator, "", ErrInvalidWardScope},
		{RoleWardOperator, " WARD-1", ErrInvalidWardScope},
		{RoleWardOperator, "DEMO-WARD-1", ErrInvalidWardScope},
		{Role("VISITOR"), "", ErrInvalidRole},
	}
	for _, tc := range cases {
		if err := ValidateRoleScope(tc.role, tc.ward); !errors.Is(err, tc.want) {
			t.Fatalf("ValidateRoleScope(%s, %q) = %v, want %v", tc.role, tc.ward, err, tc.want)
		}
	}
}

func TestSessionActiveAt(t *testing.T) {
	now := time.Date(2026, 12, 22, 3, 30, 0, 0, time.UTC)
	session := Session{CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	if !session.ActiveAt(now) || session.ActiveAt(now.Add(time.Hour)) {
		t.Fatal("session expiry must be enforced at the exact expiry instant")
	}
	revoked := now
	session.RevokedAt = &revoked
	if session.ActiveAt(now) {
		t.Fatal("revoked session must be inactive")
	}
}
