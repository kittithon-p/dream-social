package analytics

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
	"github.com/kittithon-p/dream-social/internal/social/metagraph"
)

// Metrics are the cumulative numbers of one published post. nil means the platform does not report the value: it is
// stored as NULL and shown as N/A, never as 0.
type Metrics struct {
	Impressions, Reach, Views, Likes, Comments, Shares, Saves, LinkClicks, VideoViews, WatchTimeMs, Engagements *int64
}

func (m Metrics) empty() bool { return m == Metrics{} }

// AccountMetrics are the numbers of one account on one day.
type AccountMetrics struct {
	Followers, Reach, Impressions, ProfileViews *int64
}

func (m AccountMetrics) empty() bool { return m == AccountMetrics{} }

// PostRef identifies a published post on its platform.
type PostRef struct {
	ExternalID  string
	PublishedAt time.Time
}

// Source reads metrics from one platform. A method the platform has no documented endpoint for returns ErrNoMetrics.
// Failures are *social.Error.
type Source interface {
	Post(ctx context.Context, cred social.Credential, acct social.Account, post PostRef) (Metrics, error)
	Account(ctx context.Context, cred social.Credential, acct social.Account) (AccountMetrics, error)
}

var (
	// ErrNoMetrics means the platform offers nothing to read here.
	ErrNoMetrics = errors.New("analytics: the platform reports no metrics for this")
	// ErrPostGone means the platform answered about this one post that it does not have it. Only this leads to deleting
	// numbers: any other 404 may be a retired API version or a wrong server address.
	ErrPostGone = errors.New("analytics: the platform does not return this post")
)

// SourceConfig configures the platform sources. The zero value uses the real hosts.
type SourceConfig struct {
	// Client calls the platforms' own fixed hosts. Mastodon and Bluesky hosts come from accounts, so those two are
	// reached through the SSRF-safe client unless Hosts overrides them.
	Client *http.Client
	// Hosts overrides a platform's base URL (tests).
	Hosts map[string]string
	// MetaAppSecret adds appsecret_proof to Graph API calls.
	MetaAppSecret, ThreadsAppSecret string
	Now                             func() time.Time
}

// Sources returns one Source per platform that has documented metrics. Google Business Profile is absent: post
// insights were discontinued and the location report is not collected yet.
func Sources(c SourceConfig) map[string]Source {
	if c.Client == nil {
		c.Client = social.NewHTTPClient(15 * time.Second)
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	return map[string]Source{
		social.Facebook: facebookSource{c}, social.Instagram: instagramSource{c}, social.Threads: threadsSource{c},
		social.X: xSource{c}, social.TikTok: tiktokSource{c}, social.YouTube: youtubeSource{c}, social.LinkedIn: linkedinSource{c},
		social.Pinterest: pinterestSource{c}, social.LineOA: lineSource{c},
		social.Bluesky: blueskySource{c.userHost(social.Bluesky)}, social.Mastodon: mastodonSource{c.userHost(social.Mastodon)},
	}
}

func (c SourceConfig) host(provider, def string) string {
	if h := c.Hosts[provider]; h != "" {
		return h
	}
	return def
}

func (c SourceConfig) bearer(cred social.Credential) adapterkit.HTTP {
	return adapterkit.HTTP{Client: c.Client, Secrets: []string{cred.AccessToken}, Header: adapterkit.Bearer(cred.AccessToken)}
}

// userHost is the configuration for a platform whose server address the user supplies.
func (c SourceConfig) userHost(provider string) SourceConfig {
	if c.Hosts[provider] == "" {
		c.Client = adapterkit.SafeClient(15 * time.Second)
	}
	return c
}

// count reads a JSON number or numeric string; anything else is "not reported".
func count(v any) *int64 {
	var s string
	switch n := v.(type) {
	case json.Number:
		s = n.String()
	case float64:
		s = strconv.FormatFloat(n, 'f', -1, 64)
	case string:
		s = n
	default:
		return nil
	}
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		return &i
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		i := int64(f)
		return &i
	}
	return nil
}

