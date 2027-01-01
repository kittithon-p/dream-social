package tcas_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

func TestProgramListCanBeReadToItsEnd(t *testing.T) {
	f := setup(t, nil)
	if _, err := f.env.Pool.Exec(context.Background(), `INSERT INTO tcas_programs (workspace_id, brand_id, university, tcas_year, tcas_round, announcement_url)
		SELECT $1, $2, 'university ' || g, 2570, '1', 'https://example.com/' || g FROM generate_series(1, 101) g`, f.o.WS, f.o.BrandA); err != nil {
		t.Fatal(err)
	}
	type page struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		NextCursor *string `json:"next_cursor"`
	}
	get := func(query string) (p page) {
		r := f.o.C.Do("GET", apitest.WS(f.o.WS, "/tcas/programs")+query, nil).Expect(200)
		if err := json.Unmarshal(r.Body, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	first := get("")
	if len(first.Data) != 100 || first.NextCursor == nil {
		t.Fatalf("first page: %d rows, next_cursor %v, want 100 and a cursor", len(first.Data), first.NextCursor)
	}
	second := get("?cursor=" + *first.NextCursor)
	if len(second.Data) != 1 || second.NextCursor != nil || second.Data[0].ID == first.Data[99].ID {
		t.Fatalf("second page: %+v, next_cursor %v, want the one row left", second.Data, second.NextCursor)
	}
}
