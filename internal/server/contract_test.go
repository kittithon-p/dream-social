package server_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"gopkg.in/yaml.v3"

	"github.com/kittithon-p/dream-social/api"
	"github.com/kittithon-p/dream-social/internal/ai"
	"github.com/kittithon-p/dream-social/internal/automation"
	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/platform/metrics"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/server"
	"github.com/kittithon-p/dream-social/internal/tcas"
)

// TestOpenAPICoversEveryRoute keeps api/openapi.yaml and the chi route tree in lock-step (API contract test).
func TestOpenAPICoversEveryRoute(t *testing.T) {
	var doc struct {
		OpenAPI string                          `yaml:"openapi"`
		Paths   map[string]map[string]yaml.Node `yaml:"paths"`
	}
	if err := yaml.Unmarshal(api.OpenAPI, &doc); err != nil {
		t.Fatalf("openapi.yaml does not parse: %v", err)
	}
	if !strings.HasPrefix(doc.OpenAPI, "3.1") {
		t.Fatalf("openapi version %q", doc.OpenAPI)
	}
	documented := map[string]bool{}
	for path, ops := range doc.Paths {
		for method := range ops {
			if method == "parameters" {
				continue
			}
			documented[strings.ToUpper(method)+" "+path] = true
		}
	}
	key, _ := security.NewKeyring(map[string][]byte{"v1": make([]byte, 32)}, "v1")
	appURL, _ := url.Parse("http://app.test")
	cfg := &config.Config{AppURL: appURL, SessionTTL: time.Hour, SessionIdleTTL: time.Hour}
	h := server.New(server.Deps{Cfg: cfg, Pool: &pgxpool.Pool{}, Keys: key, Limiter: ratelimit.NewMemory(), Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Metrics: metrics.New("test"),
		TCAS: tcas.New(&pgxpool.Pool{}, nil, nil, nil), AI: ai.New(&pgxpool.Pool{}, key, nil, nil, nil),
		Automation: automation.New(&pgxpool.Pool{}, key, nil, nil, nil, nil)} /* optional modules are documented too */)
	var routed []string
	err := chi.Walk(h.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		route = strings.TrimSuffix(strings.ReplaceAll(route, "/*", ""), "/")
		if route == "" {
			route = "/"
		}
		routed = append(routed, method+" "+route)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(routed) < 40 {
		t.Fatalf("walked only %d routes; route tree not inspected correctly", len(routed))
	}
	for _, r := range routed {
		if !documented[r] {
			t.Errorf("route %s is not documented in api/openapi.yaml", r)
		}
	}
	for d := range documented {
		if !slices.Contains(routed, d) {
			t.Errorf("documented operation %s has no route", d)
		}
	}
}
