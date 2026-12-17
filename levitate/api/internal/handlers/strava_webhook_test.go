package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

const stravaWebhook = "/levitate/v1/integrations/strava/webhook"

// stravaRide is the activity Strava answers for id, owned by athlete 4242
// (the athlete the stub's token exchange connects).
func stravaRide(id int64, name string) map[string]any {
	return map[string]any{
		"id": id, "name": name, "sport_type": "GravelRide", "type": "Ride",
		"start_date": "2026-12-01T23:30:00Z", "start_date_local": "2026-12-01T15:30:00Z",
		"elapsed_time": 4000, "moving_time": 3600, "distance": 25000.5, "total_elevation_gain": 310.0,
		"athlete": map[string]any{"id": 4242},
		// Never stored: no map, no heart rate, no photos.
		"map": map[string]any{"summary_polyline": "abc"}, "average_heartrate": 140.0,
	}
}

func (s *stravaStub) setActivity(id string, a map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a == nil {
		delete(s.activities, id)
		return
	}
	s.activities[id] = a
}

func (s *stravaStub) fetches() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.fetchTokens...)
}

// connectedRider is a user who connected Strava through the real flow, with
// its backfill finished.
func connectedRider(t *testing.T, env stravaEnv) (userID, token string) {
	t.Helper()
	pool := testutil.Connect(t)
	userID = testutil.User(t, pool)
	token = testutil.SignedToken(t, userID, testSecret)
	authorize := startConnect(t, env, token, "")
	assertResult(t, finishConnect(t, env, authorize, url.Values{"code": {"c"}, "scope": {"read,activity:read"}}),
		stravaSite+"/settings/integrations", "connected")
	env.importer.Wait()
	return userID, token
}

func postEvent(t *testing.T, env stravaEnv, objectType, aspect string, objectID, ownerID int64, updates map[string]any) int {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"object_type": objectType, "aspect_type": aspect, "object_id": objectID, "owner_id": ownerID,
		"subscription_id": 1, "event_time": time.Now().Unix(), "updates": updates,
	})
	resp := doRequest(t, http.MethodPost, env.url+stravaWebhook, "", string(body))
	resp.Body.Close()
	return resp.StatusCode
}

type activityRow struct {
	ID                  string   `json:"id"`
	Sport               string   `json:"sport"`
	Name                string   `json:"name"`
	LocalDate           string   `json:"local_date"`
	DurationSeconds     *int     `json:"duration_seconds"`
	MovingSeconds       *int     `json:"moving_seconds"`
	DistanceMeters      *float64 `json:"distance_meters"`
	ElevationGainMeters *float64 `json:"elevation_gain_meters"`
	Notes               *string  `json:"notes"`
	Source              string   `json:"source"`
	ExternalID          *string  `json:"external_id"`
	ExternalURL         *string  `json:"external_url"`
}

func listStravaActivities(t *testing.T, env stravaEnv, token string) ([]activityRow, string) {
	t.Helper()
	resp := doRequest(t, http.MethodGet, env.url+"/levitate/v1/activities", token, "")
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /activities: got %d", resp.StatusCode)
	}
	var rows []activityRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	return rows, string(raw)
}

func TestStravaWebhook_Validation(t *testing.T) {
	env := stravaServer(t, true)
	get := func(base, verifyToken string) (int, string) {
		q := url.Values{"hub.mode": {"subscribe"}, "hub.challenge": {"challenge-15f7d1a91c1f40f8a748fd134752feb3"}, "hub.verify_token": {verifyToken}}
		resp := doRequest(t, http.MethodGet, base+stravaWebhook+"?"+q.Encode(), "", "")
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(raw)
	}

	status, body := get(env.url, stravaVerifyToken)
	var echoed map[string]string
	if status != http.StatusOK || json.Unmarshal([]byte(body), &echoed) != nil || echoed["hub.challenge"] != "challenge-15f7d1a91c1f40f8a748fd134752feb3" {
		t.Errorf("validation with the right token: %d %s, want 200 echoing hub.challenge", status, body)
	}
	for _, wrong := range []string{"not-it", ""} {
		if status, _ := get(env.url, wrong); status != http.StatusForbidden {
			t.Errorf("validation with token %q: got %d, want 403", wrong, status)
		}
	}

	// A server with no verify token configured validates nothing.
	unconfigured := testutil.NewServer(t, testutil.Connect(t), testSecret)
	if status, _ := get(unconfigured.URL, ""); status != http.StatusForbidden {
		t.Errorf("validation with no token configured: got %d, want 403", status)
	}
}

