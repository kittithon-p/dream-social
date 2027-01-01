package posts_test

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

// strict asks for two reviewers who are not the author: the strictest policy a brand can have.
var strict = map[string]any{"mode": "manual", "levels": 2, "require_different_approver": true}

type approvalsResp struct {
	Requests []approval.RequestDTO `json:"requests"`
	History  []approval.HistoryDTO `json:"history"`
}

func (pe *postEnv) approvals(c *apitest.Client, ws, post uuid.UUID) approvalsResp {
	pe.T.Helper()
	return apitest.Data[approvalsResp](c.Do("GET", postPath(ws, post, "/approvals"), nil).Expect(200))
}

// member is a client of a new member of the workspace.
func (pe *postEnv) member(o apitest.Owner, role string, brands ...uuid.UUID) (*apitest.Client, uuid.UUID) {
	pe.T.Helper()
	id := pe.User(role+"-"+uuid.NewString()[:8]+"@example.com", role)
	pe.Member(o.WS, id, role, brands)
	return pe.As(id), id
}

func (pe *postEnv) scan(query string, args ...any) (n int) {
	pe.T.Helper()
	if err := pe.Pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		pe.T.Fatal(err)
	}
	return n
}

// A release is the decision of a person, also where the brand would have approved the text by itself.
func TestAReleaseIsNotAnAutomaticApproval(t *testing.T) {
	pe := newPostEnv(t)
	for i, mode := range []string{"automatic", "risk_based"} {
		o := pe.NewOwner("owner-"+strconv.Itoa(i)+"@example.com", map[string]any{"mode": mode})
		acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
		cr := pe.create(o.C, o.WS, map[string]any{"brand_id": o.BrandA, "caption": "Open house", "targets": []map[string]any{{"social_account_id": acct}}})
		o.C.Do("POST", postPath(o.WS, cr.Post.ID, "/publish-now"), map[string]any{"version_id": cr.Version.ID}).Expect(200)
		if a := pe.approvals(o.C, o.WS, cr.Post.ID); len(a.History) != 1 || a.History[0].Action != "released" {
			t.Fatalf("%s: history = %+v", mode, a.History)
		}
		if n := pe.scan("SELECT count(*) FROM approval_requests WHERE post_id = $1 AND (policy_snapshot->>'auto_approved')::boolean", cr.Post.ID); n != 0 {
			t.Fatalf("%s: the record says that the brand approved it", mode)
		}
	}
}

// Two versions can hold the same content and still send another link, because the campaign changed in between.
func TestADecisionCountsForTheVersionThatWasRead(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", strict)
	acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
	campaign := apitest.Data[posts.CampaignDTO](o.C.Do("POST", apitest.WS(o.WS, "/campaigns"), map[string]any{"brand_id": o.BrandA, "name": "Spring", "utm_campaign": "spring27"}).Expect(201))
	editor, _ := pe.member(o, apitest.RoleEditor)
	reviewer, _ := pe.member(o, apitest.RoleReviewer)
	read := pe.create(editor, o.WS, map[string]any{"brand_id": o.BrandA, "campaign_id": campaign.ID, "caption": "Read more", "link_url": "https://example.com/news",
		"targets": []map[string]any{{"social_account_id": acct}}})
	p := postPath(o.WS, read.Post.ID, "")
	editor.Do("POST", p+"/submit", map[string]any{"version_id": read.Version.ID}).Expect(200)
	o.C.Do("PATCH", apitest.WS(o.WS, "/campaigns/"+campaign.ID.String()), map[string]any{"utm_campaign": "autumn27"}).Expect(200)
	editor.Do("PATCH", p, map[string]any{"caption": "Read much more"}).Expect(200)
	now := apitest.Data[createResp](editor.Do("PATCH", p, map[string]any{"caption": "Read more"}).Expect(200))
	if now.Version.ContentHash != read.Version.ContentHash || now.Version.CampaignUTM == read.Version.CampaignUTM {
		t.Fatalf("the case needs the same content with another campaign value: %+v", now.Version)
	}
	for _, action := range []string{"/approve", "/reject", "/request-changes"} {
		reviewer.Do("POST", p+action, map[string]any{"comment": "x", "content_hash": read.Version.ContentHash, "version_id": read.Version.ID}).ExpectErr(409, "content_changed")
	}
	reviewer.Do("POST", p+"/request-changes", map[string]any{"comment": "x", "content_hash": now.Version.ContentHash, "version_id": now.Version.ID}).Expect(200)
	editor.Do("POST", p+"/submit", map[string]any{"content_hash": read.Version.ContentHash, "version_id": read.Version.ID}).ExpectErr(409, "version_conflict")
	editor.Do("POST", p+"/submit", map[string]any{"content_hash": now.Version.ContentHash, "version_id": now.Version.ID}).Expect(200)
	for _, seen := range []map[string]any{{"version_id": read.Version.ID}, {"content_hash": strings.Repeat("0", 64)}} {
		seen["comment"] = "about the text I read"
		reviewer.Do("POST", p+"/comments", seen).ExpectErr(409, "content_changed")
	}
	reviewer.Do("POST", p+"/comments", map[string]any{"comment": "x", "content_hash": now.Version.ContentHash, "version_id": now.Version.ID}).Expect(201)
	reviewer.Do("POST", p+"/approve", map[string]any{"version_id": now.Version.ID}).Expect(200)
	o.C.Do("POST", p+"/approve", map[string]any{"version_id": now.Version.ID}).Expect(200)
	for _, seen := range []map[string]any{{"version_id": read.Version.ID}, {"content_hash": strings.Repeat("0", 64)}} {
		seen["comment"] = "about the text I read"
		reviewer.Do("POST", p+"/revoke", seen).ExpectErr(409, "content_changed")
	}
	if st, approved := pe.status(read.Post.ID); st != "APPROVED" || approved == nil || *approved != now.Version.ID {
		t.Fatalf("after refused actions: %s, approved %v", st, approved)
	}
	reviewer.Do("POST", p+"/revoke", map[string]any{"comment": "x", "content_hash": now.Version.ContentHash, "version_id": now.Version.ID}).Expect(200)
}

