package media_test

import (
	"bytes"
	"context"
	"errors"
	"image/color"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/kittithon-p/dream-social/internal/media"
	"github.com/kittithon-p/dream-social/internal/platform/storage"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

// troubledStorage copies slowly and can refuse to store variants.
type troubledStorage struct {
	*storage.Local
	copyTakes time.Duration
	copies    atomic.Int32
	down      atomic.Bool
}

func (s *troubledStorage) Copy(ctx context.Context, src, dst string) error {
	s.copies.Add(1)
	select {
	case <-time.After(s.copyTakes):
	case <-ctx.Done():
		return ctx.Err()
	}
	return s.Local.Copy(ctx, src, dst)
}

func (s *troubledStorage) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	if s.down.Load() {
		return errors.New("storage is down")
	}
	return s.Local.Put(ctx, key, r, size, contentType)
}

func newTroubledEnv(t *testing.T, requestTimeout time.Duration) (*mediaEnv, *troubledStorage) {
	me := &mediaEnv{}
	st := &troubledStorage{}
	me.Env = apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		local, err := storage.NewLocal(t.TempDir(), e.URL, bytes.Repeat([]byte{3}, 32))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = local.Close() })
		me.local, st.Local = local, local
		me.svc = media.New(e.Pool, st, media.Config{}, media.Noop{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
		m.WS.Group(func(r chi.Router) {
			r.Use(middleware.Timeout(requestTimeout))
			me.svc.Routes(r)
		})
		m.Root.Handle(storage.LocalFilesPath+"{token}", local)
	})
	return me, st
}

func TestSlowCopyOutlivesTheRequestTimeout(t *testing.T) {
	me, st := newTroubledEnv(t, 5*time.Second)
	o := me.NewOwner("owner@example.com", nil)
	st.copyTakes = 7 * time.Second
	me.upload(o.C, o.WS, o.BrandA, "p.png", "image/png", pngBytes(t, 40, 40, color.White)).Expect(200)
}

// A short outage of the storage must not use up the attempts that exist for pictures that kill the worker.
func TestStorageOutageDoesNotCondemnAPicture(t *testing.T) {
	me, st := newTroubledEnv(t, time.Minute)
	o := me.NewOwner("owner@example.com", nil)
	id := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "p.png", "image/png", pngBytes(t, 100, 100, color.White)).Expect(200)).Asset.ID
	st.down.Store(true)
	for range 5 {
		if err := me.svc.Process(context.Background(), id); err == nil {
			t.Fatal("processing succeeded without storage")
		}
	}
	st.down.Store(false)
	if err := me.svc.Process(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if got := apitest.Data[media.AssetDTO](o.C.Do("GET", apitest.WS(o.WS, "/media/"+id.String()), nil).Expect(200)); got.Status != "ready" {
		t.Fatalf("status = %s", got.Status)
	}
}

// Each check copies the whole file, so calls that arrive together wait for the first one.
func TestOneUploadIsCopiedOnce(t *testing.T) {
	me, st := newTroubledEnv(t, time.Minute)
	o := me.NewOwner("owner@example.com", nil)
	img := pngBytes(t, 40, 40, color.White)
	up := apitest.Data[uploadResp](o.C.Do("POST", apitest.WS(o.WS, "/media/uploads"), map[string]any{"brand_id": o.BrandA,
		"filename": "p.png", "content_type": "image/png", "size_bytes": len(img)}).Expect(201))
	me.Raw("PUT", up.Upload.URL, img, up.Upload.Headers).Expect(200)
	st.copyTakes = time.Second
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			o.C.Do("POST", apitest.WS(o.WS, "/media/"+up.Asset.ID.String()+"/complete"), nil).Expect(200)
		}()
	}
	wg.Wait()
	if n := st.copies.Load(); n != 1 {
		t.Fatalf("the file was copied %d times", n)
	}
}
