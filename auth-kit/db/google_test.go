package db_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/Spinner-Industries/levitate/auth-kit/db"
	"github.com/Spinner-Industries/levitate/auth-kit/internal/testdb"
)

func TestUpsertGoogleUser_IsKeyedByGoogleID(t *testing.T) {
	pool, _ := testdb.Connect(t)
	ctx := context.Background()

	first, err := db.UpsertGoogleUser(ctx, pool, "google-sub", "first@example.com")
	if err != nil {
		t.Fatal(err)
	}
	again, err := db.UpsertGoogleUser(ctx, pool, "google-sub", "changed@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if again != first {
		t.Fatalf("returning Google user got a new ID: %s, then %s", first, again)
	}
	var email string
	if err := pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, first).Scan(&email); err != nil {
		t.Fatal(err)
	}
	if email != "changed@example.com" {
		t.Fatalf("email = %q, want the latest verified Google email", email)
	}
	if _, err := db.UpsertGoogleUser(ctx, pool, "google-sub", ""); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, first).Scan(&email); err != nil {
		t.Fatal(err)
	}
	if email != "changed@example.com" {
		t.Fatalf("an empty email overwrote the stored one: %q", email)
	}
}

func TestUpsertGoogleUser_NeverLinksByEmail(t *testing.T) {
	pool, _ := testdb.Connect(t)
	ctx := context.Background()

	passwordUserID, err := db.CreateEmailUser(ctx, pool, "shared@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	appleUserID, err := db.UpsertUser(ctx, pool, "apple-sub", "shared@example.com")
	if err != nil {
		t.Fatal(err)
	}
	googleUserID, err := db.UpsertGoogleUser(ctx, pool, "google-sub", "shared@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if googleUserID == passwordUserID || googleUserID == appleUserID {
		t.Fatal("Google sign-in reused an account that only shares its email")
	}
}

func TestGoogleCredentials_UpsertedPerClient(t *testing.T) {
	pool, _ := testdb.Connect(t)
	ctx := context.Background()

	userID, err := db.UpsertGoogleUserWithCredential(ctx, pool, "google-sub", "g@example.com", "web-client", []byte("web-1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertGoogleCredential(ctx, pool, userID, "ios-client", []byte("ios-1")); err != nil {
		t.Fatal(err)
	}
	// Re-consent on the web replaces that client's token only.
	again, err := db.UpsertGoogleUserWithCredential(ctx, pool, "google-sub", "g@example.com", "web-client", []byte("web-2"))
	if err != nil {
		t.Fatal(err)
	}
	if again != userID {
		t.Fatalf("returning Google user got a new ID: %s, then %s", userID, again)
	}

	credentials, err := db.GoogleCredentialsForUser(ctx, pool, userID)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]byte{"ios-client": []byte("ios-1"), "web-client": []byte("web-2")}
	if len(credentials) != len(want) {
		t.Fatalf("credentials = %+v, want %d", credentials, len(want))
	}
	for _, credential := range credentials {
		if !bytes.Equal(credential.EncryptedRefreshToken, want[credential.ClientID]) {
			t.Errorf("credential %s = %q, want %q", credential.ClientID, credential.EncryptedRefreshToken, want[credential.ClientID])
		}
	}
}

func TestGoogleCredentialsForUser_None(t *testing.T) {
	pool, _ := testdb.Connect(t)
	ctx := context.Background()

	userID, err := db.UpsertGoogleUser(ctx, pool, "google-sub", "g@example.com")
	if err != nil {
		t.Fatal(err)
	}
	credentials, err := db.GoogleCredentialsForUser(ctx, pool, userID)
	if err != nil || len(credentials) != 0 {
		t.Fatalf("GoogleCredentialsForUser = %+v, %v; want none", credentials, err)
	}
}
