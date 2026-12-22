package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestKeyLayout(t *testing.T) {
	bkk, _ := time.LoadLocation("Asia/Bangkok")
	id := uuid.MustParse("01900000-0000-7000-8000-000000000001")
	// 2026-11-30 18:30 UTC is already December in Bangkok.
	k, err := Key("poster", time.Date(2026, 11, 30, 18, 30, 0, 0, time.UTC), bkk, id, ".JPG")
	if err != nil || k != "posters/2026-12/"+id.String()+".jpg" {
		t.Fatalf("key = %q, %v", k, err)
	}
	for p, dir := range map[string]string{"reel": "reels", "image": "images", "video": "videos", "thumbnail": "thumbnails"} {
		if k, _ := Key(p, time.Now(), bkk, id, "mp4"); !strings.HasPrefix(k, dir+"/") {
			t.Errorf("%s -> %s", p, k)
		}
	}
	if _, err := Key("banner", time.Now(), nil, id, "jpg"); err == nil {
		t.Fatal("unknown purpose accepted")
	}
	if _, err := Key("image", time.Now(), nil, id, "../x"); err == nil {
		t.Fatal("bad extension accepted")
	}
	if v := VariantKey("posters/2026-12/abc.png", "1080x1350", "jpg"); v != "thumbnails/2026-12/abc-1080x1350.jpg" {
		t.Fatalf("variant = %s", v)
	}
	for _, bad := range []string{"", "/abs", "a/../b", "a//b", "a\\b", "a?b", "a/./b", "a\x00b"} {
		if ValidKey(bad) {
			t.Errorf("ValidKey(%q) = true", bad)
		}
	}
}

