// Package instagram publishes to Instagram professional accounts through the Instagram Platform on
// graph.facebook.com (Facebook Login / Unified Login setups, docs/research/meta-apis.md §3 and §5.3): container
// create → poll status_code until FINISHED → media_publish, carousels (children with is_carousel_item), Reels and
// Stories, the content_publishing_limit pre-flight, first comment through /comments, and reconciliation through the
// checkpointed container id (§5.5). Instagram has no text-only posts.
package instagram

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

// Config is the Meta app configuration (META_APP_ID / META_APP_SECRET / META_GRAPH_VERSION; optional
// Extra["config_id"] for Unified Login / Facebook Login for Business).
type Config = adapterkit.Config

// Scopes requested with Facebook Login (meta-apis.md §3.6).
var Scopes = []string{"instagram_basic", "instagram_content_publish", "instagram_manage_comments", "instagram_manage_insights", "pages_show_list", "pages_read_engagement", "business_management"}

// Provider is the Instagram adapter.
type Provider struct {
	cfg    Config
	client *http.Client
}

// New builds the adapter.
func New(cfg Config, client *http.Client) *Provider {
	if client == nil {
		client = social.NewHTTPClient(120 * time.Second)
	}
	return &Provider{cfg: cfg, client: client}
}

// Key implements social.Provider.
func (*Provider) Key() string { return social.Instagram }

func (p *Provider) version() string { return p.cfg.VersionOr("v27.0") }

func (p *Provider) graph() metagraph.Graph {
	return metagraph.Graph{Base: p.cfg.Host("https://graph.facebook.com") + "/" + p.version(), AppID: p.cfg.ClientID, AppSecret: p.cfg.ClientSecret,
		Client: p.client, Now: p.cfg.Now}
}

// AuthorizeURL implements social.OAuthConnector (Facebook Login dialog; config_id replaces scope for Unified Login).
func (p *Provider) AuthorizeURL(state, _ /* codeVerifier */, redirectURI string) string {
	q := url.Values{"client_id": {p.cfg.ClientID}, "redirect_uri": {redirectURI}, "state": {state}, "response_type": {"code"},
		"auth_type": {"rerequest"}} // ask again for what was declined before
	if id := p.cfg.Extra["config_id"]; id != "" {
		q.Set("config_id", id)
	} else {
		q.Set("scope", strings.Join(Scopes, ","))
	}
	return p.cfg.AuthEndpoint("https://www.facebook.com/"+p.version()+"/dialog/oauth") + "?" + q.Encode()
}

// Exchange implements social.OAuthConnector: long-lived user token → Pages → each Page's
// instagram_business_account, connected with the Page token (which does not expire).
func (p *Provider) Exchange(ctx context.Context, code, _, redirectURI string) (social.Credential, []social.AccountInfo, error) {
	g := p.graph()
	user, err := g.ExchangeCode(ctx, code, redirectURI)
	if err != nil {
		return social.Credential{}, nil, err
	}
	pages, err := g.Pages(ctx, user.AccessToken)
	if err != nil {
		return social.Credential{}, nil, err
	}
	if len(pages) == 0 {
		return social.Credential{}, nil, g.NoPagesError(ctx, user.AccessToken)
	}
	var out []social.AccountInfo
	for _, pg := range pages {
		var node struct {
			IG struct {
				ID string `json:"id"`
			} `json:"instagram_business_account"`
		}
		token := pg.AccessToken
		if token == "" {
			token = user.AccessToken
		}
		if _, err := g.HTTP(token).Get(ctx, g.URL("/"+pg.ID), g.Auth(url.Values{"fields": {"instagram_business_account"}}, token), &node, nil); err != nil {
			return social.Credential{}, nil, err
		}
		if node.IG.ID == "" {
			continue
		}
		cred := social.Credential{AccessToken: token, Scopes: user.Scopes, Extra: map[string]string{"page_id": pg.ID}}
		out = append(out, social.AccountInfo{ExternalAccountID: node.IG.ID, DisplayName: pg.Name, AccountType: "business", Credential: &cred})
	}
	if len(out) == 0 {
		return social.Credential{}, nil, adapterkit.Permanent(metagraph.NoInstagram, "no Page has a professional Instagram account", nil)
	}
	return user, out, nil
}

