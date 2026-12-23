// Package server assembles the HTTP API: middleware order, route tree and dependencies.
package server

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/kittithon-p/dream-social/internal/ai"
	"github.com/kittithon-p/dream-social/internal/analytics"
	"github.com/kittithon-p/dream-social/internal/apidocs"
	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/auth"
	"github.com/kittithon-p/dream-social/internal/automation"
	"github.com/kittithon-p/dream-social/internal/billing"
	"github.com/kittithon-p/dream-social/internal/branding"
	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/hashtags"
	"github.com/kittithon-p/dream-social/internal/integrations"
	"github.com/kittithon-p/dream-social/internal/media"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/health"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/idempotency"
	"github.com/kittithon-p/dream-social/internal/platform/metrics"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/platform/storage"
	"github.com/kittithon-p/dream-social/internal/platform/tracing"
	"github.com/kittithon-p/dream-social/internal/platformapps"
	"github.com/kittithon-p/dream-social/internal/platformapps/appsapi"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/rbac"
	schedulingapi "github.com/kittithon-p/dream-social/internal/scheduling/httpapi"
	"github.com/kittithon-p/dream-social/internal/series"
	"github.com/kittithon-p/dream-social/internal/setup"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/providers"
	"github.com/kittithon-p/dream-social/internal/socialaccounts"
	"github.com/kittithon-p/dream-social/internal/tcas"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// Deps are the shared resources the API needs.
type Deps struct {
	// Billing is nil unless BILLING_PROVIDER is set.
	Billing *billing.Service
	// Plans is nil unless PLANS_ENABLED is set.
	Plans   *plans.Guard
	Cfg     *config.Config
	Pool    *pgxpool.Pool
	Redis   redis.UniversalClient // optional: nil disables the Redis readiness check
	Keys    *security.Keyring
	Limiter ratelimit.Limiter
	Google  auth.GoogleVerifier
	Log     *slog.Logger
	Metrics *metrics.Registry
	Version string

	// Phase 2 content services. All optional so tests can build the router with a subset:
	// MediaStore nil disables uploads at request time; Registry nil means no providers; Engine nil makes scheduling
	// endpoints answer 503 engine_unavailable.
	MediaStore storage.Storage
	Registry   *social.Registry
	// Apps picks adapters by platform app; nil builds one over Registry.
	Apps       *platformapps.Resolver
	Engine     posts.Engine
	TCAS       *tcas.Service // optional module, nil unless ENABLE_TCAS=true
	AI         *ai.Service
	Automation *automation.Service
	// RequestTimeout bounds the context of every request; 0 means 30 seconds (tests shorten it).
	RequestTimeout time.Duration
}

