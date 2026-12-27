package posts_test

import (
	"context"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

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

// withEngine wires the real publishing engine (mock provider, no network) behind the posts API.
func withEngine(t *testing.T) (env *apitest.Env, engine *publishing.Engine, provider *mock.Provider) {
	provider = mock.New()
	env = apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		reg, err := social.NewRegistry(true, provider)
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
	return env, engine, provider
}

func TestWithRealPublishingEngine(t *testing.T) {
	env, _, _ := withEngine(t)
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

// What the preview shows is what goes out: the texts of the platform, its first comment, hashtags and the tagged link.
func TestThePreviewIsWhatIsSent(t *testing.T) {
	env, engine, provider := withEngine(t)
	o := env.NewOwner("owner@example.com", nil)
	campaign := apitest.Data[struct {
		ID uuid.UUID `json:"id"`
	}](o.C.Do("POST", apitest.WS(o.WS, "/campaigns"), map[string]any{"brand_id": o.BrandA, "name": "Spring", "utm_campaign": "spring27"}).Expect(201))
	for name, c := range map[string]struct{ body, target map[string]any }{
		"platform texts":       {body: map[string]any{"platform_overrides": map[string]any{"mock": map[string]any{"caption": "For this platform", "first_comment": "Its own comment"}}}},
		"main texts":           {},
		"link in the text":     {body: map[string]any{"caption": "Read https://example.com/news today"}},
		"texts of the account": {target: map[string]any{"caption": "For this account", "first_comment": "For this account too"}},
	} {
		// An account of its own: two posts of one account need two hours between them.
		acct := apitest.Data[socialaccounts.AccountDTO](o.C.Do("POST", apitest.WS(o.WS, "/social-accounts/mock"), map[string]any{"brand_id": o.BrandA, "display_name": name}).Expect(201))
		target := map[string]any{"social_account_id": acct.ID}
		maps.Copy(target, c.target)
		utm := func(value string) {
			o.C.Do("PATCH", apitest.WS(o.WS, "/campaigns/"+campaign.ID.String()), map[string]any{"utm_campaign": value}).Expect(200)
		}
		utm("spring27")
		body := map[string]any{"brand_id": o.BrandA, "campaign_id": campaign.ID, "caption": "Main text", "first_comment": "Main comment", "hashtags": []string{"open", "house"},
			"link_url": "https://example.com/news", "utm": map[string]string{"utm_content": "post-{provider}"}, "targets": []map[string]any{target}}
		maps.Copy(body, c.body)
		cr := apitest.Data[createResp](o.C.Do("POST", apitest.WS(o.WS, "/posts"), body).Expect(201))
		p := apitest.WS(o.WS, "/posts/"+cr.Post.ID.String())
		shown := apitest.Data[posts.PreviewDTO](o.C.Do("GET", p+"/preview?version_id="+cr.Version.ID.String(), nil).Expect(200)).Targets[0]
		if strings.Contains(shown.Caption, "{provider}") || (name != "link in the text" && !strings.Contains(shown.Caption, "utm_campaign=spring27")) {
			t.Fatalf("%s: preview = %+v", name, shown)
		}
		before := len(provider.Posts())
		utm("changed-before")
		if now := apitest.Data[posts.PreviewDTO](o.C.Do("GET", p+"/preview?version_id="+cr.Version.ID.String(), nil).Expect(200)).Targets[0]; now.Caption != shown.Caption {
			t.Fatalf("%s: the campaign changed the version to %q", name, now.Caption)
		}
		o.C.Do("POST", p+"/publish-now", map[string]any{"version_id": cr.Version.ID}).Expect(200)
		utm("changed-after")
		var job uuid.UUID
		if err := env.Pool.QueryRow(t.Context(), "UPDATE publishing_jobs SET run_at = now() - interval '1 second' WHERE status = 'queued' RETURNING id").Scan(&job); err != nil {
			t.Fatal(err)
		}
		if err := engine.ProcessJob(t.Context(), job); err != nil {
			t.Fatal(err)
		}
		sent := provider.Posts()
		i := slices.IndexFunc(sent, func(s mock.Post) bool { return s.Caption == shown.Caption && s.FirstComment == shown.FirstComment })
		if len(sent) != before+1 || i < 0 {
			t.Fatalf("%s: preview %q / %q, sent %+v", name, shown.Caption, shown.FirstComment, sent)
		}
	}
}

// The value of a campaign stays with the text it was written into; new content takes the value of the day.
func TestACampaignValueStaysWithTheVersion(t *testing.T) {
	env, _, _ := withEngine(t)
	o := env.NewOwner("owner@example.com", nil)
	campaign := apitest.Data[posts.CampaignDTO](o.C.Do("POST", apitest.WS(o.WS, "/campaigns"), map[string]any{"brand_id": o.BrandA, "name": "Spring", "utm_campaign": "spring27"}).Expect(201))
	acct := apitest.Data[socialaccounts.AccountDTO](o.C.Do("POST", apitest.WS(o.WS, "/social-accounts/mock"), map[string]any{"brand_id": o.BrandA, "display_name": "Mock"}).Expect(201))
	cr := apitest.Data[createResp](o.C.Do("POST", apitest.WS(o.WS, "/posts"), map[string]any{"brand_id": o.BrandA, "campaign_id": campaign.ID, "caption": "Read more",
		"link_url": "https://example.com/news", "targets": []map[string]any{{"social_account_id": acct.ID}}}).Expect(201))
	p := apitest.WS(o.WS, "/posts/"+cr.Post.ID.String())
	o.C.Do("PATCH", apitest.WS(o.WS, "/campaigns/"+campaign.ID.String()), map[string]any{"utm_campaign": "autumn27"}).Expect(200)
	for _, tc := range []struct {
		change map[string]any
		want   string
	}{{map[string]any{"title": "Only the name"}, "spring27"}, {map[string]any{"caption": "Read more today"}, "autumn27"}} {
		got := apitest.Data[createResp](o.C.Do("PATCH", p, tc.change).Expect(200))
		shown := apitest.Data[posts.PreviewDTO](o.C.Do("GET", p+"/preview", nil).Expect(200)).Targets[0]
		if got.Version.CampaignUTM != tc.want || !strings.Contains(shown.Caption, "utm_campaign="+tc.want) {
			t.Fatalf("%v: version %q, preview %q", tc.change, got.Version.CampaignUTM, shown.Caption)
		}
	}
}
