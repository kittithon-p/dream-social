package publishing

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/scheduling"
)

// API errors carry a code and parameters; the text people read is errors.codes in the web dictionary, and message is
// its English rendering.

func apiError(status int, code string, kv ...string) *httpx.Error {
	var params map[string]any
	for i := 0; i+1 < len(kv); i += 2 {
		if params == nil {
			params = map[string]any{}
		}
		params[kv[i]] = kv[i+1]
	}
	return &httpx.Error{Status: status, Code: code, Message: locales.English("errors.codes", code, params), Params: params}
}

func conflict(code string, kv ...string) *httpx.Error {
	return apiError(http.StatusConflict, code, kv...)
}

func unprocessable(code string, kv ...string) *httpx.Error {
	return apiError(http.StatusUnprocessableEntity, code, kv...)
}

func invalidState(reason string, kv ...string) *httpx.Error {
	return conflict(ErrCodeInvalidState, append([]string{"reason", reason}, kv...)...)
}

// targetViolation is one broken posting rule of one target, as listed in a rule violation error.
type targetViolation struct {
	TargetID uuid.UUID      `json:"target_id"`
	Account  string         `json:"account,omitempty"`
	Code     string         `json:"code"`
	Params   map[string]any `json:"params,omitempty"`
}

func targetViolations(targetID uuid.UUID, account string, vs []scheduling.Violation) []targetViolation {
	out := make([]targetViolation, len(vs))
	for i, v := range vs {
		out[i] = targetViolation{TargetID: targetID, Account: account, Code: v.Code, Params: v.Params}
	}
	return out
}

func ruleViolation(messages []string, details map[string]string, violations []targetViolation) *httpx.Error {
	return &httpx.Error{Status: http.StatusUnprocessableEntity, Code: ErrCodeRuleViolation, Message: "posting rules: " + strings.Join(messages, "; "),
		Details: details, Params: map[string]any{"violations": violations}}
}
