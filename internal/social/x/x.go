// Package x publishes to X through API v2 on api.x.com (docs/research/x-tiktok-youtube-linkedin-pinterest.md §1 and
// §7.2): OAuth 2.0 with PKCE and rotating refresh tokens, simple image upload, chunked video/GIF upload, POST
// /2/tweets with an Idempotency-Key, and reconciliation through the author's recent posts. X only honours the
// idempotency key for some apps, so a create with an unknown outcome is always looked up before it is sent again.
package x

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
)

// Config is the X app configuration (X_CLIENT_ID / X_CLIENT_SECRET, confidential client).
type Config = adapterkit.Config

// Scopes requested at authorization.
var Scopes = []string{"tweet.read", "tweet.write", "users.read", "media.write", "offline.access"}

const (
	host = "https://api.x.com"
	// FlagSelfReply is the account capability flag set once replying to one's own post was verified to work.
	FlagSelfReply = "x.self_reply_verified"
	chunkSize     = 4 << 20
	maxImage      = 5 << 20
	// mediaTTL is shorter than the documented 86400s lifetime of an uploaded media id.
	mediaTTL = 23 * time.Hour
)

// Provider is the X adapter.
type Provider struct {
	cfg    Config
	client *http.Client
}

var (
	_ social.OAuthConnector = (*Provider)(nil)
	_ social.Refresher      = (*Provider)(nil)
	_ social.Deleter        = (*Provider)(nil)
	_ social.CommentDeleter = (*Provider)(nil)
)

// New builds the adapter.
func New(cfg Config, client *http.Client) *Provider {
	if client == nil {
		client = social.NewHTTPClient(120 * time.Second)
	}
	return &Provider{cfg: cfg, client: client}
}

// Key implements social.Provider.
func (*Provider) Key() string { return social.X }

func (p *Provider) api(path string) string { return p.cfg.Host(host) + path }

func mapError(res social.Response) *social.Error {
	e := adapterkit.DefaultError(res)
	var b struct {
		Title string `json:"title"`
		Type  string `json:"type"`
	}
	_ = json.Unmarshal(res.Body, &b)
	problem := b.Title + " " + b.Type
	switch {
	case res.Status == http.StatusPaymentRequired || strings.Contains(problem, "CreditsDepleted") || strings.Contains(problem, "SpendCapReached") ||
		strings.Contains(problem, "credits"):
		e.Kind, e.Code = social.Permanent, "credits_depleted"
	case res.Status == http.StatusConflict:
		// Same Idempotency-Key still in flight: the post may be created.
		e.Kind, e.Code = social.Unknown, "request_in_flight"
		e.RetryAfter = social.ParseRetryAfter(res.Header, time.Now())
	case res.Status == http.StatusTooManyRequests && e.RetryAfter == 0:
		if n, err := strconv.ParseInt(res.Header.Get("x-rate-limit-reset"), 10, 64); err == nil {
			e.RetryAfter = max(time.Until(time.Unix(n, 0)), time.Second)
		}
	}
	return e
}

func (p *Provider) http(token string) adapterkit.HTTP {
	return adapterkit.HTTP{Client: p.client, Map: mapError, Secrets: []string{token, p.cfg.ClientSecret}, Header: adapterkit.Bearer(token), Observe: observe}
}

// observe reports each API call for cost tracking. A request that never reached X is not a call.
func observe(req *http.Request, res social.Response, err error) {
	if err != nil && social.AsError(err).Kind != social.Unknown {
		return
	}
	u := social.Usage{Units: 1, HTTPStatus: res.Status}
	switch path := req.URL.Path; {
	case strings.Contains(path, "/2/media/"):
		u.Operation = "media_upload"
	case path == "/2/users/me":
		u.Operation = "user_read"
	case req.Method == http.MethodGet:
		u.Operation = "read"
		var out struct {
			Data []json.RawMessage `json:"data"`
		}
		if json.Unmarshal(res.Body, &out) == nil && res.Status < 300 {
			u.Units = len(out.Data)
		}
	case req.Method == http.MethodDelete:
		u.Operation = "delete"
	default:
		u.Operation = "post_create"
		if req.GetBody != nil {
			if body, err := req.GetBody(); err == nil {
				var post struct {
					Text string `json:"text"`
				}
				if json.NewDecoder(body).Decode(&post) == nil && (strings.Contains(post.Text, "http://") || strings.Contains(post.Text, "https://")) {
					u.Operation = "post_create_with_url"
				}
				_ = body.Close()
			}
		}
	}
	social.ReportUsage(req.Context(), u)
}