// The end of a post is kept in whole seconds, as its content hash counts it: no change of it goes unnoticed.
func TestTheEndOfAPostHasWholeSeconds(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", strict)
	acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
	end := time.Now().Add(96 * time.Hour).UTC().Truncate(time.Second)
	p := pe.create(o.C, o.WS, map[string]any{"brand_id": o.BrandA, "caption": "Until Friday", "expires_at": end.Add(100 * time.Millisecond).Format(time.RFC3339Nano),
		"targets": []map[string]any{{"social_account_id": acct}}})
	for _, c := range []struct {
		at      time.Time
		version bool
	}{{end.Add(900 * time.Millisecond), false}, {end.Add(1100 * time.Millisecond), true}} {
		got := apitest.Data[createResp](o.C.Do("PATCH", postPath(o.WS, p.Post.ID, ""), map[string]any{"expires_at": c.at.Format(time.RFC3339Nano)}).Expect(200))
		if !got.Post.ExpiresAt.Equal(c.at.Truncate(time.Second)) || (got.Version.ID != p.Version.ID) != c.version {
			t.Fatalf("end %s: kept %v, new version %v", c.at, got.Post.ExpiresAt, got.Version.ID != p.Version.ID)
		}
	}
	// An end from before this rule is not touched by an update that repeats it.
	old := end.Add(750 * time.Millisecond)
	if _, err := pe.Pool.Exec(context.Background(), "UPDATE posts SET expires_at = $1 WHERE id = $2", old, p.Post.ID); err != nil {
		t.Fatal(err)
	}
	got := apitest.Data[createResp](o.C.Do("PATCH", postPath(o.WS, p.Post.ID, ""), map[string]any{"expires_at": old.Format(time.RFC3339Nano)}).Expect(200))
	if !got.Post.ExpiresAt.Equal(old) {
		t.Fatalf("an old end became %v, want %v", got.Post.ExpiresAt, old)
	}
}

