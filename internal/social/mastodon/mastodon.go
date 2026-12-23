// Package mastodon publishes to any Mastodon server (docs/research/line-gbp-bluesky-mastodon.md §4 and §5.4): app
// registration per server, OAuth with PKCE, v2 media upload with processing polling, statuses with an Idempotency-Key
// (remembered for one hour), self replies, deletion and reconciliation through the account's statuses. Server hosts come
// from users, so they are only reached through safehttp.
package mastodon

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
)

// Config holds no app keys: every server issues its own (see RegisterApp). BaseURL is only for tests.
type Config = adapterkit.Config

// Credential.Extra keys.
const (
	// ExtraAccountID is the numeric id of the account on its server.
	ExtraAccountID = "account_id"
)

const (
	// AppName is the client name shown under published statuses; reconciliation matches on it.
	AppName = "Dream Social"
	// keyWindow is a margin below the hour a server remembers an Idempotency-Key.
	keyWindow = 50 * time.Minute
	maxMedia  = 200 << 20
)

// Provider is the Mastodon adapter. The external account id is "username@server".
type Provider struct {
	cfg    Config
	client *http.Client
}

var _ social.Deleter = (*Provider)(nil)

var _ social.CommentDeleter = (*Provider)(nil)

// New builds the adapter. Its HTTP client is always the SSRF-safe one.
func New(cfg Config) *Provider {
	return &Provider{cfg: cfg, client: adapterkit.SafeClient(2 * time.Minute)}
}

// Key implements social.Provider.
func (*Provider) Key() string { return social.Mastodon }

func (p *Provider) http(token string, secrets ...string) adapterkit.HTTP {
	h := adapterkit.HTTP{Client: p.client, Secrets: append(secrets, token)}
	if token != "" {
		h.Header = adapterkit.Bearer(token)
	}
	return h
}

// base validates a server address and returns it as "https://host".
func (p *Provider) base(instance string) (string, error) {
	server, err := adapterkit.InstanceURL(instance)
	if err != nil {
		return "", err
	}
	return p.cfg.Host(server), nil
}

// App is the OAuth client registered on one server. The caller stores it (the secret encrypted) and reuses it.
type App struct {
	Instance     string // normalized "https://host"
	ClientID     string
	ClientSecret string
	Scopes       string
}

// String keeps the client secret out of logs.
func (a App) String() string { return "mastodon.App{" + a.Instance + " REDACTED}" }

// GoString implements fmt.GoStringer without exposing the secret.
func (a App) GoString() string { return a.String() }

// scopes uses "profile" (4.3+) when the server advertises it, otherwise read:accounts.
func (p *Provider) scopes(ctx context.Context, base string) string {
	var meta struct {
		Scopes []string `json:"scopes_supported"`
	}
	account := "read:accounts"
	if _, err := p.http("").Get(ctx, base+"/.well-known/oauth-authorization-server", nil, &meta, nil); err == nil && slices.Contains(meta.Scopes, "profile") {
		account = "profile"
	}
	return account + " read:statuses write:statuses write:media"
}

// RegisterApp registers Dream Social on a server (POST /api/v1/apps).
func (p *Provider) RegisterApp(ctx context.Context, instance, redirectURI string) (App, error) {
	base, err := p.base(instance)
	if err != nil {
		return App{}, err
	}
	server, _ := adapterkit.InstanceURL(instance)
	scopes := p.scopes(ctx, base)
	form := url.Values{"client_name": {AppName}, "redirect_uris": {redirectURI}, "scopes": {scopes}}
	if p.cfg.RedirectBase != "" {
		form.Set("website", p.cfg.RedirectBase)
	}
	var out struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	if _, err := p.http("").Form(ctx, http.MethodPost, base+"/api/v1/apps", form, &out, nil); err != nil {
		return App{}, err
	}
	if out.ClientID == "" || out.ClientSecret == "" {
		return App{}, adapterkit.Retryable("registration_failed", "the server did not return application credentials")
	}
	return App{Instance: server, ClientID: out.ClientID, ClientSecret: out.ClientSecret, Scopes: scopes}, nil
}

// AuthorizeURLFor builds the authorization URL on the app's server (PKCE S256).
func (p *Provider) AuthorizeURLFor(app App, state, codeVerifier, redirectURI string) (string, error) {
	server, err := adapterkit.InstanceURL(app.Instance)
	if err != nil {
		return "", err
	}
	q := url.Values{"response_type": {"code"}, "client_id": {app.ClientID}, "redirect_uri": {redirectURI}, "scope": {app.Scopes},
		"state": {state}, "code_challenge": {adapterkit.PKCEChallenge(codeVerifier)}, "code_challenge_method": {"S256"}}
	return server + "/oauth/authorize?" + q.Encode(), nil
}

