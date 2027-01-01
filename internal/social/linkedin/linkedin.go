// Package linkedin publishes to LinkedIn company Pages through the versioned Posts API
// (docs/research/x-tiktok-youtube-linkedin-pinterest.md §4 and §7.5): 3-legged OAuth, image and multi-part video
// upload, POST /rest/posts, first comment, deletion and reconciliation through the author finder. Personal profiles
// are not connected: reading their posts needs r_member_social, which LinkedIn no longer grants.
package linkedin

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
)

// Config is the LinkedIn app configuration (LINKEDIN_CLIENT_ID / LINKEDIN_CLIENT_SECRET / LINKEDIN_VERSION).
type Config = adapterkit.Config

// Scopes requested at authorization (Page posting, reading and comments).
var Scopes = []string{"w_organization_social", "r_organization_social", "rw_organization_admin", "w_organization_social_feed"}

const (
	apiHost   = "https://api.linkedin.com"
	oauthHost = "https://www.linkedin.com"
	// maxVideo is the documented spec limit (the schema allows more; the lower value is the safe one).
	maxVideo = 500 << 20
	maxImage = 40 << 20
)

var publishingRoles = []string{"ADMINISTRATOR", "CONTENT_ADMIN", "DIRECT_SPONSORED_CONTENT_POSTER"}

// Provider is the LinkedIn adapter. External account ids are organization URNs.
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
func (*Provider) Key() string { return social.LinkedIn }

func (p *Provider) rest(path string) string { return p.cfg.Host(apiHost) + "/rest" + path }

func (p *Provider) http(token string, secrets ...string) adapterkit.HTTP {
	h := adapterkit.Bearer(token)
	h.Set("Linkedin-Version", p.cfg.VersionOr("202611"))
	h.Set("X-Restli-Protocol-Version", "2.0.0")
	return adapterkit.HTTP{Client: p.client, Secrets: append(secrets, token, p.cfg.ClientSecret), Header: h}
}

// AuthorizeURL implements social.OAuthConnector (LinkedIn documents no PKCE for the 3-legged flow).
func (p *Provider) AuthorizeURL(state, _ /* codeVerifier */, redirectURI string) string {
	q := url.Values{"response_type": {"code"}, "client_id": {p.cfg.ClientID}, "redirect_uri": {redirectURI}, "state": {state},
		"scope": {strings.Join(Scopes, " ")}}
	return p.cfg.AuthEndpoint(oauthHost+"/oauth/v2/authorization") + "?" + q.Encode()
}

func (p *Provider) token(ctx context.Context, form url.Values, secret string) (adapterkit.Token, error) {
	form.Set("client_id", p.cfg.ClientID)
	form.Set("client_secret", p.cfg.ClientSecret)
	return adapterkit.PostToken(ctx, p.client, p.cfg.Host(oauthHost)+"/oauth/v2/accessToken", form, nil, secret, p.cfg.ClientSecret)
}

// Exchange implements social.OAuthConnector: token, then the Pages the member may publish on.
func (p *Provider) Exchange(ctx context.Context, code, _, redirectURI string) (social.Credential, []social.AccountInfo, error) {
	t, err := p.token(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectURI}}, code)
	if err != nil {
		return social.Credential{}, nil, err
	}
	cred := t.Credential(p.cfg.Clock())
	pages, err := p.pages(ctx, cred.AccessToken)
	if err != nil {
		return social.Credential{}, nil, err
	}
	for i := range pages {
		c := cred
		pages[i].Credential = &c
	}
	return cred, pages, nil
}

// Refresh implements social.Refresher. Only approved partners receive refresh tokens.
func (p *Provider) Refresh(ctx context.Context, cred social.Credential) (social.Credential, error) {
	if cred.RefreshToken == "" {
		return social.Credential{}, &social.Error{Kind: social.AuthExpired, Code: "no_refresh_token", Message: "reconnect the LinkedIn Page"}
	}
	t, err := p.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {cred.RefreshToken}}, cred.RefreshToken)
	if err != nil {
		return social.Credential{}, err
	}
	return adapterkit.Renewed(cred, t, p.cfg.Clock()), nil
}

