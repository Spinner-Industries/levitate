package db_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func thisSundayTest(t time.Time) time.Time {
	t = t.UTC().Truncate(24 * time.Hour)
	for t.Weekday() != time.Sunday {
		t = t.AddDate(0, 0, -1)
	}
	return t
}

func TestQueuedWorkoutStore_Create(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewQueuedWorkoutStore(pool)
	weekStart := thisSundayTest(time.Now())
	q, err := store.Create(ctx, userID, nil, "Morning Run", false, 1, nil, weekStart)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if q.ID == "" {
		t.Fatal("expected non-empty ID")
	}
	if q.UserID != userID {
		t.Errorf("UserID: got %q, want %q", q.UserID, userID)
	}
	if q.WorkoutName != "Morning Run" {
		t.Errorf("WorkoutName: got %q", q.WorkoutName)
	}
	if q.RepeatWeekly {
		t.Error("RepeatWeekly: got true, want false")
	}
	if q.TimesPerWeek != 1 {
		t.Errorf("TimesPerWeek: got %d, want 1", q.TimesPerWeek)
	}
	if q.WeekStart != weekStart.Format("2006-01-02") {
		t.Errorf("WeekStart: got %q, want %q", q.WeekStart, weekStart.Format("2006-01-02"))
	}
}

func TestQueuedWorkoutStore_List(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewQueuedWorkoutStore(pool)
	weekStart := thisSundayTest(time.Now())

	// Empty list for new user.
	items, err := store.List(ctx, userID, weekStart)
	if err != nil {
		t.Fatalf("List (empty): %v", err)
	}
	if len(items) != 0 {
		t.Errorf("expected empty list, got %d", len(items))
	}

	// Create one item.
	if _, err := store.Create(ctx, userID, nil, "Push Day", false, 1, nil, weekStart); err != nil {
		t.Fatalf("Create: %v", err)
	}

	items, err = store.List(ctx, userID, weekStart)
	if err != nil {
		t.Fatalf("List (after create): %v", err)
	}
	if len(items) != 1 {
		t.Errorf("expected 1 item, got %d", len(items))
	}
	if items[0].WorkoutName != "Push Day" {
		t.Errorf("WorkoutName: got %q", items[0].WorkoutName)
	}
}

func TestQueuedWorkoutStore_Update(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewQueuedWorkoutStore(pool)
	weekStart := thisSundayTest(time.Now())

	q, err := store.Create(ctx, userID, nil, "Leg Day", false, 1, nil, weekStart)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	note := "heavy this week"
	updated, err := store.Update(ctx, q.ID, userID, true, 2, 5, &note, nil)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if !updated.RepeatWeekly {
		t.Error("RepeatWeekly: got false, want true")
	}
	if updated.TimesPerWeek != 2 {
		t.Errorf("TimesPerWeek: got %d, want 2", updated.TimesPerWeek)
	}
	if updated.SortOrder != 5 {
		t.Errorf("SortOrder: got %d, want 5", updated.SortOrder)
	}
	if updated.Notes == nil || *updated.Notes != "heavy this week" {
		t.Errorf("Notes: got %v", updated.Notes)
	}
}

func TestQueuedWorkoutStore_Update_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewQueuedWorkoutStore(pool)
	_, err := store.Update(ctx, "00000000-0000-0000-0000-000000000000", userID, false, 1, 0, nil, nil)
	if err != pgx.ErrNoRows {
		t.Errorf("Update nonexistent: got %v, want pgx.ErrNoRows", err)
	}
}

func TestQueuedWorkoutStore_Delete(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewQueuedWorkoutStore(pool)
	weekStart := thisSundayTest(time.Now())

	q, err := store.Create(ctx, userID, nil, "Cardio", false, 1, nil, weekStart)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := store.Delete(ctx, q.ID, userID); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	// Confirm gone.
	items, _ := store.List(ctx, userID, weekStart)
	if len(items) != 0 {
		t.Errorf("expected 0 items after delete, got %d", len(items))
	}
}

func TestQueuedWorkoutStore_Delete_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewQueuedWorkoutStore(pool)
	err := store.Delete(ctx, "00000000-0000-0000-0000-000000000000", userID)
	if err != pgx.ErrNoRows {
		t.Errorf("Delete nonexistent: got %v, want pgx.ErrNoRows", err)
	}
}

