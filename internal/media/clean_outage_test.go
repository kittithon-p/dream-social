package media_test

import (
	"bytes"
	"context"
	"image/color"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/media"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/store"
)

// A storage that is down says nothing about the files: nobody loses an attempt, and all are cleaned once it is back.
func TestCleaningSurvivesAStorageOutage(t *testing.T) {
	me, st := newTroubledEnv(t, time.Minute)
	o := me.NewOwner("owner@example.com", nil)
	for _, shade := range []color.Color{color.White, color.Black, color.Gray{Y: 9}} {
		a := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "a.jpg", "image/jpeg", gpsJPEG(t, shade)).Expect(200)).Asset
		if err := me.svc.Process(context.Background(), a.ID); err != nil {
			t.Fatal(err)
		}
		raw := gpsJPEG(t, shade)
		key := me.text(t, "SELECT storage_key FROM media_assets WHERE id = $1", a.ID)
		if err := me.local.Put(context.Background(), key, bytes.NewReader(raw), int64(len(raw)), "image/jpeg"); err != nil {
			t.Fatal(err)
		}
	}
	me.sql(t, "UPDATE media_assets SET metadata_cleaned_at = NULL")
	handlers := map[string]outbox.Handler{}
	me.svc.RegisterHandlers(handlers)
	run := func() error { return handlers[media.TopicClean](context.Background(), store.OutboxEvent{}) }
	st.down.Store(true)
	for range 8 {
		if err := run(); err == nil {
			t.Fatal("the task did not fail")
		}
	}
	if got := me.text(t, "SELECT sum(metadata_clean_attempts)::text FROM media_assets"); got != "0" {
		t.Fatal("attempts used up by an outage:", got)
	}
	st.down.Store(false)
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if got := me.text(t, "SELECT count(*)::text FROM media_assets WHERE metadata_cleaned_at IS NULL"); got != "0" {
		t.Fatal("left", got)
	}
}

// A file that is gone does not stop the others from being cleaned.
func TestCleaningGoesOnPastAMissingFile(t *testing.T) {
	me := newMediaEnv(t)
	o := me.NewOwner("owner@example.com", nil)
	for _, shade := range []color.Color{color.White, color.Black, color.Gray{Y: 9}} {
		a := apitest.Data[completeResp](me.upload(o.C, o.WS, o.BrandA, "a.jpg", "image/jpeg", gpsJPEG(t, shade)).Expect(200)).Asset
		if err := me.svc.Process(context.Background(), a.ID); err != nil {
			t.Fatal(err)
		}
	}
	me.sql(t, "UPDATE media_assets SET metadata_cleaned_at = NULL")
	gone := me.text(t, "SELECT storage_key FROM media_assets ORDER BY id LIMIT 1")
	if err := me.local.Delete(context.Background(), gone); err != nil {
		t.Fatal(err)
	}
	handlers := map[string]outbox.Handler{}
	me.svc.RegisterHandlers(handlers)
	if err := handlers[media.TopicClean](context.Background(), store.OutboxEvent{}); err != nil {
		t.Fatal(err)
	}
	if got := me.text(t, "SELECT count(*) FILTER (WHERE metadata_cleaned_at IS NOT NULL)::text || '|' || max(metadata_clean_attempts)::text FROM media_assets"); got != "2|5" {
		t.Fatal(got)
	}
}
