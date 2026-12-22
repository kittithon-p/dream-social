package metrics_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/idempotency"
	"github.com/kittithon-p/dream-social/internal/platform/metrics"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

// A handler behind the metrics and idempotency writers must still be able to extend its write deadline, and its key
// must be completed even when the request context has ended.
func TestSlowHandlerBehindMiddleware(t *testing.T) {
	pool := testdb.New(t)
	m := metrics.New("test")
	r := chi.NewRouter()
	r.Use(m.Middleware)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(identity.WithPrincipal(r.Context(), &identity.Principal{Kind: identity.KindUser})))
		})
	})
	r.Use(idempotency.Middleware(pool))
	r.Post("/slow", func(w http.ResponseWriter, _ *http.Request) {
		if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
			http.Error(w, err.Error(), http.StatusTeapot)
			return
		}
		time.Sleep(600 * time.Millisecond)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("done"))
	})
	srv := httptest.NewUnstartedServer(r)
	srv.Config.WriteTimeout = 200 * time.Millisecond
	srv.Start()
	t.Cleanup(srv.Close)
	for range 2 { // the second call is answered from the completed key
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/slow", nil)
		req.Header.Set("Idempotency-Key", "k1-0123456789abcdef")
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("status = %d", res.StatusCode)
		}
	}
}
