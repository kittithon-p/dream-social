package media_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/media"
	"github.com/kittithon-p/dream-social/internal/platform/storage"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

func TestDetectMIME(t *testing.T) {
	webp := []byte("RIFF\x1a\x00\x00\x00WEBPVP8L\x0d\x00\x00\x00\x2f\x00\x00\x00\x10\x07\x10\x11\x11\x88\x88\xfe\x07\x00")
	cases := map[string][]byte{
		"image/jpeg":               {0xFF, 0xD8, 0xFF, 0xE0, 0, 0x10, 'J', 'F', 'I', 'F'},
		"image/png":                pngBytes(t, 4, 4, color.White),
		"image/gif":                []byte("GIF89a\x01\x00\x01\x00"),
		"image/webp":               webp,
		"video/mp4":                mp4Head("isom"),
		"video/quicktime":          mp4Head("qt  "),
		"application/pdf":          []byte("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n1 0 obj"),
		"text/html; charset=utf-8": []byte("<!DOCTYPE html><html>"),
	}
	for want, head := range cases {
		if got := media.DetectMIME(head); got != want {
			t.Errorf("DetectMIME = %q, want %q", got, want)
		}
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(webp))
	if err != nil || format != "webp" || cfg.Width != 1 || cfg.Height != 1 {
		t.Fatalf("webp DecodeConfig = %+v %s %v", cfg, format, err)
	}
}

func TestCoverAndThumbnailSizes(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3000, 2000))
	for _, p := range media.Presets {
		if b := media.Cover(src, p.Width, p.Height).Bounds(); b.Dx() != p.Width || b.Dy() != p.Height {
			t.Errorf("%s: got %v", p.Name, b)
		}
	}
	if b := media.Thumbnail(src, 400).Bounds(); b.Dx() != 400 || b.Dy() != 266 {
		t.Fatalf("thumbnail %v", b)
	}
	// Small sources are cropped to the aspect ratio but never upscaled.
	small := image.NewRGBA(image.Rect(0, 0, 600, 600))
	if b := media.Cover(small, 1080, 1350).Bounds(); b.Dx() != 480 || b.Dy() != 600 {
		t.Fatalf("small cover %v", b)
	}
}

func TestFFmpegProcessorWhenInstalled(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed; the no-op processor is used instead")
	}
	if media.NewVideoProcessor().Name() != "ffmpeg" {
		t.Fatal("ffprobe installed but ffmpeg processor not selected")
	}
}

func TestNoopProcessorSelectedWithoutFFprobe(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err == nil {
		t.Skip("ffprobe installed")
	}
	if media.NewVideoProcessor().Name() != "noop" {
		t.Fatal("expected noop processor")
	}
}

func mp4Head(brand string) []byte {
	b := []byte{0, 0, 0, 0x20, 'f', 't', 'y', 'p'}
	b = append(b, brand...)
	b = append(b, 0, 0, 2, 0)
	b = append(b, "isomiso2avc1mp41"...)
	return append(b, make([]byte, 600)...)
}

func pngBytes(t testing.TB, w, h int, c color.Color) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	img.Set(0, 0, color.RGBA{R: uint8(w), G: uint8(h), B: 7, A: 255}) //nolint:gosec // test data
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type mediaEnv struct {
	*apitest.Env
	svc   *media.Service
	local *storage.Local
}

func newMediaEnv(t *testing.T) *mediaEnv {
	me := &mediaEnv{}
	me.Env = apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		local, err := storage.NewLocal(t.TempDir(), e.URL, bytes.Repeat([]byte{3}, 32))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = local.Close() })
		me.local = local
		me.svc = media.New(e.Pool, local, media.Config{MaxImageBytes: 2 << 20, MaxVideoBytes: 8 << 20}, media.Noop{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
		me.svc.Routes(m.WS)
		me.svc.FileRoutes(m.Root)
	})
	return me
}

