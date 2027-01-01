// Package tiktok publishes to TikTok through the Content Posting API on open.tiktokapis.com
// (docs/research/x-tiktok-youtube-linkedin-pinterest.md §2 and §7.3): Login Kit with rotating refresh tokens,
// creator_info before every Direct Post, video FILE_UPLOAD in chunks, photo posts pulled from public URLs, and status
// polling by publish_id. There is no idempotency key and no way to find a lost publish_id, so an init with an unknown
// outcome is never repeated. Until TikTok has audited the app, every post is private (SELF_ONLY).
package tiktok

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
)

// Config is the TikTok app configuration (ClientID is TIKTOK_CLIENT_KEY, ClientSecret is TIKTOK_CLIENT_SECRET).
type Config = adapterkit.Config

// Scopes requested with Login Kit.
var Scopes = []string{"user.info.basic", "user.info.profile", "video.publish", "video.list"}

const (
	host = "https://open.tiktokapis.com"
	// FlagAudited is the account capability flag set when the app passed the Direct Post audit.
	FlagAudited = "tiktok.direct_post_audited"
	// StateWarning is the provider_state key of a note about how the post was published.
	StateWarning = "warning"
	// SelfOnly is the visibility TikTok gives every post until it has reviewed the app.
	SelfOnly    = "SELF_ONLY"
	privacyNote = "posted as private (SELF_ONLY): this TikTok app has not passed the Direct Post audit"

	singleChunkMax = 64 << 20
	chunkSize      = 10 << 20
)

// Provider is the TikTok adapter.
type Provider struct {
	cfg    Config
	client *http.Client
}

var (
	_ social.OAuthConnector = (*Provider)(nil)
	_ social.Refresher      = (*Provider)(nil)
)

// New builds the adapter.
func New(cfg Config, client *http.Client) *Provider {
	if client == nil {
		client = social.NewHTTPClient(5 * time.Minute)
	}
	return &Provider{cfg: cfg, client: client}
}

// Key implements social.Provider.
func (*Provider) Key() string { return social.TikTok }

func (p *Provider) api(path string) string { return p.cfg.Host(host) + path }

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// classify maps the error object TikTok returns with both 200 and error statuses.
func classify(res social.Response, e apiError) *social.Error {
	out := social.ClassifyHTTP(res.Status, res.Header, e.Code, e.Message)
	switch e.Code {
	case "access_token_invalid", "access_token_expired":
		out.Kind = social.AuthExpired
	case "rate_limit_exceeded":
		out.Kind = social.RateLimited
		if out.RetryAfter == 0 {
			out.RetryAfter = time.Minute
		}
	case "spam_risk_too_many_posts", "spam_risk_too_many_pending_share", "reached_active_user_cap":
		out.Kind, out.RetryAfter = social.RateLimited, 6*time.Hour
	case "internal_error":
		out.Kind = social.Retryable
	default:
		if res.Status >= 200 && res.Status < 300 {
			out.Kind = social.Permanent
		}
	}
	return out
}

func mapError(res social.Response) *social.Error {
	var b struct {
		Error apiError `json:"error"`
	}
	if json.Unmarshal(res.Body, &b) != nil || b.Error.Code == "" {
		return adapterkit.DefaultError(res)
	}
	return classify(res, b.Error)
}

func (p *Provider) http(token string) adapterkit.HTTP {
	return adapterkit.HTTP{Client: p.client, Map: mapError, Secrets: []string{token, p.cfg.ClientSecret}, Header: adapterkit.Bearer(token)}
}

// envelope sends a JSON call and checks the error object of a 2xx answer.
func envelope(ctx context.Context, h adapterkit.HTTP, method, endpoint string, body, data any) error {
	var out struct {
		Data  json.RawMessage `json:"data"`
		Error apiError        `json:"error"`
	}
	res, err := h.JSON(ctx, method, endpoint, body, &out, nil)
	if err != nil {
		return err
	}
	if out.Error.Code != "" && out.Error.Code != "ok" {
		return adapterkit.Redacted(classify(res, out.Error), h.Secrets...)
	}
	if data == nil || len(out.Data) == 0 {
		return nil
	}
	return adapterkit.Decode(social.Response{Status: res.Status, Body: out.Data}, data)
}

