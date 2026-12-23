// Package facebook publishes to Facebook Pages through the Graph API (v27.0 by default), following
// docs/research/meta-apis.md §2 and §5.2: feed/link posts, single and multi-photo posts, resumable video upload,
// Reels and Stories (start → rupload → finish), first comment, native scheduling of feed posts, Page tokens from
// Facebook Login, and reconciliation through /feed + application.id (§5.5).
package facebook

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
	"github.com/kittithon-p/dream-social/internal/social/metagraph"
)

// Config is the Meta app configuration (META_APP_ID / META_APP_SECRET / META_GRAPH_VERSION).
type Config = adapterkit.Config

// Scopes requested by Facebook Login (meta-apis.md §5.2).
var Scopes = []string{"pages_show_list", "pages_read_engagement", "pages_manage_posts", "pages_manage_engagement", "read_insights", "pages_manage_metadata", "business_management"}

const defaultVersion = "v27.0"

// Provider is the Facebook Pages adapter.
type Provider struct {
	cfg    Config
	client *http.Client
}

// New builds the adapter. client nil means social.NewHTTPClient(120s).
func New(cfg Config, client *http.Client) *Provider {
	if client == nil {
		client = social.NewHTTPClient(120 * time.Second)
	}
	return &Provider{cfg: cfg, client: client}
}

// Key implements social.Provider.
func (*Provider) Key() string { return social.Facebook }

func (p *Provider) version() string { return p.cfg.VersionOr(defaultVersion) }

func (p *Provider) graph() metagraph.Graph {
	return metagraph.Graph{Base: p.cfg.Host("https://graph.facebook.com") + "/" + p.version(), AppID: p.cfg.ClientID, AppSecret: p.cfg.ClientSecret,
		Client: p.client, Now: p.cfg.Now}
}

func (p *Provider) rupload(videoID string) string {
	return p.cfg.Host("https://rupload.facebook.com") + "/video-upload/" + p.version() + "/" + videoID
}

// AuthorizeURL implements social.OAuthConnector (Facebook Login; the platform flow has no PKCE parameter in the
// research notes, so the verifier is unused and the state protects the callback). With Config.Extra["config_id"]
// (Facebook Login for Business) config_id replaces scope.
func (p *Provider) AuthorizeURL(state, _ /* codeVerifier */, redirectURI string) string {
	q := url.Values{"client_id": {p.cfg.ClientID}, "redirect_uri": {redirectURI}, "state": {state}, "response_type": {"code"},
		"auth_type": {"rerequest"}} // ask again for what was declined before
	if id := p.cfg.Extra["config_id"]; id != "" {
		q.Set("config_id", id)
		q.Set("override_default_response_type", "true")
	} else {
		q.Set("scope", strings.Join(Scopes, ","))
	}
	return p.cfg.AuthEndpoint("https://www.facebook.com/"+p.version()+"/dialog/oauth") + "?" + q.Encode()
}

// Exchange implements social.OAuthConnector: code → user token → long-lived user token → every Page the user can
// create content on, each with its own (non-expiring) Page access token as the per-account credential.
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
		if !pg.CanCreateContent() || pg.AccessToken == "" {
			continue
		}
		cred := social.Credential{AccessToken: pg.AccessToken, Scopes: user.Scopes}
		out = append(out, social.AccountInfo{ExternalAccountID: pg.ID, DisplayName: pg.Name, AccountType: "page", Credential: &cred})
	}
	if len(out) == 0 {
		return social.Credential{}, nil, adapterkit.Permanent(metagraph.NoPagesRole, "no Page this person may create content on", nil)
	}
	return user, out, nil
}

