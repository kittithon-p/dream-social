// Package ai connects language model providers, keeps per-brand budgets and checks generated text against its source.
package ai

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Kinds of unsupported claims.
const (
	IssueDate      = "date"
	IssueTime      = "time"
	IssueNumber    = "number"
	IssueURL       = "url"
	IssueForbidden = "forbidden_word"
)

// Issue is a part of generated text that the source facts do not support.
type Issue struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// asciiDigit writes a digit of any script (Thai, Arabic, Devanagari, fullwidth ...) as 0-9, and the Arabic thousands
// and decimal separators as "," and ".". The digits of a script are ten code points in a row from its zero, and sets
// of digits that follow each other are whole tens, so the digits right before r tell its value.
func asciiDigit(r rune) rune {
	switch r {
	case '\u066c':
		return ','
	case '\u066b':
		return '.'
	}
	if r < 0x80 || !unicode.IsDigit(r) {
		return r
	}
	var before rune
	for unicode.IsDigit(r - before - 1) {
		before++
	}
	return '0' + before%10
}

// months maps every spelling to its number. Longer spellings come first in monthPattern.
var months = map[string]int{}

var monthPattern = func() string {
	full := []string{"มกราคม", "กุมภาพันธ์", "มีนาคม", "เมษายน", "พฤษภาคม", "มิถุนายน", "กรกฎาคม", "สิงหาคม", "กันยายน", "ตุลาคม", "พฤศจิกายน", "ธันวาคม"}
	short := []string{"ม.ค.", "ก.พ.", "มี.ค.", "เม.ย.", "พ.ค.", "มิ.ย.", "ก.ค.", "ส.ค.", "ก.ย.", "ต.ค.", "พ.ย.", "ธ.ค."}
	bare := []string{"มกรา", "กุมภา", "มีนา", "เมษา", "พฤษภา", "มิถุนา", "กรกฎา", "สิงหา", "กันยา", "ตุลา", "พฤศจิกา", "ธันวา"}
	en := []string{"january", "february", "march", "april", "may", "june", "july", "august", "september", "october", "november", "december"}
	var alts []string
	for _, set := range [][]string{full, short, bare, en} {
		for i, m := range set {
			months[m] = i + 1
			alts = append(alts, regexp.QuoteMeta(m))
		}
	}
	for i, m := range en {
		if i != 4 {
			months[m[:3]] = i + 1
			alts = append(alts, m[:3]+`\.?`)
		}
	}
	return "(?:" + strings.Join(alts, "|") + ")"
}()

var (
	urlRe     = regexp.MustCompile(`(?i)\b(?:https?://|www\.)[^\s<>"'\x{0E00}-\x{0E7F}]+|\b[a-z0-9][a-z0-9-]*(?:\.[a-z0-9-]+)*\.[a-z]{2,24}\b(?:/[^\s<>"'\x{0E00}-\x{0E7F}]*)?`)
	isoDateRe = regexp.MustCompile(`\b(\d{4})-(\d{1,2})-(\d{1,2})\b`)
	numDateRe = regexp.MustCompile(`\b(\d{1,2})/(\d{1,2})/(\d{2}|\d{4})\b`)
	// "31 ม.ค. 2570", "31 มกราคม พ.ศ. 2570", "20-31 January 2027", "มกราคม 2570".
	wordDateRe = regexp.MustCompile(`(?i)(?:(\d{1,2})(?:st|nd|rd|th)?(?:\s*[-–]\s*(\d{1,2})(?:st|nd|rd|th)?)?\s*(?:เดือน\s*|of\s+)?)(` + monthPattern + `)\s*(?:(?:พ\.ศ\.|ค\.ศ\.|ปี)?\s*,?\s*(\d{4}|\d{2}\b))?`)
	// "January 27", "Jan 27-31, 2027".
	monthFirstRe = regexp.MustCompile(`(?i)\b(` + monthPattern + `)\s+(\d{1,2})(?:st|nd|rd|th)?\b(?:\s*[-–]\s*(\d{1,2})(?:st|nd|rd|th)?\b)?(?:\s*,?\s*(\d{4})\b)?`)
	monthYearRe  = regexp.MustCompile(`(?i)(` + monthPattern + `)\s*(?:พ\.ศ\.|ค\.ศ\.|ปี)?\s*,?\s*(\d{4}|\d{2}\b)`)
	clockRe      = regexp.MustCompile(`(?i)\b(1[0-2]|0?[1-9])(?:[:.]([0-5]\d))?\s*([ap])\.?m\b\.?`)
	timeRe       = regexp.MustCompile(`\b([01]?\d|2[0-4])(?::([0-5]\d)(?:\s*น\.)?|\.([0-5]\d)\s*น\.)`)
	hourRe       = regexp.MustCompile(`\b([01]?\d|2[0-4])\s*(?:น\.|นาฬิกา)`)
	numberRe     = regexp.MustCompile(`\d+(?:,\d{3})*(?:\.\d+)?`)
	listRe       = regexp.MustCompile(`(?m)^\s*\d{1,2}[.)]\s`)
)

