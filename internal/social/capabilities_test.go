package social

import "testing"

func TestEmbeddedMatrixIsValid(t *testing.T) {
	m, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Platforms) != 14 {
		t.Fatalf("platforms = %d, want the 13 of master prompt §6.3 and buffer_ig", len(m.Platforms))
	}
	for _, p := range []string{"facebook", "instagram", "threads", "x", "tiktok", "youtube", "youtube_shorts", "linkedin", "pinterest", "line_oa", "google_business", "bluesky", "mastodon", "buffer_ig"} {
		if _, ok := m.Platforms[p]; !ok {
			t.Errorf("missing platform %s", p)
		}
	}
}

// Spot-check facts from the official-docs research so a careless matrix edit is caught.
func TestKnownPlatformLimits(t *testing.T) {
	m, _ := Load()
	for _, tc := range []struct{ platform, capability, notStatus string }{
		{"tiktok", "edit", Supported},
		{"threads", "edit", Supported},
		{"line_oa", "delete", Supported},
		{"instagram", "native_schedule", Supported},
	} {
		c, ok := m.Capability(tc.platform, tc.capability)
		if !ok || c.Status == tc.notStatus {
			t.Errorf("%s.%s = %+v; expected a disabled feature with a Thai reason", tc.platform, tc.capability, c)
		}
	}
	if c, _ := m.Capability("facebook", "text"); !c.Enabled() {
		t.Error("facebook text publishing should be supported")
	}
}