type uploadResp struct {
	Asset  media.AssetDTO `json:"asset"`
	Upload struct {
		Method  string            `json:"method"`
		URL     string            `json:"url"`
		Headers map[string]string `json:"headers"`
	} `json:"upload"`
}

type completeResp struct {
	Asset     media.AssetDTO      `json:"asset"`
	Duplicate *media.DuplicateDTO `json:"duplicate"`
}

// upload runs create → PUT → complete and returns the complete response.
func (me *mediaEnv) upload(c *apitest.Client, ws, brand uuid.UUID, name, ct string, data []byte) apitest.Resp {
	me.T.Helper()
	up := apitest.Data[uploadResp](c.Do("POST", apitest.WS(ws, "/media/uploads"), map[string]any{"brand_id": brand, "filename": name, "content_type": ct,
		"size_bytes": len(data), "tags": []string{"tcas", "#TCAS", "poster"}}).Expect(201))
	if up.Asset.Status != "uploading" || up.Upload.Method != "PUT" {
		me.T.Fatalf("upload = %+v", up)
	}
	me.Raw("PUT", up.Upload.URL, data, up.Upload.Headers).Expect(200)
	return c.Do("POST", apitest.WS(ws, "/media/"+up.Asset.ID.String()+"/complete"), nil)
}