// ExchangeFor trades the code for a token and reads the account. Mastodon tokens do not expire.
func (p *Provider) ExchangeFor(ctx context.Context, app App, code, codeVerifier, redirectURI string) (social.Credential, social.AccountInfo, error) {
	fail := func(err error) (social.Credential, social.AccountInfo, error) {
		return social.Credential{}, social.AccountInfo{}, err
	}
	base, err := p.base(app.Instance)
	if err != nil {
		return fail(err)
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {app.ClientID}, "client_secret": {app.ClientSecret},
		"redirect_uri": {redirectURI}, "code_verifier": {codeVerifier}}
	t, err := adapterkit.PostToken(ctx, p.client, base+"/oauth/token", form, nil, code, app.ClientSecret, codeVerifier)
	if err != nil {
		return fail(err)
	}
	cred := t.Credential(p.cfg.Clock())
	info, id, err := p.verify(ctx, app.Instance, cred.AccessToken)
	if err != nil {
		return fail(err)
	}
	cred.Extra = map[string]string{ExtraAccountID: id}
	c := cred
	info.Credential = &c
	return cred, info, nil
}

func (p *Provider) verify(ctx context.Context, instance, token string) (social.AccountInfo, string, error) {
	base, err := p.base(instance)
	if err != nil {
		return social.AccountInfo{}, "", err
	}
	server, _ := adapterkit.InstanceURL(instance)
	var out struct {
		ID          string `json:"id"`
		Username    string `json:"username"`
		DisplayName string `json:"display_name"`
		Avatar      string `json:"avatar"`
	}
	if _, err := p.http(token).Get(ctx, base+"/api/v1/accounts/verify_credentials", nil, &out, nil); err != nil {
		return social.AccountInfo{}, "", err
	}
	full := out.Username + "@" + strings.TrimPrefix(server, "https://")
	name := out.DisplayName
	if name == "" {
		name = out.Username
	}
	return social.AccountInfo{ExternalAccountID: full, Username: full, DisplayName: name, AvatarURL: out.Avatar, AccountType: "profile", InstanceURL: server}, out.ID, nil
}

// ValidateAccount implements social.Provider (verify_credentials).
func (p *Provider) ValidateAccount(ctx context.Context, cred social.Credential, acct social.Account) (social.AccountInfo, error) {
	info, _, err := p.verify(ctx, acct.InstanceURL, cred.AccessToken)
	if err != nil {
		return social.AccountInfo{}, err
	}
	if !strings.EqualFold(info.ExternalAccountID, acct.ExternalAccountID) {
		return social.AccountInfo{}, adapterkit.Permanent("account_mismatch", "the token belongs to another account", nil)
	}
	return info, nil
}

// Delete implements social.Deleter.
func (p *Provider) Delete(ctx context.Context, cred social.Credential, acct social.Account, externalID string) error {
	base, err := p.base(acct.InstanceURL)
	if err != nil {
		return err
	}
	_, err = p.http(cred.AccessToken).Raw(ctx, http.MethodDelete, base+"/api/v1/statuses/"+url.PathEscape(externalID), "", nil, nil, nil)
	return err
}

// DeleteComment implements social.CommentDeleter: the comment is a status of our own.
func (p *Provider) DeleteComment(ctx context.Context, cred social.Credential, acct social.Account, _, commentID string) error {
	return p.Delete(ctx, cred, acct, commentID)
}

type call struct {
	p    *Provider
	base string
	h    adapterkit.HTTP
	cred social.Credential
	req  social.PublishRequest
	st   *adapterkit.State
}

func (p *Provider) newCall(cred social.Credential, req social.PublishRequest) (*call, error) {
	base, err := p.base(req.Account.InstanceURL)
	if err != nil {
		return nil, err
	}
	return &call{p: p, base: base, h: p.http(cred.AccessToken), cred: cred, req: req, st: adapterkit.NewState(req)}, nil
}

func (c *call) text() string {
	t := c.req.Caption
	if c.req.LinkURL != "" && !strings.Contains(t, c.req.LinkURL) {
		t = strings.TrimSpace(t + "\n" + c.req.LinkURL)
	}
	return t
}

