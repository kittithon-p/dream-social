// Package lineoa broadcasts messages from a LINE Official Account through the Messaging API
// (docs/research/line-gbp-bluesky-mastodon.md §1 and §5.1). There is no user OAuth: the owner enters the channel id and
// secret, and stateless tokens (15 minutes) are issued from them. Every broadcast carries an X-Line-Retry-Key, so the
// same request can be repeated for 24 hours without sending twice. Broadcasts cannot be listed, edited or deleted.
package lineoa

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
)

// Config holds no app keys: LINE credentials are per account.
type Config = adapterkit.Config

// Credential.Extra keys of a LINE channel.
const (
	ExtraChannelID     = "channel_id"
	ExtraChannelSecret = "channel_secret"
)

const (
	apiHost = "https://api.line.me"
	// retryWindow is a margin below the documented 24 hours a retry key is remembered.
	retryWindow = 23 * time.Hour
	maxPreview  = 1 << 20
)

// Provider is the LINE Official Account adapter.
type Provider struct {
	cfg    Config
	client *http.Client
}

var _ social.Refresher = (*Provider)(nil)

// New builds the adapter.
func New(cfg Config, client *http.Client) *Provider {
	if client == nil {
		client = social.NewHTTPClient(60 * time.Second)
	}
	return &Provider{cfg: cfg, client: client}
}

// Key implements social.Provider.
func (*Provider) Key() string { return social.LineOA }

func (p *Provider) api(path string) string { return p.cfg.Host(apiHost) + path }

func mapError(res social.Response) *social.Error {
	e := adapterkit.DefaultError(res)
	if res.Status == http.StatusTooManyRequests && strings.Contains(strings.ToLower(e.Message), "monthly limit") {
		e.Kind, e.Code, e.RetryAfter = social.Permanent, "monthly_quota_exceeded", 0
	}
	return e
}

func (p *Provider) http(token string) adapterkit.HTTP {
	return adapterkit.HTTP{Client: p.client, Map: mapError, Secrets: []string{token}, Header: adapterkit.Bearer(token)}
}

// issue creates a stateless channel access token.
func (p *Provider) issue(ctx context.Context, channelID, channelSecret string) (social.Credential, error) {
	t, err := adapterkit.PostToken(ctx, p.client, p.api("/oauth2/v3/token"),
		url.Values{"grant_type": {"client_credentials"}, "client_id": {channelID}, "client_secret": {channelSecret}}, nil, channelSecret)
	if err != nil {
		if e := social.AsError(err); e.HTTPStatus == http.StatusBadRequest {
			e.Kind, e.Code = social.AuthExpired, "invalid_channel_credentials"
		}
		return social.Credential{}, err
	}
	c := t.Credential(p.cfg.Clock())
	c.Extra = map[string]string{ExtraChannelID: channelID, ExtraChannelSecret: channelSecret}
	return c, nil
}

// Connect verifies channel credentials entered by the user and returns the account to store.
func (p *Provider) Connect(ctx context.Context, channelID, channelSecret string) (social.Credential, social.AccountInfo, error) {
	if channelID == "" || channelSecret == "" {
		return social.Credential{}, social.AccountInfo{}, adapterkit.Permanent("channel_credentials_required", "enter the channel id and channel secret", nil)
	}
	cred, err := p.issue(ctx, channelID, channelSecret)
	if err != nil {
		return social.Credential{}, social.AccountInfo{}, err
	}
	info, err := p.bot(ctx, cred.AccessToken)
	if err != nil {
		return social.Credential{}, social.AccountInfo{}, err
	}
	c := cred
	info.Credential = &c
	return cred, info, nil
}

// Refresh implements social.Refresher by issuing a new token from the channel credentials.
func (p *Provider) Refresh(ctx context.Context, cred social.Credential) (social.Credential, error) {
	next, err := p.issue(ctx, cred.Extra[ExtraChannelID], cred.Extra[ExtraChannelSecret])
	if err != nil {
		return social.Credential{}, err
	}
	out := cred
	out.AccessToken, out.ExpiresAt = next.AccessToken, next.ExpiresAt
	return out, nil
}

