package publishing

import (
	"strings"
	"testing"

	"github.com/kittithon-p/dream-social/internal/social"
)

// An adapter code that happens to be a status reason name too must not swallow the platform's own explanation.
func TestPlatformFailureKeepsItsReason(t *testing.T) {
	stub := &stubProvider{key: social.TikTok, publishErr: &social.Error{Kind: social.Permanent, Code: "publish_failed", Message: "TikTok failed to publish: duration_check_failed"}}
	e := newEnv(t, Options{RealPublishingEnabled: true}, stub)
	acct := e.account(social.TikTok, "live")
	if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, acct.ID, "oauth2", social.Credential{AccessToken: "tok-123456"}); err != nil {
		t.Fatal(err)
	}
	p := e.f.Post(t, e.spec(acct))
	e.publishNow(p)
	e.process(p.Targets[0].ID)
	got := e.expectTarget(p.Targets[0].ID, StatusFailed)
	if !strings.Contains(deref(got.StatusReason), "duration_check_failed") || !strings.Contains(string(got.StatusReasonParams), "duration_check_failed") {
		t.Fatalf("reason = %q params = %s", deref(got.StatusReason), got.StatusReasonParams)
	}
}
