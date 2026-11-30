package migrations

import "embed"

// Files holds all embedded SQL migration files.
//
//go:embed *.sql
var Files embed.FS
