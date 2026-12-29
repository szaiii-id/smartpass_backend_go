// Package migrations embeds SQL migration files so the API can migrate the
// database without relying on an external CLI.
package migrations

import "embed"

// FS contains all versioned migration files.
//
//go:embed *.sql
var FS embed.FS
