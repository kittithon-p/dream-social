package adapterkit

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// The composer reads the same file (apps/web/tests/target-options.test.ts): a time it does not see would make a video
// public although the page says private.
func TestOptTime(t *testing.T) {
	raw, err := os.ReadFile("testdata/times.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Value any        `json:"value"`
		At    *time.Time `json:"at"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("no cases")
	}
	for _, c := range cases {
		at, ok := OptTime(map[string]any{"at": c.Value}, "at")
		if ok != (c.At != nil) || (ok && !at.Truncate(time.Millisecond).Equal(*c.At)) {
			t.Errorf("%v: %v %v, want %v", c.Value, at, ok, c.At)
		}
	}
}
