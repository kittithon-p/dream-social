package mastodon

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	pt "github.com/kittithon-p/dream-social/internal/social/providertest"
)

const (
	token    = "MASTO-ACCESS-TOKEN-123"
	secret   = "MASTO-CLIENT-SECRET-1"
	statuses = "/api/v1/statuses"
	server   = "https://mastodon.example"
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

func posted(id string) pt.Handler {
	return pt.Reply(200, map[string]any{"id": id, "url": server + "/@a/" + id})
}

func req(format, caption string, cp *pt.Checkpoints, media ...social.Media) social.PublishRequest {
	r := social.PublishRequest{Account: social.Account{ExternalAccountID: "a@mastodon.example", InstanceURL: server}, Format: format, Caption: caption,
		Media: media, IdempotencyKey: "target-1"}
	if cp != nil {
		r.Checkpoint = cp.Func()
	}
	return r
}

func cred() social.Credential {
	return social.Credential{AccessToken: token, Extra: map[string]string{ExtraAccountID: "7"}}
}

func TestMediaUploadStatusAndReply(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/api/v2/media", pt.Reply(202, map[string]any{"id": "m1"}))
	s.On("GET", "/api/v1/media/m1", pt.Seq(pt.Reply(206, map[string]any{}), pt.Reply(200, map[string]any{"id": "m1"})))
	s.On("POST", statuses, pt.Seq(posted("1"), posted("2")))
	r := req(social.FormatVideo, "สวัสดี", nil, pt.Video("u", nil))
	r.FirstComment = "#dek70"
	r.Options = map[string]any{"visibility": "unlisted"}
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "id", res.ExternalID, "1")
	pt.Equal(t, "reply", res.FirstCommentID, "2")
	posts := s.Requests("POST", statuses)
	first, second := posts[0].JSON(t), posts[1].JSON(t)
	pt.Equal(t, "media", fmt.Sprint(first["media_ids"]), "[m1]")
	pt.Equal(t, "visibility", first["visibility"].(string), "unlisted")
	pt.Equal(t, "in reply to", second["in_reply_to_id"].(string), "1")
	if posts[0].Header.Get("Idempotency-Key") == posts[1].Header.Get("Idempotency-Key") {
		t.Fatal("reply needs its own key")
	}
}

func TestKeyWindowThenLookup(t *testing.T) {
	s, p := setup(t)
	s.On("POST", statuses, pt.Seq(pt.Reply(500, map[string]any{}), posted("1")))
	cp := &pt.Checkpoints{}
	r := req(social.FormatText, "hello tcas", cp)
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Retryable)
	r.PriorState = cp.Last()
	res, err := p.Reconcile(context.Background(), cred(), r)
	if err != nil || res.Found || !res.Definitive || res.Listed {
		t.Fatalf("inside the window: %+v %v", res, err)
	}
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	posts := s.Requests("POST", statuses)
	pt.Equal(t, "same key", posts[1].Header.Get("Idempotency-Key"), posts[0].Header.Get("Idempotency-Key"))

	old := time.Now().Add(-2 * time.Hour).UTC()
	r.PriorState = map[string]any{"idem_key": "k", "create_sent_at": old.Format(time.RFC3339Nano)}
	s.On("GET", "/api/v1/accounts/7/statuses", pt.Reply(200, []any{}))
	res, err = p.Reconcile(context.Background(), cred(), r)
	if err != nil || !res.Listed {
		t.Fatalf("missing: %+v %v", res, err)
	}
	s.On("GET", "/api/v1/accounts/7/statuses", pt.Reply(200, []any{map[string]any{"id": "9", "content": "<p>hello tcas</p>",
		"created_at": old.Add(time.Second).Format(time.RFC3339Nano), "application": map[string]any{"name": AppName}}}))
	out, err := p.Publish(context.Background(), cred(), r)
	if err != nil || out.ExternalID != "9" {
		t.Fatalf("found instead of reposting: %+v %v", out, err)
	}
	pt.Equal(t, "creates", s.Count("POST", statuses), 2)
}

func TestErrorMapping(t *testing.T) {
	pt.ErrorMapping(t, "POST", statuses, nil, func(s *pt.Server) error {
		_, err := newProvider(s).Publish(context.Background(), cred(), req(social.FormatText, "x", nil))
		return err
	}, token)
	_, p := setup(t)
	_, err := p.Publish(context.Background(), cred(), req(social.FormatStory, "x", nil, pt.Image("u")))
	pt.NotSupported(t, err)
}

