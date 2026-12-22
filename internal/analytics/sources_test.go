package analytics_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/analytics"
	"github.com/kittithon-p/dream-social/internal/social"
)

// stubPlatforms answers each documented endpoint with the documented shape.
func stubPlatforms(t *testing.T, hits *[]string) map[string]analytics.Source {
	t.Helper()
	answers := map[string]string{
		"/v27.0/p1/insights":                        `{"data":[{"name":"post_media_view","values":[{"value":100}]},{"name":"post_reactions_like_total","values":[{"value":7}]}]}`,
		"/v27.0/ig1/insights":                       `{"data":[{"name":"views","values":[{"value":50}]},{"name":"saved","values":[{"value":3}]},{"name":"total_interactions","total_value":{"value":9}}]}`,
		"/v1.0/th1/insights":                        `{"data":[{"name":"likes","values":[{"value":4}]},{"name":"reposts","values":[{"value":1}]},{"name":"quotes","values":[{"value":2}]}]}`,
		"/2/tweets":                                 `{"data":[{"public_metrics":{"like_count":5,"reply_count":0,"retweet_count":2,"impression_count":300}}]}`,
		"/v2/video/query/":                          `{"data":{"videos":[{"like_count":8,"view_count":90}]}}`,
		"/youtube/v3/videos":                        `{"items":[{"statistics":{"viewCount":"12345","likeCount":"10"}}]}`,
		"/rest/organizationalEntityShareStatistics": `{"elements":[{"totalShareStatistics":{"impressionCount":40,"clickCount":2,"likeCount":1}}]}`,
		"/v5/pins/pin1/analytics":                   `{"all":{"summary_metrics":{"IMPRESSION":240,"SAVE":20},"lifetime_metrics":{"TOTAL_COMMENTS":10}}}`,
		"/v2/bot/insight/message/event":             `{"overview":{"uniqueImpression":82,"uniqueClick":null}}`,
		"/xrpc/app.bsky.feed.getPosts":              `{"posts":[{"likeCount":3,"repostCount":1}]}`,
		"/api/v1/statuses/st1":                      `{"favourites_count":6,"reblogs_count":0,"replies_count":1}`,
		"/api/v1/accounts/verify_credentials":       `{"followers_count":42}`,
		"/xrpc/app.bsky.actor.getProfile":           `{"followersCount":43}`,
		"/v2/user/info/":                            `{"data":{"user":{"follower_count":44}}}`,
		"/v27.0/acct/insights":                      `{"data":[{"name":"page_follows","values":[{"value":45}]}]}`,
		"/v1.0/acct/threads_insights":               `{"data":[{"name":"followers_count","total_value":{"value":46}}]}`,
		"/v2/bot/insight/followers":                 `{"status":"ready","followers":47,"targetedReaches":1}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits != nil {
			*hits = append(*hits, r.URL.Path+"?"+r.URL.RawQuery)
		}
		body, ok := answers[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	hosts := map[string]string{}
	for _, p := range []string{social.Facebook, social.Instagram, social.Threads, social.X, social.TikTok, social.YouTube, social.LinkedIn, social.Pinterest,
		social.LineOA, social.Bluesky, social.Mastodon} {
		hosts[p] = srv.URL
	}
	return analytics.Sources(analytics.SourceConfig{Client: srv.Client(), Hosts: hosts})
}

func show(v *int64) int64 {
	if v == nil {
		return -1 // N/A
	}
	return *v
}

func TestPostMetricsFromDocumentedShapes(t *testing.T) {
	sources := stubPlatforms(t, nil)
	cred := social.Credential{AccessToken: "token"}
	cases := []struct {
		provider, id, org string
		// views, likes, comments, shares; -1 = not reported
		want [4]int64
	}{
		{social.Facebook, "p1", "", [4]int64{100, 7, -1, -1}},
		{social.Instagram, "ig1", "", [4]int64{50, -1, -1, -1}},
		{social.Threads, "th1", "", [4]int64{-1, 4, -1, 3}},
		{social.X, "1", "", [4]int64{-1, 5, 0, 2}},
		{social.TikTok, "v1", "", [4]int64{90, 8, -1, -1}},
		{social.YouTube, "y1", "", [4]int64{12345, 10, -1, -1}},
		{social.LinkedIn, "urn:li:share:1", "urn:li:organization:5", [4]int64{-1, 1, -1, -1}},
		{social.Pinterest, "pin1", "", [4]int64{-1, -1, 10, -1}},
		{social.LineOA, "req1", "", [4]int64{-1, -1, -1, -1}},
		{social.Bluesky, "at://x", "", [4]int64{-1, 3, -1, 1}},
		{social.Mastodon, "st1", "", [4]int64{-1, 6, 1, 0}},
	}
	for _, c := range cases {
		m, err := sources[c.provider].Post(context.Background(), cred, social.Account{ExternalAccountID: c.org},
			analytics.PostRef{ExternalID: c.id, PublishedAt: time.Now().Add(-time.Hour)})
		if err != nil {
			t.Errorf("%s: %v", c.provider, err)
			continue
		}
		if got := [4]int64{show(m.Views), show(m.Likes), show(m.Comments), show(m.Shares)}; got != c.want {
			t.Errorf("%s: views/likes/comments/shares = %v, want %v", c.provider, got, c.want)
		}
	}
}

func TestAccountMetrics(t *testing.T) {
	sources := stubPlatforms(t, nil)
	cred := social.Credential{AccessToken: "token"}
	for provider, want := range map[string]int64{social.Mastodon: 42, social.Bluesky: 43, social.TikTok: 44, social.Facebook: 45, social.Threads: 46, social.LineOA: 47} {
		m, err := sources[provider].Account(context.Background(), cred, social.Account{ExternalAccountID: "acct"})
		if err != nil || show(m.Followers) != want {
			t.Errorf("%s: followers = %d, %v; want %d", provider, show(m.Followers), err, want)
		}
	}
	for _, provider := range []string{social.X, social.YouTube, social.LinkedIn, social.Pinterest} {
		if _, err := sources[provider].Account(context.Background(), cred, social.Account{}); !errors.Is(err, analytics.ErrNoMetrics) {
			t.Errorf("%s: %v", provider, err)
		}
	}
}

func TestLinkedInQueryAndTokenPlacement(t *testing.T) {
	var hits []string
	sources := stubPlatforms(t, &hits)
	_, err := sources[social.LinkedIn].Post(context.Background(), social.Credential{AccessToken: "secret-token"}, social.Account{ExternalAccountID: "5"},
		analytics.PostRef{ExternalID: "urn:li:ugcPost:9"})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || !strings.Contains(hits[0], "ugcPosts=List(urn%3Ali%3AugcPost%3A9)") || strings.Contains(hits[0], "secret-token") {
		t.Fatalf("request = %v", hits)
	}
}
