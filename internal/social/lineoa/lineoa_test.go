package lineoa

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	pt "github.com/kittithon-p/dream-social/internal/social/providertest"
)

const (
	token  = "LINE-ACCESS-TOKEN-123"
	secret = "LINE-CHANNEL-SECRET-1"
	bcast  = "/v2/bot/message/broadcast"
)

func newProvider(s *pt.Server) *Provider { return New(Config{BaseURL: s.URL}, s.Client) }

func setup(t *testing.T) (*pt.Server, *Provider) {
	s := pt.New(t)
	s.On("GET", "/v2/bot/message/quota", pt.Reply(200, map[string]any{"type": "limited", "value": 300}))
	s.On("GET", "/v2/bot/message/quota/consumption", pt.Reply(200, map[string]any{"totalUsage": 12}))
	return s, newProvider(s)
}

func cred() social.Credential {
	return social.Credential{AccessToken: token, Extra: map[string]string{ExtraChannelID: "123", ExtraChannelSecret: secret}}
}

func req(cp *pt.Checkpoints, media ...social.Media) social.PublishRequest {
	r := social.PublishRequest{Format: social.FormatBroadcast, Caption: "ข่าวใหม่", Media: media, IdempotencyKey: "target-1"}
	if cp != nil {
		r.Checkpoint = cp.Func()
	}
	return r
}

func accepted(w http.ResponseWriter, _ pt.Request, _ int) {
	w.Header().Set("X-Line-Request-Id", "req-1")
	pt.JSON(w, 200, map[string]any{})
}

func TestBroadcastMessages(t *testing.T) {
	s, p := setup(t)
	s.On("POST", bcast, accepted)
	r := req(nil, pt.Image("https://cdn.example/a.jpg"))
	r.FirstComment = "x"
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "id", res.ExternalID, "req-1")
	if res.FirstCommentErr == nil {
		t.Fatal("first comment must be reported as unsupported")
	}
	sent := s.Last("POST", bcast)
	msgs := sent.JSON(t)["messages"].([]any)
	pt.Equal(t, "messages", len(msgs), 2)
	pt.Equal(t, "preview", msgs[1].(map[string]any)["previewImageUrl"].(string), "https://cdn.example/a.jpg")
	if len(sent.Header.Get("X-Line-Retry-Key")) != 36 {
		t.Fatal("retry key must be a UUID")
	}

	_, err = p.Publish(context.Background(), cred(), req(nil, pt.Video("https://cdn.example/v.mp4", nil)))
	pt.Equal(t, "code", pt.KindError(t, err, social.Permanent).Code, "preview_image_required")

	video := pt.Video("https://cdn.example/v.mp4", nil)
	video.PreviewURL = "https://cdn.example/poster.jpg"
	if _, err := p.Publish(context.Background(), cred(), req(nil, video)); err != nil {
		t.Fatal(err)
	}
	last := s.Last("POST", bcast).JSON(t)["messages"].([]any)[1].(map[string]any)
	pt.Equal(t, "poster", last["previewImageUrl"].(string), "https://cdn.example/poster.jpg")
}