// AuthorizeURL implements social.OAuthConnector (authorization code with PKCE S256).
func (p *Provider) AuthorizeURL(state, codeVerifier, redirectURI string) string {
	q := url.Values{"response_type": {"code"}, "client_id": {p.cfg.ClientID}, "redirect_uri": {redirectURI}, "state": {state},
		"scope": {strings.Join(Scopes, " ")}, "code_challenge": {adapterkit.PKCEChallenge(codeVerifier)}, "code_challenge_method": {"S256"}}
	return p.cfg.AuthEndpoint("https://x.com/i/oauth2/authorize") + "?" + q.Encode()
}

func (p *Provider) token(ctx context.Context, form url.Values, secrets ...string) (adapterkit.Token, error) {
	return adapterkit.PostToken(ctx, p.client, p.api("/2/oauth2/token"), form, adapterkit.BasicAuth(p.cfg.ClientID, p.cfg.ClientSecret),
		append(secrets, p.cfg.ClientSecret)...)
}

// Exchange implements social.OAuthConnector.
func (p *Provider) Exchange(ctx context.Context, code, codeVerifier, redirectURI string) (social.Credential, []social.AccountInfo, error) {
	t, err := p.token(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectURI},
		"client_id": {p.cfg.ClientID}, "code_verifier": {codeVerifier}}, code, codeVerifier)
	if err != nil {
		return social.Credential{}, nil, err
	}
	cred := t.Credential(p.cfg.Clock())
	info, err := p.me(ctx, cred.AccessToken)
	if err != nil {
		return social.Credential{}, nil, err
	}
	c := cred
	info.Credential = &c
	return cred, []social.AccountInfo{info}, nil
}

// Refresh implements social.Refresher. X refresh tokens are single use: the caller must hold a per-account lock and
// persist the returned credential before using it.
func (p *Provider) Refresh(ctx context.Context, cred social.Credential) (social.Credential, error) {
	if cred.RefreshToken == "" {
		return social.Credential{}, &social.Error{Kind: social.AuthExpired, Code: "no_refresh_token", Message: "reconnect the X account"}
	}
	t, err := p.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {cred.RefreshToken}, "client_id": {p.cfg.ClientID}}, cred.RefreshToken)
	if err != nil {
		return social.Credential{}, err
	}
	return adapterkit.Renewed(cred, t, p.cfg.Clock()), nil
}

func (p *Provider) me(ctx context.Context, token string) (social.AccountInfo, error) {
	var out struct {
		Data struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Username string `json:"username"`
		} `json:"data"`
	}
	if _, err := p.http(token).Get(ctx, p.api("/2/users/me"), nil, &out, nil); err != nil {
		return social.AccountInfo{}, err
	}
	return social.AccountInfo{ExternalAccountID: out.Data.ID, DisplayName: out.Data.Name, Username: out.Data.Username, AccountType: "profile"}, nil
}

// ValidateAccount implements social.Provider (GET /2/users/me).
func (p *Provider) ValidateAccount(ctx context.Context, cred social.Credential, _ social.Account) (social.AccountInfo, error) {
	return p.me(ctx, cred.AccessToken)
}

// Delete implements social.Deleter (DELETE /2/tweets/{id}).
func (p *Provider) Delete(ctx context.Context, cred social.Credential, _ social.Account, externalID string) error {
	_, err := p.http(cred.AccessToken).Raw(ctx, http.MethodDelete, p.api("/2/tweets/"+url.PathEscape(externalID)), "", nil, nil, nil)
	return err
}

