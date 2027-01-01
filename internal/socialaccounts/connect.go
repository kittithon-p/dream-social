package socialaccounts

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/posts/compose"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/buffer"
	"github.com/kittithon-p/dream-social/internal/social/mastodon"
	"github.com/kittithon-p/dream-social/internal/social/pinterest"
	"github.com/kittithon-p/dream-social/internal/social/tiktok"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Platforms without a plain OAuth flow:
//
//	Buffer    POST …/social-accounts/connect/buffer_ig {brand_id, api_key} answers like the OAuth callback: the channels
//	          the key reaches, to choose from at …/finish.
//	LINE      POST …/social-accounts/connect/line_oa   {brand_id, channel_id, channel_secret}
//	Bluesky   POST …/social-accounts/connect/bluesky   {brand_id, server?, handle, app_password}
//	Mastodon  POST …/social-accounts/connect/mastodon/start {brand_id, instance} registers Dream Social on that server
//	          and keeps the app credentials in the encrypted state cookie; callback and finish are the OAuth ones.
//
// The secrets are only passed to the adapter: they are never logged, audited or returned.

type channelConnector interface {
	Connect(ctx context.Context, channelID, channelSecret string) (social.Credential, social.AccountInfo, error)
}

type appPasswordConnector interface {
	Connect(ctx context.Context, server, identifier, appPassword string) (social.Credential, social.AccountInfo, error)
}

// apiKeyConnector reads what a key typed by a person can publish to: several accounts, chosen at the finish step.
type apiKeyConnector interface {
	Connect(ctx context.Context, apiKey string) (social.Credential, []social.AccountInfo, error)
}

type instanceConnector interface {
	RegisterApp(ctx context.Context, instance, redirectURI string) (mastodon.App, error)
	AuthorizeURLFor(app mastodon.App, state, codeVerifier, redirectURI string) (string, error)
	ExchangeFor(ctx context.Context, app mastodon.App, code, codeVerifier, redirectURI string) (social.Credential, social.AccountInfo, error)
}

type boardLister interface {
	Boards(ctx context.Context, cred social.Credential) ([]pinterest.Board, error)
}

type creatorInfo interface {
	Creator(ctx context.Context, cred social.Credential) (tiktok.Creator, error)
}

// instanceApp is the per-server OAuth client carried in the encrypted state.
type instanceApp struct {
	Instance     string `json:"i"`
	ClientID     string `json:"c"`
	ClientSecret string `json:"s"`
	Scopes       string `json:"o"`
}

var ruleConnect = ratelimit.Rule{Name: "social_connect", Max: 20, Window: 15 * time.Minute}

func (s *Service) limitConnect(ctx context.Context) error {
	if s.Limiter == nil {
		return nil
	}
	res, err := s.Limiter.Allow(ctx, ruleConnect, identity.PrincipalFrom(ctx).UserID.String())
	if err != nil || res.Allowed {
		return nil //nolint:nilerr // fail open like sign-in: an unavailable Redis must not block everyone
	}
	e := httpx.TooManyRequests("too many connection attempts, try again later")
	e.RetryAfter = int(math.Ceil(res.RetryAfter.Seconds()))
	return e
}

// connectError reports a failed connection without echoing anything the platform said.
func connectError(err error) error {
	pe := social.AsError(err)
	reason := problemReason(pe.Kind)
	switch {
	case pe.Code == "instance_url_invalid" || pe.Code == "blocked_address":
		reason = "address"
	case pe.Kind == social.AuthExpired:
		reason = "credentials"
	}
	e := apiError(http.StatusUnprocessableEntity, "connect_failed", map[string]any{"reason": reason})
	e.Details = map[string]string{"code": pe.Code}
	return e
}

func (s *Service) adapter(key string) (social.Provider, error) {
	p, ok := s.provider(key)
	if !ok {
		e := httpx.NotFound("provider not available")
		e.Code = "provider_unavailable"
		return nil, e
	}
	return p, nil
}

type manualConnectRequest struct {
	BrandID uuid.UUID `json:"brand_id"`
	// LINE
	ChannelID     string `json:"channel_id"`
	ChannelSecret string `json:"channel_secret"`
	// Bluesky
	Server      string `json:"server"`
	Handle      string `json:"handle"`
	AppPassword string `json:"app_password"`
	// Buffer
	APIKey string `json:"api_key"`
}

