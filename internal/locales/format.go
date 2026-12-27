package locales

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	i18nfiles "github.com/kittithon-p/dream-social/apps/web/i18n"
	"github.com/kittithon-p/dream-social/internal/branding"
)

// catalogues holds the server messages per locale code ("" map when a language has no file).
var catalogues sync.Map

func catalogue(code string) map[string]string {
	if c, ok := catalogues.Load(code); ok {
		return c.(map[string]string)
	}
	m := map[string]string{}
	if raw, err := i18nfiles.FS.ReadFile("server/" + code + ".json"); err == nil {
		if err := json.Unmarshal(raw, &m); err != nil {
			slog.Error("locales: broken server catalogue", "locale", code, "err", err) // TestCataloguesAgreeAndRender guards it
			m = map[string]string{}
		}
	}
	c, _ := catalogues.LoadOrStore(code, m)
	return c.(map[string]string)
}

// T renders the server message key for a reader: in their language (English where the translation is missing, empty
// or cannot be rendered), dates in their time zone. ok is false when the key is unknown or a parameter is missing, so
// the caller shows its stored text instead of a half-filled template.
func T(locale, key string, params map[string]any, zone string) (string, bool) {
	code := Normalize(locale)
	if msg := catalogue(code)[key]; msg != "" {
		if out, ok := Format(code, msg, params, zone); ok && out != "" {
			return out, true
		}
	}
	msg, ok := catalogue(Default)[key]
	if !ok {
		return "", false
	}
	return Format(Default, msg, params, zone)
}

// Format fills an ICU-style message: {name}, {n, plural, =0 {..} one {..} other {# ..}}, {x, select, a {..}
// other {..}}, {n, number}, {at, datetime}, {d, date} and {at, time}. Apostrophes have no special meaning.
func Format(locale, msg string, params map[string]any, zone string) (string, bool) {
	// Every text may name the product as {app}.
	if _, ok := params["app"]; !ok && strings.Contains(msg, "{app}") {
		params = maps.Clone(params)
		if params == nil {
			params = map[string]any{}
		}
		params["app"] = branding.Name()
	}
	f := formatter{locale: locale, zone: zone, params: params}
	out, ok := f.format(msg, "")
	return out, ok
}

type formatter struct {
	locale, zone string
	params       map[string]any
}

// closing returns the index of the brace that closes the one at open, or -1.
func closing(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

// format renders msg; hash replaces "#" inside a plural branch.
func (f formatter) format(msg, hash string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(msg); i++ {
		switch c := msg[i]; {
		case c == '#' && hash != "":
			b.WriteString(hash)
		case c == '{':
			end := closing(msg, i)
			if end < 0 {
				return "", false
			}
			part, ok := f.argument(msg[i+1:end], hash)
			if !ok {
				return "", false
			}
			b.WriteString(part)
			i = end
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), true
}

func (f formatter) argument(body, hash string) (string, bool) {
	name, rest, typed := strings.Cut(body, ",")
	v, ok := f.params[strings.TrimSpace(name)]
	if !ok || v == nil {
		return "", false
	}
	if !typed {
		return text(v)
	}
	kind, branches, _ := strings.Cut(rest, ",")
	switch strings.TrimSpace(kind) {
	case "number":
		n, ok := integer(v)
		if !ok {
			return "", false
		}
		return f.number(n), true
	case "date", "datetime", "time":
		return f.date(v, strings.TrimSpace(kind))
	case "select":
		s, ok := text(v)
		if !ok {
			return "", false
		}
		options := branchesOf(branches)
		sub, found := options[s]
		if !found {
			if sub, found = options["other"]; !found {
				return "", false
			}
		}
		return f.format(sub, hash)
	case "plural":
		n, ok := integer(v)
		if !ok {
			return "", false
		}
		options := branchesOf(branches)
		sub, found := options["="+strconv.Itoa(n)]
		if !found {
			if sub, found = options[category(f.locale, n)]; !found {
				if sub, found = options["other"]; !found {
					return "", false
				}
			}
		}
		return f.format(sub, f.number(n))
	}
	return "", false
}

// number writes n with the digit grouping of the language.
func (f formatter) number(n int) string {
	tag := f.locale
	if l, ok := get(f.locale); ok && l.Intl != "" {
		tag = l.Intl
	}
	return message.NewPrinter(language.Make(tag)).Sprintf("%d", n)
}

// branchesOf splits "one {..} other {..}" into its parts.
func branchesOf(s string) map[string]string {
	out := map[string]string{}
	for {
		open := strings.IndexByte(s, '{')
		if open < 0 {
			return out
		}
		end := closing(s, open)
		if end < 0 {
			return out
		}
		out[strings.TrimSpace(s[:open])] = s[open+1 : end]
		s = s[end+1:]
	}
}

func category(locale string, n int) string {
	n = max(n, -n) % 10_000_000
	switch plural.Cardinal.MatchPlural(language.Make(locale), n, 0, 0, 0, 0) {
	case plural.Zero:
		return "zero"
	case plural.One:
		return "one"
	case plural.Two:
		return "two"
	case plural.Few:
		return "few"
	case plural.Many:
		return "many"
	}
	return "other"
}

func integer(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int32:
		return int(x), true
	case int64:
		return int(x), true
	case float64:
		return int(x), x == math.Trunc(x) && math.Abs(x) < 1e15
	case json.Number:
		n, err := strconv.Atoi(x.String())
		return n, err == nil
	}
	return 0, false
}

func text(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case fmt.Stringer:
		return x.String(), true
	}
	if n, ok := integer(v); ok {
		return strconv.Itoa(n), true
	}
	return "", false
}

// date writes a time (or RFC 3339 text) with the language's layout, in the reader's zone (UTC when unknown). The
// layouts are those of the web pages; tests/date-formats.test.ts of apps/web compares the two.
func (f formatter) date(v any, kind string) (string, bool) {
	var t time.Time
	switch x := v.(type) {
	case time.Time:
		t = x
	case *time.Time:
		if x == nil {
			return "", false
		}
		t = *x
	case string:
		plain := map[string]string{"date": time.DateOnly, "time": "15:04"}[kind]
		if day, err := time.Parse(plain, x); err == nil && plain != "" {
			t = day // a calendar date or a wall-clock time has no time zone to convert
			f.zone = "UTC"
			break
		}
		parsed, err := time.Parse(time.RFC3339, x)
		if err != nil {
			return "", false
		}
		t = parsed
	default:
		return "", false
	}
	loc, err := time.LoadLocation(f.zone)
	if err != nil || f.zone == "" || f.zone == "Local" {
		loc = time.UTC
	}
	t = t.In(loc)
	layouts := catalogue(f.locale)
	if layouts["format."+kind] == "" {
		layouts = catalogue(Default)
	}
	month := strconv.Itoa(int(t.Month()))
	name := month
	if names := strings.Split(layouts["format.months"], "|"); len(names) == 12 {
		name = names[t.Month()-1]
	}
	year := t.Year()
	if l, found := get(f.locale); found && strings.Contains(l.Intl, "ca-buddhist") {
		year += 543
	}
	two := func(n int) string { return fmt.Sprintf("%02d", n) }
	return strings.NewReplacer("{y}", strconv.Itoa(year), "{m}", month, "{mon}", name, "{d}", strconv.Itoa(t.Day()), "{hh}", two(t.Hour()),
		"{mm}", two(t.Minute()), "{zone}", loc.String()).Replace(layouts["format."+kind]), true
}
