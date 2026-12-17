package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── GET /week-plan ───────────────────────────────────────────────────────────

func TestWeekPlan_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/week-plan", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /week-plan (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWeekPlan_RejectsBadWeekStart(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	for _, ws := range []string{"2026-12-15", "2026-12-13", "next-week"} {
		resp := doRequest(t, "GET", srv.URL+"/levitate/v1/week-plan?week_start="+ws, token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("week_start=%s: got %d, want 400", ws, resp.StatusCode)
		}
	}
}

func TestWeekPlan_EmptyWeek(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "queued_workouts", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	for _, query := range []string{"", "?week_start=2026-12-14"} {
		resp := doRequest(t, "GET", srv.URL+"/levitate/v1/week-plan"+query, token, "")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /week-plan%s: got %d, want 200", query, resp.StatusCode)
		}
		var body struct {
			WeekStart string           `json:"week_start"`
			Entries   []map[string]any `json:"entries"`
			Orphans   []map[string]any `json:"orphans"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if body.Entries == nil || len(body.Entries) != 0 || body.Orphans == nil || len(body.Orphans) != 0 {
			t.Errorf("GET /week-plan%s: entries %v orphans %v, want two empty lists", query, body.Entries, body.Orphans)
		}
		if query != "" && body.WeekStart != "2026-12-14" {
			t.Errorf("week_start = %q, want 2026-12-14", body.WeekStart)
		}
	}
}

func TestWeekPlan_ReturnsWorkoutWithDaysAndDetail(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "queued_workouts", "users")
	ctx := context.Background()

	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	var mine, theirs, theirRoot string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by)
		VALUES ('Push', 'personalized', $1) RETURNING id`, userID).Scan(&mine); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by)
		VALUES ('Coach Day', 'personalized', $1) RETURNING id, root_id`, otherID).Scan(&theirs, &theirRoot); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM workouts WHERE id IN ($1, $2)`, mine, theirs) })
	if _, err := pool.Exec(ctx, `INSERT INTO user_workout_library (user_id, workout_root_id) VALUES ($1, $2)`, userID, theirRoot); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO scheduled_workouts (user_id, workout_id, date) VALUES
		($1, $2, '2026-12-14'), ($1, $2, '2026-12-17'), ($1, $3, '2026-12-15'), ($1, NULL, '2026-12-16')`,
		userID, mine, theirs); err != nil {
		t.Fatal(err)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/week-plan?week_start=2026-12-14", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /week-plan: got %d, want 200", resp.StatusCode)
	}
	var body struct {
		Entries []struct {
			WorkoutID string `json:"workout_id"`
			Editable  bool   `json:"editable"`
			Days      []struct {
				Date               string `json:"date"`
				ScheduledWorkoutID string `json:"scheduled_workout_id"`
			} `json:"days"`
			Workout struct {
				ID        string           `json:"id"`
				Name      string           `json:"name"`
				Exercises []map[string]any `json:"exercises"`
				Sections  []map[string]any `json:"sections"`
			} `json:"workout"`
		} `json:"entries"`
		Orphans []struct {
			Date *string `json:"date"`
		} `json:"orphans"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(body.Entries))
	}
	push, coach := body.Entries[0], body.Entries[1]
	if push.WorkoutID != mine || !push.Editable || len(push.Days) != 2 || push.Workout.Name != "Push" || push.Workout.Exercises == nil {
		t.Errorf("first entry = %+v, want own Push on two days, editable", push)
	}
	if coach.WorkoutID != theirs || coach.Editable || len(coach.Days) != 1 || coach.Days[0].Date != "2026-12-15" {
		t.Errorf("second entry = %+v, want the other user's workout on Tuesday, not editable", coach)
	}
	if len(body.Orphans) != 1 || body.Orphans[0].Date == nil || *body.Orphans[0].Date != "2026-12-16" {
		t.Errorf("orphans = %+v, want the deleted workout's row on 2026-12-16", body.Orphans)
	}
}

