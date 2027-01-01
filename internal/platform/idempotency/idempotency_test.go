package idempotency_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/idempotency"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

// A request that crashed is answered 500 like any other failure, so its key is free for the retry.
func TestPanicReleasesTheKey(t *testing.T) {
	pool := testdb.New(t)
	calls := 0
	r := chi.NewRouter()
	r.Use(httpx.Recoverer)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(identity.WithPrincipal(r.Context(), &identity.Principal{Kind: identity.KindUser})))
		})
	})
	r.Use(idempotency.Middleware(pool))
	r.Post("/things", func(w http.ResponseWriter, _ *http.Request) {
		if calls++; calls == 1 {
			panic("boom")
		}
		w.WriteHeader(http.StatusCreated)
	})
	post := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/things", strings.NewReader("{}"))
		req.Header.Set(idempotency.Header, "k1-0123456789abcdef")
		res := httptest.NewRecorder()
		r.ServeHTTP(res, req)
		return res
	}
	if res := post(); res.Code != http.StatusInternalServerError {
		t.Fatalf("first attempt: %d %s", res.Code, res.Body)
	}
	if res := post(); res.Code != http.StatusCreated || calls != 2 {
		t.Fatalf("retry after a crash: %d %s (handler calls: %d)", res.Code, res.Body, calls)
	}
}
