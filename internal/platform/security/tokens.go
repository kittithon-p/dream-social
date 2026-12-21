// Package security holds the cryptographic primitives: random tokens, password hashing, envelope encryption and TOTP.
package security

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
)

// RandomToken returns n random bytes encoded as unpadded base64url.
func RandomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand.Read never returns an error since Go 1.24
	return base64.RawURLEncoding.EncodeToString(b)
}

// HashToken returns SHA-256(token). High-entropy tokens are stored only as this digest.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// EqualConstantTime compares two byte slices in constant time.
func EqualConstantTime(a, b []byte) bool { return subtle.ConstantTimeCompare(a, b) == 1 }
