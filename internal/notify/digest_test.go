package notify_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/mail"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/store"
)

type digestEnv struct {
	*apitest.Env
	t *testing.T
	n *notify.Notifier
	o apitest.Owner
}

func newDigestEnv(t *testing.T) *digestEnv {
	e := &digestEnv{t: t}
	e.Env = apitest.New(t, func(env *apitest.Env, m apitest.Mounts) {
		e.n = notify.New(env.Pool, env.Keys, "https://social.example", true)
		e.n.Routes(m.WS)
		e.n.PublicRoutes(m.Root)
	})
	e.o = e.NewOwner("owner@example.com", nil)
	// Confirmed, signed in recently, in Bangkok, reading English.
	e.exec("UPDATE users SET email_verified_at = now(), last_login_at = '2030-02-01', timezone = 'Asia/Bangkok', locale = 'en'")
	return e
}

func (e *digestEnv) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.Pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatal(sql, ": ", err)
	}
}

// mails opens the queued e-mails.
func (e *digestEnv) mails() []mail.Message {
	e.t.Helper()
	rows, err := e.Pool.Query(context.Background(), "SELECT payload FROM outbox_events WHERE topic = $1 ORDER BY created_at, id", outbox.TopicEmailSend)
	if err != nil {
		e.t.Fatal(err)
	}
	var out []mail.Message
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			e.t.Fatal(err)
		}
		m, err := outbox.DecodeEmail(e.Keys, raw)
		if err != nil {
			e.t.Fatal(err)
		}
		out = append(out, m)
	}
	return out
}

func (e *digestEnv) send(at string) {
	e.t.Helper()
	now, err := time.Parse(time.RFC3339, at)
	if err != nil {
		e.t.Fatal(err)
	}
	if err := e.n.SendDigests(context.Background(), now); err != nil {
		e.t.Fatal(err)
	}
}

func (e *digestEnv) notice(brand uuid.UUID, code string, user uuid.UUID, at string) {
	e.t.Helper()
	var b *uuid.UUID
	if brand != uuid.Nil {
		b = &brand
	}
	if _, err := e.n.Send(context.Background(), store.New(e.Pool), notify.Message{WorkspaceID: e.o.WS, BrandID: b, Type: "system", Code: code,
		Params: map[string]any{"count": 2, "name": "x", "detail": ""}}, []uuid.UUID{user}); err != nil {
		e.t.Fatal(err)
	}
	e.exec("UPDATE notifications SET created_at = $1 WHERE created_at > now() - interval '1 minute'", at)
}

// Nothing to say means no mail; with something there is exactly one a day, also when the job runs again, late, or the
// person's time zone changes.
func TestDigestOncePerLocalDay(t *testing.T) {
	e := newDigestEnv(t)
	e.send("2030-03-01T01:05:00Z") // 08:05 in Bangkok
	if got := e.mails(); len(got) != 0 {
		t.Fatal("mailed with nothing to say", got)
	}
	e.notice(uuid.Nil, "queue_paused_long", e.o.UserID, "2030-03-01T12:00:00Z")
	e.send("2030-03-02T00:55:00Z") // 07:55: not yet
	if len(e.mails()) != 0 {
		t.Fatal("before the hour")
	}
	for _, at := range []string{"2030-03-02T01:00:00Z", "2030-03-02T01:05:00Z", "2030-03-02T09:00:00Z"} {
		e.send(at)
	}
	mails := e.mails()
	if len(mails) != 1 {
		t.Fatal("mails", len(mails))
	}
	m := mails[0]
	if m.To != "owner@example.com" || !strings.Contains(m.Subject, "Daily summary for") || !strings.Contains(m.Body, "You get this daily summary because") ||
		!strings.Contains(m.Body, "https://social.example/unsubscribe?t=") || m.Headers["List-Unsubscribe-Post"] != "List-Unsubscribe=One-Click" ||
		!strings.HasPrefix(m.Headers["List-Unsubscribe"], "<https://social.example/api/v1/unsubscribe?t=") {
		t.Fatalf("%+v", m)
	}
	// The zone moves east: the next local day has begun, but the last digest is not 20 hours old.
	e.exec("UPDATE users SET timezone = 'Pacific/Auckland'")
	e.notice(uuid.Nil, "queue_paused_long", e.o.UserID, "2030-03-02T02:00:00Z")
	e.send("2030-03-02T20:00:00Z") // 09:00 on 3 March in Auckland, 19 hours after the first
	if len(e.mails()) != 1 {
		t.Fatal("two within 20 hours")
	}
	e.send("2030-03-02T21:30:00Z")
	if got := e.mails(); len(got) != 2 || strings.Contains(got[1].Body, "You get this daily summary because") {
		t.Fatal("second digest", len(got))
	}
}

