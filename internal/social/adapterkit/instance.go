package adapterkit

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
)

// Mastodon instances and Bluesky PDS hosts come from users, so they are only reached through safehttp.

// SafeClient returns the SSRF-safe HTTP client for user-supplied hosts.
func SafeClient(timeout time.Duration) *http.Client {
	return safehttp.New(safehttp.Options{Timeout: timeout}).HTTPClient()
}

// InstanceURL normalizes a user-supplied server ("mastodon.social" or "https://mastodon.social/") to
// "https://host". Anything but a bare public https host is refused.
func InstanceURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || !strings.Contains(u.Hostname(), ".") ||
		strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", Permanent("instance_url_invalid", "enter a server address such as https://mastodon.social", nil)
	}
	return "https://" + strings.ToLower(u.Hostname()), nil
}
