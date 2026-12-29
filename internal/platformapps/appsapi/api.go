// Package appsapi lets a signed-in person enter, check and remove the platform app keys of a workspace or of the whole
// installation. Secrets go in and are never answered, logged or audited.
package appsapi

import (
	"context"
	"crypto/subtle"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platformapps"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/metagraph"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// environmentID names, per family, the environment variable of the client id.
var environmentID = map[string]string{"meta": "META_APP_ID", "threads": "THREADS_APP_ID", "x": "X_CLIENT_ID", "tiktok": "TIKTOK_CLIENT_KEY",
	"youtube": "YOUTUBE_CLIENT_ID", "linkedin": "LINKEDIN_CLIENT_ID", "pinterest": "PINTEREST_APP_ID", "google_business": "GBP_CLIENT_ID"}

// environmentSecret names, per family, the variable of the client secret.
var environmentSecret = map[string]string{"meta": "META_APP_SECRET", "threads": "THREADS_APP_SECRET", "x": "X_CLIENT_SECRET", "tiktok": "TIKTOK_CLIENT_SECRET",
	"youtube": "YOUTUBE_CLIENT_SECRET", "linkedin": "LINKEDIN_CLIENT_SECRET", "pinterest": "PINTEREST_APP_SECRET", "google_business": "GBP_CLIENT_SECRET"}

var (
	// Client ids and config ids are put into addresses and forms: a strict set of characters, no spaces, no slashes.
	clientIDRe = regexp.MustCompile(`^[A-Za-z0-9._\-]{3,200}$`)
	metaIDRe   = regexp.MustCompile(`^[0-9]{5,30}$`)
	configIDRe = regexp.MustCompile(`^[0-9]{1,32}$`)
	// The version becomes part of the Graph URL path or a header.
	versionRe = map[string]*regexp.Regexp{"meta": regexp.MustCompile(`^v[0-9]{1,2}\.[0-9]$`), "linkedin": regexp.MustCompile(`^[0-9]{6}$`)}
	checkRule = ratelimit.Rule{Name: "platform_app_check", Max: 10, Window: time.Minute}
)

const defaultGraphVersion = "v27.0"

// API serves both scopes.
type API struct {
	Pool     *pgxpool.Pool
	Apps     *platformapps.Resolver
	Notifier *notify.Notifier // optional
	Limiter  ratelimit.Limiter
	// Environment holds the app variables of the process (config.Providers).
	Environment map[string]string
	// WorkspaceApps lets workspaces use apps of their own (PLATFORM_APPS_WORKSPACE).
	WorkspaceApps bool
	AppURL        string
	// YouTubeApproved is the environment's approval for derived YouTube metrics; accounts moved to a row keep it.
	YouTubeApproved bool
	// GraphURL overrides Meta's host in tests.
	GraphURL string
}

// App is what is stored of one app. There is no secret in it.
type App struct {
	ClientID                 string     `json:"client_id"`
	SecretSavedAt            *time.Time `json:"secret_saved_at"` // null when the keys were removed
	Version                  string     `json:"version"`
	ConfigID                 string     `json:"config_id"`
	TikTokAudited            bool       `json:"tiktok_audited"`
	YouTubeAnalyticsApproved bool       `json:"youtube_analytics_approved"`
	Accounts                 int        `json:"accounts"`
	UpdatedAt                time.Time  `json:"updated_at"`
}

// Entry is one app family as a scope sees it.
type Entry struct {
	Family                string   `json:"family"`
	Providers             []string `json:"providers"`
	RedirectURIs          []string `json:"redirect_uris"`
	Effective             string   `json:"effective"`
	Own                   *App     `json:"own"`
	InstallationSet       bool     `json:"installation_configured"`
	EnvironmentSet        bool     `json:"environment_configured"`
	Check                 string   `json:"check"`
	AccountsOnRetired     int      `json:"accounts_on_retired"`
	AccountsOnEnvironment int      `json:"accounts_on_environment"`
}

// List is the answer of GET.
type List struct {
	CanEdit              bool    `json:"can_edit"`
	WorkspaceAppsAllowed bool    `json:"workspace_apps_allowed"`
	Apps                 []Entry `json:"apps"`
}

// scope is whose apps a request is about; workspace nil means the installation.
type scope struct{ workspace *uuid.UUID }

func (s scope) key() string {
	if s.workspace == nil {
		return "installation"
	}
	return s.workspace.String()
}

// WorkspaceRoutes are mounted below /workspaces/{workspaceID}. Reading and writing need the same: signed in, allowed to
// manage social accounts and settings, and not limited to some brands (the apps serve all of them).
func (a *API) WorkspaceRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(workspace.RequireSession, workspace.Require(rbac.PermSocialAccountsManage), workspace.Require(rbac.PermSettingsManage), allBrands)
		r.Get("/platform-apps", httpx.Handle(a.list(workspaceScope)))
		r.Put("/platform-apps/{family}", httpx.Handle(a.save(workspaceScope)))
		r.Delete("/platform-apps/{family}", httpx.Handle(a.remove(workspaceScope)))
	})
}

