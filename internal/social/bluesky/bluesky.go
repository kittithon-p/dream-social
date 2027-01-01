// Package bluesky publishes to Bluesky (AT Protocol) with an app password
// (docs/research/line-gbp-bluesky-mastodon.md §3 and §5.3): createSession/refreshSession, uploadBlob, the video
// service for videos, createRecord with a record key chosen and saved beforehand, link and hashtag facets, a self
// reply as first comment, deletion, and reconciliation through getRecord. The server (PDS) address comes from the user
// or from the account's DID document, so it is only reached through safehttp.
package bluesky

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
)

// Config holds no app keys. BaseURL (tests) replaces both the PDS and the video service host.
type Config = adapterkit.Config

// Credential.Extra keys.
const (
	ExtraDID = "did"
	// ExtraPDS is the account's personal data server from its DID document.
	ExtraPDS = "pds"
)

const (
	defaultPDS = "https://bsky.social"
	videoHost  = "https://video.bsky.app"
	collection = "app.bsky.feed.post"
	maxImage   = 2_000_000
	maxVideo   = 300_000_000
)

// Provider is the Bluesky adapter. The external account id is the DID.
type Provider struct {
	cfg    Config
	client *http.Client
}

var (
	_ social.Refresher      = (*Provider)(nil)
	_ social.Deleter        = (*Provider)(nil)
	_ social.CommentDeleter = (*Provider)(nil)
)

// New builds the adapter. Its HTTP client is always the SSRF-safe one.
func New(cfg Config) *Provider {
	return &Provider{cfg: cfg, client: adapterkit.SafeClient(2 * time.Minute)}
}

// Key implements social.Provider.
func (*Provider) Key() string { return social.Bluesky }

func xrpcError(res social.Response) *social.Error {
	e := adapterkit.DefaultError(res)
	var b struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(res.Body, &b) == nil && b.Error != "" {
		e.Code = b.Error
		switch b.Error {
		case "ExpiredToken", "InvalidToken", "AuthenticationRequired", "AccountTakedown", "AuthFactorTokenRequired":
			e.Kind = social.AuthExpired
		case "RateLimitExceeded":
			e.Kind = social.RateLimited
		}
	}
	return e
}

func (p *Provider) http(token string, secrets ...string) adapterkit.HTTP {
	h := adapterkit.HTTP{Client: p.client, Map: xrpcError, Secrets: append(secrets, token)}
	if token != "" {
		h.Header = adapterkit.Bearer(token)
	}
	return h
}

// pds returns the server to call for an account.
func (p *Provider) pds(cred social.Credential, instance string) (string, error) {
	if p.cfg.BaseURL != "" {
		return p.cfg.Host(""), nil
	}
	for _, raw := range []string{cred.Extra[ExtraPDS], instance} {
		if raw != "" {
			return adapterkit.InstanceURL(raw)
		}
	}
	return defaultPDS, nil
}

type session struct {
	Access  string `json:"accessJwt"`
	Refresh string `json:"refreshJwt"`
	DID     string `json:"did"`
	Handle  string `json:"handle"`
	Active  *bool  `json:"active"`
	DIDDoc  struct {
		Service []struct {
			ID       string `json:"id"`
			Endpoint string `json:"serviceEndpoint"`
		} `json:"service"`
	} `json:"didDoc"`
}

// expiry reads the exp claim of a JWT (nil when unreadable).
func expiry(jwt string) *time.Time {
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		return nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if json.Unmarshal(raw, &claims) != nil || claims.Exp == 0 {
		return nil
	}
	t := time.Unix(claims.Exp, 0).UTC()
	return &t
}

func (s session) credential() social.Credential {
	c := social.Credential{AccessToken: s.Access, RefreshToken: s.Refresh, ExpiresAt: expiry(s.Access), RefreshExpiresAt: expiry(s.Refresh),
		Extra: map[string]string{ExtraDID: s.DID}}
	for _, svc := range s.DIDDoc.Service {
		if strings.HasSuffix(svc.ID, "#atproto_pds") {
			c.Extra[ExtraPDS] = svc.Endpoint
		}
	}
	return c
}

