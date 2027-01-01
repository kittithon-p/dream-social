package bluesky

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	pt "github.com/kittithon-p/dream-social/internal/social/providertest"
)

const (
	token  = "BSKY-ACCESS-JWT-123"
	did    = "did:plc:abc"
	create = "/xrpc/com.atproto.repo.createRecord"
	get    = "/xrpc/com.atproto.repo.getRecord"
)

func newProvider(s *pt.Server) *Provider {
	p := New(Config{BaseURL: s.URL, PollInterval: time.Millisecond, PollTimeout: time.Second})
	p.client = s.Client // the stub server is on loopback, which the safe client refuses
	return p
}

func setup(t *testing.T) (*pt.Server, *Provider) {
	s := pt.New(t)
	return s, newProvider(s)
}

func record(id string) pt.Handler {
	return pt.Reply(200, map[string]any{"uri": "at://" + did + "/app.bsky.feed.post/" + id, "cid": "cid-" + id})
}

func notFound() pt.Handler { return pt.Reply(400, map[string]any{"error": "RecordNotFound"}) }

func req(format, caption string, cp *pt.Checkpoints, media ...social.Media) social.PublishRequest {
	r := social.PublishRequest{Account: social.Account{ExternalAccountID: did, Username: "green4living.bsky.social"}, Format: format, Caption: caption, Media: media}
	if cp != nil {
		r.Checkpoint = cp.Func()
	}
	return r
}

func cred() social.Credential { return social.Credential{AccessToken: token} }

func TestTextFacetsAndReply(t *testing.T) {
	s, p := setup(t)
	s.On("POST", create, pt.Seq(record("1"), record("2")))
	r := req(social.FormatText, "ดู https://a.example/x. #ติว", nil)
	r.FirstComment = "#dek70"
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(res.URL, "https://bsky.app/profile/green4living.bsky.social/post/") || res.FirstCommentID == "" {
		t.Fatalf("%+v", res)
	}
	posts := s.Requests("POST", create)
	first := posts[0].JSON(t)
	pt.Equal(t, "rkey length", len(first["rkey"].(string)), 13)
	f := first["record"].(map[string]any)["facets"].([]any)
	index := f[0].(map[string]any)["index"].(map[string]any)
	// "ดู " is 7 bytes; the trailing dot is not part of the link.
	pt.Equal(t, "start", index["byteStart"].(float64), 7)
	pt.Equal(t, "end", index["byteEnd"].(float64), 7+float64(len("https://a.example/x")))
	tag := f[1].(map[string]any)["features"].([]any)[0].(map[string]any)
	pt.Equal(t, "tag", tag["tag"].(string), "ติว")
	reply := posts[1].JSON(t)["record"].(map[string]any)["reply"].(map[string]any)
	pt.Equal(t, "parent", reply["parent"].(map[string]any)["cid"].(string), "cid-1")

	_, err = p.Publish(context.Background(), cred(), req(social.FormatText, strings.Repeat("a", 301), nil))
	pt.Kind(t, err, social.Permanent)
}

// The limit is 300 graphemes: an emoji with a skin tone or joined by ZWJ is one, as the composer counts it.
func TestEmojiSequencesCountAsOneCharacter(t *testing.T) {
	for _, text := range []string{strings.Repeat("👍🏽", 200), strings.Repeat("👨‍👩‍👧", 150), strings.Repeat("🧑🏽‍💻", 150), strings.Repeat("น้ำ", 150)} {
		s, p := setup(t)
		s.On("POST", create, record("1"))
		s.On("GET", get, notFound())
		if _, err := p.Publish(context.Background(), cred(), req(social.FormatText, text, nil)); err != nil {
			t.Errorf("%q: %v", []rune(text)[:5], err)
		}
	}
	s, p := setup(t)
	_, err := p.Publish(context.Background(), cred(), req(social.FormatText, strings.Repeat("👍🏽", 301), nil))
	pt.Equal(t, "code", pt.KindError(t, err, social.Permanent).Code, "text_too_long")
	pt.Equal(t, "nothing sent", s.Count("POST", create), 0)
}

func TestImagesAndVideo(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/xrpc/com.atproto.repo.uploadBlob", pt.Reply(200, map[string]any{"blob": map[string]any{"ref": "b1"}}))
	s.On("POST", create, record("1"))
	if _, err := p.Publish(context.Background(), cred(), req(social.FormatCarousel, "x", nil, pt.Image("u"), pt.Image("v"))); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "blobs", s.Count("POST", "/xrpc/com.atproto.repo.uploadBlob"), 2)
	if b := string(s.Last("POST", create).Body); !strings.Contains(b, "app.bsky.embed.images") || !strings.Contains(b, `"ref":"b1"`) {
		t.Fatal(b)
	}

	s.On("GET", "/xrpc/com.atproto.server.getServiceAuth", pt.Reply(200, map[string]any{"token": "service-token"}))
	s.On("POST", "/xrpc/app.bsky.video.uploadVideo", pt.Reply(200, map[string]any{"jobStatus": map[string]any{"jobId": "j1"}}))
	s.On("GET", "/xrpc/app.bsky.video.getJobStatus", pt.Seq(pt.Reply(200, map[string]any{"jobStatus": map[string]any{"state": "JOB_STATE_ENCODING"}}),
		pt.Reply(200, map[string]any{"jobStatus": map[string]any{"state": "JOB_STATE_COMPLETED", "blob": map[string]any{"ref": "v1"}}})))
	if _, err := p.Publish(context.Background(), cred(), req(social.FormatVideo, "x", nil, pt.Video("u", nil))); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "service token", s.Last("POST", "/xrpc/app.bsky.video.uploadVideo").Header.Get("Authorization"), "Bearer service-token")
}

