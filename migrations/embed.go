package migrations

import "embed"

// Files embeds all SQL migration files so the API binary can apply them via golang-migrate.
//
//go:embed *.sql
var Files embed.FS
