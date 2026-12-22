package publishing

import (
	"net/http"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	pt "github.com/kittithon-p/dream-social/internal/social/providertest"
	"github.com/kittithon-p/dream-social/internal/social/x"
)

func TestXCallsAreRecordedWithTheirPrice(t *testing.T) {
	stub := pt.New(t)
	stub.On("POST", "/2/tweets", pt.Reply(http.StatusCreated, map[string]any{"data": map[string]any{"id": "1"}}))
	adapter := x.New(x.Config{BaseURL: stub.URL, PollInterval: time.Millisecond}, stub.Client)
	e := newEnv(t, Options{RealPublishingEnabled: true}, adapter)
	acct := e.account(social.X, "live")
	if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, acct.ID, "oauth2", social.Credential{AccessToken: "tok-123456"}); err != nil {
		t.Fatal(err)
	}
	spec := e.spec(acct)
	spec.Caption = "read https://example.com/article"
	p := e.f.Post(t, spec)
	e.publishNow(p)
	e.process(p.Targets[0].ID)
	e.expectTarget(p.Targets[0].ID, StatusPublished)
	var op string
	var cost int64
	var status int
	var attempt bool
	if err := e.f.Pool.QueryRow(e.ctx, "SELECT operation, cost_usd_micros, http_status, publishing_attempt_id IS NOT NULL FROM api_usage WHERE social_account_id = $1", acct.ID).
		Scan(&op, &cost, &status, &attempt); err != nil {
		t.Fatal(err)
	}
	if op != "post_create_with_url" || cost != 200_000 || status != 201 || !attempt {
		t.Fatalf("usage = %s %d %d %v", op, cost, status, attempt)
	}
}