type status struct {
	ID          string `json:"id"`
	URL         string `json:"url"`
	Content     string `json:"content"`
	CreatedAt   string `json:"created_at"`
	Application struct {
		Name string `json:"name"`
	} `json:"application"`
}

// Publish implements social.Provider.
func (p *Provider) Publish(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.PublishResult, error) {
	c, err := p.newCall(cred, req)
	if err != nil {
		return social.PublishResult{}, err
	}
	if res, ok := c.st.Result(p.cfg.Clock()); ok {
		return res, nil
	}
	if err := adapterkit.Require(social.Mastodon, adapterkit.Capability(req), "text", "image", "video", "carousel"); err != nil {
		return social.PublishResult{}, err
	}
	if err := c.st.Begin(ctx, p.cfg.Clock(), c.text()); err != nil {
		return social.PublishResult{}, err
	}
	var post status
	if sent, ok := c.st.CreateSent(); ok && p.cfg.Clock().Sub(sent) >= keyWindow {
		// The server has forgotten the key: look for the status before posting again.
		var complete bool
		if post, complete, err = c.find(ctx, sent); err != nil {
			return social.PublishResult{}, adapterkit.LookupError(err)
		}
		if post.ID == "" && !complete && !c.st.ResendRequested() {
			// The server has forgotten the key and the list does not reach back far enough: sending could post twice.
			return social.PublishResult{}, &social.Error{Kind: social.Unknown, Code: social.CodeResendNeedsConfirmation,
				Message: "the status list does not reach back to the earlier attempt"}
		}
		if post.ID == "" && c.st.ResendRequested() {
			// A person chose to send again: from here on this is a first request, and the choice is used up.
			if err := c.st.ForgetCreate(ctx); err != nil {
				return social.PublishResult{}, err
			}
		}
	}
	if post.ID == "" {
		if post, err = c.create(ctx); err != nil {
			return social.PublishResult{}, err
		}
	}
	res, err := c.st.Published(ctx, p.cfg.Clock(), post.ID, post.URL)
	if err == nil && req.FirstComment != "" {
		adapterkit.FirstComment(ctx, c.st, &res, func(ctx context.Context) (string, error) {
			body := map[string]any{"status": req.FirstComment, "in_reply_to_id": post.ID}
			if v := adapterkit.OptString(req.Options, "visibility"); v != "" {
				body["visibility"] = v
			}
			reply, err := c.postStatus(ctx, body, adapterkit.UUIDFromKey(c.st.Str("idem_key")+":first_comment"))
			return reply.ID, err
		})
	}
	return res, err
}

func (c *call) postStatus(ctx context.Context, body map[string]any, key string) (status, error) {
	var out status
	if _, err := c.h.JSON(ctx, http.MethodPost, c.base+"/api/v1/statuses", body, &out, http.Header{"Idempotency-Key": {key}}); err != nil {
		return status{}, err
	}
	if out.ID == "" {
		return status{}, adapterkit.Unknown("no_status_id", "the server did not return the status")
	}
	return out, nil
}

func (c *call) create(ctx context.Context) (status, error) {
	media, err := c.media(ctx)
	if err != nil {
		return status{}, err
	}
	body := map[string]any{"status": c.text()}
	if len(media) > 0 {
		body["media_ids"] = media
	}
	for _, k := range []string{"visibility", "language", "spoiler_text"} {
		if v := adapterkit.OptString(c.req.Options, k); v != "" {
			body[k] = v
		}
	}
	if v, ok := adapterkit.OptBool(c.req.Options, "sensitive"); ok {
		body["sensitive"] = v
	}
	key := c.st.Str("idem_key")
	if key == "" {
		key = adapterkit.UUIDFromKey(c.req.IdempotencyKey)
		if err := c.st.Save(ctx, map[string]any{"idem_key": key}); err != nil {
			return status{}, err
		}
	}
	if err := c.st.Creating(ctx, c.p.cfg.Clock()); err != nil {
		return status{}, err
	}
	out, err := c.postStatus(ctx, body, key)
	if err != nil {
		return status{}, c.st.CreateFailedRepeatable(ctx, err)
	}
	return out, nil
}

