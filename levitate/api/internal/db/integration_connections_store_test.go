package db_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/auth-kit/apple"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func integrationCipher(t *testing.T) *apple.TokenCipher {
	t.Helper()
	c, err := apple.NewTokenCipher(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func stravaInput(accountID, access, refresh string) db.IntegrationConnectionInput {
	expires := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	name := "Rider " + accountID
	return db.IntegrationConnectionInput{
		Provider: "strava", ExternalAccountID: accountID, ExternalAccountName: &name,
		Scopes: []string{"read", "activity:read_all"},
		Tokens: db.IntegrationTokens{AccessToken: access, RefreshToken: refresh, ExpiresAt: &expires},
	}
}

func TestIntegrationConnectionStore_TokensEncryptedAtRest(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewIntegrationConnectionStore(pool, integrationCipher(t))
	c, err := store.Save(ctx, userID, stravaInput("42", "access-plain-token", "refresh-plain-token"))
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if c.Provider != "strava" || c.ExternalAccountID != "42" || c.Status != "connected" ||
		c.ExternalAccountName == nil || *c.ExternalAccountName != "Rider 42" || len(c.Scopes) != 2 || string(c.Settings) != "{}" {
		t.Errorf("Save: got %+v", c)
	}

	var access, refresh []byte
	if err := pool.QueryRow(ctx, `SELECT access_token_encrypted, refresh_token_encrypted FROM integration_connections WHERE user_id=$1`, userID).
		Scan(&access, &refresh); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(access, []byte("access-plain-token")) || bytes.Contains(refresh, []byte("refresh-plain-token")) {
		t.Errorf("tokens are stored in the clear")
	}

	tokens, err := store.Tokens(ctx, userID, "strava")
	if err != nil {
		t.Fatalf("Tokens: %v", err)
	}
	if tokens.AccessToken != "access-plain-token" || tokens.RefreshToken != "refresh-plain-token" ||
		tokens.ExpiresAt == nil || !tokens.ExpiresAt.Equal(time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("Tokens read back wrong: expires %v", tokens.ExpiresAt)
	}
	// Printing the tokens, as a careless log line would, shows neither.
	for _, s := range []string{fmt.Sprint(tokens), fmt.Sprintf("%+v", tokens), fmt.Sprintf("%#v", tokens), fmt.Sprintf("%v", &tokens)} {
		if strings.Contains(s, "plain-token") {
			t.Errorf("formatted tokens leak a token: %s", s)
		}
	}

	if _, err := store.Tokens(ctx, userID, "google_calendar"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Tokens for an unconnected provider: got %v, want ErrNoRows", err)
	}
}

func TestIntegrationConnectionStore_OneRowPerUserAndProvider(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{userID, otherID}) })

	store := db.NewIntegrationConnectionStore(pool, integrationCipher(t))
	first, err := store.Save(ctx, userID, stravaInput("42", "a1", "r1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.MarkNeedsReconnect(ctx, userID, "strava", "Strava refused the refresh token"); err != nil {
		t.Fatal(err)
	}
	// Connecting again replaces the row and clears the error.
	second, err := store.Save(ctx, userID, stravaInput("43", "a2", ""))
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID || second.ExternalAccountID != "43" || second.Status != "connected" || second.LastError != nil {
		t.Errorf("second Save: got %+v, want the same row reconnected", second)
	}
	tokens, err := store.Tokens(ctx, userID, "strava")
	if err != nil || tokens.AccessToken != "a2" || tokens.RefreshToken != "" {
		t.Errorf("Tokens after reconnect: access ok=%v refresh empty=%v err=%v", tokens.AccessToken == "a2", tokens.RefreshToken == "", err)
	}
	if _, err := store.Save(ctx, otherID, stravaInput("99", "a3", "r3")); err != nil {
		t.Fatalf("another user's Save: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM integration_connections WHERE user_id=$1`, userID).Scan(&n); err != nil || n != 1 {
		t.Errorf("rows for user = %d (err %v), want 1", n, err)
	}
	list, err := store.List(ctx, userID)
	if err != nil || len(list) != 1 || list[0].ExternalAccountID != "43" {
		t.Errorf("List: got %+v err=%v", list, err)
	}
}

func TestIntegrationConnectionStore_StatusSyncAndDelete(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewIntegrationConnectionStore(pool, integrationCipher(t))
	if list, err := store.List(ctx, userID); err != nil || list == nil || len(list) != 0 {
		t.Errorf("List empty: got %v err=%v, want empty non-nil slice", list, err)
	}
	if err := store.MarkNeedsReconnect(ctx, userID, "strava", "x"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("MarkNeedsReconnect with no row: got %v, want ErrNoRows", err)
	}
	if _, err := store.Save(ctx, userID, stravaInput("42", "a1", "r1")); err != nil {
		t.Fatal(err)
	}

	if err := store.MarkNeedsReconnect(ctx, userID, "strava", "Strava refused the refresh token; connect again"); err != nil {
		t.Fatalf("MarkNeedsReconnect: %v", err)
	}
	list, _ := store.List(ctx, userID)
	if list[0].Status != "needs_reconnect" || list[0].LastError == nil || *list[0].LastError != "Strava refused the refresh token; connect again" {
		t.Errorf("after MarkNeedsReconnect: %+v", list[0])
	}

	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	if err := store.UpdateTokens(ctx, userID, "strava", db.IntegrationTokens{AccessToken: "a2", RefreshToken: "r2", ExpiresAt: &expires}); err != nil {
		t.Fatalf("UpdateTokens: %v", err)
	}
	tokens, _ := store.Tokens(ctx, userID, "strava")
	list, _ = store.List(ctx, userID)
	if tokens.AccessToken != "a2" || tokens.RefreshToken != "r2" || list[0].Status != "connected" || list[0].LastError != nil {
		t.Errorf("after UpdateTokens: status %s error %v", list[0].Status, list[0].LastError)
	}

	synced := time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)
	if err := store.RecordSync(ctx, userID, "strava", synced); err != nil {
		t.Fatalf("RecordSync: %v", err)
	}
	list, _ = store.List(ctx, userID)
	if list[0].LastSyncAt == nil || !list[0].LastSyncAt.Equal(synced) {
		t.Errorf("last_sync_at = %v, want %v", list[0].LastSyncAt, synced)
	}

	if err := store.Delete(ctx, userID, "strava"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := store.Delete(ctx, userID, "strava"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Delete twice: got %v, want ErrNoRows", err)
	}
}

func TestIntegrationConnectionStore_OffWithoutKey(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewIntegrationConnectionStore(pool, nil)
	if _, err := store.Save(ctx, userID, stravaInput("42", "a", "r")); !errors.Is(err, db.ErrIntegrationsOff) {
		t.Errorf("Save without a key: got %v, want ErrIntegrationsOff", err)
	}
	if _, err := db.NewIntegrationConnectionStore(pool, integrationCipher(t)).Save(ctx, userID, stravaInput("42", "a", "r")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Tokens(ctx, userID, "strava"); !errors.Is(err, db.ErrIntegrationsOff) {
		t.Errorf("Tokens without a key: got %v, want ErrIntegrationsOff", err)
	}
	if list, err := store.List(ctx, userID); err != nil || len(list) != 1 {
		t.Errorf("List without a key: got %v err=%v, want the row (it holds no token)", list, err)
	}
}

func TestIntegrationConnectionStore_Get(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewIntegrationConnectionStore(pool, integrationCipher(t))
	if _, err := store.Get(ctx, userID, "google_calendar"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Get with no connection: got %v, want ErrNoRows", err)
	}
	in := stravaInput("42", "a", "r")
	in.Settings = []byte(`{"calendar_id":"cal-1"}`)
	if _, err := store.Save(ctx, userID, in); err != nil {
		t.Fatal(err)
	}
	c, err := store.Get(ctx, userID, "strava")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if c.ExternalAccountID != "42" || c.Status != "connected" || !strings.Contains(string(c.Settings), `"cal-1"`) {
		t.Errorf("Get: got %+v", c)
	}
}

func TestIntegrationConnectionStore_LockTokens(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewIntegrationConnectionStore(pool, integrationCipher(t))
	keep := func(db.IntegrationTokens) (*db.IntegrationTokens, error) { return nil, nil }
	if _, err := store.LockTokens(ctx, userID, "strava", keep); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("LockTokens with no row: got %v, want ErrNoRows", err)
	}
	if _, err := store.Save(ctx, userID, stravaInput("42", "a1", "r1")); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkNeedsReconnect(ctx, userID, "strava", "x"); err != nil {
		t.Fatal(err)
	}

	tokens, err := store.LockTokens(ctx, userID, "strava", keep)
	if err != nil || tokens.AccessToken != "a1" || tokens.RefreshToken != "r1" {
		t.Errorf("LockTokens keeping: access ok=%v err=%v", tokens.AccessToken == "a1", err)
	}

	// New tokens without a refresh token keep the stored one.
	tokens, err = store.LockTokens(ctx, userID, "strava", func(db.IntegrationTokens) (*db.IntegrationTokens, error) {
		return &db.IntegrationTokens{AccessToken: "a2"}, nil
	})
	if err != nil || tokens.AccessToken != "a2" || tokens.RefreshToken != "r1" {
		t.Errorf("LockTokens replacing: access ok=%v refresh kept=%v err=%v", tokens.AccessToken == "a2", tokens.RefreshToken == "r1", err)
	}
	stored, _ := store.Tokens(ctx, userID, "strava")
	list, _ := store.List(ctx, userID)
	if stored.AccessToken != "a2" || stored.RefreshToken != "r1" || list[0].Status != "connected" {
		t.Errorf("after LockTokens replacing: status %s", list[0].Status)
	}

	failed := errors.New("provider down")
	if _, err := store.LockTokens(ctx, userID, "strava", func(db.IntegrationTokens) (*db.IntegrationTokens, error) {
		return nil, failed
	}); !errors.Is(err, failed) {
		t.Errorf("LockTokens failing: got %v, want fn's error", err)
	}

	// A second caller waits for the first to finish and reads what it stored.
	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan db.IntegrationTokens)
	go func() {
		store.LockTokens(ctx, userID, "strava", func(db.IntegrationTokens) (*db.IntegrationTokens, error) {
			close(started)
			<-release
			return &db.IntegrationTokens{AccessToken: "a3", RefreshToken: "r3"}, nil
		})
	}()
	<-started
	go func() {
		seen, _ := store.LockTokens(ctx, userID, "strava", keep)
		done <- seen
	}()
	select {
	case <-done:
		t.Fatal("second LockTokens did not wait for the first")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if seen := <-done; seen.AccessToken != "a3" {
		t.Errorf("second LockTokens read the tokens from before the first stored its own")
	}

	if _, err := db.NewIntegrationConnectionStore(pool, nil).LockTokens(ctx, userID, "strava", keep); !errors.Is(err, db.ErrIntegrationsOff) {
		t.Errorf("LockTokens without a key: got %v, want ErrIntegrationsOff", err)
	}
}

func TestIntegrationConnectionStore_UsersByExternalAccount(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{userID, otherID}) })

	store := db.NewIntegrationConnectionStore(pool, integrationCipher(t))
	if users, err := store.UsersByExternalAccount(ctx, "strava", "777"); err != nil || len(users) != 0 {
		t.Errorf("UsersByExternalAccount with none: %v err=%v", users, err)
	}
	if _, err := store.Save(ctx, userID, stravaInput("777", "a1", "r1")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(ctx, otherID, stravaInput("778", "a2", "r2")); err != nil {
		t.Fatal(err)
	}
	users, err := store.UsersByExternalAccount(ctx, "strava", "777")
	if err != nil || len(users) != 1 || users[0] != userID {
		t.Errorf("UsersByExternalAccount: %v err=%v, want only the user connected as 777", users, err)
	}
	if users, _ := store.UsersByExternalAccount(ctx, "google_calendar", "777"); len(users) != 0 {
		t.Errorf("UsersByExternalAccount matched another provider: %v", users)
	}

}