// sum adds the reported values; nil when none is reported.
func sum(values ...*int64) *int64 {
	var total *int64
	for _, v := range values {
		if v != nil {
			if total == nil {
				total = new(int64)
			}
			*total += *v
		}
	}
	return total
}

// --- Meta ----------------------------------------------------------------------------------------------------------

// ExtraAppSecret carries, in a credential handed to a source, the secret of the app the account was connected with.
const ExtraAppSecret = "platform_app_secret" //nolint:gosec // G101: a map key, not a secret

// appSecret prefers the secret of the account's own app over the environment's.
func appSecret(cred social.Credential, env string) string {
	if s, ok := cred.Extra[ExtraAppSecret]; ok {
		return s
	}
	return env
}

type graphInsights struct {
	Data []struct {
		Name       string `json:"name"`
		TotalValue *struct {
			Value any `json:"value"`
		} `json:"total_value"`
		Values []struct {
			Value any `json:"value"`
		} `json:"values"`
	} `json:"data"`
}

// values maps each metric to its latest number.
func (g graphInsights) values() map[string]*int64 {
	out := map[string]*int64{}
	for _, m := range g.Data {
		switch {
		case m.TotalValue != nil:
			out[m.Name] = count(m.TotalValue.Value)
		case len(m.Values) > 0:
			out[m.Name] = count(m.Values[len(m.Values)-1].Value)
		}
	}
	return out
}

func insights(ctx context.Context, g metagraph.Graph, token, path string, q url.Values) (map[string]*int64, error) {
	var res graphInsights
	if _, err := g.HTTP(token).Get(ctx, g.URL(path), g.Auth(q, token), &res, nil); err != nil {
		return nil, err
	}
	return res.values(), nil
}

type facebookSource struct{ c SourceConfig }

func (s facebookSource) graph(cred social.Credential) metagraph.Graph {
	return metagraph.Graph{Base: s.c.host(social.Facebook, "https://graph.facebook.com") + "/v27.0", AppSecret: appSecret(cred, s.c.MetaAppSecret), Client: s.c.Client}
}

func (s facebookSource) Post(ctx context.Context, cred social.Credential, _ social.Account, post PostRef) (Metrics, error) {
	v, err := insights(ctx, s.graph(cred), cred.AccessToken, "/"+url.PathEscape(post.ExternalID)+"/insights",
		url.Values{"metric": {"post_media_view,post_total_media_view_unique,post_reactions_like_total"}})
	if err != nil {
		return Metrics{}, err
	}
	return Metrics{Views: v["post_media_view"], Reach: v["post_total_media_view_unique"], Likes: v["post_reactions_like_total"]}, nil
}

func (s facebookSource) Account(ctx context.Context, cred social.Credential, acct social.Account) (AccountMetrics, error) {
	v, err := insights(ctx, s.graph(cred), cred.AccessToken, "/"+url.PathEscape(acct.ExternalAccountID)+"/insights",
		url.Values{"metric": {"page_follows,page_total_media_view_unique"}, "period": {"day"}})
	if err != nil {
		return AccountMetrics{}, err
	}
	return AccountMetrics{Followers: v["page_follows"], Reach: v["page_total_media_view_unique"]}, nil
}

type instagramSource struct{ c SourceConfig }

func (s instagramSource) graph(cred social.Credential) metagraph.Graph {
	return metagraph.Graph{Base: s.c.host(social.Instagram, "https://graph.facebook.com") + "/v27.0", AppSecret: appSecret(cred, s.c.MetaAppSecret), Client: s.c.Client}
}

func (s instagramSource) Post(ctx context.Context, cred social.Credential, _ social.Account, post PostRef) (Metrics, error) {
	v, err := insights(ctx, s.graph(cred), cred.AccessToken, "/"+url.PathEscape(post.ExternalID)+"/insights",
		url.Values{"metric": {"views,reach,likes,comments,saved,shares,total_interactions"}})
	if err != nil {
		return Metrics{}, err
	}
	return Metrics{Views: v["views"], Reach: v["reach"], Likes: v["likes"], Comments: v["comments"], Saves: v["saved"], Shares: v["shares"],
		Engagements: v["total_interactions"]}, nil
}

