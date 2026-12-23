// Command mcp-server serves the Dream Social MCP endpoint (Streamable HTTP, OAuth 2.1 access tokens).
//
//	mcp-server                  serve on MCP_ADDR (default :8083)
//	mcp-server healthcheck [u]  probe an HTTP health endpoint (used by Docker healthchecks)
//
// The authorization server endpoints are served by cmd/api. See internal/mcpserver/README.md.
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/kittithon-p/dream-social/internal/analytics"
	"github.com/kittithon-p/dream-social/internal/app"
	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/mcpserver"
	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/platform/health"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/metrics"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/socialaccounts"
)

const defaultAddr = ":8083"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	addr := os.Getenv("MCP_ADDR")
	if addr == "" {
		addr = defaultAddr
	}
	if len(args) > 0 {
		if args[0] != "healthcheck" { // container probe: no config or database needed
			return fmt.Errorf("unknown command %q (healthcheck [url])", args[0])
		}
		target := "http://127.0.0.1" + defaultAddr + "/healthz"
		if len(args) > 1 {
			target = args[1]
		}
		return healthcheck(ctx, target)
	}
	rt, err := app.Bootstrap(ctx, "mcp-server")
	if err != nil {
		return err
	}
	defer rt.Close()
	content, err := rt.BuildContent(ctx)
	if err != nil {
		return err
	}
	engine := posts.FromPublishing(content.Engine)
	approvalSvc := approval.New(rt.Pool, content.Notifier, engine)
	postsSvc := posts.New(rt.Pool, approvalSvc, engine, content.Media)
	postsSvc.Notifier = content.Notifier
	accounts := socialaccounts.New(rt.Pool, rt.Keys, content.Registry, content.Notifier, rt.Cfg.AppURL.String(), rt.Cfg.CookieSecure)
	accounts.Apps = content.Apps
	accounts.Plans = app.PlanGuard(rt.Cfg)
	limiter := ratelimit.NewRedis(rt.Redis)
	// Only token verification and resource metadata are used here: no registration, consent or CIMD fetching.
	oauth := oauthserver.New(rt.Pool, oauthserver.Config{Issuer: rt.Cfg.AppURL.String()}, limiter, nil)
	var origins []string
	for _, o := range strings.Split(os.Getenv("MCP_ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			origins = append(origins, o)
		}
	}
	srv := mcpserver.New(mcpserver.Config{Pool: rt.Pool, OAuth: oauth, Keys: rt.Keys, Limiter: limiter, AllowedOrigins: origins, Version: app.Version,
		Plans: app.PlanGuard(rt.Cfg), Slots: content.Engine.Scheduling(), AI: content.AI, Integrations: content.Integrations,
		Mounts: []mcpserver.Routes{postsSvc.Routes, approvalSvc.Routes, content.Media.Routes, accounts.Routes, (&analytics.Reports{Pool: rt.Pool, YouTubeApproved: rt.Cfg.Analytics.YouTubeApproved}).Routes,
			content.Automation.Routes, content.Integrations.Routes, content.AI.Routes}})

	mtr := metrics.New("mcp-server")
	r := chi.NewRouter()
	r.Use(httpx.RequestContext(rt.Log, rt.Cfg.TrustedProxies), httpx.AccessLog, mtr.Middleware, httpx.Recoverer, httpx.SecurityHeaders(rt.Cfg.CookieSecure))
	r.Get("/healthz", health.Live)
	r.Get("/readyz", health.Ready(app.Version, health.Check{Name: "postgres", Fn: rt.Pool.Ping},
		health.Check{Name: "redis", Fn: func(ctx context.Context) error { return rt.Redis.Ping(ctx).Err() }}))
	r.Method(http.MethodGet, "/metrics", mtr.Handler(rt.Cfg.MetricsToken))
	r.Mount("/", srv.Handler())
	server := app.NewHTTPServer(addr, r)
	// Every MCP request is one small JSON body with one JSON answer: slow clients are cut off early.
	server.ReadHeaderTimeout, server.ReadTimeout = 5*time.Second, 15*time.Second
	// The write timeout covers generate_social_posts, which waits for an AI provider.
	server.WriteTimeout, server.IdleTimeout, server.MaxHeaderBytes = 240*time.Second, 60*time.Second, 64<<10
	return app.Serve(ctx, server, rt.Log)
}

func healthcheck(ctx context.Context, target string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil) //nolint:gosec // G704: operator-supplied probe URL inside the container
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req) //nolint:gosec // G704: see above
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned %d", target, res.StatusCode)
	}
	return nil
}
