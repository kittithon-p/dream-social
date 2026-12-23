package safehttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var loopback = []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}

func TestIsBlockedIP(t *testing.T) {
	blocked := []string{"127.0.0.1", "127.8.8.8", "10.1.2.3", "172.16.0.1", "172.31.255.255", "192.168.1.1", "169.254.169.254", "169.254.1.1",
		"100.64.0.1", "100.127.255.255", "0.0.0.0", "0.1.2.3", "224.0.0.1", "239.255.255.250", "255.255.255.255", "240.0.0.1", "192.0.2.5", "198.18.0.1",
		"::1", "::", "fe80::1", "fc00::1", "fd00:ec2::254", "ff02::1", "::ffff:127.0.0.1", "::ffff:10.0.0.1", "::ffff:169.254.169.254",
		"64:ff9b::7f00:1", "64:ff9b::a9fe:a9fe", "2002:7f00:1::", "2002:c0a8:101::1", "2001:db8::1", "::127.0.0.1", "2001::1"}
	for _, s := range blocked {
		if !IsBlockedIP(netip.MustParseAddr(s)) {
			t.Errorf("%s should be blocked", s)
		}
	}
	allowed := []string{"8.8.8.8", "1.1.1.1", "93.184.216.34", "172.32.0.1", "100.128.0.1", "2606:4700:4700::1111", "::ffff:8.8.8.8", "64:ff9b::808:808", "2002:808:808::1"}
	for _, s := range allowed {
		if IsBlockedIP(netip.MustParseAddr(s)) {
			t.Errorf("%s should be allowed", s)
		}
	}
}

func TestValidateURL(t *testing.T) {
	for _, raw := range []string{"ftp://example.com/x", "file:///etc/passwd", "gopher://x", "https://user:pass@example.com/", "https:///nohost", "javascript:alert(1)", "//example.com"} {
		if _, err := ValidateURL(raw); !errors.Is(err, ErrBlocked) {
			t.Errorf("%s: err = %v, want ErrBlocked", raw, err)
		}
	}
	if _, err := ValidateURL("https://www.sunnybooks.example/tcas?x=1"); err != nil {
		t.Fatal(err)
	}
}

func TestLoopbackBlockedByDefault(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1) }))
	defer srv.Close()
	c := New(Options{})
	if _, err := c.Get(context.Background(), srv.URL); !errors.Is(err, ErrBlocked) {
		t.Fatalf("err = %v, want ErrBlocked", err)
	}
	// Even with any port allowed the loopback address itself is refused.
	c = New(Options{AllowAnyPort: true})
	for _, u := range []string{srv.URL, strings.Replace(srv.URL, "127.0.0.1", "localhost", 1), strings.Replace(srv.URL, "127.0.0.1", "[::ffff:127.0.0.1]", 1),
		"http://169.254.169.254/latest/meta-data/", "http://[fd00:ec2::254]/", "http://10.0.0.1/", "http://0.0.0.0:" + srv.URL[strings.LastIndex(srv.URL, ":")+1:]} {
		if _, err := c.Get(context.Background(), u); !errors.Is(err, ErrBlocked) {
			t.Errorf("%s: err = %v, want ErrBlocked", u, err)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("blocked server was contacted %d times", hits.Load())
	}
}

func TestDefaultPortRestriction(t *testing.T) {
	c := New(Options{AllowPrefixes: loopback})
	if _, err := c.Get(context.Background(), "http://127.0.0.1:6379/"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("non-web port: err = %v", err)
	}
}

