package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

const appleHealthImportPath = "/levitate/v1/activities/import/apple-health"

type appleHealthResult struct {
	Imported         int `json:"imported"`
	Updated          int `json:"updated"`
	SkippedDuplicate int `json:"skipped_duplicate"`
	SkippedDeleted   int `json:"skipped_deleted"`
	Removed          int `json:"removed"`
}

// healthItem is an hour's walk starting at start, as the app sends it.
func healthItem(externalID string, start time.Time) string {
	return fmt.Sprintf(`{"external_id":%q,"sport":"walking","name":"Walk","started_at":%q,"ended_at":%q,`+
		`"local_date":%q,"duration_seconds":3600,"distance_meters":4000,"elevation_gain_meters":12}`,
		externalID, start.Format(time.RFC3339), start.Add(time.Hour).Format(time.RFC3339), start.Format(time.DateOnly))
}

func postHealth(t *testing.T, url, token, body string, want int) appleHealthResult {
	t.Helper()
	resp := doRequest(t, "POST", url+appleHealthImportPath, token, body)
	defer resp.Body.Close()
	if resp.StatusCode != want {
		t.Fatalf("POST %s: got %d, want %d", appleHealthImportPath, resp.StatusCode, want)
	}
	var result appleHealthResult
	if want == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	return result
}

func TestImportAppleHealth_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	postHealth(t, srv.URL, "", `{"workouts":[]}`, http.StatusUnauthorized)
}

func TestImportAppleHealth_BatchRepeatAndDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "integration_connections", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	start := time.Date(2026, 12, 1, 7, 0, 0, 0, time.UTC)
	batch := `{"workouts":[` + healthItem("A", start) + `,` + healthItem("B", start.Add(24*time.Hour)) + `]}`

	if got := postHealth(t, srv.URL, token, batch, http.StatusOK); got != (appleHealthResult{Imported: 2}) {
		t.Errorf("first batch = %+v, want 2 imported", got)
	}
	activities := listActivities(t, srv.URL, token, "")
	if len(activities) != 2 || activities[0]["source"] != "apple_health" || activities[0]["sport"] != "walking" {
		t.Errorf("activities = %+v", activities)
	}
	if got := postHealth(t, srv.URL, token, batch, http.StatusOK); got != (appleHealthResult{Updated: 2}) {
		t.Errorf("repeat batch = %+v, want 2 updated", got)
	}
	if got := postHealth(t, srv.URL, token, `{"deleted":["A"]}`, http.StatusOK); got != (appleHealthResult{Removed: 1}) {
		t.Errorf("deletion = %+v, want 1 removed", got)
	}
	if activities := listActivities(t, srv.URL, token, ""); len(activities) != 1 || activities[0]["external_id"] != "B" {
		t.Errorf("after the deletion: %+v", activities)
	}
}

func TestImportAppleHealth_TombstonedIsSkipped(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "activity_tombstones", "integration_connections", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	batch := `{"workouts":[` + healthItem("A", time.Date(2026, 12, 1, 7, 0, 0, 0, time.UTC)) + `]}`

	postHealth(t, srv.URL, token, batch, http.StatusOK)
	id := listActivities(t, srv.URL, token, "")[0]["id"].(string)
	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/activities/"+id, token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE: got %d", resp.StatusCode)
	}
	if got := postHealth(t, srv.URL, token, batch, http.StatusOK); got != (appleHealthResult{SkippedDeleted: 1}) {
		t.Errorf("batch after a delete = %+v, want 1 skipped_deleted", got)
	}
	if activities := listActivities(t, srv.URL, token, ""); len(activities) != 0 {
		t.Errorf("a deleted workout came back: %+v", activities)
	}
}

