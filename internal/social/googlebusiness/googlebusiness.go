// Package googlebusiness publishes local posts to a Google Business Profile location
// (docs/research/line-gbp-bluesky-mastodon.md §2 and §5.2): Google OAuth, localPosts.create with a public image URL,
// status polling until LIVE (or SCHEDULED), deletion and reconciliation through localPosts.list. Video and multiple
// images are unverified and reported as not_supported.
package googlebusiness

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

// Config is the Google OAuth client used for Business Profile.
type Config = adapterkit.Config

// Scopes requested at authorization.
var Scopes = []string{"https://www.googleapis.com/auth/business.manage"}

const (
	postsHost    = "https://mybusiness.googleapis.com"
	accountsHost = "https://mybusinessaccountmanagement.googleapis.com"
	infoHost     = "https://mybusinessbusinessinformation.googleapis.com"
	oauthHost    = "https://oauth2.googleapis.com"
	// maxPages bounds every paginated listing.
	maxPages = 10
)

// Provider is the Business Profile adapter. The external account id of a location is
// "accounts/{accountId}/locations/{locationId}".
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
		client = social.NewHTTPClient(60 * time.Second)
	}
	return &Provider{cfg: cfg, client: client}
}

// Key implements social.Provider.
func (*Provider) Key() string { return social.GoogleBusiness }

func (p *Provider) v4(name string) string { return p.cfg.Host(postsHost) + "/v4/" + name }

func (p *Provider) oauth() adapterkit.GoogleOAuth {
	return adapterkit.GoogleOAuth{Config: p.cfg, Client: p.client, Scopes: Scopes,
		AuthURL: "https://accounts.google.com/o/oauth2/v2/auth", TokenURL: p.cfg.Host(oauthHost) + "/token"}
}

func (p *Provider) http(token string) adapterkit.HTTP {
	return adapterkit.HTTP{Client: p.client, Map: adapterkit.GoogleError, Secrets: []string{token, p.cfg.ClientSecret}, Header: adapterkit.Bearer(token)}
}

// AuthorizeURL implements social.OAuthConnector.
func (p *Provider) AuthorizeURL(state, codeVerifier, redirectURI string) string {
	return p.oauth().AuthorizeURL(state, codeVerifier, redirectURI)
}

// Exchange implements social.OAuthConnector: tokens, then every location the user can choose.
func (p *Provider) Exchange(ctx context.Context, code, codeVerifier, redirectURI string) (social.Credential, []social.AccountInfo, error) {
	cred, err := p.oauth().Exchange(ctx, code, codeVerifier, redirectURI)
	if err != nil {
		return social.Credential{}, nil, err
	}
	accounts, err := p.accounts(ctx, cred.AccessToken)
	if err != nil {
		return social.Credential{}, nil, err
	}
	var out []social.AccountInfo
	for _, a := range accounts {
		locations, err := p.locations(ctx, cred.AccessToken, a)
		if err != nil {
			return social.Credential{}, nil, err
		}
		for _, l := range locations {
			c := cred
			l.Credential = &c
			out = append(out, l)
		}
	}
	return cred, out, nil
}

// Refresh implements social.Refresher.
func (p *Provider) Refresh(ctx context.Context, cred social.Credential) (social.Credential, error) {
	return p.oauth().Refresh(ctx, cred)
}

// accounts returns the account resource names ("accounts/123").
func (p *Provider) accounts(ctx context.Context, token string) ([]string, error) {
	var names []string
	page := ""
	for range maxPages {
		var out struct {
			Accounts []struct {
				Name string `json:"name"`
			} `json:"accounts"`
			Next string `json:"nextPageToken"`
		}
		q := url.Values{}
		if page != "" {
			q.Set("pageToken", page)
		}
		if _, err := p.http(token).Get(ctx, p.cfg.Host(accountsHost)+"/v1/accounts", q, &out, nil); err != nil {
			return nil, err
		}
		for _, a := range out.Accounts {
			names = append(names, a.Name)
		}
		if page = out.Next; page == "" {
			break
		}
	}
	return names, nil
}

func (p *Provider) locations(ctx context.Context, token, account string) ([]social.AccountInfo, error) {
	var found []social.AccountInfo
	page := ""
	for range maxPages {
		var out struct {
			Locations []struct {
				Name  string `json:"name"`
				Title string `json:"title"`
			} `json:"locations"`
			Next string `json:"nextPageToken"`
		}
		q := url.Values{"readMask": {"name,title,storefrontAddress,metadata"}}
		if page != "" {
			q.Set("pageToken", page)
		}
		if _, err := p.http(token).Get(ctx, p.cfg.Host(infoHost)+"/v1/"+account+"/locations", q, &out, nil); err != nil {
			return nil, err
		}
		for _, l := range out.Locations {
			found = append(found, social.AccountInfo{ExternalAccountID: account + "/" + l.Name, DisplayName: l.Title, AccountType: "location"})
		}
		if page = out.Next; page == "" {
			break
		}
	}
	return found, nil
}

