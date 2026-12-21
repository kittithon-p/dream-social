// Package server assembles the HTTP API: middleware order, route tree and dependencies.
package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/kittithon-p/dream-social/internal/auth"
	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/platform/health"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/idempotency"
	"github.com/kittithon-p/dream-social/internal/platform/metrics"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// Deps are the shared resources the API needs.
type Deps struct {
	Cfg     *config.Config
	Pool    *pgxpool.Pool
	Redis   redis.UniversalClient // optional: nil disables the Redis readiness check
	Keys    *security.Keyring
	Limiter ratelimit.Limiter
	Google  auth.GoogleVerifier
	Log     *slog.Logger
	Metrics *metrics.Registry
	Version string
}

// New returns the root handler.
func New(d Deps) http.Handler {
	authSvc := &auth.Service{Pool: d.Pool, Cfg: d.Cfg, Keys: d.Keys, Limiter: d.Limiter, Google: d.Google, Log: d.Log}
	wsSvc := &workspace.Service{Pool: d.Pool, Keys: d.Keys, AppURL: d.Cfg.AppURL.String()}

	r := chi.NewRouter()
	r.Use(httpx.RequestContext(d.Log, d.Cfg.TrustedProxies))
	r.Use(httpx.Recoverer)
	r.Use(httpx.AccessLog)
	if d.Metrics != nil {
		r.Use(d.Metrics.Middleware)
	}
	r.Use(httpx.SecurityHeaders(d.Cfg.IsProduction()))
	r.Use(middleware.Timeout(30 * time.Second))

	checks := []health.Check{{Name: "postgres", Fn: d.Pool.Ping}}
	if d.Redis != nil {
		checks = append(checks, health.Check{Name: "redis", Fn: func(ctx contextT) error { return d.Redis.Ping(ctx).Err() }})
	}
	r.Get("/healthz", health.Live)
	r.Get("/readyz", health.Ready(d.Version, checks...))
	if d.Metrics != nil {
		r.Method(http.MethodGet, "/metrics", d.Metrics.Handler(d.Cfg.MetricsToken))
	}
	r.Get("/api/openapi.yaml", serveOpenAPI)

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(authSvc.Authenticate)
		r.Use(idempotency.Middleware(d.Pool))
		authSvc.PublicRoutes(r)
		r.Group(func(r chi.Router) {
			r.Use(authSvc.RequireUser)
			authSvc.MeRoutes(r)
			wsSvc.Routes(r)
		})
	})
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, httpx.NotFound("route not found"))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, &httpx.Error{Status: http.StatusMethodNotAllowed, Code: "method_not_allowed", Message: "method not allowed"})
	})
	return r
}
