package posts_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/posts/compose"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/store"
)

// fakeEngine stands in for the publishing engine: it applies the status changes the real engine owns.
type fakeEngine struct {
	mu        sync.Mutex
	calls     []string
	cancelled []uuid.UUID
}

func (f *fakeEngine) log(s string) { f.mu.Lock(); f.calls = append(f.calls, s); f.mu.Unlock() }

func (f *fakeEngine) called(prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

func (f *fakeEngine) schedule(ctx context.Context, q *store.Queries, in posts.ScheduleInput, status string, at time.Time) ([]posts.TargetSchedule, error) {
	ts, err := q.ListTargetsForVersion(ctx, in.VersionID)
	if err != nil {
		return nil, err
	}
	var out []posts.TargetSchedule
	for _, t := range ts {
		if err := q.SetTargetStatus(ctx, store.SetTargetStatusParams{Status: status, ScheduledAt: &at, ID: t.ID}); err != nil {
			return nil, err
		}
		out = append(out, posts.TargetSchedule{TargetID: t.ID, ScheduledAt: at})
	}
	return out, q.SetPostStatus(ctx, store.SetPostStatusParams{Status: status, ID: in.PostID})
}

func (f *fakeEngine) Schedule(ctx context.Context, q *store.Queries, in posts.ScheduleInput) ([]posts.TargetSchedule, error) {
	f.log("schedule:" + in.Mode)
	at := time.Now().Add(3 * time.Hour).UTC().Truncate(time.Second)
	if in.At != nil {
		at = *in.At
	}
	return f.schedule(ctx, q, in, "SCHEDULED", at)
}

func (f *fakeEngine) PublishNow(ctx context.Context, q *store.Queries, in posts.ScheduleInput) ([]posts.TargetSchedule, error) {
	f.log("publish_now")
	return f.schedule(ctx, q, in, "QUEUED", time.Now().UTC().Truncate(time.Second))
}

func (f *fakeEngine) CancelTargets(ctx context.Context, q *store.Queries, _ uuid.UUID, ids []uuid.UUID, reason string) error {
	f.log("cancel:" + reason)
	f.mu.Lock()
	f.cancelled = append(f.cancelled, ids...)
	f.mu.Unlock()
	var postID uuid.UUID
	for _, id := range ids {
		t, err := q.GetPostTarget(ctx, id)
		if err != nil {
			return err
		}
		postID = t.PostID
		if err := q.SetTargetStatus(ctx, store.SetTargetStatusParams{Status: "CANCELLED", ID: id}); err != nil {
			return err
		}
	}
	return q.SetPostStatus(ctx, store.SetPostStatusParams{Status: "CANCELLED", ID: postID})
}

func (f *fakeEngine) RetryTarget(ctx context.Context, _ *store.Queries, _, _ uuid.UUID) error {
	if publishing.HumanDecision(ctx) {
		f.log("human")
	}
	f.log("retry")
	return nil
}

func (f *fakeEngine) RetryFailedTargets(context.Context, *store.Queries, uuid.UUID, uuid.UUID) (int, int, error) {
	f.log("retry_failed")
	return 0, 0, nil
}

func (f *fakeEngine) ResolveTarget(ctx context.Context, _ *store.Queries, _, _ uuid.UUID, _ bool, _ string) error {
	if publishing.HumanDecision(ctx) {
		f.log("human")
	}
	f.log("resolve")
	return nil
}

func (f *fakeEngine) ApplyPause(_ context.Context, _ *store.Queries, p store.QueuePause) (int, error) {
	f.log("pause")
	return 0, nil
}

func (f *fakeEngine) CanDelete(string) bool { return false }

func (f *fakeEngine) DeletePublished(context.Context, uuid.UUID, uuid.UUID, func(context.Context, *store.Queries, string, string) error) error {
	return nil
}

func (f *fakeEngine) FirstCommentPlan(context.Context, *store.Queries, string, uuid.UUID) (string, error) {
	return "", nil
}

func (f *fakeEngine) CountResume(context.Context, *store.Queries, store.QueuePause) (publishing.ResumeCounts, error) {
	return publishing.ResumeCounts{}, nil
}

func (f *fakeEngine) OverduePosts(context.Context, *store.Queries, store.QueuePause) ([]uuid.UUID, error) {
	return nil, nil
}

func (f *fakeEngine) LockHeldPosts(context.Context, *store.Queries, store.QueuePause) error {
	return nil
}
func (f *fakeEngine) ApplyResume(_ context.Context, _ *store.Queries, p store.QueuePause, _ ...bool) (int, error) {
	f.log("resume")
	return 0, nil
}

type postEnv struct {
	*apitest.Env
	engine *fakeEngine
}

func newPostEnv(t *testing.T) *postEnv {
	pe := &postEnv{engine: &fakeEngine{}}
	pe.Env = apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		n := notify.New(e.Pool, e.Keys, "http://app.test", true)
		ap := approval.New(e.Pool, n, pe.engine)
		ps := posts.New(e.Pool, ap, pe.engine, nil)
		ps.Routes(m.WS)
		ap.Routes(m.WS)
		n.Routes(m.WS)
	})
	return pe
}

func (pe *postEnv) account(ws, brand uuid.UUID, provider, name string) uuid.UUID {
	pe.T.Helper()
	a, err := pe.Q().CreateSocialAccount(context.Background(), store.CreateSocialAccountParams{WorkspaceID: ws, BrandID: brand, Provider: provider,
		ExternalAccountID: provider + "-" + uuid.NewString()[:8], DisplayName: name, PublishMode: "validate_only", CapabilityFlags: []byte("{}")})
	if err != nil {
		pe.T.Fatal(err)
	}
	return a.ID
}

