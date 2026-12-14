package migrations_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/auth-kit/internal/testdb"
)

func addGoogleIdentity(t *testing.T) (up, down string) {
	t.Helper()
	matches, err := filepath.Glob("*_add_google_identity.sql")
	if err != nil || len(matches) != 1 {
		t.Fatalf("add-google-identity migration: %v %v", matches, err)
	}
	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	up, down, found := strings.Cut(string(content), "-- +goose Down")
	if !found {
		t.Fatal("add-google-identity migration has no Down block")
	}
	return up, down
}

// The new email index must exist before the old one is dropped, so there is
// never a moment on Levitate prod when duplicate password emails could land.
func TestAddGoogleIdentityMigrationContract(t *testing.T) {
	up, down := addGoogleIdentity(t)
	create := strings.Index(up, "CREATE UNIQUE INDEX IF NOT EXISTS users_email_password_unique_v2 ON users (email) WHERE apple_id IS NULL AND google_id IS NULL AND email != ''")
	drop := strings.Index(up, "DROP INDEX IF EXISTS users_email_password_unique;")
	if create < 0 || drop < 0 || create > drop {
		t.Fatalf("Up must create users_email_password_unique_v2 before dropping users_email_password_unique (create at %d, drop at %d)", create, drop)
	}
	for _, statement := range []string{
		"ALTER TABLE users ADD COLUMN IF NOT EXISTS google_id TEXT;",
		"CREATE UNIQUE INDEX IF NOT EXISTS users_google_id_unique ON users (google_id) WHERE google_id IS NOT NULL;",
		"CREATE TABLE IF NOT EXISTS google_credentials",
	} {
		if !strings.Contains(up, statement) {
			t.Errorf("Up is missing %q", statement)
		}
	}
	release := strings.Index(down, "UPDATE users SET email = '' WHERE apple_id IS NULL AND google_id IS NOT NULL;")
	restore := strings.Index(down, "CREATE UNIQUE INDEX IF NOT EXISTS users_email_password_unique ON users (email) WHERE apple_id IS NULL AND email != ''")
	if restore < 0 {
		t.Error("Down must restore users_email_password_unique")
	}
	if release < 0 || release > restore {
		t.Errorf("Down must clear Google-only users' emails before restoring users_email_password_unique (clear at %d, restore at %d)", release, restore)
	}
}

func TestAddGoogleIdentityReapplies(t *testing.T) {
	_, db := testdb.Connect(t)
	up, _ := addGoogleIdentity(t)

	for i := 0; i < 2; i++ {
		if _, err := db.Exec(up); err != nil {
			t.Fatalf("re-apply %d: %v", i+1, err)
		}
	}
	var indexes []string
	rows, err := db.Query(`SELECT indexname FROM pg_indexes
		WHERE schemaname = current_schema() AND tablename = 'users' AND indexname LIKE 'users_email_password_unique%'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		indexes = append(indexes, name)
	}
	if len(indexes) != 1 || indexes[0] != "users_email_password_unique_v2" {
		t.Fatalf("email indexes = %v, want only users_email_password_unique_v2", indexes)
	}
}

// With no Google user, Down restores the old index and Up applies again.
func TestAddGoogleIdentityDownThenUp(t *testing.T) {
	_, db := testdb.Connect(t)
	up, down := addGoogleIdentity(t)
	if _, err := db.Exec(`INSERT INTO users (email, password_hash) VALUES ('down@example.com', 'hash')`); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(down); err != nil {
		t.Fatalf("down: %v", err)
	}
	var hasGoogleID bool
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'users' AND column_name = 'google_id')`).Scan(&hasGoogleID); err != nil {
		t.Fatal(err)
	}
	if hasGoogleID {
		t.Fatal("Down left users.google_id in place")
	}
	if _, err := db.Exec(`INSERT INTO users (email) VALUES ('down@example.com')`); err == nil {
		t.Fatal("restored users_email_password_unique accepted a duplicate password email")
	}
	if _, err := db.Exec(up); err != nil {
		t.Fatalf("up after down: %v", err)
	}
}

