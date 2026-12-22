package media_test

import (
	"context"
	"image/color"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/kittithon-p/dream-social/internal/media"
	"github.com/kittithon-p/dream-social/internal/platform/storage"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

// The whole upload flow against a real S3 server. Run internal/platform/storage with TEST_S3_ENDPOINT first: it
// creates the bucket.
func TestLiveS3MediaFlow(t *testing.T) {
	endpoint := os.Getenv("TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("TEST_S3_ENDPOINT not set")
	}
	if !strings.HasPrefix(endpoint, "http://127.0.0.1:") && !strings.HasPrefix(endpoint, "http://localhost:") {
		t.Fatalf("TEST_S3_ENDPOINT must be a local server, got %q", endpoint)
	}
	st, err := storage.NewS3(context.Background(), storage.S3Config{Bucket: "ds-live-test", Region: "us-east-1", Endpoint: endpoint,
		AccessKeyID: "devaccess", SecretAccessKey: "devsecret123", ForcePathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	me := &mediaEnv{}
	me.Env = apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		me.svc = media.New(e.Pool, st, media.Config{}, media.Noop{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
		me.svc.Routes(m.WS)
	})
	o := me.NewOwner("owner@example.com", nil)
	img := pngBytes(t, 1200, 800, color.White)
	id := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "p.png", "image/png", img).Expect(200)).Asset.ID
	if err := me.svc.Process(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	got := apitest.Data[media.AssetDTO](o.C.Do("GET", apitest.WS(o.WS, "/media/"+id.String()), nil).Expect(200))
	if got.Status != "ready" || len(got.Variants) != 5 || got.URL == nil || got.ThumbnailURL == nil {
		t.Fatalf("processed = %+v", got)
	}
	if res := me.Raw("GET", *got.URL, nil, nil).Expect(200); string(res.Body) != string(img) {
		t.Fatal("downloaded file differs")
	}
	if res := me.Raw("GET", *got.ThumbnailURL, nil, nil).Expect(200); media.DetectMIME(res.Body) != "image/jpeg" {
		t.Fatal("thumbnail is not a jpeg")
	}
}
