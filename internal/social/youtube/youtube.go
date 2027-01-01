// Package youtube uploads videos (including Shorts) to a YouTube channel through Data API v3
// (docs/research/x-tiktok-youtube-linkedin-pinterest.md §3 and §7.4): Google OAuth, resumable upload with the session
// URI saved before any byte is sent, processing status polling, an optional first comment and native scheduling.
// privacyStatus is always sent, because the API default is public.
package youtube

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

// Config is the Google OAuth client used for YouTube.
type Config = adapterkit.Config

// Scopes requested at authorization.
var Scopes = []string{
	"https://www.googleapis.com/auth/youtube.upload",
	"https://www.googleapis.com/auth/youtube.force-ssl",
	"https://www.googleapis.com/auth/youtube.readonly",
}

const (
	apiHost    = "https://youtube.googleapis.com"
	uploadHost = "https://www.googleapis.com"
	tokenHost  = "https://oauth2.googleapis.com" //nolint:gosec // G101: a public endpoint, not a credential
	// chunk is the size of one upload PUT (a multiple of 256 KiB).
	chunk = 8 << 20
)

// Provider is the YouTube adapter.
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
		client = social.NewHTTPClient(5 * time.Minute)
	}
	return &Provider{cfg: cfg, client: client}
}

// Key implements social.Provider.
func (*Provider) Key() string { return social.YouTube }

func (p *Provider) api(path string) string { return p.cfg.Host(apiHost) + "/youtube/v3" + path }

func (p *Provider) oauth() adapterkit.GoogleOAuth {
	return adapterkit.GoogleOAuth{Config: p.cfg, Client: p.client, Scopes: Scopes,
		AuthURL: "https://accounts.google.com/o/oauth2/v2/auth", TokenURL: p.cfg.Host(tokenHost) + "/token"}
}

func (p *Provider) http(token string, secrets ...string) adapterkit.HTTP {
	return adapterkit.HTTP{Client: p.client, Map: adapterkit.GoogleError, Secrets: append(secrets, token, p.cfg.ClientSecret), Header: adapterkit.Bearer(token)}
}

// AuthorizeURL implements social.OAuthConnector.
func (p *Provider) AuthorizeURL(state, codeVerifier, redirectURI string) string {
	return p.oauth().AuthorizeURL(state, codeVerifier, redirectURI)
}

// Exchange implements social.OAuthConnector: tokens, then the channels of the account.
func (p *Provider) Exchange(ctx context.Context, code, codeVerifier, redirectURI string) (social.Credential, []social.AccountInfo, error) {
	cred, err := p.oauth().Exchange(ctx, code, codeVerifier, redirectURI)
	if err != nil {
		return social.Credential{}, nil, err
	}
	channels, err := p.channels(ctx, cred.AccessToken)
	if err != nil {
		return social.Credential{}, nil, err
	}
	for i := range channels {
		c := cred
		channels[i].Credential = &c
	}
	return cred, channels, nil
}

// Refresh implements social.Refresher.
func (p *Provider) Refresh(ctx context.Context, cred social.Credential) (social.Credential, error) {
	return p.oauth().Refresh(ctx, cred)
}

func (p *Provider) channels(ctx context.Context, token string) ([]social.AccountInfo, error) {
	var out struct {
		Items []struct {
			ID      string `json:"id"`
			Snippet struct {
				Title     string `json:"title"`
				CustomURL string `json:"customUrl"`
			} `json:"snippet"`
		} `json:"items"`
	}
	q := url.Values{"part": {"id,snippet,contentDetails"}, "mine": {"true"}}
	if _, err := p.http(token).Get(ctx, p.api("/channels"), q, &out, nil); err != nil {
		return nil, err
	}
	accounts := make([]social.AccountInfo, 0, len(out.Items))
	for _, c := range out.Items {
		accounts = append(accounts, social.AccountInfo{ExternalAccountID: c.ID, DisplayName: c.Snippet.Title, Username: c.Snippet.CustomURL, AccountType: "channel"})
	}
	return accounts, nil
}

// ValidateAccount implements social.Provider (channels.list mine=true).
func (p *Provider) ValidateAccount(ctx context.Context, cred social.Credential, acct social.Account) (social.AccountInfo, error) {
	channels, err := p.channels(ctx, cred.AccessToken)
	if err != nil {
		return social.AccountInfo{}, err
	}
	i := slices.IndexFunc(channels, func(a social.AccountInfo) bool { return a.ExternalAccountID == acct.ExternalAccountID })
	if i < 0 {
		return social.AccountInfo{}, adapterkit.Permanent("account_mismatch", "the Google account no longer has this channel", nil)
	}
	return channels[i], nil
}

