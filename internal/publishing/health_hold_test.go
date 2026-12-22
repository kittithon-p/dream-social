package publishing

import (
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
)

// A refresh the platform refuses is the most common way an account breaks: its next post must wait, not fail.
func TestARefusedTokenRefreshHoldsTheNextPost(t *testing.T) {
	stub := &stubProvider{key: social.Threads, refreshFn: func(social.Credential) (social.Credential, error) {
		return social.Credential{}, &social.Error{Kind: social.AuthExpired, Code: "invalid_grant"}
	}}
	e := newEnv(t, Options{RealPublishingEnabled: true}, refreshingStub{stub})
	acct := e.account(social.Threads, "live")
	exp := time.Now().Add(time.Hour)
	if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, acct.ID, "oauth2",
		social.Credential{AccessToken: "old", RefreshToken: "r", ExpiresAt: &exp}); err != nil {
		t.Fatal(err)
	}
	e.f.Exec(t, "UPDATE social_credentials SET last_refreshed_at = NULL")
	p := e.f.Post(t, e.spec(acct))
	e.publishNow(p)
	if err := e.eng.MaintainTokens(e.ctx); err != nil {
		t.Fatal(err)
	}
	e.process(p.Targets[0].ID)
	got := e.expectTarget(p.Targets[0].ID, StatusPaused)
	if got.StatusReasonCode == nil || *got.StatusReasonCode != "account_unhealthy" {
		t.Fatalf("reason %v", got.StatusReasonCode)
	}
}