func (pe *postEnv) asset(ws, brand uuid.UUID, kind string) uuid.UUID {
	pe.T.Helper()
	mime := map[string]string{"image": "image/jpeg", "video": "video/mp4"}[kind]
	a, err := pe.Q().CreateMediaAsset(context.Background(), store.CreateMediaAssetParams{WorkspaceID: ws, BrandID: brand, Kind: kind, Purpose: kind, Status: "ready",
		StorageDriver: "local", Bucket: "local", StorageKey: kind + "s/2026-12/" + uuid.NewString() + ".bin", OriginalName: "f", MimeType: mime, SizeBytes: 100,
		Tags: []string{}, Metadata: []byte("{}")})
	if err != nil {
		pe.T.Fatal(err)
	}
	return a.ID
}

type createResp struct {
	Post    posts.PostDTO    `json:"post"`
	Version posts.VersionDTO `json:"version"`
	Issues  []compose.Issue  `json:"issues"`
}

type updateResp struct {
	createResp
	NewVersion     bool   `json:"new_version"`
	PreviousStatus string `json:"previous_status"`
	ApprovalReset  bool   `json:"approval_reset"`
}

func (pe *postEnv) create(c *apitest.Client, ws uuid.UUID, body map[string]any) createResp {
	pe.T.Helper()
	return apitest.Data[createResp](c.Do("POST", apitest.WS(ws, "/posts"), body).Expect(201))
}

func postPath(ws, id uuid.UUID, rest string) string {
	return apitest.WS(ws, "/posts/"+id.String()+rest)
}

func (pe *postEnv) status(id uuid.UUID) (status string, approved *uuid.UUID) {
	pe.T.Helper()
	if err := pe.Pool.QueryRow(context.Background(), "SELECT status, approved_version_id FROM posts WHERE id = $1", id).Scan(&status, &approved); err != nil {
		pe.T.Fatal(err)
	}
	return
}

func TestPostDraftVersionsAndIsolation(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", nil)
	acctA := pe.account(o.WS, o.BrandA, "mock", "Mock SNB")
	acctB := pe.account(o.WS, o.BrandB, "mock", "Mock Green")
	imgA, imgB := pe.asset(o.WS, o.BrandA, "image"), pe.asset(o.WS, o.BrandB, "image")

	body := map[string]any{"brand_id": o.BrandA, "title": "TCAS69 รอบ 3", "caption": "เปิดรับสมัครแล้ว", "hashtags": []string{"#TCAS69"},
		"link_url": "https://www.sunnybooks.example/tcas", "utm": map[string]string{"utm_campaign": "r3"},
		"targets": []map[string]any{{"social_account_id": acctA, "content_format": "feed"}}, "media": []map[string]any{{"media_asset_id": imgA, "alt_text": "โปสเตอร์"}}}
	cr := pe.create(o.C, o.WS, body)
	if cr.Post.Status != "DRAFT" || cr.Version.VersionNo != 1 || len(cr.Version.Targets) != 1 || len(cr.Version.Media) != 1 || cr.Version.ContentHash == "" {
		t.Fatalf("create = %+v", cr)
	}
	// Cross-brand account or media in a post → 422.
	bad := map[string]any{"brand_id": o.BrandA, "caption": "x", "targets": []map[string]any{{"social_account_id": acctB}}}
	if r := o.C.Do("POST", apitest.WS(o.WS, "/posts"), bad).ExpectErr(422, "validation_failed"); !strings.Contains(string(r.Body), "another brand") {
		t.Fatalf("body %s", r.Body)
	}
	bad = map[string]any{"brand_id": o.BrandA, "caption": "x", "media": []map[string]any{{"media_asset_id": imgB}}}
	o.C.Do("POST", apitest.WS(o.WS, "/posts"), bad).ExpectErr(422, "validation_failed")
	// The database rejects a cross-brand target even if the API check were bypassed (composite FK).
	_, err := pe.Pool.Exec(context.Background(), "INSERT INTO post_targets (workspace_id, brand_id, post_id, post_version_id, social_account_id, provider) VALUES ($1,$2,$3,$4,$5,'mock')",
		o.WS, o.BrandA, cr.Post.ID, cr.Version.ID, acctB)
	if err == nil || !strings.Contains(err.Error(), "foreign key") {
		t.Fatalf("cross-brand target insert err = %v", err)
	}

	// Edit: a new immutable version; title-only edits keep the version.
	p := postPath(o.WS, cr.Post.ID, "")
	up := apitest.Data[updateResp](o.C.Do("PATCH", p, map[string]any{"title": "TCAS69 รอบ 3 (แก้ชื่อ)", "lock_version": cr.Post.LockVersion}).Expect(200))
	if up.NewVersion || up.Version.VersionNo != 1 {
		t.Fatalf("title edit = %+v", up)
	}
	o.C.Do("PATCH", p, map[string]any{"caption": "stale", "lock_version": cr.Post.LockVersion}).ExpectErr(409, "version_conflict")
	o.C.Do("PATCH", p, map[string]any{"caption": "stale"}, "If-Match", "\"999\"").ExpectErr(409, "version_conflict")
	up = apitest.Data[updateResp](o.C.Do("PATCH", p, map[string]any{"caption": "เปิดรับสมัครแล้ว! สมัครได้ถึง 30 ธ.ค."}).Expect(200))
	if !up.NewVersion || up.Version.VersionNo != 2 || up.Version.ContentHash == cr.Version.ContentHash {
		t.Fatalf("content edit = %+v", up)
	}
	// Versions are immutable at the database level.
	if _, err := pe.Pool.Exec(context.Background(), "UPDATE post_versions SET caption = 'hacked' WHERE id = $1", cr.Version.ID); err == nil || !strings.Contains(err.Error(), "immutable") {
		t.Fatalf("version update err = %v", err)
	}
	var v1 string
	_ = pe.Pool.QueryRow(context.Background(), "SELECT caption FROM post_versions WHERE id = $1", cr.Version.ID).Scan(&v1)
	if v1 != "เปิดรับสมัครแล้ว" {
		t.Fatalf("v1 caption = %q", v1)
	}
	det := apitest.Data[posts.DetailDTO](o.C.Do("GET", p, nil).Expect(200))
	if len(det.Versions) != 2 || det.Version.VersionNo != 2 || len(det.Version.Targets) != 1 {
		t.Fatalf("detail = %+v", det)
	}
	o.C.Do("GET", postPath(o.WS, cr.Post.ID, "/versions/"+cr.Version.ID.String()), nil).Expect(200)

	// Preview renders UTM, hashtags and limits per target.
	pv := apitest.Data[posts.PreviewDTO](o.C.Do("GET", p+"/preview", nil).Expect(200))
	if len(pv.Targets) != 1 || !strings.Contains(pv.Targets[0].LinkURL, "utm_campaign=r3") || !strings.Contains(pv.Targets[0].LinkURL, "utm_source=mock") ||
		!strings.Contains(pv.Targets[0].Caption, "#TCAS69") || pv.Blocking {
		t.Fatalf("preview = %+v", pv)
	}
	// Duplicate.
	dup := apitest.Data[createResp](o.C.Do("POST", p+"/duplicate", nil).Expect(201))
	if dup.Post.Source != "duplicate" || dup.Post.DuplicatedFrom == nil || dup.Version.VersionNo != 1 || len(dup.Version.Targets) != 1 {
		t.Fatalf("duplicate = %+v", dup)
	}
	// List and filters.
	list := apitest.Data[[]posts.PostListItem](o.C.Do("GET", apitest.WS(o.WS, "/posts?brand_id="+o.BrandA.String()+"&status=draft&q=แก้ชื่อ"), nil).Expect(200))
	if len(list) != 2 {
		t.Fatalf("list = %d", len(list))
	}
	// A row can be drawn without opening the post: the start of the caption and where it goes.
	for _, item := range list {
		if item.CaptionExcerpt == "" || len(item.Providers) != 1 {
			t.Fatalf("list item caption %q providers %v", item.CaptionExcerpt, item.Providers)
		}
	}

	// Brand isolation: an editor of brand B cannot see or touch brand A posts.
	ed := pe.User("ed@example.com", "Editor B")
	pe.Member(o.WS, ed, apitest.RoleEditor, []uuid.UUID{o.BrandB})
	ec := pe.As(ed)
	ec.Do("GET", p, nil).ExpectErr(404, "not_found")
	ec.Do("PATCH", p, map[string]any{"caption": "x"}).ExpectErr(404, "not_found")
	ec.Do("POST", p+"/submit", nil).ExpectErr(404, "not_found")
	ec.Do("POST", p+"/duplicate", nil).ExpectErr(404, "not_found")
	ec.Do("POST", apitest.WS(o.WS, "/posts"), map[string]any{"brand_id": o.BrandA, "caption": "x"}).ExpectErr(404, "not_found")
	if l := apitest.Data[[]posts.PostDTO](ec.Do("GET", apitest.WS(o.WS, "/posts"), nil).Expect(200)); len(l) != 0 {
		t.Fatalf("brand-limited list = %d", len(l))
	}
	// Another tenant.
	o2 := pe.NewOwner("o2@example.com", nil)
	o2.C.Do("GET", postPath(o2.WS, cr.Post.ID, ""), nil).ExpectErr(404, "not_found")
	o2.C.Do("GET", p, nil).ExpectErr(404, "not_found")
	o2.C.Do("POST", apitest.WS(o2.WS, "/posts"), map[string]any{"brand_id": o2.BrandA, "caption": "x", "targets": []map[string]any{{"social_account_id": acctA}}}).
		ExpectErr(422, "validation_failed")
	// Delete.
	o.C.Do("DELETE", postPath(o.WS, dup.Post.ID, ""), nil).Expect(204)
	o.C.Do("GET", postPath(o.WS, dup.Post.ID, ""), nil).ExpectErr(404, "not_found")
}