func TestWeekPlan_EstimatesAndTotals(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "queued_workouts", "users")
	ctx := context.Background()

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	var workoutID, sectionID string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by, setup_duration)
		VALUES ('Hold', 'personalized', $1, 60) RETURNING id`, userID).Scan(&workoutID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM workouts WHERE id=$1`, workoutID) })
	if err := pool.QueryRow(ctx, `INSERT INTO workout_sections (workout_id, name, sort_order)
		VALUES ($1, 'main', 0) RETURNING id`, workoutID).Scan(&sectionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO workout_exercises (workout_id, movement_name, exercise_name, exercise_type, section, section_id, sort_order, suggested_duration)
		VALUES ($1, 'Plank', 'Plank', 'timer', 'main', $2, 0, 240)`, workoutID, sectionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO scheduled_workouts (user_id, workout_id, date) VALUES
		($1, $2, '2026-12-14'), ($1, $2, '2026-12-17')`, userID, workoutID); err != nil {
		t.Fatal(err)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/week-plan?week_start=2026-12-14", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /week-plan: got %d, want 200", resp.StatusCode)
	}
	var body struct {
		Entries []struct {
			Estimate struct {
				RequiredSec     int      `json:"required_sec"`
				WithOptionalSec int      `json:"with_optional_sec"`
				Unestimated     []string `json:"unestimated"`
			} `json:"estimate"`
			Logged *map[string]any `json:"logged"`
		} `json:"entries"`
		Totals struct {
			RequiredSec     int `json:"required_sec"`
			WithOptionalSec int `json:"with_optional_sec"`
		} `json:"totals"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(body.Entries))
	}
	e := body.Entries[0]
	if e.Estimate.RequiredSec != 300 || e.Estimate.WithOptionalSec != 300 || e.Estimate.Unestimated == nil || len(e.Estimate.Unestimated) != 0 {
		t.Errorf("estimate = %+v, want 240 s plank + 60 s setup and nothing unestimated", e.Estimate)
	}
	if e.Logged != nil {
		t.Errorf("logged = %v, want null for a workout never logged", *e.Logged)
	}
	if body.Totals.RequiredSec != 600 || body.Totals.WithOptionalSec != 600 {
		t.Errorf("totals = %+v, want the workout counted on both days", body.Totals)
	}
}

func TestWeekPlan_TotalsAndWarnings(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "queued_workouts", "users")
	ctx := context.Background()

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	var workoutID, sectionID string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by)
		VALUES ('Legs', 'personalized', $1) RETURNING id`, userID).Scan(&workoutID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM workouts WHERE id=$1`, workoutID) })
	if err := pool.QueryRow(ctx, `INSERT INTO workout_sections (workout_id, name, sort_order)
		VALUES ($1, 'main', 0) RETURNING id`, workoutID).Scan(&sectionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO workout_exercises (workout_id, movement_name, exercise_name, section, section_id, sort_order, suggested_sets)
		VALUES ($1, '', 'Wall Sit', 'main', $2, 0, 3)`, workoutID, sectionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO scheduled_workouts (user_id, workout_id, date) VALUES
		($1, $2, '2026-12-14'), ($1, $2, '2026-12-15'), ($1, NULL, '2026-12-17')`, userID, workoutID); err != nil {
		t.Fatal(err)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/week-plan?week_start=2026-12-14", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /week-plan: got %d, want 200", resp.StatusCode)
	}
	type row struct {
		Key      string   `json:"key"`
		Name     string   `json:"name"`
		Sessions int      `json:"sessions"`
		Days     []string `json:"days"`
		Sets     int      `json:"sets"`
	}
	var body struct {
		Totals struct {
			RequiredSec   *int             `json:"required_sec"`
			ByExercise    []row            `json:"by_exercise"`
			ByMovement    []row            `json:"by_movement"`
			ByMuscleGroup []map[string]any `json:"by_muscle_group"`
			ByBodyArea    []map[string]any `json:"by_body_area"`
		} `json:"totals"`
		Warnings []struct {
			Kind string   `json:"kind"`
			Days []string `json:"days"`
		} `json:"warnings"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Totals.RequiredSec == nil || body.Totals.ByMuscleGroup == nil || body.Totals.ByBodyArea == nil || body.Totals.ByMovement == nil {
		t.Fatalf("totals = %+v, want the time totals and all four groupings", body.Totals)
	}
	if len(body.Totals.ByExercise) != 1 || body.Totals.ByExercise[0].Name != "Wall Sit" ||
		body.Totals.ByExercise[0].Sessions != 2 || body.Totals.ByExercise[0].Sets != 6 {
		t.Errorf("by_exercise = %+v, want Wall Sit on 2 days, 6 sets", body.Totals.ByExercise)
	}
	kinds := map[string]bool{}
	for _, w := range body.Warnings {
		kinds[w.Kind] = true
	}
	if !kinds["same_workout_consecutive_days"] || !kinds["orphan_schedule"] || len(body.Warnings) != 2 {
		t.Errorf("warnings = %+v, want back-to-back Legs and the orphaned Thursday", body.Warnings)
	}
}