func TestLocalSignedURLs(t *testing.T) {
	dir := t.TempDir()
	l, err := NewLocal(dir, "http://app.test", bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	l.SetClock(func() time.Time { return now })
	srv := httptest.NewServer(l)
	defer srv.Close()
	ctx := context.Background()
	key := "images/2026-12/a.png"

	putURL, headers, err := l.PresignPut(ctx, key, "image/png", 5, time.Minute)
	if err != nil || headers["Content-Type"] != "image/png" || !strings.HasPrefix(putURL, "http://app.test"+LocalFilesPath) {
		t.Fatalf("put url %s %v %v", putURL, headers, err)
	}
	put := func(u, ct string, body string) int {
		req, _ := http.NewRequest(http.MethodPut, srv.URL+strings.TrimPrefix(u, "http://app.test"), strings.NewReader(body))
		req.Header.Set("Content-Type", ct)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	if s := put(putURL, "image/jpeg", "hello"); s != 400 {
		t.Fatalf("wrong content type: %d", s)
	}
	if s := put(putURL, "image/png", "hello world"); s != 400 {
		t.Fatalf("wrong size: %d", s)
	}
	if s := put(putURL, "image/png", "hello"); s != 200 {
		t.Fatalf("put: %d", s)
	}
	head, err := l.ReadHead(ctx, key, 3)
	if err != nil || string(head) != "hel" {
		t.Fatalf("head %q %v", head, err)
	}
	getURL, _ := l.PresignGet(ctx, key, time.Hour)
	get := func(u string) (int, string) {
		res, err := http.Get(srv.URL + strings.TrimPrefix(u, "http://app.test"))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	if s, body := get(getURL); s != 200 || body != "hello" {
		t.Fatalf("get %d %q", s, body)
	}
	// A PUT token cannot be used to read and vice versa.
	if s, _ := get(putURL); s != 403 {
		t.Fatalf("put token used for GET: %d", s)
	}
	// Tampering breaks the signature.
	if s, _ := get(getURL[:len(getURL)-2] + "AA"); s != 403 {
		t.Fatalf("tampered: %d", s)
	}
	// Expiry: valid just before, rejected after the TTL.
	now = now.Add(59 * time.Minute)
	if s, _ := get(getURL); s != 200 {
		t.Fatalf("before expiry: %d", s)
	}
	now = now.Add(2 * time.Minute)
	if s, _ := get(getURL); s != 403 {
		t.Fatalf("after expiry: %d", s)
	}
	if err := l.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Get(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
	if err := l.Put(ctx, "../escape", strings.NewReader("x"), 1, "text/plain"); err == nil {
		t.Fatal("path traversal accepted")
	}
}

// fakeS3 is a minimal path-style S3 endpoint that insists on SigV4 authentication (header or presigned query).
type fakeS3 struct {
	mu      sync.Mutex
	objects map[string][]byte
	types   map[string]string
	seen    []string
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	q := r.URL.Query()
	auth := r.Header.Get("Authorization")
	signedHeader := strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=AKIATEST/") && strings.Contains(auth, "Signature=") && r.Header.Get("X-Amz-Date") != ""
	presigned := q.Get("X-Amz-Algorithm") == "AWS4-HMAC-SHA256" && q.Get("X-Amz-Signature") != "" && strings.HasPrefix(q.Get("X-Amz-Credential"), "AKIATEST/")
	if !signedHeader && !presigned {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	f.seen = append(f.seen, r.Method+" "+r.URL.Path)
	key := strings.TrimPrefix(r.URL.Path, "/dream-social-media/")
	switch r.Method {
	case http.MethodPut:
		if src := r.Header.Get("X-Amz-Copy-Source"); src != "" {
			from, _ := url.PathUnescape(strings.TrimPrefix(src, "dream-social-media/"))
			f.objects[key], f.types[key] = f.objects[from], f.types[from]
			w.Header().Set("Content-Type", "application/xml")
			_, _ = io.WriteString(w, "<CopyObjectResult><ETag>x</ETag></CopyObjectResult>")
			return
		}
		b, _ := io.ReadAll(r.Body)
		f.objects[key], f.types[key] = b, r.Header.Get("Content-Type")
		w.Header().Set("ETag", "\"x\"")
	case http.MethodGet, http.MethodHead:
		b, ok := f.objects[key]
		if !ok {
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusNotFound)
			if r.Method == http.MethodGet {
				_, _ = io.WriteString(w, "<Error><Code>NoSuchKey</Code><Message>missing</Message></Error>")
			}
			return
		}
		if rg := r.Header.Get("Range"); rg != "" && len(b) > 4 {
			b = b[:4]
			w.Header().Set("Content-Range", "bytes 0-3/4")
			w.Header().Set("Content-Length", "4")
			w.Header().Set("Content-Type", f.types[key])
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(b)
			return
		}
		w.Header().Set("Content-Type", f.types[key])
		w.Header().Set("Content-Length", itoa(len(b)))
		if r.Method == http.MethodGet {
			_, _ = w.Write(b)
		}
	case http.MethodDelete:
		delete(f.objects, key)
		w.WriteHeader(http.StatusNoContent)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestS3DriverAgainstSigV4Fake(t *testing.T) {
	fake := &fakeS3{objects: map[string][]byte{}, types: map[string]string{}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	ctx := context.Background()
	s, err := NewS3(ctx, S3Config{Bucket: "dream-social-media", Region: "ap-southeast-1", Endpoint: srv.URL, AccessKeyID: "AKIATEST", SecretAccessKey: "secret", ForcePathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	if s.Driver() != DriverS3 || s.Bucket() != "dream-social-media" {
		t.Fatal("driver/bucket")
	}
	key := "posters/2026-12/x.png"
	if err := s.Put(ctx, key, bytes.NewReader([]byte("\x89PNGdata")), 8, "image/png"); err != nil {
		t.Fatal(err)
	}
	head, err := s.ReadHead(ctx, key, 4)
	if err != nil || string(head) != "\x89PNG" {
		t.Fatalf("head %q %v", head, err)
	}
	st, err := s.Stat(ctx, key)
	if err != nil || st.Size != 8 || st.ContentType != "image/png" {
		t.Fatalf("stat %+v %v", st, err)
	}
	if _, err := s.Stat(ctx, "posters/2026-12/missing.png"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing stat: %v", err)
	}
	if _, err := s.Get(ctx, "posters/2026-12/missing.png"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing get: %v", err)
	}
	// Presigned URLs carry SigV4 query parameters, expiry and the signed content type.
	getURL, err := s.PresignGet(ctx, key, 6*time.Hour)
	if err != nil || !strings.Contains(getURL, "X-Amz-Expires=21600") || !strings.Contains(getURL, "/dream-social-media/"+key) {
		t.Fatalf("presign get %s %v", getURL, err)
	}
	if long, _ := s.PresignGet(ctx, key, 30*24*time.Hour); !strings.Contains(long, "X-Amz-Expires=604800") {
		t.Fatalf("ttl not clamped to 7d: %s", long)
	}
	res, err := http.Get(getURL)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != 200 || string(b) != "\x89PNGdata" {
		t.Fatalf("presigned get %d %q", res.StatusCode, b)
	}
	putURL, headers, err := s.PresignPut(ctx, "images/2026-12/y.jpg", "image/jpeg", 3, 15*time.Minute)
	if err != nil || headers["Content-Type"] != "image/jpeg" || !strings.Contains(putURL, "X-Amz-SignedHeaders=") {
		t.Fatalf("presign put %s %v %v", putURL, headers, err)
	}
	req, _ := http.NewRequest(http.MethodPut, putURL, strings.NewReader("abc"))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 200 || string(fake.objects["images/2026-12/y.jpg"]) != "abc" {
		t.Fatalf("presigned put %d", res.StatusCode)
	}
	if err := s.Copy(ctx, "images/2026-12/y.jpg", "images/2026-12/copy.jpg"); err != nil || string(fake.objects["images/2026-12/copy.jpg"]) != "abc" {
		t.Fatalf("copy: %v", err)
	}
	if err := s.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	// Unsigned requests are rejected by the fake, proving the driver signs every call.
	res, _ = http.Get(srv.URL + "/dream-social-media/" + key)
	_ = res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatal("fake accepted an unsigned request")
	}
}
