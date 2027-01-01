package pinterest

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
	token  = "PIN-ACCESS-TOKEN-123"
	secret = "PIN-CLIENT-SECRET-1"
)

func newProvider(s *pt.Server) *Provider {
	return New(Config{ClientID: "cid", ClientSecret: secret, BaseURL: s.URL, PollInterval: time.Millisecond, PollTimeout: time.Second}, s.Client)
}

func setup(t *testing.T) (*pt.Server, *Provider) {
	s := pt.New(t)
	return s, newProvider(s)
}

func req(cp *pt.Checkpoints, media ...social.Media) social.PublishRequest {
	r := social.PublishRequest{Account: social.Account{ExternalAccountID: "u1"}, Format: social.FormatPin, Caption: "สูตรอ่านหนังสือ", Media: media,
		Options: map[string]any{"board_id": "b1"}}
	if cp != nil {
		r.Checkpoint = cp.Func()
	}
	return r
}

func cred() social.Credential { return social.Credential{AccessToken: token} }

func TestImageAndMultiImagePins(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/v5/pins", pt.Reply(201, map[string]any{"id": "p1"}))
	r := req(nil, pt.Image("https://cdn.example/a.jpg"))
	r.LinkURL, r.FirstComment = "https://sunnybooks.example", "x"
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "url", res.URL, "https://www.pinterest.com/pin/p1/")
	if res.FirstCommentErr == nil {
		t.Fatal("first comment must be reported as unsupported")
	}
	body := s.Last("POST", "/v5/pins").JSON(t)
	pt.Equal(t, "board", body["board_id"].(string), "b1")
	pt.Equal(t, "link", body["link"].(string), "https://sunnybooks.example")
	pt.Equal(t, "source", body["media_source"].(map[string]any)["source_type"].(string), "image_url")

	if _, err := p.Publish(context.Background(), cred(), req(nil, pt.Image("https://cdn.example/1.jpg"), pt.Image("https://cdn.example/2.jpg"))); err != nil {
		t.Fatal(err)
	}
	if b := string(s.Last("POST", "/v5/pins").Body); !strings.Contains(b, "multiple_image_urls") {
		t.Fatal(b)
	}
	noBoard := req(nil, pt.Image("u"))
	noBoard.Options = nil
	_, err = p.Publish(context.Background(), cred(), noBoard)
	pt.Equal(t, "code", pt.KindError(t, err, social.Permanent).Code, "board_required")
	_, err = p.Publish(context.Background(), cred(), req(nil))
	pt.NotSupported(t, err)
}

func TestVideoUploadAndResume(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/v5/media", pt.Reply(201, map[string]any{"media_id": "m1", "upload_url": s.URL + "/s3", "upload_parameters": map[string]any{"key": "k1", "policy": "SIGNEDPOLICY"}}))
	s.On("POST", "/s3", pt.Reply(204, nil))
	s.On("GET", "/v5/media/m1", pt.Seq(pt.Reply(200, map[string]any{"status": "processing"}), pt.Reply(200, map[string]any{"status": "succeeded"})))
	s.On("POST", "/v5/pins", pt.Seq(pt.Reply(500, map[string]any{}), pt.Reply(201, map[string]any{"id": "p1"})))
	cp := &pt.Checkpoints{}
	r := req(cp, pt.Video("u", nil))
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Unknown)
	up := s.Last("POST", "/s3")
	pt.Equal(t, "param", up.Form.Get("key"), "k1")
	pt.Equal(t, "file", len(up.Files["file"]), 24)
	pt.Equal(t, "no bearer", up.Header.Get("Authorization"), "")

	r.PriorState = cp.Last()
	s.On("GET", "/v5/boards/b1/pins", pt.Reply(200, map[string]any{"items": []any{}}))
	res, err := p.Reconcile(context.Background(), cred(), r)
	if err != nil || res.Found || !res.Listed {
		t.Fatalf("missing: %+v %v", res, err)
	}
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "video uploaded once", s.Count("POST", "/v5/media"), 1)

	s.On("GET", "/v5/boards/b1/pins", pt.Reply(200, map[string]any{"items": []any{map[string]any{"id": "p9", "title": "สูตรอ่านหนังสือ",
		"description": "สูตรอ่านหนังสือ", "created_at": time.Now().UTC().Format("2006-01-02T15:04:05")}}}))
	res, err = p.Reconcile(context.Background(), cred(), r)
	if err != nil || !res.Found || res.ExternalID != "p9" {
		t.Fatalf("found: %+v %v", res, err)
	}
}

