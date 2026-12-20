package db_test

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

var healthStart = time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC)

// healthWorkout is an hour's walk starting at start.
func healthWorkout(externalID string, start time.Time) db.AppleHealthWorkout {
	end := start.Add(time.Hour)
	duration, distance := 3600, 5000.0
	return db.AppleHealthWorkout{
		ExternalID: externalID, Sport: "walking", Name: "Morning walk", StartedAt: start, EndedAt: &end,
		LocalDate: start.Format(time.DateOnly), DurationSeconds: &duration, DistanceMeters: &distance,
	}
}

func healthActivities(t *testing.T, ctx context.Context, store *db.ActivityStore, userID string) map[string]db.Activity {
	t.Helper()
	list, err := store.List(ctx, userID, db.ActivityFilter{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]db.Activity{}
	for _, a := range list {
		if a.Source == db.AppleHealthSource {
			out[*a.ExternalID] = a
		}
	}
	return out
}

func TestActivityStore_ImportAppleHealth_UpsertRepeatAndDelete(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	store := db.NewActivityStore(pool)

	unknown := healthWorkout("B", healthStart.Add(24*time.Hour))
	unknown.Sport = "underwater_basket_weaving"
	batch := db.AppleHealthBatch{Workouts: []db.AppleHealthWorkout{healthWorkout("A", healthStart), unknown}}
	got, err := store.ImportAppleHealth(ctx, userID, batch)
	if err != nil {
		t.Fatalf("ImportAppleHealth: %v", err)
	}
	if got != (db.AppleHealthImportResult{Imported: 2}) {
		t.Errorf("first batch = %+v, want 2 imported", got)
	}
	rows := healthActivities(t, ctx, store, userID)
	if a := rows["A"]; a.Sport != "walking" || a.Name != "Morning walk" || a.DurationSeconds == nil || *a.DurationSeconds != 3600 ||
		a.LocalDate != "2026-12-01" || a.DistanceMeters == nil || *a.DistanceMeters != 5000 {
		t.Errorf("A = %+v", a)
	}
	if rows["B"].Sport != "other" {
		t.Errorf("an unknown sport stored as %q, want other", rows["B"].Sport)
	}
	var lastSync *time.Time
	if err := pool.QueryRow(ctx, `SELECT last_sync_at FROM integration_connections WHERE user_id=$1 AND provider='apple_health'`, userID).
		Scan(&lastSync); err != nil || lastSync == nil {
		t.Fatalf("apple_health connection after the first batch: last_sync_at=%v err=%v", lastSync, err)
	}

	// The same batch again updates the rows it already made.
	renamed := healthWorkout("A", healthStart)
	renamed.Name = "Renamed walk"
	renamed.DurationSeconds = nil // derived from ended_at
	got, err = store.ImportAppleHealth(ctx, userID, db.AppleHealthBatch{Workouts: []db.AppleHealthWorkout{renamed, unknown}})
	if err != nil || got != (db.AppleHealthImportResult{Updated: 2}) {
		t.Fatalf("repeat batch = %+v err=%v, want 2 updated", got, err)
	}
	rows = healthActivities(t, ctx, store, userID)
	if len(rows) != 2 || rows["A"].Name != "Renamed walk" || rows["A"].DurationSeconds == nil || *rows["A"].DurationSeconds != 3600 {
		t.Errorf("after the repeat batch: %+v", rows)
	}

	// A deleted id removes its row; one never seen removes nothing.
	got, err = store.ImportAppleHealth(ctx, userID, db.AppleHealthBatch{Deleted: []string{"A", "never-seen"}})
	if err != nil || got != (db.AppleHealthImportResult{Removed: 1}) {
		t.Fatalf("deletion = %+v err=%v, want 1 removed", got, err)
	}
	if rows = healthActivities(t, ctx, store, userID); len(rows) != 1 || rows["B"].ID == "" {
		t.Errorf("after the deletion: %+v, want only B", rows)
	}
}

func TestActivityStore_ImportAppleHealth_TombstonedIsSkipped(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	store := db.NewActivityStore(pool)

	batch := db.AppleHealthBatch{Workouts: []db.AppleHealthWorkout{healthWorkout("A", healthStart)}}
	if _, err := store.ImportAppleHealth(ctx, userID, batch); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, healthActivities(t, ctx, store, userID)["A"].ID, userID); err != nil {
		t.Fatal(err)
	}
	got, err := store.ImportAppleHealth(ctx, userID, batch)
	if err != nil || got != (db.AppleHealthImportResult{SkippedDeleted: 1}) {
		t.Fatalf("batch after a delete in Levitate = %+v err=%v, want 1 skipped_deleted", got, err)
	}
	if rows := healthActivities(t, ctx, store, userID); len(rows) != 0 {
		t.Errorf("a deleted workout came back: %+v", rows)
	}
}

