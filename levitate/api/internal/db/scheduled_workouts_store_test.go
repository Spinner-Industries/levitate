package db_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestScheduleWeek_OtherUsersLogDoesNotPinScheduledWorkout(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workout_logs WHERE created_by IN ($1,$2)`, ownerID, otherID)
		pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2)`, ownerID, otherID)
	})

	var workoutRootID, progressionID string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by)
		VALUES ('Pinned day', 'personalized', $1) RETURNING root_id`, ownerID).Scan(&workoutRootID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO progressions (name, created_by, structure)
		VALUES ('Pinned program', $1, '{}') RETURNING id`, ownerID).Scan(&progressionID); err != nil {
		t.Fatal(err)
	}
	enrollment, _, err := db.NewProgressionEnrollmentStore(pool).Create(ctx, ownerID, progressionID, "2026-09-07")
	if err != nil {
		t.Fatalf("enrollment: %v", err)
	}

	schedules := db.NewScheduledWorkoutStore(pool)
	first, err := schedules.ScheduleWeek(ctx, ownerID, enrollment.ID, 1,
		[]db.WeekAssignment{{WorkoutRootID: workoutRootID, Version: 1, DayInWeek: 1, Date: "2026-09-07"}})
	if err != nil || len(first) != 1 {
		t.Fatalf("first schedule: %v, %d rows", err, len(first))
	}
	if _, err := pool.Exec(ctx, `INSERT INTO workout_logs (created_by, duration_seconds, session_mode, scheduled_workout_id)
		VALUES ($1, 60, 'youLead', $2)`, otherID, first[0].ID); err != nil {
		t.Fatalf("insert other user's log: %v", err)
	}

	second, err := schedules.ScheduleWeek(ctx, ownerID, enrollment.ID, 1,
		[]db.WeekAssignment{{WorkoutRootID: workoutRootID, Version: 1, DayInWeek: 1, Date: "2026-09-08"}})
	if err != nil || len(second) != 1 {
		t.Fatalf("second schedule: %v, %d rows", err, len(second))
	}
	if second[0].ID != first[0].ID {
		t.Errorf("rescheduled row: got new id %s, want %s replaced in place", second[0].ID, first[0].ID)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM scheduled_workouts WHERE user_id=$1 AND enrollment_id=$2`, ownerID, enrollment.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("scheduled rows for the week: got %d, want 1", n)
	}
}

// #3047: a week can only place workouts the user may see, their own, or those
// the enrolled progression references.
func TestScheduleWeek_WorkoutMustBeReachable(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	coachID := testutil.User(t, pool)
	clientID := testutil.User(t, pool)
	strangerID := testutil.User(t, pool)
	authorID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2,$3,$4)`, coachID, clientID, strangerID, authorID)
	})

	workout := func(name, owner string) string {
		var rootID string
		if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by)
			VALUES ($1, 'personalized', $2) RETURNING root_id`, name, owner).Scan(&rootID); err != nil {
			t.Fatal(err)
		}
		return rootID
	}
	strangers := workout("Stranger private", strangerID)
	coachs := workout("Coach own", coachID)
	clients := workout("Client own", clientID)
	programs := workout("Program day", authorID)

	var progressionID string
	if err := pool.QueryRow(ctx, `INSERT INTO progressions (name, created_by, structure, is_marketplace)
		VALUES ('Program', $1, $2, true) RETURNING id`, authorID,
		fmt.Sprintf(`{"weeks":[{"days":[{"workoutRootId":%q}]}]}`, programs)).Scan(&progressionID); err != nil {
		t.Fatal(err)
	}
	enrollment, _, err := db.NewProgressionEnrollmentStore(pool).Create(ctx, clientID, progressionID, "2026-12-01")
	if err != nil {
		t.Fatalf("enrollment: %v", err)
	}
	schedules := db.NewScheduledWorkoutStore(pool)
	assign := func(root string) []db.WeekAssignment {
		return []db.WeekAssignment{{WorkoutRootID: root, Version: 1, DayInWeek: 1, Date: "2026-12-01"}}
	}

	if _, err := schedules.ScheduleWeek(ctx, clientID, enrollment.ID, 1, assign(strangers)); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("client scheduling a stranger's private workout: got %v, want ErrNoRows", err)
	}
	if _, err := schedules.ScheduleWeek(ctx, clientID, enrollment.ID, 1, assign(coachs)); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("client scheduling the coach's private workout: got %v, want ErrNoRows", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM scheduled_workouts WHERE user_id=$1`, clientID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("client calendar after rejected weeks: got %d rows, want 0", n)
	}

	for name, root := range map[string]string{"own": clients, "progression's": programs} {
		if out, err := schedules.ScheduleWeek(ctx, clientID, enrollment.ID, 1, assign(root)); err != nil || len(out) != 1 {
			t.Errorf("client scheduling the %s workout: %v, %d rows", name, err, len(out))
		}
	}
}

// A scheduled workout the user has logged reads as completed, so the app can
// take it off Today and turn its calendar dot green. Someone else's log
// against the same row does not complete it.
func TestScheduledWorkoutStore_List_ReportsCompleted(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workout_logs WHERE created_by IN ($1,$2)`, ownerID, otherID)
		pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2)`, ownerID, otherID)
	})

	var workoutID string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by)
		VALUES ('Done day', 'personalized', $1) RETURNING id`, ownerID).Scan(&workoutID); err != nil {
		t.Fatal(err)
	}
	schedule := func() string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO scheduled_workouts (user_id, workout_id, date)
			VALUES ($1, $2, '2026-09-07') RETURNING id`, ownerID, workoutID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	doneID, todoID, othersID := schedule(), schedule(), schedule()

	var logID string
	if err := pool.QueryRow(ctx, `INSERT INTO workout_logs (created_by, duration_seconds, session_mode, scheduled_workout_id)
		VALUES ($1, 60, 'youLead', $2) RETURNING id`, ownerID, doneID).Scan(&logID); err != nil {
		t.Fatalf("insert log: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO workout_logs (created_by, duration_seconds, session_mode, scheduled_workout_id)
		VALUES ($1, 60, 'youLead', $2)`, otherID, othersID); err != nil {
		t.Fatalf("insert other user's log: %v", err)
	}

	check := func(what string, list []db.ScheduledWorkout) {
		t.Helper()
		seen := map[string]db.ScheduledWorkout{}
		for _, sw := range list {
			seen[sw.ID] = sw
		}
		if len(seen) != 3 {
			t.Fatalf("%s: %d scheduled workouts, want 3", what, len(seen))
		}
		if done := seen[doneID]; !done.Completed || done.CompletedLogID == nil || *done.CompletedLogID != logID {
			t.Errorf("%s: logged workout completed=%v log=%v, want true / %s", what, done.Completed, done.CompletedLogID, logID)
		}
		for name, id := range map[string]string{"unlogged": todoID, "logged by someone else": othersID} {
			if sw := seen[id]; sw.Completed || sw.CompletedLogID != nil {
				t.Errorf("%s: %s workout reads as completed", what, name)
			}
		}
	}

	list, err := db.NewScheduledWorkoutStore(pool).List(ctx, ownerID)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	check("List", list)

	day, _ := time.Parse("2006-01-02", "2026-09-07")
	today, err := db.NewHomeStore(pool).GetTodayScheduled(ctx, ownerID, day)
	if err != nil {
		t.Fatalf("GetTodayScheduled: %v", err)
	}
	check("GetTodayScheduled", today)
}
