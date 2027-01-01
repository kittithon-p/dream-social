package integrations_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/integrations"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

// storedByTheEarlierReader gives the stored article, and what its posts have seen of it, the hash written while header,
// footer and aside were left out of an article.
func storedByTheEarlierReader(f *fixture) {
	f.t.Helper()
	var url, title, excerpt, body, image string
	var tags []string
	err := f.env.Pool.QueryRow(context.Background(), "SELECT url, title, excerpt, body_text, COALESCE(feature_image_url, ''), tags FROM articles").
		Scan(&url, &title, &excerpt, &body, &image, &tags)
	if err != nil {
		f.t.Fatal(err)
	}
	raw, _ := json.Marshal([]any{url, title, excerpt, body, image, tags, nil}) // the last is the expiry
	sum := sha256.Sum256(raw)
	f.exec("UPDATE articles SET content_hash = $1", sum[:])
	f.exec("UPDATE article_post_syncs SET handled_hash = $1", sum[:])
}

// An article imported while header, footer and aside were left out of its text reads differently now although nobody
// edited it. The text of the first poll stands for such an article: it is what the earlier reader made of the later ones.
func rereadFeed(t *testing.T) (f *fixture, post string, poll func(description string)) {
	var desc atomic.Value
	desc.Store("<p>Apply by the 10th.</p>")
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `<rss version="2.0"><channel><item><title>News</title><link>https://example.com/1</link><guid>g1</guid><description><![CDATA[`+
			desc.Load().(string)+`]]></description></item></channel></rss>`)
	}))
	t.Cleanup(feed.Close)
	f = setup(t, nil)
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/integrations"), map[string]any{"brand_id": f.o.BrandA, "type": "rss", "name": "feed", "base_url": feed.URL + "/feed"}).Expect(201)
	poll = func(description string) {
		t.Helper()
		desc.Store(description)
		f.exec("UPDATE integrations SET next_poll_at = now()")
		if err := f.svc.PollDue(context.Background()); err != nil {
			t.Fatal(err)
		}
		f.drain()
	}
	poll("<p>Apply by the 10th.</p>")
	post = f.scheduledPost(f.account("Page"))
	f.expect(post, "SCHEDULED", "SCHEDULED", "1")
	storedByTheEarlierReader(f)
	return f, post, poll
}

func TestAnArticleReadMoreFullyIsNotAnEdit(t *testing.T) {
	f, post, poll := rereadFeed(t)
	asked := f.scalar("SELECT count(*) FROM notifications")
	full := "<header>Admissions</header><p>Apply by the 10th.</p><aside>Round 3</aside><footer>Registrar</footer>"
	poll(full)
	f.expect(post, "SCHEDULED", "SCHEDULED", "1")
	if len(f.events) != 0 || f.scalar("SELECT count(*) FROM notifications") != asked {
		t.Fatalf("events = %+v, notifications %s then %s", f.events, asked, f.scalar("SELECT count(*) FROM notifications"))
	}
	got := f.scalar("SELECT revision || '|' || excerpt || '|' || body_text FROM articles")
	if !strings.HasPrefix(got, "1|Admissions") || strings.Count(got, "Registrar") != 2 {
		t.Fatalf("article = %q, want revision 1 with the whole text", got)
	}
	// From here on a change inside a header is an edit like any other.
	poll(strings.Replace(full, "Admissions", "Admissions closed", 1))
	f.expect(post, "PENDING_REVIEW", "PENDING_REVIEW", "0")
}

func TestAnEditIsStillSeenOnTheFirstReadingAfterTheUpdate(t *testing.T) {
	f, post, poll := rereadFeed(t)
	poll("<header>Admissions</header><p>Apply by the 15th.</p>")
	f.expect(post, "PENDING_REVIEW", "PENDING_REVIEW", "0")
	if len(f.events) != 1 || f.events[0].Event != integrations.EventUpdated {
		t.Fatalf("events = %+v", f.events)
	}
}

// An article with neither reads the same both ways, and what it gets later is an edit like any other.
func TestAnAsideAddedLaterIsAnEdit(t *testing.T) {
	f, post, poll := rereadFeed(t)
	poll("<p>Apply by the 10th.</p>")
	f.expect(post, "SCHEDULED", "SCHEDULED", "1")
	if len(f.events) != 0 {
		t.Fatalf("events = %+v", f.events)
	}
	poll("<aside>Correction: the date is the 5th.</aside><p>Apply by the 10th.</p>")
	f.expect(post, "PENDING_REVIEW", "PENDING_REVIEW", "0")
	if len(f.events) != 1 || f.events[0].Event != integrations.EventUpdated {
		t.Fatalf("events = %+v", f.events)
	}
}

// Ghost and WordPress read their HTML with the same reader.
func TestACMSArticleReadMoreFullyIsNotAnEdit(t *testing.T) {
	for _, cms := range []string{"ghost", "wordpress"} {
		t.Run(cms, func(t *testing.T) {
			var html atomic.Value
			html.Store("<p>Text</p>")
			site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				body := html.Load().(string)
				if cms == "ghost" {
					_, _ = io.WriteString(w, `{"posts":[{"id":"7","title":"T","url":"https://blog.example.com/p/","html":"`+body+`","status":"published"}]}`)
					return
				}
				_, _ = io.WriteString(w, `{"id":7,"link":"https://blog.example.com/p/","title":{"rendered":"T"},"excerpt":{"rendered":"`+body+`"},"content":{"rendered":"`+body+`"},"status":"publish"}`)
			}))
			t.Cleanup(site.Close)
			f := setup(t, nil)
			create := map[string]any{"brand_id": f.o.BrandA, "type": cms, "name": "blog", "base_url": site.URL}
			if cms == "ghost" {
				create["credentials"] = map[string]any{"admin_api_key": "kid:00ff00ff"}
			}
			d := apitest.Data[integrations.DTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/integrations"), create).Expect(201))
			send := func(updated string) {
				t.Helper()
				var payload []byte
				var header map[string]string
				if cms == "ghost" {
					payload = []byte(`{"post":{"current":{"id":"7","updated_at":"` + updated + `"},"previous":{}}}`)
					ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
					m := hmac.New(sha256.New, []byte(d.WebhookSecret))
					m.Write([]byte(string(payload) + ts))
					header = map[string]string{"X-Ghost-Signature": "sha256=" + hex.EncodeToString(m.Sum(nil)) + ", t=" + ts}
				} else {
					payload = []byte(`{"event":"article.updated","article":{"id":7,"updated_at":"` + updated + `"}}`)
					header = signed(d.WebhookSecret, payload, time.Now())
				}
				f.env.Raw("POST", f.env.URL+"/webhooks/inbound/"+d.ID.String(), payload, header).Expect(200)
				f.drain()
			}
			send("2026-01-01T00:00:00Z")
			storedByTheEarlierReader(f)
			html.Store("<header>Section</header><p>Text</p>")
			send("2026-01-01T00:00:01Z")
			got := f.scalar("SELECT revision || '|' || body_text FROM articles")
			if len(f.events) != 1 || !strings.HasPrefix(got, "1|Section") {
				t.Fatalf("article = %q, events = %+v, want the new text without an update event", got, f.events)
			}
		})
	}
}
