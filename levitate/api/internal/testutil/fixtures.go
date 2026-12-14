package testutil

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// User inserts a minimal email/password user row and returns the generated UUID.
// The email is unique per call so parallel tests do not collide.
// Works with any DBTX (pool or transaction).
func User(t *testing.T, db DBTX) string {
	t.Helper()
	email := fmt.Sprintf("test-%d@example.com", time.Now().UnixNano())
	var id string
	err := db.QueryRow(context.Background(),
		`INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id`,
		email, "$2a$10$fakehashfortestingonly",
	).Scan(&id)
	if err != nil {
		t.Fatalf("testutil.User: %v", err)
	}
	return id
}

// EnsureProfile gives an existing user a user_profiles row if it lacks one.
//
// user_entitlements.user_id references user_profiles, *not* users, so a user
// created by User alone cannot hold an entitlement — the insert fails on
// user_entitlements_user_id_fkey. Seeding helpers call this so callers don't
// have to know which fixture a test happened to use.
func EnsureProfile(t *testing.T, db DBTX, userID string) {
	t.Helper()
	email := fmt.Sprintf("ensured-%s@example.com", userID)
	if _, err := db.Exec(context.Background(),
		`INSERT INTO user_profiles (id, name, email, role) VALUES ($1, $2, $3, 'user')
		 ON CONFLICT (id) DO NOTHING`,
		userID, "Test User", email,
	); err != nil {
		t.Fatalf("testutil.EnsureProfile: %v", err)
	}
}

// UserWithProfile inserts a users row and a matching user_profiles row.
// role is "user" or "admin"; legacy values "free", "basic", "pro" map to "user".
// Returns the user UUID.
func UserWithProfile(t *testing.T, db DBTX, role string) string {
	t.Helper()
	switch role {
	case "free", "basic", "pro":
		role = "user"
	}
	email := fmt.Sprintf("profile-%d@example.com", time.Now().UnixNano())
	id := User(t, db)
	_, err := db.Exec(context.Background(),
		`INSERT INTO user_profiles (id, name, email, role) VALUES ($1, $2, $3, $4)`,
		id, "Test User", email, role,
	)
	if err != nil {
		t.Fatalf("testutil.UserWithProfile: %v", err)
	}
	return id
}
