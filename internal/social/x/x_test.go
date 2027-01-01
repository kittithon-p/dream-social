package x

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
	token  = "X-ACCESS-TOKEN-123"
	secret = "X-CLIENT-SECRET-1"
	uid    = "2244"
)

func newProvider(s *pt.Server) *Provider {
	return New(Config{ClientID: "cid", ClientSecret: secret, BaseURL: s.URL, PollInterval: time.Millisecond, PollTimeout: time.Second}, s.Client)
}

func setup(t *testing.T) (*pt.Server, *Provider) {
	s := pt.New(t)
	return s, newProvider(s)
}

func req(format, caption string, cp *pt.Checkpoints, media ...social.Media) social.PublishRequest {
	r := social.PublishRequest{Account: social.Account{ExternalAccountID: uid, Username: "green4living"}, Format: format, Caption: caption,
		Media: media, IdempotencyKey: "target-1"}
	if cp != nil {
		r.Checkpoint = cp.Func()
	}
	return r
}

func cred() social.Credential { return social.Credential{AccessToken: token} }

func tweetID(id string) pt.Handler {
	return pt.Reply(201, map[string]any{"data": map[string]any{"id": id}})
}

func tweets(items ...map[string]any) pt.Handler {
	data := make([]any, 0, len(items))
	for _, i := range items {
		data = append(data, i)
	}
	return pt.Reply(200, map[string]any{"data": data})
}

func TestTextPostAndFirstCommentFlag(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/2/tweets", pt.Seq(tweetID("t1"), tweetID("t2"), tweetID("t3")))
	cp := &pt.Checkpoints{}
	r := req(social.FormatText, "สวัสดี", cp)
	r.LinkURL = "https://sunnybooks.example/a"
	r.FirstComment = "#dek70"
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "id", res.ExternalID, "t1")
	pt.Equal(t, "url", res.URL, "https://x.com/green4living/status/t1")
	if res.FirstCommentErr == nil || res.FirstCommentErr.Code != "not_supported" {
		t.Fatalf("first comment without verified flag: %+v", res.FirstCommentErr)
	}
	sent := s.Last("POST", "/2/tweets")
	pt.Equal(t, "text", sent.JSON(t)["text"].(string), "สวัสดี\nhttps://sunnybooks.example/a")
	pt.Equal(t, "auth", sent.Header.Get("Authorization"), "Bearer "+token)
	if sent.Header.Get("Idempotency-Key") == "" {
		t.Fatal("no idempotency key")
	}

	r.PriorState = nil
	r.Account.Flags = map[string]bool{FlagSelfReply: true}
	res, err = p.Publish(context.Background(), cred(), r)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "reply id", res.FirstCommentID, "t3")
	if !strings.Contains(string(s.Last("POST", "/2/tweets").Body), "in_reply_to_tweet_id") {
		t.Fatal("not a reply")
	}
}

func TestImagesAndResume(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/2/media/upload", pt.Reply(200, map[string]any{"data": map[string]any{"id": "med2"}}))
	s.On("POST", "/2/tweets", tweetID("t1"))
	r := req(social.FormatCarousel, "set", nil, pt.Image("u1"), pt.Image("u2"))
	r.PriorState = map[string]any{"media_ids": []any{"med1"}, "media_at": time.Now().UTC().Format(time.RFC3339Nano)}
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "uploads", s.Count("POST", "/2/media/upload"), 1)
	pt.Equal(t, "category", s.Last("POST", "/2/media/upload").Form.Get("media_category"), "tweet_image")
	if b := string(s.Last("POST", "/2/tweets").Body); !strings.Contains(b, `["med1","med2"]`) {
		t.Fatal(b)
	}
}

