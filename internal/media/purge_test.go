package media_test

import (
	"bytes"
	"context"
	"image/color"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/media"
	"github.com/kittithon-p/dream-social/internal/platform/storage"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

func (me *mediaEnv) sql(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := me.Pool.Exec(context.Background(), query, args...); err != nil {
		t.Fatal(query, ": ", err)
	}
}

func (me *mediaEnv) text(t *testing.T, query string, args ...any) string {
	t.Helper()
	var s string
	if err := me.Pool.QueryRow(context.Background(), query, args...).Scan(&s); err != nil {
		t.Fatal(query, ": ", err)
	}
	return s
}

func (me *mediaEnv) exists(key string) bool {
	_, err := me.local.Stat(context.Background(), key)
	return err == nil
}

func TestPurgeRemovesFilesOfDeletedMediaAfterRetention(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	upload := func(name string, c color.Color) media.AssetDTO {
		a := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, name, "image/png", pngBytes(t, 40, 40, c)).Expect(200)).Asset
		if err := me.svc.Process(context.Background(), a.ID); err != nil {
			t.Fatal(err)
		}
		return apitest.Data[media.AssetDTO](o.C.Do("GET", apitest.WS(o.WS, "/media/"+a.ID.String()), nil).Expect(200))
	}
	gone, held, kept := upload("gone.png", color.White), upload("held.png", color.Black), upload("kept.png", color.Gray{Y: 9})
	if gone.PurgeAfterHours != 168 || len(gone.Variants) == 0 {
		t.Fatalf("asset = %+v", gone)
	}
	// "held" belongs to a post whose destination failed and can be sent again.
	acct := me.text(t, "INSERT INTO social_accounts (workspace_id, brand_id, provider, external_account_id, display_name) VALUES ($1, $2, 'mock', 'x', 'x') RETURNING id::text", o.WS, o.BrandA)
	post := me.text(t, "INSERT INTO posts (workspace_id, brand_id, status, created_by_type) VALUES ($1, $2, 'FAILED', 'user') RETURNING id::text", o.WS, o.BrandA)
	ver := me.text(t, "INSERT INTO post_versions (workspace_id, brand_id, post_id, version_no, caption, content_hash, created_by_type) VALUES ($1, $2, $3, 1, 'c', '\\x00', 'user') RETURNING id::text", o.WS, o.BrandA, post)
	me.sql(t, "INSERT INTO post_media (workspace_id, brand_id, post_version_id, media_asset_id, position) VALUES ($1, $2, $3, $4, 0)", o.WS, o.BrandA, ver, held.ID)
	me.sql(t, "INSERT INTO post_targets (workspace_id, brand_id, post_id, post_version_id, social_account_id, provider, content_format, status) VALUES ($1, $2, $3, $4, $5, 'mock', 'feed', 'FAILED')", o.WS, o.BrandA, post, ver, acct)
	for _, a := range []media.AssetDTO{gone, held} {
		o.C.Do("DELETE", apitest.WS(o.WS, "/media/"+a.ID.String()), nil).Expect(204)
	}
	purge := func(after time.Duration) {
		t.Helper()
		me.svc.SetClock(func() time.Time { return time.Now().Add(after) })
		for range 2 { // safe to repeat
			if err := me.svc.Purge(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
	}
	files := func(a media.AssetDTO) []string {
		keys := []string{a.StorageKey}
		for _, v := range a.Variants {
			keys = append(keys, v.Key)
		}
		return keys
	}
	check := func(a media.AssetDTO, want bool) {
		t.Helper()
		for _, k := range files(a) {
			if me.exists(k) != want {
				t.Fatalf("%s: %s exists = %v", a.OriginalName, k, !want)
			}
		}
	}
	purge(167 * time.Hour)
	check(gone, true)
	purge(169 * time.Hour)
	check(gone, false)
	check(held, true)
	check(kept, true)
	if got := me.text(t, "SELECT string_agg(original_name, ',') FROM media_assets WHERE purged_at IS NOT NULL"); got != "gone.png" {
		t.Fatal(got)
	}
	// Once the post is cancelled the files may go.
	me.sql(t, "UPDATE post_targets SET status = 'CANCELLED'")
	purge(169 * time.Hour)
	check(held, false)
	check(kept, true)
}

func TestPurgeClearsAbandonedUploads(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	data := pngBytes(t, 8, 8, color.White)
	up := apitest.Data[uploadResp](o.C.Do("POST", apitest.WS(o.WS, "/media/uploads"), map[string]any{"brand_id": o.BrandA, "filename": "a.png", "content_type": "image/png",
		"size_bytes": len(data)}).Expect(201))
	me.Raw("PUT", up.Upload.URL, data, up.Upload.Headers).Expect(200)
	// An object nothing owns, for example written again after the upload was completed.
	orphan := storage.IncomingPrefix + "images/2026-12/" + uuid.NewString() + ".png"
	if err := me.local.Put(context.Background(), orphan, bytes.NewReader(data), int64(len(data)), "image/png"); err != nil {
		t.Fatal(err)
	}
	// Another program may share the bucket and the prefix name.
	foreign := []string{"incoming/orders.csv", "incoming/images/2026-12/a.png"}
	for _, k := range foreign {
		if err := me.local.Put(context.Background(), k, bytes.NewReader(data), int64(len(data)), "text/csv"); err != nil {
			t.Fatal(err)
		}
	}
	if err := me.svc.Purge(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !me.exists(up.Asset.StorageKey) || !me.exists(orphan) {
		t.Fatal("removed too early")
	}
	me.svc.SetClock(func() time.Time { return time.Now().Add(25 * time.Hour) })
	if err := me.svc.Purge(context.Background()); err != nil {
		t.Fatal(err)
	}
	if me.exists(up.Asset.StorageKey) || me.exists(orphan) {
		t.Fatal("abandoned objects stayed")
	}
	if !me.exists(foreign[0]) || !me.exists(foreign[1]) {
		t.Fatal("files that are not ours were removed")
	}
	if got := me.text(t, "SELECT (deleted_at IS NOT NULL AND purged_at IS NOT NULL)::text FROM media_assets"); got != "true" {
		t.Fatal(got)
	}
	o.C.Do("POST", apitest.WS(o.WS, "/media/"+up.Asset.ID.String()+"/complete"), nil).Expect(404)
}

func TestPurgeRefusedUploadsAndDeletedBrands(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	me.upload(o.C, o.WS, o.BrandA, "fake.png", "image/png", []byte("not an image at all, just text")).ExpectErr(422, "media_type_mismatch")
	bad := me.text(t, "SELECT storage_key FROM media_assets")
	good := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "a.png", "image/png", pngBytes(t, 9, 9, color.White)).Expect(200)).Asset
	me.svc.SetClock(func() time.Time { return time.Now().Add(25 * time.Hour) })
	if err := me.svc.Purge(context.Background()); err != nil {
		t.Fatal(err)
	}
	if me.exists(bad) || !me.exists(good.StorageKey) {
		t.Fatal("refused file stayed, or a good one went")
	}
	if got := me.text(t, "SELECT (deleted_at IS NULL)::text FROM media_assets WHERE status = 'quarantined'"); got != "true" {
		t.Fatal("the refusal is no longer visible")
	}
	me.sql(t, "UPDATE brands SET deleted_at = now() WHERE id = $1", o.BrandA)
	me.svc.SetClock(func() time.Time { return time.Now().Add(169 * time.Hour) })
	if err := me.svc.Purge(context.Background()); err != nil {
		t.Fatal(err)
	}
	if me.exists(good.StorageKey) {
		t.Fatal("media of a deleted brand stayed")
	}
}
