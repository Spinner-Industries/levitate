// Package migrations holds the SQL migrations managed by auth-kit.
// Call Run() to apply them; they are tracked in their own "authkit_schema_migrations"
// table so their version numbers never clash with your app's migrations.
package migrations

import "embed"

//go:embed *.sql
var Files embed.FS
