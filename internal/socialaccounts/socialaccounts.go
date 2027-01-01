// Package socialaccounts manages connected social accounts: list/get/update/disconnect, credential validation,
// the OAuth connect flow (start → provider → callback → pick accounts → finish), mock accounts for development and
// the capability matrix endpoint. Credentials are encrypted with security.Keyring and bound to their account (AAD).
package socialaccounts

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/platformapps"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// Service holds the handler dependencies.
type Service struct {
	Pool     *pgxpool.Pool
	Keys     *security.Keyring
	Registry *social.Registry
	// Apps picks adapters by platform app; nil uses the registry alone.
	Apps     *platformapps.Resolver
	Notifier *notify.Notifier // optional
	// AppURL is the public web origin; the OAuth redirect URI is AppURL + "/social-accounts/callback/<provider>"
	// (a web page that forwards code+state to GET /api/v1/social-accounts/callback/<provider>).
	AppURL       string
	CookieSecure bool
	// Plans holds the limits of a hosted installation; nil (the normal case) allows everything.
	Plans *plans.Guard
	// Limiter bounds connection attempts per user; New installs an in-process one, the server can share Redis.
	Limiter ratelimit.Limiter
	now     func() time.Time
}

// New builds the service. registry and notifier may be nil.
func New(pool *pgxpool.Pool, keys *security.Keyring, registry *social.Registry, notifier *notify.Notifier, appURL string, cookieSecure bool) *Service {
	return &Service{Pool: pool, Keys: keys, Registry: registry, Notifier: notifier, AppURL: strings.TrimRight(appURL, "/"), CookieSecure: cookieSecure,
		Limiter: ratelimit.NewMemory(), now: time.Now}
}

func (s *Service) q() *store.Queries { return store.New(s.Pool) }

// apps is the resolver the server handed in; without one only the environment's adapters exist.
func (s *Service) apps() *platformapps.Resolver {
	if s.Apps == nil {
		return platformapps.New(s.Registry, s.Keys, s.AppURL)
	}
	return s.Apps
}

func (s *Service) provider(key string) (social.Provider, bool) {
	if s.Registry == nil {
		return nil, false
	}
	return s.Registry.Get(key)
}

// Routes mounts the workspace-scoped routes.
func (s *Service) Routes(r chi.Router) {
	r.With(workspace.Require(rbac.PermSocialAccountsRead)).Get("/capabilities", httpx.Handle(s.handleCapabilities))
	r.With(workspace.Require(rbac.PermSocialAccountsRead)).Get("/social-accounts", httpx.Handle(s.handleList))
	r.With(workspace.Require(rbac.PermSocialAccountsManage)).Post("/social-accounts/mock", httpx.Handle(s.handleCreateMock))
	r.With(workspace.Require(rbac.PermSocialAccountsManage), workspace.RequireSession).Get("/social-accounts/connect/{provider}/start", httpx.Handle(s.handleConnectStart))
	r.With(workspace.Require(rbac.PermSocialAccountsManage), workspace.RequireSession).Post("/social-accounts/connect/{provider}/finish", httpx.Handle(s.handleConnectFinish))
	r.With(workspace.Require(rbac.PermSocialAccountsManage), workspace.RequireSession).Post("/social-accounts/connect/{provider}", httpx.Handle(s.handleConnectManual))
	r.With(workspace.Require(rbac.PermSocialAccountsManage), workspace.RequireSession).Post("/social-accounts/connect/{provider}/start", httpx.Handle(s.handleInstanceStart))
	r.With(workspace.Require(rbac.PermSocialAccountsRead)).Get("/social-accounts/{accountID}/pinterest-boards", httpx.Handle(s.handlePinterestBoards))
	r.With(workspace.Require(rbac.PermSocialAccountsRead)).Get("/social-accounts/{accountID}/tiktok-creator", httpx.Handle(s.handleTikTokCreator))
	r.With(workspace.Require(rbac.PermSocialAccountsRead)).Get("/social-accounts/{accountID}", httpx.Handle(s.handleGet))
	r.With(workspace.Require(rbac.PermSocialAccountsManage)).Patch("/social-accounts/{accountID}", httpx.Handle(s.handleUpdate))
	r.With(workspace.Require(rbac.PermSocialAccountsManage)).Delete("/social-accounts/{accountID}", httpx.Handle(s.handleDelete))
	r.With(workspace.Require(rbac.PermSocialAccountsManage)).Post("/social-accounts/{accountID}/validate", httpx.Handle(s.handleValidate))
}

