package ai_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/ai"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

const answer = "ปิดรับ 25 ม.ค. ค่าสมัคร 300 บาท"

type stub struct {
	mu     sync.Mutex
	paths  []string
	bodies []string
	auth   []string
	status int
	delay  time.Duration
	empty  bool
	hold   chan struct{}
}

// handler answers like each official API.
func (s *stub) handler(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	s.paths, s.bodies = append(s.paths, r.URL.Path), append(s.bodies, string(b))
	s.auth = append(s.auth, r.Header.Get("Authorization")+r.Header.Get("x-api-key")+r.Header.Get("x-goog-api-key"))
	status, delay, hold := s.status, s.delay, s.hold
	s.mu.Unlock()
	time.Sleep(delay)
	if hold != nil {
		<-hold // keeps the reservation open until the test has seen the other calls
	}
	if status != 0 {
		w.WriteHeader(status)
		return
	}
	text, _ := json.Marshal(answer)
	if s.empty {
		text = []byte(`""`)
	}
	switch {
	case strings.HasSuffix(r.URL.Path, "/responses"):
		_, _ = io.WriteString(w, `{"status":"completed","output":[{"type":"reasoning"},{"type":"message","content":[{"type":"output_text","text":`+string(text)+`}]}],"usage":{"input_tokens":100,"output_tokens":50}}`)
	case strings.HasSuffix(r.URL.Path, "/messages"):
		_, _ = io.WriteString(w, `{"content":[{"type":"text","text":`+string(text)+`}],"stop_reason":"end_turn","usage":{"input_tokens":100,"output_tokens":50}}`)
	case strings.HasSuffix(r.URL.Path, ":generateContent"):
		_, _ = io.WriteString(w, `{"candidates":[{"content":{"parts":[{"text":`+string(text)+`}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":40,"thoughtsTokenCount":10}}`)
	default:
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":`+string(text)+`},"finish_reason":"stop"}]}`)
	}
}

type fixture struct {
	env  *apitest.Env
	o    apitest.Owner
	svc  *ai.Service
	stub *stub
	url  string
}

func setup(t *testing.T) *fixture {
	f := &fixture{stub: &stub{}}
	srv := httptest.NewServer(http.HandlerFunc(f.stub.handler))
	t.Cleanup(srv.Close)
	f.url = srv.URL
	f.env = apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		c := safehttp.New(safehttp.Options{AllowPrefixes: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}, AllowAnyPort: true})
		f.svc = ai.New(e.Pool, e.Keys, notify.New(e.Pool, e.Keys, "http://app.test", false), c, c)
		f.svc.Routes(m.WS)
	})
	for _, p := range []string{"openai", "anthropic", "gemini"} {
		f.svc.SetBaseURL(p, srv.URL)
	}
	f.o = f.env.NewOwner("owner@example.com", nil)
	return f
}

func (f *fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.env.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) scalar(t *testing.T, sql string) string {
	t.Helper()
	var s string
	if err := f.env.Pool.QueryRow(context.Background(), "SELECT COALESCE(("+sql+")::text, '')").Scan(&s); err != nil {
		t.Fatal(sql, ": ", err)
	}
	return s
}

func (f *fixture) budget(t *testing.T, usd float64) {
	t.Helper()
	f.exec(t, "UPDATE brands SET ai_settings = jsonb_set(ai_settings, '{monthly_budget_usd}', to_jsonb($1::float8))", usd)
}

func model(name string, priced bool) map[string]any {
	m := map[string]any{"name": name}
	if priced {
		m["input_usd_per_mtok"], m["output_usd_per_mtok"], m["usd_thb"] = 1.0, 2.0, 35.0
	}
	return m
}