func TestIntegrationConnectionStore_ImportedCountAndSyncError(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewIntegrationConnectionStore(pool, integrationCipher(t))
	if _, err := store.Save(ctx, userID, stravaInput("42", "a1", "r1")); err != nil {
		t.Fatal(err)
	}
	activities := db.NewActivityStore(pool)
	for _, id := range []string{"1", "2"} {
		if _, err := activities.UpsertImported(ctx, userID, db.ImportedActivityInput{
			Source: "strava", ExternalID: id, Sport: "cycling", Name: "Ride", StartedAt: time.Now(), LocalDate: "2026-12-01",
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := activities.Create(ctx, userID, db.ActivityInput{Sport: "cycling", Name: "By hand", StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	list, err := store.List(ctx, userID)
	if err != nil || len(list) != 1 || list[0].ImportedCount != 2 {
		t.Fatalf("List: %+v err=%v, want imported_count 2 (manual activities are not imports)", list, err)
	}

	if err := store.RecordSyncError(ctx, userID, "strava", "The import stopped."); err != nil {
		t.Fatalf("RecordSyncError: %v", err)
	}
	list, _ = store.List(ctx, userID)
	if list[0].Status != "connected" || list[0].LastError == nil || *list[0].LastError != "The import stopped." {
		t.Errorf("after RecordSyncError: status %s, error %v", list[0].Status, list[0].LastError)
	}
	if err := store.RecordSyncError(ctx, userID, "google_calendar", "x"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("RecordSyncError with no connection: got %v, want ErrNoRows", err)
	}
}