// CallbackRoutes mounts GET /social-accounts/callback/{provider} (NOT workspace-scoped; mount under /api/v1 behind
// authentication + RequireUser).
func (s *Service) CallbackRoutes(r chi.Router) {
	r.Get("/social-accounts/callback/{provider}", httpx.Handle(s.handleCallback))
}

// AccountDTO is the API view of a social account (never contains secrets).
type AccountDTO struct {
	ID                uuid.UUID `json:"id"`
	BrandID           uuid.UUID `json:"brand_id"`
	Provider          string    `json:"provider"`
	ExternalAccountID string    `json:"external_account_id"`
	// NetworkAccountID is the id at the network itself, where external_account_id belongs to a relay such as Buffer.
	NetworkAccountID *string `json:"network_account_id"`
	InstanceURL      *string `json:"instance_url"`
	DisplayName      string  `json:"display_name"`
	Username         *string `json:"username"`
	AvatarURL        *string `json:"avatar_url"`
	AccountType      *string `json:"account_type"`
	// DailyCheck is false for platforms whose account check costs money.
	DailyCheck      bool            `json:"daily_check"`
	Status          string          `json:"status"`
	PublishMode     string          `json:"publish_mode"`
	CapabilityFlags json.RawMessage `json:"capability_flags"`
	// App is the platform app the tokens belong to; null for platforms that need none.
	App               *AccountApp     `json:"app"`
	Timezone          *string         `json:"timezone"`
	RateLimitedUntil  *time.Time      `json:"rate_limited_until"`
	LastValidatedAt   *time.Time      `json:"last_validated_at"`
	LastErrorCode     *string         `json:"last_error_code"`
	ProviderAvailable bool            `json:"provider_available"`
	Credential        *CredentialInfo `json:"credential,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

// CredentialInfo is the non-secret part of a credential.
type CredentialInfo struct {
	AuthType         string     `json:"auth_type"`
	Scopes           []string   `json:"scopes"`
	ExpiresAt        *time.Time `json:"expires_at"`
	RefreshExpiresAt *time.Time `json:"refresh_expires_at"`
	LastRefreshedAt  *time.Time `json:"last_refreshed_at"`
	RefreshFailures  int32      `json:"refresh_failures"`
}

func (s *Service) toDTO(a store.SocialAccount) AccountDTO {
	_, avail := s.provider(a.Provider)
	return AccountDTO{ID: a.ID, BrandID: a.BrandID, Provider: a.Provider, ExternalAccountID: a.ExternalAccountID, NetworkAccountID: a.NetworkAccountID, InstanceURL: a.InstanceUrl, DisplayName: a.DisplayName,
		Username: a.Username, AvatarURL: a.AvatarUrl, AccountType: a.AccountType, Status: a.Status, PublishMode: a.PublishMode, CapabilityFlags: a.CapabilityFlags,
		Timezone: a.Timezone, RateLimitedUntil: a.RateLimitedUntil, LastValidatedAt: a.LastValidatedAt, LastErrorCode: a.LastErrorCode, ProviderAvailable: avail,
		CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt, DailyCheck: !slices.Contains(social.HealthCheckCosts, a.Provider)}
}

// AccountApp says whose keys an account was connected with. Retired: it keeps working and moves to the current app
// when it is connected again.
type AccountApp struct {
	Source  string `json:"source"` // workspace, installation or environment
	Retired bool   `json:"retired"`
}

// withApps fills in the app of each account.
func (s *Service) withApps(ctx context.Context, q *store.Queries, out []AccountDTO) error {
	ids := make([]uuid.UUID, 0, len(out))
	for _, a := range out {
		ids = append(ids, a.ID)
	}
	rows, err := q.ListAccountApps(ctx, ids)
	if err != nil {
		return err
	}
	for _, x := range rows {
		i := slices.IndexFunc(out, func(a AccountDTO) bool { return a.ID == x.SocialAccountID })
		if _, needsApp := platformapps.FamilyOf(out[i].Provider); !needsApp {
			continue
		}
		switch {
		case x.AppID == nil:
			out[i].App = &AccountApp{Source: platformapps.SourceEnvironment}
		case x.AppWorkspaceID == nil:
			out[i].App = &AccountApp{Source: platformapps.SourceInstallation, Retired: x.Retired}
			out[i].ProviderAvailable = x.Usable
		default:
			out[i].App = &AccountApp{Source: platformapps.SourceWorkspace, Retired: x.Retired}
			out[i].ProviderAvailable = x.Usable
		}
	}
	return nil
}

// withApp is withApps for one account.
func (s *Service) withApp(ctx context.Context, q *store.Queries, a store.SocialAccount) (AccountDTO, error) {
	out := []AccountDTO{s.toDTO(a)}
	err := s.withApps(ctx, q, out)
	return out[0], err
}

var errAccountNotFound = httpx.NotFound("social account not found")

func (s *Service) loadAccount(r *http.Request, q *store.Queries) (store.SocialAccount, error) {
	a := identity.AccessFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "accountID"))
	if err != nil {
		return store.SocialAccount{}, errAccountNotFound
	}
	acct, err := q.GetSocialAccount(r.Context(), store.GetSocialAccountParams{WorkspaceID: a.WorkspaceID, ID: id})
	if db.IsNotFound(err) || (err == nil && !a.CanAccessBrand(acct.BrandID)) {
		return store.SocialAccount{}, errAccountNotFound
	}
	return acct, err
}

func loadBrand(r *http.Request, q *store.Queries, id uuid.UUID) (store.Brand, error) {
	a := identity.AccessFrom(r.Context())
	if !a.CanAccessBrand(id) {
		return store.Brand{}, httpx.NotFound("brand not found")
	}
	b, err := q.GetBrand(r.Context(), store.GetBrandParams{WorkspaceID: a.WorkspaceID, ID: id})
	if db.IsNotFound(err) {
		return b, httpx.NotFound("brand not found")
	}
	return b, err
}

// loadActiveBrand is loadBrand for a new connection: an archived brand takes none.
func loadActiveBrand(r *http.Request, q *store.Queries, id uuid.UUID) (store.Brand, error) {
	b, err := loadBrand(r, q, id)
	if err == nil && b.Status != "active" {
		return b, apiError(http.StatusConflict, "brand_inactive", nil)
	}
	return b, err
}

func userPtr(r *http.Request) *uuid.UUID {
	if p := identity.PrincipalFrom(r.Context()); p != nil && p.UserID != uuid.Nil {
		id := p.UserID
		return &id
	}
	return nil
}

func (s *Service) handleCapabilities(w http.ResponseWriter, r *http.Request) error {
	m, err := social.Load()
	if err != nil {
		return err
	}
	registered := []string{}
	if s.Registry != nil {
		registered = s.Registry.Keys()
	}
	// Platforms whose app was entered in the web app count as registered too.
	for _, f := range platformapps.Families {
		for _, key := range f.Providers {
			if slices.Contains(registered, key) {
				continue
			}
			_, _, source, err := s.apps().Effective(r.Context(), s.q(), identity.AccessFrom(r.Context()).WorkspaceID, key)
			if err != nil {
				return err
			}
			if source != platformapps.SourceNone {
				registered = append(registered, key)
			}
		}
	}
	slices.Sort(registered)
	httpx.Data(w, http.StatusOK, map[string]any{"matrix": m, "registered_providers": registered})
	return nil
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	arg := store.ListSocialAccountsParams{WorkspaceID: a.WorkspaceID, BrandIds: a.BrandFilter()}
	if v := r.URL.Query().Get("brand_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return httpx.Validation{"brand_id": "invalid id"}.Err()
		}
		if !a.CanAccessBrand(id) {
			return httpx.NotFound("brand not found")
		}
		arg.BrandID = &id
	}
	rows, err := s.q().ListSocialAccounts(ctx, arg)
	if err != nil {
		return err
	}
	out := make([]AccountDTO, 0, len(rows))
	for _, x := range rows {
		out = append(out, s.toDTO(x))
	}
	if err := s.withApps(ctx, s.q(), out); err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) error {
	q := s.q()
	acct, err := s.loadAccount(r, q)
	if err != nil {
		return err
	}
	dto, err := s.withApp(r.Context(), q, acct)
	if err != nil {
		return err
	}
	if c, err := q.GetSocialCredential(r.Context(), acct.ID); err == nil {
		dto.Credential = &CredentialInfo{AuthType: c.AuthType, Scopes: c.Scopes, ExpiresAt: c.ExpiresAt, RefreshExpiresAt: c.RefreshExpiresAt,
			LastRefreshedAt: c.LastRefreshedAt, RefreshFailures: c.RefreshFailures}
	} else if !db.IsNotFound(err) {
		return err
	}
	httpx.Data(w, http.StatusOK, dto)
	return nil
}

var flagKeyRe = regexp.MustCompile(`^[a-z0-9_]{1,40}\.[a-z0-9_]{1,60}$`)

type updateRequest struct {
	DisplayName     *string          `json:"display_name"`
	PublishMode     *string          `json:"publish_mode"`
	ConfirmLive     bool             `json:"confirm_live"`
	Timezone        *string          `json:"timezone"`
	CapabilityFlags *map[string]bool `json:"capability_flags"`
}

func validTimezone(tz string) bool {
	if tz == "" || tz == "Local" || len(tz) > 64 {
		return false
	}
	_, err := time.LoadLocation(tz)
	return err == nil
}

// handleUpdate changes display name, time zone, capability flags and publish mode. Switching to "live" (real posts
// on the platform) needs social_accounts.manage, a signed-in person (not an API key) and confirm_live=true.
func (s *Service) handleUpdate(w http.ResponseWriter, r *http.Request) error {
	var req updateRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	var out store.SocialAccount
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		acct, err := s.loadAccount(r, q)
		if err != nil {
			return err
		}
		v := httpx.Validation{}
		name, mode, tz := acct.DisplayName, acct.PublishMode, acct.Timezone
		flags := map[string]bool{}
		_ = json.Unmarshal(acct.CapabilityFlags, &flags)
		if req.DisplayName != nil {
			name = strings.TrimSpace(*req.DisplayName)
			v.Check(name != "" && utf8.RuneCountInString(name) <= 200, "display_name", "must be 1-200 characters")
		}
		if req.Timezone != nil {
			if *req.Timezone == "" {
				tz = nil
			} else {
				v.Check(validTimezone(*req.Timezone), "timezone", "must be an IANA time zone")
				t := *req.Timezone
				tz = &t
			}
		}
		if req.CapabilityFlags != nil {
			for k := range *req.CapabilityFlags {
				v.Check(flagKeyRe.MatchString(k), "capability_flags", "keys look like provider.flag_name")
			}
			flags = *req.CapabilityFlags
		}
		if req.PublishMode != nil {
			mode = *req.PublishMode
			v.Check(mode == "validate_only" || mode == "live", "publish_mode", "must be validate_only or live")
		}
		if err := v.Err(); err != nil {
			return err
		}
		goingLive := mode == "live" && acct.PublishMode != "live"
		if goingLive {
			if !identity.PrincipalFrom(ctx).IsSessionUser() {
				return httpx.Forbidden("session_required", "only a signed-in person can switch an account to live publishing")
			}
			if !req.ConfirmLive {
				e := apiError(http.StatusUnprocessableEntity, "confirmation_required", nil)
				e.Details = map[string]string{"confirm_live": "required to switch publish_mode to live"}
				return e
			}
		}
		rawFlags, _ := json.Marshal(flags)
		out, err = q.UpdateSocialAccountSettings(ctx, store.UpdateSocialAccountSettingsParams{DisplayName: name, PublishMode: mode, Timezone: tz, CapabilityFlags: rawFlags,
			WorkspaceID: a.WorkspaceID, ID: acct.ID})
		if err != nil {
			return err
		}
		meta := map[string]any{"display_name": req.DisplayName != nil, "timezone": req.Timezone != nil, "capability_flags": req.CapabilityFlags != nil}
		action := "social_account.update"
		if mode != acct.PublishMode {
			action = "social_account.publish_mode"
			meta["from"], meta["to"] = acct.PublishMode, mode
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &acct.BrandID, Action: action, TargetType: "social_account",
			TargetID: acct.ID.String(), Metadata: meta})
	})
	if err != nil {
		return err
	}
	dto, err := s.withApp(ctx, s.q(), out)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, dto)
	return nil
}

// handleDelete disconnects (soft-deletes) an account and erases its credential. Accounts with scheduled or queued
// posts must have those cancelled first.
func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		acct, err := s.loadAccount(r, q)
		if err != nil {
			return err
		}
		n, err := q.CountActiveTargetsForAccount(ctx, acct.ID)
		if err != nil {
			return err
		}
		if n > 0 {
			e := apiError(http.StatusConflict, "account_in_use", nil)
			return e
		}
		if err := q.CloseHealthPauses(ctx, acct.ID); err != nil {
			return err
		}
		if err := q.DeleteSocialCredential(ctx, acct.ID); err != nil {
			return err
		}
		if _, err := q.SoftDeleteSocialAccount(ctx, store.SoftDeleteSocialAccountParams{WorkspaceID: a.WorkspaceID, ID: acct.ID}); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &acct.BrandID, Action: "social_account.disconnect",
			TargetType: "social_account", TargetID: acct.ID.String(), Metadata: map[string]any{"provider": acct.Provider, "display_name": acct.DisplayName}}); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

// ValidationResult is returned by POST /social-accounts/{id}/validate.
type ValidationResult struct {
	Valid   bool        `json:"valid"`
	Account AccountDTO  `json:"account"`
	Error   *ProblemDTO `json:"error,omitempty"`
}

// ProblemDTO is a classified provider error (no secrets).
type ProblemDTO struct {
	Kind    string `json:"kind"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// apiError is an API error whose text clients take from errors.codes in the web dictionary; message is English.
func apiError(status int, code string, params map[string]any) *httpx.Error {
	return &httpx.Error{Status: status, Code: code, Message: locales.English("errors.codes", code, params), Params: params}
}

// problemReason groups a platform failure into the reasons the connection messages distinguish.
func problemReason(kind social.ErrorKind) string {
	switch kind {
	case social.RateLimited:
		return "rate_limited"
	case social.Retryable, social.Unknown:
		return "temporary"
	}
	return "rejected"
}

func (s *Service) handleValidate(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	q := s.q()
	acct, err := s.loadAccount(r, q)
	if err != nil {
		return err
	}
	token, err := s.freshToken(ctx, acct.ID)
	if err != nil {
		return err
	}
	p := token.Provider
	if token.NoApp != nil || p == nil {
		e := apiError(http.StatusUnprocessableEntity, "provider_unavailable", nil)
		e.Details = map[string]string{"provider": acct.Provider}
		return e
	}
	flags := map[string]bool{}
	_ = json.Unmarshal(acct.CapabilityFlags, &flags)
	sa := social.Account{ID: acct.ID.String(), ExternalAccountID: acct.ExternalAccountID, Flags: flags}
	if acct.InstanceUrl != nil {
		sa.InstanceURL = *acct.InstanceUrl
	}
	if acct.Username != nil {
		sa.Username = *acct.Username
	}
	vctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	var info social.AccountInfo
	var verr error
	if token.Failure != nil {
		verr = token.Failure // the token could not be renewed: that is the validation result
	} else {
		info, verr = p.ValidateAccount(vctx, token.Credential, sa)
	}
	cancel()
	res := ValidationResult{Valid: verr == nil}
	now := s.now()
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if verr == nil {
			name := acct.DisplayName
			if name == "" {
				name = info.DisplayName
			}
			upd, err := q.UpdateSocialAccountProfile(ctx, store.UpdateSocialAccountProfileParams{DisplayName: name, Username: strPtr(info.Username, acct.Username),
				AvatarUrl: strPtr(info.AvatarURL, acct.AvatarUrl), AccountType: strPtr(info.AccountType, acct.AccountType), WorkspaceID: a.WorkspaceID, ID: acct.ID, NetworkAccountID: strPtr(info.NetworkAccountID, nil)})
			if err != nil {
				return err
			}
			// The health job resumes what this account held, by the posting rules.
			if res.Account, err = s.withApp(ctx, q, upd); err != nil {
				return err
			}
		} else {
			pe := social.AsError(verr)
			res.Error = &ProblemDTO{Kind: string(pe.Kind), Code: pe.Code, Message: pe.Message}
			status := "error"
			var until *time.Time
			switch pe.Kind {
			case social.AuthExpired:
				status = "needs_reconnect"
			case social.RateLimited:
				status = "rate_limited"
				if pe.RetryAfter > 0 {
					t := now.Add(pe.RetryAfter)
					until = &t
				}
			case social.Retryable, social.Unknown:
				status = acct.Status // transient: do not flag the account
			}
			code := pe.Code
			if err := q.UpdateSocialAccountStatus(ctx, store.UpdateSocialAccountStatusParams{Status: status, LastErrorCode: &code, RateLimitedUntil: until,
				LastValidatedAt: &now, ID: acct.ID}); err != nil {
				return err
			}
			if status == "needs_reconnect" {
				if err := publishing.MarkNeedsReconnect(ctx, q, acct.ID, code); err != nil {
					return err
				}
			}
			if status == "needs_reconnect" && acct.Status != "needs_reconnect" && s.Notifier != nil {
				if _, err := s.Notifier.AccountDisconnected(ctx, q, a.WorkspaceID, acct.BrandID, acct.ID, acct.DisplayName, string(pe.Kind)); err != nil {
					return err
				}
			}
			upd, err := q.GetSocialAccount(ctx, store.GetSocialAccountParams{WorkspaceID: a.WorkspaceID, ID: acct.ID})
			if err != nil {
				return err
			}
			if res.Account, err = s.withApp(ctx, q, upd); err != nil {
				return err
			}
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &acct.BrandID, Action: "social_account.validate",
			TargetType: "social_account", TargetID: acct.ID.String(), Metadata: map[string]any{"valid": res.Valid}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, res)
	return nil
}

func strPtr(v string, fallback *string) *string {
	if v == "" {
		return fallback
	}
	return &v
}

type mockRequest struct {
	BrandID           uuid.UUID `json:"brand_id"`
	DisplayName       string    `json:"display_name"`
	ExternalAccountID string    `json:"external_account_id"`
	PublishMode       string    `json:"publish_mode"`
}

var externalIDRe = regexp.MustCompile(`^[A-Za-z0-9._:@-]{1,100}$`)

// handleCreateMock creates a simulated account (development/testing only: requires the mock provider in the
// registry, which social.NewRegistry refuses in production).
func (s *Service) handleCreateMock(w http.ResponseWriter, r *http.Request) error {
	if _, ok := s.provider(social.Mock); !ok {
		return httpx.Forbidden("mock_disabled", "the mock provider is not enabled in this environment")
	}
	var req mockRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	v := httpx.Validation{}
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	v.Check(req.DisplayName != "" && utf8.RuneCountInString(req.DisplayName) <= 200, "display_name", "must be 1-200 characters")
	if req.ExternalAccountID == "" {
		req.ExternalAccountID = "mock-" + uuid.NewString()[:8]
	}
	v.Check(externalIDRe.MatchString(req.ExternalAccountID), "external_account_id", "1-100 characters of A-Z a-z 0-9 . _ : @ -")
	if req.PublishMode == "" {
		req.PublishMode = "validate_only"
	}
	v.Check(req.PublishMode == "validate_only" || req.PublishMode == "live", "publish_mode", "must be validate_only or live")
	if err := v.Err(); err != nil {
		return err
	}
	var out store.SocialAccount
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		b, err := loadActiveBrand(r, q, req.BrandID)
		if err != nil {
			return err
		}
		if err := s.Plans.Check(ctx, q, a.WorkspaceID, plans.SocialAccounts, 1); err != nil {
			return err
		}
		typ := "mock"
		out, err = q.CreateSocialAccount(ctx, store.CreateSocialAccountParams{WorkspaceID: a.WorkspaceID, BrandID: b.ID, Provider: social.Mock,
			ExternalAccountID: req.ExternalAccountID, DisplayName: req.DisplayName, AccountType: &typ, PublishMode: req.PublishMode, CapabilityFlags: []byte("{}"),
			ConnectedBy: userPtr(r)})
		if db.IsUniqueViolation(err, "") {
			return httpx.Validation{"external_account_id": "already connected in this workspace"}.Err()
		}
		if err != nil {
			return err
		}
		if err := SaveCredential(ctx, q, s.Keys, a.WorkspaceID, out.ID, AuthMock, social.Credential{AccessToken: "mock-" + randToken(16)}); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &b.ID, Action: "social_account.connect", TargetType: "social_account",
			TargetID: out.ID.String(), Metadata: map[string]any{"provider": social.Mock, "display_name": req.DisplayName}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusCreated, s.toDTO(out))
	return nil
}

func randToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