func TestChunkedVideoUploadAndResume(t *testing.T) {
	data := make([]byte, chunkSize+10)
	s, p := setup(t)
	s.On("POST", "/2/media/upload/initialize", pt.Reply(200, map[string]any{"data": map[string]any{"id": "v1"}}))
	s.On("POST", "/2/media/upload/v1/append", pt.Seq(pt.Reply(200, map[string]any{}), pt.Reply(503, map[string]any{}), pt.Reply(200, map[string]any{})))
	s.On("POST", "/2/media/upload/v1/finalize", pt.Reply(200, map[string]any{"data": map[string]any{"id": "v1", "processing_info": map[string]any{"state": "pending"}}}))
	s.On("GET", "/2/media/upload", pt.Reply(200, map[string]any{"data": map[string]any{"id": "v1", "processing_info": map[string]any{"state": "succeeded"}}}))
	s.On("POST", "/2/tweets", tweetID("t1"))
	cp := &pt.Checkpoints{}
	r := req(social.FormatVideo, "clip", cp, pt.Video("u", data))
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Retryable)
	r.PriorState = cp.Last()
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "initialize once", s.Count("POST", "/2/media/upload/initialize"), 1)
	segs := s.Requests("POST", "/2/media/upload/v1/append")
	pt.Equal(t, "appends", len(segs), 3)
	pt.Equal(t, "resumed segment", segs[2].Form.Get("segment_index"), "1")
	pt.Equal(t, "segment size", len(segs[2].Files["media"]), 10)
	pt.Equal(t, "status command", s.Last("GET", "/2/media/upload").Query.Get("command"), "STATUS")
}

func TestCreateOutcomeUnknownIsLookedUpNotReposted(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/2/tweets", pt.Reply(503, map[string]any{}))
	cp := &pt.Checkpoints{}
	r := req(social.FormatText, "hello tcas", cp)
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Unknown) // a 5xx on create may have posted
	r.PriorState = cp.Last()

	s.On("GET", "/2/users/"+uid+"/tweets", tweets())
	res, err := p.Reconcile(context.Background(), cred(), r)
	if err != nil || res.Found || !res.Listed {
		t.Fatalf("missing from list is re-checked: %+v %v", res, err)
	}

	s.On("GET", "/2/users/"+uid+"/tweets", tweets(map[string]any{"id": "t9", "text": "hello tcas", "created_at": time.Now().UTC().Format(time.RFC3339)}))
	res, err = p.Reconcile(context.Background(), cred(), r)
	if err != nil || !res.Found || res.ExternalID != "t9" {
		t.Fatalf("found: %+v %v", res, err)
	}
	out, err := p.Publish(context.Background(), cred(), r)
	if err != nil || out.ExternalID != "t9" {
		t.Fatalf("publish after lookup: %+v %v", out, err)
	}
	pt.Equal(t, "creates", s.Count("POST", "/2/tweets"), 1)

	r.PriorState = nil
	res, err = p.Reconcile(context.Background(), cred(), r)
	if err != nil || res.Found || !res.Definitive {
		t.Fatalf("never sent: %+v %v", res, err)
	}
}

func TestErrorMapping(t *testing.T) {
	// Before the create request: the generic mapping.
	pt.ErrorMapping(t, "POST", "/2/media/upload", nil, func(s *pt.Server) error {
		_, err := newProvider(s).Publish(context.Background(), cred(), req(social.FormatFeed, "x", nil, pt.Image("u")))
		return err
	}, token, secret)

	for _, c := range []struct {
		status int
		body   map[string]any
		kind   social.ErrorKind
		code   string
	}{
		{402, map[string]any{"title": "CreditsDepleted"}, social.Permanent, "credits_depleted"},
		{401, map[string]any{}, social.AuthExpired, "http_401"},
		{409, map[string]any{}, social.Unknown, "request_in_flight"},
		{403, map[string]any{"detail": "duplicate content"}, social.Permanent, "http_403"},
	} {
		s, p := setup(t)
		s.On("POST", "/2/tweets", pt.Reply(c.status, c.body))
		cp := &pt.Checkpoints{}
		_, err := p.Publish(context.Background(), cred(), req(social.FormatText, "x", cp))
		e := pt.KindError(t, err, c.kind)
		pt.Equal(t, "code", e.Code, c.code)
		_, marked := cp.Last()["create_sent_at"]
		pt.Equal(t, "marker kept", marked, c.kind == social.Unknown)
	}
}

