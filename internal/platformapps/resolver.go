// Package platformapps holds the platform app keys entered in the web app and picks the adapter for an account or a
// new connection. The environment keeps working where no stored app applies.
package platformapps

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Family is one app a platform owner registers; it may serve several providers (Meta: Facebook and Instagram).
type Family struct {
	Key       string
	Providers []string
}

// Families lists the apps that can be entered, in the order they are shown.
var Families = []Family{
	{"meta", []string{social.Facebook, social.Instagram}},
	{"threads", []string{social.Threads}},
	{"x", []string{social.X}},
	{"tiktok", []string{social.TikTok}},
	{"youtube", []string{social.YouTube}},
	{"linkedin", []string{social.LinkedIn}},
	{"pinterest", []string{social.Pinterest}},
	{"google_business", []string{social.GoogleBusiness}},
}

// FamilyOf is the app family of a provider; ok is false for providers that need no app (LINE, Bluesky, Mastodon, mock).
func FamilyOf(provider string) (string, bool) {
	for _, f := range Families {
		for _, p := range f.Providers {
			if p == provider {
				return f.Key, true
			}
		}
	}
	return "", false
}

// ProvidersOf lists the providers of a family.
func ProvidersOf(family string) []string {
	for _, f := range Families {
		if f.Key == family {
			return f.Providers
		}
	}
	return nil
}

// Sources of the app in force.
const (
	SourceWorkspace    = "workspace"
	SourceInstallation = "installation"
	SourceEnvironment  = "environment"
	SourceNone         = "none"
)

// SecretAAD binds a stored secret to its row.
func SecretAAD(id uuid.UUID) string { return "platform_app:" + id.String() + ":secret" }

// Resolver builds adapters for stored apps and keeps them until their row changes, which every use checks, so a
// change reaches all processes at once without a restart.
type Resolver struct {
	Env    *social.Registry // adapters built from the environment, and those that need no app
	Keys   *security.Keyring
	AppURL string
	Client *http.Client
	// Build makes the adapters of stored apps (providers.All); without it only the environment's apps work. It is handed
	// in because the adapters' own tests use the publishing engine, which uses this package.
	Build func(map[string]adapterkit.Config, *http.Client) []social.Provider
	// InstallationOnly ignores apps of workspaces for new connections (PLATFORM_APPS_WORKSPACE=false).
	InstallationOnly bool
	// Tune adjusts the configuration of a built adapter (tests point it at a stub server).
	Tune func(*adapterkit.Config)

	cache sync.Map // cacheKey -> social.Provider
}

// New returns a resolver over the environment's adapters.
func New(env *social.Registry, keys *security.Keyring, appURL string) *Resolver {
	return &Resolver{Env: env, Keys: keys, AppURL: appURL}
}

type cacheKey struct {
	id       uuid.UUID
	provider string
}

// cached is one adapter per app and provider, replaced when the row changes.
type cached struct {
	updated time.Time
	p       social.Provider
}

// errMisconfigured is a resolver set up without what it needs: a fault of the program, never of an account.
var errMisconfigured = errors.New("platformapps: resolver has no keyring or adapter builder")

// fromEnv is the adapter the environment configured.
func (r *Resolver) fromEnv(provider string) (social.Provider, bool) {
	if r == nil || r.Env == nil {
		return nil, false
	}
	return r.Env.Get(provider)
}

// build returns the adapter of a stored app.
func (r *Resolver) build(row store.PlatformApp, provider string) (social.Provider, bool, error) {
	if row.SecretEnc == nil {
		return nil, false, nil // the keys were removed for good
	}
	if r.Keys == nil || r.Build == nil {
		return nil, false, errMisconfigured
	}
	k := cacheKey{row.ID, provider}
	if c, ok := r.cache.Load(k); ok && c.(cached).updated.Equal(row.UpdatedAt) {
		return c.(cached).p, true, nil
	}
	secret, err := r.Keys.Decrypt(*row.SecretEnc, SecretAAD(row.ID))
	if err != nil {
		return nil, false, fmt.Errorf("platform app %s: %w", row.ID, err)
	}
	cfg := adapterkit.Config{ClientID: row.ClientID, ClientSecret: string(secret), Version: row.Version, RedirectBase: r.AppURL}
	if row.ConfigID != "" {
		cfg.Extra = map[string]string{"config_id": row.ConfigID}
	}
	if r.Tune != nil {
		r.Tune(&cfg)
	}
	built := r.Build(map[string]adapterkit.Config{provider: cfg}, r.Client)
	if len(built) != 1 {
		return nil, false, nil
	}
	r.cache.Store(k, cached{row.UpdatedAt, built[0]})
	return built[0], true, nil
}

