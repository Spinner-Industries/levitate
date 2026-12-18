package db_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func archiveFixture(t *testing.T) (*pgxpool.Pool, context.Context, *db.WorkoutStore, string, string) {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM scheduled_workouts WHERE user_id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM queued_workouts WHERE user_id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM recurring_workouts WHERE user_id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})
	store := db.NewWorkoutStore(pool)
	w, err := store.Create(ctx, userID, "Old Push", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return pool, ctx, store, userID, w.ID
}

func listIDs(t *testing.T, store *db.WorkoutStore, ctx context.Context, userID string, filter db.ArchivedFilter) []string {
	t.Helper()
	ws, err := store.ListMine(ctx, userID, filter)
	if err != nil {
		t.Fatalf("ListMine(%q): %v", filter, err)
	}
	var ids []string
	for _, w := range ws {
		ids = append(ids, w.ID)
	}
	return ids
}

func TestArchiveWorkout_HidesAndRestores(t *testing.T) {
	_, ctx, store, userID, id := archiveFixture(t)
	other, err := store.Create(ctx, userID, "Current Push", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	w, err := store.Archive(ctx, id, userID, false)
	if err != nil {
		t.Fatalf("Archive: %v", err)
	}
	if w.ArchivedAt == nil {
		t.Errorf("archived workout has no archived_at")
	}
	if got := listIDs(t, store, ctx, userID, db.ArchivedExclude); !slices.Equal(got, []string{other.ID}) {
		t.Errorf("default list = %v, want only the current workout", got)
	}
	if got := listIDs(t, store, ctx, userID, db.ArchivedOnly); !slices.Equal(got, []string{id}) {
		t.Errorf("archived=only = %v, want the archived workout", got)
	}
	if got := listIDs(t, store, ctx, userID, db.ArchivedInclude); len(got) != 2 {
		t.Errorf("archived=include = %v, want both", got)
	}
	d, err := store.GetWithExercises(ctx, id, userID)
	if err != nil || d.ArchivedAt == nil {
		t.Errorf("GetWithExercises of an archived workout = %+v (%v), want it with archived_at", d.ArchivedAt, err)
	}

	w, err = store.Unarchive(ctx, id, userID)
	if err != nil || w.ArchivedAt != nil {
		t.Fatalf("Unarchive = %+v (%v), want archived_at cleared", w.ArchivedAt, err)
	}
	if got := listIDs(t, store, ctx, userID, db.ArchivedExclude); len(got) != 2 {
		t.Errorf("default list after restore = %v, want both", got)
	}
}

func TestArchiveWorkout_PlannedWorkoutIsBlocked(t *testing.T) {
	pool, ctx, store, userID, id := archiveFixture(t)
	var future, past, queued, recurring string
	if err := pool.QueryRow(ctx, `INSERT INTO scheduled_workouts (user_id, workout_id, date) VALUES ($1, $2, CURRENT_DATE + 2) RETURNING id`, userID, id).Scan(&future); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO scheduled_workouts (user_id, workout_id, date) VALUES ($1, $2, CURRENT_DATE - 9) RETURNING id`, userID, id).Scan(&past); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO queued_workouts (user_id, workout_id, workout_name, week_start)
		VALUES ($1, $2, 'Old Push', CURRENT_DATE - EXTRACT(DOW FROM CURRENT_DATE)::int) RETURNING id`, userID, id).Scan(&queued); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO queued_workouts (user_id, workout_id, workout_name, week_start)
		VALUES ($1, $2, 'Old Push', CURRENT_DATE - EXTRACT(DOW FROM CURRENT_DATE)::int - 14)`, userID, id); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO recurring_workouts (user_id, workout_id) VALUES ($1, $2) RETURNING id`, userID, id).Scan(&recurring); err != nil {
		t.Fatal(err)
	}
	var logID string
	if err := pool.QueryRow(ctx, `INSERT INTO workout_logs (workout_id, created_by, scheduled_workout_id) VALUES ($1, $2, $3) RETURNING id`, id, userID, past).Scan(&logID); err != nil {
		t.Fatal(err)
	}

	_, err := store.Archive(ctx, id, userID, false)
	var blocked *db.ArchiveBlockedError
	if !errors.As(err, &blocked) {
		t.Fatalf("Archive of a planned workout: err = %v, want ArchiveBlockedError", err)
	}
	var kinds, ids []string
	for _, b := range blocked.Blockers {
		kinds = append(kinds, b.Kind)
		ids = append(ids, b.ID)
	}
	if !slices.Equal(kinds, []string{"scheduled", "queued", "recurring"}) || !slices.Equal(ids, []string{future, queued, recurring}) {
		t.Errorf("blockers = %+v, want the future schedule, this week's queue entry and the recurrence", blocked.Blockers)
	}
	if d, _ := store.GetWithExercises(ctx, id, userID); d.ArchivedAt != nil {
		t.Errorf("a blocked archive archived the workout")
	}

	w, err := store.Archive(ctx, id, userID, true)
	if err != nil || w.ArchivedAt == nil {
		t.Fatalf("Archive with unschedule = %+v (%v), want archived", w.ArchivedAt, err)
	}
	var scheduled, queues, activeRecurring, logs int
	pool.QueryRow(ctx, `SELECT count(*) FROM scheduled_workouts WHERE user_id=$1`, userID).Scan(&scheduled)
	pool.QueryRow(ctx, `SELECT count(*) FROM queued_workouts WHERE user_id=$1`, userID).Scan(&queues)
	pool.QueryRow(ctx, `SELECT count(*) FROM recurring_workouts WHERE user_id=$1 AND archived_at IS NULL`, userID).Scan(&activeRecurring)
	pool.QueryRow(ctx, `SELECT count(*) FROM workout_logs WHERE id=$1 AND scheduled_workout_id=$2`, logID, past).Scan(&logs)
	if scheduled != 1 || queues != 1 || activeRecurring != 0 || logs != 1 {
		t.Errorf("after unschedule: %d scheduled, %d queued, %d active recurring, %d log; want the past row, the old queue entry, none and the log kept",
			scheduled, queues, activeRecurring, logs)
	}
}

