package mcpserver

import "encoding/json"

// rawData returns bridged result data as raw JSON.
func rawData(v any) (json.RawMessage, bool) {
	switch d := v.(type) {
	case json.RawMessage:
		return d, true
	case secret:
		return d.RawMessage, true
	}
	return nil, false
}
