// Package threads publishes to Threads through graph.threads.com/v1.0 (docs/research/meta-apis.md §4 and §5.4):
// container create → poll status until FINISHED → threads_publish, text/image/video/carousel posts, first comment as
// a self reply, and reconciliation through the checkpointed container id (threads_publish with the same creation_id
// returns the existing post instead of publishing again, §5.5). Threads has no editing, scheduling, reels or stories.
package threads

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
	"github.com/kittithon-p/dream-social/internal/social/metagraph"
)

// Config is the Threads app configuration (THREADS_APP_ID / THREADS_APP_SECRET; separate from the Meta app).
type Config = adapterkit.Config

// Scopes requested at authorization (meta-apis.md §5.4).
var Scopes = []string{"threads_basic", "threads_content_publish", "threads_manage_replies", "threads_read_replies", "threads_manage_insights", "threads_delete"}

const host = "https://graph.threads.com"

// Provider is the Threads adapter.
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
		client = social.NewHTTPClient(60 * time.Second)
	}
	return &Provider{cfg: cfg, client: client}
}

// Key implements social.Provider.
func (*Provider) Key() string { return social.Threads }

// root is the unversioned host (token endpoints); api is the versioned one.
func (p *Provider) root() string { return p.cfg.Host(host) }
func (p *Provider) api() string  { return p.root() + "/" + p.cfg.VersionOr("v1.0") }

func (p *Provider) http(secrets ...string) adapterkit.HTTP {
	return adapterkit.HTTP{Client: p.client, Map: metagraph.MapError, Secrets: append(secrets, p.cfg.ClientSecret)}
}

// AuthorizeURL implements social.OAuthConnector. Threads documents no PKCE.
func (p *Provider) AuthorizeURL(state, _ /* codeVerifier */, redirectURI string) string {
	q := url.Values{"client_id": {p.cfg.ClientID}, "redirect_uri": {redirectURI}, "state": {state}, "response_type": {"code"},
		"scope": {strings.Join(Scopes, ",")}}
	return p.cfg.AuthEndpoint("https://threads.com/oauth/authorize") + "?" + q.Encode()
}

// Exchange implements social.OAuthConnector: code → short-lived token → long-lived (60 day) token → profile.
func (p *Provider) Exchange(ctx context.Context, code, _, redirectURI string) (social.Credential, []social.AccountInfo, error) {
	code = strings.TrimSuffix(code, "#_")
	form := url.Values{"client_id": {p.cfg.ClientID}, "client_secret": {p.cfg.ClientSecret}, "grant_type": {"authorization_code"},
		"redirect_uri": {redirectURI}, "code": {code}}
	var short adapterkit.Token
	if _, err := p.http(code).Form(ctx, http.MethodPost, p.root()+"/oauth/access_token", form, &short, nil); err != nil {
		return social.Credential{}, nil, err
	}
	if short.AccessToken == "" {
		return social.Credential{}, nil, adapterkit.NoTokenError()
	}
	var long adapterkit.Token
	q := url.Values{"grant_type": {"th_exchange_token"}, "client_secret": {p.cfg.ClientSecret}, "access_token": {short.AccessToken}}
	if _, err := p.http(short.AccessToken).Get(ctx, p.root()+"/access_token", q, &long, nil); err != nil {
		return social.Credential{}, nil, err
	}
	if long.AccessToken == "" {
		return social.Credential{}, nil, adapterkit.NoTokenError()
	}
	cred := long.Credential(p.cfg.Clock())
	cred.Scopes = Scopes
	info, err := p.me(ctx, cred.AccessToken)
	if err != nil {
		return social.Credential{}, nil, err
	}
	c := cred
	info.Credential = &c
	return cred, []social.AccountInfo{info}, nil
}

