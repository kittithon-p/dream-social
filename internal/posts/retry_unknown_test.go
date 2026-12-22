package posts_test

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/socialaccounts"
	"github.com/kittithon-p/dream-social/internal/store"
)

// markerless is a platform adapter that keeps no record of what it sent (like Facebook's): only the engine can keep a
// post with an unknown outcome from being sent twice.
type markerless struct{ sends atomic.Int32 }

func (*markerless) Key() string { return social.Facebook }

func (m *markerless) Publish(context.Context, social.Credential, social.PublishRequest) (social.PublishResult, error) {
	m.sends.Add(1)
	return social.PublishResult{}, &social.Error{Kind: social.Unknown, Code: "timeout", Message: "no response"}
}

func (*markerless) Reconcile(context.Context, social.Credential, social.PublishRequest) (social.ReconcileResult, error) {
	return social.ReconcileResult{}, nil // cannot tell
}

func (*markerless) ValidateAccount(context.Context, social.Credential, social.Account) (social.AccountInfo, error) {
	return social.AccountInfo{}, nil
}

func TestUnknownPostIsOnlySentAgainBySessionUser(t *testing.T) {
	stub := &markerless{}
	var engine *publishing.Engine
	env := apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		reg, err := social.NewRegistry(false, stub)
		if err != nil {
			t.Fatal(err)
		}
		n := notify.New(e.Pool, e.Keys, "http://app.test", false)
		engine = publishing.New(publishing.Deps{Pool: e.Pool, Registry: reg, Credentials: publishing.KeyringCredentials{Keys: e.Keys}, Notifier: n,
			Log: slog.New(slog.NewTextHandler(io.Discard, nil))}, publishing.Options{RealPublishingEnabled: true})
		eng := posts.FromPublishing(engine)
		ap := approval.New(e.Pool, n, eng)
		posts.New(e.Pool, ap, eng, nil).Routes(m.WS)
		ap.Routes(m.WS)
	})
	ctx := context.Background()
	o := env.NewOwner("owner@example.com", nil)
	acct, err := env.Q().CreateSocialAccount(ctx, store.CreateSocialAccountParams{WorkspaceID: o.WS, BrandID: o.BrandA, Provider: social.Facebook,
		ExternalAccountID: "p1", DisplayName: "Page", PublishMode: "live", CapabilityFlags: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	if err := socialaccounts.SaveCredential(ctx, env.Q(), env.Keys, o.WS, acct.ID, socialaccounts.AuthOAuth2, social.Credential{AccessToken: "tok-123456"}); err != nil {
		t.Fatal(err)
	}
	cr := apitest.Data[struct {
		Post posts.PostDTO `json:"post"`
	}](o.C.Do("POST", apitest.WS(o.WS, "/posts"), map[string]any{"brand_id": o.BrandA, "caption": "x", "targets": []map[string]any{{"social_account_id": acct.ID}}}).Expect(201))
	p := apitest.WS(o.WS, "/posts/"+cr.Post.ID.String())
	o.C.Do("POST", p+"/submit", nil).Expect(200)
	o.C.Do("POST", p+"/approve", nil).Expect(200)
	o.C.Do("POST", p+"/publish-now", nil).Expect(200)

	var targetID uuid.UUID
	if err := env.Pool.QueryRow(ctx, "SELECT id FROM post_targets WHERE post_id = $1", cr.Post.ID).Scan(&targetID); err != nil {
		t.Fatal(err)
	}
	target := p + "/targets/" + targetID.String()
	// work runs the worker until the target needs nothing more.
	work := func() {
		t.Helper()
		for range 10 {
			var job uuid.UUID
			err := env.Pool.QueryRow(ctx, `UPDATE publishing_jobs SET run_at = now() - interval '1 second'
				WHERE post_target_id = $1 AND status IN ('queued', 'retry_wait', 'reconciling') RETURNING id`, targetID).Scan(&job)
			if err != nil {
				return
			}
			if err := engine.ProcessJob(ctx, job); err != nil {
				t.Fatal(err)
			}
		}
		t.Fatal("job never settled")
	}
	expect := func(step string, sends int32, status string) {
		t.Helper()
		var got string
		if err := env.Pool.QueryRow(ctx, "SELECT status FROM post_targets WHERE id = $1", targetID).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if stub.sends.Load() != sends || got != status {
			t.Fatalf("%s: sends = %d status = %s, want %d %s", step, stub.sends.Load(), got, sends, status)
		}
	}
	work()
	expect("first send", 1, "UNKNOWN")

	scopes := []string{"posts.read", "posts.draft", "posts.publish"}
	key := env.AsKey(o.WS, o.UserID, scopes, false)
	mcp := env.As(o.UserID)
	mcp.P.Kind, mcp.P.MCPClientID, mcp.P.IsAIAgent = identity.KindMCP, "client-1", true
	others := map[string]*apitest.Client{"api key": key, "ai key": env.AsKey(o.WS, o.UserID, scopes, true), "mcp": mcp}

	for name, c := range others {
		for _, path := range []string{target + "/retry", p + "/retry-failed"} {
			if r := c.Do("POST", path, nil); r.Status != 200 && r.Status != 403 {
				t.Fatalf("%s %s: %d %s", name, path, r.Status, r.Body)
			}
			work()
			expect(name+" "+path, 1, "UNKNOWN")
		}
	}
	// Bulk retry by the person only checks too, and says so.
	out := apitest.Data[map[string]any](o.C.Do("POST", p+"/retry-failed", nil).Expect(200))
	if out["retried_targets"] != float64(0) || out["checking_targets"] != float64(1) {
		t.Fatalf("bulk = %v", out)
	}
	work()
	expect("session bulk", 1, "UNKNOWN")

	// Only a person can say it is not there: a script cannot turn it into FAILED and then retry it.
	for name, c := range others {
		if r := c.Do("POST", target+"/resolve", map[string]any{"published": false}); r.Status != 403 {
			t.Fatalf("%s resolve: %d %s", name, r.Status, r.Body)
		}
		c.Do("POST", target+"/retry", nil)
		work()
		expect(name+" after resolve", 1, "UNKNOWN")
	}

	o.C.Do("POST", target+"/retry", nil).Expect(200)
	work()
	expect("session user", 2, "UNKNOWN")
}
