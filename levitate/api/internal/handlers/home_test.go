package handlers_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ── GET /home ─────────────────────────────────────────────────────────────────

func TestHome_Get_OK(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"home_daily_messages",
		"queued_workouts",
		"scheduled_workouts", "workouts",
		"users",
	)

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/home", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /home: got %d, want 200", resp.StatusCode)
	}

	var feed map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&feed); err != nil {
		t.Fatalf("decode: %v", err)
	}

	for _, field := range []string{"this_week", "today_scheduled", "unscheduled_workouts", "daily_message"} {
		if _, ok := feed[field]; !ok {
			t.Errorf("response missing field: %s", field)
		}
	}
}

func TestHome_Get_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/home", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /home without token: got %d, want 401", resp.StatusCode)
	}
}

func TestHome_Get_EmptyData(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"home_daily_messages",
		"queued_workouts",
		"scheduled_workouts", "workouts",
		"users",
	)

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/home", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /home: got %d, want 200", resp.StatusCode)
	}

	var feed map[string]any
	json.NewDecoder(resp.Body).Decode(&feed)

	thisWeek, _ := feed["this_week"].([]any)
	if len(thisWeek) != 0 {
		t.Errorf("this_week: got %d, want 0", len(thisWeek))
	}
	todayScheduled, _ := feed["today_scheduled"].([]any)
	if len(todayScheduled) != 0 {
		t.Errorf("today_scheduled: got %d, want 0", len(todayScheduled))
	}
	unscheduled, _ := feed["unscheduled_workouts"].([]any)
	if len(unscheduled) != 0 {
		t.Errorf("unscheduled_workouts: got %d, want 0", len(unscheduled))
	}
	if msg, _ := feed["daily_message"].(string); msg != "Every workout counts — let's make today great!" {
		t.Errorf("daily_message: got %q, want the no-workouts message", msg)
	}
}

func TestHome_Get_WithQueuedAndSchedule(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"home_daily_messages",
		"queued_workouts",
		"scheduled_workouts", "workouts",
		"users",
	)

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	// Queue a workout for this week.
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/queued-workouts", token, `{"workout_name":"Morning Run"}`)
	r1.Body.Close()

	// Create a workout.
	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts", token,
		`{"name":"Push Day","workout_type":"personalized","default_session_mode":"youLead","default_rest_duration":60}`)
	var workout map[string]any
	json.NewDecoder(r2.Body).Decode(&workout)
	r2.Body.Close()

	// Schedule the workout for today.
	workoutID, _ := workout["id"].(string)
	today := time.Now().UTC().Format("2006-01-02")
	r3 := doRequest(t, "POST", srv.URL+"/levitate/v1/scheduled-workouts", token,
		`{"workout_id":"`+workoutID+`","date":"`+today+`"}`)
	r3.Body.Close()

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/home", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /home: got %d, want 200", resp.StatusCode)
	}

	var feed map[string]any
	json.NewDecoder(resp.Body).Decode(&feed)

	thisWeek, _ := feed["this_week"].([]any)
	if len(thisWeek) != 1 {
		t.Errorf("this_week: got %d, want 1", len(thisWeek))
	}

	todayScheduled, _ := feed["today_scheduled"].([]any)
	if len(todayScheduled) != 1 {
		t.Errorf("today_scheduled: got %d, want 1", len(todayScheduled))
	}

	// Workout is scheduled this week so unscheduled_workouts should be empty.
	unscheduled, _ := feed["unscheduled_workouts"].([]any)
	if len(unscheduled) != 0 {
		t.Errorf("unscheduled_workouts: got %d, want 0 (workout already scheduled)", len(unscheduled))
	}
	if msg, _ := feed["daily_message"].(string); msg != "One workout queued this week — let's get it done!" {
		t.Errorf("daily_message: got %q, want the one-workout message", msg)
	}
}

// TestHome_Get_TodayScheduled_AssignedByCoach verifies the Home feed's
// today_scheduled carries assigned_by_coach + coach_name, so the Today section
// badges coach-assigned workouts just like the schedule list does.
func TestHome_Get_TodayScheduled_AssignedByCoach(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "home_daily_messages", "queued_workouts",
		"scheduled_workouts", "workout_exercises", "workout_supersets", "workouts",
		"user_profiles", "users")

	coachID := testutil.UserWithProfile(t, pool, "pro") // profile name = "Test User"
	clientID := testutil.User(t, pool)
	clientToken := testutil.SignedToken(t, clientID, testSecret)

	// A coach-owned workout scheduled for the client today.
	coachWorkoutID := createTestWorkout(t, pool, coachID, "Coach Today SCHED")
	createTestScheduledWorkout(t, pool, clientID, coachWorkoutID)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/home", clientToken, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /home: got %d, want 200", resp.StatusCode)
	}
	var feed map[string]any
	json.NewDecoder(resp.Body).Decode(&feed)

	todayScheduled, _ := feed["today_scheduled"].([]any)
	if len(todayScheduled) != 1 {
		t.Fatalf("today_scheduled: got %d, want 1", len(todayScheduled))
	}
	row, _ := todayScheduled[0].(map[string]any)
	if row["assigned_by_coach"] != true {
		t.Errorf("assigned_by_coach: got %v, want true", row["assigned_by_coach"])
	}
	if row["coach_name"] != "Test User" {
		t.Errorf("coach_name: got %v, want %q", row["coach_name"], "Test User")
	}
}

func TestHome_Get_UnscheduledWorkout(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"home_daily_messages",
		"queued_workouts",
		"scheduled_workouts", "workouts",
		"users",
	)

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	// Create a workout but do NOT schedule it.
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts", token,
		`{"name":"Leg Day","workout_type":"personalized","default_session_mode":"youLead","default_rest_duration":60}`)
	r1.Body.Close()

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/home", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /home: got %d, want 200", resp.StatusCode)
	}

	var feed map[string]any
	json.NewDecoder(resp.Body).Decode(&feed)

	unscheduled, _ := feed["unscheduled_workouts"].([]any)
	if len(unscheduled) != 1 {
		t.Errorf("unscheduled_workouts: got %d, want 1", len(unscheduled))
	}

	if len(unscheduled) > 0 {
		first, _ := unscheduled[0].(map[string]any)
		if first["name"] != "Leg Day" {
			t.Errorf("unscheduled workout name: got %v, want Leg Day", first["name"])
		}
	}
}

func TestHome_Get_DailyMessageCached(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool,
		"home_daily_messages",
		"queued_workouts",
		"scheduled_workouts", "workouts",
		"users",
	)

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "GET", srv.URL+"/levitate/v1/home", token, "")
	var feed1 map[string]any
	json.NewDecoder(r1.Body).Decode(&feed1)
	r1.Body.Close()

	msg1, _ := feed1["daily_message"].(string)
	if msg1 == "" {
		t.Fatal("daily_message should not be empty")
	}

	r2 := doRequest(t, "GET", srv.URL+"/levitate/v1/home", token, "")
	var feed2 map[string]any
	json.NewDecoder(r2.Body).Decode(&feed2)
	r2.Body.Close()

	msg2, _ := feed2["daily_message"].(string)
	if msg1 != msg2 {
		t.Errorf("daily_message changed between calls: %q vs %q", msg1, msg2)
	}
}
