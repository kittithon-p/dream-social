package locales

import "encoding/json"

// Reason turns a status reason into its stored columns: the English text plus code and parameters when reason is a
// statusReasons code, else the text alone (a person's or a platform's own words).
func Reason(reason string, params map[string]any) (text, code *string, raw []byte) {
	if reason == "" {
		return nil, nil, nil
	}
	if !Has("statusReasons", reason) {
		return &reason, nil, nil
	}
	if len(params) > 0 {
		raw, _ = json.Marshal(params)
	}
	english := English("statusReasons", reason, params)
	return &english, &reason, raw
}

// ReasonText is the English text of a status reason code, or the reason itself when it is free text.
func ReasonText(reason string) string {
	if Has("statusReasons", reason) {
		return English("statusReasons", reason, nil)
	}
	return reason
}