func TestArchiveWorkout_NewVersionStaysArchived(t *testing.T) {
	_, ctx, store, userID, id := archiveFixture(t)
	if _, err := store.Archive(ctx, id, userID, false); err != nil {
		t.Fatal(err)
	}
	v2, err := store.Update(ctx, id, userID, "Old Push", "youLead", "full", 90, 0, nil, nil)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if v2.ArchivedAt == nil {
		t.Errorf("new version of an archived workout is not archived")
	}
	v3, err := store.Revert(ctx, v2.ID, userID, 1)
	if err != nil {
		t.Fatalf("Revert: %v", err)
	}
	if v3.ArchivedAt == nil {
		t.Errorf("reverted version of an archived workout is not archived")
	}
	if got := listIDs(t, store, ctx, userID, db.ArchivedOnly); !slices.Equal(got, []string{v3.ID}) {
		t.Errorf("archived=only = %v, want the latest version %s", got, v3.ID)
	}
	if _, err := store.Unarchive(ctx, v3.ID, userID); err != nil {
		t.Fatal(err)
	}
	if got := listIDs(t, store, ctx, userID, db.ArchivedOnly); len(got) != 0 {
		t.Errorf("after restore archived=only = %v, want none: every version restored", got)
	}
}

func TestArchiveWorkout_OtherUsersWorkout(t *testing.T) {
	pool, ctx, store, _, id := archiveFixture(t)
	other := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, other) })
	if _, err := store.Archive(ctx, id, other, false); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("archiving another user's workout: err = %v, want ErrNoRows", err)
	}
	if _, err := store.Unarchive(ctx, id, other); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("restoring another user's workout: err = %v, want ErrNoRows", err)
	}
}