// ValidateAccount implements social.Provider with GET /debug_token (validity, Page id).
func (p *Provider) ValidateAccount(ctx context.Context, cred social.Credential, acct social.Account) (social.AccountInfo, error) {
	d, err := p.graph().DebugToken(ctx, cred.AccessToken)
	if err != nil {
		return social.AccountInfo{}, err
	}
	if !d.IsValid {
		return social.AccountInfo{}, &social.Error{Kind: social.AuthExpired, Code: "token_invalid", Message: "the Page access token is no longer valid"}
	}
	if d.ProfileID != "" && acct.ExternalAccountID != "" && d.ProfileID != acct.ExternalAccountID {
		return social.AccountInfo{}, adapterkit.Permanent("account_mismatch", "the token belongs to another Page", nil)
	}
	if len(d.Scopes) > 0 && !slices.Contains(d.Scopes, "pages_manage_posts") {
		return social.AccountInfo{}, adapterkit.Permanent("missing_permission", "the permission to publish on this Page was removed", nil)
	}
	return social.AccountInfo{ExternalAccountID: acct.ExternalAccountID, Username: acct.Username, AccountType: "page"}, nil
}

// Delete implements social.Deleter (DELETE /{page-post-id}; the Page Post reference limits it to select developers,
// so the UI gates it behind the facebook.delete_verified flag).
func (p *Provider) Delete(ctx context.Context, cred social.Credential, _ social.Account, externalID string) error {
	return p.graph().Delete(ctx, cred.AccessToken, externalID)
}

// DeleteComment implements social.CommentDeleter: DELETE /{comment-id}
// (https://developers.facebook.com/docs/graph-api/reference/comment/).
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
	page  string
}

func (p *Provider) newCall(cred social.Credential, req social.PublishRequest) *call {
	g := p.graph()
	return &call{p: p, g: g, h: g.HTTP(cred.AccessToken), token: cred.AccessToken, req: req, st: adapterkit.NewState(req), page: req.Account.ExternalAccountID}
}

// Publish implements social.Provider.
func (p *Provider) Publish(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.PublishResult, error) {
	c := p.newCall(cred, req)
	if res, ok := c.st.Result(p.cfg.Clock()); ok {
		return res, nil
	}
	capability := adapterkit.Capability(req)
	if err := adapterkit.Require(social.Facebook, capability, "text", "image", "video", "carousel", "reels_short", "stories"); err != nil {
		return social.PublishResult{}, err
	}
	if err := c.st.Begin(ctx, p.cfg.Clock(), req.Caption); err != nil {
		return social.PublishResult{}, err
	}
	var res social.PublishResult
	var err error
	switch capability {
	case "text":
		res, err = c.feed(ctx, nil)
	case "image":
		res, err = c.photo(ctx)
	case "carousel":
		res, err = c.multiPhoto(ctx)
	case "video":
		res, err = c.video(ctx)
	case "reels_short":
		res, err = c.reel(ctx)
	case "stories":
		res, err = c.story(ctx)
	}
	if err != nil {
		return social.PublishResult{}, err
	}
	if req.FirstComment != "" && capability != "stories" {
		adapterkit.FirstComment(ctx, c.st, &res, func(ctx context.Context) (string, error) {
			return c.g.Comment(ctx, c.token, res.ExternalID, req.FirstComment)
		})
	}
	return res, nil
}

func (c *call) post(ctx context.Context, path string, form url.Values, out any) error {
	_, err := c.h.Form(ctx, http.MethodPost, c.g.URL(path), c.g.Auth(form, c.token), out, nil)
	return err
}

// publish sends a request that makes something visible: it must not be repeated blindly.
func (c *call) publish(ctx context.Context, path string, form url.Values, out any) error {
	return adapterkit.NonRepeatable(c.post(ctx, path, form, out))
}

func (c *call) postURL(id string) string { return "https://www.facebook.com/" + id }

// scheduled returns the native schedule time option (published=false + scheduled_publish_time).
func (c *call) scheduled() (time.Time, bool) {
	return adapterkit.OptTime(c.req.Options, "scheduled_publish_time")
}

