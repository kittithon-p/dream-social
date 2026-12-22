package ai

import (
	"strings"
	"testing"

	"github.com/kittithon-p/dream-social/internal/store"
)

func TestSavedHashtagSetsReachThePrompt(t *testing.T) {
	got := withSavedSets("Two at most.", []store.HashtagSet{{Name: "Launch", Tags: []string{"sale", "new"}}})
	for _, want := range []string{"Two at most.", "Launch: #sale #new"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q lacks %q", got, want)
		}
	}
	if withSavedSets("", nil) != "" || !hashtagTasks["hashtags"] {
		t.Fatal("nothing saved adds nothing")
	}
}
