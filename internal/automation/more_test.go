package automation_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/automation"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

func signed(secret string, body []byte, at time.Time) map[string]string {
	ts := strconv.FormatInt(at.Unix(), 10)
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "."))
	m.Write(body)
	return map[string]string{"X-DS-Signature": "t=" + ts + ",v1=" + hex.EncodeToString(m.Sum(nil))}
}

func (f *fixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.env.Pool.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatal(sql, ": ", err)
	}
}

func TestInboundWebhookTrigger(t *testing.T) {
	f := setup(t, map[string]any{"mode": "automatic"})
	rule := f.rule("webhook_received", map[string]any{"conditions": []any{map[string]any{"field": "tag", "op": "has", "value": "promo"}}},
		map[string]any{"type": "create_draft", "template": "{{title}}\n{{url}}"}, request)
	if rule.WebhookSecret == "" || rule.WebhookPath == "" {
		t.Fatalf("rule = %+v", rule)
	}
	url := f.env.URL + rule.WebhookPath
	body := []byte(`{"title":"โปรใหม่","url":"https://example.com/p","tags":["promo"]}`)
	f.env.Raw("POST", url, body, signed("wrong", body, time.Now())).Expect(401)
	f.env.Raw("POST", url, body, signed(rule.WebhookSecret, body, time.Now().Add(-10*time.Minute))).Expect(401)
	h := signed(rule.WebhookSecret, body, time.Now())
	f.env.Raw("POST", url, body, h).Expect(200)
	f.env.Raw("POST", url, body, h).Expect(200) // replay
	for f.drain(automation.TopicFire) {
	}
	// Automatic brand, but the text came from outside: a person decides.
	if got := f.scalar("SELECT string_agg(status, ',') FROM posts"); got != "PENDING_REVIEW" {
		t.Fatalf("posts = %s", got)
	}
	got := apitest.Data[automation.DTO](f.o.C.Do("GET", apitest.WS(f.o.WS, "/automations/"+rule.ID.String()), nil).Expect(200))
	if got.WebhookSecret != "" {
		t.Fatal("secret returned again")
	}
	rot := apitest.Data[automation.DTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/automations/"+rule.ID.String()+"/webhook-secret"), nil).Expect(200))
	b2 := []byte(`{"title":"x","tags":["promo"]}`)
	// The replaced secret keeps working, so the sender can be changed without losing events.
	f.env.Raw("POST", url, b2, signed(rule.WebhookSecret, b2, time.Now())).Expect(200)
	f.env.Raw("POST", url, b2, signed(rot.WebhookSecret, b2, time.Now())).Expect(200)
	// A day later it does not.
	f.exec("UPDATE automations SET webhook_secret_prev_expires_at = now() - interval '1 second'")
	f.env.Raw("POST", url, b2, signed(rule.WebhookSecret, b2, time.Now())).Expect(401)
	// A replaced secret that cannot be read is skipped: the current one works, a wrong signature is still 401.
	f.exec("UPDATE automations SET webhook_secret_prev_enc = 'v1:broken', webhook_secret_prev_expires_at = now() + interval '1 hour'")
	f.env.Raw("POST", url, b2, signed("wrong", b2, time.Now())).Expect(401)
	f.env.Raw("POST", url, b2, signed(rot.WebhookSecret, b2, time.Now())).Expect(200)
	// Rotating twice ends a leaked secret at once.
	again := apitest.Data[automation.DTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/automations/"+rule.ID.String()+"/webhook-secret"), nil).Expect(200))
	third := apitest.Data[automation.DTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/automations/"+rule.ID.String()+"/webhook-secret"), nil).Expect(200))
	f.env.Raw("POST", url, b2, signed(rot.WebhookSecret, b2, time.Now())).Expect(401)
	f.env.Raw("POST", url, b2, signed(again.WebhookSecret, b2, time.Now())).Expect(200)
	rot = third
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/automations/"+rule.ID.String()+"/pause"), nil).Expect(200)
	f.env.Raw("POST", url, b2, signed(rot.WebhookSecret, b2, time.Now())).Expect(404)
}

func TestEngagementThreshold(t *testing.T) {
	f := setup(t, nil)
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/automations"), map[string]any{"brand_id": f.o.BrandA, "name": "n", "trigger_type": "engagement_threshold",
		"actions": []any{draft}}).Expect(422)
	rule := f.rule("engagement_threshold", map[string]any{"trigger_config": map[string]any{"metric": "engagement_rate", "at_least": 5}},
		map[string]any{"type": "send_notification", "message": "ดีมาก {{title}}"})
	cr := apitest.Data[struct {
		Post struct {
			ID uuid.UUID `json:"id"`
		} `json:"post"`
	}](f.o.C.Do("POST", apitest.WS(f.o.WS, "/posts"), map[string]any{"brand_id": f.o.BrandA, "caption": "x #mock:ok", "targets": []map[string]any{{"social_account_id": f.acct}}}).Expect(201))
	f.exec("UPDATE post_targets SET status = 'PUBLISHED', published_at = now(), external_post_id = 'x1' WHERE post_id = $1", cr.Post.ID)
	snapshot := func(day int, reach any, engagements int, simulated bool) {
		f.exec("INSERT INTO analytics_snapshots (workspace_id, brand_id, post_target_id, social_account_id, metric_date, reach, engagements, is_simulated, fetched_at) "+
			"SELECT workspace_id, brand_id, id, social_account_id, current_date + $2::int, $3::bigint, $4, $5, now() + interval '1 second' FROM post_targets WHERE post_id = $1",
			cr.Post.ID, day, reach, engagements, simulated)
	}
	tick := func() int {
		t.Helper()
		if err := f.svc.Tick(context.Background()); err != nil {
			t.Fatal(err)
		}
		return len(f.runs(rule.ID))
	}
	snapshot(-3, nil, 100, false) // reach unknown: the rate is unknown, never "high"
	snapshot(-2, 100, 4, false)
	if n := tick(); n != 0 {
		t.Fatalf("below the threshold: %d", n)
	}
	snapshot(-1, 100, 90, true) // invented numbers never trigger
	if n := tick(); n != 0 {
		t.Fatalf("simulated data fired: %d", n)
	}
	snapshot(0, 100, 9, false)
	tick()
	if n := tick(); n != 1 {
		t.Fatalf("runs = %d, want exactly one", n)
	}
}

func TestUpdatePostNeedsNewApproval(t *testing.T) {
	f := setup(t, nil)
	f.rule("article_published", nil, draft, request, schedule)
	f.rule("article_updated", nil, map[string]any{"type": "update_post", "template": "อัปเดต: {{title}}"})
	ev := f.article("ข่าว")
	if err := f.svc.OnArticle(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	post := f.scalar("SELECT id FROM posts")
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/posts/"+post+"/approve"), nil).Expect(200)
	if err := f.svc.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := f.scalar("SELECT status FROM posts"); got != "SCHEDULED" {
		t.Fatalf("setup = %s", got)
	}
	ev.Event, ev.Revision = "updated", ev.Revision+1
	if err := f.svc.OnArticle(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	for f.drain(automation.TopicUpdate) {
	}
	got := f.scalar("SELECT p.status || '|' || v.caption || '|' || v.version_no::text || '|' || (p.approved_version_id IS NULL)::text FROM posts p JOIN post_versions v ON v.id = p.current_version_id")
	if got != "PENDING_REVIEW|อัปเดต: ข่าว|2|true" {
		t.Fatalf("post = %s", got)
	}
	if f.scalar("SELECT count(*) FROM publishing_jobs WHERE status = 'queued'") != "0" {
		t.Fatal("the old text is still queued")
	}
}

func TestReminderBeforeDeadline(t *testing.T) {
	f := setup(t, map[string]any{"mode": "automatic"})
	rule := f.rule("article_published", nil, map[string]any{"type": "create_reminder", "days_before": 3, "template": "เหลือ 3 วัน {{title}}"})
	f.rule("article_updated", nil, map[string]any{"type": "create_reminder", "days_before": 3, "template": "เหลือ 3 วัน {{title}}"})
	ev := f.article("รับสมัคร")
	f.exec("UPDATE articles SET expires_at = now() + interval '10 days' WHERE id = $1", ev.ArticleID)
	for range 2 {
		if err := f.svc.OnArticle(context.Background(), ev); err != nil {
			t.Fatal(err)
		}
	}
	got := f.scalar("SELECT count(*)::text || '|' || min(p.status) || '|' || min(to_char(t.scheduled_at AT TIME ZONE 'Asia/Bangkok', 'HH24:MI')) || '|' || " +
		"bool_and(p.expires_at < a.expires_at)::text || '|' || min(((a.expires_at AT TIME ZONE 'Asia/Bangkok')::date - (t.scheduled_at AT TIME ZONE 'Asia/Bangkok')::date)::text) FROM posts p JOIN post_targets t ON t.post_id = p.id JOIN articles a ON a.id = p.article_id")
	if got != "1|SCHEDULED|09:00|true|3" {
		t.Fatalf("reminder = %s (%s)", got, f.scalar("SELECT output FROM automation_runs WHERE automation_id = $1 LIMIT 1", rule.ID))
	}
	// A passed reminder time creates nothing.
	late := f.article("ใกล้ปิด")
	f.exec("UPDATE articles SET expires_at = now() + interval '1 day' WHERE id = $1", late.ArticleID)
	if err := f.svc.OnArticle(context.Background(), late); err != nil {
		t.Fatal(err)
	}
	if f.scalar("SELECT count(*) FROM posts") != "1" {
		t.Fatal("reminder for a passed time")
	}
}

func TestSecretsAreNotKeptByIdempotency(t *testing.T) {
	f := setup(t, nil)
	body := map[string]any{"brand_id": f.o.BrandA, "name": "w", "trigger_type": "webhook_received", "actions": []any{draft}}
	res := f.o.C.Do("POST", apitest.WS(f.o.WS, "/automations"), body).Expect(201)
	// The test router has no idempotency middleware: the mark it acts on must be on the response.
	if apitest.Data[automation.DTO](res).WebhookSecret == "" || res.Header.Get("X-Ds-Sensitive-Response") == "" {
		t.Fatalf("response with a secret is not marked sensitive: %v", res.Header)
	}
}

func TestReminderLimitsStaleUpdateAndCancelled(t *testing.T) {
	f := setup(t, nil)
	reminder := func(days int) map[string]any {
		return map[string]any{"type": "create_reminder", "days_before": days, "template": "เหลือ {{title}}"}
	}
	for _, actions := range [][]any{{reminder(7), reminder(3)}, {draft, reminder(3)}, {reminder(3), schedule}} {
		f.o.C.Do("POST", apitest.WS(f.o.WS, "/automations"), map[string]any{"brand_id": f.o.BrandA, "name": "n", "trigger_type": "article_published", "actions": actions}).Expect(422)
	}
	f.rule("article_published", nil, reminder(3))
	f.rule("article_updated", nil, reminder(3))
	ev := f.article("ก")
	f.exec("UPDATE articles SET expires_at = now() + interval '60 days' WHERE id = $1", ev.ArticleID)
	if err := f.svc.OnArticle(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	// Approved weeks later: still scheduled.
	f.exec("UPDATE automation_runs SET started_at = now() - interval '30 days'")
	post := f.scalar("SELECT id FROM posts")
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/posts/"+post+"/approve"), nil).Expect(200)
	if err := f.svc.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := f.scalar("SELECT status FROM posts"); got != "SCHEDULED" {
		t.Fatalf("late approval = %s", got)
	}
	// A person cancels it: a later event does not bring it back.
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/posts/"+post+"/cancel"), map[string]any{"reason": "no"}).Expect(200)
	ev.Event, ev.Revision = "updated", ev.Revision+1
	if err := f.svc.OnArticle(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	if got := f.scalar("SELECT count(*) FROM posts"); got != "1" {
		t.Fatalf("posts = %s", got)
	}
}

func TestStaleUpdateIsDropped(t *testing.T) {
	f := setup(t, nil)
	f.rule("article_published", nil, draft)
	f.rule("article_updated", nil, map[string]any{"type": "update_post", "template": "ใหม่ {{title}}"})
	ev := f.article("ก")
	if err := f.svc.OnArticle(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	ev.Event, ev.Revision = "updated", ev.Revision+1
	if err := f.svc.OnArticle(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	// The article changes again before the queued rewrite runs.
	f.exec("UPDATE articles SET revision = revision + 5 WHERE id = $1", ev.ArticleID)
	for f.drain(automation.TopicUpdate) {
	}
	if got := f.scalar("SELECT max(version_no) FROM post_versions"); got != "1" {
		t.Fatalf("stale text written: version %s", got)
	}
}