// Whoever may publish does so at once, whatever the policy of the brand says, and the record names them.
func TestAPublisherNeedsNoApproval(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", strict)
	acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
	reviewer, _ := pe.member(o, apitest.RoleReviewer, o.BrandA)
	manager, managerID := pe.member(o, apitest.RoleManager, o.BrandA)
	body := map[string]any{"brand_id": o.BrandA, "caption": "Open house", "targets": []map[string]any{{"social_account_id": acct}}}
	for name, c := range map[string]*apitest.Client{"owner": o.C, "manager": manager} {
		now, later := pe.create(c, o.WS, body), pe.create(c, o.WS, body)
		if r := apitest.Data[posts.ScheduleResponse](c.Do("POST", postPath(o.WS, now.Post.ID, "/publish-now"), map[string]any{"version_id": now.Version.ID}).Expect(200)); r.PostStatus != "QUEUED" {
			t.Fatalf("%s publish now = %+v", name, r)
		}
		at := time.Now().Add(5 * time.Hour).UTC().Truncate(time.Second)
		if r := apitest.Data[posts.ScheduleResponse](c.Do("POST", postPath(o.WS, later.Post.ID, "/schedule"), map[string]any{"mode": "at", "at": at.Format(time.RFC3339), "version_id": later.Version.ID}).Expect(200)); r.PostStatus != "SCHEDULED" {
			t.Fatalf("%s schedule = %+v", name, r)
		}
		for _, p := range []createResp{now, later} {
			if _, approved := pe.status(p.Post.ID); approved == nil || *approved != p.Version.ID {
				t.Fatalf("%s: released version = %v", name, approved)
			}
			a := pe.approvals(c, o.WS, p.Post.ID)
			if len(a.Requests) != 1 || a.Requests[0].Status != "approved" || a.Requests[0].LevelsRequired != 0 || len(a.History) != 1 || a.History[0].Action != "released" {
				t.Fatalf("%s: record = %+v", name, a)
			}
		}
	}
	if n := pe.scan("SELECT count(*) FROM approval_history WHERE action = 'released' AND actor_type = 'user' AND actor_user_id = $1", managerID); n != 2 {
		t.Fatalf("releases in the name of the manager = %d", n)
	}
	if n := pe.scan("SELECT count(*) FROM audit_logs WHERE action IN ('post.publish_now', 'post.schedule') AND metadata->>'without_approval' = 'true'"); n != 4 {
		t.Fatalf("audit records = %d", n)
	}
	// Nobody is asked to review.
	if l := apitest.Data[[]approval.RequestDTO](reviewer.Do("GET", apitest.WS(o.WS, "/approvals"), nil).Expect(200)); len(l) != 0 {
		t.Fatalf("waiting = %+v", l)
	}
	if n := pe.scan("SELECT count(*) FROM notifications WHERE type = 'approval_requested'"); n != 0 {
		t.Fatalf("reviewers notified %d times", n)
	}
}

func TestWithoutThePublishPermissionTheApprovalStays(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", strict)
	acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
	cr := pe.create(o.C, o.WS, map[string]any{"brand_id": o.BrandA, "caption": "Open house", "targets": []map[string]any{{"social_account_id": acct}}})
	p := postPath(o.WS, cr.Post.ID, "")
	editor, _ := pe.member(o, apitest.RoleEditor)
	editor.Do("POST", p+"/schedule", map[string]any{"mode": "queue", "version_id": cr.Version.ID}).ExpectErr(409, "approval_required")
	editor.Do("POST", p+"/publish-now", map[string]any{"version_id": cr.Version.ID}).ExpectErr(403, "forbidden")
	bulk := apitest.Data[struct {
		Results []posts.BulkResult `json:"results"`
	}](editor.Do("POST", apitest.WS(o.WS, "/posts/bulk/schedule"), map[string]any{"post_ids": []uuid.UUID{cr.Post.ID}, "mode": "queue",
		"versions": map[string]any{cr.Post.ID.String(): cr.Version.ID}}).Expect(200))
	if len(bulk.Results) != 1 || bulk.Results[0].OK || bulk.Results[0].Code != "approval_required" {
		t.Fatalf("bulk = %+v", bulk)
	}
	for _, role := range []string{apitest.RoleReviewer, apitest.RoleViewer, "content_creator"} {
		c, _ := pe.member(o, role)
		c.Do("POST", p+"/schedule", map[string]any{"mode": "queue"}).ExpectErr(403, "forbidden")
		c.Do("POST", p+"/publish-now", nil).ExpectErr(403, "forbidden")
	}
	// The permission counts for the brands of the member only.
	elsewhere, _ := pe.member(o, apitest.RoleManager, o.BrandB)
	elsewhere.Do("POST", p+"/publish-now", map[string]any{"version_id": cr.Version.ID}).ExpectErr(404, "not_found")
	elsewhere.Do("POST", p+"/schedule", map[string]any{"mode": "queue"}).ExpectErr(404, "not_found")
	if st, approved := pe.status(cr.Post.ID); st != "DRAFT" || approved != nil || len(pe.engine.calls) != 0 {
		t.Fatalf("status=%s approved=%v engine=%v", st, approved, pe.engine.calls)
	}
	// Their own way is unchanged: submit, two reviewers, then the schedule. Only the text they have seen is submitted.
	editor.Do("POST", p+"/submit", map[string]any{"content_hash": strings.Repeat("0", 64)}).ExpectErr(409, "version_conflict")
	editor.Do("POST", p+"/submit", map[string]any{"content_hash": cr.Version.ContentHash}).Expect(200)
	editor.Do("POST", p+"/schedule", map[string]any{"mode": "queue"}).ExpectErr(409, "approval_required")
	for range 2 {
		c, _ := pe.member(o, apitest.RoleReviewer)
		c.Do("POST", p+"/approve", nil).Expect(200)
	}
	editor.Do("POST", p+"/schedule", map[string]any{"mode": "queue"}).Expect(200)
}

