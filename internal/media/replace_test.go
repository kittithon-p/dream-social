package media_test

import (
	"context"
	"image/color"
	"strings"
	"testing"

	"github.com/kittithon-p/dream-social/internal/platform/storage"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

// The upload URL outlives the check of the file, so writing to it again must not change the asset.
func TestCheckedUploadCannotBeReplaced(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	img := pngBytes(t, 60, 40, color.White)
	up := apitest.Data[uploadResp](o.C.Do("POST", apitest.WS(o.WS, "/media/uploads"), map[string]any{"brand_id": o.BrandA,
		"filename": "p.png", "content_type": "image/png", "size_bytes": len(img)}).Expect(201))
	me.Raw("PUT", up.Upload.URL, img, up.Upload.Headers).Expect(200)
	done := apitest.Data[completeResp](o.C.Do("POST", apitest.WS(o.WS, "/media/"+up.Asset.ID.String()+"/complete"), nil).Expect(200))

	other := append([]byte(nil), img...)
	for i := len(other) / 2; i < len(other); i++ {
		other[i] ^= 0xFF
	}
	me.Raw("PUT", up.Upload.URL, other, up.Upload.Headers)

	if strings.HasPrefix(done.Asset.StorageKey, storage.IncomingPrefix) {
		t.Fatalf("the asset is still at the key the upload URL writes to: %s", done.Asset.StorageKey)
	}
	res := me.Raw("GET", *done.Asset.URL, nil, nil).Expect(200)
	if string(res.Body) != string(img) {
		t.Fatal("the checked file was replaced")
	}
	var stored string
	if err := me.Pool.QueryRow(context.Background(), "SELECT storage_key FROM media_assets WHERE id = $1", up.Asset.ID).Scan(&stored); err != nil || stored != done.Asset.StorageKey {
		t.Fatalf("stored key %q, %v", stored, err)
	}
}