func TestWeekPlan_ActivitiesAndDoneOutside(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "activities", "weekly_training_targets", "scheduled_workouts", "queued_workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	otherToken := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	createActivity(t, srv.URL, token, `{"sport":"cycling","name":"Ride","started_at":"2026-12-15T07:00:00Z","duration_seconds":3600,"distance_meters":25000}`)
	createActivity(t, srv.URL, token, `{"sport":"climbing","name":"Crag","started_at":"2026-12-19T10:00:00Z"}`)
	createActivity(t, srv.URL, token, `{"sport":"cycling","name":"Next week","started_at":"2026-12-22T07:00:00Z","duration_seconds":600}`)
	createActivity(t, srv.URL, otherToken, `{"sport":"cycling","name":"Not mine","started_at":"2026-12-16T07:00:00Z","duration_seconds":600}`)
	if _, err := pool.Exec(context.Background(), `INSERT INTO weekly_training_targets (user_id, kind, body_area, unit, min_per_week)
		VALUES ($1, 'body_area', 'cardio', 'sessions', 2)`, userID); err != nil {
		t.Fatal(err)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/week-plan?week_start=2026-12-14", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /week-plan: got %d, want 200", resp.StatusCode)
	}
	type outsideRow struct {
		Sport          string  `json:"sport"`
		Area           string  `json:"area"`
		Sessions       int     `json:"sessions"`
		DurationSec    int     `json:"duration_sec"`
		DistanceMeters float64 `json:"distance_meters"`
	}
	var body struct {
		Activities []struct {
			ID              string `json:"id"`
			Sport           string `json:"sport"`
			Name            string `json:"name"`
			LocalDate       string `json:"local_date"`
			DurationSeconds *int   `json:"duration_seconds"`
			Source          string `json:"source"`
		} `json:"activities"`
		Totals struct {
			ByBodyArea  []map[string]any `json:"by_body_area"`
			DoneOutside struct {
				Sessions    int          `json:"sessions"`
				DurationSec int          `json:"duration_sec"`
				BySport     []outsideRow `json:"by_sport"`
				ByBodyArea  []outsideRow `json:"by_body_area"`
			} `json:"done_outside"`
		} `json:"totals"`
		Targets []struct {
			Actual      int    `json:"actual"`
			Status      string `json:"status"`
			DoneOutside *int   `json:"done_outside"`
		} `json:"targets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(body.Activities) != 2 || body.Activities[0].Name != "Ride" || body.Activities[1].Name != "Crag" {
		t.Fatalf("activities = %+v, want Ride then Crag", body.Activities)
	}
	if a := body.Activities[0]; a.ID == "" || a.Sport != "cycling" || a.LocalDate != "2026-12-15" || a.Source != "manual" ||
		a.DurationSeconds == nil || *a.DurationSeconds != 3600 {
		t.Errorf("ride = %+v", a)
	}
	d := body.Totals.DoneOutside
	if d.Sessions != 2 || d.DurationSec != 3600 {
		t.Errorf("done_outside = %+v, want 2 sessions and 3600 s", d)
	}
	if len(d.BySport) != 2 || d.BySport[1] != (outsideRow{Sport: "cycling", Sessions: 1, DurationSec: 3600, DistanceMeters: 25000}) {
		t.Errorf("by_sport = %+v, want climbing then cycling (1, 3600 s, 25000 m)", d.BySport)
	}
	if len(d.ByBodyArea) != 2 || d.ByBodyArea[0] != (outsideRow{Area: "pull", Sessions: 1}) ||
		d.ByBodyArea[1] != (outsideRow{Area: "cardio", Sessions: 1, DurationSec: 3600}) {
		t.Errorf("done_outside.by_body_area = %+v, want pull 1 and cardio 1 (3600 s)", d.ByBodyArea)
	}
	if len(body.Totals.ByBodyArea) != 0 {
		t.Errorf("planned by_body_area = %v, want empty: activities are not planned", body.Totals.ByBodyArea)
	}
	if len(body.Targets) != 1 || body.Targets[0].Actual != 0 || body.Targets[0].Status != "under" ||
		body.Targets[0].DoneOutside == nil || *body.Targets[0].DoneOutside != 1 {
		t.Errorf("cardio target = %+v, want 0 planned, under, 1 done outside", body.Targets)
	}
}