// AuthorizeURL implements social.OAuthConnector (PKCE is only required for mobile and desktop apps).
func (p *Provider) AuthorizeURL(state, _ /* codeVerifier */, redirectURI string) string {
	q := url.Values{"client_key": {p.cfg.ClientID}, "scope": {strings.Join(Scopes, ",")}, "redirect_uri": {redirectURI},
		"state": {state}, "response_type": {"code"},
		// Show the authorization page even with a session, so that the person sees which account is signed in.
		"disable_auto_auth": {"1"}}
	return p.cfg.AuthEndpoint("https://www.tiktok.com/v2/auth/authorize/") + "?" + q.Encode()
}

func (p *Provider) token(ctx context.Context, form url.Values, secret string) (adapterkit.Token, error) {
	form.Set("client_key", p.cfg.ClientID)
	form.Set("client_secret", p.cfg.ClientSecret)
	return adapterkit.PostToken(ctx, p.client, p.api("/v2/oauth/token/"), form, nil, secret, p.cfg.ClientSecret)
}

// Exchange implements social.OAuthConnector.
func (p *Provider) Exchange(ctx context.Context, code, _, redirectURI string) (social.Credential, []social.AccountInfo, error) {
	t, err := p.token(ctx, url.Values{"code": {code}, "grant_type": {"authorization_code"}, "redirect_uri": {redirectURI}}, code)
	if err != nil {
		return social.Credential{}, nil, err
	}
	cred := t.Credential(p.cfg.Clock())
	info, err := p.user(ctx, cred.AccessToken)
	if err != nil {
		return social.Credential{}, nil, err
	}
	c := cred
	info.Credential = &c
	return cred, []social.AccountInfo{info}, nil
}

// Refresh implements social.Refresher. TikTok rotates the refresh token: the caller must hold a per-account lock and
// persist the returned credential before using it.
func (p *Provider) Refresh(ctx context.Context, cred social.Credential) (social.Credential, error) {
	if cred.RefreshToken == "" {
		return social.Credential{}, &social.Error{Kind: social.AuthExpired, Code: "no_refresh_token", Message: "reconnect the TikTok account"}
	}
	t, err := p.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {cred.RefreshToken}}, cred.RefreshToken)
	if err != nil {
		return social.Credential{}, err
	}
	return adapterkit.Renewed(cred, t, p.cfg.Clock()), nil
}

func (p *Provider) user(ctx context.Context, token string) (social.AccountInfo, error) {
	var out struct {
		User struct {
			OpenID      string `json:"open_id"`
			DisplayName string `json:"display_name"`
			Username    string `json:"username"`
		} `json:"user"`
	}
	if err := envelope(ctx, p.http(token), http.MethodGet, p.api("/v2/user/info/?fields=open_id,display_name,username"), nil, &out); err != nil {
		return social.AccountInfo{}, err
	}
	u := out.User
	return social.AccountInfo{ExternalAccountID: u.OpenID, DisplayName: u.DisplayName, Username: u.Username, AccountType: "creator"}, nil
}

// ValidateAccount implements social.Provider (GET /v2/user/info/).
func (p *Provider) ValidateAccount(ctx context.Context, cred social.Credential, _ social.Account) (social.AccountInfo, error) {
	return p.user(ctx, cred.AccessToken)
}

type call struct {
	p   *Provider
	h   adapterkit.HTTP
	req social.PublishRequest
	st  *adapterkit.State
}

func (p *Provider) newCall(cred social.Credential, req social.PublishRequest) *call {
	return &call{p: p, h: p.http(cred.AccessToken), req: req, st: adapterkit.NewState(req)}
}

func initUnknown() *social.Error {
	return adapterkit.Unknown(social.CodeResendNeedsConfirmation, "TikTok did not confirm the upload request and returned no publish_id; check the account before posting again")
}

