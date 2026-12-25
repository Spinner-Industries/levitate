package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

type gettingStartedBody struct {
	Steps []struct {
		Key       string   `json:"key"`
		Done      bool     `json:"done"`
		Providers []string `json:"providers"`
	} `json:"steps"`
	Complete    bool       `json:"complete"`
	DismissedAt *time.Time `json:"dismissed_at"`
}

func (b gettingStartedBody) step(key string) (done bool, providers []string, ok bool) {
	for _, s := range b.Steps {
		if s.Key == key {
			return s.Done, s.Providers, true
		}
	}
	return false, nil, false
}

func (b gettingStartedBody) keys() []string {
	var keys []string
	for _, s := range b.Steps {
		keys = append(keys, s.Key)
	}
	return keys
}

// gettingStartedServer is a server with registry (nil: the default, where
// only apple_health is an available importing provider) and a user with a
// profile.
func gettingStartedServer(t *testing.T, registry *integrations.Registry) (url string, pool *pgxpool.Pool, userID, token string) {
	t.Helper()
	pool = testutil.Connect(t)
	testutil.Truncate(t, pool, "workout_logs", "user_profiles", "users")
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{Integrations: registry})
	userID = testutil.UserWithProfile(t, pool, "user")
	return srv.URL, pool, userID, testutil.SignedToken(t, userID, testSecret)
}

func gettingStarted(t *testing.T, method, url, token string) gettingStartedBody {
	t.Helper()
	path := url + "/levitate/v1/user-profile/getting-started"
	if method == "POST" {
		path += "/dismiss"
	}
	resp := doRequest(t, method, path, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s %s: got %d, want 200", method, path, resp.StatusCode)
	}
	var body gettingStartedBody
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return body
}