// AdminRoutes are mounted below /api/v1, for the person who runs the installation.
func (a *API) AdminRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(superAdmin)
		r.Get("/admin/platform-apps", httpx.Handle(a.list(installationScope)))
		r.Put("/admin/platform-apps/{family}", httpx.Handle(a.save(installationScope)))
		r.Delete("/admin/platform-apps/{family}", httpx.Handle(a.remove(installationScope)))
	})
}

func allBrands(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !identity.AccessFrom(r.Context()).AllBrands {
			httpx.WriteError(w, r, httpx.Forbidden("forbidden", "you do not have permission for this action"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func superAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p := identity.PrincipalFrom(r.Context()); p == nil || !p.IsSessionUser() || !p.IsSuperAdmin {
			httpx.WriteError(w, r, httpx.Forbidden("forbidden", "only the person who runs this installation can do this"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func workspaceScope(r *http.Request) scope {
	id := identity.AccessFrom(r.Context()).WorkspaceID
	return scope{workspace: &id}
}

func installationScope(*http.Request) scope { return scope{} }

func checkKind(family string) string {
	if family == "meta" {
		return "on_save"
	}
	return "first_connection"
}

func (a *API) environmentSet(family string) bool {
	ps := platformapps.ProvidersOf(family)
	if len(ps) == 0 || a.Apps == nil || a.Apps.Env == nil {
		return false
	}
	_, ok := a.Apps.Env.Get(ps[0])
	return ok
}

func view(row store.PlatformApp, accounts int) *App {
	v := &App{ClientID: row.ClientID, Version: row.Version, ConfigID: row.ConfigID, TikTokAudited: row.TiktokAudited,
		YouTubeAnalyticsApproved: row.YoutubeAnalyticsApproved, Accounts: accounts, UpdatedAt: row.UpdatedAt}
	if row.SecretEnc != nil {
		v.SecretSavedAt = &row.SecretSetAt
	}
	return v
}

func accountsByApp(ctx context.Context, q *store.Queries, rows []store.PlatformApp) (map[uuid.UUID]int, error) {
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	counts, err := q.CountAccountsByApp(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]int, len(counts))
	for _, c := range counts {
		out[c.AppID] = int(c.N)
	}
	return out, nil
}

func (a *API) list(of func(*http.Request) scope) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		sc := of(r)
		q := store.New(a.Pool)
		rows, err := q.ListPlatformApps(ctx, sc.workspace)
		if err != nil {
			return err
		}
		installation, err := q.ListPlatformApps(ctx, nil)
		if err != nil {
			return err
		}
		counts, err := accountsByApp(ctx, q, rows)
		if err != nil {
			return err
		}
		out := List{CanEdit: sc.workspace == nil || a.WorkspaceApps, WorkspaceAppsAllowed: a.WorkspaceApps, Apps: []Entry{}}
		for _, f := range platformapps.Families {
			e := Entry{Family: f.Key, Providers: f.Providers, RedirectURIs: []string{}, Check: checkKind(f.Key), EnvironmentSet: a.environmentSet(f.Key)}
			for _, p := range f.Providers {
				e.RedirectURIs = append(e.RedirectURIs, strings.TrimRight(a.AppURL, "/")+"/social-accounts/callback/"+p)
			}
			e.InstallationSet = slices.ContainsFunc(installation, func(x store.PlatformApp) bool { return x.Family == f.Key && x.RetiredAt == nil })
			for _, row := range rows {
				switch {
				case row.Family != f.Key:
				case row.RetiredAt == nil:
					e.Own = view(row, counts[row.ID])
				default:
					e.AccountsOnRetired += counts[row.ID]
				}
			}
			n, err := q.CountEnvironmentAccounts(ctx, store.CountEnvironmentAccountsParams{Providers: f.Providers, WorkspaceID: sc.workspace})
			if err != nil {
				return err
			}
			e.AccountsOnEnvironment = int(n)
			switch {
			case sc.workspace != nil && a.WorkspaceApps && e.Own != nil:
				e.Effective = platformapps.SourceWorkspace
			case e.InstallationSet:
				e.Effective = platformapps.SourceInstallation
			case e.EnvironmentSet:
				e.Effective = platformapps.SourceEnvironment
			default:
				e.Effective = platformapps.SourceNone
			}
			out.Apps = append(out.Apps, e)
		}
		httpx.Data(w, http.StatusOK, out)
		return nil
	}
}

type saveRequest struct {
	ClientID                 string `json:"client_id"`
	ClientSecret             string `json:"client_secret"` // write-only; may be left out to change the rest
	Version                  string `json:"version"`
	ConfigID                 string `json:"config_id"`
	TikTokAudited            *bool  `json:"tiktok_audited"`             // left out = unchanged
	YouTubeAnalyticsApproved *bool  `json:"youtube_analytics_approved"` // left out = unchanged
}

// Saved is the answer of PUT.
type Saved struct {
	App     *App   `json:"app"`
	Checked bool   `json:"checked"`
	Reason  string `json:"reason"` // why it could not be checked: "unreachable" or "first_connection"
	// AccountsOnOld is how many accounts go on working with the previous client id until they are connected again.
	AccountsOnOld int `json:"accounts_on_old"`
	// EnvironmentSecretDiffers: the client id is the environment's but the secret is not, so its accounts stayed there.
	EnvironmentSecretDiffers bool `json:"environment_secret_differs"`
}

func (req *saveRequest) check(family string) error {
	v := httpx.Validation{}
	req.ClientID, req.ClientSecret = strings.TrimSpace(req.ClientID), strings.TrimSpace(req.ClientSecret)
	req.Version, req.ConfigID = strings.TrimSpace(req.Version), strings.TrimSpace(req.ConfigID)
	re := clientIDRe
	if family == "meta" || family == "threads" {
		re = metaIDRe
	}
	v.Check(re.MatchString(req.ClientID), "client_id", "not a client id of this platform")
	v.Check(len(req.ClientSecret) <= 500 && !strings.ContainsFunc(req.ClientSecret, func(c rune) bool { return unicode.IsSpace(c) || unicode.IsControl(c) }),
		"client_secret", "no spaces, at most 500 characters")
	vr := versionRe[family]
	v.Check(req.Version == "" || (vr != nil && vr.MatchString(req.Version)), "version", "not a version of this platform")
	v.Check(req.ConfigID == "" || (family == "meta" && configIDRe.MatchString(req.ConfigID)), "config_id", "at most 32 digits, for Meta only")
	v.Check(req.TikTokAudited == nil || !*req.TikTokAudited || family == "tiktok", "tiktok_audited", "for TikTok only")
	v.Check(req.YouTubeAnalyticsApproved == nil || !*req.YouTubeAnalyticsApproved || family == "youtube", "youtube_analytics_approved", "for YouTube only")
	return v.Err()
}

func familyOf(r *http.Request) (string, error) {
	f := chi.URLParam(r, "family")
	if len(platformapps.ProvidersOf(f)) == 0 {
		return "", httpx.NotFound("platform app not found")
	}
	return f, nil
}

// checkMeta asks Meta for an app access token, which needs no user. ok false with a nil error means it could not ask.
func (a *API) checkMeta(ctx context.Context, id, secret, version string) (ok bool, err error) {
	if version == "" {
		version = defaultGraphVersion
	}
	host := a.GraphURL
	if host == "" {
		host = "https://graph.facebook.com"
	}
	client := a.Apps.Client
	if client == nil {
		client = social.NewHTTPClient(15 * time.Second)
	}
	g := metagraph.Graph{Base: host + "/" + version, AppSecret: secret, Client: client}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var token struct {
		AccessToken string `json:"access_token"`
	}
	q := map[string][]string{"client_id": {id}, "client_secret": {secret}, "grant_type": {"client_credentials"}}
	if _, err := g.HTTP(secret).Get(ctx, g.URL("/oauth/access_token"), q, &token, nil); err != nil {
		// Meta answers a wrong pair with 400 (also under a code that reads as temporary elsewhere): the status decides.
		if se := social.AsError(err); se.Kind != social.RateLimited && (se.HTTPStatus == http.StatusBadRequest || se.HTTPStatus == http.StatusUnauthorized || se.HTTPStatus == http.StatusForbidden) {
			return false, httpx.Coded(http.StatusUnprocessableEntity, "app_check_failed", nil)
		}
		return false, nil
	}
	return token.AccessToken != "", nil
}

func (a *API) save(of func(*http.Request) scope) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		sc := of(r)
		family, err := familyOf(r)
		if err != nil {
			return err
		}
		if sc.workspace != nil && !a.WorkspaceApps {
			return httpx.Coded(http.StatusForbidden, "workspace_apps_off", nil)
		}
		var req saveRequest
		if err := httpx.DecodeJSON(w, r, &req); err != nil {
			return err
		}
		if err := req.check(family); err != nil {
			return err
		}
		p := identity.PrincipalFrom(ctx)
		out := Saved{Reason: "first_connection"}
		// Asked before the transaction: no lock is held while a platform answers.
		if family == "meta" && req.ClientSecret != "" {
			if a.Limiter != nil {
				if res, err := a.Limiter.Allow(ctx, checkRule, p.UserID.String()); err == nil && !res.Allowed {
					return &httpx.Error{Status: http.StatusTooManyRequests, Code: "rate_limited", Message: "too many attempts"}
				}
			}
			if out.Checked, err = a.checkMeta(ctx, req.ClientID, req.ClientSecret, req.Version); err != nil {
				return err
			}
			out.Reason = ""
			if !out.Checked {
				out.Reason = "unreachable"
			}
		}
		err = db.InTx(ctx, a.Pool, func(q *store.Queries) error {
			if err := q.LockPlatformAppScope(ctx, store.LockPlatformAppScopeParams{Scope: sc.key(), Family: family}); err != nil {
				return err
			}
			active, err := q.ActivePlatformApp(ctx, store.ActivePlatformAppParams{WorkspaceID: sc.workspace, Family: family})
			hasActive := err == nil
			if err != nil && !db.IsNotFound(err) {
				return err
			}
			row, err := q.PlatformAppByClient(ctx, store.PlatformAppByClientParams{WorkspaceID: sc.workspace, Family: family, ClientID: req.ClientID})
			exists := err == nil
			if err != nil && !db.IsNotFound(err) {
				return err
			}
			if req.ClientSecret == "" && (!exists || row.SecretEnc == nil) {
				return httpx.Validation{"client_secret": "required for a new client id"}.Err()
			}
			if hasActive && (!exists || active.ID != row.ID) {
				counts, err := accountsByApp(ctx, q, []store.PlatformApp{active})
				if err != nil {
					return err
				}
				out.AccountsOnOld = counts[active.ID]
				if err := q.RetirePlatformApp(ctx, active.ID); err != nil {
					return err
				}
			}
			id := row.ID
			if !exists {
				if id, err = uuid.NewV7(); err != nil {
					return err
				}
			}
			var enc *string
			if req.ClientSecret != "" {
				ct, err := a.Apps.Keys.Encrypt([]byte(req.ClientSecret), platformapps.SecretAAD(id))
				if err != nil {
					return err
				}
				enc = &ct
			}
			if exists {
				row, err = q.UpdatePlatformApp(ctx, store.UpdatePlatformAppParams{SecretEnc: enc, Version: req.Version, ConfigID: req.ConfigID, ID: id})
			} else {
				row, err = q.InsertPlatformApp(ctx, store.InsertPlatformAppParams{ID: id, WorkspaceID: sc.workspace, Family: family, ClientID: req.ClientID,
					SecretEnc: enc, Version: req.Version, ConfigID: req.ConfigID, CreatedBy: &p.UserID})
			}
			if err != nil {
				return err
			}
			// A saved secret is worth another try for the accounts that were held for the app.
			if enc != nil {
				if _, err := q.ReviveAccountsOfApp(ctx, id); err != nil {
					return err
				}
			}
			// The accounts of the environment move only when both halves of its pair were typed: a mistyped secret must
			// not reach accounts that work.
			adopt := false
			if sc.workspace == nil && req.ClientSecret != "" && a.Environment[environmentID[family]] == req.ClientID {
				adopt = subtle.ConstantTimeCompare([]byte(a.Environment[environmentSecret[family]]), []byte(req.ClientSecret)) == 1
				out.EnvironmentSecretDiffers = !adopt
			}
			// Approvals left out stay as they are.
			audited, approved := row.TiktokAudited, row.YoutubeAnalyticsApproved
			if req.TikTokAudited != nil {
				audited = *req.TikTokAudited
			}
			if req.YouTubeAnalyticsApproved != nil {
				approved = *req.YouTubeAnalyticsApproved
			} else if adopt && family == "youtube" {
				approved = a.YouTubeApproved
			}
			if err := q.SetPlatformAppApprovals(ctx, store.SetPlatformAppApprovalsParams{TiktokAudited: audited, YoutubeAnalyticsApproved: approved, ID: id}); err != nil {
				return err
			}
			if adopt {
				if _, err := q.AdoptEnvironmentAccounts(ctx, store.AdoptEnvironmentAccountsParams{AppID: id, Providers: platformapps.ProvidersOf(family)}); err != nil {
					return err
				}
			}
			// Accounts that bring the audit with them: the row takes it over, or the next reconnect would drop it.
			if adopt && family == "tiktok" && req.TikTokAudited == nil && !audited {
				n, err := q.CountTikTokAuditedOfApp(ctx, id)
				if err != nil {
					return err
				}
				if n > 0 {
					if err := q.SetPlatformAppApprovals(ctx, store.SetPlatformAppApprovalsParams{TiktokAudited: true, YoutubeAnalyticsApproved: approved, ID: id}); err != nil {
						return err
					}
				}
			}
			if family == "tiktok" && req.TikTokAudited != nil {
				if err := q.SetTikTokAuditedOfApp(ctx, store.SetTikTokAuditedOfAppParams{Audited: audited, AppID: id}); err != nil {
					return err
				}
			}
			if err := q.PurgeUnusedPlatformApps(ctx); err != nil {
				return err
			}
			if row, err = q.GetPlatformApp(ctx, id); err != nil {
				return err
			}
			counts, err := accountsByApp(ctx, q, []store.PlatformApp{row})
			if err != nil {
				return err
			}
			out.App = view(row, counts[id])
			return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: sc.workspace, Action: "platform_app.save", TargetType: "platform_app", TargetID: id.String(),
				Metadata: map[string]any{"family": family, "client_id": req.ClientID, "keys_changed": enc != nil}})
		})
		if err != nil {
			return err
		}
		httpx.Data(w, http.StatusOK, out)
		return nil
	}
}

