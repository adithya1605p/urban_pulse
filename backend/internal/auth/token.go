package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
)

// tokenBytes is the entropy of session and CSRF tokens (256 bits).
const tokenBytes = 32

// encodedTokenLen is the unpadded base64url length of a token.
var encodedTokenLen = base64.RawURLEncoding.EncodedLen(tokenBytes)

// NewToken returns an opaque base64url token from crypto/rand.
func NewToken() (string, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// WellFormedToken rejects values that cannot be tokens before any lookup.
func WellFormedToken(token string) bool {
	if len(token) != encodedTokenLen {
		return false
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	return err == nil && len(raw) == tokenBytes
}

// TokenDigest is the storage key for a session token. A plain SHA-256 is
// appropriate here because the input is a high-entropy random token, not a
// password.
func TokenDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// EqualTokens compares two tokens in constant time.
func EqualTokens(a, b string) bool {
	return len(a) == len(b) && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
