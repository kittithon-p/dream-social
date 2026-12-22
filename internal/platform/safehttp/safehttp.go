// Package safehttp is an SSRF-safe HTTP client for user-supplied URLs (link previews, URL imports, webhooks to
// customer endpoints). Every destination is resolved and checked before dialing: loopback, private, link-local,
// CGNAT, multicast, unspecified, documentation/benchmark ranges and cloud metadata addresses are refused for IPv4
// and IPv6 (including IPv4-mapped, NAT64 and 6to4 forms). The check runs again for every redirect and at dial time on
// the exact IP being connected to, so DNS rebinding cannot swap in an internal address after validation.
package safehttp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Defaults applied by New for zero option values.
const (
	DefaultConnectTimeout = 5 * time.Second
	DefaultTimeout        = 10 * time.Second
	DefaultMaxBodyBytes   = 2 << 20
	DefaultMaxRedirects   = 3
	DefaultUserAgent      = "DreamSocialBot/1.0 (+link preview)"
)

// ErrBlocked is wrapped by every error caused by a refused destination (scheme, credentials, port or address).
var ErrBlocked = errors.New("safehttp: destination not allowed")

// ErrTooManyRedirects is returned when a response chain exceeds Options.MaxRedirects.
var ErrTooManyRedirects = errors.New("safehttp: too many redirects")

// LookupFunc resolves a host name to IP addresses.
type LookupFunc func(ctx context.Context, host string) ([]netip.Addr, error)

// Options configures a Client. The zero value is safe for production use.
type Options struct {
	ConnectTimeout time.Duration // per dial, default 5s
	Timeout        time.Duration // whole request including redirects and body read, default 10s
	MaxBodyBytes   int64         // body cap for Get, default 2 MiB
	MaxRedirects   int           // default 3; negative disables redirects
	UserAgent      string
	// AllowPrefixes explicitly allows otherwise blocked addresses (tests, or a trusted internal service). Never put
	// user input here.
	AllowPrefixes []netip.Prefix
	// AllowAnyPort lifts the default port restriction (80 and 443 only).
	AllowAnyPort bool
	// Lookup overrides DNS resolution (tests). Defaults to net.DefaultResolver.
	Lookup LookupFunc
}

// Client performs requests to untrusted URLs. It is safe for concurrent use.
type Client struct {
	opts Options
	hc   *http.Client
}

// New returns a Client with defaults applied.
func New(opts Options) *Client {
	if opts.ConnectTimeout <= 0 {
		opts.ConnectTimeout = DefaultConnectTimeout
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	if opts.MaxBodyBytes <= 0 {
		opts.MaxBodyBytes = DefaultMaxBodyBytes
	}
	if opts.MaxRedirects == 0 {
		opts.MaxRedirects = DefaultMaxRedirects
	}
	if opts.UserAgent == "" {
		opts.UserAgent = DefaultUserAgent
	}
	if opts.Lookup == nil {
		opts.Lookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		}
	}
	c := &Client{opts: opts}
	tr := &http.Transport{
		Proxy:                 nil, // an environment proxy would bypass the address checks
		DialContext:           c.dial,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   opts.ConnectTimeout,
		ResponseHeaderTimeout: opts.Timeout,
		ExpectContinueTimeout: time.Second,
	}
	c.hc = &http.Client{Transport: tr, Timeout: opts.Timeout, CheckRedirect: c.checkRedirect}
	return c
}

// HTTPClient exposes the underlying client (for libraries that need *http.Client). It keeps every protection.
func (c *Client) HTTPClient() *http.Client { return c.hc }

// Response is a fully read, size-capped response.
type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
	Truncated  bool     // the body was longer than MaxBodyBytes and was cut
	FinalURL   *url.URL // after redirects
}

// Get fetches rawURL and reads at most MaxBodyBytes of the body.
func (c *Client) Get(ctx context.Context, rawURL string) (*Response, error) {
	u, err := ValidateURL(rawURL)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	res, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, c.opts.MaxBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("safehttp: read body: %w", err)
	}
	out := &Response{StatusCode: res.StatusCode, Header: res.Header, FinalURL: res.Request.URL}
	if int64(len(body)) > c.opts.MaxBodyBytes {
		body, out.Truncated = body[:c.opts.MaxBodyBytes], true
	}
	out.Body = body
	return out, nil
}

// Do sends req after validating its URL. The caller must close the body; reads are not capped (use Get for that).
func (c *Client) Do(req *http.Request) (*http.Response, error) {
	if err := c.checkURL(req.Context(), req.URL); err != nil {
		return nil, err
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", c.opts.UserAgent)
	}
	return c.hc.Do(req) //nolint:gosec // G704: the URL was validated by checkURL and every dial is re-checked
}

func (c *Client) checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > c.opts.MaxRedirects {
		return ErrTooManyRedirects
	}
	return c.checkURL(req.Context(), req.URL)
}

// ValidateURL accepts only absolute http(s) URLs with a host and without embedded credentials.
func ValidateURL(raw string) (*url.URL, error) {
	if len(raw) > 4096 {
		return nil, fmt.Errorf("%w: URL too long", ErrBlocked)
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: invalid URL", ErrBlocked)
	}
	return u, validateParsed(u)
}

