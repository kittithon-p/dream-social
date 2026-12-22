package tracing

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

// ExportTimeout bounds one delivery to a collector or error tracker.
const ExportTimeout = 2 * time.Second

var errPlainPublic = errors.New("plain http is only allowed to a private or local address; use https")

// ExporterClient is the HTTP client for telemetry leaving the server: it never follows a redirect, and over plain http
// it only connects to private or local addresses (a collector next to the service). The address is checked when the
// connection is made, so a name that later resolves to a public address is refused too.
func ExporterClient(endpoint string) (*http.Client, error) {
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("not an http(s) address") // the value may hold a key: do not repeat it
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if u.Scheme == "http" {
		if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !local(ip) {
			return nil, errPlainPublic
		}
		transport.Proxy = nil
		transport.DialContext = (&net.Dialer{Timeout: ExportTimeout, Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !local(ap.Addr()) {
				return errPlainPublic
			}
			return nil
		}}).DialContext
	}
	return &http.Client{Transport: transport, Timeout: ExportTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}

var sharedRange = netip.MustParsePrefix("100.64.0.0/10")

func local(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || sharedRange.Contains(ip)
}
