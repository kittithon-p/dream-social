package media_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/kittithon-p/dream-social/internal/media"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

// A video is copied to a temp file to remove its metadata. A temp directory that cannot be written ends in a clear
// failed state instead of "processing" for ever, with or without ffmpeg: an uncleaned video is never published.
func TestMediaVideoWithoutWritableTempDir(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	upload := func(name string) media.AssetDTO {
		return apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, name, "video/mp4", mp4Head("isom")).Expect(200)).Asset
	}
	first, second := upload("a.mp4"), upload("b.mp4")
	t.Setenv("TMPDIR", "/nonexistent")
	if err := me.svc.Process(context.Background(), first.ID); err != nil {
		t.Fatal(err)
	}
	get := func(a media.AssetDTO) media.AssetDTO {
		return apitest.Data[media.AssetDTO](o.C.Do("GET", apitest.WS(o.WS, "/media/"+a.ID.String()), nil).Expect(200))
	}
	if got := get(first); got.Status != "failed" || got.URL != nil {
		t.Fatalf("without ffmpeg = %+v", got)
	}
	withTools := media.New(me.Pool, me.local, media.Config{MaxVideoBytes: 8 << 20}, media.FFmpeg{FFprobe: "/bin/false"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := withTools.Process(context.Background(), second.ID); err != nil {
		t.Fatal(err)
	}
	if got := get(second); got.Status != "failed" || got.ProcessingError == nil || !strings.Contains(*got.ProcessingError, "temporary files") {
		t.Fatalf("temp dir missing = %+v", got)
	}
}
