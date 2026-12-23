package notify_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

type page struct {
	Data []struct {
		ID    uuid.UUID `json:"id"`
		Kind  string    `json:"kind"`
		Title string    `json:"title"`
	} `json:"data"`
	Unread int        `json:"unread_count"`
	Next   *uuid.UUID `json:"next_cursor"`
}

// What a person switches off is not shown or mailed; what cannot be switched off stays; the list pages and filters.
func TestPreferencesAndPaging(t *testing.T) {
	e := newDigestEnv(t)
	ws := func(p string) string { return apitest.WS(e.o.WS, p) }
	e.o.C.Do("PUT", ws("/notification-preferences"), map[string]any{"kinds": []map[string]any{{"kind": "emergency_stop", "in_app": false, "email": "off"}}}).ExpectErr(422, "preference_locked")
	e.o.C.Do("PUT", ws("/notification-preferences"), map[string]any{"kinds": []map[string]any{{"kind": "queue", "in_app": false, "email": "off"}, {"kind": "account", "in_app": true, "email": "off"}},
		"digest": map[string]any{"hour": 6}}).Expect(200)
	prefs := apitest.Data[struct {
		Digest struct {
			Hour    int  `json:"hour"`
			Enabled bool `json:"enabled"`
		} `json:"digest"`
		Kinds []struct {
			Kind  string `json:"kind"`
			Email string `json:"email"`
		} `json:"kinds"`
	}](e.o.C.Do("GET", ws("/notification-preferences"), nil).Expect(200))
	if prefs.Digest.Hour != 6 || !prefs.Digest.Enabled || len(prefs.Kinds) != 12 {
		t.Fatalf("%+v", prefs)
	}
	before := len(e.mails())
	e.notice(uuid.Nil, "queue_paused_long", e.o.UserID, "2030-01-01T00:00:01Z")    // switched off
	e.notice(uuid.Nil, "account_disconnected", e.o.UserID, "2030-01-01T00:00:02Z") // no mail
	e.notice(uuid.Nil, "emergency_stop", e.o.UserID, "2030-01-01T00:00:03Z")       // locked: always
	e.notice(e.o.BrandA, "posts_overdue", e.o.UserID, "2030-01-01T00:00:04Z")
	if got := len(e.mails()) - before; got != 2 {
		t.Fatal("mails", got)
	}
	list := func(q string) page {
		var p page
		if err := json.Unmarshal(e.o.C.Do("GET", ws("/notifications"+q), nil).Expect(200).Body, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	first := list("?limit=2")
	if len(first.Data) != 2 || first.Data[0].Kind != "decision_needed" || first.Unread != 3 || first.Next == nil {
		t.Fatalf("%+v", first)
	}
	if rest := list("?limit=2&before=" + first.Next.String()); len(rest.Data) != 1 || rest.Next != nil || rest.Data[0].Kind != "account" {
		t.Fatalf("%+v", rest)
	}
	if got := list("?kind=emergency_stop"); len(got.Data) != 1 {
		t.Fatalf("%+v", got)
	}
	if got := list("?brand_id=" + e.o.BrandA.String()); len(got.Data) != 1 {
		t.Fatalf("%+v", got)
	}
	e.o.C.Do("POST", ws("/notifications/read"), nil).Expect(200)
	if got := list("?unread=true"); len(got.Data) != 0 || got.Unread != 0 {
		t.Fatalf("%+v", got)
	}
}