func (s *Service) handleConnectManual(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	key := chi.URLParam(r, "provider")
	p, err := s.adapter(key)
	if err != nil {
		return err
	}
	var req manualConnectRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	if c, ok := p.(apiKeyConnector); ok {
		return s.connectWithKey(w, r, key, c, req)
	}
	var connect func(context.Context) (social.Credential, social.AccountInfo, error)
	v := httpx.Validation{}
	v.Check(req.BrandID != uuid.Nil, "brand_id", "required")
	required := func(field, value string, max int) string {
		value = strings.TrimSpace(value)
		v.Check(value != "" && len(value) <= max, field, "required")
		return value
	}
	switch key {
	case social.LineOA:
		c, ok := p.(channelConnector)
		id, secret := required("channel_id", req.ChannelID, 64), required("channel_secret", req.ChannelSecret, 256)
		if ok {
			connect = func(ctx context.Context) (social.Credential, social.AccountInfo, error) {
				return c.Connect(ctx, id, secret)
			}
		}
	case social.Bluesky:
		c, ok := p.(appPasswordConnector)
		handle, password := required("handle", req.Handle, 253), required("app_password", req.AppPassword, 128)
		server := strings.TrimSpace(req.Server)
		v.Check(len(server) <= 253, "server", "too long")
		if ok {
			connect = func(ctx context.Context) (social.Credential, social.AccountInfo, error) {
				return c.Connect(ctx, server, handle, password)
			}
		}
	}
	if connect == nil {
		return apiError(http.StatusUnprocessableEntity, "manual_connect_not_supported", nil)
	}
	if err := v.Err(); err != nil {
		return err
	}
	if _, err := loadActiveBrand(r, s.q(), req.BrandID); err != nil {
		return err
	}
	if err := s.limitConnect(ctx); err != nil {
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	cred, info, err := connect(cctx)
	cancel()
	if err != nil {
		return connectError(err)
	}
	var out AccountDTO
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		b, err := loadActiveBrand(r, q, req.BrandID)
		if err != nil {
			return err
		}
		acct, reconnect, err := s.upsertAccount(ctx, q, a.WorkspaceID, b.ID, key, info, userPtr(r))
		if err != nil {
			return err
		}
		if err := SaveCredential(ctx, q, s.Keys, a.WorkspaceID, acct.ID, authTypeFor(key), cred); err != nil {
			return err
		}
		action := "social_account.connect"
		if reconnect {
			action = "social_account.reconnect"
		}
		out = s.toDTO(acct)
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &b.ID, Action: action, TargetType: "social_account",
			TargetID: acct.ID.String(), Metadata: map[string]any{"provider": key, "display_name": acct.DisplayName}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusCreated, out)
	return nil
}

// connectWithKey reads the accounts of a typed key and hands them to the finish step, which takes the brand and the
// choice. The key travels there only inside the sealed connection token.
func (s *Service) connectWithKey(w http.ResponseWriter, r *http.Request, key string, c apiKeyConnector, req manualConnectRequest) error {
	ctx, a, p := r.Context(), identity.AccessFrom(r.Context()), identity.PrincipalFrom(r.Context())
	apiKey := strings.TrimSpace(req.APIKey)
	v := httpx.Validation{}
	v.Check(req.BrandID != uuid.Nil, "brand_id", "required")
	v.Check(apiKey != "" && len(apiKey) <= 512, "api_key", "required")
	if err := v.Err(); err != nil {
		return err
	}
	if _, err := loadActiveBrand(r, s.q(), req.BrandID); err != nil {
		return err
	}
	if err := s.limitConnect(ctx); err != nil {
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	cred, accounts, err := c.Connect(cctx, apiKey)
	cancel()
	if err != nil {
		// The reason only, never the key.
		slog.WarnContext(ctx, "connecting an account failed", "provider", key, "reason", social.AsError(err).Code)
		var lacking interface{ MissingScopes() []string }
		if errors.As(err, &lacking) {
			return apiError(http.StatusUnprocessableEntity, buffer.CodeKeyScope, map[string]any{"permissions": strings.Join(lacking.MissingScopes(), ", ")})
		}
		return connectError(err)
	}
	if len(accounts) == 0 {
		slog.WarnContext(ctx, "connecting an account failed", "provider", key, "reason", "no_accounts_found")
		return apiError(http.StatusUnprocessableEntity, "no_accounts_found", nil)
	}
	return s.offer(w, r, pendingConnection{Provider: key, WorkspaceID: a.WorkspaceID, BrandID: req.BrandID, UserID: p.UserID,
		Credential: fromCredential(cred), Accounts: accounts})
}

type instanceStartRequest struct {
	BrandID  uuid.UUID `json:"brand_id"`
	Instance string    `json:"instance"`
}

func (s *Service) handleInstanceStart(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	key := chi.URLParam(r, "provider")
	p, err := s.adapter(key)
	if err != nil {
		return err
	}
	conn, ok := p.(instanceConnector)
	if !ok {
		return apiError(http.StatusUnprocessableEntity, "instance_connect_not_supported", nil)
	}
	var req instanceStartRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	v := httpx.Validation{}
	v.Check(req.BrandID != uuid.Nil, "brand_id", "required")
	req.Instance = strings.TrimSpace(req.Instance)
	v.Check(req.Instance != "" && len(req.Instance) <= 253, "instance", "required")
	if err := v.Err(); err != nil {
		return err
	}
	if _, err := loadActiveBrand(r, s.q(), req.BrandID); err != nil {
		return err
	}
	if err := s.limitConnect(ctx); err != nil {
		return err
	}
	rctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	app, err := conn.RegisterApp(rctx, req.Instance, s.redirectURI(key))
	cancel()
	if err != nil {
		return connectError(err)
	}
	st := s.newState(r, key, req.BrandID)
	st.App = &instanceApp{Instance: app.Instance, ClientID: app.ClientID, ClientSecret: app.ClientSecret, Scopes: app.Scopes}
	authorizeURL, err := conn.AuthorizeURLFor(app, st.State, st.Verifier, s.redirectURI(key))
	if err != nil {
		return connectError(err)
	}
	if err := s.setStateCookie(w, st); err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, map[string]any{"authorize_url": authorizeURL, "redirect_uri": s.redirectURI(key), "expires_at": time.Unix(st.Exp, 0).UTC()})
	return nil
}

