package linkedin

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
	token  = "LI-ACCESS-TOKEN-123"
	secret = "LI-CLIENT-SECRET-1"
	org    = "urn:li:organization:42"
	share  = "urn:li:share:7"
)

func newProvider(s *pt.Server) *Provider {
	return New(Config{ClientID: "cid", ClientSecret: secret, BaseURL: s.URL, PollInterval: time.Millisecond, PollTimeout: time.Second}, s.Client)
}

func setup(t *testing.T) (*pt.Server, *Provider) {
	s := pt.New(t)
	return s, newProvider(s)
}

func created(w http.ResponseWriter, _ pt.Request, _ int) {
	w.Header().Set("x-restli-id", share)
	w.WriteHeader(http.StatusCreated)
}

func req(format string, cp *pt.Checkpoints, media ...social.Media) social.PublishRequest {
	r := social.PublishRequest{Account: social.Account{ExternalAccountID: org}, Format: format, Caption: "เปิดรับสมัคร", Media: media}
	if cp != nil {
		r.Checkpoint = cp.Func()
	}
	return r
}

func cred() social.Credential { return social.Credential{AccessToken: token} }

func TestTextPostHeadersAndComment(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/rest/posts", created)
	s.On("POST", "/rest/socialActions/"+share+"/comments", pt.Reply(201, map[string]any{"id": "cm1"}))
	r := req(social.FormatText, nil)
	r.FirstComment = "#dek70"
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "id", res.ExternalID, share)
	pt.Equal(t, "comment", res.FirstCommentID, "cm1")
	sent := s.Last("POST", "/rest/posts")
	pt.Equal(t, "version", sent.Header.Get("Linkedin-Version"), "202611")
	pt.Equal(t, "restli", sent.Header.Get("X-Restli-Protocol-Version"), "2.0.0")
	pt.Equal(t, "author", sent.JSON(t)["author"].(string), org)
}

func TestMultiImageAndVideo(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/rest/images", pt.Reply(200, map[string]any{"value": map[string]any{"uploadUrl": s.URL + "/up", "image": "urn:li:image:2"}}))
	s.On("PUT", "/up", pt.Reply(201, map[string]any{}))
	s.On("GET", "/rest/images/urn:li:image:2", pt.Reply(200, map[string]any{"status": "AVAILABLE"}))
	s.On("POST", "/rest/posts", created)
	r := req(social.FormatCarousel, nil, pt.Image("u1"), pt.Image("u2"))
	r.PriorState = map[string]any{"images": []any{"urn:li:image:1"}}
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "resume uploads one", s.Count("POST", "/rest/images"), 1)
	if b := string(s.Last("POST", "/rest/posts").Body); !strings.Contains(b, "urn:li:image:1") || !strings.Contains(b, "multiImage") {
		t.Fatal(b)
	}

	s.On("POST", "/rest/videos", func(w http.ResponseWriter, r pt.Request, _ int) {
		if r.Query.Get("action") == "finalizeUpload" {
			pt.Equal(t, "etags", strings.Contains(string(r.Body), `"uploadedPartIds":["e1","e2"]`), true)
			pt.JSON(w, 200, map[string]any{})
			return
		}
		pt.JSON(w, 200, map[string]any{"value": map[string]any{"video": "urn:li:video:9", "uploadToken": "", "uploadInstructions": []any{
			map[string]any{"uploadUrl": s.URL + "/part1", "firstByte": 0, "lastByte": 9},
			map[string]any{"uploadUrl": s.URL + "/part2", "firstByte": 10, "lastByte": 23}}}})
	})
	for path, tag := range map[string]string{"/part1": "e1", "/part2": "e2"} {
		s.On("PUT", path, func(w http.ResponseWriter, _ pt.Request, _ int) { w.Header().Set("ETag", tag) })
	}
	s.On("GET", "/rest/videos/urn:li:video:9", pt.Seq(pt.Reply(200, map[string]any{"status": "PROCESSING"}), pt.Reply(200, map[string]any{"status": "AVAILABLE"})))
	if _, err := p.Publish(context.Background(), cred(), req(social.FormatVideo, nil, pt.Video("u", nil))); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "part 2 size", len(s.Last("PUT", "/part2").Body), 14)
}

func TestLostCreate(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/rest/posts", pt.Reply(502, map[string]any{}))
	cp := &pt.Checkpoints{}
	r := req(social.FormatText, cp)
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Unknown)
	r.PriorState = cp.Last()

	s.On("GET", "/rest/posts", pt.Reply(200, map[string]any{}))
	res, err := p.Reconcile(context.Background(), cred(), r)
	if err != nil || res.Found || !res.Listed {
		t.Fatalf("missing: %+v %v", res, err)
	}
	s.On("GET", "/rest/posts", pt.Reply(200, map[string]any{"elements": []any{map[string]any{"id": share, "commentary": "เปิดรับสมัคร", "createdAt": time.Now().UnixMilli()}}}))
	res, err = p.Reconcile(context.Background(), cred(), r)
	if err != nil || !res.Found || res.ExternalID != share {
		t.Fatalf("found: %+v %v", res, err)
	}
	finder := s.Last("GET", "/rest/posts")
	pt.Equal(t, "finder", finder.Header.Get("X-RestLi-Method"), "FINDER")
	pt.Equal(t, "author", finder.Query.Get("author"), org)
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "one create", s.Count("POST", "/rest/posts"), 1)
}