// ValidateAccount implements social.Provider: the location must still be listed under its account.
func (p *Provider) ValidateAccount(ctx context.Context, cred social.Credential, acct social.Account) (social.AccountInfo, error) {
	account, _, ok := strings.Cut(acct.ExternalAccountID, "/locations/")
	if !ok {
		return social.AccountInfo{}, adapterkit.Permanent("account_mismatch", "the stored location id is not valid; reconnect the location", nil)
	}
	locations, err := p.locations(ctx, cred.AccessToken, account)
	if err != nil {
		return social.AccountInfo{}, err
	}
	i := slices.IndexFunc(locations, func(a social.AccountInfo) bool { return a.ExternalAccountID == acct.ExternalAccountID })
	if i < 0 {
		return social.AccountInfo{}, adapterkit.Permanent("account_mismatch", "the Google account no longer manages this location", nil)
	}
	return locations[i], nil
}

// Delete implements social.Deleter; externalID is the local post resource name.
func (p *Provider) Delete(ctx context.Context, cred social.Credential, _ social.Account, externalID string) error {
	_, err := p.http(cred.AccessToken).Raw(ctx, http.MethodDelete, p.v4(externalID), "", nil, nil, nil)
	return err
}

type localPost struct {
	Name       string `json:"name"`
	Summary    string `json:"summary"`
	State      string `json:"state"`
	SearchURL  string `json:"searchUrl"`
	CreateTime string `json:"createTime"`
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

func (c *call) body() (map[string]any, error) {
	body := map[string]any{"summary": c.req.Caption, "topicType": "STANDARD"}
	// No guess at a language: the engine fills in the brand's when nothing was chosen.
	if lang := adapterkit.OptString(c.req.Options, "language_code"); lang != "" {
		body["languageCode"] = lang
	}
	cta := strings.ToUpper(adapterkit.OptString(c.req.Options, "cta_type"))
	link := adapterkit.OptString(c.req.Options, "cta_url")
	if link == "" {
		link = c.req.LinkURL
	}
	if cta == "" && link != "" {
		cta = "LEARN_MORE"
	}
	switch {
	case cta == "":
	case !slices.Contains([]string{"BOOK", "ORDER", "SHOP", "LEARN_MORE", "SIGN_UP", "CALL"}, cta):
		return nil, adapterkit.Permanent("cta_invalid", "unknown call-to-action type "+cta, nil)
	case cta == "CALL":
		body["callToAction"] = map[string]any{"actionType": cta}
	case link == "":
		return nil, adapterkit.Permanent("cta_url_required", "this call-to-action needs a link", nil)
	default:
		body["callToAction"] = map[string]any{"actionType": cta, "url": link}
	}
	if len(c.req.Media) > 0 {
		u, err := adapterkit.RequireURL(c.req.Media[0])
		if err != nil {
			return nil, err
		}
		body["media"] = []any{map[string]any{"mediaFormat": "PHOTO", "sourceUrl": u}}
	}
	if at, ok := adapterkit.OptTime(c.req.Options, "scheduled_publish_time"); ok {
		body["scheduledTime"] = at.Format(time.RFC3339)
	}
	return body, nil
}

// Publish implements social.Provider.
func (p *Provider) Publish(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.PublishResult, error) {
	c := p.newCall(cred, req)
	if res, ok := c.st.Result(p.cfg.Clock()); ok {
		return res, nil
	}
	if err := adapterkit.Require(social.GoogleBusiness, adapterkit.Capability(req), "text", "image"); err != nil {
		return social.PublishResult{}, err
	}
	if len(req.Media) > 1 {
		return social.PublishResult{}, adapterkit.NotSupported(social.GoogleBusiness, "carousel")
	}
	if req.Caption == "" {
		return social.PublishResult{}, adapterkit.Permanent("empty_post", "a Business Profile post needs text", nil)
	}
	if err := c.st.Begin(ctx, p.cfg.Clock(), req.Caption); err != nil {
		return social.PublishResult{}, err
	}
	name := c.st.Str("post_name")
	if sent, ok := c.st.CreateSent(); ok && name == "" {
		post, found, err := c.find(ctx, sent)
		truncated := err != nil && social.AsError(err).Code == "list_truncated"
		if err != nil && !truncated {
			return social.PublishResult{}, adapterkit.LookupError(err)
		}
		switch {
		case found:
			name = post.Name
			c.saveName(ctx, name)
		case c.st.ResendRequested():
			// A person chose to send again: from here on this is a first request, so a refusal that proves nothing was
			// sent (429) does not ask them a second time.
			if err := c.st.ForgetCreate(ctx); err != nil {
				return social.PublishResult{}, err
			}
		case truncated:
			// It may be online among the posts that were not read: sending could post twice.
			return social.PublishResult{}, adapterkit.Unknown(social.CodeResendNeedsConfirmation, "the profile has more posts than were searched for the earlier attempt")
		}
	}
	if name == "" {
		var err error
		if name, err = c.create(ctx); err != nil {
			return social.PublishResult{}, err
		}
	}
	post, err := c.wait(ctx, name)
	if err != nil {
		return social.PublishResult{}, err
	}
	res, err := c.st.Published(ctx, p.cfg.Clock(), name, post.SearchURL)
	if err == nil && req.FirstComment != "" {
		res.FirstCommentErr = adapterkit.NotSupported(social.GoogleBusiness, "first_comment")
	}
	return res, err
}

func (c *call) create(ctx context.Context) (string, error) {
	body, err := c.body()
	if err != nil {
		return "", err
	}
	if err := c.st.Creating(ctx, c.p.cfg.Clock()); err != nil {
		return "", err
	}
	var out localPost
	if _, err := c.h.JSON(ctx, http.MethodPost, c.p.v4(c.req.Account.ExternalAccountID+"/localPosts"), body, &out, nil); err != nil {
		return "", c.st.CreateFailed(ctx, err)
	}
	if out.Name == "" {
		return "", adapterkit.Unknown("no_post_name", "Google did not return the post name")
	}
	c.saveName(ctx, out.Name)
	return out.Name, nil
}

// saveName keeps the name of a post that exists. A failed write must not end the attempt, since the next one would have
// to find the post in a list that may lag: the name stays in memory and goes with the next write.
func (c *call) saveName(ctx context.Context, name string) {
	_ = c.st.Save(ctx, map[string]any{"post_name": name})
}

func (c *call) get(ctx context.Context, name string) (localPost, error) {
	var out localPost
	_, err := c.h.Get(ctx, c.p.v4(name), nil, &out, nil)
	return out, err
}

// wait polls the moderation state. A rejected post fails permanently.
func (c *call) wait(ctx context.Context, name string) (localPost, error) {
	var out localPost
	err := c.p.cfg.Poll(ctx, 30*time.Second, 5*time.Minute, func(ctx context.Context) (bool, error) {
		var err error
		if out, err = c.get(ctx, name); err != nil {
			return false, err
		}
		switch out.State {
		case "LIVE", "SCHEDULED":
			return true, nil
		case "REJECTED":
			return false, adapterkit.Permanent("post_rejected", "Google rejected the post; check it against the content policy", nil)
		}
		return false, nil
	})
	return out, err
}

// find looks for a post with our text created since the create request.
func (c *call) find(ctx context.Context, sent time.Time) (localPost, bool, error) {
	page := ""
	for range maxPages {
		var out struct {
			Posts []localPost `json:"localPosts"`
			Next  string      `json:"nextPageToken"`
		}
		q := url.Values{"pageSize": {"100"}}
		if page != "" {
			q.Set("pageToken", page)
		}
		if _, err := c.h.Get(ctx, c.p.v4(c.req.Account.ExternalAccountID+"/localPosts"), q, &out, nil); err != nil {
			return localPost{}, false, err
		}
		for _, post := range out.Posts {
			created, err := time.Parse(time.RFC3339Nano, post.CreateTime)
			if err == nil && adapterkit.InWindow(created, sent) && adapterkit.TextMatches(post.Summary, c.req.Caption) {
				return post, true, nil
			}
		}
		if page = out.Next; page == "" {
			return localPost{}, false, nil
		}
	}
	// More pages than are read: the answer is not complete.
	return localPost{}, false, adapterkit.Unknown("list_truncated", "too many recent posts to check; look at the profile before retrying")
}

// Reconcile implements social.Provider.
func (p *Provider) Reconcile(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.ReconcileResult, error) {
	c := p.newCall(cred, req)
	if r, ok := c.st.Found(); ok {
		return r, nil
	}
	// A post that exists is judged by its state, however it was found.
	answer := func(post localPost) (social.ReconcileResult, error) {
		switch post.State {
		case "LIVE", "SCHEDULED":
			_, _ = c.st.Published(ctx, p.cfg.Clock(), post.Name, post.SearchURL)
			return social.ReconcileResult{Found: true, ExternalID: post.Name, URL: post.SearchURL, Definitive: true}, nil
		case "REJECTED":
			// Retrying resumes this post (by its name or through the list), never creating another, and fails with the reason.
			return adapterkit.NotFound(), nil
		}
		// Still in review: it may go online later. Saying "not published" would use up the attempts and fail it.
		return social.ReconcileResult{}, adapterkit.Unknown("processing_timeout", "Google is still reviewing the post")
	}
	if name := c.st.Str("post_name"); name != "" {
		post, err := c.get(ctx, name)
		if err != nil {
			return social.ReconcileResult{}, err
		}
		return answer(post)
	}
	sent, ok := c.st.CreateSent()
	if !ok {
		return adapterkit.NotFound(), nil
	}
	post, ok, err := c.find(ctx, sent)
	if err != nil && social.AsError(err).Code == "list_truncated" {
		return adapterkit.Inconclusive(), nil
	}
	if err != nil {
		return social.ReconcileResult{}, err
	}
	if !ok {
		return adapterkit.NotListed(), nil
	}
	return answer(post)
}
