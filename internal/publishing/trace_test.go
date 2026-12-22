package publishing

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"

	"github.com/kittithon-p/dream-social/internal/platform/tracing"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

type collectorStub struct {
	mu     sync.Mutex
	bodies [][]byte
}

func (c *collectorStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	c.mu.Lock()
	c.bodies = append(c.bodies, raw)
	c.mu.Unlock()
	w.Header().Set("Content-Type", "application/x-protobuf")
}

// Everything that reaches the collector while a post goes from the API to the platform is inspected: one trace, only
// listed names and attributes, and none of the things a person or a platform wrote.
func TestTraceFollowsAPostAndCarriesNothingPrivate(t *testing.T) {
	stubProv := &stubProvider{key: social.TikTok, publishErr: &social.Error{Kind: social.Permanent,
		Code: "CANARY code with text", Message: "CANARY platform said canary@example.com https://cdn.example/x?sig=CANARY"}}
	e := newEnv(t, Options{RealPublishingEnabled: true}, stubProv)

	stub := &collectorStub{}
	srv := httptest.NewServer(stub)
	defer srv.Close()
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "owner=CANARY-resource")
	env := map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": srv.URL, "SENTRY_ENVIRONMENT": "test"}
	shutdown, err := tracing.Setup(context.Background(), func(k string) string { return env[k] }, "api", "v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer shutdown()

	acct := e.account(social.TikTok, "live")
	if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, acct.ID, "oauth2", social.Credential{AccessToken: "CANARY-token"}); err != nil {
		t.Fatal(err)
	}
	spec := e.spec(acct)
	spec.Caption = "CANARY caption canary@example.com 203.0.113.9"
	p := e.f.Post(t, spec)

	router := chi.NewRouter()
	router.Use(tracing.Middleware)
	router.Post("/api/v1/posts/{postID}/publish-now", func(w http.ResponseWriter, r *http.Request) {
		if err := e.tx(func(q *store.Queries) error {
			_, err := e.eng.PublishNow(r.Context(), q, ScheduleInput{WorkspaceID: p.Post.WorkspaceID, BrandID: p.Post.BrandID,
				PostID: p.Post.ID, ActorType: "user", ActorUserID: &e.f.UserID})
			return err
		}); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusAccepted)
	})
	call := func(method, target string) {
		req := httptest.NewRequest(method, target, strings.NewReader("CANARY body"))
		for k, v := range map[string]string{"X-Request-ID": "CANARY-request", "Authorization": "Bearer CANARY", "Cookie": "s=CANARY",
			"Traceparent": "00-11111111111111111111111111111111-2222222222222222-01", "Tracestate": "v=CANARY", "Baggage": "u=CANARY"} {
			req.Header.Set(k, v)
		}
		router.ServeHTTP(httptest.NewRecorder(), req)
	}
	call(http.MethodPost, "/api/v1/posts/"+p.Post.ID.String()+"/publish-now?token=CANARY&email=canary@example.com")
	call("CANARYMETHOD", "/CANARY-unknown-path")

	e.f.Exec(t, "UPDATE publishing_jobs SET run_at = now() - interval '1 second'")
	queue := &fakeQueue{}
	if n, err := e.eng.Dispatch(e.ctx, queue); err != nil || n != 1 {
		t.Fatalf("dispatch: %d %v", n, err)
	}
	if err := e.eng.ProcessJob(e.ctx, queue.take()[0]); err != nil {
		t.Fatal(err)
	}
	shutdown()

	host, _ := os.Hostname()
	allowed := []string{"http.request.method", "http.route", "http.response.status_code", "error.type", "dreamsocial.workspace_id",
		"dreamsocial.post_id", "dreamsocial.target_id", "dreamsocial.job_id", "dreamsocial.kind", "dreamsocial.provider",
		"dreamsocial.attempt", "dreamsocial.outcome", "dreamsocial.error_code", "dreamsocial.event_id", "dreamsocial.topic"}
	spans := map[string]*tracepb.Span{}
	for _, raw := range stub.bodies {
		for _, secret := range []string{"CANARY", "canary", "203.0.113.9", "tiktok.example", host, "11111111111111111111"} {
			if secret != "" && bytes.Contains(raw, []byte(secret)) {
				t.Errorf("%q left the server", secret)
			}
		}
		var msg collector.ExportTraceServiceRequest
		if err := proto.Unmarshal(raw, &msg); err != nil {
			t.Fatal(err)
		}
		for _, rs := range msg.ResourceSpans {
			for _, a := range rs.Resource.Attributes {
				if !slices.Contains([]string{"service.name", "service.version", "deployment.environment.name"}, a.Key) {
					t.Errorf("resource attribute %s", a.Key)
				}
			}
			for _, ss := range rs.ScopeSpans {
				for _, s := range ss.Spans {
					spans[s.Name] = s
					if len(s.Events) != 0 || s.TraceState != "" || s.Status.GetMessage() != "" {
						t.Errorf("%s carries events, trace state or a status text", s.Name)
					}
					for _, a := range s.Attributes {
						if !slices.Contains(allowed, a.Key) {
							t.Errorf("%s: attribute %s", s.Name, a.Key)
						}
					}
				}
			}
		}
	}
	api := spans["POST /api/v1/posts/{postID}/publish-now"]
	if api == nil || spans["OTHER unmatched"] == nil {
		t.Fatalf("spans: %v", spans)
	}
	for _, name := range []string{"publishing.dispatch", "publishing.job", "provider.publish"} {
		if s := spans[name]; s == nil || !bytes.Equal(s.TraceId, api.TraceId) {
			t.Errorf("%s is not in the trace of the request", name)
		}
	}
}
