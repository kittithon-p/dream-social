package locales

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	i18nfiles "github.com/kittithon-p/dream-social/apps/web/i18n"
)

// The web dictionary (apps/web/i18n/messages) is where the texts of the codes the API returns live. The server reads it
// for the English developer message, the stored fallback text and the details shown inside notifications, so a code
// cannot exist on one side only.

var dictionaries sync.Map // locale code -> map["namespace.key"]string

func dictionary(code string) map[string]string {
	if d, ok := dictionaries.Load(code); ok {
		return d.(map[string]string)
	}
	flat := map[string]string{}
	if raw, err := i18nfiles.FS.ReadFile("messages/" + code + ".json"); err == nil {
		var tree map[string]any
		if err := json.Unmarshal(raw, &tree); err != nil {
			slog.Error("locales: broken dictionary", "locale", code, "err", err)
		}
		flatten("", tree, flat)
	}
	d, _ := dictionaries.LoadOrStore(code, flat)
	return d.(map[string]string)
}

func flatten(prefix string, tree map[string]any, into map[string]string) {
	for k, v := range tree {
		switch x := v.(type) {
		case string:
			into[prefix+k] = x
		case map[string]any:
			flatten(prefix+k+".", x, into)
		}
	}
}

// Has reports whether the English dictionary has a text for namespace.code.
func Has(namespace, code string) bool {
	_, ok := dictionary(Default)[namespace+"."+code]
	return ok
}

// Text renders namespace.code of the web dictionary for a reader, in English where their language cannot.
func Text(locale, namespace, code string, params map[string]any, zone string) (string, bool) {
	key := namespace + "." + code
	lang := Normalize(locale)
	if msg := dictionary(lang)[key]; msg != "" {
		if out, ok := Format(lang, msg, params, zone); ok && out != "" {
			return out, true
		}
	}
	msg, ok := dictionary(Default)[key]
	if !ok {
		return "", false
	}
	return Format(Default, msg, params, zone)
}

// English is the developer-facing text of a code: what API errors carry in "message". An unknown code or a missing
// parameter yields the code itself.
func English(namespace, code string, params map[string]any) string {
	if out, ok := Text(Default, namespace, code, params, "UTC"); ok {
		return out
	}
	if len(params) == 0 {
		return code
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %v", code, params)
	return b.String()
}
