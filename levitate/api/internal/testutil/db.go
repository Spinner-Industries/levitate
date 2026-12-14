package testutil

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	authkitmigrations "github.com/Spinner-Industries/levitate/auth-kit/migrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/migrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testset"
)

// migrationsOnce guarantees we only run goose once per test binary.
// Goose logs "goose: no migrations to run. current version: N" on every
// invocation when the DB is already up to date — at 2 lines per call,
// 2 calls per testutil.Connect/NewServer, those messages drowned the
// real test output. Running once is also a small perf win.
//
// We also install goose's nop logger so tests get no migration chatter at
// all on stderr — real failures (which Fatalf below) stay visible.
var (
	migrationsOnce sync.Once
	migrationsErr  error
)

func init() {
	goose.SetLogger(goose.NopLogger())
}

func ensureMigrated(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	migrationsOnce.Do(func() {
		ctx := context.Background()

		// `go test ./...` runs each package as a separate binary, concurrently
		// (up to GOMAXPROCS). All of those binaries share one DB and each one
		// calls ensureMigrated on first use — without serialization they race
		// to CREATE TABLE and one of them fails with "relation already exists"
		// (or, when the table name collides with an implicit row type, with
		// "duplicate key on pg_type_typname_nsp_index").
		//
		// pg_advisory_lock blocks any other connection holding the same key
		// until we release it, so the loser of the race waits and then
		// observes the migrations as already applied.
		const migrationLockKey int64 = 7415_3001 // arbitrary, project-scoped
		lockConn, err := pool.Acquire(ctx)
		if err != nil {
			migrationsErr = fmt.Errorf("acquire migration lock conn: %w", err)
			return
		}
		defer lockConn.Release()
		if _, err := lockConn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationLockKey); err != nil {
			migrationsErr = fmt.Errorf("pg_advisory_lock: %w", err)
			return
		}
		defer lockConn.Exec(ctx, "SELECT pg_advisory_unlock($1)", migrationLockKey)

		sqlDB := stdlib.OpenDBFromPool(pool)
		if err := authkitmigrations.Run(ctx, sqlDB); err != nil {
			migrationsErr = fmt.Errorf("auth-kit migrations: %w", err)
			return
		}
		if err := migrations.Run(ctx, sqlDB); err != nil {
			migrationsErr = fmt.Errorf("app migrations: %w", err)
			return
		}
		// The public migrations carry no catalog (ADR 069); tests see the
		// test set instead.
		if err := testset.Load(ctx, sqlDB); err != nil {
			migrationsErr = fmt.Errorf("test set: %w", err)
			return
		}
	})
	if migrationsErr != nil {
		t.Fatalf("ensureMigrated: %v", migrationsErr)
	}
}

// DBTX is the minimal interface satisfied by both *pgxpool.Pool and pgx.Tx.
// Fixture helpers accept this so the same builder code works in both
// transaction-isolated store tests and pool-based handler tests.
type DBTX interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

// Connect opens a pgxpool using DATABASE_URL, runs all migrations, and skips
// the test if DATABASE_URL is not set. The pool is closed via t.Cleanup.
func Connect(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("testutil.Connect: %v", err)
	}
	t.Cleanup(pool.Close)

	ensureMigrated(t, pool)
	return pool
}

// FreshDatabase creates an empty database beside DATABASE_URL's, for a test
// that must build one from nothing, and drops it via t.Cleanup. It returns
// the new database's URL and skips the test if DATABASE_URL is not set. The
// connecting user needs CREATEDB, as CI's does.
func FreshDatabase(t *testing.T) string {
	t.Helper()
	raw := os.Getenv("DATABASE_URL")
	if raw == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, raw)
	if err != nil {
		t.Fatalf("testutil.FreshDatabase: %v", err)
	}
	name := fmt.Sprintf("fresh_%d", time.Now().UnixNano())
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		conn.Close(ctx)
		t.Fatalf("testutil.FreshDatabase: create: %v", err)
	}
	t.Cleanup(func() {
		defer conn.Close(ctx)
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Logf("testutil.FreshDatabase: drop %s: %v", name, err)
		}
	})
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("testutil.FreshDatabase: parse DATABASE_URL: %v", err)
	}
	u.Path = "/" + name
	return u.String()
}

// WithTx begins a transaction and registers a rollback via t.Cleanup.
// Use this for store-layer tests: each test gets a clean slate with no
// leftover rows and no inter-test interference.
//
// NOTE: data inserted inside this transaction is invisible to HTTP handlers
// that acquire their own pool connections. For handler integration tests use
// Connect + Truncate instead.
func WithTx(t *testing.T, pool *pgxpool.Pool) pgx.Tx {
	t.Helper()
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("testutil.WithTx: %v", err)
	}
	t.Cleanup(func() {
		_ = tx.Rollback(context.Background())
	})
	return tx
}

// Truncate deletes all rows from the named tables immediately (to clear any
// leftover state from a previous run) and then registers a t.Cleanup that
// repeats the same deletions after the test completes. Pass tables in
// child-before-parent order so FK constraints are satisfied (e.g.
// "coach_client_relationships", "user_profiles", "users").
//
// Use this for handler integration tests where HTTP handlers own their own
// pool connections and cannot share a transaction with the test.
func Truncate(t *testing.T, pool *pgxpool.Pool, tables ...string) {
	t.Helper()
	truncate := func() {
		ctx := context.Background()
		// Exercise families (ADR 040) go with the exercises and movements:
		// left behind, deleting the movements sets their movement_id to NULL,
		// and two catalog families of one name then collide on
		// exercise_families_catalog_unique.
		if slices.Contains(tables, "exercises") || slices.Contains(tables, "movements") {
			if _, err := pool.Exec(ctx, `DELETE FROM exercise_families`); err != nil {
				t.Logf("testutil.Truncate: delete from exercise_families: %v", err)
			}
		}
		for _, table := range tables {
			if _, err := pool.Exec(ctx, fmt.Sprintf("DELETE FROM %s", table)); err != nil {
				t.Logf("testutil.Truncate: delete from %s: %v", table, err)
			}
		}
	}
	truncate()        // run immediately to clear any leftover rows before the test
	t.Cleanup(truncate) // also run after the test to leave the DB clean for the next run
}