// freshToken returns the account's credential, renewing an expired token through the one shared refresher first.
func (s *Service) freshToken(ctx context.Context, accountID uuid.UUID) (publishing.FreshToken, error) {
	return publishing.NewTokenRefresher(s.Pool, publishing.KeyringCredentials{Keys: s.Keys}, s.apps(), 0).Fresh(ctx, accountID, 5*time.Minute, nil)
}

// askPlatform calls ask with an account's adapter and a valid credential. What the platform refuses is answered with the
// error code failed and the kind of the problem, never with the platform's own words.
func askPlatform[T, A any](s *Service, r *http.Request, acct store.SocialAccount, failed string, ask func(context.Context, A, social.Credential) (T, error)) (out T, err error) {
	res, err := s.freshToken(r.Context(), acct.ID)
	if err != nil {
		return out, err
	}
	adapter, ok := res.Provider.(A)
	if res.NoApp != nil || !ok {
		return out, apiError(http.StatusUnprocessableEntity, "provider_unavailable", nil)
	}
	if res.Missing {
		return out, apiError(http.StatusUnprocessableEntity, "credential_missing", nil)
	}
	problem := res.Failure
	if problem == nil {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		if out, err = ask(ctx, adapter, res.Credential); err == nil {
			return out, nil
		}
		problem = social.AsError(err)
	}
	reason := problemReason(problem.Kind)
	if problem.Kind == social.AuthExpired {
		// Nothing was typed here: only a new connection helps.
		reason = "reconnect"
	}
	e := apiError(http.StatusUnprocessableEntity, failed, map[string]any{"reason": reason})
	e.Details = map[string]string{"code": problem.Code, "kind": string(problem.Kind)}
	return out, e
}

// handlePinterestBoards lists the boards a Pinterest account can pin to.
func (s *Service) handlePinterestBoards(w http.ResponseWriter, r *http.Request) error {
	acct, err := s.loadAccount(r, s.q())
	if err != nil {
		return err
	}
	if acct.Provider != social.Pinterest {
		return apiError(http.StatusUnprocessableEntity, "not_pinterest", nil)
	}
	boards, err := askPlatform(s, r, acct, "boards_unavailable", func(ctx context.Context, p boardLister, cred social.Credential) ([]pinterest.Board, error) {
		return p.Boards(ctx, cred)
	})
	if err != nil {
		return err
	}
	if boards == nil {
		boards = []pinterest.Board{}
	}
	httpx.Data(w, http.StatusOK, boards)
	return nil
}

// TikTokCreator is what the page offers before a post to a TikTok account.
type TikTokCreator struct {
	Nickname string `json:"nickname"`
	Username string `json:"username"`
	// Reviewed is false until TikTok has audited the app: every post is then visible to the account's owner only.
	Reviewed        bool     `json:"reviewed"`
	PrivacyLevels   []string `json:"privacy_levels"`
	CommentDisabled bool     `json:"comment_disabled"`
	DuetDisabled    bool     `json:"duet_disabled"`
	StitchDisabled  bool     `json:"stitch_disabled"`
	MaxVideoSeconds int      `json:"max_video_seconds"`
}

// handleTikTokCreator tells who can be allowed to see a post of a TikTok account and what else can be switched on.
func (s *Service) handleTikTokCreator(w http.ResponseWriter, r *http.Request) error {
	acct, err := s.loadAccount(r, s.q())
	if err != nil {
		return err
	}
	if acct.Provider != social.TikTok {
		return apiError(http.StatusUnprocessableEntity, "not_tiktok", nil)
	}
	cr, err := askPlatform(s, r, acct, "creator_unavailable", func(ctx context.Context, p creatorInfo, cred social.Credential) (tiktok.Creator, error) {
		return p.Creator(ctx, cred)
	})
	if err != nil {
		return err
	}
	out := TikTokCreator{Nickname: cr.Nickname, Username: cr.Username, Reviewed: compose.AccountFlags(acct)[tiktok.FlagAudited], PrivacyLevels: cr.PrivacyLevelOptions,
		CommentDisabled: cr.CommentDisabled, DuetDisabled: cr.DuetDisabled, StitchDisabled: cr.StitchDisabled, MaxVideoSeconds: cr.MaxVideoSeconds}
	if out.PrivacyLevels == nil {
		out.PrivacyLevels = []string{}
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}
