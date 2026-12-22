package publishing

import (
	"testing"

	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/store"
)

// The notification of a partly published post keeps a code when the last account to finish succeeded, so a Thai reader
// does not get an English sentence.
func TestPartialPublishNotificationKeepsItsCode(t *testing.T) {
	e := newEnv(t, Options{})
	role, err := e.q.GetSystemRoleByKey(e.ctx, "owner")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.q.AddMember(e.ctx, store.AddMemberParams{WorkspaceID: e.f.WorkspaceID, UserID: e.f.UserID, RoleID: role.ID, AllBrands: true}); err != nil {
		t.Fatal(err)
	}
	e.deps.Notifier = notify.New(e.f.Pool, e.keys, "http://app.test", false)
	e.eng = New(e.deps, e.opt)
	accounts := []store.SocialAccount{e.account("mock", ""), e.account("mock", "")}
	spec := e.spec(accounts...)
	spec.TargetOptions = []string{"", `{"mock":"fail"}`}
	p := e.f.Post(t, spec)
	e.publishNow(p)
	e.process(p.Targets[1].ID) // fails first
	e.process(p.Targets[0].ID) // then the last one succeeds
	e.expectPost(p.Post.ID, StatusPartiallyPublished)
	var code string
	if err := e.f.Pool.QueryRow(e.ctx, `SELECT data -> 'params' ->> 'detail_code' FROM notifications
		WHERE data ->> 'status' = 'PARTIALLY_PUBLISHED' LIMIT 1`).Scan(&code); err != nil {
		t.Fatal(err)
	}
	if code != "post_partially_published" {
		t.Fatalf("detail_code = %q", code)
	}
	if _, ok := locales.Text("th", "statusReasons", code, nil, "UTC"); !ok {
		t.Fatal("no Thai text")
	}
}
