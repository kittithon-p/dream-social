package integrations_test

// Google is a local stub: the token endpoint and values.get. No real Google service is called.

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/integrations"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/store"
)

type sheetStub struct {
	mu     sync.Mutex
	values [][]string
	status int
	asked  []string
	during func() // runs once while the sheet is being read
}

func (g *sheetStub) set(rows ...[]string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.values = rows
}

func (g *sheetStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/token" {
		_ = r.ParseForm()
		if r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" || r.Form.Get("assertion") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"stub-token","token_type":"Bearer","expires_in":3600}`))
		return
	}
	g.asked = append(g.asked, r.Method+" "+r.URL.EscapedPath()+" "+r.Header.Get("Authorization"))
	if g.during != nil {
		g.during()
		g.during = nil
	}
	if g.status != 0 {
		w.WriteHeader(g.status)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"values": g.values})
}

func keyFile(t *testing.T) string {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]string{"type": "service_account", "client_email": "bot@proj.iam.gserviceaccount.com",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), "token_uri": "http://169.254.169.254/steal", "project_id": "proj"})
	return string(raw)
}

var header = []string{"ID", "Title", "Body", "Link", "Until"}

func row(id, title string, more ...string) []string { return append([]string{id, title}, more...) }

type sheetFixture struct {
	*fixture
	stub *sheetStub
	id   string
}

func sheets(t *testing.T) *sheetFixture {
	f := &sheetFixture{fixture: setup(t, map[string]any{"mode": "automatic"}), stub: &sheetStub{}}
	srv := httptest.NewServer(f.stub)
	t.Cleanup(srv.Close)
	f.svc.SheetsURL, f.svc.GoogleTokenURL = srv.URL, srv.URL+"/token"
	f.stub.set(header, row("1", "รับสมัครรอบแรก", "รายละเอียด", "https://example.com/a", "2030-01-31"),
		row("2", "=HYPERLINK(\"https://evil.example\")", "<script>alert(1)</script>"),
		row("3", "bad link", "", "javascript:alert(1)"), row("1", "same key"), row("4", ""), row("5", "bad date", "", "", "tomorrow"))
	return f
}

func (f *sheetFixture) config(accounts ...any) map[string]any {
	return map[string]any{"spreadsheet_id": "https://docs.google.com/spreadsheets/d/1AbCdEfGhIjKlMnOp/edit#gid=0", "range": "Plan", "account_ids": accounts,
		"columns": map[string]string{"key": "ID", "title": "Title", "text": "Body", "url": "Link", "expires_at": "Until"}}
}

func (f *sheetFixture) create(accounts ...any) integrations.DTO {
	f.t.Helper()
	d := apitest.Data[integrations.DTO](f.o.C.Do("POST", apitest.WS(f.o.WS, "/integrations"), map[string]any{"brand_id": f.o.BrandA, "type": "google_sheets",
		"name": "Plan", "config": f.config(accounts...), "credentials": map[string]string{"service_account": keyFile(f.t)}}).Expect(201))
	f.id = d.ID.String()
	return d
}

func (f *sheetFixture) path(suffix string) string {
	return apitest.WS(f.o.WS, "/integrations/"+f.id+suffix)
}

func (f *sheetFixture) poll() {
	f.t.Helper()
	f.o.C.Do("POST", f.path("/sync"), nil).Expect(200)
	f.drain()
}

func (f *sheetFixture) count(table string) string { return f.scalar("SELECT count(*) FROM " + table) }

func TestSheetKeyIsCheckedAndReduced(t *testing.T) {
	f := sheets(t)
	for _, bad := range []string{"", "{}", `{"type":"service_account","client_email":"a@b.c","private_key":"-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----"}`} {
		f.o.C.Do("POST", apitest.WS(f.o.WS, "/integrations"), map[string]any{"brand_id": f.o.BrandA, "type": "google_sheets", "name": "x", "config": f.config(),
			"credentials": map[string]string{"service_account": bad}}).ExpectErr(422, "sheet_key_invalid")
	}
	d := f.create()
	if d.Status != "paused" || d.WebhookPath != "" || !strings.Contains(string(d.Config), "bot@proj.iam.gserviceaccount.com") || strings.Contains(string(d.Config), "PRIVATE") {
		t.Fatalf("created = %+v %s", d, d.Config)
	}
	enc := f.scalar("SELECT credentials_enc FROM integrations")
	plain, err := f.env.Keys.Decrypt(enc, "integration:"+f.id+":credentials")
	if err != nil || strings.Contains(string(plain), "token_uri") || strings.Contains(string(plain), "project_id") || strings.Contains(enc, "PRIVATE") {
		t.Fatalf("stored = %v %s", err, plain)
	}
}

