package automation_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/automation"
	"github.com/kittithon-p/dream-social/internal/store"
)

type fakeImporter struct {
	asset store.MediaAsset
}

func (f fakeImporter) ImportImage(context.Context, uuid.UUID, uuid.UUID, string, string) (store.MediaAsset, error) {
	return f.asset, nil
}

// A picture a platform does not take is left out for that platform; the text still goes there.
func TestPictureThatBreaksARuleIsLeftOut(t *testing.T) {
	f := setup(t, nil)
	var id uuid.UUID
	// Far wider than any platform allows.
	if err := f.env.Pool.QueryRow(context.Background(), `INSERT INTO media_assets (workspace_id, brand_id, kind, purpose, status, storage_driver, bucket, storage_key, original_name, mime_type, size_bytes, width, height)
		VALUES ($1, $2, 'image', 'image', 'ready', 'local', 'b', 'k', 'wide.png', 'image/png', 90000000, 30000, 10) RETURNING id`, f.o.WS, f.o.BrandA).Scan(&id); err != nil {
		t.Fatal(err)
	}
	wd, ht := int32(30000), int32(10)
	f.svc.Media = fakeImporter{store.MediaAsset{ID: id, Kind: "image", Status: "failed", MimeType: "image/png", SizeBytes: 90_000_000, Width: &wd, Height: &ht}}
	f.rule("article_published", nil, map[string]any{"type": "create_draft", "attach_picture": true})
	ev := f.article("หัวข้อ")
	f.exec("UPDATE articles SET feature_image_url = 'https://example.com/wide.png' WHERE id = $1", ev.ArticleID)
	if err := f.svc.OnArticle(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	if got := f.scalar("SELECT (SELECT count(*) FROM post_targets)::text || '|' || (SELECT count(*) FROM post_media)::text"); got != "1|0" {
		t.Fatal(got)
	}
}

// In the scheduler a rule set off by time is only queued; the worker runs it.
func TestSchedulerQueuesRunsForTheWorker(t *testing.T) {
	f := setup(t, nil)
	zone, err := time.LoadLocation("Asia/Bangkok") // the brand's zone
	if err != nil {
		t.Fatal(err)
	}
	f.svc.Deferred = true
	rule := f.rule("scheduled_time", map[string]any{"trigger_config": map[string]any{"time": time.Now().In(zone).Add(-time.Minute).Format("15:04")}},
		map[string]any{"type": "send_notification", "message": "hi"})
	f.exec("UPDATE automations SET created_at = now() - interval '2 days'")
	tick := func() {
		if err := f.svc.Tick(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	tick()
	tick()
	if got := f.scalar("SELECT count(*)::text FROM outbox_events WHERE topic = $1", automation.TopicFire); got != "1" {
		t.Fatal("queued", got)
	}
	if len(f.runs(rule.ID)) != 0 {
		t.Fatal("ran in the scheduler")
	}
	for f.drain(automation.TopicFire) {
	}
	if got := f.runs(rule.ID); len(got) != 1 || got[0].Status != "succeeded" {
		t.Fatalf("%+v", got)
	}
	tick()
	if f.scalar("SELECT count(*)::text FROM outbox_events WHERE topic = $1 AND status = 'pending'", automation.TopicFire) != "0" {
		t.Fatal("queued again")
	}
}