func (c *call) feed(ctx context.Context, attached []string) (social.PublishResult, error) {
	form := url.Values{}
	if c.req.Caption != "" {
		form.Set("message", c.req.Caption)
	}
	if c.req.LinkURL != "" && len(attached) == 0 {
		form.Set("link", c.req.LinkURL)
	}
	for i, id := range attached {
		b, _ := json.Marshal(map[string]string{"media_fbid": id})
		form.Set(fmt.Sprintf("attached_media[%d]", i), string(b))
	}
	if t, ok := c.scheduled(); ok {
		form.Set("published", "false")
		form.Set("scheduled_publish_time", strconv.FormatInt(t.Unix(), 10))
		if len(attached) > 0 {
			form.Set("unpublished_content_type", "SCHEDULED")
		}
	}
	if len(form) == 0 {
		return social.PublishResult{}, adapterkit.Permanent("empty_post", "a Facebook post needs a message or a link", nil)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := c.publish(ctx, "/"+c.page+"/feed", form, &out); err != nil {
		return social.PublishResult{}, err
	}
	return c.st.Published(ctx, c.p.cfg.Clock(), out.ID, c.postURL(out.ID))
}

func (c *call) photo(ctx context.Context) (social.PublishResult, error) {
	u, err := adapterkit.RequireURL(c.req.Media[0])
	if err != nil {
		return social.PublishResult{}, err
	}
	form := url.Values{"url": {u}}
	if c.req.Caption != "" {
		form.Set("caption", c.req.Caption)
	}
	var out struct {
		ID     string `json:"id"`
		PostID string `json:"post_id"`
	}
	if err := c.publish(ctx, "/"+c.page+"/photos", form, &out); err != nil {
		return social.PublishResult{}, err
	}
	id := out.PostID
	if id == "" {
		id = out.ID
	}
	return c.st.Published(ctx, c.p.cfg.Clock(), id, c.postURL(id))
}

// unpublishedPhoto uploads one photo with published=false (checkpointed per index) and returns its id.
func (c *call) unpublishedPhoto(ctx context.Context, key string, m social.Media, temporary bool) (string, error) {
	if id := c.st.Str(key); id != "" {
		return id, nil
	}
	u, err := adapterkit.RequireURL(m)
	if err != nil {
		return "", err
	}
	form := url.Values{"url": {u}, "published": {"false"}}
	if temporary {
		form.Set("temporary", "true")
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := c.post(ctx, "/"+c.page+"/photos", form, &out); err != nil {
		return "", err
	}
	return out.ID, c.st.Save(ctx, map[string]any{key: out.ID})
}

func (c *call) multiPhoto(ctx context.Context) (social.PublishResult, error) {
	_, sched := c.scheduled()
	ids := make([]string, 0, len(c.req.Media))
	for i, m := range c.req.Media {
		if m.Kind != "image" {
			return social.PublishResult{}, adapterkit.Permanent("unsupported_media_mix", "a Facebook multi-photo post accepts images only", nil)
		}
		id, err := c.unpublishedPhoto(ctx, "photo_"+strconv.Itoa(i), m, sched)
		if err != nil {
			return social.PublishResult{}, err
		}
		ids = append(ids, id)
	}
	if err := c.st.Save(ctx, map[string]any{"step": "feed"}); err != nil {
		return social.PublishResult{}, err
	}
	return c.feed(ctx, ids)
}

// video uses the Resumable Upload API: POST /{app-id}/uploads → POST /upload:<sid> → POST /{page-id}/videos.
func (c *call) video(ctx context.Context) (social.PublishResult, error) {
	m := c.req.Media[0]
	if c.p.cfg.ClientID == "" {
		return social.PublishResult{}, adapterkit.Permanent("app_id_required", "video upload needs META_APP_ID", nil)
	}
	handle := c.st.Str("upload_handle")
	if handle == "" {
		data, err := adapterkit.ReadMedia(ctx, m, 0)
		if err != nil {
			return social.PublishResult{}, err
		}
		sid := c.st.Str("upload_session")
		if sid == "" {
			var out struct {
				ID string `json:"id"`
			}
			q := c.g.Auth(url.Values{"file_name": {adapterkit.FileName(m)}, "file_length": {strconv.Itoa(len(data))}, "file_type": {adapterkit.MimeOr(m, "video/mp4")}}, c.token)
			if _, err := c.h.Raw(ctx, http.MethodPost, c.g.URL("/"+c.p.cfg.ClientID+"/uploads")+"?"+q.Encode(), "", nil, &out, nil); err != nil {
				return social.PublishResult{}, err
			}
			sid = out.ID
			if err := c.st.Save(ctx, map[string]any{"upload_session": sid}); err != nil {
				return social.PublishResult{}, err
			}
		}
		var up struct {
			H string `json:"h"`
		}
		hdr := http.Header{"Authorization": {"OAuth " + c.token}, "File_offset": {"0"}}
		if _, err := c.h.Raw(ctx, http.MethodPost, c.g.URL("/"+sid), "application/octet-stream", data, &up, hdr); err != nil {
			return social.PublishResult{}, err
		}
		handle = up.H
		if err := c.st.Save(ctx, map[string]any{"upload_handle": handle}); err != nil {
			return social.PublishResult{}, err
		}
	}
	form := url.Values{"fbuploader_video_file_chunk": {handle}, "description": {c.req.Caption}}
	if t := adapterkit.OptString(c.req.Options, "title"); t != "" {
		form.Set("title", t)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := c.publish(ctx, "/"+c.page+"/videos", form, &out); err != nil {
		return social.PublishResult{}, err
	}
	return c.st.Published(ctx, c.p.cfg.Clock(), out.ID, c.postURL(out.ID))
}

type videoStatus struct {
	Status struct {
		VideoStatus     string `json:"video_status"`
		PublishingPhase struct {
			Status        string `json:"status"`
			PublishStatus string `json:"publish_status"`
		} `json:"publishing_phase"`
	} `json:"status"`
}

func (c *call) videoStatus(ctx context.Context, videoID string) (videoStatus, error) {
	var vs videoStatus
	_, err := c.h.Get(ctx, c.g.URL("/"+videoID), c.g.Auth(url.Values{"fields": {"status"}}, c.token), &vs, nil)
	return vs, err
}

// startUpload runs upload_phase=start on edge (video_reels | video_stories), uploads the bytes to rupload (or
// passes file_url) and waits until Meta has the file. The video id is checkpointed before the upload.
func (c *call) startUpload(ctx context.Context, edge string) (string, error) {
	videoID := c.st.Str("video_id")
	if videoID == "" {
		var out struct {
			VideoID string `json:"video_id"`
		}
		if err := c.post(ctx, "/"+c.page+"/"+edge, url.Values{"upload_phase": {"start"}}, &out); err != nil {
			return "", err
		}
		videoID = out.VideoID
		if err := c.st.Save(ctx, map[string]any{"video_id": videoID}); err != nil {
			return "", err
		}
	}
	if c.st.Str("uploaded") != "true" {
		m := c.req.Media[0]
		hdr := http.Header{"Authorization": {"OAuth " + c.token}}
		var body []byte
		if m.Open == nil && m.URL != "" {
			hdr.Set("file_url", m.URL)
		} else {
			data, err := adapterkit.ReadMedia(ctx, m, 0)
			if err != nil {
				return "", err
			}
			body = data
			hdr.Set("offset", "0")
			hdr.Set("file_size", strconv.Itoa(len(data)))
		}
		if _, err := c.h.Raw(ctx, http.MethodPost, c.p.rupload(videoID), "application/octet-stream", body, nil, hdr); err != nil {
			return "", err
		}
		if err := c.st.Save(ctx, map[string]any{"uploaded": "true"}); err != nil {
			return "", err
		}
	}
	err := c.p.cfg.Poll(ctx, 3*time.Second, 5*time.Minute, func(ctx context.Context) (bool, error) {
		vs, err := c.videoStatus(ctx, videoID)
		if err != nil {
			return false, err
		}
		switch vs.Status.VideoStatus {
		case "upload_failed", "error", "expired":
			return false, adapterkit.Permanent("video_"+vs.Status.VideoStatus, "Facebook could not process the video ("+vs.Status.VideoStatus+")", nil)
		case "uploading", "":
			return false, nil
		}
		return true, nil
	})
	return videoID, err
}

func (c *call) reel(ctx context.Context) (social.PublishResult, error) {
	videoID, err := c.startUpload(ctx, "video_reels")
	if err != nil {
		return social.PublishResult{}, err
	}
	form := url.Values{"video_id": {videoID}, "upload_phase": {"finish"}, "video_state": {"PUBLISHED"}, "description": {c.req.Caption}}
	if t, ok := c.scheduled(); ok {
		form.Set("video_state", "SCHEDULED")
		form.Set("scheduled_publish_time", strconv.FormatInt(t.Unix(), 10))
	}
	if err := c.st.Save(ctx, map[string]any{"step": "finish"}); err != nil {
		return social.PublishResult{}, err
	}
	var out struct {
		Success bool   `json:"success"`
		PostID  string `json:"post_id"`
	}
	if err := c.publish(ctx, "/"+c.page+"/video_reels", form, &out); err != nil {
		return social.PublishResult{}, err
	}
	return c.st.Published(ctx, c.p.cfg.Clock(), videoID, "https://www.facebook.com/reel/"+videoID)
}

func (c *call) story(ctx context.Context) (social.PublishResult, error) {
	m := c.req.Media[0]
	var out struct {
		Success bool   `json:"success"`
		PostID  string `json:"post_id"`
	}
	if m.Kind == "video" {
		videoID, err := c.startUpload(ctx, "video_stories")
		if err != nil {
			return social.PublishResult{}, err
		}
		if err := c.publish(ctx, "/"+c.page+"/video_stories", url.Values{"video_id": {videoID}, "upload_phase": {"finish"}}, &out); err != nil {
			return social.PublishResult{}, err
		}
	} else {
		photoID, err := c.unpublishedPhoto(ctx, "photo_0", m, false)
		if err != nil {
			return social.PublishResult{}, err
		}
		if err := c.publish(ctx, "/"+c.page+"/photo_stories", url.Values{"photo_id": {photoID}}, &out); err != nil {
			return social.PublishResult{}, err
		}
	}
	id := out.PostID
	if id == "" {
		id = c.st.Str("video_id")
	}
	return c.st.Published(ctx, c.p.cfg.Clock(), id, c.postURL(id))
}

// Reconcile implements social.Provider (meta-apis.md §5.5).
func (p *Provider) Reconcile(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.ReconcileResult, error) {
	c := p.newCall(cred, req)
	if r, ok := c.st.Found(); ok {
		return r, nil
	}
	if videoID := c.st.Str("video_id"); videoID != "" {
		vs, err := c.videoStatus(ctx, videoID)
		if err != nil {
			return social.ReconcileResult{}, err
		}
		switch vs.Status.PublishingPhase.PublishStatus {
		case "published", "scheduled":
			return social.ReconcileResult{Found: true, ExternalID: videoID, URL: "https://www.facebook.com/reel/" + videoID, Definitive: true}, nil
		}
		return adapterkit.NotFound(), nil // draft / not_started: calling finish again is safe
	}
	if adapterkit.Capability(req) == "stories" {
		return adapterkit.Inconclusive(), nil
	}
	started, ok := c.st.StartedAt()
	if !ok {
		return adapterkit.NotFound(), nil
	}
	edge := "/feed"
	if _, sched := c.scheduled(); sched {
		edge = "/scheduled_posts"
	}
	q := c.g.Auth(url.Values{"fields": {"id,created_time,message,application,is_published"}, "since": {strconv.FormatInt(started.Add(-time.Minute).Unix(), 10)}, "limit": {"25"}}, c.token)
	var list struct {
		Data []struct {
			ID          string `json:"id"`
			CreatedTime string `json:"created_time"`
			Message     string `json:"message"`
			Application struct {
				ID string `json:"id"`
			} `json:"application"`
		} `json:"data"`
		Paging struct {
			Next string `json:"next"`
		} `json:"paging"`
	}
	if _, err := c.h.Get(ctx, c.g.URL("/"+c.page+edge), q, &list, nil); err != nil {
		return social.ReconcileResult{}, err
	}
	for _, it := range list.Data {
		if p.cfg.ClientID != "" && it.Application.ID != "" && it.Application.ID != p.cfg.ClientID {
			continue
		}
		created, ok := metagraph.ParseTime(it.CreatedTime)
		if !ok || !adapterkit.InWindow(created, started) {
			continue
		}
		if adapterkit.TextMatches(it.Message, req.Caption) {
			return social.ReconcileResult{Found: true, ExternalID: it.ID, URL: c.postURL(it.ID), Definitive: true, PublishedAt: created}, nil
		}
	}
	// The list is filtered by the send time, so a full page means there is more than was read.
	if len(list.Data) >= 25 || list.Paging.Next != "" {
		return adapterkit.Inconclusive(), nil
	}
	return adapterkit.NotListed(), nil
}