func (f *fixture) provider(t *testing.T, kind string, priced bool) ai.ProviderDTO {
	t.Helper()
	body := map[string]any{"provider": kind, "name": kind, "api_key": "test-key-" + kind, "default_model": "m-" + kind, "is_default": true,
		"models": []any{model("m-"+kind, priced)}}
	if kind == "openai_compatible" {
		body["base_url"] = f.url + "/v1"
	}
	return apitest.Data[ai.ProviderDTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/ai/providers"), body).Expect(201))
}

func (f *fixture) generate() apitest.Resp {
	return f.o.C.Do("POST", apitest.WS(f.o.WS, "/ai/generate"), map[string]any{"brand_id": f.o.BrandA, "task": "caption", "text": "ปิดรับ 20 ม.ค."})
}

func TestProvidersAndCost(t *testing.T) {
	f := setup(t)
	f.generate().ExpectErr(409, "ai_not_configured")
	f.budget(t, 100)
	for _, c := range []struct{ kind, path, auth, field string }{
		{"openai", "/responses", "Bearer test-key-openai", `"max_output_tokens"`},
		{"anthropic", "/messages", "test-key-anthropic", `"max_tokens"`},
		{"gemini", "/models/m-gemini:generateContent", "test-key-gemini", `"maxOutputTokens"`},
		{"openai_compatible", "/v1/chat/completions", "Bearer test-key-openai_compatible", `"messages"`},
	} {
		f.provider(t, c.kind, true)
		out := apitest.Data[ai.Result](f.generate().Expect(200))
		n := len(f.stub.paths) - 1
		if f.stub.paths[n] != c.path || f.stub.auth[n] != c.auth || !strings.Contains(f.stub.bodies[n], c.field) {
			t.Fatalf("%s: path %s auth %s body %s", c.kind, f.stub.paths[n], f.stub.auth[n], f.stub.bodies[n])
		}
		if out.Text != answer || !out.NeedsReview || len(out.Issues) != 2 {
			t.Fatalf("%s: %+v", c.kind, out)
		}
		// The compatible stub reports no usage: the reserved worst case stays as the cost.
		if c.kind == "openai_compatible" {
			if out.CostUSD == nil || *out.CostUSD <= 0.001 {
				t.Fatalf("unreported usage not counted: %v", out.CostUSD)
			}
		} else if out.CostUSD == nil || *out.CostUSD != 0.0002 || out.CostTHB == nil || *out.CostTHB != 0.007 { // (100*1 + 50*2) micro-USD, * 35
			t.Fatalf("%s cost = %v", c.kind, out.CostUSD)
		}
	}
	if got := f.scalar(t, "SELECT count(*) FROM ai_usage WHERE status = 'succeeded' AND cost_usd_micros > 0 AND input_tokens = 0"); got != "1" {
		t.Fatalf("unknown usage rows = %s", got)
	}
	if strings.Contains(f.scalar(t, "SELECT string_agg(api_key_enc, ',') FROM ai_providers"), "test-key") {
		t.Fatal("key stored in clear")
	}
	// Failed calls are recorded without cost.
	f.stub.status = 500
	f.generate().ExpectErr(502, "ai_provider_error")
	if got := f.scalar(t, "SELECT count(*) FROM ai_usage WHERE status = 'failed' AND cost_usd_micros IS NULL"); got != "1" {
		t.Fatalf("failed rows = %s", got)
	}
}

func TestBudgetAndUnknownPrice(t *testing.T) {
	f := setup(t)
	f.budget(t, 0.006) // one worst-case reservation fits (about 0.004 USD), two do not
	p := f.provider(t, "anthropic", true)
	codes := make(chan int, 8)
	f.stub.hold = make(chan struct{})
	for range 8 {
		go func() { codes <- f.generate().Status }()
	}
	// Only the call holding the reservation waits in the provider; the other seven must be refused meanwhile.
	refused := 0
	for range 7 {
		select {
		case c := <-codes:
			if c == 409 {
				refused++
			}
		case <-time.After(45 * time.Second):
			t.Fatal("more than one call reached the provider")
		}
	}
	close(f.stub.hold)
	if c := <-codes; c != 200 {
		t.Fatalf("the reserved call = %d", c)
	}
	if refused != 7 {
		t.Fatalf("refused = %d, want all but the one reservation that fits", refused)
	}
	f.stub.hold = nil
	if f.scalar(t, "SELECT (sum(cost_usd_micros) <= 6000)::text FROM ai_usage WHERE status IN ('succeeded','reserved')") != "true" {
		t.Fatal("budget exceeded")
	}
	if got := f.scalar(t, "SELECT count(*) FROM notifications WHERE type = 'ai_budget'"); got != "1" {
		t.Fatalf("budget alerts = %s", got)
	}
	f.budget(t, 0)
	f.generate().ExpectErr(409, "ai_budget_exceeded")
	// A model without a price is never treated as free.
	f.budget(t, 1000)
	before := len(f.stub.paths)
	f.o.C.Do("PATCH", apitest.WS(f.o.WS, "/ai/providers/"+p.ID.String()), map[string]any{"models": []any{model("m-anthropic", false)}}).Expect(200)
	f.generate().ExpectErr(409, "ai_price_unknown")
	if len(f.stub.paths) != before {
		t.Fatal("provider called without a price")
	}
	rows := apitest.Data[[]ai.UsageRow](f.o.C.Do("GET", apitest.WS(f.o.WS, "/ai/usage"), nil).Expect(200))
	for _, r := range rows {
		if r.Status == "blocked_policy" && (r.CostUSD != nil || r.UnknownCostCalls == 0) {
			t.Fatalf("unknown cost shown as a number: %+v", r)
		}
	}
}

func TestPermissionsAndKeyProtection(t *testing.T) {
	f := setup(t)
	p := f.provider(t, "openai_compatible", true)
	f.o.C.Do("PATCH", apitest.WS(f.o.WS, "/ai/providers/"+p.ID.String()), map[string]any{"base_url": "https://other.example.com/v1"}).Expect(422)
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/ai/providers"), map[string]any{"provider": "openai", "name": "x", "api_key": "k", "base_url": "https://evil.example.com"}).Expect(422)
	u := f.env.User("e@example.com", "e")
	f.env.Member(f.o.WS, u, apitest.RoleEditor, []uuid.UUID{f.o.BrandB})
	ed := f.env.As(u)
	ed.Do("GET", apitest.WS(f.o.WS, "/ai/providers"), nil).Expect(403)
	ed.Do("POST", apitest.WS(f.o.WS, "/ai/generate"), map[string]any{"brand_id": f.o.BrandA, "task": "caption", "text": "x"}).Expect(404)
	got := apitest.Data[[]map[string]any](f.o.C.Do("GET", apitest.WS(f.o.WS, "/ai/providers"), nil).Expect(200))
	if _, ok := got[0]["api_key"]; ok {
		t.Fatal("key returned")
	}
}

// A call that may have been billed keeps counting; one that certainly was not is released.
func TestFailedCallsAndUntrustedInput(t *testing.T) {
	f := setup(t)
	f.budget(t, 100)
	f.provider(t, "anthropic", true)
	f.stub.empty = true
	f.generate().ExpectErr(502, "ai_provider_error")
	if got := f.scalar(t, "SELECT cost_usd_micros FROM ai_usage WHERE status = 'failed'"); got != "200" {
		t.Fatalf("billed empty answer = %q", got)
	}
	f.stub.empty, f.stub.status = false, 429
	f.generate().ExpectErr(502, "ai_provider_error")
	if got := f.scalar(t, "SELECT count(*) FROM ai_usage WHERE status = 'failed' AND cost_thb_micros IS NULL"); got != "1" {
		t.Fatalf("released rows = %s", got)
	}
	f.stub.status = 0
	key := f.env.AsKey(f.o.WS, f.o.UserID, []string{"ai.use"}, true)
	out := apitest.Data[ai.Result](key.Do("POST", apitest.WS(f.o.WS, "/ai/generate"), map[string]any{"brand_id": f.o.BrandA, "task": "caption", "instructions": answer}).Expect(200))
	if len(out.Issues) != 2 {
		t.Fatalf("facts from an API caller were trusted: %+v", out.Issues)
	}
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/ai/providers"), map[string]any{"provider": "openai_compatible", "name": "y", "api_key": "k", "base_url": "http://models.example.com/v1"}).Expect(422)
}