func TestMediaUploadProcessDuplicateAndQuarantine(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	ctx := context.Background()
	img := pngBytes(t, 1200, 800, color.RGBA{R: 30, G: 80, B: 200, A: 255})

	done := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "poster.png", "image/png", img).Expect(200))
	a := done.Asset
	if a.Status != "processing" || a.MimeType != "image/png" || a.Width == nil || *a.Width != 1200 || done.Duplicate != nil || len(a.SHA256) != 64 {
		t.Fatalf("complete = %+v dup=%v", a, done.Duplicate)
	}
	if !strings.HasPrefix(a.StorageKey, "images/"+time.Now().In(time.FixedZone("ICT", 7*3600)).Format("2006-01")+"/") || len(a.Tags) != 2 {
		t.Fatalf("key=%s tags=%v", a.StorageKey, a.Tags)
	}
	// The worker step (outbox topic media.process) was enqueued in the same transaction.
	var n int
	_ = me.Pool.QueryRow(ctx, "SELECT count(*) FROM outbox_events WHERE topic = $1 AND payload->>'asset_id' = $2", media.TopicProcess, a.ID.String()).Scan(&n)
	if n != 1 {
		t.Fatalf("outbox events = %d", n)
	}
	if err := me.svc.Process(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := me.svc.Process(ctx, a.ID); err != nil { // idempotent
		t.Fatal(err)
	}
	got := apitest.Data[media.AssetDTO](o.C.Do("GET", apitest.WS(o.WS, "/media/"+a.ID.String()), nil).Expect(200))
	if got.Status != "ready" || len(got.Variants) != 5 || got.ThumbnailURL == nil || got.URL == nil {
		t.Fatalf("processed = %+v", got)
	}
	want := map[string][2]int{"thumbnail": {400, 266}, "1080x1350": {640, 800}, "1080x1080": {800, 800}, "1080x1920": {450, 800}, "1600x900": {1200, 675}}
	for name, wh := range want {
		v := got.Variants[name]
		if v.Width != wh[0] || v.Height != wh[1] || v.MimeType != "image/jpeg" || !strings.HasPrefix(v.Key, "thumbnails/") {
			t.Errorf("variant %s = %+v", name, v)
		}
	}
	// The signed thumbnail URL serves a real JPEG.
	res := me.Raw("GET", *got.ThumbnailURL, nil, nil).Expect(200)
	if media.DetectMIME(res.Body) != "image/jpeg" {
		t.Fatal("thumbnail is not a jpeg")
	}

	// Same bytes again: the client is told it is a duplicate (not blocked).
	dup := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "copy.png", "image/png", img).Expect(200))
	if dup.Duplicate == nil || dup.Duplicate.ID != a.ID || dup.Asset.DuplicateOf == nil || *dup.Asset.DuplicateOf != a.ID {
		t.Fatalf("duplicate not detected: %+v", dup)
	}
	// Duplicate detection is per brand.
	other := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandB, "poster.png", "image/png", img).Expect(200))
	if other.Duplicate != nil {
		t.Fatal("duplicate detected across brands")
	}

	// A ".jpg" that is really a PDF is quarantined.
	pdf := append([]byte("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n"), bytes.Repeat([]byte("x"), 600)...)
	r := me.upload(o.C, o.WS, o.BrandA, "poster.jpg", "image/jpeg", pdf).ExpectErr(422, "media_type_mismatch")
	if !strings.Contains(string(r.Body), "params") || !strings.Contains(string(r.Body), "application/pdf") {
		t.Fatalf("body: %s", r.Body)
	}
	var status string
	_ = me.Pool.QueryRow(ctx, "SELECT status FROM media_assets WHERE original_name = 'poster.jpg'").Scan(&status)
	if status != "quarantined" {
		t.Fatalf("status = %s", status)
	}
	// Declared size and type limits are enforced before any upload URL is issued.
	o.C.Do("POST", apitest.WS(o.WS, "/media/uploads"), map[string]any{"brand_id": o.BrandA, "filename": "big.png", "content_type": "image/png", "size_bytes": 3 << 20}).
		ExpectErr(422, "validation_failed")
	o.C.Do("POST", apitest.WS(o.WS, "/media/uploads"), map[string]any{"brand_id": o.BrandA, "filename": "x.svg", "content_type": "image/svg+xml", "size_bytes": 10}).
		ExpectErr(422, "validation_failed")
	// Completing before uploading is a conflict.
	up := apitest.Data[uploadResp](o.C.Do("POST", apitest.WS(o.WS, "/media/uploads"), map[string]any{"brand_id": o.BrandA, "filename": "late.png", "content_type": "image/png", "size_bytes": 10}).Expect(201))
	o.C.Do("POST", apitest.WS(o.WS, "/media/"+up.Asset.ID.String()+"/complete"), nil).ExpectErr(409, "upload_missing")

	// List/search/filter.
	list := func(qs string) []media.AssetDTO {
		return apitest.Data[[]media.AssetDTO](o.C.Do("GET", apitest.WS(o.WS, "/media"+qs), nil).Expect(200))
	}
	if l := list("?brand_id=" + o.BrandA.String() + "&q=copy"); len(l) != 1 || l[0].OriginalName != "copy.png" {
		t.Fatalf("search = %+v", l)
	}
	// A backslash in the query is an ordinary character, not the escape of the pattern. A file name has none (the upload
	// keeps the base name only), a description may.
	o.C.Do("PATCH", apitest.WS(o.WS, "/media/"+a.ID.String()), map[string]any{"alt_text": `C:\new`}).Expect(200)
	if l := list("?brand_id=" + o.BrandA.String() + "&q=" + url.QueryEscape(`C:\new`)); len(l) != 1 || l[0].ID != a.ID {
		t.Fatalf("search with a backslash = %+v", l)
	}
	if l := list("?tag=tcas&kind=image&brand_id=" + o.BrandB.String()); len(l) != 1 {
		t.Fatalf("tag filter = %d", len(l))
	}
	// Patch alt text and tags.
	p := apitest.Data[media.AssetDTO](o.C.Do("PATCH", apitest.WS(o.WS, "/media/"+a.ID.String()), map[string]any{"alt_text": "โปสเตอร์ TCAS", "tags": []string{"a", "A", "b"}}).Expect(200))
	if p.AltText != "โปสเตอร์ TCAS" || len(p.Tags) != 2 {
		t.Fatalf("patch = %+v", p)
	}
	o.C.Do("GET", apitest.WS(o.WS, "/media/"+a.ID.String()+"/usage"), nil).Expect(200)
	o.C.Do("DELETE", apitest.WS(o.WS, "/media/"+dup.Asset.ID.String()), nil).Expect(204)
	o.C.Do("GET", apitest.WS(o.WS, "/media/"+dup.Asset.ID.String()), nil).ExpectErr(404, "not_found")
}

