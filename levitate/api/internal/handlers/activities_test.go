package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func createActivity(t *testing.T, url, token, body string) map[string]any {
	t.Helper()
	resp := doRequest(t, "POST", url+"/levitate/v1/activities", token, body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /activities: got %d, want 201", resp.StatusCode)
	}
	var activity map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&activity); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return activity
}

func listActivities(t *testing.T, url, token, query string) []map[string]any {
	t.Helper()
	resp := doRequest(t, "GET", url+"/levitate/v1/activities"+query, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /activities%s: got %d, want 200", query, resp.StatusCode)
	}
	var activities []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&activities); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return activities
}

func activityNames(activities []map[string]any) []string {
	names := []string{}
	for _, a := range activities {
		names = append(names, a["name"].(string))
	}
	return names
}

const rideBody = `{"sport":"cycling","name":"Morning ride","started_at":"2026-10-04T07:00:00-07:00","duration_seconds":3600,"distance_meters":25000}`

// ── Unauthenticated ──────────────────────────────────────────────────────────

func TestActivities_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	const id = "00000000-0000-0000-0000-000000000000"
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/activities", ""},
		{"GET", "/activities/" + id, ""},
		{"POST", "/activities", rideBody},
		{"PATCH", "/activities/" + id, `{"name":"x"}`},
		{"DELETE", "/activities/" + id, ""},
	} {
		resp := doRequest(t, tc.method, srv.URL+"/levitate/v1"+tc.path, "", tc.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without token: got %d, want 401", tc.method, tc.path, resp.StatusCode)
		}
	}
}

// ── POST /activities ─────────────────────────────────────────────────────────

func TestActivities_Create(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	a := createActivity(t, srv.URL, token, rideBody)
	if a["sport"] != "cycling" || a["name"] != "Morning ride" || a["source"] != "manual" {
		t.Errorf("unexpected activity %v", a)
	}
	if a["local_date"] != "2026-10-04" || a["started_at"] != "2026-10-04T14:00:00Z" {
		t.Errorf("local_date=%v started_at=%v", a["local_date"], a["started_at"])
	}
	if a["duration_seconds"] != 3600.0 || a["distance_meters"] != 25000.0 || a["moving_seconds"] != nil {
		t.Errorf("metrics: %v", a)
	}
}

func TestActivities_Create_IgnoresClientSource(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	a := createActivity(t, srv.URL, token,
		`{"sport":"cycling","name":"Ride","started_at":"2026-10-04T07:00:00Z","source":"strava","external_id":"999","external_url":"https://www.strava.com/activities/999"}`)
	if a["source"] != "manual" || a["external_id"] != nil || a["external_url"] != nil {
		t.Errorf("client-supplied source fields were stored: %v", a)
	}
}

func TestActivities_Create_InvalidInput(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	for _, body := range []string{
		`not json`,
		`{"sport":"cycling","started_at":"2026-10-04T07:00:00Z"}`,
		`{"sport":"cycling","name":"Ride"}`,
		`{"sport":"hovercraft","name":"Ride","started_at":"2026-10-04T07:00:00Z"}`,
		`{"name":"Ride","started_at":"2026-10-04T07:00:00Z"}`,
		`{"sport":"cycling","name":"Ride","started_at":"2026-10-04T07:00:00Z","local_date":"Oct 4"}`,
		`{"sport":"cycling","name":"Ride","started_at":"2026-10-04T07:00:00Z","distance_meters":-1}`,
	} {
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/activities", token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("POST /activities %s: got %d, want 400", body, resp.StatusCode)
		}
	}
}

// ── GET /activities ──────────────────────────────────────────────────────────

