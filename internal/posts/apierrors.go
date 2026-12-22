package posts

import (
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
)

// codedError is an API error whose text clients take from errors.codes in the web dictionary; message is English.
func codedError(status int, code string, params map[string]any) *httpx.Error {
	return &httpx.Error{Status: status, Code: code, Message: locales.English("errors.codes", code, params), Params: params}
}