func TestMediaVideoWithoutFFprobe(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	done := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "reel.mp4", "video/mp4", mp4Head("isom")).Expect(200))
	if done.Asset.Kind != "video" || done.Asset.Status != "processing" || !strings.HasPrefix(done.Asset.StorageKey, "videos/") {
		t.Fatalf("video = %+v", done.Asset)
	}
	if err := me.svc.Process(context.Background(), done.Asset.ID); err != nil {
		t.Fatal(err)
	}
	got := apitest.Data[media.AssetDTO](o.C.Do("GET", apitest.WS(o.WS, "/media/"+done.Asset.ID.String()), nil).Expect(200))
	var meta map[string]any
	_ = json.Unmarshal(got.Metadata, &meta)
	if got.Status != "ready" || meta["ffprobe"] != "unavailable" || got.SHA256 == "" {
		t.Fatalf("video processed = %+v meta=%v", got, meta)
	}
	// A video declared as an image is rejected by the purpose check, and an image declared as video is quarantined.
	o.C.Do("POST", apitest.WS(o.WS, "/media/uploads"), map[string]any{"brand_id": o.BrandA, "filename": "x.mp4", "content_type": "video/mp4", "size_bytes": 10, "purpose": "poster"}).
		ExpectErr(422, "validation_failed")
	me.upload(o.C, o.WS, o.BrandA, "fake.mov", "video/quicktime", pngBytes(t, 10, 10, color.Black)).ExpectErr(422, "media_type_mismatch")
}

func TestMediaSignedURLExpiry(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	a := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "a.png", "image/png", pngBytes(t, 20, 20, color.White)).Expect(200)).Asset
	before := time.Now()
	got := apitest.Data[media.AssetDTO](o.C.Do("GET", apitest.WS(o.WS, "/media/"+a.ID.String()+"?url_ttl=120"), nil).Expect(200))
	if got.URLExpiresAt == nil || got.URLExpiresAt.Sub(before) > 125*time.Second || got.URLExpiresAt.Sub(before) < 110*time.Second {
		t.Fatalf("expires at %v", got.URLExpiresAt)
	}
	me.Raw("GET", *got.URL, nil, nil).Expect(200)
	me.local.SetClock(func() time.Time { return time.Now().Add(3 * time.Minute) })
	me.Raw("GET", *got.URL, nil, nil).Expect(http.StatusForbidden)
	o.C.Do("GET", apitest.WS(o.WS, "/media/"+a.ID.String()+"?url_ttl=5"), nil).ExpectErr(422, "validation_failed")
	// SignedURL used by the publishing engine honours a per-call TTL.
	u, err := me.svc.SignedURL(context.Background(), a.StorageKey, 24*time.Hour)
	if err != nil || !strings.Contains(u, "/api/v1/media-files/") {
		t.Fatalf("signed url %s %v", u, err)
	}
}

