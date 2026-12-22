package auth

import (
	"net/url"
	"path"
	"strings"
	"unicode"
)

// SafeRedirect is the check for a path that came from outside (the ?redirect= parameter), the server side of
// apps/web/lib/safe-path.ts. It accepts only a path on this site and returns it already cleaned, so that http.Redirect
// cannot turn an accepted value into another one; anything else becomes /dashboard.
func SafeRedirect(p string) string {
	const fallback = "/dashboard"
	// Browsers read a backslash as a slash and drop tabs and newlines before reading a URL.
	if !strings.HasPrefix(p, "/") || strings.ContainsRune(p, '\\') || strings.ContainsFunc(p, unicode.IsControl) {
		return fallback
	}
	u, err := url.Parse(p)
	// An empty segment is how "//host" survives normalisation ("/..//host"); no page of the app has one.
	if err != nil || u.Host != "" || u.Scheme != "" || strings.Contains(u.EscapedPath(), "//") {
		return fallback
	}
	clean := path.Clean(u.EscapedPath())
	if strings.HasSuffix(u.EscapedPath(), "/") && clean != "/" {
		clean += "/"
	}
	if u.RawQuery != "" {
		clean += "?" + u.RawQuery
	}
	if u.Fragment != "" {
		clean += "#" + u.EscapedFragment()
	}
	return clean
}