func TestRetryWithSameKeyDoesNotSendTwice(t *testing.T) {
	s, p := setup(t)
	s.On("POST", bcast, pt.Seq(pt.Reply(500, map[string]any{}), func(w http.ResponseWriter, _ pt.Request, _ int) {
		w.Header().Set("X-Line-Accepted-Request-Id", "req-0")
		pt.JSON(w, 409, map[string]any{"message": "The retry key is already accepted"})
	}))
	cp := &pt.Checkpoints{}
	r := req(cp)
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Retryable)
	r.PriorState = cp.Last()
	rec, err := p.Reconcile(context.Background(), cred(), r)
	if err != nil || rec.Found || !rec.Definitive {
		t.Fatalf("within the window: %+v %v", rec, err)
	}
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil || res.ExternalID != "req-0" {
		t.Fatalf("409 is success: %+v %v", res, err)
	}
	sends := s.Requests("POST", bcast)
	pt.Equal(t, "same key", sends[1].Header.Get("X-Line-Retry-Key"), sends[0].Header.Get("X-Line-Retry-Key"))

	r.PriorState["create_sent_at"] = time.Now().Add(-25 * time.Hour).UTC().Format(time.RFC3339Nano)
	_, err = p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Unknown)
	rec, err = p.Reconcile(context.Background(), cred(), r)
	if err != nil || rec.Definitive {
		t.Fatalf("after the window: %+v %v", rec, err)
	}
	pt.Equal(t, "sends", s.Count("POST", bcast), 2)

	// After the window only a person can ask to send again; the key stays.
	r.PriorState[social.StateResendFor] = r.PriorState[social.StateCreateSent]
	s.On("POST", bcast, accepted)
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "key kept", s.Last("POST", bcast).Header.Get("X-Line-Retry-Key"), sends[0].Header.Get("X-Line-Retry-Key"))
}

func TestQuota(t *testing.T) {
	s, p := setup(t)
	s.On("GET", "/v2/bot/message/quota/consumption", pt.Reply(200, map[string]any{"totalUsage": 300}))
	_, err := p.Publish(context.Background(), cred(), req(nil))
	pt.Equal(t, "code", pt.KindError(t, err, social.Permanent).Code, "monthly_quota_exceeded")

	s.On("GET", "/v2/bot/message/quota/consumption", pt.Reply(200, map[string]any{"totalUsage": 1}))
	s.On("POST", bcast, pt.Reply(429, map[string]any{"message": "You have reached your monthly limit."}))
	_, err = p.Publish(context.Background(), cred(), req(nil))
	pt.Kind(t, err, social.Permanent)
}

func TestErrorMapping(t *testing.T) {
	pt.ErrorMapping(t, "POST", bcast, func(s *pt.Server) {
		s.On("GET", "/v2/bot/message/quota", pt.Reply(200, map[string]any{"type": "none"}))
	}, func(s *pt.Server) error {
		_, err := newProvider(s).Publish(context.Background(), cred(), req(nil))
		return err
	}, token, secret)
}

func TestConnectAndTokenIssue(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/oauth2/v3/token", pt.Seq(pt.Reply(200, map[string]any{"access_token": "st1", "expires_in": 900}),
		pt.Reply(400, map[string]any{"error": "invalid_client"})))
	s.On("GET", "/v2/bot/info", pt.Reply(200, map[string]any{"userId": "U1", "basicId": "@green4living", "displayName": "Green4Living"}))
	c, info, err := p.Connect(context.Background(), "123", secret)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "account", info.ExternalAccountID, "U1")
	pt.Equal(t, "grant", s.Last("POST", "/oauth2/v3/token").Form.Get("grant_type"), "client_credentials")
	if c.ExpiresAt == nil {
		t.Fatal("stateless tokens expire")
	}
	_, err = p.Refresh(context.Background(), c)
	pt.Kind(t, err, social.AuthExpired)
	pt.NoSecret(t, err, secret)
}

func TestResendPermissionUsedInsideTheWindowIsSpent(t *testing.T) {
	s, p := setup(t)
	s.On("POST", bcast, pt.Reply(500, map[string]any{}))
	mark := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
	cp := &pt.Checkpoints{}
	r := req(cp)
	r.PriorState = map[string]any{"retry_key": "11111111-1111-8111-8111-111111111111", social.StateCreateSent: mark, social.StateResendFor: mark}
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Retryable)
	r.PriorState = cp.Last()
	if _, kept := r.PriorState[social.StateResendFor]; kept || r.PriorState[social.StateCreateSent] != mark {
		t.Fatalf("state = %v", r.PriorState)
	}
	later := New(Config{BaseURL: s.URL, Now: func() time.Time { return time.Now().Add(30 * time.Hour) }}, s.Client)
	_, err = later.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Unknown)
	pt.Equal(t, "sends", s.Count("POST", bcast), 1)
}
