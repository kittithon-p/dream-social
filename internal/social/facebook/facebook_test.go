package facebook

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/metagraph"
	pt "github.com/kittithon-p/dream-social/internal/social/providertest"
)

const (
	pageToken = "PAGE-TOKEN-SECRET-123"
	appSecret = "APP-SECRET-XYZ-789"
	page      = "1001"
)

func setup(t *testing.T) (*pt.Server, *Provider) {
	s := pt.New(t)
	p := New(Config{ClientID: "app1", ClientSecret: appSecret, BaseURL: s.URL, PollInterval: time.Millisecond, PollTimeout: time.Second}, s.Client)
	return s, p
}

func cred() social.Credential { return social.Credential{AccessToken: pageToken} }

func req(format, caption string, cp *pt.Checkpoints, media ...social.Media) social.PublishRequest {
	r := social.PublishRequest{Account: social.Account{ExternalAccountID: page}, Format: format, Caption: caption, Media: media, IdempotencyKey: "k1"}
	if cp != nil {
		r.Checkpoint = cp.Func()
	}
	return r
}

func TestTextPostWithLinkAndFirstComment(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/v27.0/"+page+"/feed", pt.Reply(200, map[string]any{"id": page + "_55"}))
	s.On("POST", "/v27.0/"+page+"_55/comments", pt.Reply(200, map[string]any{"id": "c1"}))
	cp := &pt.Checkpoints{}
	r := req(social.FormatText, "สวัสดี TCAS", cp)
	r.LinkURL, r.FirstComment = "https://sunnybooks.example/a", "first!"
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "id", res.ExternalID, page+"_55")
	pt.Equal(t, "comment", res.FirstCommentID, "c1")
	f := s.Last("POST", "/v27.0/"+page+"/feed").Form
	pt.Equal(t, "message", f.Get("message"), "สวัสดี TCAS")
	pt.Equal(t, "link", f.Get("link"), "https://sunnybooks.example/a")
	pt.Equal(t, "token", f.Get("access_token"), pageToken)
	if f.Get("appsecret_proof") == "" {
		t.Fatal("appsecret_proof missing")
	}
	pt.Equal(t, "comment msg", s.Last("POST", "/v27.0/"+page+"_55/comments").Form.Get("message"), "first!")
	pt.Equal(t, "checkpointed id", cp.Last()["post_id"], any(page+"_55"))
	s.AssertNoSecretInPaths(t, pageToken, appSecret)
}

func TestScheduledFeedPost(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/v27.0/"+page+"/feed", pt.Reply(200, map[string]any{"id": "p1"}))
	r := req(social.FormatText, "later", nil)
	r.Options = map[string]any{"scheduled_publish_time": "2026-12-25T10:00:00+07:00"}
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	f := s.Last("POST", "/v27.0/"+page+"/feed").Form
	pt.Equal(t, "published", f.Get("published"), "false")
	pt.Equal(t, "time", f.Get("scheduled_publish_time"), "1798167600")
}

func TestSinglePhoto(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/v27.0/"+page+"/photos", pt.Reply(200, map[string]any{"id": "ph1", "post_id": page + "_9"}))
	res, err := p.Publish(context.Background(), cred(), req(social.FormatFeed, "pic", nil, pt.Image("https://cdn.example/a.jpg")))
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "id", res.ExternalID, page+"_9")
	f := s.Last("POST", "/v27.0/"+page+"/photos").Form
	pt.Equal(t, "url", f.Get("url"), "https://cdn.example/a.jpg")
	pt.Equal(t, "caption", f.Get("caption"), "pic")
}

func TestMultiPhotoResumesFromPriorState(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/v27.0/"+page+"/photos", pt.Reply(200, map[string]any{"id": "ph2"}))
	s.On("POST", "/v27.0/"+page+"/feed", pt.Reply(200, map[string]any{"id": "p2"}))
	cp := &pt.Checkpoints{}
	r := req(social.FormatCarousel, "two", cp, pt.Image("https://cdn.example/1.jpg"), pt.Image("https://cdn.example/2.jpg"))
	r.PriorState = map[string]any{"photo_0": "ph1", "started_at": time.Now().UTC().Format(time.RFC3339Nano)}
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "id", res.ExternalID, "p2")
	pt.Equal(t, "photo uploads", s.Count("POST", "/v27.0/"+page+"/photos"), 1)
	pt.Equal(t, "unpublished", s.Last("POST", "/v27.0/"+page+"/photos").Form.Get("published"), "false")
	f := s.Last("POST", "/v27.0/"+page+"/feed").Form
	pt.Equal(t, "attached 0", f.Get("attached_media[0]"), `{"media_fbid":"ph1"}`)
	pt.Equal(t, "attached 1", f.Get("attached_media[1]"), `{"media_fbid":"ph2"}`)
}

