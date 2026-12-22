package auth

import (
	"net/http"
	"strings"
)

// TimezoneHeader carries the browser's IANA time zone (the web client sends it with sign-up requests).
const TimezoneHeader = "X-Timezone"

// clientPreferences picks the time zone and language of a new account: the browser's when it sends valid ones, else
// the given fallbacks (the inviting workspace's, or UTC and English).
func clientPreferences(r *http.Request, fallbackZone, fallbackLocale string) (zone, locale string) {
	zone, locale = fallbackZone, fallbackLocale
	if tz := r.Header.Get(TimezoneHeader); tz != "" && ValidTimezone(tz) {
		zone = tz
	}
	if zone == "" {
		zone = "UTC"
	}
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		tag, _, _ := strings.Cut(strings.TrimSpace(part), ";")
		primary, _, _ := strings.Cut(strings.ToLower(tag), "-")
		if primary == "th" || primary == "en" {
			return zone, primary
		}
	}
	if locale == "" {
		locale = "en"
	}
	return zone, locale
}
