// Package pinterest creates Pins through API v5 (docs/research/x-tiktok-youtube-linkedin-pinterest.md §5 and §7.6):
// OAuth with continuous refresh tokens, image and multi-image Pins pulled from public URLs, video upload through
// /v5/media, deletion and reconciliation through the board's Pins. Pinterest has no comments or scheduling.
package pinterest

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
)

// Config is the Pinterest app configuration (PINTEREST_APP_ID / PINTEREST_APP_SECRET). BaseURL can point at the
// Pinterest sandbox host.
type Config = adapterkit.Config

// Scopes requested at authorization.
var Scopes = []string{"boards:read", "boards:write", "pins:read", "pins:write", "user_accounts:read"}

const (
	apiHost  = "https://api.pinterest.com"
	maxPages = 10
)

// Provider is the Pinterest adapter.
type Provider struct {
	cfg    Config
	client *http.Client
}

var (
	_ social.OAuthConnector = (*Provider)(nil)
	_ social.Refresher      = (*Provider)(nil)
	_ social.Deleter        = (*Provider)(nil)
)

// New builds the adapter.
func New(cfg Config, client *http.Client) *Provider {
	if client == nil {
		client = social.NewHTTPClient(120 * time.Second)
	}
	return &Provider{cfg: cfg, client: client}
}

// Key implements social.Provider.
func (*Provider) Key() string { return social.Pinterest }

func (p *Provider) v5(path string) string { return p.cfg.Host(apiHost) + "/v5" + path }

func (p *Provider) http(token string) adapterkit.HTTP {
	return adapterkit.HTTP{Client: p.client, Secrets: []string{token, p.cfg.ClientSecret}, Header: adapterkit.Bearer(token)}
}

// AuthorizeURL implements social.OAuthConnector (no PKCE is documented).
func (p *Provider) AuthorizeURL(state, _ /* codeVerifier */, redirectURI string) string {
	q := url.Values{"client_id": {p.cfg.ClientID}, "redirect_uri": {redirectURI}, "response_type": {"code"}, "state": {state},
		"scope": {strings.Join(Scopes, ",")}}
	return p.cfg.AuthEndpoint("https://www.pinterest.com/oauth/") + "?" + q.Encode()
}

func (p *Provider) token(ctx context.Context, form url.Values, secret string) (adapterkit.Token, error) {
	return adapterkit.PostToken(ctx, p.client, p.v5("/oauth/token"), form, adapterkit.BasicAuth(p.cfg.ClientID, p.cfg.ClientSecret), secret, p.cfg.ClientSecret)
}

// Exchange implements social.OAuthConnector.
func (p *Provider) Exchange(ctx context.Context, code, _, redirectURI string) (social.Credential, []social.AccountInfo, error) {
	t, err := p.token(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectURI}}, code)
	if err != nil {
		return social.Credential{}, nil, err
	}
	cred := t.Credential(p.cfg.Clock())
	info, err := p.account(ctx, cred.AccessToken)
	if err != nil {
		return social.Credential{}, nil, err
	}
	c := cred
	info.Credential = &c
	return cred, []social.AccountInfo{info}, nil
}

// Refresh implements social.Refresher (continuous refresh token).
func (p *Provider) Refresh(ctx context.Context, cred social.Credential) (social.Credential, error) {
	if cred.RefreshToken == "" {
		return social.Credential{}, &social.Error{Kind: social.AuthExpired, Code: "no_refresh_token", Message: "reconnect the Pinterest account"}
	}
	t, err := p.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {cred.RefreshToken}}, cred.RefreshToken)
	if err != nil {
		return social.Credential{}, err
	}
	return adapterkit.Renewed(cred, t, p.cfg.Clock()), nil
}

