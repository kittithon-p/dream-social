package auth

import (
	"net/http"

	"github.com/kittithon-p/dream-social/internal/locales"
)

// TimezoneHeader carries the browser's IANA time zone (the web client sends it with sign-up requests).
const TimezoneHeader = "X-Timezone"

// clientPreferences picks the time zone and language of a new account: the browser's when it sends valid ones, else
// the given fallbacks (the inviting workspace's, or UTC and English).
func clientPreferences(r *http.Request, fallbackZone, fallbackLocale string) (zone, locale string) {
	zone = fallbackZone
	if tz := r.Header.Get(TimezoneHeader); tz != "" && ValidTimezone(tz) {
		zone = tz
	}
	if zone == "" {
		zone = "UTC"
	}
	return zone, locales.FromAcceptLanguage(r.Header.Get("Accept-Language"), fallbackLocale)
}