func TestSheetPreviewThenOnlyNewRows(t *testing.T) {
	f := sheets(t)
	f.create(f.account("A"))
	p := apitest.Data[integrations.Preview](f.o.C.Do("POST", f.path("/preview"), nil).Expect(200))
	if p.Total != 6 || p.New != 2 || p.Invalid != 4 || p.DraftsIfImportExisting != 2 || len(p.Missing) != 0 {
		t.Fatalf("preview = %+v", p)
	}
	reasons := []string{}
	for _, r := range p.Rows {
		reasons = append(reasons, r.Reason)
	}
	if got := strings.Join(reasons, ","); got != ",,sheet_row_bad_url,sheet_row_duplicate,sheet_row_no_title,sheet_row_bad_date" {
		t.Fatal(got)
	}
	if f.count("articles") != "0" || f.count("posts") != "0" {
		t.Fatal("the preview wrote something")
	}
	if last := f.stub.asked[len(f.stub.asked)-1]; last != "GET /v4/spreadsheets/1AbCdEfGhIjKlMnOp/values/Plan Bearer stub-token" {
		t.Fatal(last)
	}
	f.o.C.Do("POST", f.path("/sync"), nil).ExpectErr(409, "sync_not_supported")
	f.o.C.Do("PATCH", f.path(""), map[string]any{"status": "active"}).ExpectErr(409, "sheet_activate_required")
	f.o.C.Do("POST", f.path("/activate"), map[string]any{}).Expect(200)
	f.poll()
	if f.count("articles") != "2" || f.count("posts") != "0" || len(f.events) != 0 {
		t.Fatalf("only new: articles %s posts %s events %d", f.count("articles"), f.count("posts"), len(f.events))
	}
	// Cells are text, exactly as typed.
	if got := f.scalar("SELECT title || '|' || body_text FROM articles WHERE external_id = '2'"); got != `=HYPERLINK("https://evil.example")|<script>alert(1)</script>` {
		t.Fatal(got)
	}
	f.stub.set(header, row("1", "รับสมัครรอบแรก (เลื่อน)", "รายละเอียด", "https://example.com/a", "2030-01-31"), row("9", "ใหม่", "ข้อความ"))
	f.poll()
	got := f.scalar("SELECT string_agg(p.status || '|' || v.caption || '|' || p.created_by_type, ';') FROM posts p JOIN post_versions v ON v.id = p.current_version_id")
	if got != "DRAFT|ข้อความ|system" || f.scalar("SELECT revision FROM articles WHERE external_id = '1'") != "2" || len(f.events) != 2 {
		t.Fatalf("posts = %s events = %d", got, len(f.events))
	}
	if n := f.scalar("SELECT count(*) FROM notifications WHERE data->>'code' = 'sheet_imported'"); n != "1" {
		t.Fatal("notifications", n)
	}
	f.poll()
	if f.count("posts") != "1" {
		t.Fatal("imported twice")
	}
}

func TestSheetImportExistingInBatches(t *testing.T) {
	f := sheets(t)
	rows := [][]string{header}
	for i := range 60 {
		rows = append(rows, row(fmt.Sprint(i), fmt.Sprint("หัวข้อ ", i)))
	}
	f.stub.set(rows...)
	f.create(f.account("A"))
	f.o.C.Do("POST", f.path("/activate"), map[string]any{"import_existing": true}).Expect(200)
	f.poll()
	if f.count("posts") != "50" || f.count("articles") != "50" {
		t.Fatal("first batch", f.count("posts"), f.count("articles"))
	}
	f.poll()
	f.poll()
	if f.count("posts") != "60" || len(f.events) != 0 {
		t.Fatal("second batch", f.count("posts"), len(f.events))
	}
	if n := f.scalar("SELECT count(*) FROM notifications WHERE data->>'code' = 'sheet_imported'"); n != "2" {
		t.Fatal("one notification per batch, got", n)
	}
	if f.scalar("SELECT count(*) FROM posts WHERE status <> 'DRAFT'") != "0" || f.count("publishing_jobs") != "0" {
		t.Fatal("something left draft")
	}
}

