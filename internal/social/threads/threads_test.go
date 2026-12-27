package threads

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	pt "github.com/kittithon-p/dream-social/internal/social/providertest"
)

const (
	token  = "TH-TOKEN-123456"
	secret = "TH-APP-SECRET-1"
	uid    = "9007199254740993"
)

func setup(t *testing.T) (*pt.Server, *Provider) {
	s := pt.New(t)
	s.On("GET", "/v1.0/"+uid+"/threads_publishing_limit", pt.Reply(200, map[string]any{"data": []any{map[string]any{"quota_usage": 1, "config": map[string]any{"quota_total": 250}}}}))
	s.On("GET", "/v1.0/m1", pt.Reply(200, map[string]any{"id": "m1", "permalink": "https://www.threads.com/@a/post/x"}))
	return s, newProvider(s)
}

func newProvider(s *pt.Server) *Provider {
	return New(Config{ClientID: "th1", ClientSecret: secret, BaseURL: s.URL, PollInterval: time.Millisecond, PollTimeout: time.Second}, s.Client)
}

func req(format, caption string, cp *pt.Checkpoints, media ...social.Media) social.PublishRequest {
	r := social.PublishRequest{Account: social.Account{ExternalAccountID: uid}, Format: format, Caption: caption, Media: media}
	if cp != nil {
		r.Checkpoint = cp.Func()
	}
	return r
}

func cred() social.Credential { return social.Credential{AccessToken: token} }

func status(codes ...string) pt.Handler {
	hs := make([]pt.Handler, 0, len(codes))
	for _, c := range codes {
		hs = append(hs, pt.Reply(200, map[string]any{"status": c}))
	}
	return pt.Seq(hs...)
}

func ids(v ...string) pt.Handler {
	hs := make([]pt.Handler, 0, len(v))
	for _, id := range v {
		hs = append(hs, pt.Reply(200, map[string]any{"id": id}))
	}
	return pt.Seq(hs...)
}

func TestTextPostAndReply(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/v1.0/"+uid+"/threads", ids("c1"))
	s.On("POST", "/v1.0/me/threads", ids("c2"))
	s.On("GET", "/v1.0/c1", status("IN_PROGRESS", "FINISHED"))
	s.On("GET", "/v1.0/c2", status("FINISHED"))
	s.On("POST", "/v1.0/"+uid+"/threads_publish", ids("m1", "r1"))
	cp := &pt.Checkpoints{}
	r := req(social.FormatText, "สวัสดี TCAS", cp)
	r.FirstComment = "#dek70"
	r.LinkURL = "https://sunnybooks.example/a"
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "id", res.ExternalID, "m1")
	pt.Equal(t, "url", res.URL, "https://www.threads.com/@a/post/x")
	pt.Equal(t, "reply", res.FirstCommentID, "r1")
	f := s.Last("POST", "/v1.0/"+uid+"/threads").Form
	pt.Equal(t, "media_type", f.Get("media_type"), "TEXT")
	pt.Equal(t, "text", f.Get("text"), "สวัสดี TCAS")
	pt.Equal(t, "link", f.Get("link_attachment"), "https://sunnybooks.example/a")
	pt.Equal(t, "reply_to_id", s.Last("POST", "/v1.0/me/threads").Form.Get("reply_to_id"), "m1")
	if cp.States[1]["container_id"] != "c1" {
		t.Fatalf("container not checkpointed before publish: %v", cp.States)
	}
	s.AssertNoSecretInPaths(t, token, secret)

	// A retry with the saved state creates nothing.
	before := len(s.All())
	r.PriorState = cp.Last()
	res, err = p.Publish(context.Background(), cred(), r)
	if err != nil || res.ExternalID != "m1" || len(s.All()) != before {
		t.Fatalf("retry: res=%+v err=%v calls=%d/%d", res, err, len(s.All()), before)
	}
}

// The renderer writes the link into the text: Threads makes the card from it, and must not get the link a second time.
func TestALinkInTheTextIsNotSentTwice(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/v1.0/"+uid+"/threads", ids("c1"))
	s.On("GET", "/v1.0/c1", status("FINISHED"))
	s.On("POST", "/v1.0/"+uid+"/threads_publish", ids("m1"))
	r := req(social.FormatText, "Hello\nhttps://sunnybooks.example/a", &pt.Checkpoints{})
	r.LinkURL = "https://sunnybooks.example/a"
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	f := s.Last("POST", "/v1.0/"+uid+"/threads").Form
	pt.Equal(t, "text", f.Get("text"), "Hello\nhttps://sunnybooks.example/a")
	pt.Equal(t, "link", f.Get("link_attachment"), "")
}

