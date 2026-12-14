package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

// Run applies all auth-kit migrations to the database.
// Uses a dedicated "authkit_schema_migrations" table so version numbers
// never conflict with the calling app's own migrations.
func Run(ctx context.Context, db *sql.DB) error {
	goose.SetTableName("authkit_schema_migrations")
	goose.SetBaseFS(Files)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	return goose.UpContext(ctx, db, ".", goose.WithAllowMissing())
}
