package locales_test

import (
	"testing"

	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/social"
)

// Every code the server sends has a text in the dictionary that renders with the parameters the server passes.
func TestServerCodesHaveTexts(t *testing.T) {
	none := []string{}
	codes := map[string]map[string][]string{
		"errors.codes": {"invalid_state": {"reason"}, "invalid_time": {"reason"}, "account_unavailable": {"account"}, "brand_mismatch": none,
			"no_available_slot": {"account"}, "schedule_rule_violation": none, "brand_inactive": none, "not_approved": none, "version_superseded": none,
			"invalid_external_url": none, "approval_required": none, "invalid_status": {"status"}, "nothing_to_cancel": none, "ai_agent_forbidden": none,
			"session_required": none, "already_resumed": none, "url_blocked": none, "preview_failed": none, "version_conflict": none,
			"not_editable": {"status"}, "post_processing": none, "content_invalid": none, "content_changed": {"reason"}},
		"ruleCodes": {"in_past": none, "reels_lead_time": {"minutes"}, "content_expired": none, "content_expires_before_slot": none,
			"blackout": {"from", "to", "zone"}, "holiday": {"date"}, "min_interval": {"minutes"}, "daily_limit": {"limit", "date"},
			"duplicate_content": {"days"}, "account_paused": none, "queue_paused": none, "emergency_stop": none},
		"issueCodes": {"no_targets": none, "content_expired": none, "media_not_ready": {"status"}, "video_required": none,
			"too_many_media": {"max", "count"}, "too_few_media": {"min"}, "too_many_videos": {"max"}, "caption_too_long": {"count", "limit", "method"},
			"too_many_hashtags": {"max", "count"}, "account_needs_reconnect": {"account"}, "capability_not_supported": none, "capability_partial": none},
		"statusReasons": {"content_expired": none, "brand_mismatch": none, "real_publishing_disabled": none, "auth_expired": none, "not_approved": none,
			"version_superseded": none, "post_not_publishable": {"status"}, "account_unavailable": none, "brand_inactive": none, "provider_unavailable": none,
			"credential_missing": none, "reconcile_inconclusive": none, "not_published_resending": none, "first_comment_failed": none,
			"resend_needs_confirmation": none, "resolved_not_published": none, "manual_resend": none, "manual_check": none,
			"token_rejected_refreshing": none, "token_refresh_retry": none, "publish_checking": none, "check_failed_retry": none,
			"not_listed_recheck": none, "retrying": {"attempt", "max"}, "retrying_later": {"detail"}, "retries_exhausted": {"max", "detail"},
			"attempts_exhausted": {"max"}, "publish_failed": {"detail"}, "media_not_ready": none, "media_unavailable": none,
			"media_unavailable_status": {"status"}, "media_storage_missing": none, "queue_paused": none, "queue_paused_note": {"note"},
			"account_paused": none, "account_paused_note": {"note"}, "emergency_stop": none, "emergency_stop_note": {"note"},
			"post_published": none, "post_partially_published": none, "post_failed": none, "reconcile_blocked": {"cause"}, "approval_revoked": {"comment"}, "approval_withdrawn": none, "content_edited": none,
			"content_edited_version": {"version"}, "post_deleted": none, "cancelled_by_user": none, "updated_by_automation": none, "source_changed": none,
			"source_removed": none, "tcas_cancelled": none, "tcas_changed": none, "preview_image_required": none, "deadline_changed": none,
			"approved_late": none, "no_allowed_time": none, "account_unhealthy": none, "overdue_needs_decision": {"hours"}},
	}
	sample := map[string]any{"reason": "x", "account": "A", "status": "FAILED", "minutes": 5, "date": "2027-01-02", "from": "22:00", "to": "07:00",
		"zone": "UTC", "comment": "c", "version": 2, "cause": "auth_expired", "limit": 2, "days": 30, "max": 4, "count": 9, "min": 2, "hours": 24, "method": "runes", "attempt": 1, "detail": "d", "note": "n"}
	for namespace, list := range codes {
		for code, names := range list {
			params := map[string]any{}
			for _, n := range names {
				params[n] = sample[n]
			}
			for _, language := range []string{"en", "th"} {
				if out, ok := locales.Text(language, namespace, code, params, "UTC"); !ok || out == "" {
					t.Errorf("%s: %s.%s does not render with %v", language, namespace, code, names)
				}
			}
		}
	}
	matrix, err := social.Load()
	if err != nil {
		t.Fatal(err)
	}
	for platform, p := range matrix.Platforms {
		for capability, c := range p.Capabilities {
			if c.Status != social.Supported && !locales.Has("capabilityReasons", platform+"."+capability) {
				t.Errorf("no capability reason for %s.%s", platform, capability)
			}
		}
	}
}
