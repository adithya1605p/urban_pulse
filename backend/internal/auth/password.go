package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

var (
	ErrWeakPassword      = errors.New("password does not meet policy")
	ErrMalformedHash     = errors.New("malformed password hash")
	ErrPasswordMismatch  = errors.New("password does not match")
	ErrUnsupportedParams = errors.New("unsupported password hash parameters")
)

const (
	// MinPasswordLength follows NIST SP 800-63B for single-factor passwords.
	MinPasswordLength = 15
	// MaxPasswordBytes bounds hashing input so a request cannot force
	// unbounded work.
	MaxPasswordBytes = 128
)

// Argon2Params are encoded into every hash so parameters can be raised later
// without invalidating stored hashes.
type Argon2Params struct {
	MemoryKiB uint32
	Time      uint32
	Threads   uint8
	SaltLen   uint32
	KeyLen    uint32
}

// DefaultArgon2Params is the OWASP minimum Argon2id configuration
// (19 MiB, 2 iterations, parallelism 1). Benchmark on the target EC2 before
// raising it.
var DefaultArgon2Params = Argon2Params{MemoryKiB: 19 * 1024, Time: 2, Threads: 1, SaltLen: 16, KeyLen: 32}

// Upper bounds for parameters read back from storage, so a tampered or
// mistaken record cannot make verification exhaust memory or CPU.
const (
	maxMemoryKiB = 256 * 1024
	maxTime      = 10
	maxThreads   = 4
)

// ValidatePassword applies the length policy. Composition rules are not
// imposed; length is the main strength factor.
func ValidatePassword(password string) error {
	if len([]rune(password)) < MinPasswordLength || len(password) > MaxPasswordBytes {
		return ErrWeakPassword
	}
	return nil
}

// HashPassword returns a PHC-style Argon2id string with a fresh random salt:
// $argon2id$v=19$m=<KiB>,t=<iter>,p=<par>$<salt>$<key>
func HashPassword(password string, params Argon2Params) (string, error) {
	if err := ValidatePassword(password); err != nil {
		return "", err
	}
	if err := params.validate(); err != nil {
		return "", err
	}
	salt := make([]byte, params.SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, params.Time, params.MemoryKiB, params.Threads, params.KeyLen)
	encoding := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version,
		params.MemoryKiB, params.Time, params.Threads, encoding.EncodeToString(salt), encoding.EncodeToString(key)), nil
}

// VerifyPassword recomputes the key with the stored parameters and compares
// in constant time. Over-long input is rejected before hashing.
func VerifyPassword(password, encoded string) error {
	params, salt, key, err := decodeHash(encoded)
	if err != nil {
		return err
	}
	if len(password) > MaxPasswordBytes {
		return ErrPasswordMismatch
	}
	candidate := argon2.IDKey([]byte(password), salt, params.Time, params.MemoryKiB, params.Threads, params.KeyLen)
	if subtle.ConstantTimeCompare(candidate, key) != 1 {
		return ErrPasswordMismatch
	}
	return nil
}

func (p Argon2Params) validate() error {
	if p.MemoryKiB < 8*uint32(p.Threads) || p.MemoryKiB > maxMemoryKiB || p.Time < 1 || p.Time > maxTime ||
		p.Threads < 1 || p.Threads > maxThreads || p.SaltLen < 16 || p.SaltLen > 64 || p.KeyLen < 16 || p.KeyLen > 64 {
		return ErrUnsupportedParams
	}
	return nil
}

func decodeHash(encoded string) (Argon2Params, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return Argon2Params{}, nil, nil, ErrMalformedHash
	}
	if parts[2] != "v="+strconv.Itoa(argon2.Version) {
		return Argon2Params{}, nil, nil, ErrUnsupportedParams
	}
	var params Argon2Params
	fields := strings.Split(parts[3], ",")
	if len(fields) != 3 {
		return Argon2Params{}, nil, nil, ErrMalformedHash
	}
	for i, prefix := range []string{"m=", "t=", "p="} {
		if !strings.HasPrefix(fields[i], prefix) {
			return Argon2Params{}, nil, nil, ErrMalformedHash
		}
		value, err := strconv.ParseUint(strings.TrimPrefix(fields[i], prefix), 10, 32)
		if err != nil {
			return Argon2Params{}, nil, nil, ErrMalformedHash
		}
		switch i {
		case 0:
			params.MemoryKiB = uint32(value)
		case 1:
			params.Time = uint32(value)
		case 2:
			if value > 255 {
				return Argon2Params{}, nil, nil, ErrUnsupportedParams
			}
			params.Threads = uint8(value)
		}
	}
	encoding := base64.RawStdEncoding
	salt, err := encoding.Strict().DecodeString(parts[4])
	if err != nil {
		return Argon2Params{}, nil, nil, ErrMalformedHash
	}
	key, err := encoding.Strict().DecodeString(parts[5])
	if err != nil {
		return Argon2Params{}, nil, nil, ErrMalformedHash
	}
	params.SaltLen, params.KeyLen = uint32(len(salt)), uint32(len(key))
	if err := params.validate(); err != nil {
		return Argon2Params{}, nil, nil, err
	}
	return params, salt, key, nil
}
