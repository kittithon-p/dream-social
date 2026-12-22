// Package locales is the registry of interface languages and the renderer of the messages the server writes itself
// (notifications and e-mail). The data lives in apps/web/i18n; adding a language needs no code.
package locales

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	"golang.org/x/text/language"

	i18nfiles "github.com/kittithon-p/dream-social/apps/web/i18n"
)

// Default is the source language and the fallback for anything missing.
const Default = "en"

// Locale is one entry of the registry.
type Locale struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Dir      string `json:"dir"`
	Fallback string `json:"fallback"`
	Intl     string `json:"intl"`
	Calendar string `json:"calendar"`
	Status   string `json:"status"`  // complete | partial | machine
	Enabled  bool   `json:"enabled"` // offered to users; disabled languages are only read, never chosen
}

var load = sync.OnceValue(func() []Locale {
	raw, err := i18nfiles.FS.ReadFile("registry.json")
	if err != nil {
		panic(fmt.Sprintf("locales: %v", err)) // embedded at build time; TestRegistry guards it
	}
	var out []Locale
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(fmt.Sprintf("locales: registry.json: %v", err))
	}
	return out
})

// All returns the registry.
func All() []Locale { return slices.Clone(load()) }

func get(code string) (Locale, bool) {
	for _, l := range load() {
		if l.Code == code {
			return l, true
		}
	}
	return Locale{}, false
}

// Resolve maps a language tag as users, browsers and older data write it (zh, zh-CN, pt, en-US, TH) to a registry
// code. ok is false when no supported language matches.
func Resolve(tag string) (code string, ok bool) {
	tag = strings.TrimSpace(tag)
	for _, l := range load() {
		if strings.EqualFold(l.Code, tag) {
			return l.Code, true
		}
	}
	want, err := language.Parse(tag)
	if err != nil {
		return "", false
	}
	base, _ := want.Base()
	script, _ := want.Script() // zh-TW implies traditional script, which zh-Hans does not serve
	for _, l := range load() {
		have := language.Make(l.Code)
		if b, _ := have.Base(); b != base {
			continue
		}
		if s, _ := have.Script(); s != script {
			continue
		}
		return l.Code, true
	}
	return "", false
}

// ResolveEnabled is Resolve limited to the languages users can choose. Writes and Accept-Language use it.
func ResolveEnabled(tag string) (code string, ok bool) {
	code, ok = Resolve(tag)
	if !ok {
		return "", false
	}
	if l, _ := get(code); !l.Enabled {
		return "", false
	}
	return code, true
}

// Normalize is Resolve with the default language for anything unsupported (stored values are never rejected on read).
func Normalize(tag string) string {
	if code, ok := Resolve(tag); ok {
		return code
	}
	return Default
}

// FromAcceptLanguage picks the first supported language of an Accept-Language header, else fallback.
func FromAcceptLanguage(header, fallback string) string {
	tags, _, err := language.ParseAcceptLanguage(header)
	if err == nil {
		for _, t := range tags {
			if code, ok := ResolveEnabled(t.String()); ok {
				return code
			}
		}
	}
	return Normalize(fallback)
}

// ContentLanguage validates the language content is written in: any well-formed BCP 47 tag, returned in canonical form.
func ContentLanguage(tag string) (string, bool) {
	tag = strings.TrimSpace(tag)
	if tag == "" || len(tag) > 35 {
		return "", false
	}
	t, err := language.Parse(tag)
	if err != nil || t == language.Und {
		return "", false
	}
	return t.String(), true
}