func TestPriorPostIDNeverRepublishes(t *testing.T) {
	_, p := setup(t)
	r := req(social.FormatText, "x", nil)
	r.PriorState = map[string]any{"post_id": "p9", "post_url": "https://www.facebook.com/p9"}
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil || res.ExternalID != "p9" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestReelStartUploadPollFinish(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/v27.0/"+page+"/video_reels", func(w http.ResponseWriter, r pt.Request, _ int) {
		if r.Form.Get("upload_phase") == "start" {
			pt.JSON(w, 200, map[string]any{"video_id": "v1", "upload_url": "https://rupload.facebook.com/video-upload/v27.0/v1"})
			return
		}
		pt.JSON(w, 200, map[string]any{"success": true})
	})
	s.On("POST", "/video-upload/v27.0/v1", pt.Reply(200, map[string]any{"success": true}))
	s.On("GET", "/v27.0/v1", pt.Seq(pt.Reply(200, map[string]any{"status": map[string]any{"video_status": "uploading"}}),
		pt.Reply(200, map[string]any{"status": map[string]any{"video_status": "ready"}})))
	cp := &pt.Checkpoints{}
	res, err := p.Publish(context.Background(), cred(), req(social.FormatReel, "reel!", cp, pt.Video("https://cdn.example/v.mp4", nil)))
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "id", res.ExternalID, "v1")
	up := s.Last("POST", "/video-upload/v27.0/v1")
	pt.Equal(t, "auth", up.Header.Get("Authorization"), "OAuth "+pageToken)
	pt.Equal(t, "offset", up.Header.Get("Offset"), "0")
	pt.Equal(t, "size", up.Header.Get("File_size"), "24")
	pt.Equal(t, "polls", s.Count("GET", "/v27.0/v1"), 2)
	fin := s.Last("POST", "/v27.0/"+page+"/video_reels").Form
	pt.Equal(t, "phase", fin.Get("upload_phase"), "finish")
	pt.Equal(t, "state", fin.Get("video_state"), "PUBLISHED")
	pt.Equal(t, "desc", fin.Get("description"), "reel!")
	if cp.States[1]["video_id"] != "v1" || cp.States[1]["uploaded"] != nil {
		t.Fatalf("video id not checkpointed before upload: %v", cp.States)
	}
}

func TestPhotoStory(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/v27.0/"+page+"/photos", pt.Reply(200, map[string]any{"id": "ph1"}))
	s.On("POST", "/v27.0/"+page+"/photo_stories", pt.Reply(200, map[string]any{"success": true, "post_id": "st1"}))
	res, err := p.Publish(context.Background(), cred(), req(social.FormatStory, "", nil, pt.Image("https://cdn.example/s.jpg")))
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "id", res.ExternalID, "st1")
	pt.Equal(t, "photo_id", s.Last("POST", "/v27.0/"+page+"/photo_stories").Form.Get("photo_id"), "ph1")
}

func TestVideoResumableUpload(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/v27.0/app1/uploads", pt.Reply(200, map[string]any{"id": "upload:sess1"}))
	s.On("POST", "/v27.0/upload:sess1", pt.Reply(200, map[string]any{"h": "handle1"}))
	s.On("POST", "/v27.0/"+page+"/videos", pt.Reply(200, map[string]any{"id": "vid9"}))
	res, err := p.Publish(context.Background(), cred(), req(social.FormatVideo, "vdo", nil, pt.Video("", nil)))
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "id", res.ExternalID, "vid9")
	q := s.Last("POST", "/v27.0/app1/uploads").Query
	pt.Equal(t, "file_length", q.Get("file_length"), "24")
	pt.Equal(t, "file_type", q.Get("file_type"), "video/mp4")
	pt.Equal(t, "offset", s.Last("POST", "/v27.0/upload:sess1").Header.Get("File_offset"), "0")
	pt.Equal(t, "chunk", s.Last("POST", "/v27.0/"+page+"/videos").Form.Get("fbuploader_video_file_chunk"), "handle1")
}

func TestGraphErrorMapping(t *testing.T) {
	cases := []struct {
		body map[string]any
		kind social.ErrorKind
	}{
		{map[string]any{"error": map[string]any{"message": "Error validating access token " + pageToken, "code": 190}}, social.AuthExpired},
		{map[string]any{"error": map[string]any{"message": "Application request limit reached", "code": 4}}, social.RateLimited},
		{map[string]any{"error": map[string]any{"message": "blocked", "code": 368}}, social.Permanent},
		{map[string]any{"error": map[string]any{"message": "transient", "code": 2, "is_transient": true}}, social.Retryable},
	}
	for _, c := range cases {
		s, p := setup(t)
		s.On("POST", "/v27.0/"+page+"/feed", pt.Reply(400, c.body))
		_, err := p.Publish(context.Background(), cred(), req(social.FormatText, "x", nil))
		pt.Kind(t, err, c.kind)
		pt.NoSecret(t, err, pageToken, appSecret)
	}
}

