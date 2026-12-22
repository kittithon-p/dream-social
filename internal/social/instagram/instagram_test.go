package instagram

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	pt "github.com/kittithon-p/dream-social/internal/social/providertest"
)

const (
	token = "IG-PAGE-TOKEN-456"
	ig    = "1789"
)

func setup(t *testing.T) (*pt.Server, *Provider) {
	s := pt.New(t)
	s.On("GET", "/v27.0/"+ig+"/content_publishing_limit", pt.Reply(200, map[string]any{"data": []any{map[string]any{"quota_usage": 3, "config": map[string]any{"quota_total": 50, "quota_duration": 86400}}}}))
	s.On("GET", "/v27.0/m1", pt.Reply(200, map[string]any{"id": "m1", "permalink": "https://www.instagram.com/p/abc/"}))
	return s, New(Config{ClientID: "app1", ClientSecret: "APP-SECRET-1", BaseURL: s.URL, PollInterval: time.Millisecond, PollTimeout: time.Second}, s.Client)
}

func req(format, caption string, cp *pt.Checkpoints, media ...social.Media) social.PublishRequest {
	r := social.PublishRequest{Account: social.Account{ExternalAccountID: ig}, Format: format, Caption: caption, Media: media}
	if cp != nil {
		r.Checkpoint = cp.Func()
	}
	return r
}

func cred() social.Credential { return social.Credential{AccessToken: token} }

func status(codes ...string) pt.Handler {
	hs := make([]pt.Handler, 0, len(codes))
	for _, c := range codes {
		hs = append(hs, pt.Reply(200, map[string]any{"status_code": c}))
	}
	return pt.Seq(hs...)
}

func TestImageContainerPollPublishAndFirstComment(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/v27.0/"+ig+"/media", pt.Reply(200, map[string]any{"id": "c1"}))
	s.On("GET", "/v27.0/c1", status("IN_PROGRESS", "FINISHED"))
	s.On("POST", "/v27.0/"+ig+"/media_publish", pt.Reply(200, map[string]any{"id": "m1"}))
	s.On("POST", "/v27.0/m1/comments", pt.Reply(200, map[string]any{"id": "cm1"}))
	cp := &pt.Checkpoints{}
	r := req(social.FormatFeed, "รับสมัคร TCAS รอบ 1 #tcas", cp, pt.Image("https://cdn.example/a.jpg"))
	r.FirstComment = "#dek70"
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "id", res.ExternalID, "m1")
	pt.Equal(t, "url", res.URL, "https://www.instagram.com/p/abc/")
	pt.Equal(t, "comment", res.FirstCommentID, "cm1")
	f := s.Last("POST", "/v27.0/"+ig+"/media").Form
	pt.Equal(t, "image_url", f.Get("image_url"), "https://cdn.example/a.jpg")
	pt.Equal(t, "caption", f.Get("caption"), "รับสมัคร TCAS รอบ 1 #tcas")
	pt.Equal(t, "alt", f.Get("alt_text"), "alt text")
	pt.Equal(t, "polls", s.Count("GET", "/v27.0/c1"), 2)
	pt.Equal(t, "creation_id", s.Last("POST", "/v27.0/"+ig+"/media_publish").Form.Get("creation_id"), "c1")
	if cp.States[1]["container_id"] != "c1" {
		t.Fatalf("container not checkpointed before publish: %v", cp.States)
	}
}