func (s instagramSource) Account(ctx context.Context, cred social.Credential, acct social.Account) (AccountMetrics, error) {
	v, err := insights(ctx, s.graph(cred), cred.AccessToken, "/"+url.PathEscape(acct.ExternalAccountID)+"/insights",
		url.Values{"metric": {"reach,profile_views"}, "period": {"day"}, "metric_type": {"total_value"}})
	if err != nil {
		return AccountMetrics{}, err
	}
	// The follower total is not in the researched insight metrics (follower_count is a daily change): left N/A.
	return AccountMetrics{Reach: v["reach"], ProfileViews: v["profile_views"]}, nil
}

type threadsSource struct{ c SourceConfig }

func (s threadsSource) graph(cred social.Credential) metagraph.Graph {
	return metagraph.Graph{Base: s.c.host(social.Threads, "https://graph.threads.com") + "/v1.0", AppSecret: appSecret(cred, s.c.ThreadsAppSecret), Client: s.c.Client}
}

func (s threadsSource) Post(ctx context.Context, cred social.Credential, _ social.Account, post PostRef) (Metrics, error) {
	v, err := insights(ctx, s.graph(cred), cred.AccessToken, "/"+url.PathEscape(post.ExternalID)+"/insights",
		url.Values{"metric": {"views,likes,replies,reposts,quotes,shares"}})
	if err != nil {
		return Metrics{}, err
	}
	return Metrics{Views: v["views"], Likes: v["likes"], Comments: v["replies"], Shares: sum(v["reposts"], v["quotes"], v["shares"])}, nil
}

func (s threadsSource) Account(ctx context.Context, cred social.Credential, acct social.Account) (AccountMetrics, error) {
	v, err := insights(ctx, s.graph(cred), cred.AccessToken, "/"+url.PathEscape(acct.ExternalAccountID)+"/threads_insights",
		url.Values{"metric": {"followers_count"}})
	if err != nil {
		return AccountMetrics{}, err
	}
	return AccountMetrics{Followers: v["followers_count"]}, nil
}

// --- X -------------------------------------------------------------------------------------------------------------

type xSource struct{ c SourceConfig }

func (s xSource) Post(ctx context.Context, cred social.Credential, _ social.Account, post PostRef) (Metrics, error) {
	var res struct {
		Data []struct {
			PublicMetrics map[string]any `json:"public_metrics"`
		} `json:"data"`
	}
	if _, err := s.c.bearer(cred).Get(ctx, s.c.host(social.X, "https://api.x.com")+"/2/tweets",
		url.Values{"ids": {post.ExternalID}, "tweet.fields": {"public_metrics"}}, &res, nil); err != nil {
		return Metrics{}, err
	}
	if len(res.Data) == 0 {
		return Metrics{}, ErrPostGone
	}
	m := res.Data[0].PublicMetrics
	return Metrics{Impressions: count(m["impression_count"]), Likes: count(m["like_count"]), Comments: count(m["reply_count"]),
		Shares: sum(count(m["retweet_count"]), count(m["quote_count"])), Saves: count(m["bookmark_count"])}, nil
}

func (xSource) Account(context.Context, social.Credential, social.Account) (AccountMetrics, error) {
	return AccountMetrics{}, ErrNoMetrics
}

// --- TikTok --------------------------------------------------------------------------------------------------------

type tiktokSource struct{ c SourceConfig }

func (s tiktokSource) api(path string) string {
	return s.c.host(social.TikTok, "https://open.tiktokapis.com") + path
}

