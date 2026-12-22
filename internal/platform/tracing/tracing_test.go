package tracing

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOffUnlessConfigured(t *testing.T) {
	stop, err := Setup(context.Background(), func(string) string { return "" }, "api", "v1", nil)
	if err != nil || Enabled() {
		t.Fatal(err, Enabled())
	}
	defer stop()
	ctx, span := Start(context.Background(), "x")
	span.Fail(context.Canceled)
	span.End()
	if Traceparent(ctx) != nil {
		t.Fatal("a trace header while off")
	}
}

// A collector that hangs or is gone never holds up the work being traced, and shutting down is bounded.
func TestASlowCollectorDoesNotSlowTheWork(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)
	stop, err := Setup(context.Background(), func(k string) string {
		if k == "OTEL_EXPORTER_OTLP_ENDPOINT" {
			return srv.URL
		}
		return ""
	}, "worker", "v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	for range 10_000 {
		_, span := Start(context.Background(), "step")
		span.End()
	}
	if d := time.Since(began); d > time.Second {
		t.Errorf("recording took %s", d)
	}
	began = time.Now()
	stop()
	if d := time.Since(began); d > 5*time.Second {
		t.Errorf("shutdown took %s", d)
	}
}

func TestPlainHTTPOnlyToLocalAddresses(t *testing.T) {
	if _, err := ExporterClient("http://203.0.113.9:4318"); err == nil {
		t.Error("plain http to a public address")
	}
	c, err := ExporterClient("http://example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	if c.CheckRedirect == nil || !errors.Is(c.CheckRedirect(nil, nil), http.ErrUseLastResponse) {
		t.Error("redirects are followed")
	}
	for _, good := range []string{"http://127.0.0.1:4318", "http://10.0.0.5:4318", "https://collector.example.com"} {
		if _, err := ExporterClient(good); err != nil {
			t.Error(good, err)
		}
	}
}