func TestApprovalReapprovalAfterEdit(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", nil)
	acct := pe.account(o.WS, o.BrandA, "mock", "Mock SNB")
	rv := pe.User("reviewer@example.com", "Reviewer")
	pe.Member(o.WS, rv, apitest.RoleReviewer, []uuid.UUID{o.BrandA})
	rvOther := pe.User("reviewer-b@example.com", "Reviewer B")
	pe.Member(o.WS, rvOther, apitest.RoleReviewer, []uuid.UUID{o.BrandB})
	ed := pe.User("editor@example.com", "Editor")
	pe.Member(o.WS, ed, apitest.RoleEditor, nil)
	ec, rc := pe.As(ed), pe.As(rv)

	cr := pe.create(ec, o.WS, map[string]any{"brand_id": o.BrandA, "title": "ประกาศผล", "caption": "ประกาศผลรอบ 2", "targets": []map[string]any{{"social_account_id": acct}}})
	p := postPath(o.WS, cr.Post.ID, "")
	// Scheduling before approval is refused.
	ec.Do("POST", p+"/schedule", map[string]any{"mode": "queue"}).ExpectErr(409, "approval_required")

	sub := apitest.Data[approval.SubmitResponse](ec.Do("POST", p+"/submit", map[string]any{"comment": "ฝากตรวจ"}).Expect(200))
	if sub.AutoApproved || sub.PostStatus != "PENDING_REVIEW" || sub.Request.LevelsRequired != 1 {
		t.Fatalf("submit = %+v", sub)
	}
	ec.Do("POST", p+"/submit", nil).ExpectErr(409, "already_pending")
	// Reviewers of the brand were notified; the reviewer of another brand and the submitter were not.
	type notif struct {
		Type     string `json:"type"`
		LinkPath string `json:"link_path"`
	}
	rn := apitest.Data[[]notif](rc.Do("GET", apitest.WS(o.WS, "/notifications"), nil).Expect(200))
	if len(rn) != 1 || rn[0].Type != "approval_requested" || rn[0].LinkPath != "/posts/"+cr.Post.ID.String() {
		t.Fatalf("reviewer notifications = %+v", rn)
	}
	if n := apitest.Data[[]notif](pe.As(rvOther).Do("GET", apitest.WS(o.WS, "/notifications"), nil).Expect(200)); len(n) != 0 {
		t.Fatalf("other-brand reviewer notified: %+v", n)
	}
	if n := apitest.Data[[]notif](ec.Do("GET", apitest.WS(o.WS, "/notifications"), nil).Expect(200)); len(n) != 0 {
		t.Fatal("submitter notified of own submission")
	}
	// Editors cannot approve; the reviewer can, binding approval to the version.
	ec.Do("POST", p+"/approve", nil).ExpectErr(403, "forbidden")
	pending := apitest.Data[[]approval.RequestDTO](rc.Do("GET", apitest.WS(o.WS, "/approvals"), nil).Expect(200))
	if len(pending) != 1 || pending[0].PostID != cr.Post.ID {
		t.Fatalf("pending = %+v", pending)
	}
	rc.Do("POST", p+"/approve", map[string]any{"content_hash": strings.Repeat("0", 64)}).ExpectErr(409, "content_changed")
	dec := apitest.Data[approval.DecisionResponse](rc.Do("POST", p+"/approve", map[string]any{"content_hash": cr.Version.ContentHash, "comment": "ok"}).Expect(200))
	if dec.PostStatus != "APPROVED" {
		t.Fatalf("approve = %+v", dec)
	}
	st, approved := pe.status(cr.Post.ID)
	if st != "APPROVED" || approved == nil || *approved != cr.Version.ID {
		t.Fatalf("status=%s approved=%v", st, approved)
	}
	// Schedule (engine fake) → SCHEDULED.
	at := time.Now().Add(5 * time.Hour).UTC().Truncate(time.Second)
	sr := apitest.Data[posts.ScheduleResponse](ec.Do("POST", p+"/schedule", map[string]any{"mode": "at", "at": at.Format(time.RFC3339)}).Expect(200))
	if sr.PostStatus != "SCHEDULED" || len(sr.Targets) != 1 || !sr.Targets[0].ScheduledAt.Equal(at) {
		t.Fatalf("schedule = %+v", sr)
	}
	ec.Do("POST", p+"/schedule", map[string]any{"mode": "at"}).ExpectErr(422, "validation_failed")
	ec.Do("POST", p+"/schedule", map[string]any{"mode": "at", "local_date": "2026-12-25", "local_time": "25:00"}).ExpectErr(422, "validation_failed")

	// Editing the scheduled post creates a new version, cancels the scheduled targets, clears approval and resubmits.
	up := apitest.Data[updateResp](ec.Do("PATCH", p, map[string]any{"caption": "ประกาศผลรอบ 2 (แก้ไขวันที่)"}).Expect(200))
	if !up.NewVersion || up.PreviousStatus != "SCHEDULED" || !up.ApprovalReset || up.Post.Status != "PENDING_REVIEW" || up.Post.ApprovedVersionID != nil {
		t.Fatalf("edit after schedule = %+v", up)
	}
	if pe.engine.called("cancel:content_edited") != 1 {
		t.Fatalf("engine calls = %v", pe.engine.calls)
	}
	var oldTarget string
	_ = pe.Pool.QueryRow(context.Background(), "SELECT status FROM post_targets WHERE post_version_id = $1", cr.Version.ID).Scan(&oldTarget)
	if oldTarget != "CANCELLED" {
		t.Fatalf("old target = %s", oldTarget)
	}
	// The previous request was superseded; a new one is pending for version 2.
	hist := apitest.Data[struct {
		Requests []approval.RequestDTO `json:"requests"`
		History  []approval.HistoryDTO `json:"history"`
	}](ec.Do("GET", p+"/approvals", nil).Expect(200))
	if len(hist.Requests) != 2 || hist.Requests[0].Status != "pending" || hist.Requests[0].PostVersionID != up.Version.ID || hist.Requests[1].Status != "approved" {
		t.Fatalf("requests = %+v", hist.Requests)
	}
	// Scheduling the edited post needs the new approval.
	ec.Do("POST", p+"/schedule", map[string]any{"mode": "queue"}).ExpectErr(409, "approval_required")
	rc.Do("POST", p+"/approve", nil).Expect(200)
	ec.Do("POST", p+"/schedule", map[string]any{"mode": "next_slot"}).Expect(200)

	// Revoke stops publishing and returns the post to draft.
	rc.Do("POST", p+"/revoke", map[string]any{}).ExpectErr(422, "validation_failed")
	rv2 := apitest.Data[approval.DecisionResponse](rc.Do("POST", p+"/revoke", map[string]any{"comment": "ข้อมูลผิด"}).Expect(200))
	if rv2.PostStatus != "DRAFT" || pe.engine.called("cancel:approval_withdrawn") != 1 {
		t.Fatalf("revoke = %+v calls=%v", rv2, pe.engine.calls)
	}
	// Reject and request changes need a comment and notify the author.
	ec.Do("POST", p+"/submit", nil).Expect(200)
	rc.Do("POST", p+"/reject", map[string]any{}).ExpectErr(422, "validation_failed")
	if d := apitest.Data[approval.DecisionResponse](rc.Do("POST", p+"/request-changes", map[string]any{"comment": "เพิ่มลิงก์สมัคร"}).Expect(200)); d.PostStatus != "DRAFT" {
		t.Fatalf("request changes = %+v", d)
	}
	ec.Do("POST", p+"/submit", nil).Expect(200)
	if d := apitest.Data[approval.DecisionResponse](rc.Do("POST", p+"/reject", map[string]any{"comment": "ไม่เหมาะสม"}).Expect(200)); d.PostStatus != "REJECTED" {
		t.Fatalf("reject = %+v", d)
	}
	ec.Do("POST", p+"/comments", map[string]any{"comment": "แก้แล้วครับ"}).Expect(201)
	en := apitest.Data[[]notif](ec.Do("GET", apitest.WS(o.WS, "/notifications?unread=true"), nil).Expect(200))
	if len(en) < 3 {
		t.Fatalf("author notifications = %+v", en)
	}
	marked := apitest.Data[map[string]int](ec.Do("POST", apitest.WS(o.WS, "/notifications/read"), map[string]any{}).Expect(200))
	if marked["marked"] != len(en) {
		t.Fatalf("marked = %v", marked)
	}
}