func (p *Provider) pages(ctx context.Context, token string) ([]social.AccountInfo, error) {
	var out struct {
		Elements []struct {
			Organization string `json:"organization"`
			Role         string `json:"role"`
			State        string `json:"state"`
		} `json:"elements"`
	}
	if _, err := p.http(token).Get(ctx, p.rest("/organizationAcls"), url.Values{"q": {"roleAssignee"}}, &out, nil); err != nil {
		return nil, err
	}
	var pages []social.AccountInfo
	for _, e := range out.Elements {
		if e.State != "APPROVED" || !slices.Contains(publishingRoles, e.Role) {
			continue
		}
		pages = append(pages, social.AccountInfo{ExternalAccountID: e.Organization, DisplayName: p.pageName(ctx, token, e.Organization), AccountType: "organization"})
	}
	return pages, nil
}

// pageName reads the Page's localizedName (organization lookup API), falling back to its id.
func (p *Provider) pageName(ctx context.Context, token, urn string) string {
	id := urn[strings.LastIndex(urn, ":")+1:]
	var out struct {
		Name string `json:"localizedName"`
	}
	if _, err := p.http(token).Get(ctx, p.rest("/organizations/"+url.PathEscape(id)), nil, &out, nil); err != nil || out.Name == "" {
		return "LinkedIn Page " + id
	}
	return out.Name
}

// ValidateAccount implements social.Provider (the member must still hold a publishing role on the Page).
func (p *Provider) ValidateAccount(ctx context.Context, cred social.Credential, acct social.Account) (social.AccountInfo, error) {
	pages, err := p.pages(ctx, cred.AccessToken)
	if err != nil {
		return social.AccountInfo{}, err
	}
	i := slices.IndexFunc(pages, func(a social.AccountInfo) bool { return a.ExternalAccountID == acct.ExternalAccountID })
	if i < 0 {
		return social.AccountInfo{}, adapterkit.Permanent("account_mismatch", "no publishing role on this LinkedIn Page any more", nil)
	}
	return pages[i], nil
}

// Delete implements social.Deleter.
func (p *Provider) Delete(ctx context.Context, cred social.Credential, _ social.Account, externalID string) error {
	_, err := p.http(cred.AccessToken).Raw(ctx, http.MethodDelete, p.rest("/posts/"+url.QueryEscape(externalID)), "", nil, nil,
		http.Header{"X-RestLi-Method": {"DELETE"}})
	return err
}

// DeleteComment implements social.CommentDeleter: DELETE /rest/socialActions/{post}/comments/{id}?actor=
// (https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/comments-api).
func (p *Provider) DeleteComment(ctx context.Context, cred social.Credential, acct social.Account, postURN, commentID string) error {
	path := "/socialActions/" + url.QueryEscape(postURN) + "/comments/" + url.PathEscape(commentID) + "?actor=" + url.QueryEscape(acct.ExternalAccountID)
	_, err := p.http(cred.AccessToken).Raw(ctx, http.MethodDelete, p.rest(path), "", nil, nil, nil)
	return err
}

type call struct {
	p     *Provider
	token string
	req   social.PublishRequest
	st    *adapterkit.State
}

func (p *Provider) newCall(cred social.Credential, req social.PublishRequest) *call {
	return &call{p: p, token: cred.AccessToken, req: req, st: adapterkit.NewState(req)}
}

func (c *call) owner() string { return c.req.Account.ExternalAccountID }

func (c *call) commentary() string {
	t := c.req.Caption
	if c.req.LinkURL != "" && !strings.Contains(t, c.req.LinkURL) {
		t = strings.TrimSpace(t + "\n" + c.req.LinkURL)
	}
	return t
}

func postURL(urn string) string { return "https://www.linkedin.com/feed/update/" + urn + "/" }

