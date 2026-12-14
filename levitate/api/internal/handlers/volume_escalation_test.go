package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ADR 031 Task 18: volume escalation, run by the engine after POST /workout-logs.

type escalationSetup struct {
	ctx       context.Context
	pool      *pgxpool.Pool
	url       string
	token     string
	userID    string
	workoutID string
}

// newEscalationSetup builds a user whose Bench Press e1RM trend is flat over
// seven weeks of fully adhered training, with an opted-in workout queued once
// this week holding `working` working sets of it.
func newEscalationSetup(t *testing.T, working int) *escalationSetup {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "volume_escalations", "deload_workouts", "deloads", "queued_workouts", "set_logs", "workout_logs",
		"workout_exercise_sets", "workout_exercises", "workout_sections", "workouts", "user_profiles", "users")
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, "user")
	s := &escalationSetup{ctx: ctx, pool: pool, url: srv.URL + "/levitate/v1", token: testutil.SignedToken(t, userID, testSecret), userID: userID}

	suffix := uuid.NewString()[:8]
	var muscleID, movementID string
	if err := pool.QueryRow(ctx, `INSERT INTO muscles (name, muscle_group, body_region) VALUES ($1, 'Chest', 'chest') RETURNING id`, "Pec "+suffix).Scan(&muscleID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx,
		`WITH m AS (INSERT INTO movements (name) VALUES ($1) RETURNING id)
		 INSERT INTO movement_muscles (movement_id, muscle_id, is_primary) SELECT id, $2, true FROM m RETURNING movement_id`,
		"Bench "+suffix, muscleID).Scan(&movementID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM movements WHERE id=$1`, movementID)
		pool.Exec(ctx, `DELETE FROM muscles WHERE id=$1`, muscleID)
	})

	store := db.NewWorkoutStore(pool)
	w, err := store.CreateWithOrigin(ctx, userID, "Push", "personalized", "youLead", "full", "ai", 90, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.workoutID = w.ID
	var exerciseID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO workout_exercises (workout_id, movement_id, movement_name, exercise_name, exercise_type, section, section_id, sort_order)
		SELECT $1, $2, 'Bench', 'Bench Press', 'set', 'main', id, 0
		FROM workout_sections WHERE workout_id = $1 AND name = 'Main' RETURNING id`, w.ID, movementID).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}
	var sets []db.WorkoutExerciseSetInput
	for i := 0; i < working; i++ {
		sets = append(sets, db.WorkoutExerciseSetInput{SetIndex: i, SetType: "working", RepsLo: ptrTo(5), RepsHi: ptrTo(5)})
	}
	if _, err := store.SetExerciseSets(ctx, exerciseID, w.ID, userID, sets); err != nil {
		t.Fatal(err)
	}

	// A flat trend: ADR 031 Task 11's no_detectable_change fixture, weekly.
	logs := db.NewWorkoutLogStore(pool)
	for i, weight := range []float64{100, 102, 98, 101, 99, 102, 98, 100} {
		log, err := logs.Create(ctx, nil, userID, "youLead", 1800, nil, nil, db.Readiness{}, nil, nil, []db.SetLogInput{
			{MovementName: "Bench", SetNumber: 1, Weight: ptrTo(weight), WeightUnit: "lb", Reps: ptrTo(5), RIR: ptrTo(2)},
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE workout_logs SET date = now() - make_interval(days => $1) WHERE id = $2`, 55-7*i, log.ID); err != nil {
			t.Fatal(err)
		}
	}
	// Every past week's scheduled session completed; this week's is the workout.
	for weeksAgo := 1; weeksAgo <= 9; weeksAgo++ {
		if _, err := pool.Exec(ctx,
			`INSERT INTO queued_workouts (user_id, workout_name, times_per_week, completed_count, week_start)
			 VALUES ($1, 'Push', 1, 1, (CURRENT_DATE - EXTRACT(DOW FROM CURRENT_DATE)::int)::date - 7 * $2)`,
			userID, weeksAgo); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO queued_workouts (user_id, workout_id, workout_name, times_per_week, week_start)
		 VALUES ($1, $2, 'Push', 1, (CURRENT_DATE - EXTRACT(DOW FROM CURRENT_DATE)::int)::date)`,
		userID, w.ID); err != nil {
		t.Fatal(err)
	}
	return s
}

func (s *escalationSetup) logWorkout(t *testing.T) {
	t.Helper()
	resp := doRequest(t, "POST", s.url+"/workout-logs", s.token,
		fmt.Sprintf(`{"workout_id":%q,"duration_seconds":1800,"session_mode":"youLead","sets":[]}`, s.workoutID))
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /workout-logs: got %d, want 201", resp.StatusCode)
	}
}