func TestActivities_List_RangeSportAndOwner(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	otherToken := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	if got := listActivities(t, srv.URL, token, ""); got == nil || len(got) != 0 {
		t.Errorf("expected empty array, got %v", got)
	}
	createActivity(t, srv.URL, token, `{"sport":"cycling","name":"Oct 1 ride","started_at":"2026-10-01T08:00:00Z"}`)
	createActivity(t, srv.URL, token, `{"sport":"climbing","name":"Oct 3 crag","started_at":"2026-10-03T08:00:00Z"}`)
	createActivity(t, srv.URL, token, `{"sport":"cycling","name":"Oct 6 ride","started_at":"2026-10-06T08:00:00Z"}`)
	createActivity(t, srv.URL, otherToken, `{"sport":"cycling","name":"Not mine","started_at":"2026-10-02T08:00:00Z"}`)

	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"", []string{"Oct 6 ride", "Oct 3 crag", "Oct 1 ride"}},
		{"?from=2026-10-02&to=2026-10-06", []string{"Oct 6 ride", "Oct 3 crag"}},
		{"?sport=cycling", []string{"Oct 6 ride", "Oct 1 ride"}},
		{"?sport=cycling&to=2026-10-05", []string{"Oct 1 ride"}},
		{"?limit=1&offset=1", []string{"Oct 3 crag"}},
	} {
		got := activityNames(listActivities(t, srv.URL, token, tc.query))
		if len(got) != len(tc.want) {
			t.Errorf("GET /activities%s: got %v, want %v", tc.query, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("GET /activities%s: got %v, want %v", tc.query, got, tc.want)
				break
			}
		}
	}
}

func TestActivities_List_InvalidQuery(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	for _, query := range []string{"?from=yesterday", "?to=2026-13-01", "?from=2026-10-05&to=2026-10-01", "?limit=0", "?limit=101", "?offset=-1"} {
		resp := doRequest(t, "GET", srv.URL+"/levitate/v1/activities"+query, token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("GET /activities%s: got %d, want 400", query, resp.StatusCode)
		}
	}
}

// ── GET /activities/{id} ─────────────────────────────────────────────────────

func TestActivities_Get(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	id := createActivity(t, srv.URL, token, rideBody)["id"].(string)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/activities/"+id, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /activities/{id}: got %d, want 200", resp.StatusCode)
	}
	var a map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&a); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if a["id"] != id || a["name"] != "Morning ride" {
		t.Errorf("unexpected activity %v", a)
	}
}

func TestActivities_OtherUsersActivityIsNotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	otherToken := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	theirs := createActivity(t, srv.URL, otherToken, rideBody)["id"].(string)

	for _, id := range []string{theirs, "00000000-0000-0000-0000-000000000000", "not-a-uuid"} {
		for _, tc := range []struct{ method, body string }{
			{"GET", ""},
			{"PATCH", `{"name":"Mine now"}`},
			{"DELETE", ""},
		} {
			resp := doRequest(t, tc.method, srv.URL+"/levitate/v1/activities/"+id, token, tc.body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusNotFound {
				t.Errorf("%s /activities/%s: got %d, want 404", tc.method, id, resp.StatusCode)
			}
		}
	}
	if got := listActivities(t, srv.URL, otherToken, ""); len(got) != 1 || got[0]["name"] != "Morning ride" {
		t.Errorf("the owner's activity changed: %v", got)
	}
}

// ── PATCH /activities/{id} ───────────────────────────────────────────────────

