package badmigrations

import "embed"

// FS contains a migration that the stub driver rejects.
//
//go:embed *.sql
var FS embed.FS