func TestActivityStore_ImportAppleHealth_Invalid(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	store := db.NewActivityStore(pool)

	tooMany := db.AppleHealthBatch{}
	for i := range db.AppleHealthMaxBatch + 1 {
		tooMany.Workouts = append(tooMany.Workouts, healthWorkout(strconv.Itoa(i), healthStart.Add(time.Duration(i)*2*time.Hour)))
	}
	noID := healthWorkout("", healthStart)
	endsFirst := healthWorkout("A", healthStart)
	before := healthStart.Add(-time.Minute)
	endsFirst.EndedAt = &before
	badDate := healthWorkout("A", healthStart)
	badDate.LocalDate = "1/12/2026"
	for _, tc := range []struct {
		name  string
		batch db.AppleHealthBatch
		want  error
	}{
		{"201 workouts", tooMany, db.ErrAppleHealthBatchTooLarge},
		{"no external_id", db.AppleHealthBatch{Workouts: []db.AppleHealthWorkout{noID}}, db.ErrActivityExternalIDRequired},
		{"ends before it starts", db.AppleHealthBatch{Workouts: []db.AppleHealthWorkout{endsFirst}}, db.ErrActivityEndsBeforeStart},
		{"bad local_date", db.AppleHealthBatch{Workouts: []db.AppleHealthWorkout{badDate}}, db.ErrInvalidActivityDate},
	} {
		if _, err := store.ImportAppleHealth(ctx, userID, tc.batch); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
	if rows := healthActivities(t, ctx, store, userID); len(rows) != 0 {
		t.Errorf("a refused batch wrote %d activities", len(rows))
	}

	// Exactly the limit is accepted.
	tooMany.Workouts = tooMany.Workouts[:db.AppleHealthMaxBatch]
	if got, err := store.ImportAppleHealth(ctx, userID, tooMany); err != nil || got.Imported != db.AppleHealthMaxBatch {
		t.Errorf("a batch of %d: %+v err=%v", db.AppleHealthMaxBatch, got, err)
	}
}

// Health after Strava: a Health workout overlapping a Strava activity is
// skipped as a duplicate; manual entries do not count.
func TestActivityStore_ImportAppleHealth_SkipsWhatADirectSourceHas(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	store := db.NewActivityStore(pool)

	// Strava's ride is 06:00–07:00 on Dec 1 (importedInput).
	if _, err := store.UpsertImported(ctx, userID, importedInput("901", "Morning ride")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(ctx, userID, activityInput("walking", "Manual walk", healthStart.Add(48*time.Hour))); err != nil {
		t.Fatal(err)
	}
	overlapping := healthWorkout("overlaps", healthStart.Add(30*time.Minute))
	after := healthWorkout("after", healthStart.Add(time.Hour)) // starts as the ride ends
	noSpan := healthWorkout("near-start", healthStart.Add(8*time.Minute))
	noSpan.EndedAt, noSpan.DurationSeconds = nil, nil
	farStart := healthWorkout("far-start", healthStart.Add(-20*time.Minute))
	farStart.EndedAt, farStart.DurationSeconds = nil, nil
	overManual := healthWorkout("over-manual", healthStart.Add(48*time.Hour))

	got, err := store.ImportAppleHealth(ctx, userID, db.AppleHealthBatch{
		Workouts: []db.AppleHealthWorkout{overlapping, after, noSpan, farStart, overManual},
	})
	if err != nil {
		t.Fatalf("ImportAppleHealth: %v", err)
	}
	if got != (db.AppleHealthImportResult{Imported: 3, SkippedDuplicate: 2}) {
		t.Errorf("batch over a Strava ride = %+v, want 3 imported and 2 duplicates", got)
	}
	rows := healthActivities(t, ctx, store, userID)
	for _, id := range []string{"after", "far-start", "over-manual"} {
		if _, ok := rows[id]; !ok {
			t.Errorf("%s was not imported", id)
		}
	}
	for _, id := range []string{"overlaps", "near-start"} {
		if _, ok := rows[id]; ok {
			t.Errorf("%s was imported over the Strava ride", id)
		}
	}
}

// Strava after Health: storing a direct-source activity removes the Health
// workout it overlaps and tombstones it, so the next batch skips it.
func TestActivityStore_UpsertImported_ReplacesOverlappingAppleHealth(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{userID, otherID}) })
	store := db.NewActivityStore(pool)

	overlapping := healthWorkout("overlaps", healthStart.Add(15*time.Minute))
	elsewhere := healthWorkout("elsewhere", healthStart.Add(3*time.Hour))
	batch := db.AppleHealthBatch{Workouts: []db.AppleHealthWorkout{overlapping, elsewhere}}
	for _, u := range []string{userID, otherID} {
		if got, err := store.ImportAppleHealth(ctx, u, batch); err != nil || got.Imported != 2 {
			t.Fatalf("ImportAppleHealth: %+v err=%v", got, err)
		}
	}

	if _, err := store.UpsertImported(ctx, userID, importedInput("901", "Morning ride")); err != nil {
		t.Fatalf("UpsertImported: %v", err)
	}
	rows := healthActivities(t, ctx, store, userID)
	if _, ok := rows["overlaps"]; ok {
		t.Errorf("the overlapping Health workout was kept beside the Strava ride")
	}
	if _, ok := rows["elsewhere"]; !ok {
		t.Errorf("a Health workout at another time was removed")
	}
	if len(healthActivities(t, ctx, store, otherID)) != 2 {
		t.Errorf("another user's Health workouts were touched")
	}

	// The next batch does not bring it back.
	got, err := store.ImportAppleHealth(ctx, userID, batch)
	if err != nil || got != (db.AppleHealthImportResult{Updated: 1, SkippedDuplicate: 1}) {
		t.Errorf("next batch = %+v err=%v, want 1 updated and 1 duplicate", got, err)
	}
	// Even once the Strava ride is gone, the tombstone keeps it out.
	if err := store.DeleteImported(ctx, userID, "strava", "901"); err != nil {
		t.Fatal(err)
	}
	if got, err := store.ImportAppleHealth(ctx, userID, batch); err != nil || got.SkippedDeleted != 1 {
		t.Errorf("batch after the ride is gone = %+v err=%v, want 1 skipped_deleted", got, err)
	}
}

