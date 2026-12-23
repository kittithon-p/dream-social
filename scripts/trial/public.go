package main

// Reading what the public sees, without signing in:
//   Bluesky: com.atproto.repo.listRecords on the account's own server ("Does not require auth") lists every post
//   record; app.bsky.feed.getPosts on https://public.api.bsky.app says whether the public service shows it
//   (https://bsky.network/docs/api-directory).
//   Mastodon: GET /api/v1/accounts/:id and /api/v1/accounts/:id/statuses (public statuses need no token,
//   https://docs.joinmastodon.org/methods/accounts/).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/bluesky"
	"github.com/kittithon-p/dream-social/internal/social/mastodon"
)

// PublicHosts replaces the platforms' addresses in tests; empty values are the real ones.
type PublicHosts struct {
	PDS      string
	AppView  string
	Mastodon string
	Client   *http.Client
}

type publicPost struct {
	ID      string // as stored in external_post_id
	Text    string
	ReplyTo string
	Images  int
	NoAlt   int
	Video   bool
}

const maxPages = 10 // a throwaway account has far fewer than 1,000 posts

func (t *Trial) get(ctx context.Context, address string, q url.Values, into any) error {
	client := t.Public.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	if len(q) > 0 {
		address += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the public read of %s answered %d", req.URL.Host+req.URL.Path, res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(into)
}

func (t *Trial) publicPosts(ctx context.Context, a Account) ([]publicPost, error) {
	if a.Provider == social.Mastodon {
		return t.mastodonPosts(ctx, a)
	}
	return t.blueskyPosts(ctx, a)
}

func or(v, fallback string) string {
	if v != "" {
		return strings.TrimRight(v, "/")
	}
	return strings.TrimRight(fallback, "/")
}

func (t *Trial) blueskyPosts(ctx context.Context, a Account) ([]publicPost, error) {
	cred, err := t.credential(ctx, a)
	if err != nil {
		return nil, fmt.Errorf("the account's server is stored with its credential: %w", err)
	}
	server := "https://bsky.social"
	for _, raw := range []string{cred.Extra[bluesky.ExtraPDS], deref(a.InstanceUrl)} {
		if raw != "" {
			server = raw
			break
		}
	}
	var out []publicPost
	cursor := ""
	for range maxPages {
		var page struct {
			Cursor  string `json:"cursor"`
			Records []struct {
				URI   string `json:"uri"`
				Value struct {
					Text  string `json:"text"`
					Reply *struct {
						Parent struct {
							URI string `json:"uri"`
						} `json:"parent"`
					} `json:"reply"`
					Embed *struct {
						Type   string `json:"$type"`
						Images []struct {
							Alt string `json:"alt"`
						} `json:"images"`
					} `json:"embed"`
				} `json:"value"`
			} `json:"records"`
		}
		q := url.Values{"repo": {a.ExternalAccountID}, "collection": {"app.bsky.feed.post"}, "limit": {"100"}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		if err := t.get(ctx, or(t.Public.PDS, server)+"/xrpc/com.atproto.repo.listRecords", q, &page); err != nil {
			return nil, err
		}
		for _, r := range page.Records {
			p := publicPost{ID: r.URI, Text: r.Value.Text}
			if r.Value.Reply != nil {
				p.ReplyTo = r.Value.Reply.Parent.URI
			}
			if e := r.Value.Embed; e != nil {
				p.Video = e.Type == "app.bsky.embed.video"
				p.Images = len(e.Images)
				for _, i := range e.Images {
					if i.Alt == "" {
						p.NoAlt++
					}
				}
			}
			out = append(out, p)
		}
		if cursor = page.Cursor; cursor == "" || len(page.Records) == 0 {
			break
		}
	}
	return out, t.blueskyVisible(ctx, out)
}

// blueskyVisible reports posts that exist in the account but are not shown by the public service.
func (t *Trial) blueskyVisible(ctx context.Context, posts []publicPost) error {
	for start := 0; start < len(posts); start += 25 {
		batch := posts[start:min(start+25, len(posts))]
		q := url.Values{}
		for _, p := range batch {
			q.Add("uris", p.ID)
		}
		var res struct {
			Posts []struct {
				URI string `json:"uri"`
			} `json:"posts"`
		}
		if err := t.get(ctx, or(t.Public.AppView, "https://public.api.bsky.app")+"/xrpc/app.bsky.feed.getPosts", q, &res); err != nil {
			return err
		}
		shown := map[string]bool{}
		for _, p := range res.Posts {
			shown[p.URI] = true
		}
		for _, p := range batch {
			if !shown[p.ID] {
				t.say("note: not (yet) shown by the public service: %s", p.ID)
			}
		}
	}
	return nil
}

var (
	breaks = regexp.MustCompile(`(?i)<br\s*/?>|</p>`)
	tags   = regexp.MustCompile(`<[^>]*>`)
)

func (t *Trial) mastodonPosts(ctx context.Context, a Account) ([]publicPost, error) {
	cred, err := t.credential(ctx, a)
	if err != nil {
		return nil, fmt.Errorf("the numeric account id is stored with the credential: %w", err)
	}
	id := cred.Extra[mastodon.ExtraAccountID]
	user, host, _ := strings.Cut(t.Account, "@")
	instance, err := url.Parse(deref(a.InstanceUrl))
	if err != nil || id == "" || !strings.EqualFold(instance.Host, host) {
		return nil, errors.New("refusing to go on: the stored account is not on the server TRIAL_ACCOUNT names")
	}
	base := or(t.Public.Mastodon, "https://"+instance.Host)
	var who struct {
		Username string `json:"username"`
	}
	if err := t.get(ctx, base+"/api/v1/accounts/"+url.PathEscape(id), nil, &who); err != nil {
		return nil, err
	}
	if !strings.EqualFold(who.Username, user) {
		return nil, fmt.Errorf("refusing to go on: the account on the server is %q, not the one named", who.Username)
	}
	var out []publicPost
	max := ""
	for range maxPages {
		var page []struct {
			ID        string  `json:"id"`
			Content   string  `json:"content"`
			InReplyTo *string `json:"in_reply_to_id"`
			Reblog    any     `json:"reblog"`
			Media     []struct {
				Type        string  `json:"type"`
				Description *string `json:"description"`
			} `json:"media_attachments"`
		}
		q := url.Values{"limit": {"40"}}
		if max != "" {
			q.Set("max_id", max)
		}
		if err := t.get(ctx, base+"/api/v1/accounts/"+url.PathEscape(id)+"/statuses", q, &page); err != nil {
			return nil, err
		}
		if len(page) == 0 {
			break
		}
		for _, s := range page {
			max = s.ID
			if s.Reblog != nil {
				continue
			}
			p := publicPost{ID: s.ID, Text: html.UnescapeString(tags.ReplaceAllString(breaks.ReplaceAllString(s.Content, "\n"), ""))}
			if s.InReplyTo != nil {
				p.ReplyTo = *s.InReplyTo
			}
			for _, m := range s.Media {
				if m.Type == "image" {
					p.Images++
					if m.Description == nil || *m.Description == "" {
						p.NoAlt++
					}
				} else {
					p.Video = true
				}
			}
			out = append(out, p)
		}
	}
	return out, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
