package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/auth-kit/apple"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

type integrationRow struct {
	Provider    string  `json:"provider"`
	Kind        string  `json:"kind"`
	Name        string  `json:"name"`
	Available   bool    `json:"available"`
	Connected   bool    `json:"connected"`
	Status      *string `json:"status"`
	AccountName *string `json:"account_name"`
	LastSyncAt  *string `json:"last_sync_at"`
	LastError   *string `json:"last_error"`
	// Importing is a new connection's first import still running;
	// ImportedCount is how many activities came from the provider.
	Importing     bool `json:"importing"`
	ImportedCount int  `json:"imported_count"`
}

// integrationServer is a server with Strava configured and a revoke hook that
// records the access tokens it was given.
func integrationServer(t *testing.T) (srv string, store *db.IntegrationConnectionStore, revoked *[]string) {
	t.Helper()
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "integration_connections", "users")
	cipher, err := apple.NewTokenCipher(bytes.Repeat([]byte{3}, 32))
	if err != nil {
		t.Fatal(err)
	}
	revoked = &[]string{}
	registry := integrations.NewRegistry(
		integrations.Provider{Name: "strava", Label: "Strava", Available: true, Revoke: func(_ context.Context, tokens db.IntegrationTokens) error {
			*revoked = append(*revoked, tokens.AccessToken)
			return nil
		}},
		integrations.Provider{Name: "google_calendar", Label: "Google Calendar"},
		integrations.AppleHealth(),
	)
	server := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{Integrations: registry, IntegrationCipher: cipher})
	return server.URL, db.NewIntegrationConnectionStore(pool, cipher), revoked
}

func connectStrava(t *testing.T, store *db.IntegrationConnectionStore, userID string) {
	t.Helper()
	name := "Weekend Rider"
	if _, err := store.Save(context.Background(), userID, db.IntegrationConnectionInput{
		Provider: "strava", ExternalAccountID: "1234", ExternalAccountName: &name, Scopes: []string{"activity:read_all"},
		Tokens: db.IntegrationTokens{AccessToken: "secret-access-token", RefreshToken: "secret-refresh-token"},
	}); err != nil {
		t.Fatal(err)
	}
}

func getIntegrations(t *testing.T, url, token string) ([]integrationRow, string) {
	t.Helper()
	resp := doRequest(t, "GET", url+"/levitate/v1/integrations", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /integrations: got %d, want 200", resp.StatusCode)
	}
	raw, _ := io.ReadAll(resp.Body)
	var rows []integrationRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return rows, string(raw)
}

func TestIntegrations_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	for _, tc := range []struct{ method, path string }{{"GET", "/integrations"}, {"DELETE", "/integrations/strava"}} {
		resp := doRequest(t, tc.method, srv.URL+"/levitate/v1"+tc.path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without token: got %d, want 401", tc.method, tc.path, resp.StatusCode)
		}
	}
}

func TestIntegrations_List_NothingConfigured(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "integration_connections", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	rows, _ := getIntegrations(t, srv.URL, token)
	if len(rows) != 4 || rows[0].Provider != "strava" || rows[1].Provider != "google_calendar" || rows[2].Provider != "wahoo" ||
		rows[3].Provider != "apple_health" {
		t.Fatalf("providers = %+v, want strava, google_calendar, wahoo and apple_health", rows)
	}
	// Apple Health needs nothing configured: it is always available.
	if h := rows[3]; !h.Available || h.Connected || h.Kind != "device" || h.Name == "" {
		t.Errorf("apple_health = %+v, want a named, available, unconnected device", h)
	}
	for _, r := range rows[:3] {
		if r.Available || r.Connected || r.Status != nil || r.Name == "" || r.Kind != "oauth" {
			t.Errorf("%s = %+v, want a named, unavailable, unconnected provider", r.Provider, r)
		}
	}
}

func TestIntegrations_List_ConnectedWithoutTokens(t *testing.T) {
	url, store, _ := integrationServer(t)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	connectStrava(t, store, userID)
	if err := store.MarkNeedsReconnect(context.Background(), userID, "strava", "Strava refused the refresh token; connect again"); err != nil {
		t.Fatal(err)
	}

	rows, raw := getIntegrations(t, url, token)
	if strings.Contains(raw, "secret-access-token") || strings.Contains(raw, "secret-refresh-token") {
		t.Errorf("response carries a token: %s", raw)
	}
	var fields []map[string]any
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		t.Fatal(err)
	}
	for _, row := range fields {
		for key := range row {
			if strings.Contains(key, "token") {
				t.Errorf("response has a token field %q", key)
			}
		}
	}
	strava, google := rows[0], rows[1]
	if !strava.Available || !strava.Connected || strava.Status == nil || *strava.Status != "needs_reconnect" ||
		strava.AccountName == nil || *strava.AccountName != "Weekend Rider" ||
		strava.LastError == nil || *strava.LastError != "Strava refused the refresh token; connect again" {
		t.Errorf("strava = %+v", strava)
	}
	if google.Available || google.Connected {
		t.Errorf("google_calendar = %+v, want unavailable and unconnected", google)
	}
}

