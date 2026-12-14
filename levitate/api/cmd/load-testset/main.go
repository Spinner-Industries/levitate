// Command load-testset migrates a database and loads the public test set
// (internal/testset), so one command gives a local stack data to work with.
// It takes MIGRATION_DATABASE_URL, like cmd/migrate, and refuses a database
// that already holds users of its own. It is not in the shipped API image.
package main

import (
	"context"
	"database/sql"
	"log"
	"os"

	authkitmigrations "github.com/Spinner-Industries/levitate/auth-kit/migrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/migrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testset"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	databaseURL := os.Getenv("MIGRATION_DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("missing required env var: MIGRATION_DATABASE_URL")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer db.Close()
	// One connection, so SET ROLE app_migrate covers every statement.
	db.SetMaxOpenConns(1)

	ctx := context.Background()
	if err := migrations.AssumeMigrateRole(ctx, db); err != nil {
		log.Fatalf("assume app_migrate: %v", err)
	}
	if err := authkitmigrations.Run(ctx, db); err != nil {
		log.Fatalf("auth-kit migrations: %v", err)
	}
	if err := migrations.RunAsMigrateRole(ctx, db); err != nil {
		log.Fatalf("app migrations: %v", err)
	}
	if err := testset.CheckTestDatabase(ctx, db); err != nil {
		log.Fatalf("test set: %v", err)
	}
	if err := testset.Load(ctx, db); err != nil {
		log.Fatalf("test set: %v", err)
	}
	log.Print("test set loaded")
}