// media uploads the files not uploaded by an earlier attempt and waits until each is processed.
func (c *call) media(ctx context.Context) ([]string, error) {
	ids := c.st.List("media_ids")
	for i := len(ids); i < len(c.req.Media); i++ {
		m := c.req.Media[i]
		data, err := adapterkit.ReadMedia(ctx, m, maxMedia)
		if err != nil {
			return nil, err
		}
		var fields [][2]string
		if m.AltText != "" {
			fields = append(fields, [2]string{"description", m.AltText})
		}
		ct, body, err := adapterkit.Multipart(fields, &adapterkit.FilePart{Field: "file", FileName: adapterkit.FileName(m), MimeType: adapterkit.MimeOr(m, "image/jpeg"), Data: data})
		if err != nil {
			return nil, adapterkit.Permanent("bad_request", "could not build the upload", err)
		}
		var out struct {
			ID string `json:"id"`
		}
		res, err := c.h.Raw(ctx, http.MethodPost, c.base+"/api/v2/media", ct, body, &out, nil)
		if err != nil {
			return nil, err
		}
		if out.ID == "" {
			return nil, adapterkit.Retryable("no_media_id", "the server did not return a media id")
		}
		if res.Status == http.StatusAccepted {
			if err := c.waitMedia(ctx, out.ID); err != nil {
				return nil, err
			}
		}
		ids = append(ids, out.ID)
		if err := c.st.Save(ctx, map[string]any{"media_ids": ids}); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

// waitMedia polls until GET /api/v1/media/:id answers 200 (206 means still processing).
func (c *call) waitMedia(ctx context.Context, id string) error {
	err := c.p.cfg.Poll(ctx, 2*time.Second, 5*time.Minute, func(ctx context.Context) (bool, error) {
		res, err := c.h.Get(ctx, c.base+"/api/v1/media/"+url.PathEscape(id), nil, nil, nil)
		if err != nil {
			return false, err
		}
		return res.Status == http.StatusOK, nil
	})
	if err != nil {
		// Nothing is published yet, so waiting too long is safe to retry.
		if e := social.AsError(err); e.Code == "processing_timeout" {
			e.Kind = social.Retryable
		}
	}
	return err
}

// find looks for our status among the account's newest ones. A zero status means it is not listed.
func (c *call) find(ctx context.Context, sent time.Time) (post status, complete bool, err error) {
	id := c.cred.Extra[ExtraAccountID]
	if id == "" {
		return status{}, false, adapterkit.Unknown("account_id_missing", "reconnect the account to check published statuses")
	}
	var list []status
	q := url.Values{"limit": {strconv.Itoa(40)}, "exclude_reblogs": {"true"}}
	if _, err := c.h.Get(ctx, c.base+"/api/v1/accounts/"+url.PathEscape(id)+"/statuses", q, &list, nil); err != nil {
		return status{}, false, err
	}
	reachedBack := false // the list goes back past the send time, so it covers it
	for _, s := range list {
		created, err := time.Parse(time.RFC3339Nano, s.CreatedAt)
		if err == nil && !adapterkit.InWindow(created, sent) {
			reachedBack = true
		}
		if err != nil || !adapterkit.InWindow(created, sent) || (s.Application.Name != "" && s.Application.Name != AppName) {
			continue
		}
		if adapterkit.TextMatches(adapterkit.StripHTML(s.Content), c.text()) {
			return s, true, nil
		}
	}
	return status{}, reachedBack || len(list) < 40, nil
}

// Reconcile implements social.Provider: while the server remembers the Idempotency-Key repeating is safe; afterwards
// the account's statuses are searched.
func (p *Provider) Reconcile(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.ReconcileResult, error) {
	c, err := p.newCall(cred, req)
	if err != nil {
		return social.ReconcileResult{}, err
	}
	if r, ok := c.st.Found(); ok {
		return r, nil
	}
	sent, ok := c.st.CreateSent()
	if !ok {
		return adapterkit.NotFound(), nil // nothing was sent
	}
	if p.cfg.Clock().Sub(sent) < keyWindow {
		return adapterkit.SafeToRepeat(), nil
	}
	s, complete, err := c.find(ctx, sent)
	if err != nil {
		return social.ReconcileResult{}, err
	}
	if s.ID == "" && !complete {
		return adapterkit.Inconclusive(), nil
	}
	if s.ID == "" {
		return adapterkit.NotListed(), nil
	}
	_, _ = c.st.Published(ctx, p.cfg.Clock(), s.ID, s.URL)
	created, _ := time.Parse(time.RFC3339Nano, s.CreatedAt)
	return social.ReconcileResult{Found: true, ExternalID: s.ID, URL: s.URL, Definitive: true, PublishedAt: created}, nil
}