func TestActivities_Patch(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	id := createActivity(t, srv.URL, token, rideBody)["id"].(string)

	resp := doRequest(t, "PATCH", srv.URL+"/levitate/v1/activities/"+id, token,
		`{"name":"Commute","notes":"Headwind","duration_seconds":2700,"sport":"running","source":"strava","started_at":"2020-01-01T00:00:00Z"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /activities/{id}: got %d, want 200", resp.StatusCode)
	}
	var a map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&a); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if a["name"] != "Commute" || a["notes"] != "Headwind" || a["duration_seconds"] != 2700.0 || a["sport"] != "running" {
		t.Errorf("unexpected patched activity %v", a)
	}
	if a["source"] != "manual" || a["started_at"] != "2026-10-04T14:00:00Z" || a["distance_meters"] != 25000.0 {
		t.Errorf("PATCH changed fields it does not take: %v", a)
	}
}

func TestActivities_Patch_ImportedKeepsSource(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	var id string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO activities (user_id, sport, name, started_at, local_date, source, external_id, external_url)
		 VALUES ($1, 'climbing', 'Tick', now(), CURRENT_DATE, 'mountain_project', 'mp-1', 'https://www.mountainproject.com/route/1')
		 RETURNING id`, userID).Scan(&id); err != nil {
		t.Fatal(err)
	}

	resp := doRequest(t, "PATCH", srv.URL+"/levitate/v1/activities/"+id, token, `{"name":"Send","external_id":"mp-2"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH imported: got %d, want 200", resp.StatusCode)
	}
	var a map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&a); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if a["name"] != "Send" || a["source"] != "mountain_project" || a["external_id"] != "mp-1" ||
		a["external_url"] != "https://www.mountainproject.com/route/1" {
		t.Errorf("unexpected patched import %v", a)
	}
}

func TestActivities_Patch_InvalidInput(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	id := createActivity(t, srv.URL, token, rideBody)["id"].(string)

	for _, body := range []string{`not json`, `{"name":""}`, `{"sport":"hovercraft"}`, `{"duration_seconds":-60}`} {
		resp := doRequest(t, "PATCH", srv.URL+"/levitate/v1/activities/"+id, token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("PATCH /activities/{id} %s: got %d, want 400", body, resp.StatusCode)
		}
	}
}

// ── DELETE /activities/{id} ──────────────────────────────────────────────────

func TestActivities_Delete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "activity_tombstones", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	id := createActivity(t, srv.URL, token, rideBody)["id"].(string)

	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/activities/"+id, token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /activities/{id}: got %d, want 204", resp.StatusCode)
	}
	if got := listActivities(t, srv.URL, token, ""); len(got) != 0 {
		t.Errorf("expected activity removed, got %v", got)
	}
	var tombstones int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM activity_tombstones`).Scan(&tombstones); err != nil || tombstones != 0 {
		t.Errorf("manual delete left %d tombstones (err=%v), want 0", tombstones, err)
	}

	resp = doRequest(t, "DELETE", srv.URL+"/levitate/v1/activities/"+id, token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("DELETE /activities/{id} twice: got %d, want 404", resp.StatusCode)
	}
}

func TestActivities_Delete_ImportedRecordsTombstone(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "activity_tombstones", "users")
	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	var id string
	if err := pool.QueryRow(ctx,
		`INSERT INTO activities (user_id, sport, name, started_at, local_date, source, external_id)
		 VALUES ($1, 'cycling', 'Imported ride', now(), CURRENT_DATE, 'strava', '4242') RETURNING id`, userID).Scan(&id); err != nil {
		t.Fatal(err)
	}

	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/activities/"+id, token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE imported: got %d, want 204", resp.StatusCode)
	}
	var owner, source, externalID string
	if err := pool.QueryRow(ctx, `SELECT user_id, source, external_id FROM activity_tombstones`).Scan(&owner, &source, &externalID); err != nil {
		t.Fatalf("tombstone: %v", err)
	}
	if owner != userID || source != "strava" || externalID != "4242" {
		t.Errorf("tombstone: got %s %s/%s", owner, source, externalID)
	}
}

func TestActivities_Create_RetryWithClientIDIsOneActivity(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	body := `{"client_id":"0b6f2d9e-8c1a-4e3b-9d7f-2a4c6e8b0d1f","sport":"cycling","name":"Offline ride","started_at":"2026-12-17T12:00:00Z"}`
	first := createActivity(t, srv.URL, token, body)
	second := createActivity(t, srv.URL, token, body)
	if first["id"] != second["id"] || first["client_id"] != "0b6f2d9e-8c1a-4e3b-9d7f-2a4c6e8b0d1f" {
		t.Errorf("retry made %v then %v, want one activity", first["id"], second["id"])
	}
	if got := listActivities(t, srv.URL, token, ""); len(got) != 1 {
		t.Errorf("GET /activities: %d activities, want 1", len(got))
	}

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/activities", token,
		`{"client_id":"not-a-uuid","sport":"cycling","name":"Ride","started_at":"2026-12-17T12:00:00Z"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("POST /activities with a malformed client_id: got %d, want 400", resp.StatusCode)
	}
}