// Refresh implements social.Refresher (th_refresh_token: token at least 24h old and not yet expired).
func (p *Provider) Refresh(ctx context.Context, cred social.Credential) (social.Credential, error) {
	var t adapterkit.Token
	q := url.Values{"grant_type": {"th_refresh_token"}, "access_token": {cred.AccessToken}}
	if _, err := p.http(cred.AccessToken).Get(ctx, p.root()+"/refresh_access_token", q, &t, nil); err != nil {
		return social.Credential{}, err
	}
	if t.AccessToken == "" {
		return social.Credential{}, adapterkit.NoTokenError()
	}
	out := cred
	fresh := t.Credential(p.cfg.Clock())
	out.AccessToken, out.ExpiresAt = fresh.AccessToken, fresh.ExpiresAt
	return out, nil
}

func (p *Provider) me(ctx context.Context, token string) (social.AccountInfo, error) {
	var out struct {
		ID       string `json:"id"`
		Username string `json:"username"`
		Name     string `json:"name"`
		Picture  string `json:"threads_profile_picture_url"`
	}
	q := url.Values{"fields": {"id,username,name,threads_profile_picture_url"}, "access_token": {token}}
	if _, err := p.http(token).Get(ctx, p.api()+"/me", q, &out, nil); err != nil {
		return social.AccountInfo{}, err
	}
	name := out.Name
	if name == "" {
		name = out.Username
	}
	return social.AccountInfo{ExternalAccountID: out.ID, Username: out.Username, DisplayName: name, AvatarURL: out.Picture, AccountType: "profile"}, nil
}

// ValidateAccount implements social.Provider (GET /me).
func (p *Provider) ValidateAccount(ctx context.Context, cred social.Credential, _ social.Account) (social.AccountInfo, error) {
	return p.me(ctx, cred.AccessToken)
}

// Delete implements social.Deleter (DELETE /{threads-media-id}, needs threads_delete).
func (p *Provider) Delete(ctx context.Context, cred social.Credential, _ social.Account, externalID string) error {
	q := url.Values{"access_token": {cred.AccessToken}}
	_, err := p.http(cred.AccessToken).Raw(ctx, http.MethodDelete, p.api()+"/"+url.PathEscape(externalID)+"?"+q.Encode(), "", nil, nil, nil)
	return err
}

// DeleteComment implements social.CommentDeleter: the comment is a Threads post of our own (DELETE /{threads-media-id}).
func (p *Provider) DeleteComment(ctx context.Context, cred social.Credential, acct social.Account, _, commentID string) error {
	return p.Delete(ctx, cred, acct, commentID)
}

type call struct {
	p     *Provider
	h     adapterkit.HTTP
	token string
	req   social.PublishRequest
	st    *adapterkit.State
	uid   string
}

func (p *Provider) newCall(cred social.Credential, req social.PublishRequest) *call {
	return &call{p: p, h: p.http(cred.AccessToken), token: cred.AccessToken, req: req, st: adapterkit.NewState(req), uid: req.Account.ExternalAccountID}
}

// Publish implements social.Provider.
func (p *Provider) Publish(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.PublishResult, error) {
	c := p.newCall(cred, req)
	if res, ok := c.st.Result(p.cfg.Clock()); ok {
		return res, nil
	}
	capability := adapterkit.Capability(req)
	if err := adapterkit.Require(social.Threads, capability, "text", "image", "video", "carousel"); err != nil {
		return social.PublishResult{}, err
	}
	if err := c.st.Begin(ctx, p.cfg.Clock(), req.Caption); err != nil {
		return social.PublishResult{}, err
	}
	container := c.st.Str("container_id")
	if container == "" {
		if err := c.preflight(ctx); err != nil {
			return social.PublishResult{}, err
		}
		var err error
		if container, err = c.createContainer(ctx, capability); err != nil {
			return social.PublishResult{}, err
		}
	}
	id, err := c.publishContainer(ctx, container, "container_id", "children")
	if err != nil {
		return social.PublishResult{}, err
	}
	res, err := c.st.Published(ctx, p.cfg.Clock(), id, "")
	if err != nil {
		return res, err
	}
	if link := c.permalink(ctx, id); link != "" {
		res.URL = link
		_ = c.st.Save(ctx, map[string]any{adapterkit.KeyPostURL: link})
	}
	if req.FirstComment != "" {
		adapterkit.FirstComment(ctx, c.st, &res, func(ctx context.Context) (string, error) { return c.reply(ctx, id) })
	}
	return res, nil
}

