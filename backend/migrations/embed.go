package migrations

import "embed"

// FS embeds SQL migration files directly into the Go binary so schema setup
// runs automatically on startup without requiring external migration files at runtime.
//
//go:embed *.sql
var FS embed.FS