// Connect signs in with a handle and an app password. server is empty for bsky.social. The app password is used once
// and never stored.
func (p *Provider) Connect(ctx context.Context, server, identifier, appPassword string) (social.Credential, social.AccountInfo, error) {
	fail := func(err error) (social.Credential, social.AccountInfo, error) {
		return social.Credential{}, social.AccountInfo{}, err
	}
	if identifier == "" || appPassword == "" {
		return fail(adapterkit.Permanent("credentials_required", "enter the Bluesky handle and an app password", nil))
	}
	host, err := p.pds(social.Credential{}, server)
	if err != nil {
		return fail(err)
	}
	var s session
	body := map[string]any{"identifier": strings.TrimPrefix(identifier, "@"), "password": appPassword}
	if _, err := p.http("", appPassword).JSON(ctx, http.MethodPost, host+"/xrpc/com.atproto.server.createSession", body, &s, nil); err != nil {
		return fail(err)
	}
	if s.Access == "" || s.DID == "" {
		return fail(adapterkit.NoTokenError())
	}
	cred := s.credential()
	if server != "" {
		if cred.Extra[ExtraPDS] == "" {
			cred.Extra[ExtraPDS] = server
		}
	}
	c := cred
	info := social.AccountInfo{ExternalAccountID: s.DID, Username: s.Handle, DisplayName: s.Handle, AccountType: "profile",
		InstanceURL: cred.Extra[ExtraPDS], Credential: &c}
	return cred, info, nil
}

// Refresh implements social.Refresher. The refresh token is single use: the caller holds a per-account lock and
// persists the result.
func (p *Provider) Refresh(ctx context.Context, cred social.Credential) (social.Credential, error) {
	if cred.RefreshToken == "" {
		return social.Credential{}, &social.Error{Kind: social.AuthExpired, Code: "no_refresh_token", Message: "reconnect the Bluesky account"}
	}
	host, err := p.pds(cred, "")
	if err != nil {
		return social.Credential{}, err
	}
	var s session
	if _, err := p.http(cred.RefreshToken).JSON(ctx, http.MethodPost, host+"/xrpc/com.atproto.server.refreshSession", nil, &s, nil); err != nil {
		return social.Credential{}, err
	}
	if s.Access == "" || s.Refresh == "" {
		return social.Credential{}, adapterkit.NoTokenError()
	}
	next := s.credential()
	out := cred
	out.AccessToken, out.RefreshToken, out.ExpiresAt, out.RefreshExpiresAt = next.AccessToken, next.RefreshToken, next.ExpiresAt, next.RefreshExpiresAt
	return out, nil
}

// ValidateAccount implements social.Provider (getSession).
func (p *Provider) ValidateAccount(ctx context.Context, cred social.Credential, acct social.Account) (social.AccountInfo, error) {
	host, err := p.pds(cred, acct.InstanceURL)
	if err != nil {
		return social.AccountInfo{}, err
	}
	var s session
	if _, err := p.http(cred.AccessToken).Get(ctx, host+"/xrpc/com.atproto.server.getSession", nil, &s, nil); err != nil {
		return social.AccountInfo{}, err
	}
	if s.DID != acct.ExternalAccountID {
		return social.AccountInfo{}, adapterkit.Permanent("account_mismatch", "the session belongs to another account", nil)
	}
	if s.Active != nil && !*s.Active {
		return social.AccountInfo{}, adapterkit.Permanent("account_inactive", "the Bluesky account is not active", nil)
	}
	return social.AccountInfo{ExternalAccountID: s.DID, Username: s.Handle, AccountType: "profile", InstanceURL: acct.InstanceURL}, nil
}

// Delete implements social.Deleter (deleteRecord is idempotent).
func (p *Provider) Delete(ctx context.Context, cred social.Credential, acct social.Account, externalID string) error {
	host, err := p.pds(cred, acct.InstanceURL)
	if err != nil {
		return err
	}
	rkey := externalID[strings.LastIndex(externalID, "/")+1:]
	body := map[string]any{"repo": acct.ExternalAccountID, "collection": collection, "rkey": rkey}
	_, err = p.http(cred.AccessToken).JSON(ctx, http.MethodPost, host+"/xrpc/com.atproto.repo.deleteRecord", body, nil, nil)
	return err
}

// DeleteComment implements social.CommentDeleter: the comment is a post record of our own.
func (p *Provider) DeleteComment(ctx context.Context, cred social.Credential, acct social.Account, _, commentID string) error {
	return p.Delete(ctx, cred, acct, commentID)
}

const tidAlphabet = "234567abcdefghijklmnopqrstuvwxyz"

// newTID builds an AT Protocol timestamp identifier: 53 bits of microseconds and a 10 bit random clock id.
func newTID(now time.Time) string {
	var r [2]byte
	_, _ = rand.Read(r[:])
	v := uint64(now.UnixMicro())<<10 | (uint64(r[0])<<8|uint64(r[1]))&0x3ff //nolint:gosec // G115: a current time is positive
	b := make([]byte, 13)
	for i := 12; i >= 0; i-- {
		b[i] = tidAlphabet[v&31]
		v >>= 5
	}
	return string(b)
}