type date struct{ d, m, y int } // y is Gregorian, 0 = not stated; d 0 = month only

type claim[T any] struct {
	v    T
	text string
}

type facts struct {
	urls    []claim[string]
	dates   []claim[date]
	times   []claim[int]
	numbers []claim[string]
}

func gregorian(y string) int {
	n, err := strconv.Atoi(y)
	switch {
	case err != nil:
		return 0
	case len(y) == 2 && n >= 43: // "70" = 2570 BE
		return 2500 + n - 543
	case len(y) == 2:
		return 2000 + n
	case n >= 2400:
		return n - 543
	}
	return n
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

func normalizeURL(raw string) string {
	raw = strings.TrimRight(raw, ".,;:!?)]}…")
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return strings.ToLower(raw)
	}
	s := strings.TrimPrefix(strings.ToLower(u.Host), "www.") + strings.TrimRight(u.EscapedPath(), "/")
	if u.RawQuery != "" {
		s += "?" + u.RawQuery
	}
	return s
}

// cut calls found for every match and blanks it, so one span is never read twice.
func cut(s string, re *regexp.Regexp, found func(m []string) bool) string {
	return re.ReplaceAllStringFunc(s, func(x string) string {
		if found(re.FindStringSubmatch(x)) {
			return " "
		}
		return x
	})
}

func extract(text string) facts {
	var f facts
	s := strings.Map(asciiDigit, text)
	s = cut(s, urlRe, func(m []string) bool {
		f.urls = append(f.urls, claim[string]{normalizeURL(m[0]), m[0]})
		return true
	})
	s = listRe.ReplaceAllString(s, " ")
	addDate := func(d, mo, y int, text string) {
		f.dates = append(f.dates, claim[date]{date{d, mo, y}, strings.TrimSpace(text)})
	}
	s = cut(s, isoDateRe, func(m []string) bool {
		addDate(atoi(m[3]), atoi(m[2]), gregorian(m[1]), m[0])
		return true
	})
	s = cut(s, numDateRe, func(m []string) bool {
		addDate(atoi(m[1]), atoi(m[2]), gregorian(m[3]), m[0])
		return true
	})
	month := func(name string) int {
		name = strings.ToLower(name)
		if m := months[name]; m != 0 {
			return m
		}
		return months[strings.TrimSuffix(name, ".")]
	}
	yearOf := func(y string) int {
		if y == "" {
			return 0
		}
		return gregorian(y)
	}
	s = cut(s, wordDateRe, func(m []string) bool {
		addDate(atoi(m[1]), month(m[3]), yearOf(m[4]), m[0])
		if m[2] != "" {
			addDate(atoi(m[2]), month(m[3]), yearOf(m[4]), m[0])
		}
		return true
	})
	s = cut(s, monthFirstRe, func(m []string) bool {
		addDate(atoi(m[2]), month(m[1]), yearOf(m[4]), m[0])
		if m[3] != "" {
			addDate(atoi(m[3]), month(m[1]), yearOf(m[4]), m[0])
		}
		return true
	})
	s = cut(s, monthYearRe, func(m []string) bool {
		addDate(0, month(m[1]), yearOf(m[2]), m[0])
		return true
	})
	s = cut(s, clockRe, func(m []string) bool {
		h := atoi(m[1]) % 12
		if strings.EqualFold(m[3], "p") {
			h += 12
		}
		f.times = append(f.times, claim[int]{h*60 + atoi(m[2]), strings.TrimSpace(m[0])})
		return true
	})
	s = cut(s, timeRe, func(m []string) bool {
		f.times = append(f.times, claim[int]{atoi(m[1])*60 + atoi(m[2]+m[3]), strings.TrimSpace(m[0])})
		return true
	})
	s = cut(s, hourRe, func(m []string) bool {
		f.times = append(f.times, claim[int]{atoi(m[1]) * 60, strings.TrimSpace(m[0])})
		return true
	})
	for _, n := range numberRe.FindAllString(s, -1) {
		v := strings.ReplaceAll(n, ",", "")
		if strings.Contains(v, ".") {
			v = strings.TrimRight(strings.TrimRight(v, "0"), ".")
		}
		if v = strings.TrimLeft(v, "0"); v == "" || v[0] == '.' {
			v = "0" + v
		}
		f.numbers = append(f.numbers, claim[string]{v, n})
	}
	return f
}

