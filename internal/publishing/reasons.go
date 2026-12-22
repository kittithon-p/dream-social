package publishing

import (
	"encoding/json"

	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

const reasonNamespace = "statusReasons"

func statusKnown(code string) bool { return locales.Has(reasonNamespace, code) }

// statusText is the English text of a status reason code.
func statusText(code string, params map[string]any) string {
	return locales.English(reasonNamespace, code, params)
}

// reasonColumns turns a status reason into its stored columns: the English text plus code and parameters when reason
// is a known code, else the text alone (a person's or platform's own words).
func reasonColumns(reason string, params map[string]any) (text, code *string, raw []byte) {
	if reason == "" {
		return nil, nil, nil
	}
	if !statusKnown(reason) {
		return &reason, nil, nil
	}
	if len(params) > 0 {
		raw, _ = json.Marshal(params)
	}
	english := statusText(reason, params)
	return &english, &reason, raw
}

// pauseReason is the reason of a target held by a queue pause, with the person's note when there is one.
func pauseReason(code string, p store.QueuePause) (string, map[string]any) {
	if code != scheduling.CodeAccountPaused && code != scheduling.CodeEmergencyStop {
		code = scheduling.CodeQueuePaused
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