// publishContainer waits until the container is ready and publishes it. A PUBLISHED container is published again on
// purpose: Threads answers with the id of the existing post.
func (c *call) publishContainer(ctx context.Context, container string, stateKeys ...string) (string, error) {
	if err := c.waitFinished(ctx, container, stateKeys...); err != nil {
		return "", err
	}
	return c.threadsPublish(ctx, container)
}

func (c *call) threadsPublish(ctx context.Context, container string) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	form := url.Values{"creation_id": {container}, "access_token": {c.token}}
	if _, err := c.h.Form(ctx, http.MethodPost, c.p.api()+"/"+c.uid+"/threads_publish", form, &out, nil); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", adapterkit.Unknown("no_post_id", "Threads did not return a post id")
	}
	return out.ID, nil
}

func (c *call) permalink(ctx context.Context, id string) string {
	var out struct {
		Permalink string `json:"permalink"`
	}
	q := url.Values{"fields": {"id,permalink"}, "access_token": {c.token}}
	if _, err := c.h.Get(ctx, c.p.api()+"/"+id, q, &out, nil); err != nil {
		return ""
	}
	return out.Permalink
}

// reply posts the first comment as a reply to our own post; its container is checkpointed so a retry republishes the
// same container.
func (c *call) reply(ctx context.Context, postID string) (string, error) {
	container := c.st.Str("reply_container_id")
	if container == "" {
		form := url.Values{"media_type": {"TEXT"}, "text": {c.req.FirstComment}, "reply_to_id": {postID}}
		var err error
		if container, err = c.create(ctx, "me", form); err != nil {
			return "", err
		}
		if err := c.st.Save(ctx, map[string]any{"reply_container_id": container}); err != nil {
			return "", err
		}
	}
	return c.publishContainer(ctx, container, "reply_container_id")
}

// preflight reads threads_publishing_limit (250 posts per 24h).
func (c *call) preflight(ctx context.Context) error {
	var out struct {
		Data []struct {
			QuotaUsage int `json:"quota_usage"`
			Config     struct {
				QuotaTotal int `json:"quota_total"`
			} `json:"config"`
		} `json:"data"`
	}
	q := url.Values{"fields": {"quota_usage,config"}, "access_token": {c.token}}
	if _, err := c.h.Get(ctx, c.p.api()+"/"+c.uid+"/threads_publishing_limit", q, &out, nil); err != nil {
		return err
	}
	if len(out.Data) > 0 && out.Data[0].Config.QuotaTotal > 0 && out.Data[0].QuotaUsage >= out.Data[0].Config.QuotaTotal {
		return &social.Error{Kind: social.RateLimited, Code: "publishing_limit_reached", RetryAfter: time.Hour,
			Message: "Threads publishing limit reached (" + strconv.Itoa(out.Data[0].Config.QuotaTotal) + " posts per 24 hours)"}
	}
	return nil
}

func (c *call) create(ctx context.Context, owner string, form url.Values) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	form.Set("access_token", c.token)
	if _, err := c.h.Form(ctx, http.MethodPost, c.p.api()+"/"+owner+"/threads", form, &out, nil); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", adapterkit.Retryable("no_container_id", "Threads did not return a container id")
	}
	return out.ID, nil
}

func mediaForm(m social.Media) (url.Values, error) {
	u, err := adapterkit.RequireURL(m)
	if err != nil {
		return nil, err
	}
	form := url.Values{}
	if m.Kind == "video" {
		form.Set("media_type", "VIDEO")
		form.Set("video_url", u)
	} else {
		form.Set("media_type", "IMAGE")
		form.Set("image_url", u)
	}
	if m.AltText != "" {
		form.Set("alt_text", m.AltText)
	}
	return form, nil
}

