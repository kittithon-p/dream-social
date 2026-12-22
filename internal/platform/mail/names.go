package mail

import (
	"regexp"
	"strings"
	"unicode"
)

// domainLike matches what mail programs turn into links: labels joined by dots (also the full-width and ideographic
// ones) that end in something like a top-level domain, and numeric addresses.
var domainLike = regexp.MustCompile(`(?:[\pL\pM\pN_-]+[.。．｡])+(?:\pL[\pL\pM\pN-]+)|(?:\d{1,3}\.){3}\d{1,3}`)

// dots that look like a full stop but are not read as part of an address.
var undot = strings.NewReplacer(".", "\u2024", "。", "\u2024", "．", "\u2024", "｡", "\u2024")

// plainName makes a name chosen by a user safe to put in an e-mail to someone else: one line, nothing that becomes a
// link, while still reading the same.
func plainName(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r):
			return ' '
		// Characters that reorder or hide text. The joiners U+200C and U+200D stay: Indic and other scripts need them.
		case r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069, r == 0x200E, r == 0x200F, r == 0x061C, r == 0x200B, r == 0x2060, r == 0xFEFF:
			return -1
		}
		return r
	}, s)
	s = strings.NewReplacer("://", " ", "/", "\u2215", "@", " ").Replace(s)
	return domainLike.ReplaceAllStringFunc(s, undot.Replace)
}
