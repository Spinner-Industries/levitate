package main

import (
	"context"
	"database/sql"
	"log"
	"os"

	authkitmigrations "github.com/Spinner-Industries/levitate/auth-kit/migrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/migrations"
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
	// One connection, so the SET ROLE app_migrate below covers every statement.
	db.SetMaxOpenConns(1)

	ctx := context.Background()
	// Migrate as app_migrate even when connected as a superuser (fresh
	// databases), so new objects get the owner and app_rw grants the deploy's
	// own migrations produce. A no-op until the role has rights here.
	if err := migrations.AssumeMigrateRole(ctx, db); err != nil {
		log.Fatalf("assume app_migrate: %v", err)
	}
	if err := authkitmigrations.Run(ctx, db); err != nil {
		log.Fatalf("auth-kit migrations: %v", err)
	}
	if err := migrations.RunAsMigrateRole(ctx, db); err != nil {
		log.Fatalf("app migrations: %v", err)
	}
}
