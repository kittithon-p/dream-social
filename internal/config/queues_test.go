package config

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestWorkerQueues(t *testing.T) {
	read := func(v string) (map[string]int, error) {
		r := reader{getenv: func(string) string { return v }}
		q := r.queues("WORKER_QUEUES")
		if len(r.errs) > 0 {
			return q, r.errs[0]
		}
		return q, nil
	}
	all, err := read("")
	if err != nil || !slices.Equal(slices.Sorted(maps.Keys(all)), []string{"critical", "default", "low", "media", "webhooks"}) {
		t.Fatalf("default = %v %v", all, err)
	}
	if q, err := read("media"); err != nil || len(q) != 1 || q["media"] == 0 {
		t.Fatalf("media only = %v %v", q, err)
	}
	if _, err := read("critical,videos"); err == nil || !strings.Contains(err.Error(), `unknown queue "videos"`) {
		t.Fatalf("unknown queue = %v", err)
	}
}