// A picture was approved without a description and the library got one afterwards: a new name must not count as an edit.
func TestRenameKeepsApprovalAndSchedule(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", nil)
	acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
	img := pe.asset(o.WS, o.BrandA, "image")
	cr := pe.create(o.C, o.WS, map[string]any{"brand_id": o.BrandA, "title": "Old", "caption": "Hello", "targets": []map[string]any{{"social_account_id": acct}},
		"media": []map[string]any{{"media_asset_id": img}}})
	p := postPath(o.WS, cr.Post.ID, "")
	o.C.Do("POST", p+"/submit", nil).Expect(200)
	if st, _ := pe.status(cr.Post.ID); st == "PENDING_REVIEW" {
		o.C.Do("POST", p+"/approve", nil).Expect(200)
	}
	o.C.Do("POST", p+"/schedule", map[string]any{"mode": "at", "at": time.Now().Add(5 * time.Hour).UTC().Format(time.RFC3339)}).Expect(200)
	if _, err := pe.Pool.Exec(context.Background(), "UPDATE media_assets SET alt_text = 'A poster' WHERE id = $1", img); err != nil {
		t.Fatal(err)
	}
	up := apitest.Data[updateResp](o.C.Do("PATCH", p, map[string]any{"title": "New"}).Expect(200))
	if up.NewVersion || up.ApprovalReset || up.Post.Status != "SCHEDULED" || up.Post.Title != "New" {
		t.Fatalf("rename = %+v", up)
	}
	// Sending the pictures is an edit of the content: they take the description of the library.
	up = apitest.Data[updateResp](o.C.Do("PATCH", p, map[string]any{"media": []map[string]any{{"media_asset_id": img}}}).Expect(200))
	if !up.NewVersion || up.Version.Media[0].AltText != "A poster" {
		t.Fatalf("edit = %+v", up)
	}
}