// ValidateAccount implements social.Provider (GET /{ig-id}?fields=id,username).
func (p *Provider) ValidateAccount(ctx context.Context, cred social.Credential, acct social.Account) (social.AccountInfo, error) {
	g := p.graph()
	var out struct {
		ID       string `json:"id"`
		Username string `json:"username"`
	}
	if _, err := g.HTTP(cred.AccessToken).Get(ctx, g.URL("/"+acct.ExternalAccountID), g.Auth(url.Values{"fields": {"id,username"}}, cred.AccessToken), &out, nil); err != nil {
		return social.AccountInfo{}, err
	}
	return social.AccountInfo{ExternalAccountID: out.ID, Username: out.Username, AccountType: "business"}, nil
}

// Delete implements social.Deleter (DELETE /{ig-media-id}: Facebook Login setup with instagram_manage_contents only).
func (p *Provider) Delete(ctx context.Context, cred social.Credential, _ social.Account, externalID string) error {
	return p.graph().Delete(ctx, cred.AccessToken, externalID)
}

// DeleteComment implements social.CommentDeleter: DELETE /{ig-comment-id}, for comments on our own media
// (https://developers.facebook.com/docs/instagram-platform/instagram-graph-api/reference/ig-comment).
func (p *Provider) DeleteComment(ctx context.Context, cred social.Credential, acct social.Account, _, commentID string) error {
	return p.Delete(ctx, cred, acct, commentID)
}

type call struct {
	p     *Provider
	g     metagraph.Graph
	h     adapterkit.HTTP
	token string
	req   social.PublishRequest
	st    *adapterkit.State
	ig    string
}

func (p *Provider) newCall(cred social.Credential, req social.PublishRequest) *call {
	g := p.graph()
	return &call{p: p, g: g, h: g.HTTP(cred.AccessToken), token: cred.AccessToken, req: req, st: adapterkit.NewState(req), ig: req.Account.ExternalAccountID}
}

// Publish implements social.Provider.
func (p *Provider) Publish(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.PublishResult, error) {
	c := p.newCall(cred, req)
	if res, ok := c.st.Result(p.cfg.Clock()); ok {
		return res, nil
	}
	capability := adapterkit.Capability(req)
	if err := adapterkit.Require(social.Instagram, capability, "image", "video", "carousel", "reels_short", "stories"); err != nil {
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
	status, err := c.waitFinished(ctx, container)
	if err != nil {
		return social.PublishResult{}, err
	}
	if status == "PUBLISHED" {
		// An earlier attempt published it but its response was lost: find the media instead of publishing again.
		r, err := c.findMedia(ctx, capability)
		if err != nil {
			return social.PublishResult{}, err
		}
		if !r.Found {
			return social.PublishResult{}, adapterkit.Unknown("published_not_located", "the container is published but the media could not be located yet")
		}
		return c.st.Published(ctx, p.cfg.Clock(), r.ExternalID, r.URL)
	}
	var out struct {
		ID string `json:"id"`
	}
	if _, err := c.h.Form(ctx, http.MethodPost, c.g.URL("/"+c.ig+"/media_publish"), c.g.Auth(url.Values{"creation_id": {container}}, c.token), &out, nil); err != nil {
		return social.PublishResult{}, adapterkit.NonRepeatable(err)
	}
	res, err := c.st.Published(ctx, p.cfg.Clock(), out.ID, "")
	if err != nil {
		return res, err
	}
	var info struct {
		Permalink string `json:"permalink"`
	}
	if _, err := c.h.Get(ctx, c.g.URL("/"+out.ID), c.g.Auth(url.Values{"fields": {"id,permalink"}}, c.token), &info, nil); err == nil && info.Permalink != "" {
		res.URL = info.Permalink
		_ = c.st.Save(ctx, map[string]any{adapterkit.KeyPostURL: info.Permalink})
	}
	if req.FirstComment != "" && capability != "stories" {
		adapterkit.FirstComment(ctx, c.st, &res, func(ctx context.Context) (string, error) {
			return c.g.Comment(ctx, c.token, out.ID, req.FirstComment)
		})
	}
	return res, nil
}

// preflight reads content_publishing_limit (the documented quota is 50 or 100 per 24h; read it at runtime).
func (c *call) preflight(ctx context.Context) error {
	var out struct {
		Data []struct {
			QuotaUsage int `json:"quota_usage"`
			Config     struct {
				QuotaTotal    int `json:"quota_total"`
				QuotaDuration int `json:"quota_duration"`
			} `json:"config"`
		} `json:"data"`
	}
	if _, err := c.h.Get(ctx, c.g.URL("/"+c.ig+"/content_publishing_limit"), c.g.Auth(url.Values{"fields": {"config,quota_usage"}}, c.token), &out, nil); err != nil {
		return err
	}
	if len(out.Data) > 0 && out.Data[0].Config.QuotaTotal > 0 && out.Data[0].QuotaUsage >= out.Data[0].Config.QuotaTotal {
		return &social.Error{Kind: social.RateLimited, Code: "publishing_limit_reached", RetryAfter: time.Hour,
			Message: "Instagram content publishing limit reached (" + strconv.Itoa(out.Data[0].Config.QuotaTotal) + " posts per 24 hours)"}
	}
	return nil
}

func (c *call) create(ctx context.Context, form url.Values) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	if _, err := c.h.Form(ctx, http.MethodPost, c.g.URL("/"+c.ig+"/media"), c.g.Auth(form, c.token), &out, nil); err != nil {
		return "", err
	}
	return out.ID, nil
}

