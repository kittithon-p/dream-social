package publishing

import (
	"testing"

	"github.com/kittithon-p/dream-social/internal/events"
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

// A-16: event webhooks announce a change of the post's state (docs/API_POLICY.md and the API reference). A retry passes
// through QUEUED, so its result is announced again; settling an unknown result by hand while the post stays partly
// published is not.
func TestPartialResultIsAnnouncedWhenThePostStateChanges(t *testing.T) {
	e := newEnv(t, Options{})
	e.f.Exec(t, `INSERT INTO webhooks (workspace_id, brand_id, name, url, events, secret_enc, created_by)
		VALUES ($1, $2, 'w', 'https://receiver.invalid/x', '{post.failed}', 'x', $3)`, e.f.WorkspaceID, e.brand.ID, e.f.UserID)
	accounts := []store.SocialAccount{e.account("mock", ""), e.account("mock", "")}
	spec := e.spec(accounts...)
	spec.TargetOptions = []string{"", `{"mock":"fail"}`}
	p := e.f.Post(t, spec)
	e.publishNow(p)
	e.process(p.Targets[0].ID)
	e.process(p.Targets[1].ID)
	e.expectPost(p.Post.ID, StatusPartiallyPublished)
	announced := func() (n int) {
		t.Helper()
		if err := e.f.Pool.QueryRow(e.ctx, "SELECT count(*) FROM outbox_events WHERE topic = $1", events.TopicEvent).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if announced() != 1 {
		t.Fatalf("announcements after the first result = %d", announced())
	}
	if err := e.tx(func(q *store.Queries) error {
		_, _, err := e.eng.RetryFailedTargets(e.ctx, q, e.f.WorkspaceID, p.Post.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	e.expectPost(p.Post.ID, StatusQueued)
	e.process(p.Targets[1].ID)
	e.expectPost(p.Post.ID, StatusPartiallyPublished)
	// The retry passed through QUEUED, so the post's state changed again and is announced again.
	if announced() != 2 {
		t.Fatalf("announcements after a retry = %d", announced())
	}
	// One destination turns out not to be there: the post was partly published and still is.
	e.f.Exec(t, "UPDATE post_targets SET status = 'UNKNOWN' WHERE id = $1", p.Targets[1].ID)
	if err := e.tx(func(q *store.Queries) error {
		return e.eng.ResolveTarget(WithHumanDecision(e.ctx), q, e.f.WorkspaceID, p.Targets[1].ID, false, "")
	}); err != nil {
		t.Fatal(err)
	}
	e.expectTarget(p.Targets[1].ID, StatusFailed)
	e.expectPost(p.Post.ID, StatusPartiallyPublished)
	if announced() != 2 {
		t.Fatalf("announcements after a change that kept the state = %d", announced())
	}
}
