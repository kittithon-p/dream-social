package config

import (
	"strings"
	"testing"
)

// Behind Cloudflare the header holds more than one address. Every service gets only the one of the visitor: the web
// server too, because it reads the API for the person whose page it draws and passes the address on.
func TestCaddyPassesOnTheVisitorOnEveryRoute(t *testing.T) {
	lines := strings.Split(readRepoFile(t, "infrastructure/deployment/Caddyfile"), "\n")
	routes := 0
	for i, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), "reverse_proxy ") {
			continue
		}
		routes++
		found := false
		if strings.HasSuffix(line, " {") {
			for _, option := range lines[i+1:] {
				option = strings.TrimSpace(option)
				if option == "}" {
					break
				}
				found = found || option == "header_up X-Forwarded-For {client_ip}"
			}
		}
		if !found {
			t.Errorf("Caddyfile:%d: %q does not pass on the address of the visitor", i+1, strings.TrimSpace(line))
		}
	}
	if routes < 7 {
		t.Errorf("found %d routes, expected at least 7", routes)
	}
}
