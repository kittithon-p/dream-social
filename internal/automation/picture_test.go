package automation_test

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/kittithon-p/dream-social/internal/media"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/platform/storage"
)

// The article's picture goes into the library once and onto the draft; an address that cannot be used leaves a draft
// without one.
func TestArticlePictureIsAttachedToTheDraft(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1200, 800))); err != nil {
		t.Fatal(err)
	}
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/page.png" {
			_, _ = io.WriteString(w, "<html>not a picture</html>")
			return
		}
		_, _ = w.Write(buf.Bytes())
	}))
	t.Cleanup(site.Close)
	f := setup(t, nil)
	local, err := storage.NewLocal(t.TempDir(), "http://app.test", bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = local.Close() })
	lib := media.New(f.env.Pool, local, media.Config{}, media.Noop{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	lib.Fetcher = safehttp.New(safehttp.Options{AllowPrefixes: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}, AllowAnyPort: true})
	f.svc.Media = lib
	// Off unless chosen: a rule without the switch never fetches the picture.
	plain := f.rule("article_published", nil, map[string]any{"type": "create_draft"})
	first := f.article("ก่อนเปิด")
	f.exec("UPDATE articles SET feature_image_url = $1 WHERE id = $2", site.URL+"/feature.png", first.ArticleID)
	if err := f.svc.OnArticle(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	if got := f.scalar("SELECT (SELECT count(*) FROM media_assets)::text || '|' || (SELECT count(*) FROM post_media)::text"); got != "0|0" {
		t.Fatal(got)
	}
	f.exec("UPDATE automations SET status = 'paused' WHERE id = $1", plain.ID)
	f.rule("article_published", nil, map[string]any{"type": "create_draft", "attach_picture": true})
	run := func(picture string) {
		ev := f.article("ข่าว")
		f.exec("UPDATE articles SET feature_image_url = $1 WHERE id = $2", picture, ev.ArticleID)
		if err := f.svc.OnArticle(context.Background(), ev); err != nil {
			t.Fatal(err)
		}
	}
	run(site.URL + "/feature.png")
	run(site.URL + "/feature.png")
	if got := f.scalar("SELECT (SELECT count(*) FROM media_assets)::text || '|' || (SELECT count(*) FROM post_media)::text || '|' || (SELECT string_agg(DISTINCT status, ',') FROM media_assets)"); got != "1|2|ready" {
		t.Fatal(got)
	}
	run(site.URL + "/page.png")
	run("http://169.254.169.254/latest/meta-data")
	if got := f.scalar("SELECT (SELECT count(*) FROM posts)::text || '|' || (SELECT count(*) FROM post_media)::text"); got != "5|2" {
		t.Fatal(got)
	}
	if got := f.scalar("SELECT count(*)::text FROM automation_runs WHERE output::text LIKE '%article picture not used%'"); got != "2" {
		t.Fatal(got)
	}
}
