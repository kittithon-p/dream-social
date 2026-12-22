package media_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/media"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/store"
)

// gpsJPEG is a 40x20 photo whose EXIF holds a location and says "turn a quarter".
func gpsJPEG(t *testing.T, shade color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := range 20 {
		for x := range 40 {
			img.Set(x, y, shade)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	exif := []byte("Exif\x00\x00MM\x00*\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00GPS-13.7563,100.5018")
	seg := append([]byte{0xFF, 0xE1, 0, byte(len(exif) + 2)}, exif...)
	return append(append(append([]byte{}, buf.Bytes()[:2]...), seg...), buf.Bytes()[2:]...)
}

func (me *mediaEnv) read(t *testing.T, key string) []byte {
	t.Helper()
	rc, err := me.local.Get(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestUploadedPhotoLosesItsLocation(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	data := gpsJPEG(t, color.White)
	a := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "holiday.jpg", "image/jpeg", data).Expect(200)).Asset
	// The api does not turn pictures: it is shown once the worker has done that.
	if a.URL != nil || *a.Width != 20 || *a.Height != 40 {
		t.Fatalf("asset = %+v", a)
	}
	if bytes.Contains(me.read(t, a.StorageKey), []byte("GPS-")) {
		t.Fatal("stored with its location")
	}
	if err := me.svc.Process(context.Background(), a.ID); err != nil {
		t.Fatal(err)
	}
	a = apitest.Data[media.AssetDTO](o.C.Do("GET", apitest.WS(o.WS, "/media/"+a.ID.String()), nil).Expect(200))
	if a.URL == nil || *a.Width != 20 || *a.Height != 40 {
		t.Fatalf("asset = %+v", a)
	}
	got := me.Raw("GET", *a.URL, nil, nil).Expect(200).Body
	if bytes.Contains(got, []byte("GPS-")) || bytes.Contains(got, []byte("Exif")) || int(a.SizeBytes) != len(got) {
		t.Fatal("what can be downloaded still has metadata", len(got), a.SizeBytes)
	}
	// The upload itself is gone too, and the same photo again is still recognised.
	if n := me.text(t, "SELECT count(*)::text FROM media_assets WHERE metadata_cleaned_at IS NULL"); n != "0" {
		t.Fatal(n)
	}
	again := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "again.jpg", "image/jpeg", data).Expect(200))
	if again.Duplicate == nil {
		t.Fatal("duplicate not found")
	}
}

// An asset stored before the cleaning existed is never shown with its metadata, and is cleaned once.
func TestExistingAssetIsCleanedBeforeUse(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	a := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "old.jpg", "image/jpeg", gpsJPEG(t, color.Black)).Expect(200)).Asset
	if err := me.svc.Process(context.Background(), a.ID); err != nil {
		t.Fatal(err)
	}
	// Put the original back, as an installation from before would have it.
	raw := gpsJPEG(t, color.Black)
	if err := me.local.Put(context.Background(), a.StorageKey, bytes.NewReader(raw), int64(len(raw)), "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	me.sql(t, "UPDATE media_assets SET metadata_cleaned_at = NULL, size_bytes = $1", len(raw))
	old := apitest.Data[media.AssetDTO](o.C.Do("GET", apitest.WS(o.WS, "/media/"+a.ID.String()), nil).Expect(200))
	if old.URL != nil {
		t.Fatal("an uncleaned file was signed")
	}
	cleaned, err := me.svc.Clean(context.Background(), a.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The old file stays while links to it may be in use, then goes.
	if cleaned.MetadataCleanedAt == nil || cleaned.StorageKey == a.StorageKey || bytes.Contains(me.read(t, cleaned.StorageKey), []byte("GPS-")) || !me.exists(a.StorageKey) {
		t.Fatalf("%+v", cleaned)
	}
	second, err := me.svc.Clean(context.Background(), a.ID)
	if err != nil || second.StorageKey != cleaned.StorageKey {
		t.Fatal(err)
	}
	me.svc.SetClock(func() time.Time { return time.Now().Add(169 * time.Hour) })
	if err := me.svc.Purge(context.Background()); err != nil {
		t.Fatal(err)
	}
	if me.exists(a.StorageKey) || !me.exists(cleaned.StorageKey) {
		t.Fatal("the file with the location was not removed")
	}
}

func TestUploadedVideoLosesItsLocation(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	atom := func(kind string, body string) string {
		n := len(body) + 8
		return string([]byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)}) + kind + body
	}
	data := []byte(atom("ftyp", "isom\x00\x00\x02\x00isommp41") + atom("moov", atom("udta", atom("\xa9xyz", "GPS-13.7563,100.5018"))) + atom("mdat", "frames"))
	a := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "clip.mp4", "video/mp4", data).Expect(200)).Asset
	if a.URL != nil {
		t.Fatal("signed before it was cleaned")
	}
	_ = me.svc.Process(context.Background(), a.ID) // without ffprobe the video is kept as it is
	got := apitest.Data[media.AssetDTO](o.C.Do("GET", apitest.WS(o.WS, "/media/"+a.ID.String()), nil).Expect(200))
	if got.URL == nil {
		t.Fatalf("%+v", got)
	}
	body := me.Raw("GET", *got.URL, nil, nil).Expect(200).Body
	if bytes.Contains(body, []byte("GPS-")) || len(body) != len(data) || !bytes.HasSuffix(body, []byte("frames")) {
		t.Fatal("location in the video that can be downloaded")
	}
}

// Files from before an update are worked through by one task at a time, so that cleaning holds one worker slot.
func TestQueueCleaning(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	for _, shade := range []color.Color{color.White, color.Black, color.Gray{Y: 9}} {
		a := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "a.jpg", "image/jpeg", gpsJPEG(t, shade)).Expect(200)).Asset
		if err := me.svc.Process(context.Background(), a.ID); err != nil {
			t.Fatal(err)
		}
	}
	me.sql(t, "UPDATE media_assets SET metadata_cleaned_at = NULL")
	for range 2 {
		if err := me.svc.QueueCleaning(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if n := me.text(t, "SELECT count(*)::text FROM outbox_events WHERE topic = 'media.clean'"); n != "1" {
		t.Fatal("queued", n)
	}
	handlers := map[string]outbox.Handler{}
	me.svc.RegisterHandlers(handlers)
	if err := handlers[media.TopicClean](context.Background(), store.OutboxEvent{}); err != nil {
		t.Fatal(err)
	}
	if n := me.text(t, "SELECT count(*)::text FROM media_assets WHERE metadata_cleaned_at IS NULL"); n != "0" {
		t.Fatal("left", n)
	}
}