func TestErrorMapping(t *testing.T) {
	pt.ErrorMapping(t, "POST", "/v5/media", nil, func(s *pt.Server) error {
		_, err := newProvider(s).Publish(context.Background(), cred(), req(nil, pt.Video("u", nil)))
		return err
	}, token, secret)
}

func TestOAuthRefreshBoardsDelete(t *testing.T) {
	s, p := setup(t)
	if u := p.AuthorizeURL("st", "", "https://app.example/cb"); !strings.Contains(u, "pins%3Awrite") {
		t.Fatal(u)
	}
	s.On("POST", "/v5/oauth/token", pt.Seq(pt.Reply(200, map[string]any{"access_token": "a1", "refresh_token": "r1", "expires_in": 2592000}),
		pt.Reply(200, map[string]any{"access_token": "a2", "expires_in": 2592000})))
	s.On("GET", "/v5/user_account", pt.Reply(200, map[string]any{"id": "u1", "username": "green4living", "account_type": "BUSINESS"}))
	s.On("GET", "/v5/boards", pt.Seq(pt.Reply(200, map[string]any{"items": []any{}, "bookmark": "next"}),
		pt.Reply(200, map[string]any{"items": []any{map[string]any{"id": "b1", "name": "Health"}}})))
	s.On("DELETE", "/v5/pins/p1", pt.Reply(http.StatusNoContent, nil))
	c, accts, err := p.Exchange(context.Background(), "code", "", "https://app.example/cb")
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "account", accts[0].ExternalAccountID, "u1")
	if !strings.HasPrefix(s.Last("POST", "/v5/oauth/token").Header.Get("Authorization"), "Basic ") {
		t.Fatal("basic auth")
	}
	next, err := p.Refresh(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "access", next.AccessToken, "a2")
	pt.Equal(t, "refresh kept", next.RefreshToken, "r1")
	boards, err := p.Boards(context.Background(), c)
	if err != nil || len(boards) != 1 {
		t.Fatalf("boards: %v %v", boards, err)
	}
	if err := p.Delete(context.Background(), c, social.Account{}, "p1"); err != nil {
		t.Fatal(err)
	}
}

func TestPublishDoesNotRepeatWhenTheLookupIsIncomplete(t *testing.T) {
	s, p := setup(t)
	// A board with more pages than are read.
	s.On("GET", "/v5/boards/b1/pins", pt.Reply(200, map[string]any{"items": []any{}, "bookmark": "more"}))
	s.On("POST", "/v5/pins", pt.Reply(201, map[string]any{"id": "p1"}))
	sent := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	r := req(nil, pt.Image("https://cdn.example/a.jpg"))
	r.PriorState = map[string]any{"create_sent_at": sent}
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Equal(t, "creates", s.Count("POST", "/v5/pins"), 0)
	pt.Equal(t, "code", pt.KindError(t, err, social.Unknown).Code, social.CodeResendNeedsConfirmation)

	r.PriorState = map[string]any{"create_sent_at": sent, "resend_for": sent}
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "creates after a person chose to send", s.Count("POST", "/v5/pins"), 1)
}

// A 429 proves that nothing was sent, so the permission a person gave to send again is still unused.
func TestPermissionToResendSurvivesARateLimit(t *testing.T) {
	s, p := setup(t)
	// A board with more pages than are read.
	s.On("GET", "/v5/boards/b1/pins", pt.Reply(200, map[string]any{"items": []any{}, "bookmark": "more"}))
	s.On("POST", "/v5/pins", pt.Seq(pt.Reply(429, map[string]any{}), pt.Reply(201, map[string]any{"id": "p1"})))
	sent := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	cp := &pt.Checkpoints{}
	r := req(nil, pt.Image("https://cdn.example/a.jpg"))
	r.Checkpoint = cp.Func()
	r.PriorState = map[string]any{"create_sent_at": sent, "resend_for": sent}
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.RateLimited)
	r.PriorState = cp.Last() // what the engine's next attempt reads
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "creates", s.Count("POST", "/v5/pins"), 2)
}
