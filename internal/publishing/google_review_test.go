package publishing

import (
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/googlebusiness"
	pt "github.com/kittithon-p/dream-social/internal/social/providertest"
)

// Google may take far longer to review a post than one attempt waits. The post exists and may still go online, so the
// target must not use up its attempts and end as failed.
func TestAPostGoogleStillReviewsIsNotReportedAsFailed(t *testing.T) {
	s := pt.New(t)
	cfg := googlebusiness.Config{ClientID: "cid", ClientSecret: "s", BaseURL: s.URL, PollInterval: time.Millisecond, PollTimeout: 10 * time.Millisecond}
	e := newEnv(t, Options{RealPublishingEnabled: true}, googlebusiness.New(cfg, s.Client))
	a := e.account(social.GoogleBusiness, "live")
	if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, a.ID, "oauth2", social.Credential{AccessToken: "tok-123456"}); err != nil {
		t.Fatal(err)
	}
	create := "/v4/" + a.ExternalAccountID + "/localPosts"
	state := "PROCESSING"
	answer := func() map[string]any { return map[string]any{"name": "post-1", "state": state} }
	s.On("POST", create, pt.Reply(200, answer()))
	s.On("GET", "/v4/post-1", pt.Reply(200, answer()))
	spec := e.spec(a)
	spec.Caption = "open house"
	post := e.f.Post(t, spec)
	id := post.Targets[0].ID
	e.publishNow(post)
	before := time.Now()
	e.process(id)
	// Every look costs part of the platform's quota, so a post that is waited for is not looked at again at once.
	if d := e.job(id).RunAt.Sub(before); d < 5*time.Minute || d > 10*time.Minute+5*time.Second {
		t.Errorf("next look in %s, want 5 to 10 minutes", d)
	}
	for range 10 { // more runs than the job has attempts
		if job := e.job(id); job.Status != JobQueued && job.Status != JobRetryWait {
			break
		}
		e.f.Exec(t, "UPDATE publishing_jobs SET run_at = now() - interval '1 second' WHERE post_target_id = $1", id)
		e.process(id)
	}
	e.expectTarget(id, StatusUnknown)
	if job := e.job(id); job.Status != JobRetryWait {
		t.Fatalf("job status %s: nothing looks at the post again", job.Status)
	}
	// Google approves it later, and the next look finds it.
	state = "LIVE"
	s.On("GET", "/v4/post-1", pt.Reply(200, answer()))
	e.f.Exec(t, "UPDATE publishing_jobs SET run_at = now() - interval '1 second' WHERE post_target_id = $1", id)
	e.process(id)
	e.expectTarget(id, StatusPublished)
	if n := s.Count("POST", create); n != 1 {
		t.Errorf("create requests: %d, want 1", n)
	}
}