// A publisher does not wait for the reviewers of somebody else's post either, and the author hears about it.
func TestAPublisherReleasesAWaitingOrRejectedPost(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", strict)
	acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
	editor, editorID := pe.member(o, apitest.RoleEditor)
	reviewer, _ := pe.member(o, apitest.RoleReviewer)
	body := map[string]any{"brand_id": o.BrandA, "caption": "Open house", "targets": []map[string]any{{"social_account_id": acct}}}
	waiting, rejected := pe.create(editor, o.WS, body), pe.create(editor, o.WS, body)
	for _, p := range []createResp{waiting, rejected} {
		editor.Do("POST", postPath(o.WS, p.Post.ID, "/submit"), nil).Expect(200)
	}
	reviewer.Do("POST", postPath(o.WS, rejected.Post.ID, "/reject"), map[string]any{"comment": "no"}).Expect(200)
	o.C.Do("POST", postPath(o.WS, waiting.Post.ID, "/publish-now"), map[string]any{"version_id": waiting.Version.ID}).Expect(200)
	a := pe.approvals(o.C, o.WS, waiting.Post.ID)
	if len(a.Requests) != 1 || a.Requests[0].Status != "approved" || a.Requests[0].LevelsApproved != 0 || a.History[len(a.History)-1].Action != "released" {
		t.Fatalf("waiting = %+v", a)
	}
	if n := pe.scan("SELECT count(*) FROM notifications WHERE type = 'approval_decided' AND user_id = $1 AND link_path = $2", editorID, "/posts/"+waiting.Post.ID.String()); n != 1 {
		t.Fatalf("author notified %d times", n)
	}
	// They read who decided: it went out, nobody approved it.
	if n := pe.scan("SELECT count(*) FROM notifications WHERE type = 'approval_decided' AND data->>'code' = 'approval_decided.released'"); n != 1 {
		t.Fatalf("release notifications = %d", n)
	}
	reviewer.Do("POST", postPath(o.WS, waiting.Post.ID, "/approve"), nil).ExpectErr(409, "no_pending_approval")
	o.C.Do("POST", postPath(o.WS, rejected.Post.ID, "/schedule"), map[string]any{"mode": "queue", "version_id": rejected.Version.ID}).Expect(200)
	if a := pe.approvals(o.C, o.WS, rejected.Post.ID); len(a.Requests) != 2 || a.Requests[0].Status != "approved" || a.Requests[1].Status != "rejected" {
		t.Fatalf("rejected = %+v", a.Requests)
	}
}

