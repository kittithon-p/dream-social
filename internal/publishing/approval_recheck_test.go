package publishing

import (
	"context"
	"testing"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

// revokingProvider withdraws the approval while the publish call is running, then fails in a retryable way.
type revokingProvider struct {
	*stubProvider
	revoke func()
}

func (p revokingProvider) Publish(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.PublishResult, error) {
	p.revoke()
	return p.stubProvider.Publish(ctx, cred, req)
}

func TestWithdrawnApprovalStopsTheRetryOfAnAutomaticBrand(t *testing.T) {
	stub := &stubProvider{key: social.Facebook, publishErr: &social.Error{Kind: social.Retryable, Code: "busy", Message: "stub"}}
	provider := revokingProvider{stubProvider: stub}
	var post struct{ id, target any }
	var e *env
	provider.revoke = func() {
		// What revoking leaves behind for a target that is already PROCESSING.
		e.f.Exec(t, "UPDATE posts SET approved_version_id = NULL, status = 'QUEUED' WHERE id = $1", post.id)
	}
	e = newEnv(t, Options{RealPublishingEnabled: true}, provider)
	e.brand = e.f.Brand(t, "Auto", `{"mode":"automatic"}`)
	acct := e.account(social.Facebook, "live")
	if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, acct.ID, "oauth2", social.Credential{AccessToken: "tok-123456"}); err != nil {
		t.Fatal(err)
	}
	p := e.f.Post(t, e.spec(acct))
	post.id = p.Post.ID
	id := p.Targets[0].ID
	e.publishNow(p)
	e.process(id)
	e.expectJob(id, JobRetryWait)
	e.makeDue(id)
	e.process(id)
	e.expectTarget(id, StatusCancelled)
	if sends, _ := stub.counts(); sends != 1 {
		t.Fatalf("sends = %d", sends)
	}

	// Neither entry point queues an unapproved version, whatever the policy.
	un := e.f.Post(t, e.spec(acct))
	e.f.Exec(t, "UPDATE posts SET approved_version_id = NULL WHERE id = $1", un.Post.ID)
	err := e.tx(func(q *store.Queries) error {
		_, err := e.eng.PublishNow(e.ctx, q, ScheduleInput{WorkspaceID: un.Post.WorkspaceID, BrandID: un.Post.BrandID, PostID: un.Post.ID, ActorType: "user", ActorUserID: &e.f.UserID})
		return err
	})
	if err == nil {
		t.Fatal("unapproved version was queued")
	}
}
