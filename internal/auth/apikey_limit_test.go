package auth

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
)

func TestAPIKeyLimitTellsTheCallerWhereItStands(t *testing.T) {
	s := &Service{Limiter: ratelimit.NewMemory(), Cfg: &config.Config{APIKeyRateLimit: 2}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for i, want := range []string{"1", "0"} {
		h := http.Header{}
		if err := s.limitAPIKey(context.Background(), "k", h); err != nil {
			t.Fatal(i, err)
		}
		if h.Get("RateLimit-Limit") != "2" || h.Get("RateLimit-Remaining") != want || h.Get("RateLimit-Reset") == "" {
			t.Fatal(i, h)
		}
	}
	h := http.Header{}
	if err := s.limitAPIKey(context.Background(), "k", h); err == nil || h.Get("RateLimit-Remaining") != "0" {
		t.Fatal("the third request passed", h)
	}
	if err := s.limitAPIKey(context.Background(), "other", http.Header{}); err != nil {
		t.Fatal("keys share a limit", err)
	}
}