// Publish implements social.Provider.
func (p *Provider) Publish(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.PublishResult, error) {
	c := p.newCall(cred, req)
	if res, ok := c.st.Result(p.cfg.Clock()); ok {
		return res, nil
	}
	capability := adapterkit.Capability(req)
	if err := adapterkit.Require(social.LinkedIn, capability, "text", "image", "video", "carousel"); err != nil {
		return social.PublishResult{}, err
	}
	if capability == "carousel" {
		images := !slices.ContainsFunc(req.Media, func(m social.Media) bool { return m.Kind != "image" })
		if len(req.Media) < 2 || len(req.Media) > 20 || !images {
			return social.PublishResult{}, adapterkit.Permanent("multi_image_invalid", "a LinkedIn multi-image post takes 2 to 20 images", nil)
		}
	}
	if err := c.st.Begin(ctx, p.cfg.Clock(), c.commentary()); err != nil {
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
		if id, err = c.create(ctx, capability); err != nil {
			return social.PublishResult{}, err
		}
	}
	res, err := c.st.Published(ctx, p.cfg.Clock(), id, postURL(id))
	if err == nil && req.FirstComment != "" {
		adapterkit.FirstComment(ctx, c.st, &res, func(ctx context.Context) (string, error) { return c.comment(ctx, id) })
	}
	return res, err
}

func (c *call) comment(ctx context.Context, postURN string) (string, error) {
	body := map[string]any{"actor": c.owner(), "object": postURN, "message": map[string]any{"text": c.req.FirstComment}}
	var out struct {
		ID string `json:"id"`
	}
	res, err := c.p.http(c.token).JSON(ctx, http.MethodPost, c.p.rest("/socialActions/"+url.QueryEscape(postURN)+"/comments"), body, &out, nil)
	if err != nil {
		return "", err
	}
	if out.ID == "" {
		out.ID = res.Header.Get("X-Restli-Id")
	}
	return out.ID, nil
}

// content uploads the media and returns the content block of the post (nil for a text post).
func (c *call) content(ctx context.Context, capability string) (map[string]any, error) {
	switch capability {
	case "text":
		return nil, nil
	case "video":
		urn, err := c.video(ctx)
		if err != nil {
			return nil, err
		}
		title := adapterkit.OptString(c.req.Options, "title")
		if title == "" {
			title = adapterkit.Title(c.req.Caption, 100)
		}
		return map[string]any{"media": map[string]any{"id": urn, "title": title}}, nil
	}
	urns, err := c.images(ctx)
	if err != nil {
		return nil, err
	}
	if capability == "image" {
		media := map[string]any{"id": urns[0]}
		if alt := c.req.Media[0].AltText; alt != "" {
			media["altText"] = alt
		}
		return map[string]any{"media": media}, nil
	}
	items := make([]any, 0, len(urns))
	for i, u := range urns {
		items = append(items, map[string]any{"id": u, "altText": c.req.Media[i].AltText})
	}
	return map[string]any{"multiImage": map[string]any{"images": items}}, nil
}

func (c *call) create(ctx context.Context, capability string) (string, error) {
	content, err := c.content(ctx, capability)
	if err != nil {
		return "", err
	}
	body := map[string]any{"author": c.owner(), "commentary": littleText(c.commentary()), "visibility": "PUBLIC",
		"distribution":   map[string]any{"feedDistribution": "MAIN_FEED", "targetEntities": []any{}, "thirdPartyDistributionChannels": []any{}},
		"lifecycleState": "PUBLISHED", "isReshareDisabledByAuthor": false}
	if content != nil {
		body["content"] = content
	}
	if err := c.st.Creating(ctx, c.p.cfg.Clock()); err != nil {
		return "", err
	}
	res, err := c.p.http(c.token).JSON(ctx, http.MethodPost, c.p.rest("/posts"), body, nil, nil)
	if err != nil {
		return "", c.st.CreateFailed(ctx, err)
	}
	id := res.Header.Get("X-Restli-Id")
	if id == "" {
		return "", adapterkit.Unknown("no_post_id", "LinkedIn did not return the post id")
	}
	return id, nil
}

