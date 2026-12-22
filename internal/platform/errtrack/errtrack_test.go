package errtrack

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/platform/httpx"
)

func TestOffWithoutADSN(t *testing.T) {
	r, err := New(func(string) string { return "" }, "api", "v1", nil)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err != nil || r != nil || r.Logger(log) != log {
		t.Fatal(r, err)
	}
	r.Close()
}

// Everything that reaches the tracker is inspected: only the listed fields, and nothing a person or a platform wrote.
func TestEventsCarryNothingPrivate(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	var auth, path string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies, auth, path = append(bodies, string(raw)), r.Header.Get("X-Sentry-Auth"), r.URL.Path
		mu.Unlock()
	}))
	defer srv.Close()
	dsn := strings.Replace(srv.URL, "://", "://publickey@", 1) + "/7"
	rep, err := New(func(k string) string { return map[string]string{"SENTRY_DSN": dsn}[k] }, "api", "v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	log := rep.Logger(slog.New(slog.NewTextHandler(io.Discard, nil)))

	post := uuid.New()
	log.With("request_id", "CANARY-request").With("user", "CANARY name").Error("publishing failed",
		"err", fmt.Errorf("CANARY canary@example.com 203.0.113.9: %w", errors.New("SELECT CANARY $1")),
		"url", "https://cdn.example/x?sig=CANARY", "post_id", post, "code", "CANARY code with text", "stack", "CANARY")
	log.WithGroup("g").Error("grouped", "post_id", "CANARY", "provider", "CANARY")
	log.Warn("CANARY warnings stay local")
	// A record that does not come from our code (here: no caller at all) keeps its message at home.
	_ = log.Handler().Handle(context.Background(), slog.NewRecord(time.Now(), slog.LevelError, "CANARY from a dependency", 0))

	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(httpx.WithLogger(r.Context(), log)))
		})
	}, httpx.Recoverer)
	router.Get("/things/{id}", func(http.ResponseWriter, *http.Request) { panic("CANARY panic value") })
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/things/CANARY?q=CANARY", nil))

	for range 50 { // one noisy place cannot use up the quota
		log.Error("noisy")
	}
	rep.Close()

	if path != "/api/7/envelope/" || !strings.Contains(auth, "sentry_key=publickey") {
		t.Fatalf("sent to %s with %q", path, auth)
	}
	host, _ := os.Hostname()
	noisy := 0
	types := map[string]map[string]any{}
	for _, body := range bodies {
		for _, secret := range []string{"CANARY", "canary", "203.0.113.9", host} {
			if secret != "" && strings.Contains(body, secret) {
				t.Errorf("%q left the server: %s", secret, body)
			}
		}
		lines := strings.Split(strings.TrimSpace(body), "\n")
		if len(lines) != 3 {
			t.Fatalf("envelope: %q", body)
		}
		var event map[string]any
		if err := json.Unmarshal([]byte(lines[2]), &event); err != nil {
			t.Fatal(err)
		}
		for k := range event {
			if !slices.Contains([]string{"event_id", "timestamp", "platform", "level", "logger", "release", "environment", "tags", "exception"}, k) {
				t.Errorf("field %s", k)
			}
		}
		x := event["exception"].(map[string]any)["values"].([]any)[0].(map[string]any)
		types[x["type"].(string)] = event
		if x["type"] == "noisy" {
			noisy++
		}
	}
	failed, _ := json.Marshal(types["publishing failed"])
	for _, want := range []string{post.String(), "*errors.errorString", "errtrack.TestEventsCarryNothingPrivate", "internal/platform/errtrack/errtrack_test.go"} {
		if !strings.Contains(string(failed), want) {
			t.Errorf("missing %s in %s", want, failed)
		}
	}
	panicked, _ := json.Marshal(types["panic"])
	if !strings.Contains(string(panicked), `"value":"string"`) {
		t.Errorf("panic event: %s", panicked)
	}
	if noisy != perMessage {
		t.Errorf("noisy events: %d", noisy)
	}
}