func execOrFatal(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func connectProvider(t *testing.T, pool *pgxpool.Pool, userID, provider string) {
	t.Helper()
	execOrFatal(t, pool, `INSERT INTO integration_connections (user_id, provider, external_account_id, access_token_encrypted) VALUES ($1, $2, '1', '\x01')`, userID, provider)
}

func TestGettingStarted_NewUser(t *testing.T) {
	url, _, _, token := gettingStartedServer(t, nil)

	body := gettingStarted(t, "GET", url, token)
	want := []string{"schedule_workout", "finish_session", "add_activity", "connect_integration"}
	if got := body.keys(); !slices.Equal(got, want) {
		t.Fatalf("steps: got %v, want %v", got, want)
	}
	for _, s := range body.Steps {
		if s.Done {
			t.Errorf("%s: done for a new user", s.Key)
		}
	}
	if _, providers, _ := body.step("connect_integration"); !slices.Equal(providers, []string{"apple_health"}) {
		t.Errorf("providers: got %v, want [apple_health]", providers)
	}
	if body.Complete || body.DismissedAt != nil {
		t.Errorf("complete, dismissed_at: got %v, %v, want false, null", body.Complete, body.DismissedAt)
	}
}

func TestGettingStarted_ConnectIntegration(t *testing.T) {
	url, pool, userID, token := gettingStartedServer(t, nil)

	connectProvider(t, pool, userID, "google_calendar")
	if done, _, _ := gettingStarted(t, "GET", url, token).step("connect_integration"); done {
		t.Error("a google_calendar connection ticked connect_integration")
	}

	// Strava imports activities, but this registry has it unavailable.
	connectProvider(t, pool, userID, "strava")
	done, providers, _ := gettingStarted(t, "GET", url, token).step("connect_integration")
	if done {
		t.Error("a connection to an unavailable provider ticked connect_integration")
	}
	if slices.Contains(providers, "strava") {
		t.Errorf("providers: got %v, want no strava", providers)
	}

	connectProvider(t, pool, userID, "apple_health")
	if done, _, _ := gettingStarted(t, "GET", url, token).step("connect_integration"); !done {
		t.Error("an apple_health connection did not tick connect_integration")
	}
}

func TestGettingStarted_NoImportingProvider(t *testing.T) {
	registry := integrations.NewRegistry(
		integrations.Provider{Name: "strava", Label: "Strava", Kind: integrations.KindOAuth, ImportsActivities: true},
		integrations.Provider{Name: "google_calendar", Label: "Google Calendar", Kind: integrations.KindOAuth, Available: true},
	)
	url, pool, userID, token := gettingStartedServer(t, registry)

	body := gettingStarted(t, "GET", url, token)
	want := []string{"schedule_workout", "finish_session", "add_activity"}
	if got := body.keys(); !slices.Equal(got, want) {
		t.Fatalf("steps: got %v, want %v", got, want)
	}

	execOrFatal(t, pool, `INSERT INTO scheduled_workouts (user_id, date) VALUES ($1, CURRENT_DATE)`, userID)
	execOrFatal(t, pool, `INSERT INTO workout_logs (created_by) VALUES ($1)`, userID)
	execOrFatal(t, pool, `INSERT INTO activities (user_id, sport, name, started_at, local_date) VALUES ($1, 'cycling', 'Ride', now(), CURRENT_DATE)`, userID)
	body = gettingStarted(t, "GET", url, token)
	if !body.Complete {
		t.Errorf("complete: got false with the three steps done, want true: %+v", body)
	}
}

func TestGettingStarted_CompleteDismissesForGood(t *testing.T) {
	url, pool, userID, token := gettingStartedServer(t, nil)

	execOrFatal(t, pool, `INSERT INTO queued_workouts (user_id, workout_name, week_start) VALUES ($1, 'Push Day', CURRENT_DATE)`, userID)
	execOrFatal(t, pool, `INSERT INTO workout_logs (created_by) VALUES ($1)`, userID)
	execOrFatal(t, pool, `INSERT INTO activities (user_id, sport, name, started_at, local_date) VALUES ($1, 'cycling', 'Ride', now(), CURRENT_DATE)`, userID)
	if body := gettingStarted(t, "GET", url, token); body.Complete {
		t.Fatalf("complete before connecting: got true, want false")
	}
	connectProvider(t, pool, userID, "apple_health")

	body := gettingStarted(t, "GET", url, token)
	if !body.Complete || body.DismissedAt == nil {
		t.Fatalf("every step done: got complete %v, dismissed_at %v, want true and a time", body.Complete, body.DismissedAt)
	}

	execOrFatal(t, pool, `DELETE FROM activities WHERE user_id = $1`, userID)
	later := gettingStarted(t, "GET", url, token)
	if later.DismissedAt == nil || !later.DismissedAt.Equal(*body.DismissedAt) {
		t.Errorf("dismissed_at after deleting the activity: got %v, want %v", later.DismissedAt, body.DismissedAt)
	}
	if done, _, _ := later.step("add_activity"); done {
		t.Error("add_activity: done after its activity was deleted")
	}
}

func TestGettingStarted_Dismiss(t *testing.T) {
	url, pool, _, token := gettingStartedServer(t, nil)

	first := gettingStarted(t, "POST", url, token)
	if first.DismissedAt == nil {
		t.Fatal("dismissed_at: got null after dismissing")
	}
	if first.Complete || len(first.Steps) != 4 {
		t.Errorf("dismiss response: got complete %v with %d steps, want false with 4", first.Complete, len(first.Steps))
	}
	second := gettingStarted(t, "POST", url, token)
	if second.DismissedAt == nil || !second.DismissedAt.Equal(*first.DismissedAt) {
		t.Errorf("second dismissal: got %v, want the first %v", second.DismissedAt, first.DismissedAt)
	}
	read := gettingStarted(t, "GET", url, token)
	if read.DismissedAt == nil || !read.DismissedAt.Equal(*first.DismissedAt) {
		t.Errorf("read after dismissing: got %v, want %v", read.DismissedAt, first.DismissedAt)
	}

	noProfile := testutil.User(t, pool)
	resp := doRequest(t, "POST", url+"/levitate/v1/user-profile/getting-started/dismiss", testutil.SignedToken(t, noProfile, testSecret), "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("dismiss without a profile: got %d, want 404", resp.StatusCode)
	}
}

func TestGettingStarted_Unauthorized(t *testing.T) {
	url, _, _, _ := gettingStartedServer(t, nil)

	for _, tc := range []struct{ method, path string }{
		{"GET", "/levitate/v1/user-profile/getting-started"},
		{"POST", "/levitate/v1/user-profile/getting-started/dismiss"},
	} {
		resp := doRequest(t, tc.method, url+tc.path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: got %d, want 401", tc.method, tc.path, resp.StatusCode)
		}
	}
}
