// Package migration embeds the server's goose migrations: one sequence for every module, versioned in one table (dbx.Table).
package migration

import "embed"

// FS holds every migration file, NNNNN_module_name.sql, in order.
//
//go:embed *.sql
var FS embed.FS