// token returns a usable access token, issuing one when the stored one is about to expire.
func (p *Provider) token(ctx context.Context, cred social.Credential) (string, error) {
	if cred.AccessToken != "" && !cred.NeedsRefresh(p.cfg.Clock(), time.Minute) {
		return cred.AccessToken, nil
	}
	next, err := p.Refresh(ctx, cred)
	if err != nil {
		return "", err
	}
	return next.AccessToken, nil
}

func (p *Provider) bot(ctx context.Context, token string) (social.AccountInfo, error) {
	var out struct {
		UserID      string `json:"userId"`
		BasicID     string `json:"basicId"`
		DisplayName string `json:"displayName"`
		PictureURL  string `json:"pictureUrl"`
	}
	if _, err := p.http(token).Get(ctx, p.api("/v2/bot/info"), nil, &out, nil); err != nil {
		return social.AccountInfo{}, err
	}
	return social.AccountInfo{ExternalAccountID: out.UserID, Username: out.BasicID, DisplayName: out.DisplayName, AvatarURL: out.PictureURL, AccountType: "official_account"}, nil
}

// ValidateAccount implements social.Provider (GET /v2/bot/info).
func (p *Provider) ValidateAccount(ctx context.Context, cred social.Credential, _ social.Account) (social.AccountInfo, error) {
	token, err := p.token(ctx, cred)
	if err != nil {
		return social.AccountInfo{}, err
	}
	return p.bot(ctx, token)
}

// messages builds the (at most five) message objects: the text first, then the media.
func messages(req social.PublishRequest) ([]any, error) {
	text := req.Caption
	if req.LinkURL != "" && !strings.Contains(text, req.LinkURL) {
		text = strings.TrimSpace(text + "\n" + req.LinkURL)
	}
	var out []any
	if text != "" {
		if len(utf16.Encode([]rune(text))) > 5000 {
			return nil, adapterkit.Permanent("text_too_long", "a LINE text message allows 5000 characters", nil)
		}
		out = append(out, map[string]any{"type": "text", "text": text})
	}
	for _, m := range req.Media {
		u, err := adapterkit.RequireURL(m)
		if err != nil {
			return nil, err
		}
		preview := adapterkit.OptString(req.Options, "preview_image_url")
		if preview == "" {
			preview = m.PreviewURL
		}
		kind := "image"
		switch {
		case m.Kind == "video":
			kind = "video"
		case preview == "" && m.SizeBytes <= maxPreview:
			preview = u
		}
		if preview == "" {
			return nil, adapterkit.Permanent("preview_image_required",
				"LINE needs a preview image for a video or a picture over 1 MB and this file has none: install ffmpeg so that posters are generated, or set preview_image_url", nil)
		}
		out = append(out, map[string]any{"type": kind, "originalContentUrl": u, "previewImageUrl": preview})
	}
	if len(out) == 0 {
		return nil, adapterkit.Permanent("empty_post", "a LINE broadcast needs text or media", nil)
	}
	if len(out) > 5 {
		return nil, adapterkit.Permanent("too_many_messages", "a LINE broadcast takes at most 5 messages (text and media together)", nil)
	}
	return out, nil
}

// quota refuses to send when the monthly message quota is used up.
func (p *Provider) quota(ctx context.Context, token string) error {
	var limit struct {
		Type  string      `json:"type"`
		Value json.Number `json:"value"`
	}
	if _, err := p.http(token).Get(ctx, p.api("/v2/bot/message/quota"), nil, &limit, nil); err != nil {
		return err
	}
	if limit.Type != "limited" {
		return nil
	}
	var used struct {
		TotalUsage json.Number `json:"totalUsage"`
	}
	if _, err := p.http(token).Get(ctx, p.api("/v2/bot/message/quota/consumption"), nil, &used, nil); err != nil {
		return err
	}
	value, e1 := limit.Value.Int64()
	usage, e2 := used.TotalUsage.Int64()
	if e1 == nil && e2 == nil && usage >= value {
		return adapterkit.Permanent("monthly_quota_exceeded", "the LINE monthly message quota is used up", nil)
	}
	return nil
}

