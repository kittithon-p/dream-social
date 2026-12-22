package auth

import (
	"net/http/httptest"
	"testing"
)

func TestClientPreferences(t *testing.T) {
	for _, c := range []struct{ zone, language, fz, fl, wantZone, wantLocale string }{
		{"Europe/Copenhagen", "da-DK,da;q=0.9,en;q=0.8", "UTC", "en", "Europe/Copenhagen", "en"},
		{"Asia/Bangkok", "th-TH,th;q=0.9", "UTC", "en", "Asia/Bangkok", "th"},
		{"Not/AZone", "da", "America/Lima", "th", "America/Lima", "th"},
		{"Europe/Paris", "da, th;q=0.8", "UTC", "en", "Europe/Paris", "th"}, // a language the app does not have
		{"", "", "", "", "UTC", "en"},
	} {
		r := httptest.NewRequest("POST", "/", nil)
		r.Header.Set(TimezoneHeader, c.zone)
		r.Header.Set("Accept-Language", c.language)
		if zone, locale := clientPreferences(r, c.fz, c.fl); zone != c.wantZone || locale != c.wantLocale {
			t.Errorf("%+v = %s %s", c, zone, locale)
		}
	}
}