func TestQueuedWorkoutStore_AssignOne_Decrements(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewQueuedWorkoutStore(pool)
	weekStart := thisSundayTest(time.Now())

	q, err := store.Create(ctx, userID, nil, "Pull Day", false, 3, nil, weekStart)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	workoutID, err := store.AssignOne(ctx, q.ID, userID)
	if err != nil {
		t.Fatalf("AssignOne: %v", err)
	}
	if workoutID != nil {
		t.Errorf("workoutID: got %v, want nil (no workout_id set)", workoutID)
	}

	// Item should still exist with times_per_week decremented.
	items, _ := store.List(ctx, userID, weekStart)
	if len(items) != 1 {
		t.Fatalf("expected 1 item after decrement, got %d", len(items))
	}
	if items[0].TimesPerWeek != 2 {
		t.Errorf("TimesPerWeek: got %d, want 2", items[0].TimesPerWeek)
	}
}

func TestQueuedWorkoutStore_AssignOne_Clears(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewQueuedWorkoutStore(pool)
	weekStart := thisSundayTest(time.Now())

	q, err := store.Create(ctx, userID, nil, "Single Session", false, 1, nil, weekStart)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	_, err = store.AssignOne(ctx, q.ID, userID)
	if err != nil {
		t.Fatalf("AssignOne: %v", err)
	}

	// Item should be deleted.
	items, _ := store.List(ctx, userID, weekStart)
	if len(items) != 0 {
		t.Errorf("expected 0 items after last session assigned, got %d", len(items))
	}
}

func TestQueuedWorkoutStore_AssignOne_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewQueuedWorkoutStore(pool)
	_, err := store.AssignOne(ctx, "00000000-0000-0000-0000-000000000000", userID)
	if err != pgx.ErrNoRows {
		t.Errorf("AssignOne nonexistent: got %v, want pgx.ErrNoRows", err)
	}
}