func TestOAuthAndRotatingRefresh(t *testing.T) {
	s, p := setup(t)
	u := p.AuthorizeURL("st", "verifier", "https://app.example/cb")
	if !strings.Contains(u, "code_challenge_method=S256") || !strings.Contains(u, "offline.access") {
		t.Fatal(u)
	}
	s.On("POST", "/2/oauth2/token", pt.Seq(
		pt.Reply(200, map[string]any{"access_token": "a1", "refresh_token": "r1", "expires_in": 7200}),
		pt.Reply(200, map[string]any{"access_token": "a2", "refresh_token": "r2", "expires_in": 7200}),
		pt.Reply(400, map[string]any{"error": "invalid_grant"})))
	s.On("GET", "/2/users/me", pt.Reply(200, map[string]any{"data": map[string]any{"id": uid, "username": "green4living"}}))
	c, accts, err := p.Exchange(context.Background(), "code", "verifier", "https://app.example/cb")
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "account", accts[0].ExternalAccountID, uid)
	sent := s.Last("POST", "/2/oauth2/token")
	pt.Equal(t, "verifier", sent.Form.Get("code_verifier"), "verifier")
	if !strings.HasPrefix(sent.Header.Get("Authorization"), "Basic ") {
		t.Fatal("no basic auth")
	}
	next, err := p.Refresh(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "sent old refresh token", s.Last("POST", "/2/oauth2/token").Form.Get("refresh_token"), "r1")
	pt.Equal(t, "new refresh token", next.RefreshToken, "r2")
	pt.Equal(t, "new access token", next.AccessToken, "a2")
	_, err = p.Refresh(context.Background(), next)
	pt.Kind(t, err, social.AuthExpired)
	pt.NoSecret(t, err, "r2", secret)
}

func TestDeleteAndUnsupported(t *testing.T) {
	s, p := setup(t)
	s.On("DELETE", "/2/tweets/t1", pt.Reply(http.StatusOK, map[string]any{"data": map[string]any{"deleted": true}}))
	if err := p.Delete(context.Background(), cred(), social.Account{}, "t1"); err != nil {
		t.Fatal(err)
	}
	_, err := p.Publish(context.Background(), cred(), req(social.FormatStory, "x", nil, pt.Image("u")))
	pt.NotSupported(t, err)
}

func TestReconcileFullPageIsInconclusive(t *testing.T) {
	s, p := setup(t)
	items := make([]map[string]any, 10)
	for i := range items {
		items[i] = map[string]any{"id": "o", "text": "another post", "created_at": time.Now().UTC().Format(time.RFC3339)}
	}
	s.On("GET", "/2/users/"+uid+"/tweets", tweets(items...))
	r := req(social.FormatText, "hello tcas", nil)
	r.PriorState = map[string]any{"create_sent_at": time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)}
	res, err := p.Reconcile(context.Background(), cred(), r)
	if err != nil || res.Found || res.Definitive {
		t.Fatalf("%+v %v", res, err)
	}
}

// A create without a definite answer, and then a list that does not reach back far enough: the post may be online, so
// only a person who chose to send again gets a second create.
func TestPublishDoesNotRepeatWhenTheLookupIsIncomplete(t *testing.T) {
	s, p := setup(t)
	items := make([]map[string]any, 10)
	for i := range items {
		items[i] = map[string]any{"id": "o", "text": "another post", "created_at": time.Now().UTC().Format(time.RFC3339)}
	}
	s.On("GET", "/2/users/"+uid+"/tweets", tweets(items...))
	s.On("POST", "/2/tweets", pt.Reply(201, map[string]any{"data": map[string]any{"id": "t2"}}))
	sent := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	r := req(social.FormatText, "hello tcas", nil)
	r.PriorState = map[string]any{"create_sent_at": sent}
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Equal(t, "creates", s.Count("POST", "/2/tweets"), 0)
	pt.Equal(t, "code", pt.KindError(t, err, social.Unknown).Code, social.CodeResendNeedsConfirmation)

	r.PriorState = map[string]any{"create_sent_at": sent, "resend_for": sent}
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "creates after a person chose to send", s.Count("POST", "/2/tweets"), 1)
}

// A 429 proves that nothing was sent, so the permission a person gave to send again is still unused.
func TestPermissionToResendSurvivesARateLimit(t *testing.T) {
	s, p := setup(t)
	items := make([]map[string]any, 10)
	for i := range items {
		items[i] = map[string]any{"id": "o", "text": "another post", "created_at": time.Now().UTC().Format(time.RFC3339)}
	}
	s.On("GET", "/2/users/"+uid+"/tweets", tweets(items...))
	s.On("POST", "/2/tweets", pt.Seq(pt.Reply(429, map[string]any{}), pt.Reply(201, map[string]any{"data": map[string]any{"id": "t2"}})))
	sent := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	cp := &pt.Checkpoints{}
	r := req(social.FormatText, "hello tcas", nil)
	r.Checkpoint = cp.Func()
	r.PriorState = map[string]any{"create_sent_at": sent, "resend_for": sent}
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.RateLimited)
	r.PriorState = cp.Last() // what the engine's next attempt reads
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "creates", s.Count("POST", "/2/tweets"), 2)
}