// New returns the root handler.
func New(d Deps) http.Handler {
	authSvc := &auth.Service{Pool: d.Pool, Cfg: d.Cfg, Keys: d.Keys, Limiter: d.Limiter, Google: d.Google, Log: d.Log}
	wsSvc := &workspace.Service{Pool: d.Pool, Keys: d.Keys, AppURL: d.Cfg.AppURL.String(), Plans: d.Plans, BillingOn: d.Billing != nil}
	registry := d.Registry
	if registry == nil {
		registry, _ = social.NewRegistry(false)
	}
	notifier := notify.New(d.Pool, d.Keys, d.Cfg.AppURL.String(), true)
	mediaSvc := media.New(d.Pool, d.MediaStore, media.ConfigFrom(d.Cfg.Media), nil, d.Log)
	mediaSvc.Plans = d.Plans
	approvalSvc := approval.New(d.Pool, notifier, d.Engine)
	postsSvc := posts.New(d.Pool, approvalSvc, d.Engine, mediaSvc)
	postsSvc.Notifier = notifier
	accountsSvc := socialaccounts.New(d.Pool, d.Keys, registry, notifier, d.Cfg.AppURL.String(), d.Cfg.CookieSecure)
	accountsSvc.Plans = d.Plans
	apps := d.Apps
	if apps == nil {
		apps = platformapps.New(registry, d.Keys, d.Cfg.AppURL.String())
		apps.Build, apps.InstallationOnly = providers.All, !d.Cfg.PlatformAppsWorkspace
	}
	accountsSvc.Apps = apps
	appKeys := &appsapi.API{Pool: d.Pool, Apps: apps, Notifier: notifier, Limiter: d.Limiter, Environment: d.Cfg.Providers,
		WorkspaceApps: d.Cfg.PlatformAppsWorkspace, AppURL: d.Cfg.AppURL.String(), YouTubeApproved: d.Cfg.Analytics.YouTubeApproved}
	// OAuth 2.1 authorization server for MCP clients (ChatGPT, Claude). Client metadata documents are user-supplied URLs,
	// so they are fetched with the SSRF-safe client.
	oauthSvc := oauthserver.New(d.Pool, oauthserver.Config{Issuer: d.Cfg.AppURL.String()}, d.Limiter, safehttp.New(safehttp.Options{MaxBodyBytes: 64 << 10}))
	accountsSvc.Limiter = d.Limiter
	integrationsSvc := integrations.New(d.Pool, d.Keys, nil, d.Engine, approvalSvc, notifier)
	planAPI := &plans.API{Pool: d.Pool, Guard: d.Plans}
	wsSvc.OnBrandArchive = posts.BrandArchive(d.Engine, notifier)
	setupAPI := &setup.API{Cfg: d.Cfg, Pool: d.Pool, Registry: registry}
	if d.Redis != nil {
		setupAPI.Workers = setup.AsynqWorkers(d.Redis)
	}
	wsSvc.Extra = func(r chi.Router) {
		r.With(workspace.Require(rbac.PermWorkspaceRead)).Group(planAPI.WorkspaceRoutes)
		r.With(workspace.RequireSession, workspace.Require(rbac.PermBillingManage)).Group(d.Billing.WorkspaceRoutes)
		mediaSvc.Routes(r)
		accountsSvc.Routes(r)
		postsSvc.Routes(r)
		approvalSvc.Routes(r)
		appKeys.WorkspaceRoutes(r)
		series.New(d.Pool, approvalSvc, d.Engine, notifier).Routes(r)
		(&hashtags.API{Pool: d.Pool}).Routes(r)
		schedulingapi.New(d.Pool).Routes(r)
		notifier.Routes(r)
		integrationsSvc.Routes(r)
		(&analytics.Reports{Pool: d.Pool, YouTubeApproved: d.Cfg.Analytics.YouTubeApproved, FontDir: d.Cfg.Analytics.FontDir}).Routes(r)
		if d.AI != nil {
			d.AI.Routes(r)
		}
		if d.Automation != nil {
			d.Automation.Limiter = d.Limiter
			d.Automation.Routes(r)
		}
		if d.TCAS != nil {
			d.TCAS.Routes(r)
		}
	}

	r := chi.NewRouter()
	r.Use(tracing.Middleware) // does nothing unless tracing is configured
	r.Use(httpx.RequestContext(d.Log, d.Cfg.TrustedProxies))
	r.Use(httpx.Recoverer)
	r.Use(httpx.AccessLog)
	if d.Metrics != nil {
		r.Use(d.Metrics.Middleware)
	}
	r.Use(httpx.SecurityHeaders(d.Cfg.IsProduction()))
	timeout := d.RequestTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	r.Use(middleware.Timeout(timeout))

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
	r.Get("/api/docs", apidocs.Page)
	// The name and look of this installation, shown before anyone signs in.
	r.Get("/api/v1/branding", branding.Info)
	r.Get("/api/v1/branding/logo", brandImage(func() bool { return branding.Current().Logo != nil }, branding.Logo))
	r.Get("/api/v1/branding/icon", brandImage(func() bool { return branding.Current().Icon != nil }, branding.Icon))
	r.Get("/api/docs/style.css", apidocs.Style)
	// Signed local-storage URLs (HMAC token, no session/CSRF); answers 404 when the S3 driver is used.
	mediaSvc.FileRoutes(r)
	// Token, registration and metadata endpoints carry their own client authentication: no session cookie, no CSRF.
	oauthSvc.PublicRoutes(r)
	// Switching the digest off carries its own sealed token: no session cookie, no CSRF (mail clients post it, from
	// few addresses).
	r.Group(func(r chi.Router) {
		r.Use(limitByIP(d.Limiter, ratelimit.Rule{Name: "unsubscribe", Max: 60, Window: time.Minute}))
		notifier.PublicRoutes(r)
	})
	// The payment provider delivers from few addresses, in bursts: it has a limit of its own.
	r.Group(func(r chi.Router) {
		r.Use(limitByIP(d.Limiter, ratelimit.Rule{Name: "webhook_billing", Max: 1200, Window: time.Minute}))
		d.Billing.PublicRoutes(r)
	})
	// Webhooks are authenticated by their signature. The body is read before that check, so senders are limited by IP.
	r.Group(func(r chi.Router) {
		r.Use(limitByIP(d.Limiter, ratelimit.Rule{Name: "webhook_inbound", Max: 120, Window: time.Minute}))
		integrationsSvc.PublicRoutes(r)
		if d.Automation != nil {
			d.Automation.PublicRoutes(r)
		}
	})

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(authSvc.Authenticate)
		r.Use(idempotency.Middleware(d.Pool))
		authSvc.PublicRoutes(r)
		r.Group(func(r chi.Router) {
			r.Use(authSvc.RequireUser)
			authSvc.MeRoutes(r)
			accountsSvc.CallbackRoutes(r)
			oauthSvc.SessionRoutes(r)
			wsSvc.Routes(r)
			planAPI.OperatorRoutes(r)
			appKeys.AdminRoutes(r)
			setupAPI.OperatorRoutes(r)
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

// limitByIP answers 429 once a client address exceeds rule. Like every other limit it fails open when Redis is down.
func limitByIP(l ratelimit.Limiter, rule ratelimit.Rule) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if l != nil {
				if res, err := l.Allow(r.Context(), rule, httpx.RateKey(r.Context())); err == nil && !res.Allowed {
					w.Header().Set("Retry-After", strconv.Itoa(int(res.RetryAfter.Seconds())+1))
					httpx.WriteError(w, r, &httpx.Error{Status: http.StatusTooManyRequests, Code: "rate_limited", Message: "too many requests, retry later"})
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// brandImage answers with the usual error format when the operator has set no picture (package branding cannot: httpx
// depends on it).
func brandImage(set func() bool, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !set() {
			httpx.WriteError(w, r, httpx.NotFound("not set by the operator"))
			return
		}
		h(w, r)
	}
}
