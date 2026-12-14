// Package testset is the public test set (ADR 069, #3199): a few users,
// movements, exercises, two workouts and one program, written for testing.
// The public migrations carry schema and a few lookups but no catalog, so a
// fresh database holds only this. The real catalog is not public.
package testset

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
)

// SQL is testset.sql. Every row has a fixed id and ON CONFLICT DO NOTHING, so
// loading it again changes nothing.
//
//go:embed testset.sql
var SQL string

// IDPrefix starts every id in the test set.
const IDPrefix = "7e570000-"

// AdminID is the test set's admin user.
const AdminID = "7e570000-0000-0000-0001-000000000001"

// Execer runs a statement without arguments; *sql.DB, *sql.Conn and *sql.Tx
// all qualify.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Querier runs a query returning one row; *sql.DB, *sql.Conn and *sql.Tx all
// qualify.
type Querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// CheckTestDatabase refuses a database holding users outside the test set
// unless the test set is already there: that is a real deployment, and the
// test set's admin, under a published id, must never reach one (#3241). A
// local stack that has loaded the test set may gain users of its own.
func CheckTestDatabase(ctx context.Context, db Querier) error {
	var real bool
	err := db.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM users WHERE id::text NOT LIKE $1)
		   AND NOT EXISTS (SELECT 1 FROM users WHERE id = $2)`,
		IDPrefix+"%", AdminID,
	).Scan(&real)
	if err != nil {
		return err
	}
	if real {
		return errors.New("database holds users outside the test set; refusing to load it into a real deployment")
	}
	return nil
}

// Load applies the test set to a migrated database.
func Load(ctx context.Context, db Execer) error {
	_, err := db.ExecContext(ctx, SQL)
	return err
}