func TestMediaTenantAndBrandIsolation(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	a := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "a.png", "image/png", pngBytes(t, 20, 20, color.White)).Expect(200)).Asset
	b := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandB, "b.png", "image/png", pngBytes(t, 21, 21, color.White)).Expect(200)).Asset

	// An editor limited to brand B cannot see, change or upload into brand A (404, not 403).
	ed := me.User("editor@example.com", "Editor B")
	me.Member(o.WS, ed, apitest.RoleEditor, []uuid.UUID{o.BrandB})
	ec := me.As(ed)
	ec.Do("GET", apitest.WS(o.WS, "/media/"+a.ID.String()), nil).ExpectErr(404, "not_found")
	ec.Do("PATCH", apitest.WS(o.WS, "/media/"+a.ID.String()), map[string]any{"alt_text": "x"}).ExpectErr(404, "not_found")
	ec.Do("DELETE", apitest.WS(o.WS, "/media/"+a.ID.String()), nil).ExpectErr(404, "not_found")
	ec.Do("POST", apitest.WS(o.WS, "/media/"+a.ID.String()+"/complete"), nil).ExpectErr(404, "not_found")
	ec.Do("POST", apitest.WS(o.WS, "/media/uploads"), map[string]any{"brand_id": o.BrandA, "filename": "x.png", "content_type": "image/png", "size_bytes": 10}).ExpectErr(404, "not_found")
	ec.Do("GET", apitest.WS(o.WS, "/media?brand_id="+o.BrandA.String()), nil).ExpectErr(404, "not_found")
	l := apitest.Data[[]media.AssetDTO](ec.Do("GET", apitest.WS(o.WS, "/media"), nil).Expect(200))
	if len(l) != 1 || l[0].ID != b.ID {
		t.Fatalf("brand-limited list = %+v", l)
	}
	ec.Do("GET", apitest.WS(o.WS, "/media/"+b.ID.String()), nil).Expect(200)
	// A viewer can read but not manage.
	v := me.User("viewer@example.com", "Viewer")
	me.Member(o.WS, v, apitest.RoleViewer, nil)
	me.As(v).Do("POST", apitest.WS(o.WS, "/media/uploads"), map[string]any{"brand_id": o.BrandA, "filename": "x.png", "content_type": "image/png", "size_bytes": 10}).ExpectErr(403, "forbidden")

	// Another tenant sees nothing, even with a known id.
	o2 := me.NewOwner("other@example.com", nil)
	o2.C.Do("GET", apitest.WS(o.WS, "/media/"+a.ID.String()), nil).ExpectErr(404, "not_found")
	o2.C.Do("GET", apitest.WS(o2.WS, "/media/"+a.ID.String()), nil).ExpectErr(404, "not_found")
	o2.C.Do("POST", apitest.WS(o2.WS, "/media/uploads"), map[string]any{"brand_id": o.BrandA, "filename": "x.png", "content_type": "image/png", "size_bytes": 10}).ExpectErr(404, "not_found")
}