func TestErrorMapping(t *testing.T) {
	pt.ErrorMapping(t, "POST", "/rest/images", nil, func(s *pt.Server) error {
		_, err := newProvider(s).Publish(context.Background(), cred(), req(social.FormatFeed, nil, pt.Image("u")))
		return err
	}, token, secret)
	_, p := setup(t)
	_, err := p.Publish(context.Background(), cred(), req(social.FormatStory, nil, pt.Image("u")))
	pt.NotSupported(t, err)
}

func TestOAuthPagesRefreshDelete(t *testing.T) {
	s, p := setup(t)
	if u := p.AuthorizeURL("st", "", "https://app.example/cb"); !strings.Contains(u, "w_organization_social") {
		t.Fatal(u)
	}
	s.On("POST", "/oauth/v2/accessToken", pt.Seq(pt.Reply(200, map[string]any{"access_token": "a1", "expires_in": 5184000, "refresh_token": "r1"}),
		pt.Reply(200, map[string]any{"access_token": "a2", "expires_in": 5184000})))
	s.On("GET", "/rest/organizationAcls", pt.Reply(200, map[string]any{"elements": []any{
		map[string]any{"organization": org, "role": "ADMINISTRATOR", "state": "APPROVED"},
		map[string]any{"organization": "urn:li:organization:9", "role": "ANALYST", "state": "APPROVED"}}}))
	s.On("DELETE", "/rest/posts/"+share, pt.Reply(204, nil))
	s.On("GET", "/rest/organizations/42", pt.Reply(200, map[string]any{"localizedName": "SunnyBooks"}))
	c, accts, err := p.Exchange(context.Background(), "code", "", "https://app.example/cb")
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "pages", len(accts), 1)
	pt.Equal(t, "page name", accts[0].DisplayName, "SunnyBooks")
	next, err := p.Refresh(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "access", next.AccessToken, "a2")
	_, err = p.Refresh(context.Background(), social.Credential{})
	pt.Kind(t, err, social.AuthExpired)
	if _, err := p.ValidateAccount(context.Background(), c, social.Account{ExternalAccountID: org}); err != nil {
		t.Fatal(err)
	}
	if err := p.Delete(context.Background(), c, social.Account{}, share); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "method header", s.Last("DELETE", "/rest/posts/"+share).Header.Get("X-RestLi-Method"), "DELETE")
}

func TestPublishDoesNotRepeatWhenTheLookupIsIncomplete(t *testing.T) {
	s, p := setup(t)
	items := make([]any, 10)
	for i := range items {
		items[i] = map[string]any{"id": "o", "commentary": "another post", "createdAt": time.Now().UnixMilli()}
	}
	s.On("GET", "/rest/posts", pt.Reply(200, map[string]any{"elements": items}))
	s.On("POST", "/rest/posts", created)
	sent := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	r := req(social.FormatText, nil)
	r.PriorState = map[string]any{"create_sent_at": sent}
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Equal(t, "creates", s.Count("POST", "/rest/posts"), 0)
	pt.Equal(t, "code", pt.KindError(t, err, social.Unknown).Code, social.CodeResendNeedsConfirmation)

	r.PriorState = map[string]any{"create_sent_at": sent, "resend_for": sent}
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "creates after a person chose to send", s.Count("POST", "/rest/posts"), 1)
}

// A 429 proves that nothing was sent, so the permission a person gave to send again is still unused.
func TestPermissionToResendSurvivesARateLimit(t *testing.T) {
	s, p := setup(t)
	items := make([]any, 10)
	for i := range items {
		items[i] = map[string]any{"id": "o", "commentary": "another post", "createdAt": time.Now().UnixMilli()}
	}
	s.On("GET", "/rest/posts", pt.Reply(200, map[string]any{"elements": items}))
	s.On("POST", "/rest/posts", pt.Seq(pt.Reply(429, map[string]any{}), created))
	sent := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	cp := &pt.Checkpoints{}
	r := req(social.FormatText, nil)
	r.Checkpoint = cp.Func()
	r.PriorState = map[string]any{"create_sent_at": sent, "resend_for": sent}
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.RateLimited)
	r.PriorState = cp.Last() // what the engine's next attempt reads
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "creates", s.Count("POST", "/rest/posts"), 2)
}