// uploadURL checks a URL LinkedIn handed out for an upload.
func (c *call) uploadURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && c.p.cfg.BaseURL == "") {
		return nil, adapterkit.Permanent("bad_upload_url", "LinkedIn returned an unusable upload URL", nil)
	}
	return u, nil
}

func (c *call) images(ctx context.Context) ([]string, error) {
	urns := c.st.List("images")
	for i := len(urns); i < len(c.req.Media); i++ {
		m := c.req.Media[i]
		var init struct {
			Value struct {
				UploadURL string `json:"uploadUrl"`
				Image     string `json:"image"`
			} `json:"value"`
		}
		body := map[string]any{"initializeUploadRequest": map[string]any{"owner": c.owner()}}
		if _, err := c.p.http(c.token).JSON(ctx, http.MethodPost, c.p.rest("/images?action=initializeUpload"), body, &init, nil); err != nil {
			return nil, err
		}
		u, err := c.uploadURL(init.Value.UploadURL)
		if err != nil {
			return nil, err
		}
		data, err := adapterkit.ReadMedia(ctx, m, maxImage)
		if err != nil {
			return nil, err
		}
		h := adapterkit.HTTP{Client: c.p.client, Secrets: []string{c.token, init.Value.UploadURL, u.RawQuery}, Header: adapterkit.Bearer(c.token)}
		if _, err := h.Raw(ctx, http.MethodPut, u.String(), adapterkit.MimeOr(m, "image/jpeg"), data, nil, nil); err != nil {
			return nil, err
		}
		if err := c.waitAvailable(ctx, "/images/", init.Value.Image); err != nil {
			return nil, err
		}
		urns = append(urns, init.Value.Image)
		if err := c.st.Save(ctx, map[string]any{"images": urns}); err != nil {
			return nil, err
		}
	}
	return urns, nil
}

// video runs initializeUpload → PUT each part → finalizeUpload, then waits until the video is AVAILABLE. An upload
// interrupted before finalize is started again (an unfinished video is never visible).
func (c *call) video(ctx context.Context) (string, error) {
	if urn := c.st.Str("video_urn"); urn != "" {
		return urn, c.waitAvailable(ctx, "/videos/", urn)
	}
	m := c.req.Media[0]
	if m.SizeBytes <= 0 || m.SizeBytes > maxVideo {
		return "", adapterkit.Permanent("media_size_invalid", "a LinkedIn video must be at most 500 MB", nil)
	}
	var init struct {
		Value struct {
			Video        string `json:"video"`
			UploadToken  string `json:"uploadToken"`
			Instructions []struct {
				UploadURL string `json:"uploadUrl"`
				FirstByte int64  `json:"firstByte"`
				LastByte  int64  `json:"lastByte"`
			} `json:"uploadInstructions"`
		} `json:"value"`
	}
	body := map[string]any{"initializeUploadRequest": map[string]any{"owner": c.owner(), "fileSizeBytes": m.SizeBytes, "uploadCaptions": false, "uploadThumbnail": false}}
	if _, err := c.p.http(c.token).JSON(ctx, http.MethodPost, c.p.rest("/videos?action=initializeUpload"), body, &init, nil); err != nil {
		return "", err
	}
	rc, err := adapterkit.OpenMedia(ctx, m)
	if err != nil {
		return "", err
	}
	defer func() { _ = rc.Close() }()
	etags := make([]string, 0, len(init.Value.Instructions))
	var offset int64
	for _, part := range init.Value.Instructions {
		n := part.LastByte - part.FirstByte + 1
		if part.FirstByte != offset || n <= 0 || part.LastByte >= m.SizeBytes {
			return "", adapterkit.Permanent("bad_upload_instructions", "LinkedIn returned unexpected upload instructions", nil)
		}
		u, err := c.uploadURL(part.UploadURL)
		if err != nil {
			return "", err
		}
		buf := make([]byte, n)
		if _, err := io.ReadFull(rc, buf); err != nil {
			return "", adapterkit.Retryable("media_read_failed", "could not read the media file from storage")
		}
		h := adapterkit.HTTP{Client: c.p.client, Secrets: []string{part.UploadURL, u.RawQuery}}
		res, err := h.Raw(ctx, http.MethodPut, u.String(), "application/octet-stream", buf, nil, nil)
		if err != nil {
			return "", err
		}
		etags = append(etags, res.Header.Get("ETag"))
		offset += n
	}
	finalize := map[string]any{"finalizeUploadRequest": map[string]any{"video": init.Value.Video, "uploadToken": init.Value.UploadToken, "uploadedPartIds": etags}}
	if _, err := c.p.http(c.token).JSON(ctx, http.MethodPost, c.p.rest("/videos?action=finalizeUpload"), finalize, nil, nil); err != nil {
		return "", err
	}
	if err := c.st.Save(ctx, map[string]any{"video_urn": init.Value.Video}); err != nil {
		return "", err
	}
	return init.Value.Video, c.waitAvailable(ctx, "/videos/", init.Value.Video)
}

