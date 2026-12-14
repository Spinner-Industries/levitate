package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// ADR 031 Task 20: planned-versus-actual from queued_workouts and workout_logs.

func TestQueuedWorkoutStore_ScheduleAdherence(t *testing.T) {
	f := newEscalationFixture(t)
	ctx := context.Background()
	w := f.workout(3)
	queued := func(workoutID *string, weeksAgo, times, completedCount int) {
		t.Helper()
		if _, err := f.pool.Exec(ctx,
			`INSERT INTO queued_workouts (user_id, workout_id, workout_name, times_per_week, completed_count, week_start)
			 VALUES ($1, $2, 'Push', $3, $4, (CURRENT_DATE - EXTRACT(DOW FROM CURRENT_DATE)::int)::date - 7 * $5)`,
			f.userID, workoutID, times, completedCount, weeksAgo); err != nil {
			t.Fatal(err)
		}
	}
	logIn := func(weeksAgo int) {
		t.Helper()
		log, err := db.NewWorkoutLogStore(f.pool).Create(ctx, &w, f.userID, "youLead", 600, nil, nil, db.Readiness{}, nil, nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.pool.Exec(ctx,
			`UPDATE workout_logs SET date = ((CURRENT_DATE - EXTRACT(DOW FROM CURRENT_DATE)::int)::date - 7 * $1 + 2)::timestamptz + interval '10 hours'
			 WHERE id = $2`, weeksAgo, log.ID); err != nil {
			t.Fatal(err)
		}
	}
	queued(&w, 1, 2, 0)
	logIn(1)
	logIn(1)
	logIn(1) // a third log in a week scheduled twice counts as two
	queued(&w, 3, 3, 0)
	logIn(3)
	queued(nil, 2, 2, 1) // no workout: its completed_count counts
	queued(&w, 5, 4, 0)  // outside the four weeks
	queued(&w, 0, 4, 0)  // the current week is not complete

	a, err := db.NewQueuedWorkoutStore(f.pool).ScheduleAdherence(ctx, f.userID, 4)
	if err != nil {
		t.Fatal(err)
	}
	if a.Scheduled != 7 || a.Completed != 4 {
		t.Errorf("adherence = %d/%d, want 4 of 7 (2 + 1 + 1)", a.Completed, a.Scheduled)
	}
	if a.HistoryStart == nil || !a.HistoryStart.Before(a.WindowStart) {
		t.Errorf("history start %v, want the week-5 queue before window start %v", a.HistoryStart, a.WindowStart)
	}
	if a.WindowStart.Weekday() != time.Sunday {
		t.Errorf("window starts on %v, want a Sunday-anchored week", a.WindowStart.Weekday())
	}
}
