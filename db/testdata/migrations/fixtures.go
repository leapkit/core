package migrations

import "embed"

// FS contains valid migration files rooted at the embedded directory.
//
//go:embed *.sql 20240103000000_should_skip.sql
var FS embed.FS