func TestCarouselResumeAndMediaForms(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/v1.0/"+uid+"/threads", func(w http.ResponseWriter, r pt.Request, _ int) {
		if r.Form.Get("media_type") == "CAROUSEL" {
			pt.Equal(t, "children", r.Form.Get("children"), "ch1,ch2")
			pt.JSON(w, 200, map[string]any{"id": "parent"})
			return
		}
		pt.Equal(t, "item", r.Form.Get("is_carousel_item"), "true")
		pt.Equal(t, "type", r.Form.Get("media_type"), "VIDEO")
		pt.Equal(t, "video_url", r.Form.Get("video_url"), "https://cdn.example/2.mp4")
		pt.JSON(w, 200, map[string]any{"id": "ch2"})
	})
	for _, id := range []string{"ch1", "ch2", "parent"} {
		s.On("GET", "/v1.0/"+id, status("FINISHED"))
	}
	s.On("POST", "/v1.0/"+uid+"/threads_publish", ids("m1"))
	r := req(social.FormatCarousel, "set", nil, pt.Image("https://cdn.example/1.jpg"), pt.Video("https://cdn.example/2.mp4", nil))
	r.PriorState = map[string]any{"children": []any{"ch1"}}
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "creates", s.Count("POST", "/v1.0/"+uid+"/threads"), 2)
}

func TestContainerErrorsAndUnsupported(t *testing.T) {
	s, p := setup(t)
	s.On("GET", "/v1.0/c1", pt.Reply(200, map[string]any{"status": "ERROR", "error_message": "bad video"}))
	r := req(social.FormatVideo, "x", nil, pt.Video("https://cdn.example/v.mp4", nil))
	r.PriorState = map[string]any{"container_id": "c1"}
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Permanent)

	s.On("GET", "/v1.0/c1", status("EXPIRED"))
	cp := &pt.Checkpoints{}
	r.Checkpoint = cp.Func()
	_, err = p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Retryable)
	if _, ok := cp.Last()["container_id"]; ok {
		t.Fatal("expired container not forgotten")
	}
	_, err = p.Publish(context.Background(), cred(), req(social.FormatStory, "x", nil, pt.Image("https://cdn.example/a.jpg")))
	pt.NotSupported(t, err)
}

func TestHTTPErrorMapping(t *testing.T) {
	pt.ErrorMapping(t, "POST", "/v1.0/"+uid+"/threads", func(s *pt.Server) {
		s.On("GET", "/v1.0/"+uid+"/threads_publishing_limit", pt.Reply(200, map[string]any{"data": []any{}}))
	}, func(s *pt.Server) error {
		_, err := newProvider(s).Publish(context.Background(), cred(), req(social.FormatText, "x", nil))
		return err
	}, token, secret)
}

func TestReconcile(t *testing.T) {
	s, p := setup(t)
	s.On("GET", "/v1.0/c1", status("PUBLISHED", "FINISHED"))
	s.On("POST", "/v1.0/"+uid+"/threads_publish", ids("m1"))
	r := req(social.FormatText, "x", nil)
	r.PriorState = map[string]any{"container_id": "c1"}
	res, err := p.Reconcile(context.Background(), cred(), r)
	if err != nil || !res.Found || res.ExternalID != "m1" {
		t.Fatalf("published: res=%+v err=%v", res, err)
	}
	res, err = p.Reconcile(context.Background(), cred(), r)
	if err != nil || res.Found || !res.Definitive {
		t.Fatalf("finished: res=%+v err=%v", res, err)
	}
	pt.Equal(t, "publish calls", s.Count("POST", "/v1.0/"+uid+"/threads_publish"), 1)
}

func TestOAuthRefreshAndDelete(t *testing.T) {
	s, p := setup(t)
	u := p.AuthorizeURL("st", "", "https://app.example/cb")
	if !strings.HasPrefix(u, "https://threads.com/oauth/authorize?") || !strings.Contains(u, "threads_content_publish") {
		t.Fatal(u)
	}
	s.On("POST", "/oauth/access_token", pt.Reply(200, map[string]any{"access_token": "short-token", "user_id": 9007199254740993}))
	s.On("GET", "/access_token", pt.Reply(200, map[string]any{"access_token": "long-token", "expires_in": 5184000}))
	s.On("GET", "/v1.0/me", pt.Reply(200, map[string]any{"id": uid, "username": "green4living"}))
	s.On("GET", "/refresh_access_token", pt.Reply(200, map[string]any{"access_token": "newer-token", "expires_in": 5184000}))
	s.On("DELETE", "/v1.0/m1", pt.Reply(200, map[string]any{"success": true}))
	cr, accts, err := p.Exchange(context.Background(), "abc#_", "", "https://app.example/cb")
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "code", s.Last("POST", "/oauth/access_token").Form.Get("code"), "abc")
	pt.Equal(t, "grant", s.Last("GET", "/access_token").Query.Get("grant_type"), "th_exchange_token")
	pt.Equal(t, "token", cr.AccessToken, "long-token")
	pt.Equal(t, "id", accts[0].ExternalAccountID, uid)
	next, err := p.Refresh(context.Background(), cr)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "refreshed", next.AccessToken, "newer-token")
	pt.Equal(t, "grant", s.Last("GET", "/refresh_access_token").Query.Get("grant_type"), "th_refresh_token")
	if err := p.Delete(context.Background(), cred(), social.Account{}, "m1"); err != nil {
		t.Fatal(err)
	}
}