func TestRegisterAuthorizeExchange(t *testing.T) {
	s, p := setup(t)
	s.On("GET", "/.well-known/oauth-authorization-server", pt.Reply(200, map[string]any{"scopes_supported": []any{"profile"}}))
	s.On("POST", "/api/v1/apps", pt.Reply(200, map[string]any{"client_id": "cid", "client_secret": secret}))
	s.On("POST", "/oauth/token", pt.Reply(200, map[string]any{"access_token": token, "scope": "profile"}))
	s.On("GET", "/api/v1/accounts/verify_credentials", pt.Reply(200, map[string]any{"id": "7", "username": "green4living"}))
	s.On("DELETE", statuses+"/1", pt.Reply(http.StatusOK, map[string]any{}))
	app, err := p.RegisterApp(context.Background(), "Mastodon.Example/", "https://app.example/cb")
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "instance", app.Instance, server)
	if strings.Contains(fmt.Sprintf("%v %#v", app, app), secret) {
		t.Fatal("secret printed")
	}
	u, err := p.AuthorizeURLFor(app, "st", "verifier", "https://app.example/cb")
	if err != nil || !strings.HasPrefix(u, server+"/oauth/authorize?") || !strings.Contains(u, "S256") || !strings.Contains(u, "profile") {
		t.Fatal(u, err)
	}
	c, info, err := p.ExchangeFor(context.Background(), app, "code", "verifier", "https://app.example/cb")
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "account", info.ExternalAccountID, "green4living@mastodon.example")
	pt.Equal(t, "account id", c.Extra[ExtraAccountID], "7")
	acct := social.Account{ExternalAccountID: info.ExternalAccountID, InstanceURL: info.InstanceURL}
	if _, err := p.ValidateAccount(context.Background(), c, acct); err != nil {
		t.Fatal(err)
	}
	if err := p.Delete(context.Background(), c, acct, "1"); err != nil {
		t.Fatal(err)
	}
}

func TestUnsafeServersAreRefused(t *testing.T) {
	p := New(Config{})
	for _, instance := range []string{"", "http://mastodon.example", "https://127.0.0.1", "localhost", "https://user@mastodon.example", "https://mastodon.example:8443", "https://mastodon.example/path"} {
		_, err := p.RegisterApp(context.Background(), instance, "https://app.example/cb")
		pt.Kind(t, err, social.Permanent)
	}
}

// The key is forgotten an hour after the first request. A later refusal must not erase when that was, or the next
// attempt would post again without looking.
func TestLostAnswerIsRememberedThroughLaterRefusals(t *testing.T) {
	s, p := setup(t)
	s.On("POST", statuses, pt.Seq(pt.Reply(500, map[string]any{}), pt.Reply(429, map[string]any{}), posted("2")))
	cp := &pt.Checkpoints{}
	r := req(social.FormatText, "hello", cp)
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Retryable)
	r.PriorState = cp.Last()
	_, err = p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.RateLimited)
	r.PriorState = cp.Last()
	now := time.Now()
	p.cfg.Now = func() time.Time { return now.Add(2 * time.Hour) }
	s.On("GET", "/api/v1/accounts/7/statuses", pt.Reply(200, []any{map[string]any{"id": "9", "content": "<p>hello</p>",
		"created_at": now.UTC().Format(time.RFC3339Nano), "application": map[string]any{"name": AppName}}}))
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil || res.ExternalID != "9" {
		t.Fatalf("not looked up first: %+v %v", res, err)
	}
	pt.Equal(t, "creates", s.Count("POST", statuses), 2)
}

// A person's "send again" covers one repeat. It must not let a later automatic attempt skip the check.
func TestPermissionToResendIsUsedOnce(t *testing.T) {
	s, p := setup(t)
	s.On("POST", statuses, pt.Seq(pt.Reply(500, map[string]any{}), pt.Reply(500, map[string]any{}), posted("2")))
	cp := &pt.Checkpoints{}
	r := req(social.FormatText, "hello", cp)
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Retryable)
	r.PriorState = cp.Last()
	r.PriorState[social.StateResendFor] = r.PriorState[social.StateCreateSent]
	_, err = p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Retryable)
	r.PriorState = cp.Last()
	now := time.Now()
	p.cfg.Now = func() time.Time { return now.Add(2 * time.Hour) }
	newer := make([]any, 40) // a full list that does not reach back to the first attempt
	for i := range newer {
		newer[i] = map[string]any{"id": fmt.Sprint(100 + i), "content": "<p>other</p>", "created_at": now.UTC().Format(time.RFC3339Nano)}
	}
	s.On("GET", "/api/v1/accounts/7/statuses", pt.Reply(200, newer))
	_, err = p.Publish(context.Background(), cred(), r)
	if social.AsError(err).Code != social.CodeResendNeedsConfirmation {
		t.Fatalf("error = %v", err)
	}
	pt.Equal(t, "creates", s.Count("POST", statuses), 2)
}
