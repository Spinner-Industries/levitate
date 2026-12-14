package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// qaToken signs in through /auth/qa, as the QA agent does.
func qaToken(t *testing.T, srvURL string) string {
	t.Helper()
	resp := postQALogin(t, srvURL, `{"secret":"`+qaSecret+`"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("qa login = %d", resp.StatusCode)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return out.Token
}

func qaCall(t *testing.T, method, url, token, body string) (*http.Response, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

func qaHistoryServer(t *testing.T) (string, string, string) {
	t.Helper()
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM users WHERE email = 'qa-agent@levitate.internal'`) //nolint:errcheck
	})
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{QALoginSecret: qaSecret})
	token := qaToken(t, srv.URL)
	resp, body := qaCall(t, http.MethodPost, srv.URL+"/levitate/v1/my-workouts", token, `{"name":"QA 1 History"}`)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("create workout = %d: %s", resp.StatusCode, body)
	}
	var w struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &w); err != nil || w.ID == "" {
		t.Fatalf("workout id: %v %s", err, body)
	}
	return srv.URL, token, w.ID
}

// The two checks this exists for (#1592, #1600): an analysed progress trend
// needs 8 sessions over 28+ days, and the schedule card needs four past queued
// weeks mostly skipped. Neither can be made in one run without backdating.
func TestQAHistory_SeedsAnAnalysedTrendAndALowAdherenceWindow(t *testing.T) {
	url, token, workoutID := qaHistoryServer(t)

	// Nine sessions 35–51 days ago, before the adherence window whatever the
	// weekday (it never reaches past 34 days), and one 14 days ago, always in
	// it: ten inside the 56-day trend window, spanning 37 days.
	var sessions []string
	for i := 0; i < 10; i++ {
		daysAgo := 51 - 2*i
		if i == 9 {
			daysAgo = 14
		}
		weight := 135 + 2.5*float64(i)
		sessions = append(sessions, fmt.Sprintf(
			`{"days_ago":%d,"sets":[{"movement_name":"QA Bench Press","weight":%g,"weight_unit":"lb","reps":8,"rir":2,"set_type":"working"}]}`,
			daysAgo, weight))
	}
	// One completed session inside the four queued weeks of two each: 1 of 8.
	body := fmt.Sprintf(`{"workout_id":%q,"sessions":[%s],
		"queued_weeks":[{"weeks_ago":1,"times_per_week":2},{"weeks_ago":2,"times_per_week":2},
		                {"weeks_ago":3,"times_per_week":2},{"weeks_ago":4,"times_per_week":2}],
		"bodyweights":[{"days_ago":30,"weight":182,"unit":"lb"},{"days_ago":2,"weight":180,"unit":"lb"}]}`,
		workoutID, strings.Join(sessions, ","))
	resp, out := qaCall(t, http.MethodPost, url+"/levitate/v1/qa/history", token, body)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("seed = %d: %s", resp.StatusCode, out)
	}
	var res struct {
		Logs   []string `json:"workout_log_ids"`
		Queued []string `json:"queued_workout_ids"`
		BW     []string `json:"bodyweight_ids"`
	}
	if err := json.Unmarshal(out, &res); err != nil || len(res.Logs) != 10 || len(res.Queued) != 4 || len(res.BW) != 2 {
		t.Fatalf("result = %s (%v)", out, err)
	}

	resp, out = qaCall(t, http.MethodGet, url+"/levitate/v1/progress", token, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("progress = %d", resp.StatusCode)
	}
	var trends []struct {
		MovementName string `json:"movement_name"`
		Trend        struct {
			Classification string  `json:"classification"`
			Observations   int     `json:"observations"`
			SpanDays       float64 `json:"span_days"`
			Band           []any   `json:"band"`
		} `json:"trend"`
	}
	if err := json.Unmarshal(out, &trends); err != nil {
		t.Fatalf("decode progress: %v %s", err, out)
	}
	if len(trends) != 1 || trends[0].Trend.Classification == "not_enough_data" ||
		trends[0].Trend.Observations < 8 || trends[0].Trend.SpanDays < 28 || len(trends[0].Trend.Band) == 0 {
		t.Fatalf("trend = %+v, want an analysed trend with a band", trends)
	}

	resp, out = qaCall(t, http.MethodGet, url+"/levitate/v1/schedule-suggestion", token, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("schedule = %d", resp.StatusCode)
	}
	var ev struct {
		Scheduled     int  `json:"scheduled"`
		Completed     int  `json:"completed"`
		EnoughHistory bool `json:"enough_history"`
	}
	if err := json.Unmarshal(out, &ev); err != nil {
		t.Fatalf("decode schedule: %v", err)
	}
	if ev.Scheduled != 8 || ev.Completed > 2 || !ev.EnoughHistory {
		t.Fatalf("schedule = %s, want 8 scheduled, few completed, enough history", out)
	}
}

