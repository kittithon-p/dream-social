package automation_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kittithon-p/dream-social/internal/automation"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

func TestRunHistoryCanBeReadToItsEnd(t *testing.T) {
	f := setup(t, nil)
	a := f.rule("article_published", nil, draft)
	if _, err := f.env.Pool.Exec(context.Background(), `INSERT INTO automation_runs (workspace_id, automation_id, automation_version, trigger_event, dedupe_key, status)
		SELECT $1, $2, 1, 'article_published', g::text, 'succeeded' FROM generate_series(1, 51) g`, f.o.WS, a.ID); err != nil {
		t.Fatal(err)
	}
	type page struct {
		Data       []automation.RunDTO `json:"data"`
		NextCursor *string             `json:"next_cursor"`
	}
	get := func(query string) (p page) {
		r := f.o.C.Do("GET", apitest.WS(f.o.WS, "/automations/"+a.ID.String()+"/runs")+query, nil).Expect(200)
		if err := json.Unmarshal(r.Body, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	first := get("")
	if len(first.Data) != 50 || first.NextCursor == nil {
		t.Fatalf("first page: %d rows, next_cursor %v, want 50 and a cursor", len(first.Data), first.NextCursor)
	}
	second := get("?cursor=" + *first.NextCursor)
	if len(second.Data) != 1 || second.NextCursor != nil || second.Data[0].ID == first.Data[49].ID {
		t.Fatalf("second page: %+v, next_cursor %v, want the one row left", second.Data, second.NextCursor)
	}
}
