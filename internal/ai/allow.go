package ai

import (
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/platform/security"
)

// Allowlist names private model servers the deployment trusts (AI_ALLOWED_PRIVATE_HOSTS). An entry is a host name,
// "host:port", an IP address or a CIDR block. An empty list allows no private address.
type Allowlist struct {
	hosts    map[string]bool
	prefixes []netip.Prefix
}

// ParseAllowlist reads the entries; blank ones are ignored.
func ParseAllowlist(entries []string) Allowlist {
	a := Allowlist{hosts: map[string]bool{}}
	for _, e := range entries {
		e = strings.ToLower(strings.TrimSpace(e))
		if p, err := netip.ParsePrefix(e); err == nil {
			a.prefixes = append(a.prefixes, p.Masked())
		} else if ip, err := netip.ParseAddr(e); err == nil {
			a.prefixes = append(a.prefixes, netip.PrefixFrom(ip, ip.BitLen()))
		} else if e != "" {
			a.hosts[e] = true
		}
	}
	return a
}

// Allows reports that hostport ("host" or "host:port") is listed.
func (a Allowlist) Allows(hostport string) bool {
	hostport = strings.ToLower(hostport)
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	if a.hosts[hostport] || a.hosts[host] {
		return true
	}
	ip, err := netip.ParseAddr(strings.Trim(host, "[]"))
	if err != nil {
		return false
	}
	for _, p := range a.prefixes {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// allowTransport connects directly to listed servers and applies the SSRF protection to every other address.
type allowTransport struct {
	list          Allowlist
	direct, guard http.RoundTripper
}

func (t allowTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if t.list.Allows(r.URL.Host) {
		return t.direct.RoundTrip(r)
	}
	return t.guard.RoundTrip(r)
}

// NewWithAllowlist builds the service for a deployment: official providers use the protected client, and
// openai_compatible or local servers may additionally be any of the listed private hosts.
func NewWithAllowlist(pool *pgxpool.Pool, keys *security.Keyring, notifier *notify.Notifier, entries []string) *Service {
	s := New(pool, keys, notifier, nil, nil)
	s.allowed = ParseAllowlist(entries)
	direct := http.DefaultTransport.(*http.Transport).Clone()
	direct.Proxy = nil
	local := *s.local
	local.Transport = allowTransport{list: s.allowed, direct: direct, guard: safehttp.New(safehttp.Options{Timeout: callTimeout}).HTTPClient().Transport}
	s.local = &local
	return s
}