// CheckFacts lists every date, time, number and URL of output that none of the sources states. Numbers written out as
// words are not detected, so this narrows what a reviewer must check; it does not replace the review.
func CheckFacts(output string, sources []string) []Issue {
	src := extract(strings.Join(sources, "\n\n"))
	out := extract(output)
	var issues []Issue
	seen := map[Issue]bool{}
	add := func(kind, text string) {
		i := Issue{Kind: kind, Text: text}
		if !seen[i] {
			seen[i] = true
			issues = append(issues, i)
		}
	}
	urls, times, numbers := map[string]bool{}, map[int]bool{}, map[string]bool{}
	for _, c := range src.urls {
		urls[c.v] = true
	}
	for _, c := range src.times {
		times[c.v] = true
	}
	for _, c := range src.numbers {
		numbers[c.v] = true
	}
	year := func(y int) {
		if y > 0 {
			numbers[strconv.Itoa(y)], numbers[strconv.Itoa(y+543)] = true, true
		}
	}
	for _, c := range src.dates {
		year(c.v.y)
	}
	for _, c := range out.urls {
		if !urls[c.v] {
			add(IssueURL, c.text)
		}
	}
	for _, c := range out.dates {
		ok := false
		for _, s := range src.dates {
			// Leaving a day or year out is fine; stating one the source lacks is not.
			if s.v.m == c.v.m && (c.v.d == 0 || c.v.d == s.v.d) && (c.v.y == 0 || c.v.y == s.v.y) {
				ok = true
				break
			}
		}
		if !ok {
			add(IssueDate, c.text)
		}
	}
	for _, c := range out.times {
		if !times[c.v] {
			add(IssueTime, c.text)
		}
	}
	for _, c := range out.numbers {
		if !numbers[c.v] {
			add(IssueNumber, c.text)
		}
	}
	return issues
}

// HasFacts reports that text states something a person should confirm.
func HasFacts(text string) bool {
	f := extract(text)
	return len(f.urls)+len(f.dates)+len(f.times)+len(f.numbers) > 0
}

// CheckForbidden lists the brand's forbidden words that appear in text.
func CheckForbidden(text string, words []string) []Issue {
	var out []Issue
	low := strings.ToLower(text)
	for _, w := range words {
		if w = strings.TrimSpace(w); w != "" && strings.Contains(low, strings.ToLower(w)) {
			out = append(out, Issue{Kind: IssueForbidden, Text: w})
		}
	}
	return out
}
