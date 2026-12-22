package httpx_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kittithon-p/dream-social/internal/platform/httpx"
)

func rateKey(t *testing.T, remote string) string {
	t.Helper()
	var key string
	h := httpx.RequestContext(slog.New(slog.NewTextHandler(io.Discard, nil)), nil)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { key = httpx.RateKey(r.Context()) }))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = remote
	h.ServeHTTP(httptest.NewRecorder(), req)
	return key
}

func TestRateKeyGroupsIPv6ByPrefix(t *testing.T) {
	a, b := rateKey(t, "[2001:db8:1:2::1]:5000"), rateKey(t, "[2001:db8:1:2:ffff:ffff:ffff:ffff]:5000")
	if a != b {
		t.Fatalf("one /64 has two keys: %s, %s", a, b)
	}
	if c := rateKey(t, "[2001:db8:1:3::1]:5000"); c == a {
		t.Fatalf("two /64 networks share the key %s", c)
	}
	if v4 := rateKey(t, "[::ffff:192.0.2.7]:5000"); v4 != "192.0.2.7" {
		t.Fatalf("mapped IPv4 key = %s", v4)
	}
}
