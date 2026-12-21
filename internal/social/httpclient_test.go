package social

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDoClassifiesTransportFailures(t *testing.T) {
	// Nothing listens on this port: connection refused = request never sent = Retryable.
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:1/x", nil)
	if _, err := Do(NewHTTPClient(2*time.Second), req); AsError(err).Kind != Retryable {
		t.Fatalf("refused: %v", err)
	}
	// Server accepts but never answers in time: the provider may have acted = Unknown.
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(500 * time.Millisecond) }))
	defer slow.Close()
	req, _ = http.NewRequestWithContext(context.Background(), http.MethodPost, slow.URL, nil)
	if _, err := Do(NewHTTPClient(100*time.Millisecond), req); AsError(err).Kind != Unknown {
		t.Fatalf("timeout: %v", err)
	}
}

func TestPollTimesOutAsUnknown(t *testing.T) {
	err := Poll(context.Background(), 10*time.Millisecond, 50*time.Millisecond, func(context.Context) (bool, error) { return false, nil })
	if e := AsError(err); e.Kind != Unknown || e.Code != "processing_timeout" {
		t.Fatalf("%v", err)
	}
	n := 0
	if err := Poll(context.Background(), time.Millisecond, time.Second, func(context.Context) (bool, error) { n++; return n == 3, nil }); err != nil || n != 3 {
		t.Fatalf("poll: n=%d err=%v", n, err)
	}
}

func TestRedact(t *testing.T) {
	if got := Redact("invalid token EAABsecret123 for page", "EAABsecret123", "ab"); got != "invalid token [REDACTED] for page" {
		t.Fatal(got)
	}
}
