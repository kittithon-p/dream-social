package config

import (
	"os"
	"regexp"
	"testing"
)

// Docker Compose reads "KEY=   # text" as the value "# text", so a comment behind an empty value breaks the stack.
func TestEnvExampleHasNoInlineComments(t *testing.T) {
	b, err := os.ReadFile("../../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	if m := regexp.MustCompile(`(?m)^[A-Z][A-Z0-9_]*=.*[ \t]#.*$`).FindAllString(string(b), -1); len(m) > 0 {
		t.Fatalf("put comments on their own line: %q", m)
	}
}