func (p *Provider) account(ctx context.Context, token string) (social.AccountInfo, error) {
	var out struct {
		ID          string `json:"id"`
		Username    string `json:"username"`
		AccountType string `json:"account_type"`
	}
	if _, err := p.http(token).Get(ctx, p.v5("/user_account"), nil, &out, nil); err != nil {
		return social.AccountInfo{}, err
	}
	id := out.ID
	if id == "" {
		id = out.Username
	}
	return social.AccountInfo{ExternalAccountID: id, Username: out.Username, DisplayName: out.Username, AccountType: strings.ToLower(out.AccountType)}, nil
}

// ValidateAccount implements social.Provider (GET /v5/user_account).
func (p *Provider) ValidateAccount(ctx context.Context, cred social.Credential, _ social.Account) (social.AccountInfo, error) {
	return p.account(ctx, cred.AccessToken)
}

// Board is a board the user can pin to.
type Board struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Privacy string `json:"privacy"`
}

// Boards lists the boards for the composer's board_id choice.
func (p *Provider) Boards(ctx context.Context, cred social.Credential) ([]Board, error) {
	var boards []Board
	bookmark := ""
	for range maxPages {
		var out struct {
			Items    []Board `json:"items"`
			Bookmark string  `json:"bookmark"`
		}
		q := url.Values{"page_size": {"100"}}
		if bookmark != "" {
			q.Set("bookmark", bookmark)
		}
		if _, err := p.http(cred.AccessToken).Get(ctx, p.v5("/boards"), q, &out, nil); err != nil {
			return nil, err
		}
		boards = append(boards, out.Items...)
		if bookmark = out.Bookmark; bookmark == "" {
			break
		}
	}
	return boards, nil
}

// Delete implements social.Deleter.
func (p *Provider) Delete(ctx context.Context, cred social.Credential, _ social.Account, externalID string) error {
	_, err := p.http(cred.AccessToken).Raw(ctx, http.MethodDelete, p.v5("/pins/"+url.PathEscape(externalID)), "", nil, nil, nil)
	return err
}

type call struct {
	p     *Provider
	h     adapterkit.HTTP
	req   social.PublishRequest
	st    *adapterkit.State
	board string
}

func (p *Provider) newCall(cred social.Credential, req social.PublishRequest) *call {
	return &call{p: p, h: p.http(cred.AccessToken), req: req, st: adapterkit.NewState(req), board: adapterkit.OptString(req.Options, "board_id")}
}

func (c *call) title() string {
	if t := adapterkit.OptString(c.req.Options, "title"); t != "" {
		return t
	}
	return adapterkit.Title(c.req.Caption, 100)
}

func pinURL(id string) string { return "https://www.pinterest.com/pin/" + id + "/" }

func (c *call) validate(capability string) error {
	switch {
	case c.board == "":
		return adapterkit.Permanent("board_required", "choose a Pinterest board", nil)
	case len(c.req.Media) == 0:
		return adapterkit.Permanent("media_required", "a Pin needs an image or a video", nil)
	case len([]rune(c.title())) > 100 || len([]rune(c.req.Caption)) > 800:
		return adapterkit.Permanent("caption_too_long", "a Pin allows a 100 character title and an 800 character description", nil)
	case capability == "carousel" && (len(c.req.Media) > 5 || slices.ContainsFunc(c.req.Media, func(m social.Media) bool { return m.Kind != "image" })):
		return adapterkit.Permanent("multi_image_invalid", "a multi-image Pin takes 2 to 5 images", nil)
	}
	return nil
}

