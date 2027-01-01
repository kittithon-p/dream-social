package publishing

import (
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/facebook"
	"github.com/kittithon-p/dream-social/internal/social/linkedin"
	pt "github.com/kittithon-p/dream-social/internal/social/providertest"
	"github.com/kittithon-p/dream-social/internal/social/x"
)

func TestAPostTheCheckFindsSaysThatItsFirstCommentIsMissing(t *testing.T) {
	s := pt.New(t)
	cfg := x.Config{ClientID: "app1", ClientSecret: "s", BaseURL: s.URL, PollInterval: time.Millisecond, PollTimeout: 50 * time.Millisecond}
	e := newEnv(t, Options{RealPublishingEnabled: true}, linkedin.New(cfg, s.Client))
	a := e.account(social.LinkedIn, "live")
	if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, a.ID, "oauth2", social.Credential{AccessToken: "tok-123456"}); err != nil {
		t.Fatal(err)
	}
	s.On("POST", "/rest/posts", pt.Reply(503, map[string]any{}))
	s.On("GET", "/rest/posts", pt.Reply(200, map[string]any{"elements": []any{map[string]any{"id": "urn:li:share:1", "commentary": "open house", "createdAt": time.Now().UnixMilli()}}}))
	spec := e.spec(a)
	spec.Caption, spec.FirstComment = "open house", "the link"
	post := e.f.Post(t, spec)
	id := post.Targets[0].ID
	e.publishNow(post)
	e.process(id)
	got := e.expectTarget(id, StatusPublished)
	// The check sends nothing, so the comment is not there, and the person has to learn that.
	if code := deref(got.LastErrorCode); code != CodeFirstCommentFailed {
		t.Errorf("last error code = %q, want %q", code, CodeFirstCommentFailed)
	}
}

// The platform takes the post and answers 503. The check in the same run has to see what the attempt had already saved:
// with the state from before it, an adapter says that nothing was ever sent and the post goes out a second time.
func TestALostAnswerIsNotSentAgainByTheSameRun(t *testing.T) {
	for _, tc := range []struct {
		name, provider string
		listed         bool // the platform's list already shows the post
		want           string
	}{
		{"facebook, post listed", social.Facebook, true, StatusPublished},
		{"facebook, post not listed yet", social.Facebook, false, StatusUnknown},
		{"x, post not listed yet", social.X, false, StatusUnknown},
		{"linkedin, post not listed yet", social.LinkedIn, false, StatusUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := pt.New(t)
			cfg := x.Config{ClientID: "app1", ClientSecret: "s", BaseURL: s.URL, PollInterval: time.Millisecond, PollTimeout: 50 * time.Millisecond}
			adapters := map[string]social.Provider{social.Facebook: facebook.New(cfg, s.Client), social.X: x.New(cfg, s.Client), social.LinkedIn: linkedin.New(cfg, s.Client)}
			e := newEnv(t, Options{RealPublishingEnabled: true}, adapters[tc.provider])
			a := e.account(tc.provider, "live")
			if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, a.ID, "oauth2", social.Credential{AccessToken: "tok-123456"}); err != nil {
				t.Fatal(err)
			}
			ext := a.ExternalAccountID
			create := map[string]string{social.Facebook: "/v27.0/" + ext + "/feed", social.X: "/2/tweets", social.LinkedIn: "/rest/posts"}[tc.provider]
			list := create
			if tc.provider == social.X {
				list = "/2/users/" + ext + "/tweets"
			}
			items := []any{}
			if tc.listed {
				items = append(items, map[string]any{"id": "p1", "message": "open house", "created_time": time.Now().UTC().Format("2006-01-02T15:04:05-0700")})
			}
			s.On("POST", create, pt.Reply(503, map[string]any{}))
			s.On("GET", list, pt.Reply(200, map[string]any{"data": items, "elements": items}))
			spec := e.spec(a)
			spec.Caption = "open house"
			post := e.f.Post(t, spec)
			id := post.Targets[0].ID
			e.publishNow(post)
			e.process(id)
			if e.job(id).Status == JobQueued {
				e.process(id) // what the dispatcher does next, seconds later
			}
			e.expectTarget(id, tc.want)
			if n := s.Count("POST", create); n != 1 {
				t.Errorf("create requests: %d, want 1", n)
			}
		})
	}
}

// Reading posts on X is paid for. A lookup that fails is not tried again seconds later.
func TestAFailedLookupOnXWaitsBeforeTheNextOne(t *testing.T) {
	s := pt.New(t)
	cfg := x.Config{ClientID: "app1", ClientSecret: "s", BaseURL: s.URL, PollInterval: time.Millisecond, PollTimeout: 50 * time.Millisecond}
	e := newEnv(t, Options{RealPublishingEnabled: true}, x.New(cfg, s.Client))
	a := e.account(social.X, "live")
	if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, a.ID, "oauth2", social.Credential{AccessToken: "tok-123456"}); err != nil {
		t.Fatal(err)
	}
	s.On("POST", "/2/tweets", pt.Reply(503, map[string]any{}))
	s.On("GET", "/2/users/"+a.ExternalAccountID+"/tweets", pt.Reply(503, map[string]any{}))
	spec := e.spec(a)
	spec.Caption = "open house"
	post := e.f.Post(t, spec)
	id := post.Targets[0].ID
	e.publishNow(post)
	before := time.Now()
	e.process(id)
	e.expectTarget(id, StatusUnknown)
	if d := e.job(id).RunAt.Sub(before); d < 5*time.Minute || d > 10*time.Minute+5*time.Second {
		t.Errorf("next lookup in %s, want 5 to 10 minutes", d)
	}
}
