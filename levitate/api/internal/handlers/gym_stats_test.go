package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

func truncateGymStats(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	testutil.Truncate(t, pool, "set_logs", "workout_logs", "gym_inventory", "user_gyms", "gyms", "exercises", "machine_types", "user_profiles", "users")
}

// seedGymStats makes a gym whose five members each logged a set on the same
// machine two weeks ago, so every figure is ok. It returns the gym, the
// members, and every string that identifies one of them.
func seedGymStats(t *testing.T, pool *pgxpool.Pool) (gymID string, members, identifying []string) {
	t.Helper()
	ctx := context.Background()
	insert := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	gymID = insert(`INSERT INTO gyms (name, catalog_status, longitude) VALUES ('Handler Stats Gym', 'approved', -74) RETURNING id`)
	machineID := insert(`INSERT INTO machine_types (brand, name) VALUES ('Acme', 'Leg Press') RETURNING id`)
	insert(`INSERT INTO gym_inventory (gym_id, kind, item_id, status) VALUES ($1, 'machine_type', $2, 'approved') RETURNING id`, gymID, machineID)
	exerciseID := insert(`INSERT INTO exercises (name, is_custom, catalog_status, machine_type_id) VALUES ('Handler Leg Press', false, 'approved', $1) RETURNING id`, machineID)
	for i := range 5 {
		userID := testutil.UserWithProfile(t, pool, "user")
		name, handle, displayName := fmt.Sprintf("Member Name %d", i), fmt.Sprintf("member_handle_%d", i), fmt.Sprintf("Shown As %d", i)
		email := insert(`UPDATE user_profiles SET name = $2, handle = $3, display_name = $4 WHERE id = $1 RETURNING email`, userID, name, handle, displayName)
		userEmail := insert(`SELECT email FROM users WHERE id = $1`, userID)
		if _, err := pool.Exec(ctx, `INSERT INTO user_gyms (user_id, gym_id) VALUES ($1, $2)`, userID, gymID); err != nil {
			t.Fatal(err)
		}
		logID := insert(`INSERT INTO workout_logs (created_by, gym_id, date) VALUES ($1, $2, $3) RETURNING id`, userID, gymID, time.Now().AddDate(0, 0, -14))
		insert(`INSERT INTO set_logs (workout_log_id, set_number, chosen_exercise_id) VALUES ($1, 1, $2) RETURNING id`, logID, exerciseID)
		members = append(members, userID)
		identifying = append(identifying, userID, name, handle, displayName, email, userEmail, logID)
	}
	return gymID, members, identifying
}

func getGymStats(t *testing.T, srvURL, gymID, token string, wantStatus int) map[string]any {
	t.Helper()
	resp := doRequest(t, http.MethodGet, srvURL+"/levitate/v1/gyms/"+gymID+"/stats", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("GET /gyms/%s/stats: got %d, want %d", gymID, resp.StatusCode, wantStatus)
	}
	if wantStatus != http.StatusOK {
		return nil
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestGymStats_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	getGymStats(t, srv.URL, "00000000-0000-0000-0000-000000000000", "", http.StatusUnauthorized)
}

func TestGymStats_BadIDAndNotAMember(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateGymStats(t, pool)
	gymID, _, _ := seedGymStats(t, pool)
	token := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "user"), testSecret)

	getGymStats(t, srv.URL, "not-a-uuid", token, http.StatusBadRequest)
	getGymStats(t, srv.URL, gymID, token, http.StatusNotFound)
	getGymStats(t, srv.URL, "00000000-0000-0000-0000-000000000000", token, http.StatusNotFound)
}