func (s tiktokSource) Post(ctx context.Context, cred social.Credential, _ social.Account, post PostRef) (Metrics, error) {
	var res struct {
		Data struct {
			Videos []map[string]any `json:"videos"`
		} `json:"data"`
	}
	body := map[string]any{"filters": map[string]any{"video_ids": []string{post.ExternalID}}}
	if _, err := s.c.bearer(cred).JSON(ctx, http.MethodPost, s.api("/v2/video/query/?fields=id,like_count,comment_count,share_count,view_count"),
		body, &res, nil); err != nil {
		return Metrics{}, err
	}
	if len(res.Data.Videos) == 0 {
		return Metrics{}, ErrPostGone
	}
	v := res.Data.Videos[0]
	return Metrics{Views: count(v["view_count"]), VideoViews: count(v["view_count"]), Likes: count(v["like_count"]), Comments: count(v["comment_count"]),
		Shares: count(v["share_count"])}, nil
}

func (s tiktokSource) Account(ctx context.Context, cred social.Credential, _ social.Account) (AccountMetrics, error) {
	var res struct {
		Data struct {
			User map[string]any `json:"user"`
		} `json:"data"`
	}
	if _, err := s.c.bearer(cred).Get(ctx, s.api("/v2/user/info/"), url.Values{"fields": {"follower_count"}}, &res, nil); err != nil {
		return AccountMetrics{}, err
	}
	return AccountMetrics{Followers: count(res.Data.User["follower_count"])}, nil
}

// --- YouTube -------------------------------------------------------------------------------------------------------

type youtubeSource struct{ c SourceConfig }

func (s youtubeSource) Post(ctx context.Context, cred social.Credential, _ social.Account, post PostRef) (Metrics, error) {
	var res struct {
		Items []struct {
			Statistics map[string]any `json:"statistics"`
		} `json:"items"`
	}
	if _, err := s.c.bearer(cred).Get(ctx, s.c.host(social.YouTube, "https://youtube.googleapis.com")+"/youtube/v3/videos",
		url.Values{"part": {"statistics"}, "id": {post.ExternalID}}, &res, nil); err != nil {
		return Metrics{}, err
	}
	if len(res.Items) == 0 {
		return Metrics{}, ErrPostGone
	}
	v := res.Items[0].Statistics
	return Metrics{Views: count(v["viewCount"]), VideoViews: count(v["viewCount"]), Likes: count(v["likeCount"]), Comments: count(v["commentCount"])}, nil
}

func (youtubeSource) Account(context.Context, social.Credential, social.Account) (AccountMetrics, error) {
	return AccountMetrics{}, ErrNoMetrics
}

// --- LinkedIn ------------------------------------------------------------------------------------------------------

type linkedinSource struct{ c SourceConfig }

// Post reads organization share statistics; member (personal) post analytics needs a permission the app does not ask for.
func (s linkedinSource) Post(ctx context.Context, cred social.Credential, acct social.Account, post PostRef) (Metrics, error) {
	org := acct.ExternalAccountID
	if !strings.HasPrefix(org, "urn:li:") {
		org = "urn:li:organization:" + org
	}
	if !strings.HasPrefix(org, "urn:li:organization:") {
		return Metrics{}, ErrNoMetrics
	}
	param := "shares"
	if strings.HasPrefix(post.ExternalID, "urn:li:ugcPost:") {
		param = "ugcPosts"
	}
	// Rest.li 2.0 wants List(...) literal with its members percent-encoded.
	u := s.c.host(social.LinkedIn, "https://api.linkedin.com") + "/rest/organizationalEntityShareStatistics?q=organizationalEntity&organizationalEntity=" +
		url.QueryEscape(org) + "&" + param + "=List(" + url.QueryEscape(post.ExternalID) + ")"
	h := s.c.bearer(cred)
	h.Header.Set("Linkedin-Version", "202611")
	h.Header.Set("X-Restli-Protocol-Version", "2.0.0")
	var res struct {
		Elements []struct {
			Total map[string]any `json:"totalShareStatistics"`
		} `json:"elements"`
	}
	if _, err := h.Get(ctx, u, nil, &res, nil); err != nil {
		return Metrics{}, err
	}
	if len(res.Elements) == 0 {
		return Metrics{}, nil // no statistics yet: ask again later
	}
	v := res.Elements[0].Total
	return Metrics{Impressions: count(v["impressionCount"]), Reach: count(v["uniqueImpressionsCount"]), LinkClicks: count(v["clickCount"]),
		Likes: count(v["likeCount"]), Comments: count(v["commentCount"]), Shares: count(v["shareCount"])}, nil
}