func (c *call) mediaForm(m social.Media, mediaType string) (url.Values, error) {
	u, err := adapterkit.RequireURL(m)
	if err != nil {
		return nil, err
	}
	form := url.Values{}
	if mediaType != "" {
		form.Set("media_type", mediaType)
	}
	if m.Kind == "video" {
		form.Set("video_url", u)
	} else {
		form.Set("image_url", u)
		if m.AltText != "" && mediaType == "" {
			form.Set("alt_text", m.AltText)
		}
	}
	return form, nil
}

func (c *call) createContainer(ctx context.Context, capability string) (string, error) {
	var form url.Values
	var err error
	switch capability {
	case "image":
		form, err = c.mediaForm(c.req.Media[0], "")
	case "video", "reels_short":
		form, err = c.mediaForm(c.req.Media[0], "REELS")
		if err == nil {
			if v, ok := adapterkit.OptBool(c.req.Options, "share_to_feed"); ok {
				form.Set("share_to_feed", strconv.FormatBool(v))
			}
			if u := adapterkit.OptString(c.req.Options, "cover_url"); u != "" {
				form.Set("cover_url", u)
			}
		}
	case "stories":
		form, err = c.mediaForm(c.req.Media[0], "STORIES")
	case "carousel":
		form, err = c.carousel(ctx)
	}
	if err != nil {
		return "", err
	}
	if c.req.Caption != "" && capability != "stories" {
		form.Set("caption", c.req.Caption)
	}
	id, err := c.create(ctx, form)
	if err != nil {
		return "", err
	}
	return id, c.st.Save(ctx, map[string]any{"container_id": id})
}

func (c *call) carousel(ctx context.Context) (url.Values, error) {
	if len(c.req.Media) < 2 || len(c.req.Media) > 20 {
		return nil, adapterkit.Permanent("carousel_size", "an Instagram carousel needs 2 to 20 items", nil)
	}
	children := c.st.List("children")
	for i := len(children); i < len(c.req.Media); i++ {
		m := c.req.Media[i]
		mt := ""
		if m.Kind == "video" {
			mt = "VIDEO"
		}
		form, err := c.mediaForm(m, mt)
		if err != nil {
			return nil, err
		}
		form.Set("is_carousel_item", "true")
		id, err := c.create(ctx, form)
		if err != nil {
			return nil, err
		}
		children = append(children, id)
		if err := c.st.Save(ctx, map[string]any{"children": children}); err != nil {
			return nil, err
		}
	}
	for _, id := range children {
		if _, err := c.waitFinished(ctx, id); err != nil {
			return nil, err
		}
	}
	return url.Values{"media_type": {"CAROUSEL"}, "children": {strings.Join(children, ",")}}, nil
}