func TestImportAppleHealth_SkipsWhatStravaHas(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "integration_connections", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	start := time.Date(2026, 12, 1, 7, 0, 0, 0, time.UTC)
	duration := 3600
	if _, err := db.NewActivityStore(pool).UpsertImported(context.Background(), userID, db.ImportedActivityInput{
		Source: "strava", ExternalID: "1", Sport: "running", Name: "Run", StartedAt: start, LocalDate: "2026-12-01",
		DurationSeconds: &duration,
	}); err != nil {
		t.Fatal(err)
	}
	batch := `{"workouts":[` + healthItem("watch-run", start.Add(2*time.Minute)) + `]}`
	if got := postHealth(t, srv.URL, token, batch, http.StatusOK); got != (appleHealthResult{SkippedDuplicate: 1}) {
		t.Errorf("Health over a Strava run = %+v, want 1 skipped_duplicate", got)
	}
	if activities := listActivities(t, srv.URL, token, ""); len(activities) != 1 || activities[0]["source"] != "strava" {
		t.Errorf("activities = %+v, want only the Strava run", activities)
	}
}

func TestImportAppleHealth_InvalidInput(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "integration_connections", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	start := time.Date(2026, 12, 1, 7, 0, 0, 0, time.UTC)

	items := make([]string, 201)
	for i := range items {
		items[i] = healthItem(fmt.Sprint(i), start.Add(time.Duration(i)*2*time.Hour))
	}
	for name, body := range map[string]string{
		"not JSON":       `{`,
		"201 workouts":   `{"workouts":[` + strings.Join(items, ",") + `]}`,
		"no external_id": `{"workouts":[` + healthItem("", start) + `]}`,
		"no started_at":  `{"workouts":[{"external_id":"A","sport":"walking","name":"Walk"}]}`,
	} {
		resp := doRequest(t, "POST", srv.URL+appleHealthImportPath, token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", name, resp.StatusCode)
		}
	}
	if activities := listActivities(t, srv.URL, token, ""); len(activities) != 0 {
		t.Errorf("a refused batch wrote %d activities", len(activities))
	}
	if got := postHealth(t, srv.URL, token, `{"workouts":[`+strings.Join(items[:200], ",")+`]}`, http.StatusOK); got.Imported != 200 {
		t.Errorf("a batch of 200 = %+v, want 200 imported", got)
	}
}

func TestIntegrations_AppleHealth(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "integration_connections", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	health := func() integrationRow {
		rows, _ := getIntegrations(t, srv.URL, token)
		for _, r := range rows {
			if r.Provider == "apple_health" {
				return r
			}
		}
		t.Fatalf("apple_health not listed in %+v", rows)
		return integrationRow{}
	}
	if h := health(); !h.Available || h.Connected || h.Kind != "device" || h.LastSyncAt != nil {
		t.Errorf("before any batch: %+v, want available, a device, not connected", h)
	}
	postHealth(t, srv.URL, token, `{"workouts":[`+healthItem("A", time.Date(2026, 12, 1, 7, 0, 0, 0, time.UTC))+`]}`, http.StatusOK)
	if h := health(); !h.Connected || h.LastSyncAt == nil || h.Importing || h.ImportedCount != 1 {
		t.Errorf("after a batch: %+v, want connected with its last batch's time and 1 imported", h)
	}

	// Disconnecting keeps the activities unless asked.
	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/integrations/apple_health", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /integrations/apple_health: got %d, want 204", resp.StatusCode)
	}
	if h := health(); h.Connected {
		t.Errorf("still connected after disconnect")
	}
	if activities := listActivities(t, srv.URL, token, ""); len(activities) != 1 {
		t.Errorf("a plain disconnect removed activities: %d left", len(activities))
	}

	postHealth(t, srv.URL, token, `{}`, http.StatusOK)
	resp = doRequest(t, "DELETE", srv.URL+"/levitate/v1/integrations/apple_health?delete_activities=true", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE ?delete_activities=true: got %d, want 204", resp.StatusCode)
	}
	if activities := listActivities(t, srv.URL, token, ""); len(activities) != 0 {
		t.Errorf("delete_activities=true left %d activities", len(activities))
	}

	for query, want := range map[string]int{
		"?delete_activities=true":                      http.StatusNotFound, // no longer connected
		"?delete_activities=yes":                       http.StatusBadRequest,
		"?delete_activities=true&delete_calendar=true": http.StatusBadRequest,
	} {
		resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/integrations/apple_health"+query, token, "")
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("DELETE %s: got %d, want %d", query, resp.StatusCode, want)
		}
	}
}