func (c *call) waitAvailable(ctx context.Context, path, urn string) error {
	return c.p.cfg.Poll(ctx, 5*time.Second, 5*time.Minute, func(ctx context.Context) (bool, error) {
		var out struct {
			Status string `json:"status"`
			Reason string `json:"processingFailureReason"`
		}
		if _, err := c.p.http(c.token).Get(ctx, c.p.rest(path+url.QueryEscape(urn)), nil, &out, nil); err != nil {
			return false, err
		}
		switch out.Status {
		case "AVAILABLE":
			return true, nil
		case "PROCESSING_FAILED":
			_ = c.st.Delete(ctx, "video_urn", "images")
			return false, adapterkit.Permanent("media_processing_failed", "LinkedIn could not process the media: "+out.Reason, nil)
		}
		return false, nil
	})
}

// find looks through the Page's newest posts for ours: by the media we uploaded, or by text for text posts.
func (c *call) find(ctx context.Context, sent time.Time) (id string, complete bool, err error) {
	var out struct {
		Elements []struct {
			ID         string `json:"id"`
			Commentary string `json:"commentary"`
			CreatedAt  int64  `json:"createdAt"`
			Content    struct {
				Media struct {
					ID string `json:"id"`
				} `json:"media"`
				MultiImage struct {
					Images []struct {
						ID string `json:"id"`
					} `json:"images"`
				} `json:"multiImage"`
			} `json:"content"`
		} `json:"elements"`
	}
	q := url.Values{"author": {c.owner()}, "q": {"author"}, "count": {strconv.Itoa(10)}, "sortBy": {"CREATED"}, "viewContext": {"AUTHOR"}}
	if _, err := c.p.http(c.token).Get(ctx, c.p.rest("/posts"), q, &out, http.Header{"X-RestLi-Method": {"FINDER"}}); err != nil {
		return "", false, err
	}
	media := c.st.List("images")
	if v := c.st.Str("video_urn"); v != "" {
		media = append(media, v)
	}
	reachedBack := false // the list goes back past the send time, so it covers it
	for _, e := range out.Elements {
		if !adapterkit.InWindow(time.UnixMilli(e.CreatedAt), sent) {
			reachedBack = true
			continue
		}
		if len(media) > 0 {
			id := e.Content.Media.ID
			if id == "" && len(e.Content.MultiImage.Images) > 0 {
				id = e.Content.MultiImage.Images[0].ID
			}
			if slices.Contains(media, id) {
				return e.ID, true, nil
			}
			continue
		}
		if adapterkit.TextMatches(plainText(e.Commentary), c.commentary()) {
			return e.ID, true, nil
		}
	}
	return "", reachedBack || len(out.Elements) < 10, nil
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
	if id == "" && !complete {
		return adapterkit.Inconclusive(), nil
	}
	if id == "" {
		return adapterkit.NotListed(), nil
	}
	_, _ = c.st.Published(ctx, p.cfg.Clock(), id, postURL(id))
	return social.ReconcileResult{Found: true, ExternalID: id, URL: postURL(id), Definitive: true}, nil
}
