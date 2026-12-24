package auth

import (
	"errors"
	"strings"
	"testing"
)

// testParams keeps unit tests fast; production uses DefaultArgon2Params.
var testParams = Argon2Params{MemoryKiB: 64, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32}

const testPassword = "correct horse battery staple"

func TestHashAndVerifyPassword(t *testing.T) {
	first, err := HashPassword(testPassword, testParams)
	if err != nil {
		t.Fatal(err)
	}
	second, err := HashPassword(testPassword, testParams)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("hashes must use unique salts")
	}
	if !strings.HasPrefix(first, "$argon2id$v=19$m=64,t=1,p=1$") {
		t.Fatalf("unexpected encoding %q", first)
	}
	if strings.Contains(first, testPassword) {
		t.Fatal("hash must not contain the password")
	}
	if err := VerifyPassword(testPassword, first); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := VerifyPassword(testPassword+"x", first); !errors.Is(err, ErrPasswordMismatch) {
		t.Fatalf("wrong password error = %v", err)
	}
}

func TestDefaultParamsMeetOWASPMinimum(t *testing.T) {
	p := DefaultArgon2Params
	if p.MemoryKiB < 19*1024 || p.Time < 2 || p.Threads < 1 {
		t.Fatalf("default Argon2id parameters below OWASP minimum: %+v", p)
	}
	hash, err := HashPassword(testPassword, p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected default encoding %q", hash)
	}
}

func TestPasswordPolicy(t *testing.T) {
	if _, err := HashPassword("short password", testParams); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("14 characters must be rejected, got %v", err)
	}
	if _, err := HashPassword(strings.Repeat("a", MaxPasswordBytes+1), testParams); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("over-long password must be rejected, got %v", err)
	}
}

func TestVerifyRejectsMalformedAndHostileHashes(t *testing.T) {
	valid, err := HashPassword(testPassword, testParams)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(valid, "$")
	cases := map[string]string{
		"empty":         "",
		"bcrypt":        "$2a$10$abcdefghijklmnopqrstuv",
		"argon2i":       strings.Replace(valid, "argon2id", "argon2i", 1),
		"version":       strings.Replace(valid, "v=19", "v=16", 1),
		"huge memory":   strings.Replace(valid, "m=64", "m=4194304", 1),
		"huge time":     strings.Replace(valid, "t=1", "t=1000", 1),
		"bad salt":      strings.Join([]string{"", parts[1], parts[2], parts[3], "!!", parts[5]}, "$"),
		"short salt":    strings.Join([]string{"", parts[1], parts[2], parts[3], "YWJj", parts[5]}, "$"),
		"missing field": strings.Join(parts[:5], "$"),
	}
	for name, encoded := range cases {
		err := VerifyPassword(testPassword, encoded)
		if err == nil || errors.Is(err, ErrPasswordMismatch) {
			t.Fatalf("%s: error = %v, want malformed/unsupported", name, err)
		}
	}
	if err := VerifyPassword(strings.Repeat("a", MaxPasswordBytes+1), valid); !errors.Is(err, ErrPasswordMismatch) {
		t.Fatalf("over-long candidate error = %v", err)
	}
}

func TestTokens(t *testing.T) {
	token, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(token) != 43 || !WellFormedToken(token) {
		t.Fatalf("token %q is not 32 bytes of base64url", token)
	}
	other, _ := NewToken()
	if token == other {
		t.Fatal("tokens must be random")
	}
	digest := TokenDigest(token)
	if len(digest) != 64 || digest == TokenDigest(other) || strings.Contains(digest, token) {
		t.Fatal("digest must be a distinct SHA-256 hex value")
	}
	for _, bad := range []string{"", "abc", token + "A", strings.Replace(token, token[:1], "+", 1)} {
		if WellFormedToken(bad) {
			t.Fatalf("WellFormedToken(%q) = true", bad)
		}
	}
	if !EqualTokens(token, token) || EqualTokens(token, other) || EqualTokens("", token) {
		t.Fatal("EqualTokens mismatch")
	}
}