// Publish implements social.Provider.
func (p *Provider) Publish(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.PublishResult, error) {
	c := p.newCall(cred, req)
	if res, ok := c.st.Result(p.cfg.Clock()); ok {
		return res, nil
	}
	capability := adapterkit.Capability(req)
	if err := adapterkit.Require(social.Pinterest, capability, "image", "video", "reels_short", "carousel"); err != nil {
		return social.PublishResult{}, err
	}
	if err := c.validate(capability); err != nil {
		return social.PublishResult{}, err
	}
	if err := c.st.Begin(ctx, p.cfg.Clock(), req.Caption); err != nil {
		return social.PublishResult{}, err
	}
	id := ""
	if sent, ok := c.st.CreateSent(); ok {
		found, complete, err := c.find(ctx, sent)
		if err != nil {
			return social.PublishResult{}, adapterkit.LookupError(err)
		}
		if found == "" && !complete && !c.st.ResendRequested() {
			// It may be online where the lookup did not reach: sending could post twice.
			return social.PublishResult{}, adapterkit.Unknown(social.CodeResendNeedsConfirmation, "the board has more Pins than were searched for the earlier attempt")
		}
		if found == "" && c.st.ResendRequested() {
			// A person chose to send again: from here on this is a first request, so a refusal that proves nothing was
			// sent (429) does not ask them a second time.
			if err := c.st.ForgetCreate(ctx); err != nil {
				return social.PublishResult{}, err
			}
		}
		id = found
	}
	if id == "" {
		var err error
		if id, err = c.create(ctx, capability); err != nil {
			return social.PublishResult{}, err
		}
	}
	res, err := c.st.Published(ctx, p.cfg.Clock(), id, pinURL(id))
	if err == nil && req.FirstComment != "" {
		res.FirstCommentErr = adapterkit.NotSupported(social.Pinterest, "first_comment")
	}
	return res, err
}

func (c *call) source(ctx context.Context, capability string) (map[string]any, error) {
	switch capability {
	case "image":
		u, err := adapterkit.RequireURL(c.req.Media[0])
		if err != nil {
			return nil, err
		}
		return map[string]any{"source_type": "image_url", "url": u}, nil
	case "carousel":
		items := make([]any, 0, len(c.req.Media))
		for _, m := range c.req.Media {
			u, err := adapterkit.RequireURL(m)
			if err != nil {
				return nil, err
			}
			items = append(items, map[string]any{"url": u})
		}
		return map[string]any{"source_type": "multiple_image_urls", "items": items}, nil
	}
	mediaID, err := c.uploadVideo(ctx)
	if err != nil {
		return nil, err
	}
	src := map[string]any{"source_type": "video_id", "media_id": mediaID}
	if cover := adapterkit.OptString(c.req.Options, "cover_image_url"); cover != "" {
		src["cover_image_url"] = cover
	} else {
		src["cover_image_key_frame_time"] = 1
	}
	return src, nil
}

func (c *call) create(ctx context.Context, capability string) (string, error) {
	source, err := c.source(ctx, capability)
	if err != nil {
		return "", err
	}
	body := map[string]any{"board_id": c.board, "title": c.title(), "description": c.req.Caption, "media_source": source}
	if c.req.LinkURL != "" {
		body["link"] = c.req.LinkURL
	}
	if alt := c.req.Media[0].AltText; alt != "" {
		body["alt_text"] = adapterkit.Truncate(alt, 500)
	}
	if err := c.st.Creating(ctx, c.p.cfg.Clock()); err != nil {
		return "", err
	}
	var out struct {
		ID string `json:"id"`
	}
	if _, err := c.h.JSON(ctx, http.MethodPost, c.p.v5("/pins"), body, &out, nil); err != nil {
		return "", c.st.CreateFailed(ctx, err)
	}
	if out.ID == "" {
		return "", adapterkit.Unknown("no_pin_id", "Pinterest did not return the Pin id")
	}
	return out.ID, nil
}

