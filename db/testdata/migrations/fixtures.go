package migrations

import "embed"

// FS contains valid migration files rooted at the embedded directory.
//
//go:embed *.sql nested/*.sql
var FS embed.FS