// Publish implements social.Provider.
func (p *Provider) Publish(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.PublishResult, error) {
	c := p.newCall(cred, req)
	if res, ok := c.st.Result(p.cfg.Clock()); ok {
		return res, nil
	}
	capability := adapterkit.Capability(req)
	if err := adapterkit.Require(social.TikTok, capability, "video", "reels_short", "image", "carousel"); err != nil {
		return social.PublishResult{}, err
	}
	if len(req.Media) == 0 {
		return social.PublishResult{}, adapterkit.Permanent("media_required", "a TikTok post needs a video or photos", nil)
	}
	photo := req.Media[0].Kind != "video"
	if c.st.Str("publish_id") == "" {
		if c.st.ResendRequested() {
			// A person checked the account and asked to send again: start a new upload.
			if err := c.st.ForgetCreate(ctx, "publish_id"); err != nil {
				return social.PublishResult{}, err
			}
		} else if _, sent := c.st.CreateSent(); sent {
			return social.PublishResult{}, initUnknown()
		}
		if err := c.st.Begin(ctx, p.cfg.Clock(), req.Caption); err != nil {
			return social.PublishResult{}, err
		}
		if err := c.start(ctx, photo); err != nil {
			return social.PublishResult{}, err
		}
	}
	status, err := c.status(ctx)
	if err != nil {
		return social.PublishResult{}, err
	}
	if !photo && status.Status == "PROCESSING_UPLOAD" {
		if err := c.upload(ctx); err != nil {
			return social.PublishResult{}, err
		}
	}
	if status, err = c.wait(ctx); err != nil {
		return social.PublishResult{}, err
	}
	res, err := c.st.Published(ctx, p.cfg.Clock(), status.postID(c.st.Str("publish_id")), "")
	if err == nil && req.FirstComment != "" {
		res.FirstCommentErr = adapterkit.NotSupported(social.TikTok, "first_comment")
	}
	return res, err
}

// Creator is what TikTok lets the connected account do right now. It can change with every post, so it is asked for again.
type Creator struct {
	Nickname            string   `json:"creator_nickname"`
	Username            string   `json:"creator_username"`
	PrivacyLevelOptions []string `json:"privacy_level_options"`
	CommentDisabled     bool     `json:"comment_disabled"`
	DuetDisabled        bool     `json:"duet_disabled"`
	StitchDisabled      bool     `json:"stitch_disabled"`
	MaxVideoSeconds     int      `json:"max_video_post_duration_sec"`
}

// Creator asks for the choices the page must offer before a post (Content Sharing Guidelines, Direct Post).
func (p *Provider) Creator(ctx context.Context, cred social.Credential) (Creator, error) {
	return p.creator(ctx, p.http(cred.AccessToken))
}

func (p *Provider) creator(ctx context.Context, h adapterkit.HTTP) (cr Creator, err error) {
	err = envelope(ctx, h, http.MethodPost, p.api("/v2/post/publish/creator_info/query/"), map[string]any{}, &cr)
	return cr, err
}

// postInfo runs creator_info and builds post_info. Interactions stay off unless the user switched them on.
func (c *call) postInfo(ctx context.Context, photo bool) (map[string]any, error) {
	cr, err := c.p.creator(ctx, c.h)
	if err != nil {
		return nil, err
	}
	privacy := adapterkit.OptString(c.req.Options, "privacy_level")
	if !c.req.Account.Flags[FlagAudited] {
		privacy = SelfOnly
		if err := c.st.Save(ctx, map[string]any{StateWarning: privacyNote}); err != nil {
			return nil, err
		}
	}
	if privacy == "" {
		return nil, adapterkit.Permanent("privacy_level_required", "choose who can view the TikTok post", nil)
	}
	if !slices.Contains(cr.PrivacyLevelOptions, privacy) {
		return nil, adapterkit.Permanent("privacy_level_unavailable", "this TikTok account does not allow privacy level "+privacy, nil)
	}
	if !photo && cr.MaxVideoSeconds > 0 && c.req.Media[0].DurationMs > cr.MaxVideoSeconds*1000 {
		return nil, adapterkit.Permanent("video_too_long", "this TikTok account accepts videos up to "+strconv.Itoa(cr.MaxVideoSeconds)+" seconds", nil)
	}
	allow := func(k string) bool { v, _ := adapterkit.OptBool(c.req.Options, k); return v }
	info := map[string]any{"privacy_level": privacy, "disable_comment": cr.CommentDisabled || !allow("allow_comment"),
		"brand_content_toggle": allow("brand_content"), "brand_organic_toggle": allow("brand_organic")}
	if photo {
		title := adapterkit.OptString(c.req.Options, "title")
		if title == "" {
			title = adapterkit.Title(c.req.Caption, 45)
		}
		if utf16Len(title) > 90 || utf16Len(c.req.Caption) > 4000 {
			return nil, adapterkit.Permanent("caption_too_long", "TikTok photo posts allow a 90 character title and a 4000 character description", nil)
		}
		info["title"], info["description"] = title, c.req.Caption
		return info, nil
	}
	if utf16Len(c.req.Caption) > 2200 {
		return nil, adapterkit.Permanent("caption_too_long", "a TikTok video caption allows 2200 characters", nil)
	}
	info["title"] = c.req.Caption
	info["disable_duet"] = cr.DuetDisabled || !allow("allow_duet")
	info["disable_stitch"] = cr.StitchDisabled || !allow("allow_stitch")
	return info, nil
}