func TestIntegrations_Disconnect(t *testing.T) {
	url, store, revoked := integrationServer(t)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	otherID := testutil.User(t, pool)
	connectStrava(t, store, userID)
	connectStrava(t, store, otherID)

	resp := doRequest(t, "DELETE", url+"/levitate/v1/integrations/strava", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /integrations/strava: got %d, want 204", resp.StatusCode)
	}
	if len(*revoked) != 1 || (*revoked)[0] != "secret-access-token" {
		t.Errorf("revoke hook calls = %d, want 1 with the decrypted token", len(*revoked))
	}
	if rows, _ := getIntegrations(t, url, token); rows[0].Connected {
		t.Errorf("strava still connected after disconnect")
	}
	if _, err := store.Tokens(context.Background(), otherID, "strava"); err != nil {
		t.Errorf("another user's connection was removed: %v", err)
	}

	for _, provider := range []string{"strava", "google_calendar", "myspace"} {
		resp := doRequest(t, "DELETE", url+"/levitate/v1/integrations/"+provider, token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("DELETE /integrations/%s with no connection: got %d, want 404", provider, resp.StatusCode)
		}
	}
}

func TestIntegrations_AccountDeletionDisconnects(t *testing.T) {
	url, store, revoked := integrationServer(t)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	if _, err := pool.Exec(context.Background(), `UPDATE users SET apple_id = NULL, password_hash = 'hash' WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	connectStrava(t, store, userID)

	resp := doRequest(t, http.MethodDelete, url+"/levitate/v1/users/me", testutil.SignedToken(t, userID, testSecret), "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /users/me: got %d, want 204", resp.StatusCode)
	}
	if len(*revoked) != 1 {
		t.Errorf("revoke hook calls = %d, want 1", len(*revoked))
	}
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM integration_connections WHERE user_id=$1`, userID).Scan(&n); err != nil || n != 0 {
		t.Errorf("connections left = %d (err %v), want 0", n, err)
	}
}

func TestIntegrations_List_ImportProgress(t *testing.T) {
	url, store, _ := integrationServer(t)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	connectStrava(t, store, userID)
	if _, err := db.NewActivityStore(pool).UpsertImported(context.Background(), userID, db.ImportedActivityInput{
		Source: "strava", ExternalID: "1", Sport: "cycling", Name: "Ride", StartedAt: time.Now(), LocalDate: "2026-12-01",
	}); err != nil {
		t.Fatal(err)
	}

	rows, _ := getIntegrations(t, url, token)
	if !rows[0].Importing || rows[0].ImportedCount != 1 {
		t.Errorf("before the first sync: importing=%v count=%d, want importing with 1 so far", rows[0].Importing, rows[0].ImportedCount)
	}
	if rows[1].Importing || rows[1].ImportedCount != 0 {
		t.Errorf("an unconnected provider: %+v", rows[1])
	}
	if err := store.RecordSync(context.Background(), userID, "strava", time.Now()); err != nil {
		t.Fatal(err)
	}
	if rows, _ := getIntegrations(t, url, token); rows[0].Importing || rows[0].ImportedCount != 1 {
		t.Errorf("after the first sync: importing=%v count=%d, want done with 1", rows[0].Importing, rows[0].ImportedCount)
	}
}

func TestIntegrations_DisconnectDeletingActivities(t *testing.T) {
	url, store, revoked := integrationServer(t)
	pool := testutil.Connect(t)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	activities := db.NewActivityStore(pool)
	ctx := context.Background()
	importRide := func(id string) {
		t.Helper()
		if _, err := activities.UpsertImported(ctx, userID, db.ImportedActivityInput{
			Source: "strava", ExternalID: id, Sport: "cycling", Name: "Ride", StartedAt: time.Now(), LocalDate: "2026-12-01",
		}); err != nil {
			t.Fatal(err)
		}
	}
	count := func() int {
		t.Helper()
		list, err := activities.List(ctx, userID, db.ActivityFilter{Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	if _, err := activities.Create(ctx, userID, db.ActivityInput{Sport: "running", Name: "By hand", StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}

	// Without the choice, imported activities stay.
	connectStrava(t, store, userID)
	importRide("1")
	resp := doRequest(t, http.MethodDelete, url+"/levitate/v1/integrations/strava", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent || count() != 2 {
		t.Fatalf("plain disconnect: got %d with %d activities, want 204 keeping both", resp.StatusCode, count())
	}

	// With it, the provider's imports go; the manual activity stays.
	connectStrava(t, store, userID)
	importRide("2")
	resp = doRequest(t, http.MethodDelete, url+"/levitate/v1/integrations/strava?delete_activities=true", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE ?delete_activities=true: got %d, want 204", resp.StatusCode)
	}
	if count() != 1 {
		t.Errorf("activities left = %d, want only the manual one", count())
	}
	if len(*revoked) != 2 {
		t.Errorf("revoke hook calls = %d, want 2", len(*revoked))
	}

	resp = doRequest(t, http.MethodDelete, url+"/levitate/v1/integrations/strava?delete_activities=maybe", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("delete_activities=maybe: got %d, want 400", resp.StatusCode)
	}
	// Not connected: nothing is deleted.
	importRide("3")
	resp = doRequest(t, http.MethodDelete, url+"/levitate/v1/integrations/strava?delete_activities=true", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound || count() != 2 {
		t.Errorf("not connected: got %d with %d activities, want 404 deleting nothing", resp.StatusCode, count())
	}
	resp = doRequest(t, http.MethodDelete, url+"/levitate/v1/integrations/strava?delete_activities=true", "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("without a token: got %d, want 401", resp.StatusCode)
	}
}
