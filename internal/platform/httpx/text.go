package httpx

import (
	"strings"
	"unicode/utf8"
)

// CleanText makes text from outside (a header, a platform's error message) safe to store: valid UTF-8 without zero
// bytes, at most maxBytes long and cut between characters. PostgreSQL refuses anything else, and a record that must be
// written (an audit entry, the outcome of a publication) may not fail over it.
func CleanText(s string, maxBytes int) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "")
	if len(s) <= maxBytes {
		return s
	}
	for maxBytes > 0 && !utf8.RuneStart(s[maxBytes]) {
		maxBytes--
	}
	return s[:maxBytes]
}
