package security

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters (OWASP Password Storage Cheat Sheet minimum: m=19 MiB, t=2, p=1), sized for a small VPS.
const (
	argonMemoryKiB = 19 * 1024
	argonTime      = 2
	argonThreads   = 1
	argonKeyLen    = 32
	argonSaltLen   = 16
)

// Password length policy (NIST SP 800-63B favours length over composition rules).
const (
	MinPasswordLen = 12
	MaxPasswordLen = 128
)

// ErrInvalidHash is returned when a stored hash cannot be parsed.
var ErrInvalidHash = errors.New("security: invalid password hash")

// ValidatePassword returns a user-facing reason when the password violates policy, or "".
func ValidatePassword(pw, email string) string {
	n := utf8.RuneCountInString(pw)
	switch {
	case n < MinPasswordLen:
		return fmt.Sprintf("must be at least %d characters", MinPasswordLen)
	case n > MaxPasswordLen:
		return fmt.Sprintf("must be at most %d characters", MaxPasswordLen)
	case email != "" && strings.EqualFold(pw, email):
		return "must not equal the e-mail address"
	}
	return ""
}

// HashPassword returns an argon2id PHC string: $argon2id$v=19$m=..,t=..,p=..$salt$hash.
func HashPassword(ctx context.Context, pw string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := derive(ctx, []byte(pw), salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemoryKiB, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// VerifyPassword checks pw against a PHC hash. needsRehash is true when the hash used weaker parameters.
func VerifyPassword(ctx context.Context, encoded, pw string) (ok, needsRehash bool, err error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, false, ErrInvalidHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, false, ErrInvalidHash
	}
	var mem, iter uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem, &iter, &threads); err != nil || mem == 0 || iter == 0 || threads == 0 {
		return false, false, ErrInvalidHash
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[4])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(want) == 0 || len(want) > 1024 {
		return false, false, ErrInvalidHash
	}
	got, err := derive(ctx, []byte(pw), salt, iter, mem, threads, uint32(len(want))) //nolint:gosec // G115: bounded to 1024 above
	if err != nil {
		return false, false, err
	}
	ok = subtle.ConstantTimeCompare(got, want) == 1
	needsRehash = mem < argonMemoryKiB || iter < argonTime || len(want) < argonKeyLen
	return ok, needsRehash, nil
}

var dummyHash, _ = HashPassword(context.Background(), "dummy-password-for-timing")

// BurnPasswordCheck spends the same work as a real verification; call it when the user does not exist so login timing
// does not reveal which e-mail addresses are registered. Its error must be handled like that of a real check.
func BurnPasswordCheck(ctx context.Context, pw string) error {
	_, _, err := VerifyPassword(ctx, dummyHash, pw)
	return err
}