func TestSameKeyOnRetryAndReconcile(t *testing.T) {
	s, p := setup(t)
	s.On("POST", create, pt.Seq(pt.Reply(500, map[string]any{}), record("1")))
	s.On("GET", get, pt.Seq(notFound(), notFound(), record("1")))
	cp := &pt.Checkpoints{}
	r := req(social.FormatText, "x", cp)
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Retryable)
	r.PriorState = cp.Last()
	res, err := p.Reconcile(context.Background(), cred(), r)
	if err != nil || res.Found || !res.Definitive {
		t.Fatalf("absent: %+v %v", res, err)
	}
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	posts := s.Requests("POST", create)
	pt.Equal(t, "same rkey", posts[1].JSON(t)["rkey"].(string), posts[0].JSON(t)["rkey"].(string))
	res, err = p.Reconcile(context.Background(), cred(), r)
	if err != nil || !res.Found {
		t.Fatalf("present: %+v %v", res, err)
	}
}

func TestErrorMapping(t *testing.T) {
	pt.ErrorMapping(t, "POST", create, nil, func(s *pt.Server) error {
		_, err := newProvider(s).Publish(context.Background(), cred(), req(social.FormatText, "x", nil))
		return err
	}, token)
	s, p := setup(t)
	s.On("POST", create, pt.Reply(400, map[string]any{"error": "ExpiredToken"}))
	_, err := p.Publish(context.Background(), cred(), req(social.FormatText, "x", nil))
	pt.Kind(t, err, social.AuthExpired)
}

func jwt(exp string) string {
	return "h." + base64.RawURLEncoding.EncodeToString([]byte(`{"exp":`+exp+`}`)) + ".s"
}

func TestConnectRefreshValidateDelete(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/xrpc/com.atproto.server.createSession", pt.Reply(200, map[string]any{"accessJwt": jwt("2000000000"), "refreshJwt": "refresh-1", "did": did, "handle": "green4living.bsky.social",
		"didDoc": map[string]any{"service": []any{map[string]any{"id": "#atproto_pds", "serviceEndpoint": "https://pds.example.com"}}}}))
	s.On("POST", "/xrpc/com.atproto.server.refreshSession", pt.Reply(200, map[string]any{"accessJwt": jwt("2000000001"), "refreshJwt": "refresh-2", "did": did}))
	s.On("GET", "/xrpc/com.atproto.server.getSession", pt.Reply(200, map[string]any{"did": did, "handle": "green4living.bsky.social", "active": true}))
	s.On("POST", "/xrpc/com.atproto.repo.deleteRecord", pt.Reply(200, map[string]any{}))
	c, info, err := p.Connect(context.Background(), "", "@green4living.bsky.social", "app-pass-word")
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "did", info.ExternalAccountID, did)
	pt.Equal(t, "pds", c.Extra[ExtraPDS], "https://pds.example.com")
	pt.Equal(t, "expiry", c.ExpiresAt.Unix(), 2000000000)
	for _, v := range c.Extra {
		if v == "app-pass-word" {
			t.Fatal("app password stored")
		}
	}
	next, err := p.Refresh(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "sent refresh token", s.Last("POST", "/xrpc/com.atproto.server.refreshSession").Header.Get("Authorization"), "Bearer refresh-1")
	pt.Equal(t, "new refresh token", next.RefreshToken, "refresh-2")
	acct := social.Account{ExternalAccountID: did}
	if _, err := p.ValidateAccount(context.Background(), next, acct); err != nil {
		t.Fatal(err)
	}
	if err := p.Delete(context.Background(), next, acct, "at://"+did+"/app.bsky.feed.post/3abc"); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "rkey", s.Last("POST", "/xrpc/com.atproto.repo.deleteRecord").JSON(t)["rkey"].(string), "3abc")
}

func TestPrivateServersAreRefused(t *testing.T) {
	p := New(Config{})
	for _, server := range []string{"http://bsky.social", "https://127.0.0.1", "https://10.0.0.1", "https://localhost"} {
		_, _, err := p.Connect(context.Background(), server, "a.test", "pw")
		pt.Kind(t, err, social.Permanent)
	}
}