func TestAIAgentCannotApprove(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", nil)
	acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
	// Even if an AI-agent key somehow carries posts.approve, it can never approve (or reject) anything.
	ai := pe.AsKey(o.WS, o.UserID, []string{"posts.read", "posts.draft", "posts.approve", "social_accounts.read"}, true)
	cr := pe.create(ai, o.WS, map[string]any{"brand_id": o.BrandA, "caption": "ร่างจาก AI", "targets": []map[string]any{{"social_account_id": acct}}})
	if cr.Post.CreatedByType != "api_key" || cr.Post.Source != "api" {
		t.Fatalf("ai post = %+v", cr.Post)
	}
	p := postPath(o.WS, cr.Post.ID, "")
	ai.Do("POST", p+"/submit", nil).Expect(200)
	ai.Do("POST", p+"/approve", nil).ExpectErr(403, "ai_agent_cannot_approve")
	ai.Do("POST", p+"/reject", map[string]any{"comment": "x"}).ExpectErr(403, "ai_agent_cannot_approve")
	if st, _ := pe.status(cr.Post.ID); st != "PENDING_REVIEW" {
		t.Fatalf("status = %s", st)
	}
	// Automatic approval does not apply to AI submissions by default either.
	auto := pe.Brand(o.WS, "Auto brand", map[string]any{"mode": "automatic", "levels": 0})
	acct2 := pe.account(o.WS, auto, "mock", "Mock auto")
	cr2 := pe.create(ai, o.WS, map[string]any{"brand_id": auto, "caption": "AI auto", "targets": []map[string]any{{"social_account_id": acct2}}})
	if s := apitest.Data[approval.SubmitResponse](ai.Do("POST", postPath(o.WS, cr2.Post.ID, "/submit"), nil).Expect(200)); s.AutoApproved {
		t.Fatal("AI submission auto-approved")
	}
	// A human (the solo owner) approves the AI draft.
	o.C.Do("POST", p+"/approve", nil).Expect(200)
	// A non-AI key with the approve scope works (scopes are capped by the creator's live permissions).
	human := pe.AsKey(o.WS, o.UserID, []string{"posts.read", "posts.approve"}, false)
	human.Do("POST", postPath(o.WS, cr2.Post.ID, "/approve"), nil).Expect(200)
}

func TestMultiLevelApprovalDifferentPeople(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", map[string]any{"mode": "manual", "levels": 2, "require_different_approver": true})
	acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
	r1, r2 := pe.User("r1@example.com", "R1"), pe.User("r2@example.com", "R2")
	pe.Member(o.WS, r1, apitest.RoleReviewer, nil)
	pe.Member(o.WS, r2, apitest.RoleReviewer, nil)
	cr := pe.create(o.C, o.WS, map[string]any{"brand_id": o.BrandA, "caption": "สองชั้น", "targets": []map[string]any{{"social_account_id": acct}}})
	p := postPath(o.WS, cr.Post.ID, "")
	if s := apitest.Data[approval.SubmitResponse](o.C.Do("POST", p+"/submit", nil).Expect(200)); s.Request.LevelsRequired != 2 {
		t.Fatalf("levels = %d", s.Request.LevelsRequired)
	}
	// The submitter cannot approve their own post under this policy.
	o.C.Do("POST", p+"/approve", nil).ExpectErr(403, "self_approval_forbidden")
	d1 := apitest.Data[approval.DecisionResponse](pe.As(r1).Do("POST", p+"/approve", nil).Expect(200))
	if d1.PostStatus != "PENDING_REVIEW" || d1.Request.LevelsApproved != 1 || d1.Level != 1 {
		t.Fatalf("level 1 = %+v", d1)
	}
	pe.As(r1).Do("POST", p+"/approve", nil).ExpectErr(409, "already_approved")
	d2 := apitest.Data[approval.DecisionResponse](pe.As(r2).Do("POST", p+"/approve", nil).Expect(200))
	if d2.PostStatus != "APPROVED" || d2.Level != 2 {
		t.Fatalf("level 2 = %+v", d2)
	}
	if st, approved := pe.status(cr.Post.ID); st != "APPROVED" || approved == nil {
		t.Fatalf("status = %s", st)
	}
	// History records both people and the content hash they saw.
	hist := apitest.Data[struct {
		History []approval.HistoryDTO `json:"history"`
	}](o.C.Do("GET", p+"/approvals", nil).Expect(200))
	var approvers []uuid.UUID
	for _, h := range hist.History {
		if h.Action == "approved" {
			approvers = append(approvers, *h.ActorUserID)
			if h.ContentHash != cr.Version.ContentHash {
				t.Fatal("history hash mismatch")
			}
		}
	}
	if len(approvers) != 2 || approvers[0] == approvers[1] {
		t.Fatalf("approvers = %v", approvers)
	}
	// Solo-owner default policy: the owner may approve their own post.
	solo := pe.Brand(o.WS, "Solo", nil)
	acct2 := pe.account(o.WS, solo, "mock", "Mock solo")
	cr2 := pe.create(o.C, o.WS, map[string]any{"brand_id": solo, "caption": "solo", "targets": []map[string]any{{"social_account_id": acct2}}})
	o.C.Do("POST", postPath(o.WS, cr2.Post.ID, "/submit"), nil).Expect(200)
	o.C.Do("POST", postPath(o.WS, cr2.Post.ID, "/approve"), nil).Expect(200)
}