// DeleteComment implements social.CommentDeleter: the comment is a reply post of our own (DELETE /2/tweets/:id).
func (p *Provider) DeleteComment(ctx context.Context, cred social.Credential, acct social.Account, _, commentID string) error {
	return p.Delete(ctx, cred, acct, commentID)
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

// text is the post text: the caption, with the link appended when the caption does not already contain it.
func (c *call) text() string {
	t := c.req.Caption
	if c.req.LinkURL != "" && !strings.Contains(t, c.req.LinkURL) {
		t = strings.TrimSpace(t + "\n" + c.req.LinkURL)
	}
	return t
}

func postURL(username, id string) string {
	if username == "" {
		username = "i"
	}
	return "https://x.com/" + username + "/status/" + id
}

func checkMedia(media []social.Media) error {
	if len(media) > 20 {
		return adapterkit.Permanent("too_many_media", "an X post takes at most 20 images", nil)
	}
	if len(media) > 1 {
		for _, m := range media {
			if m.Kind != "image" {
				return adapterkit.Permanent("mixed_media", "an X post takes either images, one GIF or one video", nil)
			}
		}
	}
	return nil
}

// Publish implements social.Provider.
func (p *Provider) Publish(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.PublishResult, error) {
	c := p.newCall(cred, req)
	if res, ok := c.st.Result(p.cfg.Clock()); ok {
		return res, nil
	}
	if err := adapterkit.Require(social.X, adapterkit.Capability(req), "text", "image", "video", "carousel"); err != nil {
		return social.PublishResult{}, err
	}
	if err := checkMedia(req.Media); err != nil {
		return social.PublishResult{}, err
	}
	if err := c.st.Begin(ctx, p.cfg.Clock(), c.text()); err != nil {
		return social.PublishResult{}, err
	}
	id := ""
	if sent, ok := c.st.CreateSent(); ok {
		// An earlier create had no definite answer: look before posting again.
		found, complete, err := c.find(ctx, sent)
		if err != nil {
			return social.PublishResult{}, adapterkit.LookupError(err)
		}
		if found == "" && !complete && !c.st.ResendRequested() {
			// It may be online where the lookup did not reach: sending could post twice.
			return social.PublishResult{}, adapterkit.Unknown(social.CodeResendNeedsConfirmation, "the post list does not reach back to the earlier attempt")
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
		if id, err = c.create(ctx); err != nil {
			return social.PublishResult{}, err
		}
	}
	res, err := c.st.Published(ctx, p.cfg.Clock(), id, postURL(req.Account.Username, id))
	if err != nil {
		return res, err
	}
	if req.FirstComment != "" {
		if !req.Account.Flags[FlagSelfReply] {
			res.FirstCommentErr = adapterkit.NotSupported(social.X, "first_comment")
			return res, nil
		}
		adapterkit.FirstComment(ctx, c.st, &res, func(ctx context.Context) (string, error) {
			return c.post(ctx, map[string]any{"text": req.FirstComment, "reply": map[string]any{"in_reply_to_tweet_id": id}},
				adapterkit.UUIDFromKey(req.IdempotencyKey+":first_comment"))
		})
	}
	return res, nil
}

func (c *call) post(ctx context.Context, body map[string]any, idempotencyKey string) (string, error) {
	var out struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	hdr := http.Header{"Idempotency-Key": {idempotencyKey}}
	if _, err := c.h.JSON(ctx, http.MethodPost, c.p.api("/2/tweets"), body, &out, hdr); err != nil {
		return "", err
	}
	if out.Data.ID == "" {
		return "", adapterkit.Unknown("no_post_id", "X did not return a post id")
	}
	return out.Data.ID, nil
}

func (c *call) create(ctx context.Context) (string, error) {
	ids, err := c.upload(ctx)
	if err != nil {
		return "", err
	}
	body := map[string]any{}
	if t := c.text(); t != "" {
		body["text"] = t
	}
	if len(ids) > 0 {
		body["media"] = map[string]any{"media_ids": ids}
	}
	if err := c.st.Creating(ctx, c.p.cfg.Clock()); err != nil {
		return "", err
	}
	key := c.req.IdempotencyKey
	if key != "" {
		key = adapterkit.UUIDFromKey(key)
	} else {
		key = adapterkit.UUIDFromKey("")
	}
	id, err := c.post(ctx, body, key)
	if err != nil {
		return "", c.st.CreateFailed(ctx, err)
	}
	return id, nil
}

// upload returns the media ids of the request, uploading only those not recorded by an earlier attempt.
func (c *call) upload(ctx context.Context) ([]string, error) {
	if at, ok := c.st.Time("media_at"); ok && c.p.cfg.Clock().Sub(at) > mediaTTL {
		if err := c.st.Delete(ctx, "media_ids", "media_at", "upload_id", "upload_segments", "upload_finalized"); err != nil {
			return nil, err
		}
	}
	ids := c.st.List("media_ids")
	for i := len(ids); i < len(c.req.Media); i++ {
		m := c.req.Media[i]
		var id string
		var err error
		if m.Kind == "image" {
			id, err = c.uploadImage(ctx, m)
		} else {
			id, err = c.uploadChunked(ctx, m)
		}
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
		if _, ok := c.st.Time("media_at"); !ok {
			if err := c.st.Save(ctx, map[string]any{"media_at": c.p.cfg.Clock().Format(time.RFC3339Nano)}); err != nil {
				return nil, err
			}
		}
		if err := c.st.Save(ctx, map[string]any{"media_ids": ids}); err != nil {
			return nil, err
		}
		if err := c.st.Delete(ctx, "upload_id", "upload_segments", "upload_finalized"); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

type mediaData struct {
	Data struct {
		ID         string      `json:"id"`
		Processing *processing `json:"processing_info"`
	} `json:"data"`
}

type processing struct {
	State          string `json:"state"`
	CheckAfterSecs int    `json:"check_after_secs"`
	Error          struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (c *call) uploadImage(ctx context.Context, m social.Media) (string, error) {
	data, err := adapterkit.ReadMedia(ctx, m, maxImage)
	if err != nil {
		return "", err
	}
	ct, body, err := adapterkit.Multipart([][2]string{{"media_category", "tweet_image"}},
		&adapterkit.FilePart{Field: "media", FileName: adapterkit.FileName(m), MimeType: adapterkit.MimeOr(m, "image/jpeg"), Data: data})
	if err != nil {
		return "", adapterkit.Permanent("bad_request", "could not build the upload", err)
	}
	var out mediaData
	if _, err := c.h.Raw(ctx, http.MethodPost, c.p.api("/2/media/upload"), ct, body, &out, nil); err != nil {
		return "", err
	}
	if out.Data.ID == "" {
		return "", adapterkit.Retryable("no_media_id", "X did not return a media id")
	}
	return out.Data.ID, nil
}

// uploadChunked runs initialize → append (4 MB segments, resumable) → finalize → STATUS.
func (c *call) uploadChunked(ctx context.Context, m social.Media) (string, error) {
	category, mime := "tweet_video", adapterkit.MimeOr(m, "video/mp4")
	if m.Kind == "gif" {
		category, mime = "tweet_gif", "image/gif"
	}
	if m.SizeBytes <= 0 {
		return "", adapterkit.Permanent("media_size_unknown", "the media size is required for a chunked upload", nil)
	}
	id := c.st.Str("upload_id")
	done, _ := strconv.Atoi(c.st.Str("upload_segments"))
	if id == "" {
		var out mediaData
		init := map[string]any{"media_type": mime, "total_bytes": m.SizeBytes, "media_category": category}
		if _, err := c.h.JSON(ctx, http.MethodPost, c.p.api("/2/media/upload/initialize"), init, &out, nil); err != nil {
			return "", err
		}
		if id = out.Data.ID; id == "" {
			return "", adapterkit.Retryable("no_media_id", "X did not return a media id")
		}
		done = 0
		if err := c.st.Save(ctx, map[string]any{"upload_id": id, "upload_segments": 0}); err != nil {
			return "", err
		}
	}
	var info *processing
	if c.st.Str("upload_finalized") == "" {
		if err := c.appendSegments(ctx, m, id, done); err != nil {
			return "", err
		}
		var out mediaData
		if _, err := c.h.JSON(ctx, http.MethodPost, c.p.api("/2/media/upload/"+id+"/finalize"), nil, &out, nil); err != nil {
			return "", err
		}
		if err := c.st.Save(ctx, map[string]any{"upload_finalized": true}); err != nil {
			return "", err
		}
		info = out.Data.Processing
		if info == nil {
			return id, nil
		}
	}
	return id, c.waitProcessed(ctx, id, info)
}

func (c *call) appendSegments(ctx context.Context, m social.Media, id string, done int) error {
	rc, err := adapterkit.OpenMedia(ctx, m)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	if done > 0 {
		if _, err := io.CopyN(io.Discard, rc, int64(done)*chunkSize); err != nil {
			return adapterkit.Retryable("media_read_failed", "could not read the media file from storage")
		}
	}
	buf := make([]byte, chunkSize)
	for seg := done; ; seg++ {
		n, rerr := io.ReadFull(rc, buf)
		if n > 0 {
			ct, body, err := adapterkit.Multipart([][2]string{{"segment_index", strconv.Itoa(seg)}},
				&adapterkit.FilePart{Field: "media", FileName: adapterkit.FileName(m), MimeType: "application/octet-stream", Data: buf[:n]})
			if err != nil {
				return adapterkit.Permanent("bad_request", "could not build the upload", err)
			}
			if _, err := c.h.Raw(ctx, http.MethodPost, c.p.api("/2/media/upload/"+id+"/append"), ct, body, nil, nil); err != nil {
				return err
			}
			if err := c.st.Save(ctx, map[string]any{"upload_segments": seg + 1}); err != nil {
				return err
			}
		}
		if errors.Is(rerr, io.EOF) || errors.Is(rerr, io.ErrUnexpectedEOF) {
			return nil
		}
		if rerr != nil {
			return adapterkit.Retryable("media_read_failed", "could not read the media file from storage")
		}
	}
}

// waitProcessed polls the upload STATUS until it succeeded. info is the finalize answer (nil when resuming).
func (c *call) waitProcessed(ctx context.Context, id string, info *processing) error {
	check := func(info *processing) (bool, error) {
		if info == nil || info.State == "succeeded" {
			return true, nil
		}
		if info.State == "failed" {
			_ = c.st.Delete(ctx, "upload_id", "upload_segments", "upload_finalized")
			return false, adapterkit.Permanent("media_processing_failed", "X could not process the media: "+info.Error.Message, nil)
		}
		return false, nil
	}
	if info != nil {
		if done, err := check(info); done || err != nil {
			return err
		}
	}
	return c.p.cfg.Poll(ctx, 5*time.Second, 10*time.Minute, func(ctx context.Context) (bool, error) {
		var out mediaData
		if _, err := c.h.Get(ctx, c.p.api("/2/media/upload"), url.Values{"command": {"STATUS"}, "media_id": {id}}, &out, nil); err != nil {
			return false, err
		}
		return check(out.Data.Processing)
	})
}

// find looks for the post among the author's posts since the create request. It returns "" when there is none and an
// error when the answer is ambiguous or unavailable.
func (c *call) find(ctx context.Context, sent time.Time) (id string, complete bool, err error) {
	var out struct {
		Data []struct {
			ID          string `json:"id"`
			Text        string `json:"text"`
			CreatedAt   string `json:"created_at"`
			Attachments struct {
				MediaKeys []string `json:"media_keys"`
			} `json:"attachments"`
		} `json:"data"`
		Meta struct {
			Next string `json:"next_token"`
		} `json:"meta"`
	}
	q := url.Values{"start_time": {sent.Add(-adapterkit.ReconcileSkew).UTC().Format(time.RFC3339)}, "max_results": {"10"},
		"tweet.fields": {"created_at,text,attachments"}, "expansions": {"attachments.media_keys"}}
	if _, err := c.h.Get(ctx, c.p.api("/2/users/"+c.req.Account.ExternalAccountID+"/tweets"), q, &out, nil); err != nil {
		return "", false, err
	}
	text := c.text()
	var matches []string
	for _, t := range out.Data {
		created, err := time.Parse(time.RFC3339, t.CreatedAt)
		if err != nil || !adapterkit.InWindow(created, sent) || len(t.Attachments.MediaKeys) != len(c.req.Media) {
			continue
		}
		if adapterkit.TextMatches(t.Text, text) {
			matches = append(matches, t.ID)
		}
	}
	switch len(matches) {
	case 0:
		// The list is filtered by the send time, so a full page means there is more than was read.
		return "", len(out.Data) < 10 && out.Meta.Next == "", nil
	case 1:
		return matches[0], true, nil
	}
	return "", false, adapterkit.Unknown("ambiguous_match", "several recent posts match; check the account before retrying")
}

// Reconcile implements social.Provider.
func (p *Provider) Reconcile(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.ReconcileResult, error) {
	c := p.newCall(cred, req)
	if r, ok := c.st.Found(); ok {
		return r, nil
	}
	sent, ok := c.st.CreateSent()
	if !ok {
		return adapterkit.NotFound(), nil // the create request was never sent
	}
	id, complete, err := c.find(ctx, sent)
	if err != nil {
		if social.AsError(err).Code == "ambiguous_match" {
			return adapterkit.Inconclusive(), nil
		}
		return social.ReconcileResult{}, err
	}
	if id == "" && !complete {
		return adapterkit.Inconclusive(), nil
	}
	if id == "" {
		// The author's timeline includes every own post, but a new one can be missing for a while.
		return adapterkit.NotListed(), nil
	}
	u := postURL(req.Account.Username, id)
	_, _ = c.st.Published(ctx, p.cfg.Clock(), id, u)
	return social.ReconcileResult{Found: true, ExternalID: id, URL: u, Definitive: true}, nil
}
