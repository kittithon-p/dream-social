package tracing

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// The SDK records a panic value on a span that is ended while panicking; it must not leave the server.
func TestAPanicInsideASpanLeavesNoText(t *testing.T) {
	var mu sync.Mutex
	var got []byte
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, raw...)
		mu.Unlock()
	}))
	defer srv.Close()
	stop, err := Setup(context.Background(), func(k string) string {
		return map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": srv.URL}[k]
	}, "api", "v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	func() {
		defer func() { _ = recover() }()
		_, span := Start(context.Background(), "step")
		defer span.s.End() // the worst case: the SDK's own End, deferred directly
		panic("CANARY panic text")
	}()
	stop()
	mu.Lock()
	defer mu.Unlock()
	if len(got) == 0 || bytes.Contains(got, []byte("CANARY")) {
		t.Fatalf("exported %d bytes: %q", len(got), got)
	}
}