func (c *call) createContainer(ctx context.Context, capability string) (string, error) {
	var form url.Values
	var err error
	switch capability {
	case "text":
		form = url.Values{"media_type": {"TEXT"}}
		// A link in the text gets its card from Threads by itself.
		if c.req.LinkURL != "" && !strings.Contains(c.req.Caption, c.req.LinkURL) {
			form.Set("link_attachment", c.req.LinkURL)
		}
	case "carousel":
		form, err = c.carousel(ctx)
	default:
		if len(c.req.Media) == 0 {
			return "", adapterkit.Permanent("media_required", "this format needs a media file", nil)
		}
		form, err = mediaForm(c.req.Media[0])
	}
	if err != nil {
		return "", err
	}
	if c.req.Caption != "" {
		form.Set("text", c.req.Caption)
	}
	for _, k := range []string{"topic_tag", "reply_control"} {
		if v := adapterkit.OptString(c.req.Options, k); v != "" {
			form.Set(k, v)
		}
	}
	id, err := c.create(ctx, c.uid, form)
	if err != nil {
		return "", err
	}
	return id, c.st.Save(ctx, map[string]any{"container_id": id})
}

func (c *call) carousel(ctx context.Context) (url.Values, error) {
	if len(c.req.Media) < 2 || len(c.req.Media) > 20 {
		return nil, adapterkit.Permanent("carousel_size", "a Threads carousel needs 2 to 20 items", nil)
	}
	children := c.st.List("children")
	for i := len(children); i < len(c.req.Media); i++ {
		form, err := mediaForm(c.req.Media[i])
		if err != nil {
			return nil, err
		}
		form.Set("is_carousel_item", "true")
		id, err := c.create(ctx, c.uid, form)
		if err != nil {
			return nil, err
		}
		children = append(children, id)
		if err := c.st.Save(ctx, map[string]any{"children": children}); err != nil {
			return nil, err
		}
	}
	for _, id := range children {
		if err := c.waitFinished(ctx, id, "children"); err != nil {
			return nil, err
		}
	}
	return url.Values{"media_type": {"CAROUSEL"}, "children": {strings.Join(children, ",")}}, nil
}

func (c *call) status(ctx context.Context, id string) (status, detail string, err error) {
	var out struct {
		Status string `json:"status"`
		Error  string `json:"error_message"`
	}
	q := url.Values{"fields": {"status,error_message"}, "access_token": {c.token}}
	_, err = c.h.Get(ctx, c.p.api()+"/"+id, q, &out, nil)
	return out.Status, out.Error, err
}

// waitFinished polls a container until FINISHED (or PUBLISHED). ERROR fails permanently; EXPIRED forgets stateKeys so
// the next attempt creates new containers.
func (c *call) waitFinished(ctx context.Context, id string, stateKeys ...string) error {
	return c.p.cfg.Poll(ctx, 5*time.Second, 5*time.Minute, func(ctx context.Context) (bool, error) {
		status, detail, err := c.status(ctx, id)
		if err != nil {
			return false, err
		}
		switch status {
		case "FINISHED", "PUBLISHED":
			return true, nil
		case "ERROR":
			return false, adapterkit.Permanent("container_error", "Threads could not process the post: "+detail, nil)
		case "EXPIRED":
			_ = c.st.Delete(ctx, stateKeys...)
			return false, adapterkit.Retryable("container_expired", "the Threads container expired; a new one will be created")
		}
		return false, nil
	})
}

// Reconcile implements social.Provider: a PUBLISHED container is published again to learn the id of the existing
// post; any other status means nothing was published.
func (p *Provider) Reconcile(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.ReconcileResult, error) {
	c := p.newCall(cred, req)
	if r, ok := c.st.Found(); ok {
		return r, nil
	}
	container := c.st.Str("container_id")
	if container == "" {
		return adapterkit.NotFound(), nil // containers never publish by themselves
	}
	status, _, err := c.status(ctx, container)
	if err != nil {
		return social.ReconcileResult{}, err
	}
	if status != "PUBLISHED" {
		return adapterkit.NotFound(), nil
	}
	id, err := c.threadsPublish(ctx, container)
	if err != nil {
		return social.ReconcileResult{}, err
	}
	link := c.permalink(ctx, id)
	_, _ = c.st.Published(ctx, p.cfg.Clock(), id, link)
	return social.ReconcileResult{Found: true, ExternalID: id, URL: link, Definitive: true}, nil
}
