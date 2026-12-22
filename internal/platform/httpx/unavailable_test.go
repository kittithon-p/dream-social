package httpx_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/platform/httpx"
)

// An outage is not a fault of the server's code: callers are told to come back, not that something broke.
func TestDatabaseOutageAnswers503(t *testing.T) {
	cfg, err := pgxpool.ParseConfig("postgres://u:p@127.0.0.1:1/none?sslmode=disable&connect_timeout=2")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	_, down := pool.Exec(context.Background(), "SELECT 1")
	for name, c := range map[string]struct {
		err  error
		want int
	}{
		"nothing listens":   {down, http.StatusServiceUnavailable},
		"shutting down":     {&pgconn.PgError{Code: "57P01"}, http.StatusServiceUnavailable},
		"starting up":       {&pgconn.PgError{Code: "57P03"}, http.StatusServiceUnavailable},
		"a broken query":    {&pgconn.PgError{Code: "42601"}, http.StatusInternalServerError},
		"something of ours": {errors.New("boom"), http.StatusInternalServerError},
	} {
		w := httptest.NewRecorder()
		httpx.WriteError(w, httptest.NewRequest(http.MethodGet, "/", nil), c.err)
		if w.Code != c.want {
			t.Errorf("%s: %d, want %d (%v)", name, w.Code, c.want, c.err)
		}
		if c.want == http.StatusServiceUnavailable && w.Header().Get("Retry-After") == "" {
			t.Errorf("%s: no Retry-After", name)
		}
	}
}
