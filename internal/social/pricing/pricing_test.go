package pricing

import "testing"

func TestCostAndOverrides(t *testing.T) {
	if c := Default().Cost("x", "post_create_with_url", 1); c == nil || *c != 200_000 {
		t.Fatal("default price")
	}
	if Default().Cost("x", "media_upload", 1) != nil || Default().Cost("tiktok", "post_create", 1) != nil {
		t.Fatal("an unpublished price must be unknown")
	}
	table, err := Parse(" x.read=0.001, x.media_upload=0.002,x.delete=unknown ")
	if err != nil {
		t.Fatal(err)
	}
	if *table.Cost("x", "read", 3) != 3000 || *table.Cost("x", "media_upload", 1) != 2000 || table.Cost("x", "delete", 1) != nil {
		t.Fatalf("%v", table)
	}
	for _, bad := range []string{"x=1", "x.read", "x.read=-1", "x.read=abc"} {
		if _, err := Parse(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}
