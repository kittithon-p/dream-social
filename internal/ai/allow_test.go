package ai

import "testing"

func TestAllowlist(t *testing.T) {
	a := ParseAllowlist([]string{"ollama", "box.lan:11434", "10.0.0.0/24", "192.168.1.5", " "})
	for host, want := range map[string]bool{"ollama": true, "ollama:11434": true, "box.lan:11434": true, "box.lan:22": false, "10.0.0.7:8080": true,
		"10.0.1.7": false, "192.168.1.5:1234": true, "169.254.169.254": false, "evil.example.com": false, "localhost": false} {
		if got := a.Allows(host); got != want {
			t.Errorf("%s = %v", host, got)
		}
	}
	if ParseAllowlist(nil).Allows("127.0.0.1") {
		t.Error("empty list allows something")
	}
}
