package auth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// The same tricks as apps/web/tests/safe-path.test.ts, plus the one http.Redirect's own cleaning made possible.
var redirectTricks = []string{
	"//evil.example", "///evil.example", "/\t/evil.example", "/\n/evil.example", "/\r/evil.example", "/\x00/evil.example",
	"\t//evil.example", "/\\evil.example", "/\\/evil.example", "\\/evil.example", "/..//evil.example", "/.//evil.example",
	"/brands/..//evil.example", "/%2e%2e//evil.example", "https://evil.example", "HTTPS:evil.example", "javascript:alert(1)",
	"evil.example", " /dashboard", "/a/../\\evil.example",
}

// location is the header the browser receives for a redirect to the checked value.
func location(value string) string {
	w := httptest.NewRecorder()
	http.Redirect(w, httptest.NewRequest(http.MethodGet, "/api/v1/auth/google/callback", nil), SafeRedirect(value), http.StatusFound)
	return w.Header().Get("Location")
}

func TestSafeRedirectNeverLeavesTheSite(t *testing.T) {
	base, _ := url.Parse("https://app.example")
	for _, trick := range redirectTricks {
		got := location(trick)
		if got != "/dashboard" {
			t.Errorf("%q redirects to %q", trick, got)
		}
		if to, err := base.Parse(got); err != nil || to.Host != base.Host {
			t.Errorf("%q leaves the site: %q", trick, got)
		}
	}
}

func TestSafeRedirectKeepsOrdinaryPaths(t *testing.T) {
	for value, want := range map[string]string{
		"/brands/1?tab=ai#x":              "/brands/1?tab=ai#x",
		"/a/../b?u=https://other.example": "/b?u=https://other.example",
		"/%2F%2Fevil.example":             "/%2F%2Fevil.example",
		"/posts/":                         "/posts/",
	} {
		if got := location(value); got != want {
			t.Errorf("%q = %q, want %q", value, got, want)
		}
	}
}