// uploadVideo registers a media upload, sends the file to the returned storage URL and waits until it is processed.
func (c *call) uploadVideo(ctx context.Context) (string, error) {
	id := c.st.Str("media_id")
	if id == "" {
		var reg struct {
			MediaID    string            `json:"media_id"`
			UploadURL  string            `json:"upload_url"`
			Parameters map[string]string `json:"upload_parameters"`
		}
		if _, err := c.h.JSON(ctx, http.MethodPost, c.p.v5("/media"), map[string]any{"media_type": "video"}, &reg, nil); err != nil {
			return "", err
		}
		u, err := url.Parse(reg.UploadURL)
		if err != nil || u.Host == "" || (u.Scheme != "https" && c.p.cfg.BaseURL == "") {
			return "", adapterkit.Permanent("bad_upload_url", "Pinterest returned an unusable upload URL", nil)
		}
		m := c.req.Media[0]
		data, err := adapterkit.ReadMedia(ctx, m, 0)
		if err != nil {
			return "", err
		}
		keys := make([]string, 0, len(reg.Parameters))
		for k := range reg.Parameters {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		fields := make([][2]string, 0, len(keys))
		var secrets []string
		for _, k := range keys {
			fields = append(fields, [2]string{k, reg.Parameters[k]})
			secrets = append(secrets, reg.Parameters[k])
		}
		ct, body, err := adapterkit.Multipart(fields, &adapterkit.FilePart{Field: "file", FileName: adapterkit.FileName(m), MimeType: adapterkit.MimeOr(m, "video/mp4"), Data: data})
		if err != nil {
			return "", adapterkit.Permanent("bad_request", "could not build the upload", err)
		}
		// The storage URL is signed by its form fields and takes no bearer token.
		h := adapterkit.HTTP{Client: c.p.client, Secrets: secrets}
		if _, err := h.Raw(ctx, http.MethodPost, reg.UploadURL, ct, body, nil, nil); err != nil {
			return "", err
		}
		id = reg.MediaID
		if err := c.st.Save(ctx, map[string]any{"media_id": id}); err != nil {
			return "", err
		}
	}
	err := c.p.cfg.Poll(ctx, 5*time.Second, 5*time.Minute, func(ctx context.Context) (bool, error) {
		var out struct {
			Status string `json:"status"`
		}
		if _, err := c.h.Get(ctx, c.p.v5("/media/"+id), nil, &out, nil); err != nil {
			return false, err
		}
		switch out.Status {
		case "succeeded":
			return true, nil
		case "failed":
			_ = c.st.Delete(ctx, "media_id")
			return false, adapterkit.Permanent("media_processing_failed", "Pinterest could not process the video", nil)
		}
		return false, nil
	})
	return id, err
}

// find looks through the board's Pins for ours. complete is false when the board has more pages than were read.
func (c *call) find(ctx context.Context, sent time.Time) (id string, complete bool, err error) {
	bookmark := ""
	for range maxPages {
		var out struct {
			Items []struct {
				ID          string `json:"id"`
				Title       string `json:"title"`
				Description string `json:"description"`
				CreatedAt   string `json:"created_at"`
			} `json:"items"`
			Bookmark string `json:"bookmark"`
		}
		q := url.Values{"page_size": {"25"}}
		if bookmark != "" {
			q.Set("bookmark", bookmark)
		}
		if _, err := c.h.Get(ctx, c.p.v5("/boards/"+url.PathEscape(c.board)+"/pins"), q, &out, nil); err != nil {
			return "", false, err
		}
		for _, pin := range out.Items {
			created, ok := parseTime(pin.CreatedAt)
			if !ok || !adapterkit.InWindow(created, sent) || pin.Title != c.title() {
				continue
			}
			if adapterkit.TextMatches(pin.Description, c.req.Caption) {
				return pin.ID, true, nil
			}
		}
		if bookmark = out.Bookmark; bookmark == "" {
			return "", true, nil
		}
	}
	return "", false, nil
}

func parseTime(s string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// Reconcile implements social.Provider.
func (p *Provider) Reconcile(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.ReconcileResult, error) {
	c := p.newCall(cred, req)
	if r, ok := c.st.Found(); ok {
		return r, nil
	}
	sent, ok := c.st.CreateSent()
	if !ok {
		return adapterkit.NotFound(), nil
	}
	id, complete, err := c.find(ctx, sent)
	if err != nil {
		return social.ReconcileResult{}, err
	}
	switch {
	case id != "":
		_, _ = c.st.Published(ctx, p.cfg.Clock(), id, pinURL(id))
		return social.ReconcileResult{Found: true, ExternalID: id, URL: pinURL(id), Definitive: true}, nil
	case !complete:
		return adapterkit.Inconclusive(), nil
	}
	return adapterkit.NotListed(), nil
}
