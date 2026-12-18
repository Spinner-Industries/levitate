package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func climbingDay(date, area string, routes ...string) db.ActivityImport {
	day, _ := time.Parse(time.DateOnly, date)
	in := db.ActivityImport{
		ExternalID: date + "|" + area, Sport: "climbing", Name: "Climbing: " + area,
		StartedAt: day.Add(12 * time.Hour), LocalDate: date,
	}
	for i, route := range routes {
		in.Climbs = append(in.Climbs, db.ActivityClimbInput{
			Row: i + 2, RouteName: route, RouteType: "sport", Pitches: 1,
			ExternalURL: strPtr("https://www.mountainproject.com/route/" + route),
		})
	}
	return in
}

func TestActivityStore_Import_CreatesMatchesAndDryRuns(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	store := db.NewActivityStore(pool)

	first := []db.ActivityImport{climbingDay("2026-10-10", "Red Rock", "a", "b", "b")}
	dry, err := store.Import(ctx, userID, "mountain_project", first, true)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if !dry.DryRun || dry.DaysCreated != 1 || dry.ClimbsAdded != 3 || len(dry.Days) != 1 || dry.Days[0].ActivityID != nil {
		t.Errorf("dry run = %+v", dry)
	}
	if got, _ := store.List(ctx, userID, db.ActivityFilter{Limit: 10}); len(got) != 0 {
		t.Fatalf("dry run wrote %d activities", len(got))
	}

	res, err := store.Import(ctx, userID, "mountain_project", first, false)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if res.DaysCreated != 1 || res.ClimbsAdded != 3 || res.Days[0].ActivityID == nil {
		t.Fatalf("Import = %+v", res)
	}
	a, err := store.Get(ctx, *res.Days[0].ActivityID, userID)
	if err != nil {
		t.Fatal(err)
	}
	if a.Source != "mountain_project" || a.ExternalID == nil || *a.ExternalID != "2026-10-10|Red Rock" ||
		a.DurationSeconds != nil || len(a.Climbs) != 3 || a.Climbs[0].RouteName != "a" || a.Climbs[2].Position != 2 {
		t.Errorf("imported activity = %+v", a)
	}

	// A third tick of b and a new route: the two b's already there match.
	again := []db.ActivityImport{climbingDay("2026-10-10", "Red Rock", "a", "b", "b", "b", "c")}
	res, err = store.Import(ctx, userID, "mountain_project", again, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.DaysCreated != 0 || res.DaysUpdated != 1 || res.ClimbsAdded != 2 {
		t.Errorf("re-import = %+v, want 1 day updated with 2 climbs", res)
	}
	list, err := store.List(ctx, userID, db.ActivityFilter{Limit: 10})
	if err != nil || len(list) != 1 || len(list[0].Climbs) != 5 || list[0].Climbs[4].RouteName != "c" || list[0].Climbs[4].Position != 4 {
		t.Errorf("List after re-import = %+v, %v", list, err)
	}

	res, err = store.Import(ctx, userID, "mountain_project", again, false)
	if err != nil || res.DaysUnchanged != 1 || res.ClimbsAdded != 0 || len(res.Days) != 0 {
		t.Errorf("same import twice = %+v, %v", res, err)
	}
}

func TestActivityStore_Import_SkipsADeletedDay(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	store := db.NewActivityStore(pool)

	days := []db.ActivityImport{climbingDay("2026-10-10", "Red Rock", "a")}
	res, err := store.Import(ctx, userID, "mountain_project", days, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, *res.Days[0].ActivityID, userID); err != nil {
		t.Fatal(err)
	}
	res, err = store.Import(ctx, userID, "mountain_project", days, false)
	if err != nil || res.DaysCreated != 0 || len(res.Skipped) != 1 || res.Skipped[0].Row != 2 {
		t.Errorf("import after delete = %+v, %v", res, err)
	}
}

func TestActivityStore_ManualActivityHasNoClimbs(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	store := db.NewActivityStore(pool)

	a, err := store.Create(ctx, userID, activityInput("climbing", "Gym", time.Date(2026, 10, 4, 18, 0, 0, 0, time.UTC)))
	if err != nil || a.Climbs == nil || len(a.Climbs) != 0 {
		t.Fatalf("Create = %+v, %v", a.Climbs, err)
	}
	name := "Gym session"
	if a, err = store.Update(ctx, a.ID, userID, db.ActivityPatch{Name: &name}); err != nil || a.Climbs == nil {
		t.Errorf("Update climbs = %v, %v", a.Climbs, err)
	}
}
