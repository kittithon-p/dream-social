package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// liveS3 connects to a throw-away S3 server, such as the one of docker-compose.dev.yml:
//
//	TEST_S3_ENDPOINT=http://127.0.0.1:9000 go test ./internal/platform/storage
//
// TEST_S3_ACCESS_KEY_ID and TEST_S3_SECRET_ACCESS_KEY default to the values of that file.
func liveS3(t *testing.T) *S3 {
	t.Helper()
	endpoint := os.Getenv("TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("TEST_S3_ENDPOINT not set; skipping the test against a real S3 server")
	}
	if !strings.HasPrefix(endpoint, "http://127.0.0.1:") && !strings.HasPrefix(endpoint, "http://localhost:") {
		t.Fatalf("TEST_S3_ENDPOINT must be a local server, got %q", endpoint)
	}
	or := func(key, def string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return def
	}
	s, err := NewS3(context.Background(), S3Config{Bucket: "ds-live-test", Region: "us-east-1", Endpoint: endpoint,
		AccessKeyID: or("TEST_S3_ACCESS_KEY_ID", "devaccess"), SecretAccessKey: or("TEST_S3_SECRET_ACCESS_KEY", "devsecret123"), ForcePathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.cli.CreateBucket(context.Background(), &s3.CreateBucketInput{Bucket: aws.String(s.bucket)}); err != nil &&
		!strings.Contains(err.Error(), "BucketAlready") {
		t.Fatal(err)
	}
	return s
}

func TestLiveS3(t *testing.T) {
	s := liveS3(t)
	ctx := context.Background()
	const origin = "http://localhost:3000"
	if _, err := s.cli.PutBucketCors(ctx, &s3.PutBucketCorsInput{Bucket: aws.String(s.bucket), CORSConfiguration: &types.CORSConfiguration{CORSRules: []types.CORSRule{{
		AllowedOrigins: []string{origin}, AllowedMethods: []string{"GET", "HEAD", "PUT"}, AllowedHeaders: []string{"content-type", "range"}}}}}); err != nil {
		t.Fatalf("set CORS: %v", err)
	}
	send := func(method, url string, body []byte, headers map[string]string) (*http.Response, []byte) {
		t.Helper()
		req, err := http.NewRequest(method, url, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		b, _ := io.ReadAll(res.Body)
		return res, b
	}
	with := func(h map[string]string, extra ...string) map[string]string {
		out := map[string]string{}
		for k, v := range h {
			out[k] = v
		}
		for i := 0; i+1 < len(extra); i += 2 {
			out[extra[i]] = extra[i+1]
		}
		return out
	}

	data := []byte("0123456789abcdef")
	key := IncomingPrefix + "images/2026-12/live.jpg"
	final := "images/2026-12/live.jpg"
	put, headers, err := s.PresignPut(ctx, key, "image/jpeg", int64(len(data)), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	// The browser asks first.
	res, _ := send(http.MethodOptions, put, nil, map[string]string{"Origin": origin, "Access-Control-Request-Method": "PUT", "Access-Control-Request-Headers": "content-type"})
	if res.StatusCode >= 300 || res.Header.Get("Access-Control-Allow-Origin") != origin {
		t.Errorf("preflight: %d %q", res.StatusCode, res.Header.Get("Access-Control-Allow-Origin"))
	}
	// The signature covers size and type.
	if res, _ := send(http.MethodPut, put, append(data, "more"...), headers); res.StatusCode < 300 {
		t.Errorf("a larger file than signed was accepted: %d", res.StatusCode)
	}
	if res, _ := send(http.MethodPut, put, data, with(headers, "Content-Type", "text/html")); res.StatusCode < 300 {
		t.Errorf("another content type than signed was accepted: %d", res.StatusCode)
	}
	if res, body := send(http.MethodPut, put, data, with(headers, "Origin", origin)); res.StatusCode != 200 || res.Header.Get("Access-Control-Allow-Origin") != origin {
		t.Fatalf("upload: %d %s", res.StatusCode, body)
	}
	if st, err := s.Stat(ctx, key); err != nil || st.Size != int64(len(data)) || st.ContentType != "image/jpeg" {
		t.Fatalf("stat: %+v %v", st, err)
	}
	if head, err := s.ReadHead(ctx, key, 4); err != nil || string(head) != "0123" {
		t.Fatalf("head: %q %v", head, err)
	}
	if err := s.Copy(ctx, key, final); err != nil {
		t.Fatalf("copy: %v", err)
	}
	if st, err := s.Stat(ctx, final); err != nil || st.ContentType != "image/jpeg" {
		t.Fatalf("copied: %+v %v", st, err)
	}
	if err := s.Delete(ctx, key); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := s.Stat(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
	get, err := s.PresignGet(ctx, final, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if res, body := send(http.MethodGet, get, nil, map[string]string{"Origin": origin}); res.StatusCode != 200 || !bytes.Equal(body, data) || res.Header.Get("Access-Control-Allow-Origin") != origin {
		t.Fatalf("download: %d %q", res.StatusCode, body)
	}
	if res, body := send(http.MethodGet, get, nil, map[string]string{"Range": "bytes=4-7"}); res.StatusCode != http.StatusPartialContent || string(body) != "4567" {
		t.Fatalf("range: %d %q", res.StatusCode, body)
	}
	// Private: without the signature nothing is served.
	if res, _ := send(http.MethodGet, strings.SplitN(get, "?", 2)[0], nil, nil); res.StatusCode != http.StatusForbidden {
		t.Errorf("unsigned read: %d", res.StatusCode)
	}
	if err := s.Delete(ctx, final); err != nil {
		t.Fatal(err)
	}
}