func TestRedirectToPrivateBlocked(t *testing.T) {
	var internalHits atomic.Int32
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { internalHits.Add(1) }))
	defer internal.Close()
	targets := []string{"http://169.254.169.254/latest/meta-data/iam", "http://10.0.0.5/", "http://[::1]:" + internal.URL[strings.LastIndex(internal.URL, ":")+1:] + "/",
		"http://localhost:" + internal.URL[strings.LastIndex(internal.URL, ":")+1:] + "/", "file:///etc/passwd"}
	for _, target := range targets {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target, http.StatusFound) }))
		c := New(Options{AllowPrefixes: loopback, AllowAnyPort: true})
		_, err := c.Get(context.Background(), srv.URL)
		srv.Close()
		if !errors.Is(err, ErrBlocked) {
			t.Errorf("redirect to %s: err = %v, want ErrBlocked", target, err)
		}
	}
	if internalHits.Load() != 0 {
		t.Fatal("internal server reached through a redirect")
	}
}

func TestRedirectLimit(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, srv.URL+r.URL.Path+"x", http.StatusFound)
	}))
	defer srv.Close()
	c := New(Options{AllowPrefixes: loopback, AllowAnyPort: true})
	if _, err := c.Get(context.Background(), srv.URL+"/"); !errors.Is(err, ErrTooManyRedirects) {
		t.Fatalf("err = %v, want ErrTooManyRedirects", err)
	}
}

// TestDNSRebindingBlockedAtDial: the first resolution (URL check) returns a public address, the second (dial) returns
// loopback. The dial-time check must refuse it.
func TestDNSRebindingBlockedAtDial(t *testing.T) {
	var hits, lookups atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1) }))
	defer srv.Close()
	port := srv.URL[strings.LastIndex(srv.URL, ":")+1:]
	c := New(Options{AllowAnyPort: true, Lookup: func(context.Context, string) ([]netip.Addr, error) {
		if lookups.Add(1) == 1 {
			return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
		}
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}})
	if _, err := c.Get(context.Background(), "http://rebind.example:"+port+"/"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("err = %v, want ErrBlocked", err)
	}
	if hits.Load() != 0 || lookups.Load() < 2 {
		t.Fatalf("hits=%d lookups=%d", hits.Load(), lookups.Load())
	}
	// A host resolving to a mix of public and private addresses is refused.
	c = New(Options{Lookup: func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("10.0.0.1")}, nil
	}})
	if _, err := c.Get(context.Background(), "https://mixed.example/"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("mixed: err = %v", err)
	}
}

func TestBodyCapAndTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			time.Sleep(500 * time.Millisecond)
		}
		_, _ = fmt.Fprint(w, strings.Repeat("a", 5000))
	}))
	defer srv.Close()
	c := New(Options{AllowPrefixes: loopback, AllowAnyPort: true, MaxBodyBytes: 1000, Timeout: 200 * time.Millisecond})
	res, err := c.Get(context.Background(), srv.URL+"/")
	if err != nil || len(res.Body) != 1000 || !res.Truncated {
		t.Fatalf("res=%v err=%v", res, err)
	}
	if _, err := c.Get(context.Background(), srv.URL+"/slow"); err == nil {
		t.Fatal("expected timeout")
	}
}

func TestPreviewParsesOpenGraph(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<html><head><title> TCAS69 รอบ 3 </title><meta property="og:title" content="เปิดรับสมัคร TCAS69">`+
			`<meta name="description" content="fallback"><meta property="og:description" content="สรุปกำหนดการ">`+
			`<meta property="og:image" content="/img/cover.jpg"><meta property="og:site_name" content="SunnyBooks"></head><body>x</body></html>`)
	}))
	defer srv.Close()
	c := New(Options{AllowPrefixes: loopback, AllowAnyPort: true})
	p, err := c.Preview(context.Background(), srv.URL+"/news/1")
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "เปิดรับสมัคร TCAS69" || p.Description != "สรุปกำหนดการ" || p.ImageURL != srv.URL+"/img/cover.jpg" || p.SiteName != "SunnyBooks" {
		t.Fatalf("preview = %+v", p)
	}
	if ParseOpenGraph([]byte(`<title>Only title</title><meta property="og:image" content="javascript:alert(1)">`), nil).ImageURL != "" {
		t.Fatal("non-http image URL accepted")
	}
}
