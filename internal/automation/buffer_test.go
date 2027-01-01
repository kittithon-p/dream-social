package automation_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/store"
)

// Instagram chosen directly and through Buffer is one network: the model writes for it once, and both get the text.
func TestOneAICaptionForInstagramAndInstagramThroughBuffer(t *testing.T) {
	f := setup(t, map[string]any{"mode": "automatic"})
	var ids []any
	for _, provider := range []string{"instagram", "buffer_ig"} {
		var id uuid.UUID
		if err := f.env.Pool.QueryRow(context.Background(), `INSERT INTO social_accounts (workspace_id, brand_id, provider, external_account_id, display_name)
			SELECT workspace_id, id, $2, $2 || '-1', $2 FROM brands WHERE id = $1 RETURNING id`, f.o.BrandA, provider).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	// Instagram takes no post without a picture.
	var asset uuid.UUID
	if err := f.env.Pool.QueryRow(context.Background(), `INSERT INTO media_assets (workspace_id, brand_id, kind, purpose, status, storage_driver, bucket, storage_key, original_name, mime_type, size_bytes, width, height)
		VALUES ($1, $2, 'image', 'image', 'ready', 'local', 'b', 'k', 'a.jpg', 'image/jpeg', 1000, 1080, 1080) RETURNING id`, f.o.WS, f.o.BrandA).Scan(&asset); err != nil {
		t.Fatal(err)
	}
	size := int32(1080)
	f.svc.Media = fakeImporter{store.MediaAsset{ID: asset, Kind: "image", Status: "ready", MimeType: "image/jpeg", SizeBytes: 1000, Width: &size, Height: &size}}
	f.rule("article_published", nil, map[string]any{"type": "create_draft", "use_ai": true, "attach_picture": true, "account_ids": ids})
	ev := f.article("news")
	f.exec("UPDATE articles SET feature_image_url = 'https://example.com/a.jpg' WHERE id = $1", ev.ArticleID)
	if err := f.svc.OnArticle(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.ai.asked, []string{"instagram"}) {
		t.Fatalf("asked for %v", f.ai.asked)
	}
	if got := f.scalar("SELECT count(*) FROM post_targets WHERE caption_override = $1", f.ai.text); got != "2" {
		t.Fatalf("targets with the text = %s", got)
	}
}
