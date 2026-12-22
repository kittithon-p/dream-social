package publishing

import (
	"context"
	"sync"
	"testing"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
	"github.com/kittithon-p/dream-social/internal/store"
)

// lostProvider behaves like an adapter without a way to look up a lost request: it never repeats it on its own.
type lostProvider struct {
	mu    sync.Mutex
	sends int
	lose  bool // the answer of the next send is lost
}

func (p *lostProvider) Key() string { return social.Facebook }

func (p *lostProvider) Publish(ctx context.Context, _ social.Credential, req social.PublishRequest) (social.PublishResult, error) {
	st := adapterkit.NewState(req)
	if st.ResendRequested() {
		if err := st.ForgetCreate(ctx); err != nil {
			return social.PublishResult{}, err
		}
	} else if _, sent := st.CreateSent(); sent {
		return social.PublishResult{}, adapterkit.Unknown(social.CodeResendNeedsConfirmation, "stub: not repeating")
	}
	if err := st.Creating(ctx, adapterkit.Config{}.Clock()); err != nil {
		return social.PublishResult{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sends++
	if p.lose {
		return social.PublishResult{}, adapterkit.Unknown("timeout", "stub: answer lost")
	}
	return social.PublishResult{ExternalID: "ok", URL: "https://stub.invalid/ok"}, nil
}

func (p *lostProvider) Reconcile(context.Context, social.Credential, social.PublishRequest) (social.ReconcileResult, error) {
	return adapterkit.Inconclusive(), nil
}

func (p *lostProvider) ValidateAccount(context.Context, social.Credential, social.Account) (social.AccountInfo, error) {
	return social.AccountInfo{}, nil
}

func (p *lostProvider) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.sends
}

func TestHumanRetryRepeatsALostRequestExactlyOnce(t *testing.T) {
	stub := &lostProvider{lose: true}
	e := newEnv(t, Options{RealPublishingEnabled: true}, stub)
	acct := e.account(social.Facebook, "live")
	if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, acct.ID, "oauth2", social.Credential{AccessToken: "tok-123456"}); err != nil {
		t.Fatal(err)
	}
	post := e.f.Post(t, e.spec(acct))
	id := post.Targets[0].ID

	// run processes the target until it needs no further automatic work.
	run := func() {
		e.process(id)
		for e.job(id).Status == JobReconciling || e.job(id).Status == JobRetryWait || e.job(id).Status == JobQueued {
			e.makeDue(id)
			e.process(id)
		}
	}
	retry := func(ctx context.Context) {
		t.Helper()
		if err := e.tx(func(q *store.Queries) error { return e.eng.RetryTarget(ctx, q, e.f.WorkspaceID, id) }); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(sends int, status string) {
		t.Helper()
		e.expectTarget(id, status)
		if stub.count() != sends {
			t.Fatalf("sends = %d, want %d", stub.count(), sends)
		}
	}

	e.publishNow(post)
	run()
	expect(1, StatusUnknown)

	retry(e.ctx) // no person behind it (MCP, AI agent)
	run()
	expect(1, StatusUnknown)
	if code := deref(e.target(id).LastErrorCode); code != social.CodeResendNeedsConfirmation {
		t.Fatalf("code = %q", code)
	}

	if err := e.tx(func(q *store.Queries) error {
		_, err := e.eng.RetryFailedTargets(WithHumanDecision(e.ctx), q, e.f.WorkspaceID, post.Post.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	run()
	expect(1, StatusUnknown) // a bulk click authorises nothing

	retry(WithHumanDecision(e.ctx))
	run()
	expect(2, StatusUnknown) // one new send; lost again, and automatic work does not repeat it
	retry(e.ctx)
	run()
	expect(2, StatusUnknown)

	// "Not published", then sending again.
	if err := e.tx(func(q *store.Queries) error {
		return e.eng.ResolveTarget(WithHumanDecision(e.ctx), q, e.f.WorkspaceID, id, false, "")
	}); err != nil {
		t.Fatal(err)
	}
	stub.lose = false
	retry(e.ctx)
	run()
	expect(3, StatusPublished)
}

// checkpointProbe closes its own attempt, like a person resolving it, then tries to save before sending.
type checkpointProbe struct {
	lostProvider
	close func()
	saved error
}

func (p *checkpointProbe) Publish(ctx context.Context, _ social.Credential, req social.PublishRequest) (social.PublishResult, error) {
	p.close()
	if p.saved = adapterkit.NewState(req).Creating(ctx, adapterkit.Config{}.Clock()); p.saved != nil {
		return social.PublishResult{}, p.saved
	}
	p.sends++
	return social.PublishResult{ExternalID: "sent"}, nil
}

func TestStaleWorkerCannotSaveSoNeverSends(t *testing.T) {
	probe := &checkpointProbe{}
	e := newEnv(t, Options{RealPublishingEnabled: true}, probe)
	acct := e.account(social.Facebook, "live")
	if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, acct.ID, "oauth2", social.Credential{AccessToken: "tok-123456"}); err != nil {
		t.Fatal(err)
	}
	post := e.f.Post(t, e.spec(acct))
	probe.close = func() {
		e.f.Exec(t, "UPDATE publishing_attempts SET outcome = 'abandoned' WHERE outcome = 'in_flight'")
	}
	e.publishNow(post)
	e.process(post.Targets[0].ID)
	if probe.saved == nil || probe.sends != 0 {
		t.Fatalf("saved = %v, sends = %d", probe.saved, probe.sends)
	}
}
