package publishing

import (
	"context"
	"errors"
	"testing"

	"github.com/kittithon-p/dream-social/internal/social"
)

// A job that comes due for an archived brand waits; nothing goes out and nothing fails.
func TestAJobOfAnArchivedBrandWaits(t *testing.T) {
	e := newEnv(t, Options{})
	acct := e.account(social.Mock, "validate_only")
	p := e.f.Post(t, e.spec(acct))
	e.publishNow(p)
	e.f.Exec(t, "UPDATE brands SET status = 'archived' WHERE id = $1", e.brand.ID)
	e.process(p.Targets[0].ID)
	got := e.expectTarget(p.Targets[0].ID, StatusPaused)
	if got.StatusReasonCode == nil || *got.StatusReasonCode != msgBrandInactive {
		t.Fatalf("%v", got.StatusReasonCode)
	}
}

// silent takes a post and can never say whether it has it.
type silent struct{ social.Provider }

func (silent) Key() string { return social.Mastodon }
func (silent) Publish(context.Context, social.Credential, social.PublishRequest) (social.PublishResult, error) {
	return social.PublishResult{}, &social.Error{Kind: social.Unknown, Code: "timeout"}
}
func (silent) Reconcile(context.Context, social.Credential, social.PublishRequest) (social.ReconcileResult, error) {
	return social.ReconcileResult{}, &social.Error{Kind: social.Retryable, Code: "http_503"}
}

// A post that may already be online is never shown as paused: the platform is asked, archived brand or not.
func TestAnOpenAnswerOfAnArchivedBrandIsNotShownAsPaused(t *testing.T) {
	for name, c := range map[string]struct {
		provider string
		extra    []social.Provider
		want     string
	}{
		"the platform finds the post": {social.Mock, nil, StatusPublished},
		"the platform cannot say":     {social.Mastodon, []social.Provider{silent{}}, StatusUnknown},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, Options{RealPublishingEnabled: true}, c.extra...)
			mode := "validate_only"
			if c.provider != social.Mock {
				mode = "live"
			}
			acct := e.account(c.provider, mode)
			if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, acct.ID, "oauth2", social.Credential{AccessToken: "t"}); err != nil {
				t.Fatal(err)
			}
			p := e.f.Post(t, e.spec(acct))
			tg := p.Targets[0]
			e.publishNow(p)
			queue := &fakeQueue{}
			if n, err := e.eng.Dispatch(e.ctx, queue); err != nil || n != 1 {
				t.Fatalf("dispatch: %d %v", n, err)
			}
			e.eng.afterProvider = func(*run) error { return errors.New("simulated worker crash") }
			if err := e.eng.ProcessJob(e.ctx, queue.take()[0]); err == nil {
				t.Fatal("expected the simulated crash")
			}
			e.f.Exec(t, "UPDATE brands SET status = 'archived' WHERE id = $1", e.brand.ID)
			e.f.Exec(t, "UPDATE publishing_jobs SET locked_until = now() - interval '1 second' WHERE post_target_id = $1", tg.ID)
			e.f.Exec(t, "UPDATE social_account_locks SET lease_until = now() - interval '1 second' WHERE social_account_id = $1", acct.ID)
			worker := e.restart()
			if _, err := worker.RecoverStale(e.ctx); err != nil {
				t.Fatal(err)
			}
			if _, err := worker.Dispatch(e.ctx, queue); err != nil {
				t.Fatal(err)
			}
			if err := worker.ProcessJob(e.ctx, queue.take()[0]); err != nil {
				t.Fatal(err)
			}
			e.expectTarget(tg.ID, c.want)
		})
	}
}
