package docs

import _ "embed"

// SchemaSQL embeds the canonical SQLite schema used for automated migrations.
//
//go:embed schema.sql
var SchemaSQL string

