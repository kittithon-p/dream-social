package analytics

import (
	"testing"
	"time"
)

func TestLocation(t *testing.T) {
	a := location("Asia/Bangkok")
	if a.String() != "Asia/Bangkok" || location("Asia/Bangkok") != a {
		t.Fatalf("not kept: %v", a)
	}
	if location("Not/AZone") != time.UTC {
		t.Fatal("an unknown zone is UTC")
	}
	if got := day(time.Date(2026, 1, 1, 20, 0, 0, 0, time.UTC), "Asia/Bangkok"); got.Day() != 2 {
		t.Fatalf("day = %v", got)
	}
}