// Delete implements social.Deleter (videos.delete).
func (p *Provider) Delete(ctx context.Context, cred social.Credential, _ social.Account, externalID string) error {
	q := url.Values{"id": {externalID}}
	_, err := p.http(cred.AccessToken).Raw(ctx, http.MethodDelete, p.api("/videos")+"?"+q.Encode(), "", nil, nil, nil)
	return err
}

// DeleteComment implements social.CommentDeleter: comments.delete, by the comment's author
// (https://developers.google.com/youtube/v3/docs/comments/delete). The id of a comment thread is that of its comment.
func (p *Provider) DeleteComment(ctx context.Context, cred social.Credential, _ social.Account, _, commentID string) error {
	q := url.Values{"id": {commentID}}
	_, err := p.http(cred.AccessToken).Raw(ctx, http.MethodDelete, p.api("/comments")+"?"+q.Encode(), "", nil, nil, nil)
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

func watchURL(id string) string { return "https://www.youtube.com/watch?v=" + id }

// Publish implements social.Provider.
func (p *Provider) Publish(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.PublishResult, error) {
	c := p.newCall(cred, req)
	if res, ok := c.st.Result(p.cfg.Clock()); ok {
		return res, nil
	}
	if err := adapterkit.Require(social.YouTube, adapterkit.Capability(req), "video", "reels_short"); err != nil {
		return social.PublishResult{}, err
	}
	if len(req.Media) != 1 || req.Media[0].Kind != "video" || req.Media[0].SizeBytes <= 0 {
		return social.PublishResult{}, adapterkit.Permanent("video_required", "a YouTube upload needs exactly one video with a known size", nil)
	}
	if err := c.st.Begin(ctx, p.cfg.Clock(), req.Caption); err != nil {
		return social.PublishResult{}, err
	}
	id := c.st.Str("video_id")
	if id == "" {
		var err error
		if id, err = c.upload(ctx); err != nil {
			return social.PublishResult{}, err
		}
	}
	if err := c.waitProcessed(ctx, id); err != nil {
		return social.PublishResult{}, err
	}
	res, err := c.st.Published(ctx, p.cfg.Clock(), id, watchURL(id))
	if err == nil && req.FirstComment != "" {
		adapterkit.FirstComment(ctx, c.st, &res, func(ctx context.Context) (string, error) { return c.comment(ctx, id) })
	}
	return res, err
}

func (c *call) comment(ctx context.Context, videoID string) (string, error) {
	body := map[string]any{"snippet": map[string]any{"videoId": videoID,
		"topLevelComment": map[string]any{"snippet": map[string]any{"textOriginal": c.req.FirstComment}}}}
	var out struct {
		ID string `json:"id"`
	}
	_, err := c.p.http(c.token).JSON(ctx, http.MethodPost, c.p.api("/commentThreads?part=snippet"), body, &out, nil)
	return out.ID, err
}

// metadata builds the video resource of the initiation request.
func (c *call) metadata() (map[string]any, error) {
	title := adapterkit.OptString(c.req.Options, "title")
	if title == "" {
		title = adapterkit.Title(c.req.Caption, 100)
	}
	if title == "" || len([]rune(title)) > 100 {
		return nil, adapterkit.Permanent("title_invalid", "a YouTube video needs a title of at most 100 characters", nil)
	}
	privacy := adapterkit.OptString(c.req.Options, "privacy_level")
	if privacy == "" {
		privacy = "private"
	}
	if !slices.Contains([]string{"private", "unlisted", "public"}, privacy) {
		return nil, adapterkit.Permanent("privacy_level_unavailable", "YouTube privacy must be private, unlisted or public", nil)
	}
	madeForKids, _ := adapterkit.OptBool(c.req.Options, "made_for_kids")
	synthetic, _ := adapterkit.OptBool(c.req.Options, "synthetic_media")
	paid, _ := adapterkit.OptBool(c.req.Options, "paid_promotion")
	status := map[string]any{"privacyStatus": privacy, "selfDeclaredMadeForKids": madeForKids, "containsSyntheticMedia": synthetic}
	if at, ok := adapterkit.OptTime(c.req.Options, "scheduled_publish_time"); ok {
		status["privacyStatus"] = "private" // publishAt is only accepted on private videos
		status["publishAt"] = at.Format(time.RFC3339)
	}
	description := c.req.Caption
	if c.req.LinkURL != "" && !strings.Contains(description, c.req.LinkURL) {
		description = strings.TrimSpace(description + "\n" + c.req.LinkURL)
	}
	snippet := map[string]any{"title": title, "description": description}
	if tags := adapterkit.OptStrings(c.req.Options, "tags"); len(tags) > 0 {
		snippet["tags"] = tags
	}
	if cat := adapterkit.OptString(c.req.Options, "category_id"); cat != "" {
		snippet["categoryId"] = cat
	}
	return map[string]any{"snippet": snippet, "status": status, "paidProductPlacementDetails": map[string]any{"hasPaidProductPlacement": paid}}, nil
}

// session returns the saved resumable session URI, or opens a new one. resumed reports an earlier session.
func (c *call) session(ctx context.Context) (uri string, resumed bool, err error) {
	if uri = c.st.Str("session_uri"); uri != "" {
		return uri, true, nil
	}
	meta, err := c.metadata()
	if err != nil {
		return "", false, err
	}
	m := c.req.Media[0]
	endpoint := c.p.cfg.Host(uploadHost) + "/upload/youtube/v3/videos?uploadType=resumable&part=snippet,status,paidProductPlacementDetails"
	hdr := http.Header{"X-Upload-Content-Length": {strconv.FormatInt(m.SizeBytes, 10)}, "X-Upload-Content-Type": {adapterkit.MimeOr(m, "video/mp4")}}
	res, err := c.p.http(c.token).JSON(ctx, http.MethodPost, endpoint, meta, nil, hdr)
	if err != nil {
		return "", false, err // no bytes were sent: nothing can have been published
	}
	uri = res.Header.Get("Location")
	u, perr := url.Parse(uri)
	if perr != nil || u.Host == "" || (u.Scheme != "https" && c.p.cfg.BaseURL == "") {
		return "", false, adapterkit.Retryable("no_upload_session", "YouTube returned no usable upload session")
	}
	return uri, false, c.st.Save(ctx, map[string]any{"session_uri": uri})
}

type videoID struct {
	ID string `json:"id"`
}

// received asks the session how many bytes it has. A finished upload answers with the video instead.
func (c *call) received(ctx context.Context, uri string) (next int64, id string, err error) {
	var out videoID
	hdr := http.Header{"Content-Range": {"bytes */" + strconv.FormatInt(c.req.Media[0].SizeBytes, 10)}}
	res, err := c.p.http(c.token, uri).Raw(ctx, http.MethodPut, uri, "", nil, &out, hdr, http.StatusPermanentRedirect)
	if err != nil {
		return 0, "", err
	}
	if res.Status == http.StatusPermanentRedirect {
		return rangeNext(res.Header.Get("Range")), "", nil
	}
	return 0, out.ID, nil
}

// rangeNext reads "bytes=0-N" and returns N+1 (0 when nothing was received).
func rangeNext(h string) int64 {
	_, end, ok := strings.Cut(h, "-")
	n, err := strconv.ParseInt(end, 10, 64)
	if !ok || err != nil {
		return 0
	}
	return n + 1
}

func (c *call) saveID(ctx context.Context, id string) (string, error) {
	if id == "" {
		return "", adapterkit.Unknown("no_video_id", "YouTube did not return a video id")
	}
	return id, c.st.Save(ctx, map[string]any{"video_id": id})
}

func (c *call) upload(ctx context.Context) (string, error) {
	uri, resumed, err := c.session(ctx)
	if err != nil {
		return "", err
	}
	var next int64
	if resumed {
		n, id, err := c.received(ctx, uri)
		switch {
		case err != nil:
			return "", c.sessionError(ctx, err)
		case id != "":
			return c.saveID(ctx, id)
		}
		next = n
	}
	m := c.req.Media[0]
	rc, err := adapterkit.OpenMedia(ctx, m)
	if err != nil {
		return "", err
	}
	defer func() { _ = rc.Close() }()
	if _, err := io.CopyN(io.Discard, rc, next); err != nil {
		return "", adapterkit.Retryable("media_read_failed", "could not read the media file from storage")
	}
	buf := make([]byte, chunk)
	for next < m.SizeBytes {
		n := min(int64(chunk), m.SizeBytes-next)
		if _, err := io.ReadFull(rc, buf[:n]); err != nil {
			return "", adapterkit.Retryable("media_read_failed", "could not read the media file from storage")
		}
		last := next+n == m.SizeBytes
		if last {
			// From here on a lost answer may mean the video exists.
			if err := c.st.Creating(ctx, c.p.cfg.Clock()); err != nil {
				return "", err
			}
		}
		var out videoID
		hdr := http.Header{"Content-Range": {"bytes " + strconv.FormatInt(next, 10) + "-" + strconv.FormatInt(next+n-1, 10) + "/" + strconv.FormatInt(m.SizeBytes, 10)}}
		res, err := c.p.http(c.token, uri).Raw(ctx, http.MethodPut, uri, adapterkit.MimeOr(m, "video/mp4"), buf[:n], &out, hdr, http.StatusPermanentRedirect)
		if err != nil {
			if last {
				return "", adapterkit.NonRepeatable(c.sessionError(ctx, err))
			}
			return "", c.sessionError(ctx, err)
		}
		if res.Status != http.StatusPermanentRedirect {
			return c.saveID(ctx, out.ID)
		}
		if got := rangeNext(res.Header.Get("Range")); got != next+n {
			return "", adapterkit.Retryable("upload_incomplete", "YouTube received only part of the chunk; the upload will resume")
		}
		next += n
	}
	// Every byte is there but no answer carried the id: the status query returns the video.
	_, id, err := c.received(ctx, uri)
	if err != nil {
		return "", adapterkit.NonRepeatable(c.sessionError(ctx, err))
	}
	return c.saveID(ctx, id)
}

// sessionError handles an expired session (404): safe to start over only if the last chunk was never sent.
func (c *call) sessionError(ctx context.Context, err error) error {
	if social.AsError(err).HTTPStatus != http.StatusNotFound {
		return err
	}
	if c.st.ResendRequested() {
		// A person checked the channel and asked to send again.
		if err := c.st.ForgetCreate(ctx, "session_uri"); err != nil {
			return err
		}
		return adapterkit.Retryable("upload_session_expired", "the upload session expired; a new upload will be started")
	}
	if _, sent := c.st.CreateSent(); sent {
		return adapterkit.Unknown(social.CodeResendNeedsConfirmation, "the upload session expired after the whole video was sent; check the channel")
	}
	_ = c.st.Delete(ctx, "session_uri")
	return adapterkit.Retryable("upload_session_expired", "the upload session expired; a new upload will be started")
}

type videoList struct {
	Items []struct {
		Status struct {
			UploadStatus    string `json:"uploadStatus"`
			FailureReason   string `json:"failureReason"`
			RejectionReason string `json:"rejectionReason"`
		} `json:"status"`
	} `json:"items"`
}

func (c *call) video(ctx context.Context, id string) (videoList, error) {
	var out videoList
	q := url.Values{"part": {"status,processingDetails"}, "id": {id}}
	_, err := c.p.http(c.token).Get(ctx, c.p.api("/videos"), q, &out, nil)
	return out, err
}

// turnedDown tells whether an upload status means the video will never be public.
func turnedDown(uploadStatus string) bool {
	return uploadStatus == "failed" || uploadStatus == "rejected" || uploadStatus == "deleted"
}

func (c *call) waitProcessed(ctx context.Context, id string) error {
	return c.p.cfg.Poll(ctx, 10*time.Second, 10*time.Minute, func(ctx context.Context) (bool, error) {
		v, err := c.video(ctx, id)
		if err != nil {
			return false, err
		}
		if len(v.Items) == 0 {
			return false, nil
		}
		s := v.Items[0].Status
		if turnedDown(s.UploadStatus) {
			return false, adapterkit.Permanent("video_"+s.UploadStatus, "YouTube did not accept the video: "+s.FailureReason+s.RejectionReason, nil)
		}
		return s.UploadStatus == "processed", nil
	})
}

// Reconcile implements social.Provider: the video id or the upload session answers authoritatively.
func (p *Provider) Reconcile(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.ReconcileResult, error) {
	c := p.newCall(cred, req)
	if r, ok := c.st.Found(); ok {
		return r, nil
	}
	// Having an id is not enough: only a processed video is published. An upload YouTube turned down is not, and Publish,
	// which keeps the id and uploads nothing again, then fails with YouTube's reason. Anything else may still end either
	// way, so the check cannot tell yet.
	found := func(id string) (social.ReconcileResult, error) {
		v, err := c.video(ctx, id)
		if err != nil {
			return social.ReconcileResult{}, err
		}
		if len(v.Items) > 0 {
			switch status := v.Items[0].Status.UploadStatus; {
			case status == "processed":
				return social.ReconcileResult{Found: true, ExternalID: id, URL: watchURL(id), Definitive: true}, nil
			case turnedDown(status):
				return adapterkit.NotFound(), nil
			}
		}
		return social.ReconcileResult{}, adapterkit.Unknown("processing_timeout", "YouTube has not finished processing the video")
	}
	if id := c.st.Str("video_id"); id != "" {
		return found(id)
	}
	uri := c.st.Str("session_uri")
	if uri == "" || len(req.Media) != 1 {
		return adapterkit.NotFound(), nil // no byte was ever sent
	}
	_, id, err := c.received(ctx, uri)
	switch {
	case err == nil && id != "":
		_, _ = c.saveID(ctx, id)
		return found(id)
	case err == nil:
		return adapterkit.NotFound(), nil // incomplete upload: Publish resumes it
	case social.AsError(err).HTTPStatus != http.StatusNotFound:
		return social.ReconcileResult{}, err
	}
	if _, sent := c.st.CreateSent(); sent {
		return adapterkit.Inconclusive(), nil
	}
	_ = c.st.Delete(ctx, "session_uri")
	return adapterkit.NotFound(), nil
}