func TestStravaWebhook_CreateUpdateDelete(t *testing.T) {
	env := stravaServer(t, true)
	userID, token := connectedRider(t, env)
	env.stub.setActivity("901", stravaRide(901, "Lunch Ride"))

	if status := postEvent(t, env, "activity", "create", 901, 4242, nil); status != http.StatusOK {
		t.Fatalf("create event: got %d, want 200", status)
	}
	env.importer.Wait()
	rows, raw := listStravaActivities(t, env, token)
	if len(rows) != 1 {
		t.Fatalf("activities after create = %d, want 1", len(rows))
	}
	a := rows[0]
	if a.Source != "strava" || a.ExternalID == nil || *a.ExternalID != "901" || a.ExternalURL == nil ||
		*a.ExternalURL != "https://www.strava.com/activities/901" || a.Sport != "cycling" || a.Name != "Lunch Ride" ||
		a.LocalDate != "2026-12-01" || *a.DurationSeconds != 4000 || *a.MovingSeconds != 3600 ||
		*a.DistanceMeters != 25000.5 || *a.ElevationGainMeters != 310 {
		t.Errorf("imported = %s", raw)
	}
	if fetches := env.stub.fetches(); len(fetches) != 1 || fetches[0] != "Bearer strava-access" {
		t.Errorf("fetches = %v, want one with the connection's token", fetches)
	}

	// Only its owner sees it.
	other := testutil.SignedToken(t, testutil.User(t, testutil.Connect(t)), testSecret)
	if rows, _ := listStravaActivities(t, env, other); len(rows) != 0 {
		t.Errorf("another user lists %d Strava activities", len(rows))
	}
	resp := doRequest(t, http.MethodGet, env.url+"/levitate/v1/activities/"+a.ID, other, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("another user's GET of the activity: got %d, want 404", resp.StatusCode)
	}

	// A duplicate event changes nothing.
	postEvent(t, env, "activity", "create", 901, 4242, nil)
	env.importer.Wait()
	if rows, _ := listStravaActivities(t, env, token); len(rows) != 1 || rows[0].ID != a.ID {
		t.Errorf("duplicate create: %d rows, want the one row", len(rows))
	}

	// The user's notes survive an update; the name follows Strava.
	resp = doRequest(t, http.MethodPatch, env.url+"/levitate/v1/activities/"+a.ID, token, `{"notes":"windy"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH notes: got %d", resp.StatusCode)
	}
	env.stub.setActivity("901", stravaRide(901, "Windy Lunch Ride"))
	postEvent(t, env, "activity", "update", 901, 4242, map[string]any{"title": "Windy Lunch Ride"})
	env.importer.Wait()
	rows, _ = listStravaActivities(t, env, token)
	if len(rows) != 1 || rows[0].Name != "Windy Lunch Ride" || rows[0].Notes == nil || *rows[0].Notes != "windy" {
		t.Errorf("after update: %+v, want the new name and the user's notes", rows)
	}

	// Deleted on Strava: the delete event is confirmed and followed.
	env.stub.setActivity("901", nil)
	postEvent(t, env, "activity", "delete", 901, 4242, nil)
	env.importer.Wait()
	if rows, _ := listStravaActivities(t, env, token); len(rows) != 0 {
		t.Errorf("after delete: %d rows, want 0", len(rows))
	}
	if _, err := env.store.Tokens(context.Background(), userID, "strava"); err != nil {
		t.Errorf("connection lost: %v", err)
	}
	assertNoTokens(t, env, raw)
}

func TestStravaWebhook_DeletedHereStaysDeleted(t *testing.T) {
	env := stravaServer(t, true)
	_, token := connectedRider(t, env)
	env.stub.setActivity("902", stravaRide(902, "Commute"))
	postEvent(t, env, "activity", "create", 902, 4242, nil)
	env.importer.Wait()
	rows, _ := listStravaActivities(t, env, token)
	if len(rows) != 1 {
		t.Fatalf("activities = %d, want 1", len(rows))
	}
	resp := doRequest(t, http.MethodDelete, env.url+"/levitate/v1/activities/"+rows[0].ID, token, "")
	resp.Body.Close()

	postEvent(t, env, "activity", "update", 902, 4242, map[string]any{"title": "Commute home"})
	env.importer.Wait()
	if rows, _ := listStravaActivities(t, env, token); len(rows) != 0 {
		t.Errorf("an activity the user deleted came back on update: %+v", rows)
	}
}

func TestStravaWebhook_UnknownAthleteIgnored(t *testing.T) {
	env := stravaServer(t, true)
	_, token := connectedRider(t, env)
	env.stub.setActivity("903", stravaRide(903, "Not ours"))

	if status := postEvent(t, env, "activity", "create", 903, 9999, nil); status != http.StatusOK {
		t.Fatalf("event for an unknown athlete: got %d, want 200", status)
	}
	// Owner 4242 named, but the activity Strava answers is someone else's.
	someoneElses := stravaRide(904, "Theirs")
	someoneElses["athlete"] = map[string]any{"id": 1}
	env.stub.setActivity("904", someoneElses)
	postEvent(t, env, "activity", "create", 904, 4242, nil)
	env.importer.Wait()

	if fetches := env.stub.fetches(); len(fetches) != 1 {
		t.Errorf("fetches = %d, want only the one for the connected athlete", len(fetches))
	}
	if rows, _ := listStravaActivities(t, env, token); len(rows) != 0 {
		t.Errorf("imported %+v from an event not about this athlete's activity", rows)
	}
}

func TestStravaWebhook_ForgedDeleteChangesNothing(t *testing.T) {
	env := stravaServer(t, true)
	_, token := connectedRider(t, env)
	env.stub.setActivity("908", stravaRide(908, "Still on Strava"))
	postEvent(t, env, "activity", "create", 908, 4242, nil)
	env.importer.Wait()

	// The webhook is public: a delete for an activity Strava still has is
	// not Strava's, and the import keeps it.
	if status := postEvent(t, env, "activity", "delete", 908, 4242, nil); status != http.StatusOK {
		t.Fatalf("delete event: got %d, want 200", status)
	}
	env.importer.Wait()
	if rows, _ := listStravaActivities(t, env, token); len(rows) != 1 || rows[0].Name != "Still on Strava" {
		t.Errorf("after a forged delete: %+v, want the activity kept", rows)
	}
}

func TestStravaWebhook_ForgedDeauthorizationChangesNothing(t *testing.T) {
	env := stravaServer(t, true)
	userID, token := connectedRider(t, env)

	// Strava still accepts the athlete's token, so the athlete did not
	// revoke Levitate: the event was not Strava's.
	postEvent(t, env, "athlete", "update", 4242, 4242, map[string]any{"authorized": "false"})
	env.importer.Wait()
	if _, err := env.store.Tokens(context.Background(), userID, "strava"); err != nil {
		t.Errorf("a forged deauthorization removed the connection: %v", err)
	}
	if rows, _ := getIntegrations(t, env.url, token); !rows[0].Connected || rows[0].Status == nil || *rows[0].Status != "connected" {
		t.Errorf("strava = %+v after a forged deauthorization, want still connected", rows[0])
	}
}

func TestStravaWebhook_Deauthorization(t *testing.T) {
	env := stravaServer(t, true)
	userID, token := connectedRider(t, env)
	env.stub.setActivity("905", stravaRide(905, "Kept"))
	postEvent(t, env, "activity", "create", 905, 4242, nil)
	env.importer.Wait()

	// The athlete revoked Levitate on Strava, which now refuses the token.
	env.stub.mu.Lock()
	env.stub.revoked = true
	env.stub.mu.Unlock()
	postEvent(t, env, "athlete", "update", 4242, 4242, map[string]any{"authorized": "false"})
	env.importer.Wait()
	if _, err := env.store.Tokens(context.Background(), userID, "strava"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("tokens after deauthorization: got %v, want none", err)
	}
	if rows, _ := getIntegrations(t, env.url, token); rows[0].Connected {
		t.Errorf("strava still connected after deauthorization")
	}
	if rows, _ := listStravaActivities(t, env, token); len(rows) != 1 {
		t.Errorf("imported activities = %d after deauthorization, want them kept", len(rows))
	}
}

func TestStravaWebhook_AnswersWhileTheFetchIsSlow(t *testing.T) {
	env := stravaServer(t, true)
	_, token := connectedRider(t, env)
	env.stub.setActivity("906", stravaRide(906, "Slow"))
	hold := make(chan struct{})
	env.stub.mu.Lock()
	env.stub.hold = hold
	env.stub.mu.Unlock()

	started := time.Now()
	status := postEvent(t, env, "activity", "create", 906, 4242, nil)
	if elapsed := time.Since(started); status != http.StatusOK || elapsed > time.Second {
		t.Errorf("webhook answered %d after %v while the fetch was held, want 200 well within Strava's 2 s", status, elapsed)
	}
	close(hold)
	env.importer.Wait()
	if rows, _ := listStravaActivities(t, env, token); len(rows) != 1 {
		t.Errorf("activities after the slow fetch = %d, want 1", len(rows))
	}
}

func TestStravaWebhook_InvalidEvent(t *testing.T) {
	env := stravaServer(t, true)
	resp := doRequest(t, http.MethodPost, env.url+stravaWebhook, "", `not json`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("malformed event: got %d, want 400", resp.StatusCode)
	}
}

func TestStrava_ConnectBackfills(t *testing.T) {
	env := stravaServer(t, true)
	ride := stravaRide(907, "Yesterday")
	yesterday := time.Now().AddDate(0, 0, -1).UTC()
	ride["start_date"] = yesterday.Format(time.RFC3339)
	ride["start_date_local"] = yesterday.Format("2006-01-02T15:04:05Z")
	env.stub.setActivity("907", ride)

	_, token := connectedRider(t, env)
	if rows, _ := listStravaActivities(t, env, token); len(rows) != 1 || rows[0].Name != "Yesterday" {
		t.Errorf("after connect: %+v, want the recent ride backfilled", rows)
	}
	rows, _ := getIntegrations(t, env.url, token)
	if rows[0].Importing || rows[0].ImportedCount != 1 || rows[0].LastSyncAt == nil {
		t.Errorf("after the backfill: %+v, want done, with 1 imported and a sync recorded", rows[0])
	}
}

func TestStrava_FailedBackfillSaysSo(t *testing.T) {
	env := stravaServer(t, true)
	env.stub.mu.Lock()
	env.stub.listStatus = http.StatusInternalServerError
	env.stub.mu.Unlock()

	_, token := connectedRider(t, env)
	rows, _ := getIntegrations(t, env.url, token)
	if !rows[0].Connected || rows[0].Importing || rows[0].LastError == nil {
		t.Errorf("after a failed backfill: %+v, want connected, no longer importing, with the reason", rows[0])
	}
}