// Without a span on either side, the rule compares start times within ten
// minutes.
func TestActivityStore_UpsertImported_ReplacesAppleHealthNearItsStart(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	store := db.NewActivityStore(pool)

	near := healthWorkout("near", healthStart.Add(-9*time.Minute))
	far := healthWorkout("far", healthStart.Add(-11*time.Minute))
	far.EndedAt, far.DurationSeconds = nil, nil
	if _, err := store.ImportAppleHealth(ctx, userID, db.AppleHealthBatch{Workouts: []db.AppleHealthWorkout{near, far}}); err != nil {
		t.Fatal(err)
	}
	ride := importedInput("901", "Ride")
	ride.DurationSeconds = nil
	if _, err := store.UpsertImported(ctx, userID, ride); err != nil {
		t.Fatal(err)
	}
	rows := healthActivities(t, ctx, store, userID)
	if _, ok := rows["near"]; ok {
		t.Errorf("a Health workout starting 9 minutes before a spanless ride was kept")
	}
	if _, ok := rows["far"]; !ok {
		t.Errorf("a Health workout starting 11 minutes before a spanless ride was removed")
	}
}

func TestActivityStore_UpsertImported_TombstonedDirectRemovesNothing(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	store := db.NewActivityStore(pool)

	ride, err := store.UpsertImported(ctx, userID, importedInput("901", "Ride"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, ride.ID, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ImportAppleHealth(ctx, userID, db.AppleHealthBatch{Workouts: []db.AppleHealthWorkout{healthWorkout("A", healthStart)}}); err != nil {
		t.Fatal(err)
	}
	// The ride stays deleted, so the Health workout is all the user has.
	if _, err := store.UpsertImported(ctx, userID, importedInput("901", "Ride")); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("UpsertImported of a deleted ride: got %v, want ErrNoRows", err)
	}
	if _, ok := healthActivities(t, ctx, store, userID)["A"]; !ok {
		t.Errorf("a deleted ride's re-import removed the Health workout")
	}
}