func (linkedinSource) Account(context.Context, social.Credential, social.Account) (AccountMetrics, error) {
	return AccountMetrics{}, ErrNoMetrics
}

// --- Pinterest -----------------------------------------------------------------------------------------------------

type pinterestSource struct{ c SourceConfig }

func (s pinterestSource) Post(ctx context.Context, cred social.Credential, _ social.Account, post PostRef) (Metrics, error) {
	now := s.c.Now().UTC()
	start := post.PublishedAt.UTC()
	if oldest := now.AddDate(0, 0, -89); start.Before(oldest) {
		start = oldest
	}
	var res map[string]struct {
		Lifetime map[string]any `json:"lifetime_metrics"`
		Summary  map[string]any `json:"summary_metrics"`
	}
	if _, err := s.c.bearer(cred).Get(ctx, s.c.host(social.Pinterest, "https://api.pinterest.com")+"/v5/pins/"+url.PathEscape(post.ExternalID)+"/analytics",
		url.Values{"start_date": {start.Format(time.DateOnly)}, "end_date": {now.Format(time.DateOnly)},
			"metric_types": {"IMPRESSION,SAVE,OUTBOUND_CLICK,TOTAL_COMMENTS,TOTAL_REACTIONS"}}, &res, nil); err != nil {
		return Metrics{}, err
	}
	all := res["all"]
	return Metrics{Impressions: count(all.Summary["IMPRESSION"]), Saves: count(all.Summary["SAVE"]), LinkClicks: count(all.Summary["OUTBOUND_CLICK"]),
		Comments: count(all.Lifetime["TOTAL_COMMENTS"]), Likes: count(all.Lifetime["TOTAL_REACTIONS"])}, nil
}

func (pinterestSource) Account(context.Context, social.Credential, social.Account) (AccountMetrics, error) {
	return AccountMetrics{}, ErrNoMetrics
}

// --- LINE Official Account -----------------------------------------------------------------------------------------

type lineSource struct{ c SourceConfig }

func (s lineSource) api(path string) string {
	return s.c.host(social.LineOA, "https://api.line.me") + path
}

// Post reads the statistics of a broadcast by its request id; values under 20 are reported as null by LINE.
func (s lineSource) Post(ctx context.Context, cred social.Credential, _ social.Account, post PostRef) (Metrics, error) {
	if s.c.Now().Sub(post.PublishedAt) > 14*24*time.Hour {
		return Metrics{}, ErrNoMetrics // LINE stops updating after 14 days
	}
	var res struct {
		Overview map[string]any `json:"overview"`
	}
	if _, err := s.c.bearer(cred).Get(ctx, s.api("/v2/bot/insight/message/event"), url.Values{"requestId": {post.ExternalID}}, &res, nil); err != nil {
		return Metrics{}, err
	}
	v := res.Overview
	return Metrics{Reach: count(v["uniqueImpression"]), LinkClicks: count(v["uniqueClick"]), VideoViews: count(v["uniqueMediaPlayed"])}, nil
}

func (s lineSource) Account(ctx context.Context, cred social.Credential, _ social.Account) (AccountMetrics, error) {
	var res struct {
		Status    string `json:"status"`
		Followers any    `json:"followers"`
	}
	// The figures of a day are ready the next day (Japan time).
	day := s.c.Now().In(time.FixedZone("JST", 9*3600)).AddDate(0, 0, -1).Format("20060102")
	if _, err := s.c.bearer(cred).Get(ctx, s.api("/v2/bot/insight/followers"), url.Values{"date": {day}}, &res, nil); err != nil {
		return AccountMetrics{}, err
	}
	if res.Status != "ready" {
		return AccountMetrics{}, nil // asked, nothing yet
	}
	return AccountMetrics{Followers: count(res.Followers)}, nil
}