func TestCarouselChildrenAndResume(t *testing.T) {
	s, p := setup(t)
	n := 0
	s.On("POST", "/v27.0/"+ig+"/media", func(w http.ResponseWriter, r pt.Request, _ int) {
		n++
		if r.Form.Get("media_type") == "CAROUSEL" {
			pt.Equal(t, "children", r.Form.Get("children"), "ch1,ch2")
			pt.JSON(w, 200, map[string]any{"id": "parent"})
			return
		}
		pt.Equal(t, "carousel item", r.Form.Get("is_carousel_item"), "true")
		pt.Equal(t, "video type", r.Form.Get("media_type"), "VIDEO")
		pt.JSON(w, 200, map[string]any{"id": "ch2"})
	})
	for _, id := range []string{"ch1", "ch2", "parent"} {
		s.On("GET", "/v27.0/"+id, status("FINISHED"))
	}
	s.On("POST", "/v27.0/"+ig+"/media_publish", pt.Reply(200, map[string]any{"id": "m1"}))
	r := req(social.FormatCarousel, "set", nil, pt.Image("https://cdn.example/1.jpg"), pt.Video("https://cdn.example/2.mp4", nil))
	r.PriorState = map[string]any{"children": []any{"ch1"}}
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "creates (1 child + parent)", n, 2)
}

func TestReelAndStory(t *testing.T) {
	for _, c := range []struct{ format, mediaType string }{{social.FormatReel, "REELS"}, {social.FormatStory, "STORIES"}} {
		s, p := setup(t)
		s.On("POST", "/v27.0/"+ig+"/media", pt.Reply(200, map[string]any{"id": "c1"}))
		s.On("GET", "/v27.0/c1", status("FINISHED"))
		s.On("POST", "/v27.0/"+ig+"/media_publish", pt.Reply(200, map[string]any{"id": "m1"}))
		r := req(c.format, "cap", nil, pt.Video("https://cdn.example/v.mp4", nil))
		r.Options = map[string]any{"share_to_feed": true}
		if _, err := p.Publish(context.Background(), cred(), r); err != nil {
			t.Fatal(err)
		}
		f := s.Last("POST", "/v27.0/"+ig+"/media").Form
		pt.Equal(t, "media_type", f.Get("media_type"), c.mediaType)
		pt.Equal(t, "video_url", f.Get("video_url"), "https://cdn.example/v.mp4")
	}
}

func TestResumeFromContainerDoesNotRecreate(t *testing.T) {
	s, p := setup(t)
	s.On("GET", "/v27.0/c7", status("FINISHED"))
	s.On("POST", "/v27.0/"+ig+"/media_publish", pt.Reply(200, map[string]any{"id": "m1"}))
	r := req(social.FormatFeed, "x", nil, pt.Image("https://cdn.example/a.jpg"))
	r.PriorState = map[string]any{"container_id": "c7"}
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "no new container", s.Count("POST", "/v27.0/"+ig+"/media"), 0)
	pt.Equal(t, "no preflight", s.Count("GET", "/v27.0/"+ig+"/content_publishing_limit"), 0)
}

func TestPublishingLimitAndContainerError(t *testing.T) {
	s := pt.New(t)
	s.On("GET", "/v27.0/"+ig+"/content_publishing_limit", pt.Reply(200, map[string]any{"data": []any{map[string]any{"quota_usage": 50, "config": map[string]any{"quota_total": 50}}}}))
	p := New(Config{BaseURL: s.URL}, s.Client)
	_, err := p.Publish(context.Background(), cred(), req(social.FormatFeed, "x", nil, pt.Image("https://cdn.example/a.jpg")))
	pt.Kind(t, err, social.RateLimited)

	s2, p2 := setup(t)
	s2.On("POST", "/v27.0/"+ig+"/media", pt.Reply(200, map[string]any{"id": "c1"}))
	s2.On("GET", "/v27.0/c1", pt.Reply(200, map[string]any{"status_code": "ERROR", "status": "2207026"}))
	_, err = p2.Publish(context.Background(), cred(), req(social.FormatFeed, "x", nil, pt.Image("https://cdn.example/a.jpg")))
	pt.Kind(t, err, social.Permanent)

	s3, p3 := setup(t)
	s3.On("POST", "/v27.0/"+ig+"/media", pt.Reply(400, map[string]any{"error": map[string]any{"message": "Media download has failed", "code": 9004, "error_subcode": 2207052}}))
	_, err = p3.Publish(context.Background(), cred(), req(social.FormatFeed, "x", nil, pt.Image("https://cdn.example/a.jpg")))
	pt.Kind(t, err, social.Permanent)
}

