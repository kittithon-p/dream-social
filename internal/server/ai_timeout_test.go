package server_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/ai"
	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/platform/metrics"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/server"
)

// An AI answer that takes longer than the request timeout and the write timeout still reaches the caller, is charged
// once and completes its idempotency key, through the whole router with metrics on.
func TestSlowAIAnswerOutlivesRequestTimeout(t *testing.T) {
	const requestTimeout, writeTimeout, modelDelay = 2 * time.Second, 2500 * time.Millisecond, 4 * time.Second
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		time.Sleep(modelDelay)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":2}}`)
	}))
	t.Cleanup(model.Close)
	modelURL, _ := url.Parse(model.URL)

	base := newEnv(t) // database and keys; the router under test is built below
	appURL, _ := url.Parse("http://app.test")
	key := base.keys
	svc := ai.NewWithAllowlist(base.pool, key, nil, []string{modelURL.Host})
	svc.CallTimeout = 20 * time.Second
	cfg := &config.Config{Env: config.EnvTest, AppURL: appURL, SessionTTL: time.Hour, SessionIdleTTL: time.Hour, AuditRetention: time.Hour}
	srv := httptest.NewUnstartedServer(server.New(server.Deps{Cfg: cfg, Pool: base.pool, Keys: key, Limiter: ratelimit.NewMemory(),
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Version: "test", Metrics: metrics.New("test"), AI: svc, RequestTimeout: requestTimeout}))
	srv.Config.WriteTimeout = writeTimeout
	srv.Start()
	t.Cleanup(srv.Close)
	e := &env{t: t, pool: base.pool, keys: key, srv: srv}

	// Sign-in and setup use the normal server: hashing a password may take longer than the short timeouts under test.
	_, ws := base.createUser("owner@example.com", "Owner", "Studio")
	signedIn := base.login("owner@example.com", testPassword)
	c := e.client()
	c.hc.Jar = signedIn.hc.Jar
	// Fresh connections only: net/http silently re-sends a request with an Idempotency-Key when a reused connection is
	// cut, which would turn a lost answer into a replayed one and hide the failure.
	c.hc.Transport = &http.Transport{DisableKeepAlives: true}
	brand := data[map[string]any](t, signedIn.do("POST", wsPath(ws, "/brands"), map[string]any{"name": "Brand", "ai_settings": map[string]any{"monthly_budget_usd": 1}}).expect(t, 201))["id"]
	c.do("POST", wsPath(ws, "/ai/providers"), map[string]any{"provider": "openai_compatible", "name": "local", "base_url": model.URL, "default_model": "m",
		"is_default": true, "models": []any{map[string]any{"name": "m", "input_usd_per_mtok": 1, "output_usd_per_mtok": 1}}}).expect(t, 201)

	body := map[string]any{"brand_id": brand, "task": "caption", "text": "a new post"}
	for range 2 { // the retry is answered from the completed key, without a second paid call
		start := time.Now()
		out := data[ai.Result](t, c.do("POST", wsPath(ws, "/ai/generate"), body, "Idempotency-Key", "slow-answer-000001").expect(t, 200))
		if out.Text != "hello" {
			t.Fatalf("result = %+v after %s", out, time.Since(start))
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("model calls = %d", calls.Load())
	}
}