func TestSheetPausesOnChangedHeaderAndReportsFailures(t *testing.T) {
	f := sheets(t)
	f.create(f.account("A"))
	f.o.C.Do("POST", f.path("/activate"), map[string]any{}).Expect(200)
	f.poll()
	f.stub.status = http.StatusForbidden
	f.poll()
	get := func() integrations.DTO {
		return apitest.Data[integrations.DTO](f.o.C.Do("GET", f.path(""), nil).Expect(200))
	}
	if d := get(); d.Status != "error" || d.ReasonCode != "sheet_access_denied" || d.LastError == nil || !strings.Contains(*d.LastError, "Share the sheet") {
		t.Fatalf("%+v", d)
	}
	f.stub.status = 0
	before := f.count("articles")
	f.stub.set([]string{"ID", "Title", "Body", "Link", "Until", "Extra"}, row("77", "x"))
	f.poll()
	if d := get(); d.Status != "paused" || d.ReasonCode != "sheet_header_changed" || f.count("articles") != before {
		t.Fatalf("%+v", d)
	}
	f.stub.set([]string{"Key", "Title"}, row("77", "x"))
	f.o.C.Do("POST", f.path("/activate"), map[string]any{}).ExpectErr(422, "sheet_column_missing")
	if n := f.scalar("SELECT count(*) FROM notifications WHERE data->>'code' = 'sheet_paused'"); n != "1" {
		t.Fatal(n)
	}
	// Another mapping starts over: paused until previewed and activated.
	cfg := f.config()
	cfg["columns"] = map[string]string{"key": "Key", "title": "Title"}
	f.o.C.Do("PATCH", f.path(""), map[string]any{"config": cfg}).Expect(200)
	f.o.C.Do("PATCH", f.path(""), map[string]any{"status": "active"}).ExpectErr(409, "sheet_activate_required")
	if err := f.svc.PollDue(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// A row without a link gets an address inside the sheet; nothing that leaves the workspace may carry it.
func TestSheetRowWithoutLinkHasNoPublicAddress(t *testing.T) {
	if got := integrations.PublicURL(store.Article{Url: "https://docs.google.com/spreadsheets/d/abc/edit#key=1"}); got != "" {
		t.Fatal(got)
	}
	if got := integrations.PublicURL(store.Article{Url: "https://example.com/a"}); got == "" {
		t.Fatal("a real link is public")
	}
	f := sheets(t)
	f.create(f.account("A"))
	f.stub.set(header, row("1", "หัวข้อ"))
	f.o.C.Do("POST", f.path("/activate"), map[string]any{"import_existing": true}).Expect(200)
	f.poll()
	if got := f.scalar("SELECT v.caption || '|' || COALESCE(v.link_url, '') FROM post_versions v"); strings.Contains(got, "docs.google") || got != "หัวข้อ|" {
		t.Fatal(got)
	}
}

// What a person does while the sheet is being read wins over the poll.
func TestSheetPollDoesNotUndoPauseOrNewMapping(t *testing.T) {
	for name, change := range map[string]func(f *sheetFixture){
		"pause": func(f *sheetFixture) { f.exec("UPDATE integrations SET status = 'paused'") },
		"new settings": func(f *sheetFixture) {
			f.exec("UPDATE integrations SET config = config || '{\"range\":\"Other\"}'::jsonb, last_synced_at = NULL")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := sheets(t)
			f.create(f.account("A"))
			f.o.C.Do("POST", f.path("/activate"), map[string]any{"import_existing": true}).Expect(200)
			f.stub.during = func() { change(f) }
			f.poll()
			if got := f.scalar("SELECT (SELECT count(*) FROM posts)::text || '|' || (last_synced_at IS NULL)::text FROM integrations"); got != "0|true" {
				t.Fatal(got)
			}
		})
	}
}

func TestSheetExpiryBuddhistYearAndTooFar(t *testing.T) {
	f := sheets(t)
	year := time.Now().Year() + 1
	f.stub.set(header, row("1", "พ.ศ.", "", "", strconv.Itoa(year+543)+"-01-31"), row("2", "ไกลเกิน", "", "", strconv.Itoa(year+20)+"-01-31"))
	f.create()
	p := apitest.Data[integrations.Preview](f.o.C.Do("POST", f.path("/preview"), nil).Expect(200))
	if p.New != 1 || p.Rows[0].ExpiresAt == nil || p.Rows[0].ExpiresAt.Year() != year || p.Rows[1].Reason != "sheet_row_bad_date" {
		t.Fatalf("%+v", p.Rows)
	}
}

func TestRSSPollDoesNotUndoPause(t *testing.T) {
	var f *fixture
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		f.exec("UPDATE integrations SET status = 'paused'")
		_, _ = w.Write([]byte(`<rss version="2.0"><channel></channel></rss>`))
	}))
	t.Cleanup(feed.Close)
	f = setup(t, nil)
	f.o.C.Do("POST", apitest.WS(f.o.WS, "/integrations"), map[string]any{"brand_id": f.o.BrandA, "type": "rss", "name": "feed", "base_url": feed.URL}).Expect(201)
	if err := f.svc.PollDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := f.scalar("SELECT status FROM integrations"); got != "paused" {
		t.Fatal(got)
	}
}