// The link switches the digest off without signing in; a made-up or altered one does nothing; opening changes nothing.
func TestDigestUnsubscribe(t *testing.T) {
	e := newDigestEnv(t)
	e.notice(uuid.Nil, "queue_paused_long", e.o.UserID, "2030-03-01T12:00:00Z")
	e.send("2030-03-02T01:00:00Z")
	link := strings.Trim(e.mails()[0].Headers["List-Unsubscribe"], "<>")
	path := strings.TrimPrefix(link, "https://social.example")
	token := path[strings.Index(path, "=")+1:]
	anon := func(method, path string, body []byte, headers map[string]string) apitest.Resp {
		return e.Raw(method, e.URL+path, body, headers)
	}
	if got := anon(http.MethodGet, path, nil, nil); got.Status == http.StatusOK {
		t.Fatal("following the link must change nothing")
	}
	anon(http.MethodPost, "/api/v1/unsubscribe?t="+token[:len(token)-2]+"AA", nil, nil).Expect(404)
	anon(http.MethodPost, "/api/v1/unsubscribe?t=nonsense", nil, nil).Expect(404)
	// What a mail client sends for one-click.
	anon(http.MethodPost, path, []byte("List-Unsubscribe=One-Click"), map[string]string{"Content-Type": "application/x-www-form-urlencoded"}).Expect(200)
	e.notice(uuid.Nil, "queue_paused_long", e.o.UserID, "2030-03-02T12:00:00Z")
	e.send("2030-03-03T01:00:00Z")
	if len(e.mails()) != 1 {
		t.Fatal("still mailed after unsubscribing")
	}
}

// Only brands the person may see appear, and only confirmed, recently active people get a digest.
func TestDigestBrandsAndRecipients(t *testing.T) {
	e := newDigestEnv(t)
	ed := e.User("editor@example.com", "Editor")
	e.Member(e.o.WS, ed, apitest.RoleManager, []uuid.UUID{e.o.BrandB})
	e.exec("UPDATE users SET email_verified_at = now(), last_login_at = '2030-02-01', timezone = 'UTC', locale = 'en' WHERE email = 'editor@example.com'")
	e.exec("UPDATE users SET email_verified_at = NULL WHERE email = 'owner@example.com'")
	// A post of each brand goes out today.
	for brand, title := range map[uuid.UUID]string{e.o.BrandA: "SECRET-A", e.o.BrandB: "VISIBLE-B"} {
		e.exec(`WITH a AS (INSERT INTO social_accounts (workspace_id, brand_id, provider, external_account_id, display_name) VALUES ($1, $2, 'mock', $3, 'x') RETURNING id),
			p AS (INSERT INTO posts (workspace_id, brand_id, title, status, source, created_by_type) VALUES ($1, $2, $3, 'SCHEDULED', 'manual', 'user') RETURNING id),
			v AS (INSERT INTO post_versions (workspace_id, brand_id, post_id, version_no, caption, content_hash, created_by_type) SELECT $1, $2, id, 1, 'c', 'h', 'user' FROM p RETURNING id, post_id)
			INSERT INTO post_targets (workspace_id, brand_id, post_id, post_version_id, social_account_id, provider, content_format, status, scheduled_at)
			SELECT $1, $2, v.post_id, v.id, a.id, 'mock', 'feed', 'SCHEDULED', '2030-03-02T15:00:00Z' FROM a, v`, e.o.WS, brand, title)
	}
	e.notice(e.o.BrandA, "queue_paused_long", e.o.UserID, "2030-03-01T12:00:00Z")
	e.send("2030-03-02T08:00:00Z")
	mails := e.mails()
	if len(mails) != 1 || mails[0].To != "editor@example.com" || !strings.Contains(mails[0].Body, "VISIBLE-B") || strings.Contains(mails[0].Body, "SECRET-A") {
		t.Fatalf("%+v", mails)
	}
	// Not signed in for more than 60 days.
	e.send("2030-06-02T08:00:00Z")
	if len(e.mails()) != 1 {
		t.Fatal("mailed a sleeping account")
	}
}