// Every key of a full response is a documented one, and no string in it
// identifies a member.
func TestGymStats_ResponseCarriesTotalsOnly(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateGymStats(t, pool)
	gymID, members, identifying := seedGymStats(t, pool)
	body := getGymStats(t, srv.URL, gymID, testutil.SignedToken(t, members[0], testSecret), http.StatusOK)

	documented := map[string]bool{
		"gym_id": false, "minimum_members": false,
		"window": false, "window.weeks": false, "window.from": false, "window.to": false,
		"members": false, "members.state": false, "members.count": false,
		"sessions_per_week": false, "sessions_per_week.state": false, "sessions_per_week.value": false,
		"busiest_times": false, "busiest_times.state": false, "busiest_times.day_parts": false,
		"top_exercises": false, "top_exercises.state": false, "top_exercises.items": false,
		"top_exercises.items.id": false, "top_exercises.items.name": false,
		"top_machines": false, "top_machines.state": false, "top_machines.items": false,
		"top_machines.items.id": false, "top_machines.items.name": false,
	}
	checkString := func(path, s string) {
		for _, secret := range identifying {
			if strings.Contains(strings.ToLower(s), strings.ToLower(secret)) {
				t.Errorf("%s: %q identifies a member (%q)", path, s, secret)
			}
		}
	}
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch v := v.(type) {
		case map[string]any:
			for key, child := range v {
				childPath := strings.TrimPrefix(path+"."+key, ".")
				checkString(childPath, key)
				if _, ok := documented[childPath]; !ok {
					t.Errorf("undocumented key %s", childPath)
				}
				documented[childPath] = true
				walk(childPath, child)
			}
		case []any:
			for _, child := range v {
				walk(path, child)
			}
		case string:
			checkString(path, v)
		}
	}
	walk("", body)
	for path, seen := range documented {
		if !seen {
			t.Errorf("a full response lacks %s", path)
		}
	}
	for _, figure := range []string{"members", "sessions_per_week", "busiest_times", "top_exercises", "top_machines"} {
		if state := body[figure].(map[string]any)["state"]; state != "ok" {
			t.Errorf("%s state = %v, want ok", figure, state)
		}
	}
	if body["gym_id"] != gymID || body["minimum_members"] != float64(5) {
		t.Errorf("gym_id %v, minimum_members %v; want %s, 5", body["gym_id"], body["minimum_members"], gymID)
	}
}

// A member who opted out still reads the stats, and the figures that had five
// members behind them carry no value.
func TestGymStats_OptedOutMemberStillReads(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateGymStats(t, pool)
	gymID, members, _ := seedGymStats(t, pool)
	token := testutil.SignedToken(t, members[0], testSecret)

	catalogCount := func() any {
		t.Helper()
		resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/gym-catalog?q=Handler+Stats+Gym", token, "")
		defer resp.Body.Close()
		var gyms []map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&gyms); err != nil {
			t.Fatal(err)
		}
		if len(gyms) != 1 {
			t.Fatalf("GET /gym-catalog: %d gyms, want 1", len(gyms))
		}
		return gyms[0]["member_count"]
	}
	if got := catalogCount(); got != float64(5) {
		t.Errorf("member_count = %v, want 5", got)
	}
	resp := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me", token, `{"include_in_gym_stats":false}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /me: got %d, want 200", resp.StatusCode)
	}
	if got := catalogCount(); got != float64(4) {
		t.Errorf("member_count after the opt-out = %v, want 4", got)
	}

	body := getGymStats(t, srv.URL, gymID, token, http.StatusOK)
	got, err := json.Marshal([]any{body["members"], body["sessions_per_week"], body["busiest_times"], body["top_exercises"], body["top_machines"]})
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"state":"insufficient"},{"state":"insufficient"},{"day_parts":[],"state":"insufficient"},{"items":[],"state":"insufficient"},{"items":[],"state":"insufficient"}]`
	if string(got) != want {
		t.Errorf("figures = %s, want %s", got, want)
	}
}

func TestPatchMe_IncludeInGymStats(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateGymStats(t, pool)
	// No profile yet: GET /user-profile makes it.
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	want := func(when string, included bool) {
		t.Helper()
		resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/user-profile", token, "")
		defer resp.Body.Close()
		var p map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
			t.Fatal(err)
		}
		if p["include_in_gym_stats"] != included {
			t.Errorf("%s: include_in_gym_stats = %v, want %v", when, p["include_in_gym_stats"], included)
		}
	}
	patch := func(body string) {
		t.Helper()
		resp := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me", token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("PATCH /me %s: got %d, want 200", body, resp.StatusCode)
		}
	}
	want("a new profile", true)
	patch(`{"include_in_gym_stats":false}`)
	want("after PATCH false", false)
	patch(`{"bio":"Lifting"}`)
	want("after a PATCH without it", false)
	patch(`{"include_in_gym_stats":true}`)
	want("after PATCH true", true)
}
