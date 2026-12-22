package mail

import (
	"strings"
	"testing"
	"time"
)

func TestInvitationNamesCannotCarryLinks(t *testing.T) {
	subject, body := Invitation("en", "see https://evil.example.com/x now", "Win at www.evil.co", "mail me@evil.example 203.0.113.9\nsecond line", "https://app.test/invite?token=t", time.Hour)
	for _, part := range []string{subject, strings.Replace(body, "https://app.test/invite?token=t", "", 1)} {
		for _, bad := range []string{"://", "evil.", "www.", ".com", ".co", "@", "203.0.113.9", "\nsecond"} {
			if strings.Contains(part, bad) {
				t.Errorf("%q still contains %q", part, bad)
			}
		}
	}
	if got := plainName("Acme Co. Ltd. ร้านกาแฟ J. K."); got != "Acme Co. Ltd. ร้านกาแฟ J. K." {
		t.Errorf("an ordinary name was changed: %q", got)
	}
}
