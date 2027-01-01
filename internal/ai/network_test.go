package ai

import (
	"strings"
	"testing"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// A channel that reaches a network through another service is written for as that network.
func TestTheModelIsToldTheNetworkNotTheChannel(t *testing.T) {
	p := buildPrompt(workspace.AISettings{}, taskSpec{instruction: "do"}, Request{Platform: social.BufferIG})
	if !strings.Contains(p.User, "\nPlatform: instagram") || strings.Contains(p.User, "buffer") {
		t.Fatalf("prompt = %s", p.User)
	}
}
