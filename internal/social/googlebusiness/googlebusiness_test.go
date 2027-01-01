package googlebusiness

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	pt "github.com/kittithon-p/dream-social/internal/social/providertest"
)

const (
	token  = "GB-ACCESS-TOKEN-123"
	secret = "GB-CLIENT-SECRET-1"
	loc    = "accounts/1/locations/2"
	posts  = "/v4/" + loc + "/localPosts"
	name   = loc + "/localPosts/9"
)

func newProvider(s *pt.Server) *Provider {
	return New(Config{ClientID: "cid", ClientSecret: secret, BaseURL: s.URL, PollInterval: time.Millisecond, PollTimeout: time.Second}, s.Client)
}

func setup(t *testing.T) (*pt.Server, *Provider) {
	s := pt.New(t)
	return s, newProvider(s)
}

func post(state string) map[string]any {
	return map[string]any{"name": name, "state": state, "searchUrl": "https://search.example/p9", "summary": "โปรโมชัน",
		"createTime": time.Now().UTC().Format(time.RFC3339Nano)}
}

func req(cp *pt.Checkpoints, media ...social.Media) social.PublishRequest {
	r := social.PublishRequest{Account: social.Account{ExternalAccountID: loc}, Format: social.FormatFeed, Caption: "โปรโมชัน", Media: media}
	if cp != nil {
		r.Checkpoint = cp.Func()
	}
	return r
}

func cred() social.Credential { return social.Credential{AccessToken: token} }

func TestImagePostPollsUntilLive(t *testing.T) {
	s, p := setup(t)
	s.On("POST", posts, pt.Reply(200, post("PROCESSING")))
	s.On("GET", "/v4/"+name, pt.Seq(pt.Reply(200, post("PROCESSING")), pt.Reply(200, post("LIVE"))))
	cp := &pt.Checkpoints{}
	r := req(cp, pt.Image("https://cdn.example/a.jpg"))
	r.LinkURL = "https://green4living.example"
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "id", res.ExternalID, name)
	pt.Equal(t, "url", res.URL, "https://search.example/p9")
	body := s.Last("POST", posts).JSON(t)
	pt.Equal(t, "topic", body["topicType"].(string), "STANDARD")
	if lang, ok := body["languageCode"]; ok {
		t.Errorf("no language was chosen, but the post says %v", lang)
	}
	pt.Equal(t, "cta", body["callToAction"].(map[string]any)["actionType"].(string), "LEARN_MORE")
	pt.Equal(t, "image", body["media"].([]any)[0].(map[string]any)["sourceUrl"].(string), "https://cdn.example/a.jpg")
}

func TestRejectedAndUnsupported(t *testing.T) {
	s, p := setup(t)
	s.On("GET", "/v4/"+name, pt.Reply(200, post("REJECTED")))
	r := req(nil)
	r.PriorState = map[string]any{"post_name": name}
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Permanent)
	pt.Equal(t, "nothing created", s.Count("POST", posts), 0)

	_, err = p.Publish(context.Background(), cred(), req(nil, pt.Video("u", nil)))
	pt.NotSupported(t, err)
	_, err = p.Publish(context.Background(), cred(), req(nil, pt.Image("u"), pt.Image("v")))
	pt.NotSupported(t, err)
}

func TestLostCreateIsLookedUp(t *testing.T) {
	s, p := setup(t)
	s.On("POST", posts, pt.Reply(503, map[string]any{}))
	cp := &pt.Checkpoints{}
	r := req(cp)
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Unknown)
	r.PriorState = cp.Last()

	s.On("GET", posts, pt.Reply(200, map[string]any{}))
	res, err := p.Reconcile(context.Background(), cred(), r)
	if err != nil || res.Found || !res.Listed {
		t.Fatalf("missing: %+v %v", res, err)
	}
	s.On("GET", posts, pt.Reply(200, map[string]any{"localPosts": []any{post("LIVE")}}))
	res, err = p.Reconcile(context.Background(), cred(), r)
	if err != nil || !res.Found || res.ExternalID != name {
		t.Fatalf("found: %+v %v", res, err)
	}
	s.On("GET", "/v4/"+name, pt.Reply(200, post("LIVE")))
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "one create", s.Count("POST", posts), 1)
}

// The post exists as soon as Google answers. Failing to save its name must not end the attempt: the next one looks in
// the list once, at once, and creates the post again when it is not listed yet.
func TestAFailedSaveOfThePostNameDoesNotCreateThePostAgain(t *testing.T) {
	s, p := setup(t)
	s.On("POST", posts, pt.Reply(200, post("LIVE")))
	s.On("GET", "/v4/"+name, pt.Reply(200, post("LIVE")))
	s.On("GET", posts, pt.Reply(200, map[string]any{}))
	cp := &pt.Checkpoints{}
	save, failed := cp.Func(), false
	r := req(nil)
	r.Checkpoint = func(ctx context.Context, st map[string]any) error {
		if _, ok := st["post_name"]; ok && !failed {
			failed = true
			return errors.New("database is away")
		}
		return save(ctx, st)
	}
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		r.PriorState = cp.Last()
		if _, err := p.Publish(context.Background(), cred(), r); err != nil {
			t.Fatal(err)
		}
	}
	pt.Equal(t, "one create", s.Count("POST", posts), 1)
	pt.Equal(t, "the name is saved by a later write", cp.Last()["post_name"], any(name))
}

