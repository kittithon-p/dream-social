// Package slug builds URL-safe identifiers. Thai (or any non-ASCII) names fall back to a random slug.
package slug

import (
	"strconv"
	"strings"

	"github.com/kittithon-p/dream-social/internal/platform/security"
)

// MaxLen is the longest slug the database accepts.
const MaxLen = 60

// Make lower-cases ASCII letters and digits and joins the rest with single dashes.
func Make(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		} else {
			dash = true
		}
	}
	s := b.String()
	if len(s) > MaxLen-8 {
		s = strings.TrimRight(s[:MaxLen-8], "-")
	}
	if s == "" {
		s = "ws-" + strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(security.RandomToken(6)))[:6]
	}
	return s
}

// WithSuffix returns base for i == 0 and base-i otherwise.
func WithSuffix(base string, i int) string {
	if i == 0 {
		return base
	}
	return base + "-" + strconv.Itoa(i+1)
}

// Valid reports whether s is an acceptable slug.
func Valid(s string) bool {
	if len(s) == 0 || len(s) > MaxLen || s[0] == '-' || s[len(s)-1] == '-' || strings.Contains(s, "--") {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}