func utf16Len(s string) int { return len(utf16.Encode([]rune(s))) }

func chunking(size int64) (chunk int64, count int) {
	if size <= singleChunkMax {
		return size, 1
	}
	return chunkSize, int(size / chunkSize) // the last chunk takes the remainder
}

// start runs creator_info and the init request and saves publish_id before anything else happens.
func (c *call) start(ctx context.Context, photo bool) error {
	info, err := c.postInfo(ctx, photo)
	if err != nil {
		return err
	}
	endpoint := "/v2/post/publish/video/init/"
	body := map[string]any{"post_info": info}
	if photo {
		if len(c.req.Media) > 35 {
			return adapterkit.Permanent("too_many_media", "a TikTok photo post takes at most 35 images", nil)
		}
		urls := make([]string, 0, len(c.req.Media))
		for _, m := range c.req.Media {
			u, err := adapterkit.RequireURL(m)
			if err != nil {
				return err
			}
			urls = append(urls, u)
		}
		endpoint = "/v2/post/publish/content/init/"
		body["source_info"] = map[string]any{"source": "PULL_FROM_URL", "photo_images": urls, "photo_cover_index": 0}
		body["post_mode"], body["media_type"] = "DIRECT_POST", "PHOTO"
	} else {
		size := c.req.Media[0].SizeBytes
		if size <= 0 {
			return adapterkit.Permanent("media_size_unknown", "the video size is required for the upload", nil)
		}
		chunk, count := chunking(size)
		body["source_info"] = map[string]any{"source": "FILE_UPLOAD", "video_size": size, "chunk_size": chunk, "total_chunk_count": count}
	}
	if err := c.st.Creating(ctx, c.p.cfg.Clock()); err != nil {
		return err
	}
	var out struct {
		PublishID string `json:"publish_id"`
		UploadURL string `json:"upload_url"`
	}
	if err := envelope(ctx, c.h, http.MethodPost, c.p.api(endpoint), body, &out); err != nil {
		return c.st.CreateFailed(ctx, err)
	}
	if out.PublishID == "" {
		return adapterkit.Unknown("no_publish_id", "TikTok returned no publish_id; check the account before posting again")
	}
	return c.st.Save(ctx, map[string]any{"publish_id": out.PublishID, "upload_url": out.UploadURL, "uploaded_chunks": 0})
}

// forget drops an upload that can no longer publish, so the next attempt starts a new one.
func (c *call) forget(ctx context.Context) {
	_ = c.st.Delete(ctx, "publish_id", "upload_url", "uploaded_chunks", "create_sent_at")
}

// upload PUTs the video chunks in order, continuing after the last chunk recorded.
func (c *call) upload(ctx context.Context) error {
	m := c.req.Media[0]
	uploadURL := c.st.Str("upload_url")
	u, err := url.Parse(uploadURL)
	if err != nil || (u.Scheme != "https" && c.p.cfg.BaseURL == "") || u.Host == "" {
		return adapterkit.Permanent("bad_upload_url", "TikTok returned an unusable upload URL", nil)
	}
	chunk, count := chunking(m.SizeBytes)
	done, _ := strconv.Atoi(c.st.Str("uploaded_chunks"))
	if done >= count {
		return nil
	}
	rc, err := adapterkit.OpenMedia(ctx, m)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	if _, err := io.CopyN(io.Discard, rc, int64(done)*chunk); err != nil {
		return adapterkit.Retryable("media_read_failed", "could not read the media file from storage")
	}
	// The upload URL is a capability: it takes no bearer token and must not show up in errors.
	h := adapterkit.HTTP{Client: c.p.client, Secrets: []string{uploadURL, u.RawQuery}}
	for i := done; i < count; i++ {
		start := int64(i) * chunk
		n := chunk
		if i == count-1 {
			n = m.SizeBytes - start
		}
		buf := make([]byte, n)
		if _, err := io.ReadFull(rc, buf); err != nil {
			return adapterkit.Retryable("media_read_failed", "could not read the media file from storage")
		}
		hdr := http.Header{"Content-Range": {"bytes " + strconv.FormatInt(start, 10) + "-" + strconv.FormatInt(start+n-1, 10) + "/" + strconv.FormatInt(m.SizeBytes, 10)}}
		// 416 means the server already has a different range: the status poll decides.
		res, err := h.Raw(ctx, http.MethodPut, uploadURL, adapterkit.MimeOr(m, "video/mp4"), buf, nil, hdr, http.StatusRequestedRangeNotSatisfiable)
		if err != nil {
			if e := social.AsError(err); e.HTTPStatus == http.StatusForbidden || e.HTTPStatus == http.StatusNotFound {
				c.forget(ctx) // the upload URL expired before the video was complete: nothing was published
				return adapterkit.Retryable("upload_url_expired", "the TikTok upload URL expired; a new upload will be started")
			}
			return err
		}
		if res.Status == http.StatusRequestedRangeNotSatisfiable {
			next := nextByte(res.Header.Get("Content-Range"))
			if next < start+n {
				c.forget(ctx)
				return adapterkit.Retryable("upload_out_of_sync", "TikTok rejected the upload range; a new upload will be started")
			}
		}
		if err := c.st.Save(ctx, map[string]any{"uploaded_chunks": i + 1}); err != nil {
			return err
		}
	}
	return nil
}

