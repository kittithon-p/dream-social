package tcas_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/mock"
	"github.com/kittithon-p/dream-social/internal/socialaccounts"
	"github.com/kittithon-p/dream-social/internal/tcas"
)

type fixture struct {
	t    *testing.T
	env  *apitest.Env
	o    apitest.Owner
	svc  *tcas.Service
	acct uuid.UUID
}

func setup(t *testing.T, policy map[string]any) *fixture {
	f := &fixture{t: t}
	f.env = apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		reg, err := social.NewRegistry(true, mock.New())
		if err != nil {
			t.Fatal(err)
		}
		n := notify.New(e.Pool, e.Keys, "http://app.test", false)
		engine := publishing.New(publishing.Deps{Pool: e.Pool, Registry: reg, Credentials: publishing.KeyringCredentials{Keys: e.Keys}, Notifier: n,
			Log: slog.New(slog.NewTextHandler(io.Discard, nil))}, publishing.Options{})
		eng := posts.FromPublishing(engine)
		ap := approval.New(e.Pool, n, eng)
		posts.New(e.Pool, ap, eng, nil).Routes(m.WS)
		ap.Routes(m.WS)
		socialaccounts.New(e.Pool, e.Keys, reg, n, "http://app.test", false).Routes(m.WS)
		f.svc = tcas.New(e.Pool, engine, ap, n)
		f.svc.Routes(m.WS)
	})
	f.o = f.env.NewOwner("owner@example.com", policy)
	f.acct = apitest.Data[socialaccounts.AccountDTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/social-accounts/mock"), map[string]any{"brand_id": f.o.BrandA, "display_name": "Mock"}).Expect(201)).ID
	return f
}

// date returns the Bangkok date n days from today.
func date(n int) string { return time.Now().In(tcas.Bangkok).AddDate(0, 0, n).Format(time.DateOnly) }

func record(start, end, endTime string) map[string]any {
	return map[string]any{"university": "มหาวิทยาลัยทดสอบ", "faculty": "คณะวิศวกรรมศาสตร์", "program": "คอมพิวเตอร์", "tcas_year": 2570, "tcas_round": "3",
		"application_start_date": start, "application_end_date": end, "application_end_time": endTime, "announcement_url": "https://example.ac.th/tcas"}
}

func (f *fixture) imp(rec map[string]any) tcas.RowResult {
	f.t.Helper()
	out := apitest.Data[[]tcas.RowResult](f.o.C.Do("POST", apitest.WS(f.o.WS, "/tcas/import"), map[string]any{"brand_id": f.o.BrandA, "records": []any{rec}}).Expect(200))
	return out[0]
}

func (f *fixture) verify(id uuid.UUID, endTime string) tcas.ProgramDTO {
	f.t.Helper()
	p := apitest.WS(f.o.WS, "/tcas/programs/"+id.String())
	body := map[string]any{"data_version": apitest.Data[tcas.ProgramDTO](f.o.C.Do("GET", p, nil).Expect(200)).DataVersion}
	if endTime != "" {
		body["application_end_time"] = endTime
	}
	return apitest.Data[tcas.ProgramDTO](f.o.C.Do("POST", p+"/verify", body).Expect(200))
}

func (f *fixture) get(id uuid.UUID) map[string]tcas.ReminderDTO {
	f.t.Helper()
	p := apitest.Data[tcas.ProgramDTO](f.o.C.Do("GET", apitest.WS(f.o.WS, "/tcas/programs/"+id.String()), nil).Expect(200))
	out := map[string]tcas.ReminderDTO{}
	for _, r := range p.Reminders {
		out[r.Offset] = r
	}
	return out
}

func (f *fixture) scalar(sql string, args ...any) string {
	f.t.Helper()
	var s string
	if err := f.env.Pool.QueryRow(context.Background(), "SELECT COALESCE(("+sql+")::text, '')", args...).Scan(&s); err != nil {
		f.t.Fatal(sql, ": ", err)
	}
	return s
}

func planned(r tcas.ReminderDTO) string {
	if r.PlannedAt == nil {
		return ""
	}
	return r.PlannedAt.In(tcas.Bangkok).Format("2006-01-02 15:04")
}