func TestHTTPErrorMapping(t *testing.T) {
	// On a repeatable step (reel upload start); TestServerErrorOnPublishIsUnknown covers the publishing calls.
	pt.ErrorMapping(t, "POST", "/v27.0/"+page+"/video_reels", nil, func(s *pt.Server) error {
		p := New(Config{ClientID: "app1", ClientSecret: appSecret, BaseURL: s.URL}, s.Client)
		r := req(social.FormatReel, "x", nil)
		r.Media = []social.Media{pt.Video("https://cdn.example/v.mp4", nil)}
		_, err := p.Publish(context.Background(), cred(), r)
		return err
	}, pageToken, appSecret)
}

func TestReconcileFeed(t *testing.T) {
	started := time.Now().UTC().Add(-time.Minute)
	feed := map[string]any{"data": []any{
		map[string]any{"id": "other", "created_time": started.Format("2006-01-02T15:04:05-0700"), "message": "hello world", "application": map[string]any{"id": "someone-else"}},
		map[string]any{"id": "mine", "created_time": started.Add(time.Second).Format("2006-01-02T15:04:05-0700"), "message": "hello world", "application": map[string]any{"id": "app1"}},
	}}
	s, p := setup(t)
	s.On("GET", "/v27.0/"+page+"/feed", pt.Reply(200, feed))
	r := req(social.FormatText, "hello world", nil)
	r.PriorState = map[string]any{"started_at": started.Format(time.RFC3339Nano)}
	res, err := p.Reconcile(context.Background(), cred(), r)
	if err != nil || !res.Found || res.ExternalID != "mine" || !res.Definitive {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if !strings.Contains(s.Last("GET", "/v27.0/"+page+"/feed").Query.Get("fields"), "application") {
		t.Fatal("fields must include application")
	}
	r.Caption = "something else entirely"
	res, err = p.Reconcile(context.Background(), cred(), r)
	if err != nil || res.Found || !res.Definitive {
		t.Fatalf("not found: res=%+v err=%v", res, err)
	}
}

func TestReconcileReelByVideoStatus(t *testing.T) {
	s, p := setup(t)
	s.On("GET", "/v27.0/v1", pt.Seq(pt.Reply(200, map[string]any{"status": map[string]any{"publishing_phase": map[string]any{"publish_status": "published"}}}),
		pt.Reply(200, map[string]any{"status": map[string]any{"publishing_phase": map[string]any{"publish_status": "draft"}}})))
	r := req(social.FormatReel, "x", nil)
	r.PriorState = map[string]any{"video_id": "v1"}
	res, err := p.Reconcile(context.Background(), cred(), r)
	if err != nil || !res.Found || res.ExternalID != "v1" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	res, err = p.Reconcile(context.Background(), cred(), r)
	if err != nil || res.Found || !res.Definitive {
		t.Fatalf("draft: res=%+v err=%v", res, err)
	}
}

func TestOAuthExchangeReturnsPagesWithPageTokens(t *testing.T) {
	s, p := setup(t)
	s.On("GET", "/v27.0/oauth/access_token", func(w http.ResponseWriter, r pt.Request, _ int) {
		if r.Query.Get("grant_type") == "fb_exchange_token" {
			pt.Equal(t, "short token passed", r.Query.Get("fb_exchange_token"), "short")
			pt.JSON(w, 200, map[string]any{"access_token": "long-user", "expires_in": 5184000})
			return
		}
		pt.Equal(t, "code", r.Query.Get("code"), "code1")
		pt.JSON(w, 200, map[string]any{"access_token": "short", "expires_in": 3600})
	})
	s.On("GET", "/v27.0/me/accounts", pt.Reply(200, map[string]any{"data": []any{
		map[string]any{"id": "1", "name": "SunnyBooks", "access_token": "pt1", "tasks": []any{"CREATE_CONTENT", "MODERATE"}},
		map[string]any{"id": "2", "name": "Read only", "access_token": "pt2", "tasks": []any{"ANALYZE"}},
	}}))
	u := p.AuthorizeURL("st", "verifier", "https://app.example/cb")
	if !strings.Contains(u, "/v27.0/dialog/oauth?") || !strings.Contains(u, "pages_manage_posts") || !strings.Contains(u, "state=st") ||
		!strings.Contains(u, "business_management") || !strings.Contains(u, "auth_type=rerequest") {
		t.Fatalf("authorize url %s", u)
	}
	user, accts, err := p.Exchange(context.Background(), "code1", "verifier", "https://app.example/cb")
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "user token", user.AccessToken, "long-user")
	pt.Equal(t, "accounts", len(accts), 1)
	pt.Equal(t, "page token", accts[0].Credential.AccessToken, "pt1")
	pt.Equal(t, "name", accts[0].DisplayName, "SunnyBooks")
}