func TestAutomaticAndRiskBasedApproval(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", nil)
	auto := pe.Brand(o.WS, "Auto", map[string]any{"mode": "automatic", "levels": 0})
	risk := pe.Brand(o.WS, "Risk", map[string]any{"mode": "risk_based", "levels": 1})
	pe.Website(o.WS, risk, "https://www.sunnybooks.example")
	aAuto, aRisk := pe.account(o.WS, auto, "mock", "Auto"), pe.account(o.WS, risk, "mock", "Risk")
	submit := func(brand, acct uuid.UUID, extra map[string]any) approval.SubmitResponse {
		body := map[string]any{"brand_id": brand, "caption": "x", "targets": []map[string]any{{"social_account_id": acct}}}
		for k, v := range extra {
			body[k] = v
		}
		cr := pe.create(o.C, o.WS, body)
		return apitest.Data[approval.SubmitResponse](o.C.Do("POST", postPath(o.WS, cr.Post.ID, "/submit"), nil).Expect(200))
	}
	if s := submit(auto, aAuto, nil); !s.AutoApproved || s.PostStatus != "APPROVED" {
		t.Fatalf("automatic = %+v", s)
	}
	if s := submit(risk, aRisk, map[string]any{"link_url": "https://sunnybooks.example/news/1"}); !s.AutoApproved || s.Request.RiskLevel != "normal" {
		t.Fatalf("own-domain link = %+v", s)
	}
	vid := pe.asset(o.WS, risk, "video")
	s := submit(risk, aRisk, map[string]any{"link_url": "https://evil.example/x", "content_kind": "reel", "expires_at": time.Now().Add(24 * time.Hour).Format(time.RFC3339),
		"media": []map[string]any{{"media_asset_id": vid}}})
	if s.AutoApproved || s.Request.RiskLevel != "high" || len(s.RiskReasons) != 3 {
		t.Fatalf("high risk = %+v", s)
	}
	var auto2 int
	_ = pe.Pool.QueryRow(context.Background(), "SELECT count(*) FROM approval_history WHERE action = 'auto_approved'").Scan(&auto2)
	if auto2 != 2 {
		t.Fatalf("auto_approved history = %d", auto2)
	}
}