// Nobody publishes a text somebody else changed after they looked at it, and content that cannot go out is not released.
func TestOnlyTheVersionSeenAndValidContentIsReleased(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", strict)
	acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
	editor, _ := pe.member(o, apitest.RoleEditor)
	cr := pe.create(o.C, o.WS, map[string]any{"brand_id": o.BrandA, "caption": "Open house", "targets": []map[string]any{{"social_account_id": acct}}})
	p := postPath(o.WS, cr.Post.ID, "")
	up := apitest.Data[updateResp](editor.Do("PATCH", p, map[string]any{"caption": "Something else"}).Expect(200))
	old := map[string]any{"version_id": cr.Version.ID}
	o.C.Do("POST", p+"/publish-now", old).ExpectErr(409, "version_conflict")
	o.C.Do("POST", p+"/schedule", map[string]any{"mode": "queue", "version_id": cr.Version.ID}).ExpectErr(409, "version_conflict")
	// Naming no version is no way around that: it asks for an approval, as it always did.
	o.C.Do("POST", p+"/publish-now", nil).ExpectErr(409, "approval_required")
	o.C.Do("POST", p+"/schedule", map[string]any{"mode": "queue"}).ExpectErr(409, "approval_required")
	type bulk struct {
		Results []posts.BulkResult `json:"results"`
	}
	if b := apitest.Data[bulk](o.C.Do("POST", apitest.WS(o.WS, "/posts/bulk/schedule"), map[string]any{"post_ids": []uuid.UUID{cr.Post.ID}, "mode": "queue"}).Expect(200)); b.Results[0].OK || b.Results[0].Code != "approval_required" {
		t.Fatalf("bulk without versions = %+v", b)
	}
	b := apitest.Data[bulk](o.C.Do("POST", apitest.WS(o.WS, "/posts/bulk/schedule"), map[string]any{"post_ids": []uuid.UUID{cr.Post.ID}, "mode": "queue", "versions": map[string]any{cr.Post.ID.String(): cr.Version.ID}}).Expect(200))
	if b.Results[0].OK || b.Results[0].Code != "version_conflict" {
		t.Fatalf("bulk = %+v", b)
	}
	empty := pe.create(o.C, o.WS, map[string]any{"brand_id": o.BrandA, "caption": "No account chosen"})
	o.C.Do("POST", postPath(o.WS, empty.Post.ID, "/publish-now"), map[string]any{"version_id": empty.Version.ID}).ExpectErr(422, "content_invalid")
	if n := pe.scan("SELECT count(*) FROM approval_requests"); n != 0 || len(pe.engine.calls) != 0 {
		t.Fatalf("requests=%d engine=%v", n, pe.engine.calls)
	}
	b = apitest.Data[bulk](o.C.Do("POST", apitest.WS(o.WS, "/posts/bulk/schedule"), map[string]any{"post_ids": []uuid.UUID{cr.Post.ID}, "mode": "queue", "versions": map[string]any{cr.Post.ID.String(): up.Version.ID}}).Expect(200))
	if !b.Results[0].OK || b.Results[0].PostStatus != "SCHEDULED" {
		t.Fatalf("bulk = %+v", b)
	}
}

// An edit stops the schedule for everybody. A publisher schedules again without asking; anybody else is back in review.
func TestEditingAScheduledPost(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", strict)
	acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
	editor, _ := pe.member(o, apitest.RoleEditor)
	cr := pe.create(o.C, o.WS, map[string]any{"brand_id": o.BrandA, "caption": "One", "targets": []map[string]any{{"social_account_id": acct}}})
	p := postPath(o.WS, cr.Post.ID, "")
	queue := func(v posts.VersionDTO) map[string]any { return map[string]any{"mode": "queue", "version_id": v.ID} }
	o.C.Do("POST", p+"/schedule", queue(cr.Version)).Expect(200)
	up := apitest.Data[updateResp](o.C.Do("PATCH", p, map[string]any{"caption": "Two"}).Expect(200))
	if up.Post.Status != "DRAFT" || !up.ApprovalReset || up.Post.ApprovedVersionID != nil || pe.engine.called("cancel:content_edited") != 1 {
		t.Fatalf("edit by a publisher = %+v engine=%v", up, pe.engine.calls)
	}
	if n := pe.scan("SELECT count(*) FROM approval_requests WHERE status = 'pending'"); n != 0 {
		t.Fatalf("a publisher's edit asked for %d approvals", n)
	}
	o.C.Do("POST", p+"/schedule", queue(up.Version)).Expect(200)
	up = apitest.Data[updateResp](editor.Do("PATCH", p, map[string]any{"caption": "Three"}).Expect(200))
	if up.Post.Status != "PENDING_REVIEW" {
		t.Fatalf("edit by an editor = %+v", up.Post)
	}
	editor.Do("POST", p+"/schedule", queue(up.Version)).ExpectErr(409, "approval_required")
	// Correcting a post that waits for a reviewer leaves it with the reviewer.
	if up = apitest.Data[updateResp](o.C.Do("PATCH", p, map[string]any{"caption": "Four"}).Expect(200)); up.Post.Status != "PENDING_REVIEW" {
		t.Fatalf("edit of a waiting post = %+v", up.Post)
	}
	// A policy that approves by itself still does.
	auto := pe.Brand(o.WS, "Automatic", map[string]any{"mode": "automatic", "levels": 0})
	acct2 := pe.account(o.WS, auto, "mock", "Mock 2")
	cr = pe.create(o.C, o.WS, map[string]any{"brand_id": auto, "caption": "One", "targets": []map[string]any{{"social_account_id": acct2}}})
	p = postPath(o.WS, cr.Post.ID, "")
	o.C.Do("POST", p+"/schedule", queue(cr.Version)).Expect(200)
	if up = apitest.Data[updateResp](o.C.Do("PATCH", p, map[string]any{"caption": "Two"}).Expect(200)); up.Post.Status != "APPROVED" {
		t.Fatalf("automatic policy = %+v", up.Post)
	}
}