// --- Bluesky -------------------------------------------------------------------------------------------------------

type blueskySource struct{ c SourceConfig }

func (s blueskySource) host(acct social.Account) (string, error) {
	if h := s.c.Hosts[social.Bluesky]; h != "" {
		return h, nil
	}
	if acct.InstanceURL == "" {
		return "https://bsky.social", nil
	}
	return adapterkit.InstanceURL(acct.InstanceURL)
}

func (s blueskySource) Post(ctx context.Context, cred social.Credential, acct social.Account, post PostRef) (Metrics, error) {
	host, err := s.host(acct)
	if err != nil {
		return Metrics{}, err
	}
	var res struct {
		Posts []map[string]any `json:"posts"`
	}
	if _, err := s.c.bearer(cred).Get(ctx, host+"/xrpc/app.bsky.feed.getPosts", url.Values{"uris": {post.ExternalID}}, &res, nil); err != nil {
		return Metrics{}, err
	}
	if len(res.Posts) == 0 {
		return Metrics{}, ErrPostGone
	}
	v := res.Posts[0]
	return Metrics{Views: count(v["viewCount"]), Likes: count(v["likeCount"]), Comments: count(v["replyCount"]),
		Shares: sum(count(v["repostCount"]), count(v["quoteCount"])), Saves: count(v["bookmarkCount"])}, nil
}

func (s blueskySource) Account(ctx context.Context, cred social.Credential, acct social.Account) (AccountMetrics, error) {
	host, err := s.host(acct)
	if err != nil {
		return AccountMetrics{}, err
	}
	var res map[string]any
	if _, err := s.c.bearer(cred).Get(ctx, host+"/xrpc/app.bsky.actor.getProfile", url.Values{"actor": {acct.ExternalAccountID}}, &res, nil); err != nil {
		return AccountMetrics{}, err
	}
	return AccountMetrics{Followers: count(res["followersCount"])}, nil
}

// --- Mastodon ------------------------------------------------------------------------------------------------------

type mastodonSource struct{ c SourceConfig }

func (s mastodonSource) host(acct social.Account) (string, error) {
	if h := s.c.Hosts[social.Mastodon]; h != "" {
		return h, nil
	}
	return adapterkit.InstanceURL(acct.InstanceURL)
}

func (s mastodonSource) Post(ctx context.Context, cred social.Credential, acct social.Account, post PostRef) (Metrics, error) {
	host, err := s.host(acct)
	if err != nil {
		return Metrics{}, err
	}
	var v map[string]any
	if _, err := s.c.bearer(cred).Get(ctx, host+"/api/v1/statuses/"+url.PathEscape(post.ExternalID), nil, &v, nil); err != nil {
		// The documented answer for a status that no longer exists (docs.joinmastodon.org/methods/statuses).
		var se *social.Error
		if errors.As(err, &se) && se.HTTPStatus == http.StatusNotFound && strings.Contains(se.Message, "Record not found") {
			return Metrics{}, ErrPostGone
		}
		return Metrics{}, err
	}
	return Metrics{Likes: count(v["favourites_count"]), Comments: count(v["replies_count"]),
		Shares: sum(count(v["reblogs_count"]), count(v["quotes_count"]))}, nil
}

func (s mastodonSource) Account(ctx context.Context, cred social.Credential, acct social.Account) (AccountMetrics, error) {
	host, err := s.host(acct)
	if err != nil {
		return AccountMetrics{}, err
	}
	var v map[string]any
	if _, err := s.c.bearer(cred).Get(ctx, host+"/api/v1/accounts/verify_credentials", nil, &v, nil); err != nil {
		return AccountMetrics{}, err
	}
	return AccountMetrics{Followers: count(v["followers_count"])}, nil
}