func TestMediaFolders(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	type folder struct {
		ID       uuid.UUID  `json:"id"`
		ParentID *uuid.UUID `json:"parent_id"`
		Name     string     `json:"name"`
	}
	mk := func(name string, parent *uuid.UUID) folder {
		return apitest.Data[folder](o.C.Do("POST", apitest.WS(o.WS, "/media-folders"), map[string]any{"brand_id": o.BrandA, "name": name, "parent_id": parent}).Expect(201))
	}
	root := mk("TCAS69", nil)
	child := mk("รอบ 3", &root.ID)
	o.C.Do("POST", apitest.WS(o.WS, "/media-folders"), map[string]any{"brand_id": o.BrandA, "name": "tcas69"}).ExpectErr(422, "validation_failed") // case-insensitive unique
	o.C.Do("POST", apitest.WS(o.WS, "/media-folders"), map[string]any{"brand_id": o.BrandA, "name": "a/b"}).ExpectErr(422, "validation_failed")
	// A folder of brand B cannot be the parent of a brand A folder.
	other := apitest.Data[folder](o.C.Do("POST", apitest.WS(o.WS, "/media-folders"), map[string]any{"brand_id": o.BrandB, "name": "B"}).Expect(201))
	o.C.Do("POST", apitest.WS(o.WS, "/media-folders"), map[string]any{"brand_id": o.BrandA, "name": "x", "parent_id": other.ID}).ExpectErr(422, "validation_failed")
	// Cycle prevention.
	o.C.Do("PATCH", apitest.WS(o.WS, "/media-folders/"+root.ID.String()), map[string]any{"parent_id": child.ID}).ExpectErr(422, "validation_failed")
	o.C.Do("PATCH", apitest.WS(o.WS, "/media-folders/"+root.ID.String()), map[string]any{"parent_id": root.ID}).ExpectErr(422, "validation_failed")
	renamed := apitest.Data[folder](o.C.Do("PATCH", apitest.WS(o.WS, "/media-folders/"+child.ID.String()), map[string]any{"name": "รอบ 3 (Admission)"}).Expect(200))
	if renamed.Name != "รอบ 3 (Admission)" || renamed.ParentID == nil || *renamed.ParentID != root.ID {
		t.Fatalf("renamed = %+v", renamed)
	}
	// Assets can be filed into a folder of their brand only.
	a := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "a.png", "image/png", pngBytes(t, 20, 20, color.White)).Expect(200)).Asset
	o.C.Do("PATCH", apitest.WS(o.WS, "/media/"+a.ID.String()), map[string]any{"folder_id": other.ID}).ExpectErr(422, "validation_failed")
	o.C.Do("PATCH", apitest.WS(o.WS, "/media/"+a.ID.String()), map[string]any{"folder_id": child.ID}).Expect(200)
	if l := apitest.Data[[]media.AssetDTO](o.C.Do("GET", apitest.WS(o.WS, "/media?folder_id="+child.ID.String()), nil).Expect(200)); len(l) != 1 {
		t.Fatalf("folder filter = %d", len(l))
	}
	// Deleting the parent removes the subtree and moves assets to the root.
	o.C.Do("DELETE", apitest.WS(o.WS, "/media-folders/"+root.ID.String()), nil).Expect(204)
	if l := apitest.Data[[]folder](o.C.Do("GET", apitest.WS(o.WS, "/media-folders?brand_id="+o.BrandA.String()), nil).Expect(200)); len(l) != 0 {
		t.Fatalf("folders left = %+v", l)
	}
	if got := apitest.Data[media.AssetDTO](o.C.Do("GET", apitest.WS(o.WS, "/media/"+a.ID.String()), nil).Expect(200)); got.FolderID != nil {
		t.Fatal("asset still in a deleted folder")
	}
}

// Without ffprobe the shape and length still come from the file, at upload and for videos stored without them.
func TestAVideoKeepsItsShapeWithoutFFprobe(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	file := media.MovieForTests(720, 1280)
	id := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "reel.mp4", "video/mp4", file).Expect(200)).Asset.ID
	ctx := context.Background()
	if err := me.svc.Process(ctx, id); err != nil {
		t.Fatal(err)
	}
	shape := func() string {
		var s string
		if err := me.Pool.QueryRow(ctx, "SELECT COALESCE(width, 0) || 'x' || COALESCE(height, 0) || ' ' || COALESCE(duration_ms, 0) FROM media_assets WHERE id = $1", id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if got := shape(); got != "720x1280 15000" {
		t.Fatal(got)
	}
	// As stored before this was read.
	if _, err := me.Pool.Exec(ctx, "UPDATE media_assets SET width = NULL, height = NULL, duration_ms = NULL WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	if err := me.svc.DescribeVideos(ctx); err != nil {
		t.Fatal(err)
	}
	if got := shape(); got != "720x1280 15000" {
		t.Fatal("not caught up:", got)
	}
	// A file that is gone is not asked about again.
	if _, err := me.Pool.Exec(ctx, "UPDATE media_assets SET width = NULL, height = NULL, metadata = metadata - 'video_boxes', storage_key = 'videos/gone.mp4' WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	if err := me.svc.DescribeVideos(ctx); err != nil {
		t.Fatal(err)
	}
	var marked string
	if err := me.Pool.QueryRow(ctx, "SELECT COALESCE(metadata->>'video_boxes', '') FROM media_assets WHERE id = $1", id).Scan(&marked); err != nil || marked != "false" {
		t.Fatal(marked, err)
	}
}