// What an AI does waits for a person, whatever its key may do (MCP: TestConfirmationAndPublish). A person's own key
// publishes, unless the brand waits for a person for what a key sends. (At once: TestAITextThroughAnOrdinaryKeyGoesOutAtOnce.)
func TestAIAndKeysWithoutAPersonLooking(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", strict)
	pe.viaKey(o.BrandA, "wait")
	acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
	body := map[string]any{"brand_id": o.BrandA, "caption": "Open house", "targets": []map[string]any{{"social_account_id": acct}}}
	scopes := []string{"posts.read", "posts.draft", "posts.schedule", "posts.publish"}
	ai, key := pe.AsKey(o.WS, o.UserID, scopes, true), pe.AsKey(o.WS, o.UserID, scopes, false)
	byPerson, byAI, byKey := pe.create(o.C, o.WS, body), pe.create(ai, o.WS, body), pe.create(key, o.WS, body)
	seen := func(p createResp) map[string]any { return map[string]any{"version_id": p.Version.ID} }
	for _, p := range []createResp{byPerson, byAI} {
		ai.Do("POST", postPath(o.WS, p.Post.ID, "/publish-now"), seen(p)).ExpectErr(409, "approval_required")
		ai.Do("POST", postPath(o.WS, p.Post.ID, "/schedule"), map[string]any{"mode": "queue", "version_id": p.Version.ID}).ExpectErr(409, "approval_required")
	}
	key.Do("POST", postPath(o.WS, byAI.Post.ID, "/publish-now"), seen(byAI)).ExpectErr(409, "approval_required")
	key.Do("POST", postPath(o.WS, byKey.Post.ID, "/publish-now"), seen(byKey)).ExpectErr(409, "approval_required")
	pe.viaKey(o.BrandA, "approve")
	key.Do("POST", postPath(o.WS, byKey.Post.ID, "/publish-now"), seen(byKey)).Expect(200)
	pe.viaKey(o.BrandA, "wait")
	// The key cannot do more than its scopes or than the person who made it.
	pe.AsKey(o.WS, o.UserID, []string{"posts.read", "posts.draft", "posts.schedule"}, false).Do("POST", postPath(o.WS, byPerson.Post.ID, "/schedule"), map[string]any{"mode": "queue", "version_id": byPerson.Version.ID}).ExpectErr(409, "approval_required")
	_, editorID := pe.member(o, apitest.RoleEditor)
	pe.AsKey(o.WS, editorID, scopes, false).Do("POST", postPath(o.WS, byPerson.Post.ID, "/publish-now"), seen(byPerson)).ExpectErr(403, "forbidden")
	// A person who has looked at it decides, also about what an AI wrote.
	o.C.Do("POST", postPath(o.WS, byAI.Post.ID, "/publish-now"), seen(byAI)).Expect(200)
}