// Answers that mean "there is no adapter". Any other error is a failure to find out and must not change anything.
var (
	// ErrNotConfigured: the account uses the environment's app and the environment has none.
	ErrNotConfigured = errors.New("platformapps: no app is configured for this platform")
	// ErrUnusable: the app the account was connected with cannot be used (keys removed or unreadable). Another app is
	// never used instead: the account's tokens belong to this one.
	ErrUnusable = errors.New("platformapps: the app of this account cannot be used")
)

// For returns the adapter an account's tokens work with: the app they were issued to (retired or not), else the
// environment's. Read q in the transaction that holds the account's credential, so that token and app are one pair.
func (r *Resolver) For(ctx context.Context, q *store.Queries, provider string, workspaceID uuid.UUID, appID *uuid.UUID) (social.Provider, error) {
	if appID == nil {
		if p, ok := r.fromEnv(provider); ok {
			return p, nil
		}
		return nil, ErrNotConfigured
	}
	family, _ := FamilyOf(provider)
	row, err := q.GetPlatformAppFor(ctx, store.GetPlatformAppForParams{ID: *appID, Family: family, WorkspaceID: &workspaceID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUnusable
	}
	if err != nil {
		return nil, err
	}
	p, ok, err := r.build(row, provider)
	if errors.Is(err, errMisconfigured) {
		return nil, err
	}
	if err != nil || !ok {
		return nil, errors.Join(ErrUnusable, err)
	}
	return p, nil
}

// Effective is the app a new connection of a workspace uses now: its own, else the installation's, else the
// environment's. appID is nil for the environment.
func (r *Resolver) Effective(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, provider string) (p social.Provider, appID *uuid.UUID, source string, err error) {
	if family, ok := FamilyOf(provider); ok {
		for _, scope := range []struct {
			workspace *uuid.UUID
			source    string
		}{{&workspaceID, SourceWorkspace}, {nil, SourceInstallation}} {
			if scope.workspace != nil && r.InstallationOnly {
				continue
			}
			row, err := q.ActivePlatformApp(ctx, store.ActivePlatformAppParams{WorkspaceID: scope.workspace, Family: family})
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return nil, nil, SourceNone, err
			}
			p, ok, err := r.build(row, provider)
			if err != nil || !ok {
				return nil, nil, SourceNone, err
			}
			return p, &row.ID, scope.source, nil
		}
	}
	if p, ok := r.fromEnv(provider); ok {
		return p, nil, SourceEnvironment, nil
	}
	return nil, nil, SourceNone, nil
}

// Secret is the secret of an account's own app, for calls that must be proved with it; empty for the environment.
func (r *Resolver) Secret(ctx context.Context, q *store.Queries, appID *uuid.UUID) (string, error) {
	if appID == nil {
		return "", nil
	}
	row, err := q.GetPlatformApp(ctx, *appID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.SecretEnc == nil) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	b, err := r.Keys.Decrypt(*row.SecretEnc, SecretAAD(row.ID))
	return string(b), err
}

// CanDelete reports whether posts of a provider can be deleted through its API, whichever app is used.
func (r *Resolver) CanDelete(provider string) bool {
	p, ok := r.shape(provider)
	if ok {
		_, ok = p.(social.Deleter)
	}
	return ok
}

// CanDeleteComment reports whether our first comment can be deleted on a platform, whichever app is used.
func (r *Resolver) CanDeleteComment(provider string) bool {
	p, ok := r.shape(provider)
	if ok {
		_, ok = p.(social.CommentDeleter)
	}
	return ok
}

// CanRefresh reports whether a provider's tokens can be renewed, whichever app is used.
func (r *Resolver) CanRefresh(provider string) bool {
	p, ok := r.shape(provider)
	if ok {
		_, ok = p.(social.Refresher)
	}
	return ok
}

// shape is an adapter of the provider for questions about what it can do, never for calls.
func (r *Resolver) shape(provider string) (social.Provider, bool) {
	if p, ok := r.fromEnv(provider); ok {
		return p, true
	}
	// Without a way to enter keys, a platform the environment does not configure is simply not there.
	if _, needsApp := FamilyOf(provider); !needsApp || r.Build == nil || r.Keys == nil {
		return nil, false
	}
	built := r.Build(map[string]adapterkit.Config{provider: {}}, nil)
	if len(built) != 1 {
		return nil, false
	}
	return built[0], true
}