func TestTextNotSupported(t *testing.T) {
	_, p := setup(t)
	_, err := p.Publish(context.Background(), cred(), req(social.FormatText, "only text", nil))
	pt.NotSupported(t, err)
}

func TestHTTPErrorMapping(t *testing.T) {
	pt.ErrorMapping(t, "POST", "/v27.0/"+ig+"/media", func(s *pt.Server) {
		s.On("GET", "/v27.0/"+ig+"/content_publishing_limit", pt.Reply(200, map[string]any{"data": []any{}}))
	}, func(s *pt.Server) error {
		_, err := New(Config{BaseURL: s.URL, ClientSecret: "APP-SECRET-1"}, s.Client).Publish(context.Background(), cred(), req(social.FormatFeed, "x", nil, pt.Image("https://cdn.example/a.jpg")))
		return err
	}, token, "APP-SECRET-1")
}

func TestReconcile(t *testing.T) {
	started := time.Now().UTC().Add(-time.Minute)
	s, p := setup(t)
	s.On("GET", "/v27.0/c1", status("PUBLISHED", "FINISHED"))
	s.On("GET", "/v27.0/"+ig+"/media", pt.Reply(200, map[string]any{"data": []any{
		map[string]any{"id": "m9", "caption": "Hello  TCAS", "timestamp": started.Add(5 * time.Second).Format("2006-01-02T15:04:05-0700"), "permalink": "https://www.instagram.com/p/x/"}}}))
	r := req(social.FormatFeed, "hello tcas", nil, pt.Image("https://cdn.example/a.jpg"))
	r.PriorState = map[string]any{"container_id": "c1", "started_at": started.Format(time.RFC3339Nano)}
	res, err := p.Reconcile(context.Background(), cred(), r)
	if err != nil || !res.Found || res.ExternalID != "m9" {
		t.Fatalf("published: res=%+v err=%v", res, err)
	}
	res, err = p.Reconcile(context.Background(), cred(), r)
	if err != nil || res.Found || !res.Definitive {
		t.Fatalf("finished means not published: res=%+v err=%v", res, err)
	}
}

func TestExchangeFindsInstagramAccounts(t *testing.T) {
	s, p := setup(t)
	s.On("GET", "/v27.0/oauth/access_token", pt.Reply(200, map[string]any{"access_token": "user", "expires_in": 3600}))
	s.On("GET", "/v27.0/me/accounts", pt.Reply(200, map[string]any{"data": []any{
		map[string]any{"id": "p1", "name": "Green4Living", "access_token": "pt1", "tasks": []any{"CREATE_CONTENT"}},
		map[string]any{"id": "p2", "name": "No IG", "access_token": "pt2", "tasks": []any{"CREATE_CONTENT"}}}}))
	s.On("GET", "/v27.0/p1", pt.Reply(200, map[string]any{"instagram_business_account": map[string]any{"id": ig}}))
	s.On("GET", "/v27.0/p2", pt.Reply(200, map[string]any{}))
	_, accts, err := p.Exchange(context.Background(), "code", "", "https://app.example/cb")
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "accounts", len(accts), 1)
	pt.Equal(t, "ig id", accts[0].ExternalAccountID, ig)
	pt.Equal(t, "token", accts[0].Credential.AccessToken, "pt1")
}

func TestServerErrorOnMediaPublishIsUnknown(t *testing.T) {
	s, p := setup(t)
	s.On("GET", "/v27.0/c1", status("FINISHED"))
	s.On("POST", "/v27.0/"+ig+"/media_publish", pt.Reply(503, map[string]any{}))
	r := req(social.FormatFeed, "x", nil, pt.Image("https://cdn.example/a.jpg"))
	r.PriorState = map[string]any{"container_id": "c1"}
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Unknown)
}
