// Package migrations embeds the Goose SQL migrations so every binary can migrate without extra files.
package migrations

import "embed"

// FS holds every *.sql migration in lexical (= version) order.
//
//go:embed *.sql
var FS embed.FS