func TestVerifyPlanResyncAndReview(t *testing.T) {
	f := setup(t, nil) // manual approval
	res := f.imp(record(date(10), date(31), ""))
	if res.Result != "created" {
		t.Fatalf("import = %+v", res)
	}
	id := *res.ID
	if len(f.get(id)) != 0 || f.scalar("SELECT count(*) FROM posts") != "0" {
		t.Fatal("planned from unverified data")
	}
	f.verify(id, "")
	rows := f.get(id)
	if len(rows) != 6 {
		t.Fatalf("reminders = %v", rows)
	}
	last := rows[tcas.OffsetLastDay]
	if last.Status != "needs_review" || last.PlannedAt != nil || last.PostID != nil {
		t.Fatalf("unknown closing time must not be planned: %+v", last)
	}
	if got := planned(rows[tcas.OffsetClose7d]); got != date(24)+" 09:00" {
		t.Fatalf("7 days before = %s", got)
	}
	if f.scalar("SELECT count(*) FROM posts WHERE status = 'PENDING_REVIEW'") != "5" || f.scalar("SELECT count(*) FROM publishing_jobs") != "0" {
		t.Fatal("drafts must wait for approval")
	}
	if got := f.scalar("SELECT caption FROM post_versions v JOIN posts p ON p.current_version_id = v.id WHERE p.id = $1", rows[tcas.OffsetClose1d].PostID); !strings.Contains(got, "พรุ่งนี้ปิดรับสมัคร") || !strings.Contains(got, "2570") && !strings.Contains(got, "2569") {
		t.Fatalf("caption = %q", got)
	}

	// Syncing again, even concurrently, adds nothing.
	for range 3 {
		if got := f.imp(record(date(10), date(31), "")).Result; got != "unchanged" {
			t.Fatalf("resync = %s", got)
		}
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if err := f.svc.Tick(context.Background()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if f.scalar("SELECT count(*) FROM tcas_reminders") != "6" || f.scalar("SELECT count(*) FROM posts") != "5" || f.scalar("SELECT count(*) FROM post_versions") != "5" {
		t.Fatal("duplicates after resync")
	}

	// Approval then scheduling at the planned time.
	post := rows[tcas.OffsetClose3d].PostID.String()
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/posts/"+post+"/approve"), nil).Expect(200)
	if err := f.svc.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	at := f.scalar("SELECT to_char(scheduled_at AT TIME ZONE 'Asia/Bangkok', 'YYYY-MM-DD HH24:MI') FROM post_targets WHERE post_id = $1", post)
	if at != date(28)+" 09:00" {
		t.Fatalf("scheduled at %q", at)
	}

	// The reviewer enters the closing time: the last day is planned before it and expiry is the real deadline.
	f.verify(id, "16:30")
	rows = f.get(id)
	last = rows[tcas.OffsetLastDay]
	if planned(last) != date(31)+" 09:00" || last.PostID == nil {
		t.Fatalf("last day = %+v", last)
	}
	if got := f.scalar("SELECT to_char(expires_at AT TIME ZONE 'Asia/Bangkok', 'HH24:MI') FROM posts WHERE id = $1", last.PostID); got != "16:30" {
		t.Fatalf("expires = %s", got)
	}
}

func TestDeadlineChangeAndCancellation(t *testing.T) {
	f := setup(t, map[string]any{"mode": "automatic"})
	id := *f.imp(record("", date(20), "16:30")).ID
	f.verify(id, "")
	rows := f.get(id)
	if len(rows) != 4 {
		t.Fatalf("reminders = %v", rows)
	}
	scheduled := func() string {
		return f.scalar("SELECT count(*) FROM publishing_jobs WHERE status = 'queued'")
	}
	if scheduled() != "4" {
		t.Fatalf("automatic brand schedules at once: %s", scheduled())
	}
	old := rows[tcas.OffsetClose3d].PostID

	// The deadline moves: everything stops until a person confirms.
	if got := f.imp(record("", date(27), "16:30")).Result; got != "updated" {
		t.Fatalf("result = %s", got)
	}
	rows = f.get(id)
	if rows[tcas.OffsetClose3d].Status != "paused" || scheduled() != "0" {
		t.Fatalf("not paused: %+v jobs %s", rows[tcas.OffsetClose3d], scheduled())
	}
	f.verify(id, "")
	rows = f.get(id)
	moved := rows[tcas.OffsetClose3d]
	if planned(moved) != date(24)+" 09:00" || *moved.PostID != *old {
		t.Fatalf("recalculated = %+v (%s)", moved, planned(moved))
	}
	// New text, new version, and a person again even though the brand is automatic.
	if f.scalar("SELECT status FROM posts WHERE id = $1", old) != "PENDING_REVIEW" || f.scalar("SELECT count(*) FROM post_versions WHERE post_id = $1", old) != "2" || scheduled() != "0" {
		t.Fatalf("status = %s jobs = %s", f.scalar("SELECT status FROM posts WHERE id = $1", old), scheduled())
	}
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/posts/"+old.String()+"/approve"), nil).Expect(200)
	if err := f.svc.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if scheduled() != "1" {
		t.Fatalf("rescheduled = %s", scheduled())
	}

	// Moving the deadline much earlier cancels the offsets that are now in the past.
	f.imp(record("", date(2), "16:30"))
	f.verify(id, "")
	rows = f.get(id)
	if r := rows[tcas.OffsetClose7d]; r.Status != "cancelled" || *r.Reason != "deadline_changed" {
		t.Fatalf("7 days = %+v", r)
	}
	if r := rows[tcas.OffsetClose1d]; r.Status != "planned" {
		t.Fatalf("1 day = %+v", r)
	}

	rec := record("", date(2), "16:30")
	rec["verification_status"] = "cancelled"
	if got := f.imp(rec).Result; got != "cancelled" {
		t.Fatalf("result = %s", got)
	}
	for k, r := range f.get(id) {
		if r.Status != "cancelled" {
			t.Fatalf("%s = %s", k, r.Status)
		}
	}
	if scheduled() != "0" || f.scalar("SELECT count(*) FROM posts WHERE status <> 'CANCELLED'") != "0" {
		t.Fatal("posts of a cancelled announcement survive")
	}
}

func TestImportValidationCSVAndPermissions(t *testing.T) {
	f := setup(t, nil)
	past := f.imp(record("", date(-3), "16:30"))
	f.verify(*past.ID, "")
	if len(f.get(*past.ID)) != 0 {
		t.Fatal("reminders for a closed window")
	}
	bad := record(date(5), date(1), "25:00")
	bad["announcement_url"] = "ftp://x"
	if got := f.imp(bad); got.Result != "invalid" || got.ID != nil {
		t.Fatalf("bad row = %+v", got)
	}
	if got := f.imp(record("", "2570-01-31", "")); got.Result != "invalid" {
		t.Fatal("Buddhist-era date accepted")
	}
	csv := "\ufeffuniversity,tcas_year,tcas_round,application_end_date,announcement_url,verification_status\nม.ก,2570,1," + date(40) + ",https://example.ac.th/a,verified\n"
	records, err := tcas.ParseCSV(strings.NewReader(csv))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := f.svc.Import(context.Background(), "test", f.o.WS, f.o.BrandA, records)
	if err != nil {
		t.Fatal(err)
	}
	if rows[0].Result != "created" || f.scalar("SELECT verification_status FROM tcas_programs WHERE id = $1", rows[0].ID) != "unverified" {
		t.Fatalf("csv = %+v: a source can never verify itself", rows)
	}
	ai := f.env.AsKey(f.o.WS, f.o.UserID, []string{"posts.read", "posts.draft", "posts.approve"}, true)
	ai.Do("POST", apitest.WS(f.o.WS, "/tcas/programs/"+rows[0].ID.String()+"/verify"), map[string]any{"data_version": "x"}).Expect(403)
	f.env.AsKey(f.o.WS, f.o.UserID, []string{"posts.read", "posts.approve"}, false).Do("POST", apitest.WS(f.o.WS, "/tcas/programs/"+rows[0].ID.String()+"/verify"), map[string]any{"data_version": "x"}).Expect(403)
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/tcas/programs/"+rows[0].ID.String()+"/verify"), map[string]any{"data_version": "stale"}).ExpectErr(409, "data_changed")
	u := f.env.User("b@example.com", "b")
	f.env.Member(f.o.WS, u, apitest.RoleReviewer, []uuid.UUID{f.o.BrandB})
	f.env.As(u).Do("GET", apitest.WS(f.o.WS, "/tcas/programs/"+rows[0].ID.String()), nil).Expect(404)
}

// A reminder is only true on its own day, and a closing time the source withdrew is not kept.
func TestReminderExpiresWithItsDayAndWithdrawnTime(t *testing.T) {
	f := setup(t, map[string]any{"mode": "automatic"})
	id := *f.imp(record("", date(20), "16:30")).ID
	f.verify(id, "")
	rows := f.get(id)
	got := f.scalar("SELECT to_char(expires_at AT TIME ZONE 'Asia/Bangkok', 'YYYY-MM-DD HH24:MI') FROM posts WHERE id = $1", rows[tcas.OffsetClose7d].PostID)
	if got != date(14)+" 00:00" {
		t.Fatalf("7-day reminder expires %s", got)
	}
	f.imp(record("", date(20), ""))
	if p := apitest.Data[tcas.ProgramDTO](f.o.C.Do("GET", apitest.WS(f.o.WS, "/tcas/programs/"+id.String()), nil).Expect(200)); p.EndTime != nil {
		t.Fatalf("withdrawn closing time kept: %s", *p.EndTime)
	}
	f.verify(id, "")
	if r := f.get(id)[tcas.OffsetLastDay]; r.Status != "needs_review" {
		t.Fatalf("last day = %+v", r)
	}
}

func TestAnArchivedBrandGetsNoReminderPosts(t *testing.T) {
	f := setup(t, nil)
	res := f.imp(record(date(10), date(31), "16:30"))
	if _, err := f.env.Pool.Exec(context.Background(), "UPDATE brands SET status = 'archived' WHERE id = $1", f.o.BrandA); err != nil {
		t.Fatal(err)
	}
	f.verify(*res.ID, "")
	if err := f.svc.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := f.scalar("SELECT count(*) FROM posts"); n != "0" {
		t.Fatalf("posts = %s", n)
	}
}