func validateParsed(u *url.URL) error {
	switch {
	case u.Scheme != "http" && u.Scheme != "https":
		return fmt.Errorf("%w: only http and https URLs are allowed", ErrBlocked)
	case u.User != nil:
		return fmt.Errorf("%w: credentials in URL are not allowed", ErrBlocked)
	case u.Hostname() == "":
		return fmt.Errorf("%w: URL has no host", ErrBlocked)
	}
	return nil
}

func (c *Client) checkURL(ctx context.Context, u *url.URL) error {
	if err := validateParsed(u); err != nil {
		return err
	}
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	if !c.portAllowed(port) {
		return fmt.Errorf("%w: port %s is not allowed", ErrBlocked, port)
	}
	_, err := c.resolve(ctx, u.Hostname())
	return err
}

func (c *Client) portAllowed(port string) bool {
	if c.opts.AllowAnyPort {
		return true
	}
	return port == "80" || port == "443"
}

// resolve returns the host's addresses, failing when any of them is blocked (a host that resolves to a mix of public
// and private addresses is refused rather than trusted).
func (c *Client) resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	var addrs []netip.Addr
	if ip, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		addrs = []netip.Addr{ip}
	} else {
		if strings.EqualFold(strings.TrimSuffix(host, "."), "localhost") || strings.HasSuffix(strings.ToLower(strings.TrimSuffix(host, ".")), ".localhost") {
			return nil, fmt.Errorf("%w: localhost", ErrBlocked)
		}
		if addrs, err = c.opts.Lookup(ctx, host); err != nil {
			return nil, fmt.Errorf("safehttp: resolve %s: %w", host, err)
		}
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("safehttp: %s has no addresses", host)
	}
	for _, a := range addrs {
		if !c.addrAllowed(a) {
			return nil, fmt.Errorf("%w: %s resolves to a blocked address", ErrBlocked, host)
		}
	}
	return addrs, nil
}

func (c *Client) addrAllowed(a netip.Addr) bool {
	a = a.Unmap()
	for _, p := range c.opts.AllowPrefixes {
		if p.Contains(a) {
			return true
		}
	}
	return !IsBlockedIP(a)
}

// dial resolves the host itself, re-checks every address and connects to a checked IP; the dialer Control hook
// verifies the final socket address once more (defense in depth against resolver tricks).
func (c *Client) dial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if !c.portAllowed(port) {
		return nil, fmt.Errorf("%w: port %s is not allowed", ErrBlocked, port)
	}
	addrs, err := c.resolve(ctx, host)
	if err != nil {
		return nil, err
	}
	d := &net.Dialer{Timeout: c.opts.ConnectTimeout, Control: c.control}
	var lastErr error
	for _, a := range addrs {
		conn, err := d.DialContext(ctx, network, net.JoinHostPort(a.String(), port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
		if errors.Is(err, ErrBlocked) {
			return nil, err
		}
	}
	return nil, lastErr
}

func (c *Client) control(_, address string, _ syscall.RawConn) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%w: bad dial address", ErrBlocked)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !c.addrAllowed(ip) || !c.portAllowed(port) {
		return fmt.Errorf("%w: dial to %s refused", ErrBlocked, address)
	}
	return nil
}

var blockedPrefixes = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24",
		"192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24",
		"224.0.0.0/4", "240.0.0.0/4", "255.255.255.255/32",
		"::/128", "::1/128", "100::/64", "2001::/32", "2001:db8::/32", "fc00::/7", "fe80::/10", "fec0::/10", "ff00::/8",
		"fd00:ec2::254/128",
	} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

var (
	nat64   = netip.MustParsePrefix("64:ff9b::/96")
	nat64L  = netip.MustParsePrefix("64:ff9b:1::/48")
	sixTo4  = netip.MustParsePrefix("2002::/16")
	v4InV6  = netip.MustParsePrefix("::/96") // deprecated IPv4-compatible addresses
	metaV4  = netip.MustParseAddr("169.254.169.254")
	metaV6  = netip.MustParseAddr("fd00:ec2::254")
	metaGCP = netip.MustParseAddr("169.254.170.2") // ECS task metadata
)

// IsBlockedIP reports whether a must never be contacted with a user-supplied URL.
func IsBlockedIP(a netip.Addr) bool {
	if !a.IsValid() {
		return true
	}
	a = a.Unmap().WithZone("")
	if a == metaV4 || a == metaV6 || a == metaGCP {
		return true
	}
	if a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() || a.IsInterfaceLocalMulticast() ||
		a.IsMulticast() || a.IsUnspecified() {
		return true
	}
	if slices.ContainsFunc(blockedPrefixes, func(p netip.Prefix) bool { return p.Contains(a) }) {
		return true
	}
	if a.Is6() {
		b := a.As16()
		switch {
		case nat64.Contains(a), nat64L.Contains(a), v4InV6.Contains(a):
			return IsBlockedIP(netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]}))
		case sixTo4.Contains(a):
			return IsBlockedIP(netip.AddrFrom4([4]byte{b[2], b[3], b[4], b[5]}))
		}
	}
	return false
}

// PortString is a small helper for callers building URLs.
func PortString(p int) string { return strconv.Itoa(p) }
