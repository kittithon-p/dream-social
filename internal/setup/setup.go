// Package setup tells the operator of an installation what is configured and what is still missing.
//
// The answer holds states and codes only. No key, password, host name or bucket of the configuration is ever in it;
// the public address is, because every user already sees it.
package setup

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platformapps"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

// States of one item. "off" is a choice that is fine; "warning" works but should be looked at.
const (
	OK      = "ok"
	Warning = "warning"
	Missing = "missing"
	Off     = "off"
)

// staleBackup is the age after which the last backup is worth a warning: two nightly runs were missed.
const staleBackup = 48 * time.Hour

// appPlatforms need the operator to register an app with the platform; the others connect with the user's own keys.
var appPlatforms = []string{social.Facebook, social.Instagram, social.Threads, social.X, social.TikTok, social.YouTube, social.LinkedIn, social.Pinterest, social.GoogleBusiness}

// Item is one thing to set up. Code names the reason, for the text the client shows.
type Item struct {
	Key   string     `json:"key"`
	State string     `json:"state"`
	Code  string     `json:"code,omitempty"`
	At    *time.Time `json:"at,omitempty"`
}

// Platform says whether this installation has the app keys of one platform.
type Platform struct {
	Provider   string `json:"provider"`
	Configured bool   `json:"configured"`
}

// Status is the answer of GET /operator/setup.
type Status struct {
	PublicURL string     `json:"public_url"`
	Items     []Item     `json:"items"`
	Platforms []Platform `json:"platforms"`
}

// API answers the operator's setup status.
type API struct {
	Cfg      *config.Config
	Pool     *pgxpool.Pool
	Registry *social.Registry
	// Workers reports how many job workers are running; nil leaves the item out.
	Workers func(ctx context.Context) (int, error)
	Now     func() time.Time
}

// AsynqWorkers counts the workers that have a heartbeat in Redis.
func AsynqWorkers(rdb redis.UniversalClient) func(context.Context) (int, error) {
	return func(context.Context) (int, error) {
		servers, err := asynq.NewInspectorFromRedisClient(rdb).Servers()
		return len(servers), err
	}
}

// OperatorRoutes mounts /operator/setup below the authenticated API root.
func (a *API) OperatorRoutes(r chi.Router) {
	r.With(operatorOnly).Get("/operator/setup", httpx.Handle(a.handle))
}

// operatorOnly admits super admins signed in with a browser session: no API key and no AI client, whoever made it.
func operatorOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p := identity.PrincipalFrom(r.Context()); p == nil || !p.IsSessionUser() || !p.IsSuperAdmin {
			httpx.WriteError(w, r, httpx.NotFound("route not found"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *API) handle(w http.ResponseWriter, r *http.Request) error {
	status, err := a.Status(r.Context())
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, status)
	return nil
}

// Status reads the configuration and the last backup.
func (a *API) Status(ctx context.Context) (Status, error) {
	cfg := a.Cfg
	out := Status{PublicURL: cfg.AppURL.Scheme + "://" + cfg.AppURL.Host, Items: []Item{publicAddress(cfg), mail(cfg), media(cfg)}, Platforms: []Platform{}}
	backup, err := a.backup(ctx)
	if err != nil {
		return out, err
	}
	out.Items = append(out.Items, backup)
	if a.Workers != nil {
		item := Item{Key: "worker", State: OK}
		switch n, err := a.Workers(ctx); {
		case err != nil:
			item.State, item.Code = Warning, "unreachable"
		case n == 0:
			item.State, item.Code = Missing, "not_running"
		}
		out.Items = append(out.Items, item)
	}
	out.Items = append(out.Items, publishing(cfg))
	// Only listed when it needs attention: with S3 and no list of origins the web app lets media load from any https site.
	if cfg.IsProduction() && cfg.Media.Driver == "s3" && !namesAnOrigin(cfg.CSPMediaOrigins) {
		out.Items = append(out.Items, Item{Key: "media_policy", State: Warning, Code: "media_origins_open"})
	}
	for _, key := range appPlatforms {
		configured := false
		if a.Registry != nil {
			_, configured = a.Registry.Get(key)
		}
		// Keys the operator entered in the web app count like those of the environment.
		if family, needsApp := platformapps.FamilyOf(key); !configured && needsApp && a.Pool != nil {
			row, err := store.New(a.Pool).ActivePlatformApp(ctx, store.ActivePlatformAppParams{Family: family})
			if err != nil && !db.IsNotFound(err) {
				return out, err
			}
			configured = err == nil && row.SecretEnc != nil
		}
		out.Platforms = append(out.Platforms, Platform{Provider: key, Configured: configured})
	}
	return out, nil
}

func isLocal(host string) bool {
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func publicAddress(cfg *config.Config) Item {
	item := Item{Key: "public_address", State: OK}
	switch {
	case isLocal(cfg.AppURL.Hostname()):
		item.State, item.Code = Warning, "local_address"
	case cfg.AppURL.Scheme != "https":
		item.State, item.Code = Warning, "not_https"
	}
	return item
}

func mail(cfg *config.Config) Item {
	item := Item{Key: "mail", State: OK}
	switch host := cfg.Mail.Host; {
	case cfg.Mail.Driver != "smtp" || host == "":
		item.State, item.Code = Missing, "not_configured"
	case isLocal(host) || strings.EqualFold(host, "mailpit"):
		item.State, item.Code = Warning, "test_server"
	case cfg.Mail.TLSMode == "none":
		item.State, item.Code = Warning, "unencrypted"
	}
	return item
}

func media(cfg *config.Config) Item {
	item := Item{Key: "storage", State: OK}
	switch {
	case cfg.Media.Driver != "s3":
		item.State, item.Code = Warning, "local_disk"
	case cfg.Media.Bucket == "":
		item.State, item.Code = Missing, "not_configured"
	}
	return item
}

func (a *API) backup(ctx context.Context) (Item, error) {
	item := Item{Key: "backup", State: OK}
	run, err := store.New(a.Pool).LatestBackupRun(ctx)
	if db.IsNotFound(err) {
		item.State, item.Code = Missing, "never"
		return item, nil
	}
	if err != nil {
		return item, err
	}
	item.At = &run.FinishedAt
	now := time.Now
	if a.Now != nil {
		now = a.Now
	}
	switch {
	case now().Sub(run.FinishedAt) > staleBackup:
		item.State, item.Code = Warning, "stale"
	case !run.Offsite:
		item.State, item.Code = Warning, "same_machine"
	}
	return item, nil
}

// namesAnOrigin reads CSP_MEDIA_ORIGINS like the web app does (apps/web/lib/csp.ts): spaces or commas, http(s) only.
func namesAnOrigin(list string) bool {
	for _, entry := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
		if u, err := url.Parse(entry); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			return true
		}
	}
	return false
}

// publishing says whether posts can reach real platforms at all.
func publishing(cfg *config.Config) Item {
	if !cfg.Publishing.AllowRealPublishing {
		return Item{Key: "publishing", State: Off, Code: "test_only"}
	}
	if cfg.IsProduction() && cfg.Publishing.AllowMockProvider {
		return Item{Key: "publishing", State: Warning, Code: "test_accounts_allowed"}
	}
	return Item{Key: "publishing", State: OK}
}
