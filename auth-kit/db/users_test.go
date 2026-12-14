package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Spinner-Industries/levitate/auth-kit/db"
	"github.com/Spinner-Industries/levitate/auth-kit/internal/testdb"
)

func TestFindUserByEmail_ReturnsThePasswordUser(t *testing.T) {
	pool, _ := testdb.Connect(t)
	ctx := context.Background()

	passwordUserID, err := db.CreateEmailUser(ctx, pool, "shared@example.com", "bcrypt-hash")
	if err != nil {
		t.Fatal(err)
	}
	// A Google user with the same email, even one carrying a password hash, is
	// never a password login.
	if _, err := pool.Exec(ctx,
		`INSERT INTO users (email, google_id, password_hash) VALUES ('shared@example.com', 'google-sub', 'google-hash')`,
	); err != nil {
		t.Fatal(err)
	}

	id, hash, err := db.FindUserByEmail(ctx, pool, "shared@example.com")
	if err != nil {
		t.Fatalf("FindUserByEmail: %v", err)
	}
	if id != passwordUserID || hash != "bcrypt-hash" {
		t.Fatalf("FindUserByEmail = %s, %q; want %s, bcrypt-hash", id, hash, passwordUserID)
	}
}

func TestFindUserByEmail_NeverReturnsGoogleOrAppleUsers(t *testing.T) {
	pool, _ := testdb.Connect(t)
	ctx := context.Background()

	if _, err := pool.Exec(ctx,
		`INSERT INTO users (email, google_id, password_hash) VALUES ('google@example.com', 'google-sub', 'hash')`,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := db.UpsertUser(ctx, pool, "apple-sub", "apple@example.com"); err != nil {
		t.Fatal(err)
	}

	for _, email := range []string{"google@example.com", "apple@example.com"} {
		if _, _, err := db.FindUserByEmail(ctx, pool, email); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("FindUserByEmail(%s) error = %v, want pgx.ErrNoRows", email, err)
		}
	}
}

func TestTokenGeneration_StartsAtZeroAndBumps(t *testing.T) {
	pool, _ := testdb.Connect(t)
	ctx := context.Background()

	userID, err := db.CreateEmailUser(ctx, pool, "gen@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if generation, err := db.TokenGeneration(ctx, pool, userID); err != nil || generation != 0 {
		t.Fatalf("TokenGeneration = %d, %v; want 0", generation, err)
	}
	if err := db.BumpTokenGeneration(ctx, pool, userID); err != nil {
		t.Fatal(err)
	}
	if generation, err := db.TokenGenerationLookup(pool)(ctx, userID); err != nil || generation != 1 {
		t.Fatalf("after a bump: TokenGeneration = %d, %v; want 1", generation, err)
	}
	if _, err := db.TokenGeneration(ctx, pool, "00000000-0000-0000-0000-000000000000"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("unknown user: error = %v, want pgx.ErrNoRows", err)
	}
}
