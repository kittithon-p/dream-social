package analytics_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/analytics"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/publishing/pubtest"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

func date(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

// snapshot stores cumulative numbers of a target on a day; nil values stay NULL.
func (f *fx) snapshot(t *testing.T, target uuid.UUID, day string, likes, reach any) {
	t.Helper()
	f.Exec(t, `INSERT INTO analytics_snapshots (workspace_id, brand_id, post_target_id, social_account_id, metric_date, likes, reach)
		SELECT workspace_id, brand_id, id, social_account_id, $2, $3, $4 FROM post_targets WHERE id = $1`, target, date(day), likes, reach)
}

func (f *fx) on(t *testing.T, a store.SocialAccount, at string) uuid.UUID {
	t.Helper()
	published, err := time.Parse(time.RFC3339, at)
	if err != nil {
		t.Fatal(err)
	}
	return f.published(t, a, f.now.Sub(published))
}

func TestPeriodNumbersAndNA(t *testing.T) {
	f := newFx(t)
	fbAccount := f.Account(t, f.brand, social.Facebook, "live")
	old := f.on(t, fbAccount, "2026-11-28T03:00:00Z")    // before the period, has a baseline
	noBase := f.on(t, fbAccount, "2026-11-28T04:00:00Z") // before the period, first fetched inside it
	fresh := f.on(t, fbAccount, "2026-12-03T03:00:00Z")  // inside the period
	f.snapshot(t, old, "2026-11-30", 10, nil)
	f.snapshot(t, old, "2026-12-05", 8, nil) // two likes taken back
	f.snapshot(t, noBase, "2026-12-05", 100, nil)
	f.snapshot(t, fresh, "2026-12-04", 6, 50)
	reports := &analytics.Reports{Pool: f.Pool, Now: func() time.Time { return f.now }}
	filter := analytics.Filter{WorkspaceID: f.WorkspaceID, From: date("2026-12-01"), To: date("2026-12-09")}

	sum, err := reports.Overview(context.Background(), filter)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Posts != 3 || show(sum.Metrics["likes"]) != 4 || show(sum.Metrics["reach"]) != 50 || sum.Metrics["views"] != nil {
		// old: -2, fresh: +6, no baseline: unknown
		t.Fatalf("posts %d, likes %d, reach %d", sum.Posts, show(sum.Metrics["likes"]), show(sum.Metrics["reach"]))
	}
	if sum.Published != 1 || sum.Reporting["likes"] != 2 {
		t.Fatalf("reporting = %v", sum.Reporting)
	}
	top, err := reports.Top(context.Background(), filter, "likes", 10)
	if err != nil || len(top) != 2 || top[0].TargetID != fresh || show(top[1].Metrics["likes"]) != -2 {
		t.Fatalf("top = %d, %v", len(top), err)
	}
	groups, err := reports.Compare(context.Background(), filter, "platform")
	if err != nil || len(groups) != 1 || groups[0].Key != "facebook" {
		t.Fatalf("groups = %v, %v", groups, err)
	}
	// Posts of mock accounts are no part of a real report.
	f.on(t, f.Account(t, f.brand, social.Mock, "live"), "2026-12-02T03:00:00Z")
	if again, err := reports.Overview(context.Background(), filter); err != nil || again.Posts != sum.Posts || again.Published != sum.Published {
		t.Fatalf("mock post counted: %d/%d, %v", again.Posts, again.Published, err)
	}
	// Simulated numbers never mix with real ones.
	filter.Simulated = true
	if sum, err = reports.Overview(context.Background(), filter); err != nil || sum.Metrics["likes"] != nil {
		t.Fatalf("simulated view shows real likes: %v", err)
	}
}

func TestBestTimes(t *testing.T) {
	f := newFx(t)
	f.now = time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC)
	a := f.Account(t, f.brand, social.Facebook, "live")
	reports := &analytics.Reports{Pool: f.Pool, Now: func() time.Time { return f.now }}
	best := func() analytics.BestTimes {
		b, err := reports.Best(context.Background(), analytics.Filter{WorkspaceID: f.WorkspaceID}, 90)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	add := func(account store.SocialAccount, day, hour int, likes int) uuid.UUID {
		at := time.Date(2026, 11, day, hour, 0, 0, 0, time.FixedZone("ICT", 7*3600))
		id := f.published(t, account, f.now.Sub(at))
		f.snapshot(t, id, at.AddDate(0, 0, 7).Format(time.DateOnly), likes, nil)
		return id
	}
	// 2 November 2026 is a Monday. Five posts in each of Monday 09-12 (quiet), Monday 18-21 (good) and Tuesday 12-15.
	// Most posts get no likes, so the account's median is 0.
	for i := range 6 {
		day := 2 + 7*(i%3)
		add(a, day, 9, 0)
		add(a, day, 19, 10)
		add(a, day+1, 13, 0)
	}
	// 18 distinct posts is below the threshold of 20.
	got := best()
	if got.Enough || got.Posts != 18 || got.MessageCode != "not_enough_data" {
		t.Fatalf("got %+v", got)
	}
	add(a, 2, 19, 10)
	add(a, 9, 9, 0)
	// A two-day-old post is ignored however well it does.
	recent := f.published(t, a, 48*time.Hour)
	f.snapshot(t, recent, "2026-12-19", 10000, nil)
	got = best()
	if !got.Enough || got.Level != "weekday_and_time" || got.Posts != 20 || len(got.Slots) != 3 {
		t.Fatalf("got %+v", got)
	}
	first := got.Slots[0]
	if *first.Weekday != 1 || *first.HourFrom != 18 || first.Score != 11 || first.Posts != 7 {
		t.Fatalf("best slot = weekday %d, hour %d, score %v, posts %d", *first.Weekday, *first.HourFrom, first.Score, first.Posts)
	}
}

func TestBestTimesCountsCrossPostOnce(t *testing.T) {
	f := newFx(t)
	f.now = time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC)
	accounts := []store.SocialAccount{f.Account(t, f.brand, social.Facebook, "live"), f.Account(t, f.brand, social.Threads, "live")}
	for i := range 12 {
		p := f.Post(t, pubtest.PostSpec{Brand: f.brand, Accounts: accounts})
		at := time.Date(2026, 11, 2+i, 9, 0, 0, 0, time.UTC)
		for _, target := range p.Targets {
			f.Exec(t, "UPDATE post_targets SET status = 'PUBLISHED', external_post_id = $2, published_at = $3 WHERE id = $1", target.ID, target.ID.String(), at)
			f.snapshot(t, target.ID, at.AddDate(0, 0, 7).Format(time.DateOnly), 1, nil)
		}
	}
	reports := &analytics.Reports{Pool: f.Pool, Now: func() time.Time { return f.now }}
	got, err := reports.Best(context.Background(), analytics.Filter{WorkspaceID: f.WorkspaceID}, 90)
	if err != nil || got.Posts != 12 || got.Enough {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestExports(t *testing.T) {
	table := analytics.Table{Title: "รายงาน", Headers: []string{"หัวข้อ", "likes", "reach"},
		Rows: [][]any{{"=HYPERLINK(\"http://evil\")", int64(-2), nil}, {"ผู้ปกครองที่นั่งป้ำ <&>", int64(5), int64(9)}}}
	var out bytes.Buffer
	if err := analytics.WriteCSV(&out, table); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "\ufeff") {
		t.Fatal("no byte order mark")
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(out.String(), "\ufeff"))).ReadAll()
	if err != nil || len(rows) != 3 || !strings.HasPrefix(rows[1][0], "'=") || rows[1][1] != "-2" || rows[1][2] != "N/A" || rows[2][0] != "ผู้ปกครองที่นั่งป้ำ <&>" {
		t.Fatalf("csv = %q, %v", rows, err)
	}

	out.Reset()
	if err := analytics.WriteXLSX(&out, table); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := z.Open("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	xml, _ := io.ReadAll(sheet)
	for _, want := range []string{"ผู้ปกครองที่นั่งป้ำ &lt;&amp;&gt;", "<c><v>-2</v></c>", "N/A", `t="inlineStr"`} {
		if !strings.Contains(string(xml), want) {
			t.Errorf("sheet lacks %q", want)
		}
	}
	if strings.Contains(string(xml), "<f>") {
		t.Error("formula in sheet")
	}

	out.Reset()
	long := [][]any{}
	for range 80 {
		long = append(long, []any{"2026-12-01", "แบรนด์", "บัญชี", "facebook", "feed", "", strings.Repeat("น้ำใจที่ยิ่งใหญ่ ", 20), "", ""})
	}
	if err := analytics.WritePDF(&out, analytics.Table{Title: "รายงาน", Rows: long}); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out.Bytes(), []byte("%PDF-1.7")) || !bytes.HasSuffix(out.Bytes(), []byte("%%EOF\n")) || !bytes.Contains(out.Bytes(), []byte("/Count 3")) {
		t.Fatalf("pdf of %d bytes", out.Len())
	}
}

