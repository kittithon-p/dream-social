package posts_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/media"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/mock"
	"github.com/kittithon-p/dream-social/internal/socialaccounts"
)

// Compile-time checks of the contracts agreed with the publishing engine.
var (
	_ publishing.Notifier      = (*notify.Notifier)(nil)
	_ publishing.MediaResolver = (*media.Service)(nil)
	_ approval.Canceller       = posts.FromPublishing(nil)
)

// TestWithRealPublishingEngine wires the real publishing engine (mock provider, no network) behind the posts API.
func TestWithRealPublishingEngine(t *testing.T) {
	var engine *publishing.Engine
	env := apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		reg, err := social.NewRegistry(true, mock.New())
		if err != nil {
			t.Fatal(err)
		}
		n := notify.New(e.Pool, e.Keys, "http://app.test", false)
		engine = publishing.New(publishing.Deps{Pool: e.Pool, Registry: reg, Credentials: publishing.KeyringCredentials{Keys: e.Keys}, Notifier: n,
			Log: slog.New(slog.NewTextHandler(io.Discard, nil))}, publishing.Options{})
		eng := posts.FromPublishing(engine)
		ap := approval.New(e.Pool, n, eng)
		posts.New(e.Pool, ap, eng, nil).Routes(m.WS)
		ap.Routes(m.WS)
		socialaccounts.New(e.Pool, e.Keys, reg, n, "http://app.test", false).Routes(m.WS)
	})
	o := env.NewOwner("owner@example.com", nil)
	acct := apitest.Data[socialaccounts.AccountDTO](o.C.Do("POST", apitest.WS(o.WS, "/social-accounts/mock"), map[string]any{"brand_id": o.BrandA, "display_name": "Mock"}).Expect(201))
	cr := apitest.Data[struct {
		Post posts.PostDTO `json:"post"`
	}](o.C.Do("POST", apitest.WS(o.WS, "/posts"), map[string]any{"brand_id": o.BrandA, "caption": "ทดสอบ #mock:ok", "targets": []map[string]any{{"social_account_id": acct.ID}}}).Expect(201))
	p := apitest.WS(o.WS, "/posts/"+cr.Post.ID.String())
	o.C.Do("POST", p+"/submit", nil).Expect(200)
	o.C.Do("POST", p+"/approve", nil).Expect(200)
	at := time.Now().Add(26 * time.Hour).UTC().Truncate(time.Minute)
	sr := apitest.Data[posts.ScheduleResponse](o.C.Do("POST", p+"/schedule", map[string]any{"mode": "at", "at": at.Format(time.RFC3339)}).Expect(200))
	if sr.PostStatus != "SCHEDULED" || len(sr.Targets) != 1 || !sr.Targets[0].ScheduledAt.Equal(at) {
		t.Fatalf("schedule = %+v", sr)
	}
	var jobs int
	_ = env.Pool.QueryRow(context.Background(), "SELECT count(*) FROM publishing_jobs WHERE status = 'queued'").Scan(&jobs)
	if jobs != 1 {
		t.Fatalf("queued jobs = %d", jobs)
	}
	// A past time is a rule violation reported by the engine.
	up := apitest.Data[updateResp](o.C.Do("PATCH", p, map[string]any{"caption": "แก้ไข #mock:ok"}).Expect(200))
	_ = env.Pool.QueryRow(context.Background(), "SELECT count(*) FROM publishing_jobs WHERE status = 'cancelled'").Scan(&jobs)
	if jobs != 1 {
		t.Fatalf("edit did not cancel the scheduled job (cancelled = %d)", jobs)
	}
	// The owner may publish, so the edited post needs nobody. A refused time leaves no trace of a release.
	o.C.Do("POST", p+"/schedule", map[string]any{"mode": "at", "at": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), "version_id": up.Version.ID}).ExpectErr(422, "schedule_rule_violation")
	_ = env.Pool.QueryRow(context.Background(), "SELECT count(*) FROM approval_history WHERE action = 'released'").Scan(&jobs)
	if jobs != 0 {
		t.Fatalf("released %d times without a schedule", jobs)
	}
	nr := apitest.Data[posts.ScheduleResponse](o.C.Do("POST", p+"/publish-now", map[string]any{"version_id": up.Version.ID}).Expect(200))
	if nr.PostStatus != "QUEUED" || len(nr.Targets) != 1 {
		t.Fatalf("publish now = %+v", nr)
	}
	c := apitest.Data[map[string]any](o.C.Do("POST", p+"/cancel", map[string]any{"reason": "test"}).Expect(200))
	if c["post_status"] != "CANCELLED" {
		t.Fatalf("cancel = %v", c)
	}
}
