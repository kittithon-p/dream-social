package media_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/media"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

// grayPNG is a picture of many pixels in a small file.
func grayPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestManyPicturesAtOnceAreDecodedOneByOne(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	var ids []uuid.UUID
	for i := range 6 {
		img := pngBytes(t, 300+i, 200, color.White)
		ids = append(ids, apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "p.png", "image/png", img).Expect(200)).Asset.ID)
	}
	var inFlight, most atomic.Int32
	me.svc.OnDecode(func() func() {
		n := inFlight.Add(1)
		for old := most.Load(); n > old && !most.CompareAndSwap(old, n); old = most.Load() {
		}
		time.Sleep(20 * time.Millisecond)
		return func() { inFlight.Add(-1) }
	})
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := me.svc.Process(context.Background(), id); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if most.Load() != 1 {
		t.Fatalf("%d pictures were in memory at once", most.Load())
	}
}

func TestLargestPictureStaysWithinItsMemory(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	// Over the pixel limit: refused from the header, without decoding.
	me.upload(o.C, o.WS, o.BrandA, "huge.png", "image/png", grayPNG(t, 6500, 6200)).ExpectErr(422, "image_too_many_pixels")

	id := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "big.png", "image/png", grayPNG(t, 6000, 6000)).Expect(200)).Asset.ID
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if err := me.svc.Process(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	// Everything allocated on the way, not only what is live at once. Scaling the full picture five times with the
	// high-quality scaler alone would need well over a gigabyte.
	if got := (after.TotalAlloc - before.TotalAlloc) >> 20; got > 700 {
		t.Fatalf("processing a 36 megapixel picture allocated %d MB", got)
	}
	asset := apitest.Data[media.AssetDTO](o.C.Do("GET", apitest.WS(o.WS, "/media/"+id.String()), nil).Expect(200))
	if asset.Status != "ready" || asset.Variants["1080x1350"].Width != 1080 {
		t.Fatalf("processed = %+v", asset)
	}
}

func TestPictureThatKeepsKillingTheWorkerIsGivenUp(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	id := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "p.png", "image/png", pngBytes(t, 100, 100, color.White)).Expect(200)).Asset.ID
	// Three attempts that never came back: the count is all that is left of them.
	if _, err := me.Pool.Exec(context.Background(), "UPDATE media_assets SET metadata = metadata || '{\"image_attempts\":3}' WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	if err := me.svc.Process(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if asset := apitest.Data[media.AssetDTO](o.C.Do("GET", apitest.WS(o.WS, "/media/"+id.String()), nil).Expect(200)); asset.Status != "failed" {
		t.Fatalf("status = %s", asset.Status)
	}
}