var (
	linkRe = regexp.MustCompile(`https?://[^\s<>"]+`)
	tagRe  = regexp.MustCompile(`(?:^|\s)(#[^\s#]+)`)
)

func facet(start, end int, feature map[string]any) map[string]any {
	return map[string]any{"index": map[string]any{"byteStart": start, "byteEnd": end}, "features": []any{feature}}
}

// facets marks links and hashtags with UTF-8 byte offsets (Go string indexes are byte offsets).
func facets(text string) []any {
	var out []any
	for _, m := range linkRe.FindAllStringIndex(text, -1) {
		link := strings.TrimRight(text[m[0]:m[1]], ".,;:!?)]}'")
		out = append(out, facet(m[0], m[0]+len(link), map[string]any{"$type": "app.bsky.richtext.facet#link", "uri": link}))
	}
	for _, m := range tagRe.FindAllStringSubmatchIndex(text, -1) {
		tag := strings.TrimRightFunc(text[m[2]:m[3]], func(r rune) bool { return unicode.IsPunct(r) })
		if n := len([]rune(tag)); n < 2 || n > 65 {
			continue
		}
		out = append(out, facet(m[2], m[2]+len(tag), map[string]any{"$type": "app.bsky.richtext.facet#tag", "tag": tag[1:]}))
	}
	return out
}

// graphemes approximates the grapheme count: combining marks (Thai vowels and tones), skin tones and whatever a zero
// width joiner attaches join the preceding character. It must not count more than compose.Graphemes, which accepted
// the post.
func graphemes(s string) int {
	n := 0
	joined := false
	for _, r := range s {
		skinTone := r >= 0x1F3FB && r <= 0x1F3FF
		if !joined && !skinTone && !unicode.In(r, unicode.Mn, unicode.Me) && r != '\u0e33' && r != '\u200d' {
			n++
		}
		joined = r == '\u200d'
	}
	return n
}

func checkText(text string) error {
	if graphemes(text) > 300 || len(text) > 3000 {
		return adapterkit.Permanent("text_too_long", "a Bluesky post allows 300 characters", nil)
	}
	return nil
}

type strongRef struct {
	URI string `json:"uri"`
	CID string `json:"cid"`
}

type call struct {
	p     *Provider
	host  string
	token string
	req   social.PublishRequest
	st    *adapterkit.State
	did   string
}

func (p *Provider) newCall(cred social.Credential, req social.PublishRequest) (*call, error) {
	host, err := p.pds(cred, req.Account.InstanceURL)
	if err != nil {
		return nil, err
	}
	return &call{p: p, host: host, token: cred.AccessToken, req: req, st: adapterkit.NewState(req), did: req.Account.ExternalAccountID}, nil
}

func (c *call) text() string {
	t := c.req.Caption
	if c.req.LinkURL != "" && !strings.Contains(t, c.req.LinkURL) {
		t = strings.TrimSpace(t + "\n" + c.req.LinkURL)
	}
	return t
}

func (c *call) postURL(rkey string) string {
	who := c.req.Account.Username
	if who == "" {
		who = c.did
	}
	return "https://bsky.app/profile/" + who + "/post/" + rkey
}

// record looks a post up by its key. found is false when the server says there is no such record.
func (c *call) record(ctx context.Context, rkey string) (ref strongRef, created time.Time, found bool, err error) {
	var out struct {
		URI   string `json:"uri"`
		CID   string `json:"cid"`
		Value struct {
			CreatedAt string `json:"createdAt"`
		} `json:"value"`
	}
	q := url.Values{"repo": {c.did}, "collection": {collection}, "rkey": {rkey}}
	_, err = c.p.http(c.token).Get(ctx, c.host+"/xrpc/com.atproto.repo.getRecord", q, &out, nil)
	if err != nil {
		if social.AsError(err).Code == "RecordNotFound" {
			return strongRef{}, time.Time{}, false, nil
		}
		return strongRef{}, time.Time{}, false, err
	}
	created, _ = time.Parse(time.RFC3339Nano, out.Value.CreatedAt)
	return strongRef{URI: out.URI, CID: out.CID}, created, true, nil
}

func (c *call) createRecord(ctx context.Context, rkey string, record map[string]any) (strongRef, error) {
	var out strongRef
	body := map[string]any{"repo": c.did, "collection": collection, "rkey": rkey, "record": record}
	_, err := c.p.http(c.token).JSON(ctx, http.MethodPost, c.host+"/xrpc/com.atproto.repo.createRecord", body, &out, nil)
	if err == nil && out.URI == "" {
		err = adapterkit.Unknown("no_record_uri", "Bluesky did not return the post")
	}
	return out, err
}

