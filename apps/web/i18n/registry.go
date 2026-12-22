// Package i18nfiles embeds the translation files shared by the web app and the server. They live here because the web
// image is built from apps/web alone.
package i18nfiles

import "embed"

// FS holds registry.json (every supported interface language) and server/<code>.json (the messages only the server
// renders: notifications and e-mail).
//
//go:embed registry.json server/*.json messages/*.json
var FS embed.FS

// Vectors are formatting examples both the web and the server formatter are tested with.
//
//go:embed format-vectors.json
var Vectors embed.FS
