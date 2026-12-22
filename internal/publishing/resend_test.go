package publishing

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
	"github.com/kittithon-p/dream-social/internal/store"
)

// lostProvider behaves like an adapter without a way to look up a lost request: it never repeats it on its own.
type lostProvider struct {
	mu         sync.Mutex
	sends      int
	lose       bool // the answer of the next send is lost
	absentOnce bool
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
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.absentOnce {
		p.absentOnce = false
		return adapterkit.NotFound(), nil
	}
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
	stub := &lostProvider{lose: true, absentOnce: true}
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

	// The answer is lost, the check says the post is absent, and the automatic resend is refused by the adapter.
	e.publishNow(post)
	run()
	expect(1, StatusUnknown)
	code := func() {
		t.Helper()
		if got := deref(e.target(id).LastErrorCode); got != social.CodeResendNeedsConfirmation {
			t.Fatalf("code = %q", got)
		}
	}
	code()
	retry(e.ctx) // no person behind it: only checked
	run()
	expect(1, StatusUnknown)
	code()
	if err := e.tx(func(q *store.Queries) error {
		sent, checking, err := e.eng.RetryFailedTargets(WithHumanDecision(e.ctx), q, e.f.WorkspaceID, post.Post.ID)
		if sent != 0 || checking != 1 {
			t.Errorf("bulk = %d sent, %d checking", sent, checking)
		}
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

	resolveNotPublished := func(ctx context.Context) {
		t.Helper()
		if err := e.tx(func(q *store.Queries) error { return e.eng.ResolveTarget(ctx, q, e.f.WorkspaceID, id, false, "") }); err != nil {
			t.Fatal(err)
		}
	}
	stub.lose = false
	// A script's "not published" is no proof: refused.
	err := e.tx(func(q *store.Queries) error { return e.eng.ResolveTarget(e.ctx, q, e.f.WorkspaceID, id, false, "") })
	var refused *httpx.Error
	if !errors.As(err, &refused) || refused.Status != 403 {
		t.Fatalf("resolve without a person: %v", err)
	}
	expect(2, StatusUnknown)
	resolveNotPublished(WithHumanDecision(e.ctx))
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

func TestALateListMissIsNotProofOfAbsence(t *testing.T) {
	stub := &stubProvider{key: social.Facebook, publishErr: &social.Error{Kind: social.Unknown, Code: "timeout", Message: "no response"},
		reconcile: social.ReconcileResult{Definitive: true, Listed: true}}
	e := newEnv(t, Options{RealPublishingEnabled: true}, stub)
	acct := e.account(social.Facebook, "live")
	if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, acct.ID, "oauth2", social.Credential{AccessToken: "tok-123456"}); err != nil {
		t.Fatal(err)
	}
	post := e.f.Post(t, e.spec(acct))
	id := post.Targets[0].ID
	e.publishNow(post)
	e.process(id) // lost, not listed yet
	e.f.Exec(t, "UPDATE publishing_attempts SET started_at = now() - interval '3 hours'")
	e.makeDue(id)
	e.process(id)
	e.expectTarget(id, StatusUnknown)
	e.expectJob(id, JobFailed)
	if sends, _ := stub.counts(); sends != 1 {
		t.Fatalf("sends = %d", sends)
	}
}

func TestAFailedCheckDoesNotTurnAnOpenAttemptIntoFailed(t *testing.T) {
	stub := &stubProvider{key: social.Threads, publishErr: &social.Error{Kind: social.Unknown, Code: "timeout", Message: "no response"}}
	stub.refreshFn = func(social.Credential) (social.Credential, error) {
		return social.Credential{}, &social.Error{Kind: social.AuthExpired, Code: "revoked", Message: "stub"}
	}
	e := newEnv(t, Options{RealPublishingEnabled: true}, refreshingStub{stub})
	acct := e.account(social.Threads, "live")
	creds := KeyringCredentials{Keys: e.keys}
	save := func(exp time.Time) {
		if err := creds.SaveCredential(e.ctx, e.q, e.f.WorkspaceID, acct.ID, "oauth2", social.Credential{AccessToken: "tok-123456", RefreshToken: "ref-123456", ExpiresAt: &exp}); err != nil {
			t.Fatal(err)
		}
	}
	save(time.Now().Add(240 * time.Hour))
	post := e.f.Post(t, e.spec(acct))
	id := post.Targets[0].ID
	e.publishNow(post)
	e.process(id) // lost; the check in the same run cannot tell
	e.expectTarget(id, StatusUnknown)
	save(time.Now().Add(-time.Hour)) // the token has expired and cannot be refreshed
	for range 2 {
		if err := e.tx(func(q *store.Queries) error {
			_, checking, err := e.eng.RetryFailedTargets(e.ctx, q, e.f.WorkspaceID, post.Post.ID)
			if checking != 1 {
				t.Errorf("checking = %d", checking)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		e.process(id)
		e.expectTarget(id, StatusUnknown)
	}
	if sends, _ := stub.counts(); sends != 1 {
		t.Fatalf("sends = %d", sends)
	}
}