func (c *call) newRecord(text string) map[string]any {
	r := map[string]any{"$type": collection, "text": text, "createdAt": c.p.cfg.Clock().Format(time.RFC3339Nano)}
	if f := facets(text); len(f) > 0 {
		r["facets"] = f
	}
	if langs := adapterkit.OptStrings(c.req.Options, "langs"); len(langs) > 0 {
		r["langs"] = langs[:min(len(langs), 3)]
	}
	return r
}

func aspect(m social.Media, into map[string]any) {
	if m.Width > 0 && m.Height > 0 {
		into["aspectRatio"] = map[string]any{"width": m.Width, "height": m.Height}
	}
}

func (c *call) embed(ctx context.Context) (map[string]any, error) {
	media := c.req.Media
	if len(media) == 0 {
		return nil, nil
	}
	if media[0].Kind == "video" {
		blob, err := c.video(ctx, media[0])
		if err != nil {
			return nil, err
		}
		e := map[string]any{"$type": "app.bsky.embed.video", "video": blob, "alt": media[0].AltText}
		aspect(media[0], e)
		return e, nil
	}
	images := make([]any, 0, len(media))
	for _, m := range media {
		data, err := adapterkit.ReadMedia(ctx, m, maxImage)
		if err != nil {
			return nil, err
		}
		var out struct {
			Blob json.RawMessage `json:"blob"`
		}
		if _, err := c.p.http(c.token).Raw(ctx, http.MethodPost, c.host+"/xrpc/com.atproto.repo.uploadBlob", adapterkit.MimeOr(m, "image/jpeg"), data, &out, nil); err != nil {
			return nil, err
		}
		img := map[string]any{"alt": m.AltText, "image": out.Blob}
		aspect(m, img)
		images = append(images, img)
	}
	return map[string]any{"$type": "app.bsky.embed.images", "images": images}, nil
}

type jobStatus struct {
	JobID       string          `json:"jobId"`
	State       string          `json:"state"`
	Blob        json.RawMessage `json:"blob"`
	Error       string          `json:"error"`
	FailureCode string          `json:"failureCode"`
}

// video uploads through the video service with a short-lived service token and waits for the processed blob.
func (c *call) video(ctx context.Context, m social.Media) (json.RawMessage, error) {
	data, err := adapterkit.ReadMedia(ctx, m, maxVideo)
	if err != nil {
		return nil, err
	}
	pdsURL, err := url.Parse(c.host)
	if err != nil {
		return nil, adapterkit.Permanent("instance_url_invalid", "the server address is not valid", nil)
	}
	var auth struct {
		Token string `json:"token"`
	}
	q := url.Values{"aud": {"did:web:" + pdsURL.Hostname()}, "lxm": {"com.atproto.repo.uploadBlob"}}
	q.Set("exp", jsonInt(c.p.cfg.Clock().Add(30*time.Minute).Unix()))
	if _, err := c.p.http(c.token).Get(ctx, c.host+"/xrpc/com.atproto.server.getServiceAuth", q, &auth, nil); err != nil {
		return nil, err
	}
	host := c.p.cfg.Host(videoHost)
	name := url.Values{"did": {c.did}, "name": {adapterkit.FileName(m)}}
	// 409 already_exists carries the job (and blob) of an earlier upload of the same file.
	var up struct {
		jobStatus
		Status jobStatus `json:"jobStatus"`
	}
	res, err := c.p.http(auth.Token).Raw(ctx, http.MethodPost, host+"/xrpc/app.bsky.video.uploadVideo?"+name.Encode(), "video/mp4", data, &up, nil, http.StatusConflict)
	if err != nil {
		return nil, err
	}
	if res.Status == http.StatusConflict {
		if err := adapterkit.Decode(res, &up); err != nil {
			return nil, err
		}
	}
	job := up.Status
	if job.JobID == "" && job.Blob == nil {
		job = up.jobStatus
	}
	if len(job.Blob) > 0 {
		return job.Blob, nil
	}
	if job.JobID == "" {
		return nil, adapterkit.Retryable("no_video_job", "the Bluesky video service returned no job")
	}
	var blob json.RawMessage
	err = c.p.cfg.Poll(ctx, 2*time.Second, 10*time.Minute, func(ctx context.Context) (bool, error) {
		var out struct {
			Status jobStatus `json:"jobStatus"`
		}
		if _, err := c.p.http(auth.Token).Get(ctx, host+"/xrpc/app.bsky.video.getJobStatus", url.Values{"jobId": {job.JobID}}, &out, nil); err != nil {
			return false, err
		}
		switch {
		case len(out.Status.Blob) > 0:
			blob = out.Status.Blob
			return true, nil
		case out.Status.State == "JOB_STATE_FAILED":
			return false, adapterkit.Permanent("video_processing_failed", "Bluesky could not process the video: "+out.Status.FailureCode+" "+out.Status.Error, nil)
		}
		return false, nil
	})
	if err != nil {
		// No post record exists yet, so waiting too long is safe to retry.
		if e := social.AsError(err); e.Code == "processing_timeout" {
			e.Kind = social.Retryable
		}
		return nil, err
	}
	return blob, nil
}

