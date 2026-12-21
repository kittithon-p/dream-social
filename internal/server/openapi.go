package server

import (
	"context"
	"net/http"

	"github.com/kittithon-p/dream-social/api"
)

type contextT = context.Context

// serveOpenAPI publishes the OpenAPI 3.1 contract that the web client and contract tests use.
func serveOpenAPI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write(api.OpenAPI)
}
