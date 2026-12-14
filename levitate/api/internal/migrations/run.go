package migrations

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"

	"github.com/pressly/goose/v3"
)

// leastPrivilegeVersion is 20260923193422_least_privilege_database_roles.sql,
// the migration that creates app_migrate. On a fresh database the role does
// not exist until it has run.
const leastPrivilegeVersion int64 = 20260923193422

// Run applies app-specific migrations as the connecting user.
// Uses "goose_db_version" — separate from auth-kit's table so version
// numbers never conflict.
func Run(ctx context.Context, db *sql.DB) error {
	return RunFS(ctx, db, Files)
}

// RunFS is Run over fsys instead of the embedded migrations.
func RunFS(ctx context.Context, db *sql.DB, fsys fs.FS) error {
	if err := configureGoose(fsys); err != nil {
		return err
	}
	return goose.UpContext(ctx, db, ".", goose.WithAllowMissing())
}

// RunAsMigrateRole applies app-specific migrations as app_migrate, the role
// the deploy migrates with, even when connected as a superuser (a fresh local
// database, or CI's fresh-database job).
//
// Without this, every table created after the least-privilege migration is
// owned by the superuser instead of app_migrate, and misses the
// ALTER DEFAULT PRIVILEGES grants that give app_rw access — those are only
// issued FOR ROLE app_migrate. It also means migrations run locally with the
// same privileges they will have in production.
//
// SET ROLE is per session, so db must be limited to one connection
// (db.SetMaxOpenConns(1)); on a pool it would only apply to whichever
// connection happened to run it.
func RunAsMigrateRole(ctx context.Context, db *sql.DB) error {
	return RunAsMigrateRoleFS(ctx, db, Files)
}

// RunAsMigrateRoleFS is RunAsMigrateRole over fsys instead of the embedded
// migrations.
func RunAsMigrateRoleFS(ctx context.Context, db *sql.DB, fsys fs.FS) error {
	if db.Stats().MaxOpenConnections != 1 {
		return errors.New("RunAsMigrateRole: db must be limited to one connection (SetMaxOpenConns(1))")
	}
	if err := configureGoose(fsys); err != nil {
		return err
	}
	if err := AssumeMigrateRole(ctx, db); err != nil {
		return err
	}
	if err := goose.UpToContext(ctx, db, ".", leastPrivilegeVersion, goose.WithAllowMissing()); err != nil {
		return err
	}
	// On a fresh database app_migrate only exists from here on.
	if err := AssumeMigrateRole(ctx, db); err != nil {
		return err
	}
	return goose.UpContext(ctx, db, ".", goose.WithAllowMissing())
}

// AssumeMigrateRole runs SET ROLE app_migrate when the current user may act
// as it, is not already it, and the role can create objects in this
// database's public schema. Otherwise it does nothing, so it is safe to call
// repeatedly, before the role exists, and when already connected as
// app_migrate.
//
// The schema check matters because roles are cluster-wide: on a fresh
// database in a cluster where another database already ran the
// least-privilege migration, app_migrate exists but has no rights here until
// that migration runs in this database too.
func AssumeMigrateRole(ctx context.Context, db *sql.DB) error {
	var assume bool
	err := db.QueryRowContext(ctx, `
		SELECT current_user <> 'app_migrate' AND EXISTS (
			SELECT 1 FROM pg_roles r
			WHERE r.rolname = 'app_migrate'
			  AND ((SELECT rolsuper FROM pg_roles WHERE rolname = current_user)
			       OR pg_has_role(current_user, r.oid, 'MEMBER'))
			  AND has_schema_privilege(r.oid, 'public', 'CREATE'))`).Scan(&assume)
	if err != nil || !assume {
		return err
	}
	_, err = db.ExecContext(ctx, "SET ROLE app_migrate")
	return err
}

func configureGoose(fsys fs.FS) error {
	goose.SetTableName("goose_db_version")
	goose.SetBaseFS(fsys)
	return goose.SetDialect("postgres")
}