func TestArchiveWorkout_CannotBePlanned(t *testing.T) {
	pool, ctx, store, userID, id := archiveFixture(t)
	if _, err := store.Archive(ctx, id, userID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.NewScheduledWorkoutStore(pool).Create(ctx, userID, &id, "2026-12-20", nil, nil); !errors.Is(err, db.ErrWorkoutArchived) {
		t.Errorf("scheduling an archived workout: err = %v, want ErrWorkoutArchived", err)
	}
	if _, err := db.NewQueuedWorkoutStore(pool).Create(ctx, userID, &id, "Old Push", false, 1, nil, weekPlanMonday); !errors.Is(err, db.ErrWorkoutArchived) {
		t.Errorf("queueing an archived workout: err = %v, want ErrWorkoutArchived", err)
	}
	if _, err := db.NewRecurringWorkoutStore(pool).Create(ctx, userID, &id, 1, 0); !errors.Is(err, db.ErrWorkoutArchived) {
		t.Errorf("a recurrence of an archived workout: err = %v, want ErrWorkoutArchived", err)
	}
	if _, err := store.Unarchive(ctx, id, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.NewScheduledWorkoutStore(pool).Create(ctx, userID, &id, "2026-12-20", nil, nil); err != nil {
		t.Errorf("scheduling a restored workout: %v", err)
	}
}

func TestWeekPlan_ArchivedWorkoutStillShown(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := weekPlanUser(t, pool)
	workoutID, _ := weekPlanWorkout(t, pool, userID, "Retired", "", 0)
	weekPlanSchedule(t, pool, userID, &workoutID, "2026-12-14")
	if _, err := pool.Exec(ctx, `UPDATE workouts SET archived_at = now() WHERE id=$1`, workoutID); err != nil {
		t.Fatal(err)
	}

	plan, err := db.NewWeekPlanStore(pool).Get(ctx, userID, weekPlanMonday)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(plan.Entries) != 1 || !plan.Entries[0].Archived || plan.Entries[0].Workout.ArchivedAt == nil {
		t.Errorf("entries = %+v, want the archived workout flagged archived", plan.Entries)
	}
}

// A session started before the workout was archived (on another device, say)
// still finishes: logging takes no notice of archive state.
func TestArchiveWorkout_ASessionInProgressStillLogs(t *testing.T) {
	pool, ctx, store, userID, id := archiveFixture(t)
	if _, err := store.Archive(ctx, id, userID, false); err != nil {
		t.Fatal(err)
	}
	logs := db.NewWorkoutLogStore(pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM workout_logs WHERE created_by=$1`, userID) })
	log, err := logs.Create(ctx, &id, userID, "youLead", 1800, nil, nil, db.Readiness{}, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("logging a session on an archived workout: %v", err)
	}
	if log.WorkoutID == nil || *log.WorkoutID != id {
		t.Errorf("log workout = %v, want %s", log.WorkoutID, id)
	}
}

// A weekly-repeating queue entry of an archived workout is not copied into
// the coming week: Archive stops it repeating, and RegenerateWeek skips an
// archived workout's row that still repeats.
func TestArchiveWorkout_StopsWeeklyRepeat(t *testing.T) {
	pool, ctx, store, userID, id := archiveFixture(t)
	queue := db.NewQueuedWorkoutStore(pool)
	thisWeek := thisSundayTest(time.Now())
	lastWeek := thisWeek.AddDate(0, 0, -7)

	// Last week's entry does not block archiving, but it still repeats.
	entry, err := queue.Create(ctx, userID, &id, "Old Push", true, 1, nil, lastWeek)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := store.Archive(ctx, id, userID, false); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	var repeats bool
	if err := pool.QueryRow(ctx, `SELECT repeat_weekly FROM queued_workouts WHERE id=$1`, entry.ID).Scan(&repeats); err != nil {
		t.Fatal(err)
	}
	if repeats {
		t.Error("last week's entry still repeats after archiving")
	}

	// A row that still repeats, as one written before this fix, is skipped too.
	if _, err := pool.Exec(ctx, `UPDATE queued_workouts SET repeat_weekly = true WHERE id=$1`, entry.ID); err != nil {
		t.Fatal(err)
	}
	if err := queue.RegenerateWeek(ctx, thisWeek); err != nil {
		t.Fatalf("RegenerateWeek: %v", err)
	}
	items, err := queue.List(ctx, userID, thisWeek)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("this week's queue = %+v, want the archived workout not queued again", items)
	}
}