// uploadUnfinished reports a video upload with chunks still to send. Photos are fetched by TikTok and have no upload.
func (c *call) uploadUnfinished() bool {
	if c.st.Str("upload_url") == "" || len(c.req.Media) == 0 {
		return false
	}
	_, count := chunking(c.req.Media[0].SizeBytes)
	done, _ := strconv.Atoi(c.st.Str("uploaded_chunks"))
	return done < count
}

// nextByte reads "bytes 0-N/total" and returns N+1 (0 when unreadable).
func nextByte(contentRange string) int64 {
	_, rest, _ := strings.Cut(contentRange, "-")
	end, _, _ := strings.Cut(rest, "/")
	n, err := strconv.ParseInt(end, 10, 64)
	if err != nil {
		return 0
	}
	return n + 1
}

type publishStatus struct {
	Status     string        `json:"status"`
	FailReason string        `json:"fail_reason"`
	PostIDs    []json.Number `json:"publicaly_available_post_id"` //nolint:misspell // spelled like this by TikTok
}

// postID is the public post id when TikTok gives one (public and moderated), otherwise the publish_id.
func (s publishStatus) postID(publishID string) string {
	if len(s.PostIDs) > 0 {
		return s.PostIDs[0].String()
	}
	return publishID
}

func (c *call) status(ctx context.Context) (publishStatus, error) {
	var out publishStatus
	err := envelope(ctx, c.h, http.MethodPost, c.p.api("/v2/post/publish/status/fetch/"), map[string]any{"publish_id": c.st.Str("publish_id")}, &out)
	return out, err
}

func (c *call) wait(ctx context.Context) (publishStatus, error) {
	var out publishStatus
	err := c.p.cfg.Poll(ctx, 8*time.Second, 10*time.Minute, func(ctx context.Context) (bool, error) {
		var err error
		if out, err = c.status(ctx); err != nil {
			return false, err
		}
		switch out.Status {
		case "PUBLISH_COMPLETE":
			return true, nil
		case "FAILED":
			c.forget(ctx)
			if out.FailReason == "internal" {
				return false, adapterkit.Retryable("publish_failed", "TikTok failed to publish: internal error")
			}
			return false, adapterkit.Permanent("publish_failed", "TikTok failed to publish: "+out.FailReason, nil)
		}
		return false, nil
	})
	return out, err
}

// Reconcile implements social.Provider. With a publish_id the status is authoritative: a failed post or a half uploaded
// video is safe to retry, because Publish resumes it; anything else may still go online. Without one nothing can be looked up.
func (p *Provider) Reconcile(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.ReconcileResult, error) {
	c := p.newCall(cred, req)
	if r, ok := c.st.Found(); ok {
		return r, nil
	}
	if c.st.Str("publish_id") == "" {
		if _, sent := c.st.CreateSent(); sent {
			return adapterkit.Inconclusive(), nil
		}
		return adapterkit.NotFound(), nil
	}
	s, err := c.status(ctx)
	if err != nil {
		return social.ReconcileResult{}, err
	}
	if s.Status != "PUBLISH_COMPLETE" {
		if s.Status == "FAILED" || c.uploadUnfinished() {
			return adapterkit.NotFound(), nil
		}
		// Saying "not published" would use up the attempts and report a failure for a post that may still go online.
		return social.ReconcileResult{}, adapterkit.Unknown("processing_timeout", "TikTok is still processing the post")
	}
	id := s.postID(c.st.Str("publish_id"))
	_, _ = c.st.Published(ctx, p.cfg.Clock(), id, "")
	return social.ReconcileResult{Found: true, ExternalID: id, Definitive: true}, nil
}
