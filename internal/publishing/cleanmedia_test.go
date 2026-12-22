package publishing

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/store"
)

type cleaningMedia struct {
	cleaned []uuid.UUID
	signed  []string
}

func (m *cleaningMedia) SignedURL(_ context.Context, key string, _ time.Duration) (string, error) {
	m.signed = append(m.signed, key)
	return "https://media.invalid/" + key, nil
}

func (m *cleaningMedia) Open(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("x")), nil
}

func (m *cleaningMedia) Clean(_ context.Context, id uuid.UUID) (store.MediaAsset, error) {
	m.cleaned = append(m.cleaned, id)
	now := time.Now()
	return store.MediaAsset{ID: id, StorageKey: "images/clean.jpg", MimeType: "image/jpeg", SizeBytes: 1, MetadataCleanedAt: &now}, nil
}

// A file from before metadata was removed on upload is cleaned before anything of it is signed for a platform.
func TestPublishingUsesTheCleanedFile(t *testing.T) {
	e := newEnv(t, Options{})
	media := &cleaningMedia{}
	e.eng.media = media
	acct := e.account("mock", "")
	p := e.f.Post(t, e.spec(acct))
	var asset uuid.UUID
	if err := e.f.Pool.QueryRow(e.ctx, `INSERT INTO media_assets (workspace_id, brand_id, kind, purpose, status, storage_driver, bucket, storage_key, original_name, mime_type, size_bytes)
		VALUES ($1, $2, 'image', 'image', 'ready', 'local', 'b', 'images/with-gps.jpg', 'a.jpg', 'image/jpeg', 9) RETURNING id`, e.f.WorkspaceID, e.brand.ID).Scan(&asset); err != nil {
		t.Fatal(err)
	}
	e.f.Exec(t, "INSERT INTO post_media (workspace_id, brand_id, post_version_id, media_asset_id, position) SELECT workspace_id, brand_id, post_version_id, $1, 0 FROM post_targets WHERE id = $2", asset, p.Targets[0].ID)
	e.publishNow(p)
	e.process(p.Targets[0].ID)
	if len(media.cleaned) != 1 || media.cleaned[0] != asset {
		t.Fatal("not cleaned", media.cleaned)
	}
	for _, key := range media.signed {
		if key != "images/clean.jpg" {
			t.Fatal("signed", key)
		}
	}
	if len(media.signed) == 0 {
		t.Fatal("nothing was signed")
	}
}