// A Google-only user may share an email with a password user or another
// Google user. Down must still restore users_email_password_unique, keeping
// every row (their ids anchor the app's data) and the password user's email.
func TestAddGoogleIdentityDownWithGoogleUsers(t *testing.T) {
	_, db := testdb.Connect(t)
	_, down := addGoogleIdentity(t)
	var passwordID, googleID string
	if err := db.QueryRow(`INSERT INTO users (email, password_hash) VALUES ('a@x', 'hash') RETURNING id`).Scan(&passwordID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO users (email, google_id) VALUES ('a@x', 'g1') RETURNING id`).Scan(&googleID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users (email, google_id) VALUES ('a@x', 'g2'), ('b@x', 'g3'), ('b@x', 'g4')`); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(down); err != nil {
		t.Fatalf("down: %v", err)
	}
	var users int
	if err := db.QueryRow(`SELECT count(*) FROM users`).Scan(&users); err != nil {
		t.Fatal(err)
	}
	if users != 5 {
		t.Fatalf("users = %d after down, want 5", users)
	}
	var email string
	if err := db.QueryRow(`SELECT email FROM users WHERE id = $1`, passwordID).Scan(&email); err != nil {
		t.Fatal(err)
	}
	if email != "a@x" {
		t.Fatalf("password user's email = %q after down, want a@x", email)
	}
	if err := db.QueryRow(`SELECT email FROM users WHERE id = $1`, googleID).Scan(&email); err != nil {
		t.Fatal(err)
	}
	if email != "" {
		t.Fatalf("Google user's email = %q after down, want it cleared", email)
	}
	if _, err := db.Exec(`INSERT INTO users (email) VALUES ('a@x')`); err == nil {
		t.Fatal("restored users_email_password_unique accepted a duplicate password email")
	}
}

func TestPasswordAndGoogleUsersMayShareAnEmail(t *testing.T) {
	pool, _ := testdb.Connect(t)
	ctx := context.Background()

	if _, err := pool.Exec(ctx, `INSERT INTO users (email, password_hash) VALUES ('shared@example.com', 'hash')`); err != nil {
		t.Fatalf("insert password user: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (email, google_id) VALUES ('shared@example.com', 'google-sub-1')`); err != nil {
		t.Fatalf("insert Google user with the same email: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (email, google_id) VALUES ('other@example.com', 'google-sub-1')`); err == nil {
		t.Fatal("users_google_id_unique accepted a duplicate google_id")
	}
}

func TestEmailOnlyUsersMayNotShareAnEmail(t *testing.T) {
	pool, _ := testdb.Connect(t)
	ctx := context.Background()

	if _, err := pool.Exec(ctx, `INSERT INTO users (email) VALUES ('dup@example.com')`); err != nil {
		t.Fatalf("insert email-only user: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (email) VALUES ('dup@example.com')`); err == nil {
		t.Fatal("users_email_password_unique_v2 accepted two email-only users with one email")
	}
}

func TestGoogleCredentialsCascadeWithTheUser(t *testing.T) {
	pool, _ := testdb.Connect(t)
	ctx := context.Background()

	var userID string
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, google_id) VALUES ('g@example.com', 'google-sub-2') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	for _, clientID := range []string{"web-client", "ios-client"} {
		if _, err := pool.Exec(ctx, `INSERT INTO google_credentials (user_id, client_id, encrypted_refresh_token) VALUES ($1, $2, '\x00')`, userID, clientID); err != nil {
			t.Fatalf("insert credential for %s: %v", clientID, err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO google_credentials (user_id, client_id, encrypted_refresh_token) VALUES ($1, 'web-client', '\x00')`, userID); err == nil {
		t.Fatal("google_credentials accepted a second row for one (user, client)")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM google_credentials WHERE user_id = $1`, userID).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("%d google_credentials rows survived their user", remaining)
	}
}