func TestQueuedWorkoutStore_AssignToDate_FailureLeavesTheQueue(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM queued_workouts WHERE user_id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM scheduled_workouts WHERE user_id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})
	workouts := db.NewWorkoutStore(pool)
	store := db.NewQueuedWorkoutStore(pool)
	weekStart := thisSundayTest(time.Now())

	for _, times := range []int{1, 3} {
		w, err := workouts.Create(ctx, userID, "Push "+strconv.Itoa(times), "personalized", "youLead", "full", 60, 0, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		q, err := store.Create(ctx, userID, &w.ID, w.Name, false, times, nil, weekStart)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.AssignToDate(ctx, q.ID, userID, "not-a-date"); err == nil {
			t.Error("AssignToDate with a malformed date: got no error")
		}
		if _, err := pool.Exec(ctx, `UPDATE workouts SET archived_at = now() WHERE id = $1`, w.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := store.AssignToDate(ctx, q.ID, userID, "2026-12-30"); !errors.Is(err, db.ErrWorkoutArchived) {
			t.Errorf("AssignToDate of an archived workout: got %v, want ErrWorkoutArchived", err)
		}

		var left int
		if err := pool.QueryRow(ctx, `SELECT times_per_week FROM queued_workouts WHERE id = $1`, q.ID).Scan(&left); err != nil || left != times {
			t.Errorf("queued workout after the failed assigns: times_per_week %d, err %v, want %d", left, err, times)
		}
	}
	var scheduled int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM scheduled_workouts WHERE user_id = $1`, userID).Scan(&scheduled); err != nil || scheduled != 0 {
		t.Errorf("scheduled workouts after the failed assigns: %d, err %v, want 0", scheduled, err)
	}
}

func TestQueuedWorkoutStore_AssignToDate(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID, otherID := testutil.User(t, pool), testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM queued_workouts WHERE user_id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM scheduled_workouts WHERE user_id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1::uuid[])`, []string{userID, otherID})
	})
	w, err := db.NewWorkoutStore(pool).Create(ctx, userID, "Pull", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	store := db.NewQueuedWorkoutStore(pool)
	weekStart := thisSundayTest(time.Now())
	q, err := store.Create(ctx, userID, &w.ID, "Pull", false, 2, nil, weekStart)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.AssignToDate(ctx, q.ID, otherID, "2026-12-29"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("AssignToDate of another user's entry: got %v, want pgx.ErrNoRows", err)
	}

	for i, date := range []string{"2026-12-29", "2026-12-31"} {
		sw, err := store.AssignToDate(ctx, q.ID, userID, date)
		if err != nil {
			t.Fatalf("AssignToDate %s: %v", date, err)
		}
		if sw.WorkoutID == nil || *sw.WorkoutID != w.ID || sw.WorkoutName != "Pull" || sw.Date.Format("2006-01-02") != date {
			t.Errorf("AssignToDate %s: got %+v", date, sw)
		}
		var stored int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM scheduled_workouts WHERE user_id = $1 AND workout_id = $2`, userID, w.ID).Scan(&stored); err != nil || stored != i+1 {
			t.Errorf("scheduled workouts after %s: %d, err %v, want %d", date, stored, err, i+1)
		}
		items, err := store.List(ctx, userID, weekStart)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 && (len(items) != 1 || items[0].TimesPerWeek != 1) {
			t.Errorf("queue after the first of two sessions: %+v, want one entry with one session left", items)
		}
		if i == 1 && len(items) != 0 {
			t.Errorf("queue after the last session: %+v, want it empty", items)
		}
	}
	if _, err := store.AssignToDate(ctx, q.ID, userID, "2026-12-31"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("AssignToDate with no sessions left: got %v, want pgx.ErrNoRows", err)
	}
}

func TestQueuedWorkoutStore_AssignToDate_RefusesPinned(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewQueuedWorkoutStore(pool)
	weekStart := thisSundayTest(time.Now())
	q, err := store.Create(ctx, userID, nil, "Upper", false, 1, []int{2}, weekStart)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AssignToDate(ctx, q.ID, userID, "2026-12-29"); !errors.Is(err, db.ErrQueuedWorkoutPinned) {
		t.Errorf("AssignToDate pinned: got %v, want ErrQueuedWorkoutPinned", err)
	}
	if items, _ := store.List(ctx, userID, weekStart); len(items) != 1 {
		t.Errorf("after a refused assign: got %d items, want 1", len(items))
	}
}

func TestQueuedWorkoutStore_RegenerateWeek(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewQueuedWorkoutStore(pool)

	prevWeek := thisSundayTest(time.Now()).AddDate(0, 0, -7)
	thisWeek := thisSundayTest(time.Now())

	// Add a repeat_weekly item in the previous week.
	if _, err := store.Create(ctx, userID, nil, "Repeat This", true, 2, nil, prevWeek); err != nil {
		t.Fatalf("Create repeat_weekly: %v", err)
	}
	// Add a non-repeat item that should NOT be regenerated.
	if _, err := store.Create(ctx, userID, nil, "One Off", false, 1, nil, prevWeek); err != nil {
		t.Fatalf("Create one-off: %v", err)
	}

	// Regenerate.
	if err := store.RegenerateWeek(ctx, thisWeek); err != nil {
		t.Fatalf("RegenerateWeek: %v", err)
	}

	items, err := store.List(ctx, userID, thisWeek)
	if err != nil {
		t.Fatalf("List after regen: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 regenerated item, got %d", len(items))
	}
	if items[0].WorkoutName != "Repeat This" {
		t.Errorf("wrong item regenerated: %q", items[0].WorkoutName)
	}
	if !items[0].RepeatWeekly {
		t.Error("regenerated item should have repeat_weekly=true")
	}

	// Second call must be idempotent.
	if err := store.RegenerateWeek(ctx, thisWeek); err != nil {
		t.Fatalf("RegenerateWeek (2nd): %v", err)
	}
	items2, _ := store.List(ctx, userID, thisWeek)
	if len(items2) != 1 {
		t.Errorf("idempotency check: expected 1 item, got %d", len(items2))
	}
}

func TestQueuedWorkoutStore_PinnedDaysSetTimesPerWeek(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewQueuedWorkoutStore(pool)
	weekStart := thisSundayTest(time.Now())

	q, err := store.Create(ctx, userID, nil, "Upper", true, 1, []int{1, 3, 5}, weekStart)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if q.TimesPerWeek != 3 || !slices.Equal(q.Weekdays, []int{1, 3, 5}) {
		t.Errorf("pinned Create: got %d× on %v, want 3× on [1 3 5]", q.TimesPerWeek, q.Weekdays)
	}
	if len(q.DoneWeekdays) != 0 || len(q.SkippedWeekdays) != 0 {
		t.Errorf("new entry: got done %v, skipped %v, want none", q.DoneWeekdays, q.SkippedWeekdays)
	}

	unpinned, err := store.Create(ctx, userID, nil, "Lower", false, 2, nil, weekStart)
	if err != nil {
		t.Fatalf("Create unpinned: %v", err)
	}
	if unpinned.TimesPerWeek != 2 || len(unpinned.Weekdays) != 0 {
		t.Errorf("unpinned Create: got %d× on %v, want 2× on none", unpinned.TimesPerWeek, unpinned.Weekdays)
	}
}

func TestQueuedWorkoutStore_UpdateKeepsReplacesAndClearsPinnedDays(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewQueuedWorkoutStore(pool)
	q, err := store.Create(ctx, userID, nil, "Upper", false, 1, []int{1, 4}, thisSundayTest(time.Now()))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := store.SkipDay(ctx, q.ID, userID, 4); err != nil {
		t.Fatalf("SkipDay: %v", err)
	}

	// An app that sends no weekdays keeps them, whatever times it sends.
	kept, err := store.Update(ctx, q.ID, userID, true, 1, 0, nil, nil)
	if err != nil {
		t.Fatalf("Update (nil weekdays): %v", err)
	}
	if !slices.Equal(kept.Weekdays, []int{1, 4}) || kept.TimesPerWeek != 2 || !kept.RepeatWeekly {
		t.Errorf("nil weekdays: got %v %d× repeat=%v, want [1 4] 2× repeat", kept.Weekdays, kept.TimesPerWeek, kept.RepeatWeekly)
	}

	// New days replace them; a skipped day no longer pinned is dropped.
	moved, err := store.Update(ctx, q.ID, userID, true, 1, 0, nil, []int{1, 2, 6})
	if err != nil {
		t.Fatalf("Update (new weekdays): %v", err)
	}
	if !slices.Equal(moved.Weekdays, []int{1, 2, 6}) || moved.TimesPerWeek != 3 || len(moved.SkippedWeekdays) != 0 {
		t.Errorf("new weekdays: got %v %d× skipped %v, want [1 2 6] 3× none skipped", moved.Weekdays, moved.TimesPerWeek, moved.SkippedWeekdays)
	}

	// Empty unpins, and times per week comes from the request again.
	cleared, err := store.Update(ctx, q.ID, userID, true, 2, 0, nil, []int{})
	if err != nil {
		t.Fatalf("Update (empty weekdays): %v", err)
	}
	if len(cleared.Weekdays) != 0 || cleared.TimesPerWeek != 2 {
		t.Errorf("empty weekdays: got %v %d×, want none 2×", cleared.Weekdays, cleared.TimesPerWeek)
	}
}

func TestQueuedWorkoutStore_SkipDaySkipsOnlyThatDay(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewQueuedWorkoutStore(pool)
	q, err := store.Create(ctx, userID, nil, "Upper", false, 1, []int{1, 4}, thisSundayTest(time.Now()))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	skipped, err := store.SkipDay(ctx, q.ID, userID, 1)
	if err != nil {
		t.Fatalf("SkipDay: %v", err)
	}
	if !slices.Equal(skipped.SkippedWeekdays, []int{1}) || !slices.Equal(skipped.Weekdays, []int{1, 4}) {
		t.Errorf("SkipDay(Mon): got skipped %v of %v, want [1] of [1 4]", skipped.SkippedWeekdays, skipped.Weekdays)
	}
	again, err := store.SkipDay(ctx, q.ID, userID, 1)
	if err != nil || !slices.Equal(again.SkippedWeekdays, []int{1}) {
		t.Errorf("SkipDay(Mon) again: got %v, %v, want [1] unchanged", again.SkippedWeekdays, err)
	}
	if _, err := store.SkipDay(ctx, q.ID, userID, 2); !errors.Is(err, db.ErrWeekdayNotPinned) {
		t.Errorf("SkipDay(Tue): got %v, want ErrWeekdayNotPinned", err)
	}
	if _, err := store.SkipDay(ctx, "00000000-0000-0000-0000-000000000000", userID, 1); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("SkipDay nonexistent: got %v, want pgx.ErrNoRows", err)
	}
}

func TestQueuedWorkoutStore_AssignOne_RefusesPinned(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewQueuedWorkoutStore(pool)
	weekStart := thisSundayTest(time.Now())
	q, err := store.Create(ctx, userID, nil, "Upper", false, 1, []int{2}, weekStart)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := store.AssignOne(ctx, q.ID, userID); !errors.Is(err, db.ErrQueuedWorkoutPinned) {
		t.Errorf("AssignOne pinned: got %v, want ErrQueuedWorkoutPinned", err)
	}
	if items, _ := store.List(ctx, userID, weekStart); len(items) != 1 {
		t.Errorf("after a refused assign: got %d items, want 1", len(items))
	}
}

func TestQueuedWorkoutStore_RegenerateWeekKeepsPinnedDays(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewQueuedWorkoutStore(pool)
	thisWeek := thisSundayTest(time.Now())
	prev, err := store.Create(ctx, userID, nil, "Upper", true, 1, []int{1, 4}, thisWeek.AddDate(0, 0, -7))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := store.SkipDay(ctx, prev.ID, userID, 1); err != nil {
		t.Fatalf("SkipDay: %v", err)
	}

	if err := store.RegenerateWeek(ctx, thisWeek); err != nil {
		t.Fatalf("RegenerateWeek: %v", err)
	}
	items, err := store.List(ctx, userID, thisWeek)
	if err != nil || len(items) != 1 {
		t.Fatalf("List after regen: got %d items, %v, want 1", len(items), err)
	}
	next := items[0]
	if !slices.Equal(next.Weekdays, []int{1, 4}) || next.TimesPerWeek != 2 {
		t.Errorf("carried entry: got %v %d×, want [1 4] 2×", next.Weekdays, next.TimesPerWeek)
	}
	if len(next.DoneWeekdays) != 0 || len(next.SkippedWeekdays) != 0 {
		t.Errorf("carried entry: got done %v, skipped %v, want a fresh week", next.DoneWeekdays, next.SkippedWeekdays)
	}
}

func TestQueuedWorkoutStore_UpdateCapsCompletedCountAtFewerPins(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewQueuedWorkoutStore(pool)
	q, err := store.Create(ctx, userID, nil, "Upper", false, 1, []int{1, 3, 5}, thisSundayTest(time.Now()))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE queued_workouts SET completed_count=3, done_weekdays='{1,3,5}' WHERE id=$1`, q.ID); err != nil {
		t.Fatalf("mark done: %v", err)
	}

	fewer, err := store.Update(ctx, q.ID, userID, false, 1, 0, nil, []int{3})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if fewer.TimesPerWeek != 1 || fewer.CompletedCount != 1 || !slices.Equal(fewer.DoneWeekdays, []int{3}) {
		t.Errorf("one pin left: got %d/%d done on %v, want 1/1 on [3]", fewer.CompletedCount, fewer.TimesPerWeek, fewer.DoneWeekdays)
	}
}

// A deleted copy of a repeating row must stay deleted: the hourly
// RegenerateWeek used to copy it again from the previous week's row.
func TestQueuedWorkoutStore_Delete_RepeatingCopyStaysDeleted(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewQueuedWorkoutStore(pool)
	prevWeek := thisSundayTest(time.Now()).AddDate(0, 0, -7)
	thisWeek := thisSundayTest(time.Now())

	if _, err := store.Create(ctx, userID, nil, "Old PT", true, 3, nil, prevWeek); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := store.RegenerateWeek(ctx, thisWeek); err != nil {
		t.Fatalf("RegenerateWeek: %v", err)
	}
	items, err := store.List(ctx, userID, thisWeek)
	if err != nil || len(items) != 1 {
		t.Fatalf("expected 1 regenerated item, got %d (err %v)", len(items), err)
	}

	if err := store.Delete(ctx, items[0].ID, userID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := store.RegenerateWeek(ctx, thisWeek); err != nil {
		t.Fatalf("RegenerateWeek after delete: %v", err)
	}
	items, err = store.List(ctx, userID, thisWeek)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("deleted repeating item came back: %d item(s)", len(items))
	}
}
