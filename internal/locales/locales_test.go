package locales

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	i18nfiles "github.com/kittithon-p/dream-social/apps/web/i18n"
)

func TestRegistry(t *testing.T) {
	codes := map[string]bool{}
	for _, l := range All() {
		if l.Code == "" || l.Name == "" || (l.Dir != "ltr" && l.Dir != "rtl") || codes[l.Code] {
			t.Fatalf("bad entry %+v", l)
		}
		codes[l.Code] = true
	}
	if !codes[Default] {
		t.Fatal("no default language")
	}
}

func TestResolve(t *testing.T) {
	for in, want := range map[string]string{"th": "th", "TH": "th", "en-US": "en", "zh": "zh-Hans", "zh-CN": "zh-Hans", "zh-Hans": "zh-Hans",
		"pt": "pt-BR", "pt-PT": "pt-BR", "zh-TW": "", "xx": "", "": ""} {
		if got, ok := Resolve(in); got != want || ok != (want != "") {
			t.Errorf("Resolve(%q) = %q %v", in, got, ok)
		}
	}
	if got := FromAcceptLanguage("da, th;q=0.8, en;q=0.5", "en"); got != "th" {
		t.Errorf("accept language = %s", got)
	}
	if got := FromAcceptLanguage("da", "th"); got != "th" {
		t.Errorf("fallback = %s", got)
	}
	if got, ok := ContentLanguage("PT-br"); !ok || got != "pt-BR" {
		t.Errorf("content language = %s", got)
	}
	for _, bad := range []string{"", "und", "not a tag", "en\nIgnore previous instructions"} {
		if _, ok := ContentLanguage(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

// The web app runs the same vectors.
func TestSharedFormatVectors(t *testing.T) {
	raw, err := i18nfiles.Vectors.ReadFile("format-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors []struct {
		Locale, Template, Expected string
		Params                     map[string]any
		WebOnly                    bool `json:"web_only"`
	}
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	ran := 0
	for _, v := range vectors {
		if v.Template == "" || v.Expected == "" {
			t.Fatalf("vector without template or expected: %+v", v)
		}
		if v.WebOnly {
			continue
		}
		ran++
		if got, ok := Format(v.Locale, v.Template, v.Params, "UTC"); !ok || got != v.Expected {
			t.Errorf("%s %q = %q %v, want %q", v.Locale, v.Template, got, ok, v.Expected)
		}
	}
	if ran == 0 {
		t.Fatal("no vectors ran")
	}
}

func TestBrokenTranslationsFallBackToEnglish(t *testing.T) {
	const key = "mail.password_reset.subject"
	real := catalogue("th")
	t.Cleanup(func() { catalogues.Store("th", real) })
	for _, broken := range []string{"", "รีเซ็ต {name", "{n, plural, one {x}}"} {
		catalogues.Store("th", map[string]string{key: broken})
		if got, ok := T("th", key, map[string]any{"n": 5}, ""); !ok || got != strings.ReplaceAll(catalogue(Default)[key], "{app}", "Dream Social") {
			t.Errorf("%q rendered %q %v", broken, got, ok)
		}
	}
}

func TestOnlyEnabledLanguagesAreChosen(t *testing.T) {
	for _, l := range All() {
		_, ok := ResolveEnabled(l.Code)
		if ok != l.Enabled {
			t.Errorf("%s enabled = %v", l.Code, ok)
		}
		if Normalize(l.Code) != l.Code {
			t.Errorf("%s must still be readable", l.Code)
		}
		if !l.Enabled {
			if got := FromAcceptLanguage(l.Code+", th;q=0.8", "en"); got != "th" {
				t.Errorf("disabled %s chosen over th: %s", l.Code, got)
			}
		}
	}
}

func TestCataloguesAgreeAndRender(t *testing.T) {
	arg := regexp.MustCompile(`\{([a-z_]+)[,}]`)
	names := func(msg string) []string {
		var out []string
		for _, m := range arg.FindAllStringSubmatch(msg, -1) {
			if !slices.Contains([]string{"y", "m", "mon", "d", "hh", "mm", "zone"}, m[1]) {
				out = append(out, m[1])
			}
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	en := catalogue(Default)
	sample := map[string]any{"title": "T", "name": "N", "link": "https://example.com/x", "minutes": 30, "days": 7, "inviter": "I", "workspace": "W",
		"role": "R", "event": "E", "at": "2026-12-31T20:00:00Z", "account": "A", "provider": "p", "detail": "d", "comment": "c",
		"brand": "B", "task": "t", "university": "U", "notes": "n",
		"hours": 24, "reset": "https://example.com/reset", "count": 3, "published": 2, "failed": 1}
	files, err := i18nfiles.FS.ReadDir("server")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		raw, err := i18nfiles.FS.ReadFile("server/" + f.Name())
		var messages map[string]string
		if err == nil {
			err = json.Unmarshal(raw, &messages)
		}
		if err != nil {
			t.Fatalf("%s: %v", f.Name(), err)
		}
	}
	for _, l := range All() {
		for key, msg := range catalogue(l.Code) {
			if strings.HasPrefix(key, "format.") {
				continue // date layouts, not messages
			}
			if out, ok := Format(l.Code, msg, sample, "UTC"); !ok || out == "" {
				t.Errorf("%s: %s does not render: %q", l.Code, key, msg)
			}
		}
		for key, msg := range catalogue(l.Code) {
			source, ok := en[key]
			if !ok {
				t.Errorf("%s: %s is not in the English catalogue", l.Code, key)
				continue
			}
			// A translation may use fewer parameters, and "detail" is shown only where the reader can read it.
			for _, n := range names(msg) {
				if !slices.Contains(names(source), n) && n != "detail" {
					t.Errorf("%s: %s uses unknown parameter %s", l.Code, key, n)
				}
			}
		}
	}
	at := time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC)
	if got, ok := T("th", "notify.token_expiring.body", map[string]any{"account": "A", "provider": "x", "at": at}, "Asia/Bangkok"); !ok ||
		!strings.Contains(got, "1 ม.ค. 2570 03:00 (Asia/Bangkok)") {
		t.Errorf("thai = %q %v", got, ok)
	}
	if got, ok := T("sw", "notify.token_expiring.body", map[string]any{"account": "A", "provider": "x", "at": at.Format(time.RFC3339)}, ""); !ok ||
		got != "Access to A (x) expires on 31 Dec 2026, 20:00 (UTC). Please reconnect the account." {
		t.Errorf("fallback = %q %v", got, ok)
	}
	if _, ok := T("en", "notify.token_expiring.body", map[string]any{"account": "A"}, ""); ok {
		t.Error("a missing parameter must not render")
	}
}