func (s *escalationSetup) versions(t *testing.T) []struct {
	Author string  `json:"author"`
	Reason *string `json:"reason"`
} {
	t.Helper()
	resp := doRequest(t, "GET", s.url+"/my-workouts/"+s.workoutID+"/versions", s.token, "")
	defer resp.Body.Close()
	var versions []struct {
		Author string  `json:"author"`
		Reason *string `json:"reason"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&versions); err != nil {
		t.Fatal(err)
	}
	return versions
}

func (s *escalationSetup) escalations(t *testing.T) int {
	t.Helper()
	var n int
	if err := s.pool.QueryRow(s.ctx, `SELECT count(*) FROM volume_escalations WHERE user_id = $1`, s.userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestVolumeEscalation_AddsASetOnAStalledTrend(t *testing.T) {
	s := newEscalationSetup(t, 3)
	s.logWorkout(t)

	versions := s.versions(t)
	if len(versions) != 2 || versions[0].Author != "engine" || versions[0].Reason == nil {
		t.Fatalf("versions = %+v, want the engine's escalation on top", versions)
	}
	reason := *versions[0].Reason
	if !strings.Contains(reason, "experiment in dose") || !strings.Contains(reason, "Bench Press") || !strings.Contains(reason, "3 → 4") {
		t.Errorf("reason %q does not present a one-set experiment in dose on Bench Press", reason)
	}
	latestID, err := db.NewWorkoutStore(s.pool).LatestVersionID(s.ctx, s.workoutID, s.userID)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := db.NewWorkoutStore(s.pool).GetWithExercises(s.ctx, latestID, s.userID)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(detail.Exercises[0].Sets); n != 4 {
		t.Errorf("working sets = %d, want 3 + 1", n)
	}
	if n := s.escalations(t); n != 1 {
		t.Errorf("escalations recorded = %d, want 1", n)
	}

	// Once a week: logging again the same day adds nothing.
	s.logWorkout(t)
	if n := s.escalations(t); n != 1 {
		t.Errorf("escalations after a second log = %d, want still 1", n)
	}
}

func TestVolumeEscalation_RespectsTheWeeklyCeiling(t *testing.T) {
	s := newEscalationSetup(t, 20)
	s.logWorkout(t)
	if versions := s.versions(t); len(versions) != 1 || s.escalations(t) != 0 {
		t.Errorf("20 weekly sets escalated: versions = %+v", versions)
	}
}

func TestVolumeEscalation_BlockedAfterADeload(t *testing.T) {
	s := newEscalationSetup(t, 3)
	if _, err := s.pool.Exec(s.ctx,
		`INSERT INTO deloads (user_id, signal, reason, reduction_percent, starts_at, ends_at, disposition, decided_at)
		 VALUES ($1, 'load_spike', 'r', 40, now() - interval '10 days', now() - interval '3 days', 'accepted', now() - interval '10 days')`,
		s.userID); err != nil {
		t.Fatal(err)
	}
	s.logWorkout(t)
	if n := s.escalations(t); n != 0 {
		t.Errorf("escalated three days after a deload ended: %d escalations", n)
	}
}
