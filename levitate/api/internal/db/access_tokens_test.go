package db_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestAccessTokenStore_Create_StoresOnlyTheHash(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	token, row, err := db.NewAccessTokenStore(pool).Create(ctx, userID, "mcp")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if !strings.HasPrefix(token, db.AccessTokenPrefix) {
		t.Errorf("token %q lacks prefix %q", token, db.AccessTokenPrefix)
	}
	// 32 random bytes are 43 base64url characters unpadded.
	if got := len(strings.TrimPrefix(token, db.AccessTokenPrefix)); got < 43 {
		t.Errorf("token body is %d characters, want at least 43", got)
	}
	if row.UserID != userID || row.Name != "mcp" || row.LastUsedAt != nil || row.RevokedAt != nil {
		t.Errorf("row = %+v", row)
	}

	var stored string
	if err := pool.QueryRow(ctx, `SELECT token_hash FROM personal_access_tokens WHERE id=$1`, row.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != db.HashAccessToken(token) || strings.Contains(stored, token) {
		t.Errorf("token_hash = %q, want the SHA-256 of the token", stored)
	}
	// The SQL form the deploy script inserts with must match.
	var sqlHash string
	if err := pool.QueryRow(ctx, `SELECT encode(sha256(convert_to($1, 'UTF8')), 'hex')`, token).Scan(&sqlHash); err != nil {
		t.Fatal(err)
	}
	if sqlHash != stored {
		t.Errorf("SQL hash %q != stored %q", sqlHash, stored)
	}

	other, _, err := db.NewAccessTokenStore(pool).Create(ctx, userID, "mcp")
	if err != nil {
		t.Fatalf("second Create: %v", err)
	}
	if other == token {
		t.Error("two tokens were identical")
	}
}

func TestAccessTokenStore_Authenticate(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	store := db.NewAccessTokenStore(pool)

	token, row, err := store.Create(ctx, userID, "mcp")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := store.Authenticate(ctx, token)
	if err != nil || got != userID {
		t.Fatalf("Authenticate = %q, %v; want %q", got, err, userID)
	}

	if _, err := store.Authenticate(ctx, db.AccessTokenPrefix+"unknown"); !errors.Is(err, db.ErrAccessTokenNotFound) {
		t.Errorf("unknown token: err = %v, want ErrAccessTokenNotFound", err)
	}

	if _, err := pool.Exec(ctx, `UPDATE personal_access_tokens SET revoked_at = now() WHERE id=$1`, row.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Authenticate(ctx, token); !errors.Is(err, db.ErrAccessTokenNotFound) {
		t.Errorf("revoked token: err = %v, want ErrAccessTokenNotFound", err)
	}
}

func TestAccessTokenStore_Create_DefaultsToAYear(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	before := time.Now()
	_, row, err := db.NewAccessTokenStore(pool).Create(ctx, userID, "mcp")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if row.ExpiresAt == nil {
		t.Fatal("Create made a token that never expires")
	}
	if want := before.Add(db.AccessTokenLifetime); row.ExpiresAt.Before(want.Add(-time.Minute)) || row.ExpiresAt.After(want.Add(time.Minute)) {
		t.Errorf("expires_at = %v, want about %v", row.ExpiresAt, want)
	}

	_, forever, err := db.NewAccessTokenStore(pool).CreateWithExpiry(ctx, userID, "forever", nil)
	if err != nil {
		t.Fatalf("CreateWithExpiry: %v", err)
	}
	if forever.ExpiresAt != nil {
		t.Errorf("CreateWithExpiry(nil) expires_at = %v, want nil", forever.ExpiresAt)
	}
}

func TestAccessTokenStore_Authenticate_RejectsExpiredTokens(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	store := db.NewAccessTokenStore(pool)

	past := time.Now().Add(-time.Minute)
	expired, _, err := store.CreateWithExpiry(ctx, userID, "expired", &past)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Authenticate(ctx, expired); !errors.Is(err, db.ErrAccessTokenNotFound) {
		t.Errorf("expired token: err = %v, want ErrAccessTokenNotFound", err)
	}

	forever, _, err := store.CreateWithExpiry(ctx, userID, "forever", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := store.Authenticate(ctx, forever); err != nil || got != userID {
		t.Errorf("token without expiry: Authenticate = %q, %v; want %q", got, err, userID)
	}
}

func TestAccessTokenStore_Authenticate_TouchesLastUsedAtOncePerMinute(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	store := db.NewAccessTokenStore(pool)

	token, row, err := store.Create(ctx, userID, "mcp")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	lastUsed := func() *time.Time {
		t.Helper()
		var at *time.Time
		if err := pool.QueryRow(ctx, `SELECT last_used_at FROM personal_access_tokens WHERE id=$1`, row.ID).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}

	if _, err := store.Authenticate(ctx, token); err != nil {
		t.Fatal(err)
	}
	first := lastUsed()
	if first == nil {
		t.Fatal("first use did not set last_used_at")
	}
	if _, err := store.Authenticate(ctx, token); err != nil {
		t.Fatal(err)
	}
	if second := lastUsed(); !second.Equal(*first) {
		t.Errorf("a use within a minute moved last_used_at from %v to %v", first, second)
	}

	if _, err := pool.Exec(ctx, `UPDATE personal_access_tokens SET last_used_at = now() - interval '2 minutes' WHERE id=$1`, row.ID); err != nil {
		t.Fatal(err)
	}
	stale := lastUsed()
	if _, err := store.Authenticate(ctx, token); err != nil {
		t.Fatal(err)
	}
	if third := lastUsed(); !third.After(*stale) {
		t.Errorf("a use after a minute left last_used_at at %v", third)
	}
}

func TestAccessTokens_DeletedWithUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)

	if _, _, err := db.NewAccessTokenStore(pool).Create(ctx, userID, "mcp"); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM personal_access_tokens WHERE user_id=$1`, userID).Scan(&n); err != nil || n != 0 {
		t.Errorf("tokens left after deleting the user: %d, %v", n, err)
	}
}