func TestRoutesRespectBrands(t *testing.T) {
	var reports analytics.Reports
	env := apitest.New(t, func(e *apitest.Env, m apitest.Mounts) {
		reports.Pool = e.Pool
		reports.Routes(m.WS)
	})
	o := env.NewOwner("owner@example.com", nil)
	for _, path := range []string{"overview", "compare?by=campaign", "top-posts", "best-times", "accounts", "usage", "export?format=csv", "export?format=xlsx", "export?format=pdf"} {
		o.C.Do(http.MethodGet, apitest.WS(o.WS, "/analytics/"+path), nil).Expect(http.StatusOK)
	}
	for _, path := range []string{"overview?from=x", "overview?from=2020-01-01&to=2026-01-01", "top-posts?metric=nope", "export?format=doc", "compare?by=x"} {
		o.C.Do(http.MethodGet, apitest.WS(o.WS, "/analytics/"+path), nil).Expect(http.StatusUnprocessableEntity)
	}
	// Headings follow the viewer (the test user reads Thai); keys do not change.
	csvOf := func(query string) string {
		return string(o.C.Do(http.MethodGet, apitest.WS(o.WS, "/analytics/export?format=csv"+query), nil).Expect(http.StatusOK).Body)
	}
	if !strings.Contains(csvOf(""), "แบรนด์") || !strings.Contains(csvOf("&headings=keys"), "published_at,brand,account") {
		t.Fatalf("headings: %q / %q", csvOf(""), csvOf("&headings=keys"))
	}
	if best := string(o.C.Do(http.MethodGet, apitest.WS(o.WS, "/analytics/best-times"), nil).Expect(http.StatusOK).Body); !strings.Contains(best, "ข้อมูลยังไม่พอ") {
		t.Fatalf("best times = %s", best)
	}
	o.C.Do(http.MethodGet, apitest.WS(o.WS, "/analytics/export?format=csv&headings=x"), nil).Expect(http.StatusUnprocessableEntity)
	o.C.Do(http.MethodGet, apitest.WS(o.WS, "/analytics/posts/"+uuid.NewString()), nil).Expect(http.StatusNotFound)
	// A member of one brand cannot ask for another.
	member := env.User("viewer@example.com", "v")
	env.Member(o.WS, member, "analyst", []uuid.UUID{o.BrandA})
	env.As(member).Do(http.MethodGet, apitest.WS(o.WS, "/analytics/overview?brand_id="+o.BrandB.String()), nil).Expect(http.StatusNotFound)
	env.As(member).Do(http.MethodGet, apitest.WS(o.WS, "/analytics/overview?brand_id="+o.BrandA.String()), nil).Expect(http.StatusOK)
}