func TestQAHistory_RefusesOtherUsersAndOtherWorkouts(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM users WHERE email = 'qa-agent@levitate.internal'`) //nolint:errcheck
	})
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{QALoginSecret: qaSecret})

	// A real user, even an admin, may not backdate history.
	other := testutil.UserWithProfile(t, pool, "admin")
	pool.Exec(context.Background(), `UPDATE user_profiles SET terms_accepted_at = now() WHERE id = $1`, other) //nolint:errcheck
	otherToken := testutil.SignedToken(t, other, testSecret)
	resp, out := qaCall(t, http.MethodPost, srv.URL+"/levitate/v1/qa/history", otherToken,
		`{"bodyweights":[{"days_ago":3,"weight":180,"unit":"lb"}]}`)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("other user = %d %s, want 403", resp.StatusCode, out)
	}

	// The QA user may not log against a workout it didn't create.
	var foreign string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO workouts (name, created_by) VALUES ('Someone else', $1) RETURNING id`, other).Scan(&foreign); err != nil {
		t.Fatalf("insert workout: %v", err)
	}
	token := qaToken(t, srv.URL)
	resp, out = qaCall(t, http.MethodPost, srv.URL+"/levitate/v1/qa/history", token, fmt.Sprintf(
		`{"workout_id":%q,"sessions":[{"days_ago":3,"sets":[{"movement_name":"X","reps":5,"rir":2}]}]}`, foreign))
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("foreign workout = %d %s, want 422", resp.StatusCode, out)
	}
}

func TestQAHistory_ValidatesTheSpec(t *testing.T) {
	url, token, workoutID := qaHistoryServer(t)
	for _, body := range []string{
		`{}`,
		`{"sessions":[{"days_ago":3,"sets":[{"movement_name":"X","reps":5}]}]}`,                                // no workout
		fmt.Sprintf(`{"workout_id":%q,"sessions":[{"days_ago":0,"sets":[{"movement_name":"X"}]}]}`, workoutID), // today
		fmt.Sprintf(`{"workout_id":%q,"sessions":[{"days_ago":3,"sets":[]}]}`, workoutID),
		fmt.Sprintf(`{"workout_id":%q,"sessions":[{"days_ago":3,"sets":[{"movement_name":"X","set_type":"bogus"}]}]}`, workoutID),
		fmt.Sprintf(`{"workout_id":%q,"queued_weeks":[{"weeks_ago":0,"times_per_week":2}]}`, workoutID), // this week
		`{"bodyweights":[{"days_ago":3,"weight":180,"unit":"stone"}]}`,
	} {
		resp, out := qaCall(t, http.MethodPost, url+"/levitate/v1/qa/history", token, body)
		if resp.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("body %s = %d %s, want 422", body, resp.StatusCode, out)
		}
	}
}

func TestQAHistory_NotRegisteredInProduction(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	pool := testutil.Connect(t)
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{QALoginSecret: qaSecret})
	user := testutil.UserWithProfile(t, pool, "admin")
	resp, _ := qaCall(t, http.MethodPost, srv.URL+"/levitate/v1/qa/history", testutil.SignedToken(t, user, testSecret), `{}`)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("production = %d, want 404", resp.StatusCode)
	}
}