// A post found in the list after a lost answer is judged by its state, as one found by its name is.
func TestAListedPostIsPublishedOnlyWhenItIsOnline(t *testing.T) {
	for state, want := range map[string]string{"LIVE": "found", "SCHEDULED": "found", "REJECTED": "not published",
		"PROCESSING": "processing_timeout", "": "processing_timeout"} {
		t.Run(state, func(t *testing.T) {
			s, p := setup(t)
			s.On("GET", posts, pt.Reply(200, map[string]any{"localPosts": []any{post(state)}}))
			r := req(nil)
			r.PriorState = map[string]any{"create_sent_at": time.Now().UTC().Format(time.RFC3339Nano)}
			res, err := p.Reconcile(context.Background(), cred(), r)
			got := "not published"
			switch {
			case err != nil:
				got = social.AsError(err).Code
			case res.Found:
				got = "found"
			case !res.Definitive:
				got = "inconclusive"
			}
			pt.Equal(t, "answer", got, want)
		})
	}
}

func TestErrorMapping(t *testing.T) {
	// On a read step; TestLostCreateIsLookedUp covers a 5xx on create.
	pt.ErrorMapping(t, "GET", "/v4/"+name, nil, func(s *pt.Server) error {
		r := req(nil)
		r.PriorState = map[string]any{"post_name": name}
		_, err := newProvider(s).Publish(context.Background(), cred(), r)
		return err
	}, token, secret)
}

func TestExchangeListsLocationsRefreshAndDelete(t *testing.T) {
	s, p := setup(t)
	if u := p.AuthorizeURL("st", "v", "https://app.example/cb"); !strings.Contains(u, "business.manage") {
		t.Fatal(u)
	}
	s.On("POST", "/token", pt.Reply(200, map[string]any{"access_token": "a1", "refresh_token": "r1", "expires_in": 3600}))
	s.On("GET", "/v1/accounts", pt.Reply(200, map[string]any{"accounts": []any{map[string]any{"name": "accounts/1"}}}))
	s.On("GET", "/v1/accounts/1/locations", pt.Reply(200, map[string]any{"locations": []any{map[string]any{"name": "locations/2", "title": "SunnyBooks"}}}))
	s.On("DELETE", "/v4/"+name, pt.Reply(http.StatusOK, map[string]any{}))
	c, accts, err := p.Exchange(context.Background(), "code", "v", "https://app.example/cb")
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "location", accts[0].ExternalAccountID, loc)
	if _, err := p.ValidateAccount(context.Background(), c, social.Account{ExternalAccountID: loc}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Refresh(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	if err := p.Delete(context.Background(), c, social.Account{}, name); err != nil {
		t.Fatal(err)
	}
}

// A profile with more posts than are read: the lost post may be among those not seen, so only a person who chose to
// send again gets a second create.
func TestPublishDoesNotRepeatWhenTheLookupIsIncomplete(t *testing.T) {
	s, p := setup(t)
	s.On("GET", posts, pt.Reply(200, map[string]any{"nextPageToken": "more"}))
	s.On("POST", posts, pt.Reply(200, post("LIVE")))
	s.On("GET", "/v4/"+name, pt.Reply(200, post("LIVE")))
	sent := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	r := req(nil)
	r.PriorState = map[string]any{"create_sent_at": sent}
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Equal(t, "creates", s.Count("POST", posts), 0)
	pt.Equal(t, "code", pt.KindError(t, err, social.Unknown).Code, social.CodeResendNeedsConfirmation)

	r.PriorState = map[string]any{"create_sent_at": sent, "resend_for": sent}
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "creates after a person chose to send", s.Count("POST", posts), 1)
}

// A 429 proves that nothing was sent, so the permission a person gave to send again is still unused.
func TestPermissionToResendSurvivesARateLimit(t *testing.T) {
	s, p := setup(t)
	s.On("GET", posts, pt.Reply(200, map[string]any{"nextPageToken": "more"}))
	s.On("GET", "/v4/"+name, pt.Reply(200, post("LIVE")))
	s.On("POST", posts, pt.Seq(pt.Reply(429, map[string]any{}), pt.Reply(200, post("LIVE"))))
	sent := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	cp := &pt.Checkpoints{}
	r := req(nil)
	r.Checkpoint = cp.Func()
	r.PriorState = map[string]any{"create_sent_at": sent, "resend_for": sent}
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.RateLimited)
	r.PriorState = cp.Last() // what the engine's next attempt reads
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "creates", s.Count("POST", posts), 2)
}
