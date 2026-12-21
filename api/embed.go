// Package api embeds the OpenAPI 3.1 contract (api/openapi.yaml), the single source of truth for the REST API.
package api

import _ "embed"

// OpenAPI is the raw YAML document.
//
//go:embed openapi.yaml
var OpenAPI []byte
