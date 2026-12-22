package httpx_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/kittithon-p/dream-social/internal/platform/httpx"
)

func TestUnknownProxyIsReportedOnce(t *testing.T) {
	var log bytes.Buffer
	h := httpx.RequestContext(slog.New(slog.NewTextHandler(&log, nil)), []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")})(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	send := func(remote string) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = remote
		req.Header.Set("X-Forwarded-For", "203.0.113.5")
		h.ServeHTTP(httptest.NewRecorder(), req)
	}
	send("10.1.2.3:80")
	if log.Len() != 0 {
		t.Fatalf("a trusted proxy was reported: %s", &log)
	}
	send("172.18.0.5:80")
	send("172.18.0.5:80")
	if n := strings.Count(log.String(), "TRUSTED_PROXIES"); n != 1 {
		t.Fatalf("warned %d times, want once: %s", n, &log)
	}
}
