package publishing

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/publishing/pubtest"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Once no automatic attempt follows, no text may announce one.
func TestFinalStateNeverPromisesAnotherAttempt(t *testing.T) {
	e := newEnv(t, Options{MaxAttempts: 2})
	acct := e.account("mock", "")
	p := e.f.Post(t, pubtest.PostSpec{Brand: e.brand, Accounts: []store.SocialAccount{acct}, TargetOptions: []string{`{"mock":"lost"}`}})
	tg := p.Targets[0]
	e.publishNow(p)
	e.process(tg.ID)
	e.expectTarget(tg.ID, StatusQueued)
	e.makeDue(tg.ID)
	e.process(tg.ID)
	got := e.expectTarget(tg.ID, StatusFailed)
	job := e.expectJob(tg.ID, JobDead)
	if deref(got.StatusReasonCode) != "attempts_exhausted" {
		t.Fatal(deref(got.StatusReasonCode))
	}
	for _, text := range []string{deref(got.StatusReason), deref(got.LastErrorMessage), deref(job.LastErrorMessage)} {
		if !strings.Contains(text, "A person can send it again") || strings.Contains(text, "will be sent") {
			t.Fatalf("text %q", text)
		}
	}
}

// A token that cannot be renewed does not keep a post queued for ever.
func TestTokenRefreshStopsAfterMaxAttempts(t *testing.T) {
	stub := &stubProvider{key: social.Threads, refreshFn: func(social.Credential) (social.Credential, error) {
		return social.Credential{}, &social.Error{Kind: social.Retryable, Code: "unavailable", Message: "token service down", Err: errors.New("down")}
	}}
	e := newEnv(t, Options{RealPublishingEnabled: true, MaxAttempts: 2}, refreshingStub{stub})
	acct := e.account(social.Threads, "live")
	exp := time.Now().Add(-time.Hour)
	if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, acct.ID, "oauth2",
		social.Credential{AccessToken: "old-123456", RefreshToken: "ref-123456", ExpiresAt: &exp}); err != nil {
		t.Fatal(err)
	}
	p := e.f.Post(t, e.spec(acct))
	tg := p.Targets[0]
	e.publishNow(p)
	e.process(tg.ID)
	e.expectTarget(tg.ID, StatusQueued)
	e.makeDue(tg.ID)
	e.process(tg.ID)
	if got := e.expectTarget(tg.ID, StatusFailed); deref(got.StatusReasonCode) != "retries_exhausted" {
		t.Fatal(deref(got.StatusReason))
	}
	e.expectJob(tg.ID, JobDead)
}