// Meta hides Pages of a business portfolio without business_management: the person has to learn what is missing.
func TestExchangeSaysWhyThereIsNoPage(t *testing.T) {
	perm := func(name, status string) map[string]any { return map[string]any{"permission": name, "status": status} }
	for _, tc := range []struct {
		name, code, message string
		pages, permissions  []any
	}{
		{"permission declined", metagraph.NoPagesPermission, "business_management", nil, []any{perm("pages_show_list", "granted"), perm("business_management", "declined")}},
		{"nothing granted", metagraph.NoPagesPermission, "pages_show_list, business_management", nil, nil},
		{"no page chosen", metagraph.NoPages, "", nil, []any{perm("pages_show_list", "granted"), perm("business_management", "granted")}},
		{"no right to post", metagraph.NoPagesRole, "", []any{map[string]any{"id": "2", "name": "Read only", "access_token": "pt2", "tasks": []any{"ANALYZE"}}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, p := setup(t)
			s.On("GET", "/v27.0/oauth/access_token", pt.Reply(200, map[string]any{"access_token": "user", "expires_in": 3600}))
			s.On("GET", "/v27.0/me/accounts", pt.Reply(200, map[string]any{"data": tc.pages}))
			s.On("GET", "/v27.0/me/permissions", pt.Reply(200, map[string]any{"data": tc.permissions}))
			_, _, err := p.Exchange(context.Background(), "code1", "", "https://app.example/cb")
			pe := social.AsError(err)
			if pe == nil || pe.Code != tc.code || (tc.message != "" && pe.Message != tc.message) {
				t.Fatalf("%+v", err)
			}
		})
	}
}

func TestValidateAccount(t *testing.T) {
	s, p := setup(t)
	s.On("GET", "/v27.0/debug_token", pt.Seq(pt.Reply(200, map[string]any{"data": map[string]any{"is_valid": true, "profile_id": page}}),
		pt.Reply(200, map[string]any{"data": map[string]any{"is_valid": false}})))
	if _, err := p.ValidateAccount(context.Background(), cred(), social.Account{ExternalAccountID: page}); err != nil {
		t.Fatal(err)
	}
	_, err := p.ValidateAccount(context.Background(), cred(), social.Account{ExternalAccountID: page})
	pt.Kind(t, err, social.AuthExpired)
}

// A 5xx on a call that publishes may have published: it must be reconciled, not retried.
func TestServerErrorOnPublishIsUnknown(t *testing.T) {
	for _, c := range []struct {
		path string
		req  social.PublishRequest
	}{
		{"feed", social.PublishRequest{Format: social.FormatText, Caption: "x"}},
		{"photos", social.PublishRequest{Format: social.FormatFeed, Caption: "x", Media: []social.Media{pt.Image("https://cdn.example/a.jpg")}}},
	} {
		s := pt.New(t)
		s.On("POST", "/v27.0/p1/"+c.path, pt.Reply(503, map[string]any{}))
		c.req.Account = social.Account{ExternalAccountID: "p1"}
		_, err := New(Config{BaseURL: s.URL}, s.Client).Publish(context.Background(), social.Credential{AccessToken: "tok-123456"}, c.req)
		pt.Kind(t, err, social.Unknown)
	}
}

// A full page of newer posts may have pushed ours off the list: that is no proof it was never published.
func TestReconcileFullPageIsInconclusive(t *testing.T) {
	started := time.Now().UTC().Add(-time.Minute)
	data := make([]any, 25)
	for i := range data {
		data[i] = map[string]any{"id": "o", "created_time": started.Format("2006-01-02T15:04:05-0700"), "message": "another post", "application": map[string]any{"id": "app1"}}
	}
	s, p := setup(t)
	s.On("GET", "/v27.0/"+page+"/feed", pt.Reply(200, map[string]any{"data": data}))
	r := req(social.FormatText, "hello world", nil)
	r.PriorState = map[string]any{"started_at": started.Format(time.RFC3339Nano)}
	res, err := p.Reconcile(context.Background(), cred(), r)
	if err != nil || res.Found || res.Definitive {
		t.Fatalf("%+v %v", res, err)
	}
}