// Where the brand approves by itself but not what an AI made, and waits for a person for what comes through a key, an
// ordinary key that submits changes nothing, whoever wrote the text: a person has to look at it.
func TestAKeyDoesNotSubmitTheTextOfAnAIAsItsOwn(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", map[string]any{"mode": "automatic", "allow_ai_self_approval": false})
	pe.viaKey(o.BrandA, "wait")
	acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
	scopes := []string{"posts.read", "posts.draft", "posts.schedule"}
	ai, key := pe.AsKey(o.WS, o.UserID, scopes, true), pe.AsKey(o.WS, o.UserID, scopes, false)
	for _, tc := range []struct {
		name         string
		writes, asks *apitest.Client
		approved     bool
	}{{"key submits the AI's text", ai, key, false}, {"key submits its own text", key, key, false}, {"person submits the AI's text", ai, o.C, true}} {
		p := pe.create(tc.writes, o.WS, map[string]any{"brand_id": o.BrandA, "caption": tc.name, "targets": []map[string]any{{"social_account_id": acct}}})
		got := apitest.Data[approval.SubmitResponse](tc.asks.Do("POST", postPath(o.WS, p.Post.ID, "/submit"), nil).Expect(200))
		if got.AutoApproved != tc.approved {
			t.Errorf("%s: approved = %v", tc.name, got.AutoApproved)
		}
	}
	// An edit of a post that waits for a reviewer sends it again by itself, also when only the expiry changed.
	for name, tc := range map[string]struct {
		edits  *apitest.Client
		status string
	}{"key edits the AI's post": {key, "PENDING_REVIEW"}, "person edits the AI's post": {o.C, "APPROVED"}} {
		p := pe.create(ai, o.WS, map[string]any{"brand_id": o.BrandA, "caption": name, "targets": []map[string]any{{"social_account_id": acct}}})
		ai.Do("POST", postPath(o.WS, p.Post.ID, "/submit"), nil).Expect(200)
		tc.edits.Do("PATCH", postPath(o.WS, p.Post.ID, ""), map[string]any{"lock_version": p.Post.LockVersion, "expires_at": time.Now().Add(96 * time.Hour).Format(time.RFC3339)}).Expect(200)
		if got, _ := pe.status(p.Post.ID); got != tc.status {
			t.Errorf("%s: status = %s", name, got)
		}
	}
}

// Going back to the version before ADR-022 must not turn a release into an approval nobody gave.
func TestTheHistoryOfAReleaseSurvivesARollback(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", strict)
	acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
	camp := apitest.Data[posts.CampaignDTO](o.C.Do("POST", apitest.WS(o.WS, "/campaigns"), map[string]any{"brand_id": o.BrandA, "name": "Spring", "utm_campaign": "spring27"}).Expect(201))
	cr := pe.create(o.C, o.WS, map[string]any{"brand_id": o.BrandA, "campaign_id": camp.ID, "caption": "Open house", "targets": []map[string]any{{"social_account_id": acct}}})
	o.C.Do("POST", postPath(o.WS, cr.Post.ID, "/publish-now"), map[string]any{"version_id": cr.Version.ID}).Expect(200)
	ctx, history := context.Background(), func(action string) int {
		return pe.scan("SELECT count(*) FROM approval_history WHERE action = $1", action)
	}
	for {
		v, err := db.MigrateDown(ctx, pe.Pool)
		if err != nil {
			t.Fatal(err)
		}
		if v < 48 {
			break
		}
	}
	if history("approved") != 0 || history("commented") != 1 {
		t.Fatalf("after the rollback: approved %d, commented %d", history("approved"), history("commented"))
	}
	// A person may write the same words: their comment stays a comment.
	if _, err := pe.Pool.Exec(ctx, `INSERT INTO approval_history (workspace_id, approval_request_id, action, comment, actor_type, content_hash)
		SELECT workspace_id, approval_request_id, 'commented', 'Released without an approval.', 'system', content_hash FROM approval_history LIMIT 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.MigrateUp(ctx, pe.Pool); err != nil {
		t.Fatal(err)
	}
	if history("released") != 1 || history("commented") != 1 {
		t.Fatalf("after the update: released %d, commented %d", history("released"), history("commented"))
	}
	// Versions from before the update take the value their campaign has now, and stay unchangeable.
	if n := pe.scan("SELECT count(*) FROM post_versions WHERE id = $1 AND campaign_utm = 'spring27'", cr.Version.ID); n != 1 {
		t.Fatal("the value of the campaign is missing")
	}
	if _, err := pe.Pool.Exec(ctx, "UPDATE post_versions SET campaign_utm = 'other'"); err == nil {
		t.Fatal("a version was changed")
	}
}
