package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestLocalList(t *testing.T) {
	l, err := NewLocal(t.TempDir(), "http://app.test", bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	ctx := context.Background()
	if got, err := l.List(ctx, IncomingPrefix, time.Now(), 10); err != nil || len(got) != 0 {
		t.Fatal("missing prefix", got, err)
	}
	for _, k := range []string{"incoming/images/2026-12/a.png", "incoming/videos/2026-12/b.mp4", "images/2026-12/c.png"} {
		if err := l.Put(ctx, k, strings.NewReader("x"), 1, "image/png"); err != nil {
			t.Fatal(err)
		}
	}
	got, err := l.List(ctx, IncomingPrefix, time.Now().Add(time.Minute), 10)
	slices.Sort(got)
	if err != nil || !slices.Equal(got, []string{"incoming/images/2026-12/a.png", "incoming/videos/2026-12/b.mp4"}) {
		t.Fatal(got, err)
	}
	if got, _ := l.List(ctx, IncomingPrefix, time.Now().Add(time.Minute), 1); len(got) != 1 {
		t.Fatal("limit", got)
	}
	if got, _ := l.List(ctx, IncomingPrefix, time.Now().Add(-time.Minute), 10); len(got) != 0 {
		t.Fatal("too new", got)
	}
}

func TestS3List(t *testing.T) {
	old := time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339)
	fresh := time.Now().UTC().Format(time.RFC3339)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Method != http.MethodGet || q.Get("list-type") != "2" || q.Get("prefix") != IncomingPrefix || r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		// Two pages.
		key, at, more := "incoming/a", old, true
		if q.Get("continuation-token") == "next" {
			key, at, more = "incoming/b", fresh, false
		}
		w.Header().Set("Content-Type", "application/xml")
		_, _ = io.WriteString(w, fmt.Sprintf("<ListBucketResult><IsTruncated>%v</IsTruncated><NextContinuationToken>next</NextContinuationToken>"+
			"<Contents><Key>%s</Key><LastModified>%s</LastModified></Contents></ListBucketResult>", more, key, at))
	}))
	defer srv.Close()
	s, err := NewS3(context.Background(), S3Config{Bucket: "b", Region: "ap-southeast-1", Endpoint: srv.URL, AccessKeyID: "AKIATEST", SecretAccessKey: "secret", ForcePathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.List(context.Background(), IncomingPrefix, time.Now().Add(-24*time.Hour), 10)
	if err != nil || !slices.Equal(got, []string{"incoming/a"}) {
		t.Fatal(got, err)
	}
}
