package socialaccounts

import (
	"context"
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
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/mastodon"
	"github.com/kittithon-p/dream-social/internal/social/pinterest"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Platforms without a plain OAuth flow:
//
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

type instanceConnector interface {
	RegisterApp(ctx context.Context, instance, redirectURI string) (mastodon.App, error)
	AuthorizeURLFor(app mastodon.App, state, codeVerifier, redirectURI string) (string, error)
	ExchangeFor(ctx context.Context, app mastodon.App, code, codeVerifier, redirectURI string) (social.Credential, social.AccountInfo, error)
}

type boardLister interface {
	Boards(ctx context.Context, cred social.Credential) ([]pinterest.Board, error)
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
	msg := reasonTH(pe.Kind)
	switch {
	case pe.Code == "instance_url_invalid" || pe.Code == "blocked_address":
		msg = "ที่อยู่เซิร์ฟเวอร์ไม่ถูกต้อง ต้องเป็นเว็บสาธารณะแบบ https เช่น https://mastodon.social"
	case pe.Kind == social.AuthExpired:
		msg = "ข้อมูลเข้าสู่ระบบไม่ถูกต้อง กรุณาตรวจสอบแล้วลองใหม่"
	case pe.Kind == social.Permanent:
		msg = "แพลตฟอร์มปฏิเสธการเชื่อมต่อ กรุณาตรวจสอบข้อมูลที่กรอก"
	}
	e := httpx.Unprocessable("connect_failed", msg)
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
		return httpx.Unprocessable("manual_connect_not_supported", "แพลตฟอร์มนี้ไม่ได้เชื่อมต่อด้วยการกรอกข้อมูล")
	}
	if err := v.Err(); err != nil {
		return err
	}
	if _, err := loadBrand(r, s.q(), req.BrandID); err != nil {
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
		b, err := loadBrand(r, q, req.BrandID)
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
		return httpx.Unprocessable("instance_connect_not_supported", "แพลตฟอร์มนี้ไม่ต้องระบุเซิร์ฟเวอร์")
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
	if _, err := loadBrand(r, s.q(), req.BrandID); err != nil {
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
func (s *Service) freshToken(ctx context.Context, p social.Provider, accountID uuid.UUID) (publishing.FreshToken, error) {
	return publishing.NewTokenRefresher(s.Pool, publishing.KeyringCredentials{Keys: s.Keys}, 0).Fresh(ctx, p, accountID, 5*time.Minute, nil)
}

// handlePinterestBoards lists the boards a Pinterest account can pin to.
func (s *Service) handlePinterestBoards(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	q := s.q()
	acct, err := s.loadAccount(r, q)
	if err != nil {
		return err
	}
	if acct.Provider != social.Pinterest {
		return httpx.Unprocessable("not_pinterest", "บัญชีนี้ไม่ใช่ Pinterest")
	}
	p, err := s.adapter(acct.Provider)
	if err != nil {
		return err
	}
	lister, ok := p.(boardLister)
	if !ok {
		return httpx.Unprocessable("provider_unavailable", "ยังไม่ได้เปิดใช้งานการเชื่อมต่อกับแพลตฟอร์มนี้ในระบบ")
	}
	res, err := s.freshToken(ctx, p, acct.ID)
	if err != nil {
		return err
	}
	if res.Missing {
		return httpx.Unprocessable("credential_missing", "ไม่พบข้อมูลการเชื่อมต่อบัญชี กรุณาเชื่อมต่อบัญชีใหม่")
	}
	unavailable := func(pe *social.Error) error {
		e := httpx.Unprocessable("boards_unavailable", reasonTH(pe.Kind))
		e.Details = map[string]string{"code": pe.Code, "kind": string(pe.Kind)}
		return e
	}
	if res.Failure != nil {
		return unavailable(res.Failure)
	}
	bctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	boards, err := lister.Boards(bctx, res.Credential)
	cancel()
	if err != nil {
		return unavailable(social.AsError(err))
	}
	if boards == nil {
		boards = []pinterest.Board{}
	}
	httpx.Data(w, http.StatusOK, boards)
	return nil
}
