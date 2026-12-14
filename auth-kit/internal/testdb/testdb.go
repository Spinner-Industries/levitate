// Package testdb gives auth-kit's tests a migrated database of their own.
package testdb

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/Spinner-Industries/levitate/auth-kit/migrations"
)

// Connect opens a pool on DATABASE_URL inside a fresh schema, runs auth-kit's
// migrations into it, and drops the schema via t.Cleanup. CI points every
// app's tests at one database, so a private schema keeps these users and
// authkit_schema_migrations out of Levitate's. Skips the test if DATABASE_URL
// is not set.
func Connect(t *testing.T) (*pgxpool.Pool, *sql.DB) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()

	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("testdb.Connect: %v", err)
	}
	schema := fmt.Sprintf("auth_kit_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, `CREATE SCHEMA "`+schema+`"`); err != nil {
		admin.Close()
		t.Fatalf("testdb.Connect: create schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DROP SCHEMA IF EXISTS "`+schema+`" CASCADE`)
		admin.Close()
	})

	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("testdb.Connect: %v", err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("testdb.Connect: %v", err)
	}
	t.Cleanup(pool.Close)

	sqlDB := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { sqlDB.Close() })
	if err := migrations.Run(ctx, sqlDB); err != nil {
		t.Fatalf("testdb.Connect: migrations: %v", err)
	}
	return pool, sqlDB
}
