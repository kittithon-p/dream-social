package linkedin

import (
	"regexp"
	"strings"
)

// The Posts API reads commentary as "little text": every reserved character used as plain text must be escaped with a
// backslash, and a hashtag is written with the {hashtag|\#|word} template.
// https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/little-text-format

const reserved = `|{}@[]()<>#\*_~`

// hashtagRe matches a hashtag at the start of the text or after a non-word character. Marks keep Thai words whole.
var hashtagRe = regexp.MustCompile(`(^|[^\p{L}\p{M}\p{N}_&/#])[#＃]([\p{L}\p{M}\p{N}_]+)`)

var templateRe = regexp.MustCompile(`\{hashtag\|\\[#＃]\|((?:\\.|[^\\}])*)\}`)

func escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(reserved, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// littleText converts a plain caption to the little text format.
func littleText(s string) string {
	var b strings.Builder
	last := 0
	for _, m := range hashtagRe.FindAllStringSubmatchIndex(s, -1) {
		b.WriteString(escape(s[last:m[3]]))
		b.WriteString(`{hashtag|\#|` + escape(s[m[4]:m[5]]) + `}`)
		last = m[1]
	}
	b.WriteString(escape(s[last:]))
	return b.String()
}

// plainText undoes littleText for comparing a returned commentary with our caption.
func plainText(s string) string {
	s = templateRe.ReplaceAllString(s, "#$1")
	var b strings.Builder
	escaped := false
	for _, r := range s {
		if r == '\\' && !escaped {
			escaped = true
			continue
		}
		escaped = false
		b.WriteRune(r)
	}
	return b.String()
}
