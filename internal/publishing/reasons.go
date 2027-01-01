package publishing

import (
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/buffer"
	"github.com/kittithon-p/dream-social/internal/store"
)

const reasonNamespace = "statusReasons"

// adapterReasons are the adapter error codes that have their own status reason. The list is explicit because adapter
// codes and status reasons are separate sets of names: "publish_failed" from an adapter carries the platform's words.
var adapterReasons = map[string]bool{"preview_image_required": true,
	buffer.CodeQueuePaused: true, buffer.CodeDailyLimit: true, buffer.CodeNotAutomatic: true}

// detailReasons are the adapter codes whose own status reason also shows the platform's words.
var detailReasons = map[string]bool{buffer.CodePostFailed: true}

// accountReasons are the adapter codes that say why an account must be connected again. The account and the post then
// carry that code instead of the general "access expired", which would not tell what to do.
var accountReasons = map[string]bool{buffer.CodeKeyRefused: true, buffer.CodeKeyScope: true, buffer.CodeChannelLost: true}

func statusKnown(code string) bool { return locales.Has(reasonNamespace, code) }

// statusText is the English text of a status reason code.
func statusText(code string, params map[string]any) string {
	return locales.English(reasonNamespace, code, params)
}

// reasonColumns turns a status reason into its stored columns.
func reasonColumns(reason string, params map[string]any) (text, code *string, raw []byte) {
	return locales.Reason(reason, params)
}

// pauseReason is the reason of a target held by a queue pause, with the person's note when there is one.
func pauseReason(code string, p store.QueuePause) (string, map[string]any) {
	if code != scheduling.CodeAccountPaused && code != scheduling.CodeEmergencyStop {
		code = scheduling.CodeQueuePaused
	}
	// A pause made by the health check carries a marker, not a note of a person.
	if p.PausedByType == "system" && p.Reason == healthPauseReason {
		return "account_unhealthy", nil
	}
	if p.PausedByType == "system" && p.Reason == "brand_archived" {
		return msgBrandInactive, nil
	}
	if p.Reason == "" {
		return code, nil
	}
	return code + "_note", map[string]any{"note": p.Reason}
}

// mediaError is a media problem found while building the request; its status reason keeps our own code.
func (r *run) mediaError(kind social.ErrorKind, code, reason string, params map[string]any, err error) *social.Error {
	r.failReason, r.failParams = reason, params
	return &social.Error{Kind: kind, Code: code, Message: statusText(reason, params), Err: err}
}