func (c *call) containerStatus(ctx context.Context, id string) (code, detail string, err error) {
	var out struct {
		StatusCode string `json:"status_code"`
		Status     string `json:"status"`
	}
	_, err = c.h.Get(ctx, c.g.URL("/"+id), c.g.Auth(url.Values{"fields": {"status_code,status"}}, c.token), &out, nil)
	return out.StatusCode, out.Status, err
}

// waitFinished polls a container until FINISHED (or PUBLISHED). ERROR fails permanently; EXPIRED forgets the
// container so the next attempt creates a new one.
func (c *call) waitFinished(ctx context.Context, id string) (string, error) {
	var final string
	err := c.p.cfg.Poll(ctx, 5*time.Second, 5*time.Minute, func(ctx context.Context) (bool, error) {
		code, detail, err := c.containerStatus(ctx, id)
		if err != nil {
			return false, err
		}
		switch code {
		case "FINISHED", "PUBLISHED":
			final = code
			return true, nil
		case "ERROR":
			return false, adapterkit.Permanent("container_error", "Instagram could not process the media: "+detail, nil)
		case "EXPIRED":
			_ = c.st.Delete(ctx, "container_id", "children")
			return false, adapterkit.Retryable("container_expired", "the Instagram container expired; a new one will be created")
		}
		return false, nil
	})
	return final, err
}

// findMedia lists recent media (or stories) and matches the caption hash and time window.
func (c *call) findMedia(ctx context.Context, capability string) (social.ReconcileResult, error) {
	started, ok := c.st.StartedAt()
	if !ok {
		return adapterkit.Inconclusive(), nil
	}
	edge := "/media"
	q := url.Values{"fields": {"id,caption,timestamp,permalink,media_product_type"}, "since": {strconv.FormatInt(started.Add(-time.Minute).Unix(), 10)}}
	if capability == "stories" {
		edge = "/stories"
		q.Del("since")
	}
	var list struct {
		Data []struct {
			ID        string `json:"id"`
			Caption   string `json:"caption"`
			Timestamp string `json:"timestamp"`
			Permalink string `json:"permalink"`
		} `json:"data"`
	}
	if _, err := c.h.Get(ctx, c.g.URL("/"+c.ig+edge), c.g.Auth(q, c.token), &list, nil); err != nil {
		return social.ReconcileResult{}, err
	}
	for _, it := range list.Data {
		ts, ok := metagraph.ParseTime(it.Timestamp)
		if !ok || !adapterkit.InWindow(ts, started) {
			continue
		}
		if capability == "stories" || adapterkit.TextMatches(it.Caption, c.req.Caption) {
			return social.ReconcileResult{Found: true, ExternalID: it.ID, URL: it.Permalink, Definitive: true, PublishedAt: ts}, nil
		}
	}
	return adapterkit.Inconclusive(), nil
}

// Reconcile implements social.Provider: FINISHED/IN_PROGRESS containers were not published (retry resumes them),
// PUBLISHED containers are matched against recent media.
func (p *Provider) Reconcile(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.ReconcileResult, error) {
	c := p.newCall(cred, req)
	if r, ok := c.st.Found(); ok {
		return r, nil
	}
	container := c.st.Str("container_id")
	if container == "" {
		return adapterkit.NotFound(), nil // containers never publish by themselves
	}
	code, _, err := c.containerStatus(ctx, container)
	if err != nil {
		return social.ReconcileResult{}, err
	}
	if code != "PUBLISHED" {
		return adapterkit.NotFound(), nil
	}
	return c.findMedia(ctx, adapterkit.Capability(req))
}
