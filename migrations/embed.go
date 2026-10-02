// Package migrations embeds the SQL migration files so they ship inside the
// binary and do not need to be present in the runtime image.
package migrations

import "embed"

// FS holds the versioned migration files in golang-migrate naming convention:
// {version}_{name}.{up|down}.sql
//
//go:embed *.sql
var FS embed.FS