func TestCapabilityValidationBlocksSubmit(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", nil)
	ig := pe.account(o.WS, o.BrandA, "instagram", "SNB Instagram")
	cr := pe.create(o.C, o.WS, map[string]any{"brand_id": o.BrandA, "caption": "ข้อความล้วน", "targets": []map[string]any{{"social_account_id": ig}}})
	found := false
	for _, is := range cr.Issues {
		found = found || (is.Code == "capability_not_supported" && is.Message != "")
	}
	if !found {
		t.Fatalf("draft issues = %+v", cr.Issues)
	}
	r := o.C.Do("POST", postPath(o.WS, cr.Post.ID, "/submit"), nil).ExpectErr(422, "content_invalid")
	var body struct {
		Error struct {
			Message string            `json:"message"`
			Details map[string]string `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(r.Body, &body)
	if !strings.Contains(body.Error.Message, "Instagram") && len(body.Error.Details) == 0 {
		t.Fatalf("message missing: %s", r.Body)
	}
	// Adding an image fixes it.
	img := pe.asset(o.WS, o.BrandA, "image")
	o.C.Do("PATCH", postPath(o.WS, cr.Post.ID, ""), map[string]any{"media": []map[string]any{{"media_asset_id": img}}}).Expect(200)
	o.C.Do("POST", postPath(o.WS, cr.Post.ID, "/submit"), nil).Expect(200)
	// A deleted post no longer counts as a use of the file.
	used := func() int {
		rows, err := store.New(pe.Pool).MediaUsage(context.Background(), img)
		if err != nil {
			t.Fatal(err)
		}
		return len(rows)
	}
	draft := pe.create(o.C, o.WS, map[string]any{"brand_id": o.BrandA, "caption": "x", "media": []map[string]any{{"media_asset_id": img}}})
	if n := used(); n != 2 {
		t.Fatalf("used by %d posts", n)
	}
	o.C.Do("DELETE", postPath(o.WS, draft.Post.ID, ""), nil).Expect(204)
	if n := used(); n != 1 {
		t.Fatalf("used by %d posts after the delete", n)
	}
	// Unsaved preview: X caption over the limit.
	xa := pe.account(o.WS, o.BrandA, "x", "SNB X")
	pv := apitest.Data[posts.PreviewDTO](o.C.Do("POST", apitest.WS(o.WS, "/posts/preview"), map[string]any{"brand_id": o.BrandA, "caption": strings.Repeat("ก", 300),
		"targets": []map[string]any{{"social_account_id": xa, "content_format": "text"}}}).Expect(200))
	if !pv.Blocking || pv.Targets[0].CharLimit != 280 || pv.Targets[0].CharCount != 300 {
		t.Fatalf("x preview = %+v", pv)
	}
}

func TestQueueCalendarCampaignsTemplatesAndLinkPreview(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", nil)
	acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
	camp := apitest.Data[posts.CampaignDTO](o.C.Do("POST", apitest.WS(o.WS, "/campaigns"), map[string]any{"brand_id": o.BrandA, "name": "TCAS69", "utm_campaign": "tcas69",
		"starts_on": "2026-12-01", "ends_on": "2027-03-31"}).Expect(201))
	o.C.Do("POST", apitest.WS(o.WS, "/campaigns"), map[string]any{"brand_id": o.BrandA, "name": "bad", "starts_on": "2027-01-02", "ends_on": "2027-01-01"}).ExpectErr(422, "validation_failed")
	o.C.Do("PATCH", apitest.WS(o.WS, "/campaigns/"+camp.ID.String()), map[string]any{"status": "planned"}).Expect(200)
	// A campaign of another brand cannot be attached.
	o.C.Do("POST", apitest.WS(o.WS, "/posts"), map[string]any{"brand_id": o.BrandB, "caption": "x", "campaign_id": camp.ID}).ExpectErr(422, "validation_failed")
	cr := pe.create(o.C, o.WS, map[string]any{"brand_id": o.BrandA, "caption": "x", "campaign_id": camp.ID, "link_url": "https://www.sunnybooks.example/a",
		"targets": []map[string]any{{"social_account_id": acct}}})
	pv := apitest.Data[posts.PreviewDTO](o.C.Do("GET", postPath(o.WS, cr.Post.ID, "/preview"), nil).Expect(200))
	if !strings.Contains(pv.Targets[0].LinkURL, "utm_campaign=tcas69") {
		t.Fatalf("campaign utm = %s", pv.Targets[0].LinkURL)
	}
	o.C.Do("POST", postPath(o.WS, cr.Post.ID, "/submit"), nil).Expect(200)
	o.C.Do("POST", postPath(o.WS, cr.Post.ID, "/approve"), nil).Expect(200)
	at := time.Date(2026, 12, 25, 3, 0, 0, 0, time.UTC)
	o.C.Do("POST", postPath(o.WS, cr.Post.ID, "/schedule"), map[string]any{"mode": "at", "at": at.Format(time.RFC3339)}).Expect(200)
	cal := apitest.Data[[]posts.CalendarItem](o.C.Do("GET", apitest.WS(o.WS, "/calendar?from=2026-12-01&to=2026-12-31&brand_id="+o.BrandA.String()), nil).Expect(200))
	if len(cal) != 1 || !cal[0].At.Equal(at) || cal[0].CampaignID == nil {
		t.Fatalf("calendar = %+v", cal)
	}
	o.C.Do("GET", apitest.WS(o.WS, "/calendar?from=2026-12-01"), nil).ExpectErr(422, "validation_failed")
	q := apitest.Data[struct {
		Items  []posts.QueueItem `json:"items"`
		Pauses []posts.PauseDTO  `json:"pauses"`
	}](o.C.Do("GET", apitest.WS(o.WS, "/queue"), nil).Expect(200))
	// The caption names the row of a post without a title.
	if len(q.Items) != 1 || q.Items[0].Status != "SCHEDULED" || q.Items[0].CaptionExcerpt == "" {
		t.Fatalf("queue = %+v", q)
	}
	// Pause / emergency stop / resume.
	pz := apitest.Data[map[string]any](o.C.Do("POST", apitest.WS(o.WS, "/queue/pause"), map[string]any{"brand_id": o.BrandA, "content_kind": "reel", "reason": "ตรวจสอบ Reels"}).Expect(201))
	pauseID := pz["pause"].(map[string]any)["id"].(string)
	o.C.Do("POST", apitest.WS(o.WS, "/queue/pause"), map[string]any{"emergency": true, "reason": "หยุดทั้งหมด"}).Expect(201)
	o.C.Do("POST", apitest.WS(o.WS, "/queue/pause"), map[string]any{"reason": ""}).ExpectErr(422, "validation_failed")
	ed := pe.User("ed@example.com", "Mgr B")
	pe.Member(o.WS, ed, apitest.RoleManager, []uuid.UUID{o.BrandB})
	pe.As(ed).Do("POST", apitest.WS(o.WS, "/queue/pause"), map[string]any{"emergency": true, "reason": "x"}).ExpectErr(403, "brand_scope")
	pe.As(ed).Do("POST", apitest.WS(o.WS, "/queue/pause"), map[string]any{"brand_id": o.BrandA, "reason": "x"}).ExpectErr(404, "not_found")
	pe.As(ed).Do("POST", apitest.WS(o.WS, "/queue/resume"), map[string]any{"pause_id": pauseID}).ExpectErr(404, "not_found")
	o.C.Do("POST", apitest.WS(o.WS, "/queue/resume"), map[string]any{"pause_id": pauseID}).Expect(200)
	o.C.Do("POST", apitest.WS(o.WS, "/queue/resume"), map[string]any{"pause_id": pauseID}).ExpectErr(409, "already_resumed")
	if pe.engine.called("pause") != 2 || pe.engine.called("resume") != 1 {
		t.Fatalf("engine calls = %v", pe.engine.calls)
	}
	var emergencies int
	_ = pe.Pool.QueryRow(context.Background(), "SELECT count(*) FROM audit_logs WHERE action = 'queue.emergency_stop'").Scan(&emergencies)
	if emergencies != 1 {
		t.Fatal("emergency stop not audited")
	}
	// Cancel.
	c := apitest.Data[map[string]any](o.C.Do("POST", postPath(o.WS, cr.Post.ID, "/cancel"), map[string]any{"reason": "เลื่อน"}).Expect(200))
	if c["cancelled_targets"].(float64) != 1 {
		t.Fatalf("cancel = %v", c)
	}
	o.C.Do("POST", postPath(o.WS, cr.Post.ID, "/cancel"), nil).ExpectErr(409, "nothing_to_cancel")
	// Target retry/resolve go through the engine; a target of another post is 404.
	det := apitest.Data[posts.DetailDTO](o.C.Do("GET", postPath(o.WS, cr.Post.ID, ""), nil).Expect(200))
	tid := det.Version.Targets[0].ID
	o.C.Do("POST", postPath(o.WS, cr.Post.ID, "/targets/"+tid.String()+"/retry"), nil).Expect(200)
	if pe.engine.called("human") != 1 {
		t.Fatal("a person's single retry must carry the human decision")
	}
	o.C.Do("POST", postPath(o.WS, cr.Post.ID, "/targets/"+tid.String()+"/resolve"), map[string]any{"published": true}).ExpectErr(422, "validation_failed")
	o.C.Do("POST", postPath(o.WS, cr.Post.ID, "/targets/"+tid.String()+"/resolve"), map[string]any{"published": true, "external_url": "https://facebook.com/p/1"}).Expect(200)
	other := pe.create(o.C, o.WS, map[string]any{"brand_id": o.BrandA, "caption": "y"})
	o.C.Do("POST", postPath(o.WS, other.Post.ID, "/targets/"+tid.String()+"/retry"), nil).ExpectErr(404, "not_found")

	// Templates: brand and shared.
	tpl := apitest.Data[posts.TemplateDTO](o.C.Do("POST", apitest.WS(o.WS, "/templates"), map[string]any{"brand_id": o.BrandA, "name": "ประกาศรอบ", "body": "{{article_title}}",
		"hashtags": []string{"#TCAS"}}).Expect(201))
	o.C.Do("POST", apitest.WS(o.WS, "/templates"), map[string]any{"name": "Shared", "body": "x"}).Expect(201)
	o.C.Do("POST", apitest.WS(o.WS, "/templates"), map[string]any{"brand_id": o.BrandA, "name": "ประกาศรอบ", "body": "dup"}).ExpectErr(422, "validation_failed")
	if l := apitest.Data[[]posts.TemplateDTO](pe.As(ed).Do("GET", apitest.WS(o.WS, "/templates"), nil).Expect(200)); len(l) != 1 || l[0].Name != "Shared" {
		t.Fatalf("brand-B templates = %+v", l)
	}
	pe.As(ed).Do("GET", apitest.WS(o.WS, "/templates/"+tpl.ID.String()), nil).ExpectErr(404, "not_found")
	pe.As(ed).Do("GET", apitest.WS(o.WS, "/campaigns/"+camp.ID.String()), nil).ExpectErr(404, "not_found")
	o.C.Do("PATCH", apitest.WS(o.WS, "/templates/"+tpl.ID.String()), map[string]any{"body": "ใหม่"}).Expect(200)
	o.C.Do("DELETE", apitest.WS(o.WS, "/templates/"+tpl.ID.String()), nil).Expect(204)
	o.C.Do("DELETE", apitest.WS(o.WS, "/campaigns/"+camp.ID.String()), nil).Expect(204)

	// Link preview refuses internal addresses (SSRF guard).
	o.C.Do("GET", apitest.WS(o.WS, "/link-preview?url="+pe.URL), nil).ExpectErr(422, "url_blocked")
	o.C.Do("GET", apitest.WS(o.WS, "/link-preview?url=http://169.254.169.254/latest/meta-data/"), nil).ExpectErr(422, "url_blocked")
	o.C.Do("GET", apitest.WS(o.WS, "/link-preview?url=file:///etc/passwd"), nil).ExpectErr(422, "url_blocked")
}

// Only a person signed in with a browser may let an adapter repeat a request whose outcome nobody checked.
func TestOnlyASessionUserAuthorisesAResend(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", nil)
	acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
	cr := pe.create(o.C, o.WS, map[string]any{"brand_id": o.BrandA, "caption": "x", "targets": []map[string]any{{"social_account_id": acct}}})
	det := apitest.Data[posts.DetailDTO](o.C.Do("GET", postPath(o.WS, cr.Post.ID, ""), nil).Expect(200))
	target := postPath(o.WS, cr.Post.ID, "/targets/"+det.Version.Targets[0].ID.String())
	scopes := []string{"posts.read", "posts.draft", "posts.publish"}
	mcp := pe.As(o.UserID)
	mcp.P.Kind, mcp.P.MCPClientID = identity.KindMCP, "client-1"
	published := map[string]any{"published": true, "external_url": "https://facebook.com/p/1"}

	for name, c := range map[string]*apitest.Client{"api key": pe.AsKey(o.WS, o.UserID, scopes, false), "ai agent key": pe.AsKey(o.WS, o.UserID, scopes, true), "mcp": mcp} {
		for action, body := range map[string]any{"/retry": nil, "/resolve": map[string]any{"published": false}} {
			before := pe.engine.called("retry") + pe.engine.called("resolve")
			res := c.Do("POST", target+action, body)
			// Refused outright is fine too; reaching the engine must never carry the decision.
			if res.Status != 200 && res.Status != 403 {
				t.Fatalf("%s %s: %d %s", name, action, res.Status, res.Body)
			}
			if reached := pe.engine.called("retry") + pe.engine.called("resolve") - before; (res.Status == 200) != (reached == 1) {
				t.Fatalf("%s %s: status %d, engine calls %d", name, action, res.Status, reached)
			}
			if pe.engine.called("human") != 0 {
				t.Fatalf("%s %s carried a human decision", name, action)
			}
		}
	}
	// An ordinary key may still record that the post is published.
	pe.AsKey(o.WS, o.UserID, scopes, false).Do("POST", target+"/resolve", published).Expect(200)
	if pe.engine.called("human") != 0 {
		t.Fatal("key resolve carried a human decision")
	}
	o.C.Do("POST", target+"/retry", nil).Expect(200)
	o.C.Do("POST", target+"/resolve", map[string]any{"published": false}).Expect(200)
	if n := pe.engine.called("human"); n != 2 {
		t.Fatalf("session user decisions = %d, want 2", n)
	}
}