// Removed is the answer of DELETE.
type Removed struct {
	// AccountsOnOld go on working with the stored keys (0 when the keys were removed).
	AccountsOnOld int `json:"accounts_on_old"`
	// AccountsNeedReconnect were flagged because their keys were removed for good.
	AccountsNeedReconnect int `json:"accounts_need_reconnect"`
}

// remove stops using an app for new connections; with ?remove_keys=true the secrets are erased too and the accounts
// that need them are flagged at once, so that their posts wait instead of failing.
func (a *API) remove(of func(*http.Request) scope) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		sc := of(r)
		family, err := familyOf(r)
		if err != nil {
			return err
		}
		wipe := r.URL.Query().Get("remove_keys") == "true"
		var out Removed
		err = db.InTx(ctx, a.Pool, func(q *store.Queries) error {
			if err := q.LockPlatformAppScope(ctx, store.LockPlatformAppScopeParams{Scope: sc.key(), Family: family}); err != nil {
				return err
			}
			rows, err := q.ListPlatformApps(ctx, sc.workspace)
			if err != nil {
				return err
			}
			rows = slices.DeleteFunc(rows, func(x store.PlatformApp) bool { return x.Family != family || (!wipe && x.RetiredAt != nil) })
			if len(rows) == 0 {
				return httpx.NotFound("platform app not found")
			}
			counts, err := accountsByApp(ctx, q, rows)
			if err != nil {
				return err
			}
			for _, row := range rows {
				if !wipe {
					out.AccountsOnOld += counts[row.ID]
					if err := q.RetirePlatformApp(ctx, row.ID); err != nil {
						return err
					}
					continue
				}
				if err := q.WipePlatformAppSecret(ctx, row.ID); err != nil {
					return err
				}
				accounts, err := q.ListAccountsOfApp(ctx, row.ID)
				if err != nil {
					return err
				}
				for _, acct := range accounts {
					if err := a.flag(ctx, q, acct); err != nil {
						return err
					}
					out.AccountsNeedReconnect++
				}
			}
			if err := q.PurgeUnusedPlatformApps(ctx); err != nil {
				return err
			}
			return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: sc.workspace, Action: "platform_app.remove", TargetType: "platform_app",
				Metadata: map[string]any{"family": family, "keys_removed": wipe}})
		})
		if err != nil {
			return err
		}
		httpx.Data(w, http.StatusOK, out)
		return nil
	}
}

func (a *API) flag(ctx context.Context, q *store.Queries, acct store.ListAccountsOfAppRow) error {
	if acct.Status == "needs_reconnect" {
		return nil
	}
	if err := publishing.MarkNeedsReconnect(ctx, q, acct.ID, publishing.CodeAppUnusable); err != nil {
		return err
	}
	if a.Notifier == nil {
		return nil
	}
	_, err := a.Notifier.AccountDisconnected(ctx, q, acct.WorkspaceID, acct.BrandID, acct.ID, acct.DisplayName, string(social.AuthExpired))
	return err
}