func jsonInt(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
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
	capability := adapterkit.Capability(req)
	if err := adapterkit.Require(social.Bluesky, capability, "text", "image", "video", "carousel"); err != nil {
		return social.PublishResult{}, err
	}
	if capability == "carousel" && (len(req.Media) > 4 || hasVideo(req.Media)) {
		return social.PublishResult{}, adapterkit.Permanent("too_many_media", "a Bluesky post takes at most 4 images or one video", nil)
	}
	text := c.text()
	if err := checkText(text); err != nil {
		return social.PublishResult{}, err
	}
	if err := c.st.Begin(ctx, p.cfg.Clock(), text); err != nil {
		return social.PublishResult{}, err
	}
	ref, err := c.post(ctx, "rkey", func(ctx context.Context) (map[string]any, error) {
		record := c.newRecord(text)
		embed, err := c.embed(ctx)
		if embed != nil {
			record["embed"] = embed
		}
		return record, err
	})
	if err != nil {
		return social.PublishResult{}, err
	}
	if err := c.st.Save(ctx, map[string]any{"cid": ref.CID, "uri": ref.URI}); err != nil {
		return social.PublishResult{}, err
	}
	res, err := c.st.Published(ctx, p.cfg.Clock(), ref.URI, c.postURL(c.st.Str("rkey")))
	if err == nil && req.FirstComment != "" {
		adapterkit.FirstComment(ctx, c.st, &res, func(ctx context.Context) (string, error) {
			if err := checkText(req.FirstComment); err != nil {
				return "", err
			}
			reply, err := c.post(ctx, "reply_rkey", func(context.Context) (map[string]any, error) {
				r := c.newRecord(req.FirstComment)
				r["reply"] = map[string]any{"root": ref, "parent": ref}
				return r, nil
			})
			return reply.URI, err
		})
	}
	return res, err
}

func hasVideo(media []social.Media) bool {
	for _, m := range media {
		if m.Kind == "video" {
			return true
		}
	}
	return false
}

// post creates the record under the key saved in stateKey. A key saved by an earlier attempt is looked up first, and
// the server refuses a second record under the same key, so repeating is safe.
func (c *call) post(ctx context.Context, stateKey string, build func(context.Context) (map[string]any, error)) (strongRef, error) {
	rkey := c.st.Str(stateKey)
	if rkey != "" {
		ref, _, found, err := c.record(ctx, rkey)
		if err != nil || found {
			return ref, err
		}
	}
	record, err := build(ctx)
	if err != nil {
		return strongRef{}, err
	}
	if rkey == "" {
		rkey = newTID(c.p.cfg.Clock())
		if err := c.st.Save(ctx, map[string]any{stateKey: rkey}); err != nil {
			return strongRef{}, err
		}
	}
	return c.createRecord(ctx, rkey, record)
}

// Reconcile implements social.Provider: getRecord by the saved key answers authoritatively.
func (p *Provider) Reconcile(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.ReconcileResult, error) {
	c, err := p.newCall(cred, req)
	if err != nil {
		return social.ReconcileResult{}, err
	}
	if r, ok := c.st.Found(); ok {
		return r, nil
	}
	rkey := c.st.Str("rkey")
	if rkey == "" {
		return adapterkit.NotFound(), nil
	}
	ref, created, found, err := c.record(ctx, rkey)
	if err != nil {
		return social.ReconcileResult{}, err
	}
	if !found {
		return adapterkit.NotFound(), nil
	}
	_, _ = c.st.Published(ctx, p.cfg.Clock(), ref.URI, c.postURL(rkey))
	return social.ReconcileResult{Found: true, ExternalID: ref.URI, URL: c.postURL(rkey), Definitive: true, PublishedAt: created}, nil
}
