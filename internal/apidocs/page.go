package apidocs

import (
	"bytes"
	_ "embed"
	"html/template"
	"net/http"
	"sync"

	"github.com/kittithon-p/dream-social/api"
	"github.com/kittithon-p/dream-social/internal/locales"
)

//go:embed page.html
var pageHTML string

//go:embed style.css
var styleCSS []byte

var (
	page = template.Must(template.New("docs").Parse(pageHTML))

	load = sync.OnceValues(func() (*Spec, error) { return Parse(api.OpenAPI) })
)

// labels are the words of the page's frame, in the reader's language; the API's own descriptions stay English.
type labels struct {
	Heading, Intro, Scope, Parameters, Request, Responses, Required, Download string
}

func frame(lang string) labels {
	t := func(key string) string {
		s, _ := locales.T(lang, "apidocs."+key, nil, "")
		return s
	}
	return labels{Heading: t("heading"), Intro: t("intro"), Scope: t("scope"), Parameters: t("parameters"), Request: t("request"),
		Responses: t("responses"), Required: t("required"), Download: t("download")}
}

// Page serves the reference of the stable operations. It runs no script and loads nothing from outside.
func Page(w http.ResponseWriter, r *http.Request) {
	spec, err := load()
	if err != nil {
		http.Error(w, "the API description cannot be read", http.StatusInternalServerError)
		return
	}
	lang := locales.FromAcceptLanguage(r.Header.Get("Accept-Language"), locales.Default)
	dir := "ltr"
	for _, l := range locales.All() {
		if l.Code == lang && l.Dir != "" {
			dir = l.Dir
		}
	}
	var out bytes.Buffer
	if err := page.Execute(&out, struct {
		Lang, Dir string
		T         labels
		Spec      *Spec
	}{lang, dir, frame(lang), spec}); err != nil {
		http.Error(w, "the page cannot be written", http.StatusInternalServerError)
		return
	}
	headers(w, "text/html; charset=utf-8")
	w.Header().Set("Vary", "Accept-Language")
	_, _ = w.Write(out.Bytes())
}

// Style serves the style sheet of the page.
func Style(w http.ResponseWriter, _ *http.Request) {
	headers(w, "text/css; charset=utf-8")
	_, _ = w.Write(styleCSS)
}

func headers(w http.ResponseWriter, contentType string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; frame-ancestors 'none'")
}