// Publish implements social.Provider.
func (p *Provider) Publish(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.PublishResult, error) {
	st := adapterkit.NewState(req)
	if res, ok := st.Result(p.cfg.Clock()); ok {
		return res, nil
	}
	if err := adapterkit.Require(social.LineOA, adapterkit.Capability(req), "text", "image", "video", "carousel"); err != nil {
		return social.PublishResult{}, err
	}
	msgs, err := messages(req)
	if err != nil {
		return social.PublishResult{}, err
	}
	if sent, ok := st.CreateSent(); ok && st.ResendRequested() && p.cfg.Clock().Sub(sent) >= retryWindow {
		// The window has passed and a person decided to send. The key is kept: if LINE still knows it, it answers 409.
		if err := st.ForgetCreate(ctx); err != nil {
			return social.PublishResult{}, err
		}
	}
	sent, again := st.CreateSent()
	if again && st.ResendRequested() {
		// Inside the window the same key is sent anyway: use up the permission now, so it cannot authorise another send
		// after the window.
		if err := st.Delete(ctx, social.StateResendFor); err != nil {
			return social.PublishResult{}, err
		}
	}
	if again && p.cfg.Clock().Sub(sent) >= retryWindow {
		return social.PublishResult{}, adapterkit.Unknown(social.CodeResendNeedsConfirmation, "LINE no longer remembers this request; check the chat before sending again")
	}
	token, err := p.token(ctx, cred)
	if err != nil {
		return social.PublishResult{}, err
	}
	key := st.Str("retry_key")
	if !again {
		if err := p.quota(ctx, token); err != nil {
			return social.PublishResult{}, err
		}
		if key == "" {
			key = adapterkit.UUIDFromKey(req.IdempotencyKey)
		}
		if err := st.Save(ctx, map[string]any{"retry_key": key}); err != nil {
			return social.PublishResult{}, err
		}
		if err := st.Creating(ctx, p.cfg.Clock()); err != nil {
			return social.PublishResult{}, err
		}
	}
	quiet, _ := adapterkit.OptBool(req.Options, "notification_disabled")
	body := map[string]any{"messages": msgs, "notificationDisabled": quiet}
	httpc := p.http(token)
	httpr, err := social.NewJSONRequest(ctx, http.MethodPost, p.api("/v2/bot/message/broadcast"), body)
	if err != nil {
		return social.PublishResult{}, adapterkit.Permanent("bad_request", "could not build request", err)
	}
	httpr.Header.Set("X-Line-Retry-Key", key)
	// 409 means an earlier request with this key was accepted: that is success.
	res, err := httpc.Do(httpr, http.StatusConflict)
	if err != nil {
		// After an earlier unanswered send a rejection says nothing about that send, so the marker stays.
		if !again {
			return social.PublishResult{}, st.CreateFailedRepeatable(ctx, err)
		}
		return social.PublishResult{}, err
	}
	id := res.Header.Get("X-Line-Request-Id")
	if res.Status == http.StatusConflict {
		if id = res.Header.Get("X-Line-Accepted-Request-Id"); id == "" {
			id = key
		}
	}
	if id == "" {
		id = key
	}
	out, err := st.Published(ctx, p.cfg.Clock(), id, "")
	if err == nil && req.FirstComment != "" {
		out.FirstCommentErr = adapterkit.NotSupported(social.LineOA, "first_comment")
	}
	return out, err
}

// Reconcile implements social.Provider: inside the retry window sending again with the same key is safe, so the
// answer is "not found"; afterwards LINE cannot tell.
func (p *Provider) Reconcile(_ context.Context, _ social.Credential, req social.PublishRequest) (social.ReconcileResult, error) {
	st := adapterkit.NewState(req)
	if r, ok := st.Found(); ok {
		return r, nil
	}
	sent, ok := st.CreateSent()
	switch {
	case !ok:
		return adapterkit.NotFound(), nil // nothing was sent
	case p.cfg.Clock().Sub(sent) >= retryWindow:
		return adapterkit.Inconclusive(), nil
	}
	return adapterkit.SafeToRepeat(), nil
}
