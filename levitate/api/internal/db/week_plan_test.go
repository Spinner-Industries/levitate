package db_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// weekPlanMonday is the week every week plan test reads.
var weekPlanMonday = time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)

// weekPlanUser returns a fresh user whose rows are removed after the test.
func weekPlanUser(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM scheduled_workouts WHERE user_id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM queued_workouts WHERE user_id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})
	return userID
}

// weekPlanWorkout inserts a workout owned by ownerID with one exercise of one
// set, as version 1 of a new lineage or the next version of rootID.
func weekPlanWorkout(t *testing.T, pool *pgxpool.Pool, ownerID, name, rootID string, version int) (id, root string) {
	t.Helper()
	ctx := context.Background()
	if rootID == "" {
		if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by)
			VALUES ($1, 'personalized', $2) RETURNING id, root_id`, name, ownerID).Scan(&id, &root); err != nil {
			t.Fatalf("insert workout: %v", err)
		}
	} else {
		if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by, root_id, version)
			VALUES ($1, 'personalized', $2, $3, $4) RETURNING id, root_id`, name, ownerID, rootID, version).Scan(&id, &root); err != nil {
			t.Fatalf("insert workout version: %v", err)
		}
	}
	var sectionID, exerciseID string
	if err := pool.QueryRow(ctx, `INSERT INTO workout_sections (workout_id, name, sort_order)
		VALUES ($1, 'main', 0) ON CONFLICT DO NOTHING RETURNING id`, id).Scan(&sectionID); err != nil {
		if err := pool.QueryRow(ctx, `SELECT id FROM workout_sections WHERE workout_id=$1 AND lower(name)='main'`, id).Scan(&sectionID); err != nil {
			t.Fatalf("section: %v", err)
		}
	}
	if err := pool.QueryRow(ctx, `INSERT INTO workout_exercises (workout_id, movement_name, exercise_name, section, section_id, sort_order)
		VALUES ($1, $2, $2, 'main', $3, 0) RETURNING id`, id, name+" lift", sectionID).Scan(&exerciseID); err != nil {
		t.Fatalf("insert exercise: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO workout_exercise_sets (workout_exercise_id, set_index, set_type, reps_lo, reps_hi)
		VALUES ($1, 0, 'working', 8, 10)`, exerciseID); err != nil {
		t.Fatalf("insert set: %v", err)
	}
	return id, root
}

func weekPlanSchedule(t *testing.T, pool *pgxpool.Pool, userID string, workoutID *string, date string) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), `INSERT INTO scheduled_workouts (user_id, workout_id, date)
		VALUES ($1, $2, $3::date) RETURNING id`, userID, workoutID, date).Scan(&id); err != nil {
		t.Fatalf("schedule: %v", err)
	}
	return id
}

func TestWeekPlan_EmptyWeek(t *testing.T) {
	pool := testutil.Connect(t)
	userID := weekPlanUser(t, pool)

	plan, err := db.NewWeekPlanStore(pool).Get(context.Background(), userID, weekPlanMonday)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if plan.WeekStart != "2026-12-14" {
		t.Errorf("week_start = %q, want 2026-12-14", plan.WeekStart)
	}
	if plan.Entries == nil || len(plan.Entries) != 0 || plan.Orphans == nil || len(plan.Orphans) != 0 {
		t.Errorf("entries = %v, orphans = %v, want two empty lists", plan.Entries, plan.Orphans)
	}
}

func TestWeekPlan_WorkoutOnTwoDaysIsOneEntry(t *testing.T) {
	pool := testutil.Connect(t)
	userID := weekPlanUser(t, pool)
	workoutID, _ := weekPlanWorkout(t, pool, userID, "Push", "", 0)
	mon := weekPlanSchedule(t, pool, userID, &workoutID, "2026-12-14")
	thu := weekPlanSchedule(t, pool, userID, &workoutID, "2026-12-17")
	// Outside the week on both sides.
	weekPlanSchedule(t, pool, userID, &workoutID, "2026-12-13")
	weekPlanSchedule(t, pool, userID, &workoutID, "2026-12-21")

	plan, err := db.NewWeekPlanStore(pool).Get(context.Background(), userID, weekPlanMonday)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(plan.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(plan.Entries))
	}
	e := plan.Entries[0]
	if e.WorkoutID != workoutID || !e.Editable {
		t.Errorf("entry workout = %s editable=%v, want %s editable", e.WorkoutID, e.Editable, workoutID)
	}
	want := []db.WeekPlanDay{{Date: "2026-12-14", ScheduledWorkoutID: mon}, {Date: "2026-12-17", ScheduledWorkoutID: thu}}
	if len(e.Days) != 2 || e.Days[0] != want[0] || e.Days[1] != want[1] {
		t.Errorf("days = %+v, want %+v", e.Days, want)
	}
	if e.UnscheduledCount != 0 || len(e.QueuedWorkoutIDs) != 0 {
		t.Errorf("unscheduled = %d queued = %v, want none", e.UnscheduledCount, e.QueuedWorkoutIDs)
	}
	if e.Workout.ID != workoutID || len(e.Workout.Exercises) != 1 || len(e.Workout.Exercises[0].Sets) != 1 || len(e.Workout.Sections) != 1 {
		t.Errorf("workout detail = %+v, want the workout with one exercise of one set in one section", e.Workout)
	}
}

func TestWeekPlan_SupersededVersionResolvesToLatest(t *testing.T) {
	pool := testutil.Connect(t)
	userID := weekPlanUser(t, pool)
	v1, root := weekPlanWorkout(t, pool, userID, "Legs", "", 0)
	weekPlanSchedule(t, pool, userID, &v1, "2026-12-15")
	v2, _ := weekPlanWorkout(t, pool, userID, "Legs v2", root, 2)
	weekPlanSchedule(t, pool, userID, &v2, "2026-12-18")

	plan, err := db.NewWeekPlanStore(pool).Get(context.Background(), userID, weekPlanMonday)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(plan.Entries) != 1 {
		t.Fatalf("entries = %d, want 1 for the lineage", len(plan.Entries))
	}
	e := plan.Entries[0]
	if e.WorkoutID != v2 || e.Workout.ID != v2 || e.Workout.Name != "Legs v2" || e.Workout.Version != 2 {
		t.Errorf("entry = %s (%q v%d), want latest version %s", e.Workout.ID, e.Workout.Name, e.Workout.Version, v2)
	}
	if len(e.Days) != 2 {
		t.Errorf("days = %+v, want both scheduled days", e.Days)
	}
}

func TestWeekPlan_QueueOnlyEntryAndOrder(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := weekPlanUser(t, pool)
	queued, _ := weekPlanWorkout(t, pool, userID, "Arms", "", 0)
	late, _ := weekPlanWorkout(t, pool, userID, "Back", "", 0)
	early, _ := weekPlanWorkout(t, pool, userID, "Zone 2", "", 0)
	weekPlanSchedule(t, pool, userID, &late, "2026-12-16")
	weekPlanSchedule(t, pool, userID, &early, "2026-12-14")

	// This Week entries are stored against the Sunday before the Monday.
	var queueID string
	if err := pool.QueryRow(ctx, `INSERT INTO queued_workouts (user_id, workout_id, workout_name, times_per_week, week_start)
		VALUES ($1, $2, 'Arms', 2, '2026-12-13') RETURNING id`, userID, queued).Scan(&queueID); err != nil {
		t.Fatal(err)
	}
	// Next week's entry is not this week's.
	if _, err := pool.Exec(ctx, `INSERT INTO queued_workouts (user_id, workout_id, workout_name, times_per_week, week_start)
		VALUES ($1, $2, 'Back', 1, '2026-12-20')`, userID, late); err != nil {
		t.Fatal(err)
	}

	plan, err := db.NewWeekPlanStore(pool).Get(ctx, userID, weekPlanMonday)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(plan.Entries) != 3 {
		t.Fatalf("entries = %d, want 3", len(plan.Entries))
	}
	if got := []string{plan.Entries[0].WorkoutID, plan.Entries[1].WorkoutID, plan.Entries[2].WorkoutID}; got[0] != early || got[1] != late || got[2] != queued {
		t.Errorf("order = %v, want Monday's, Wednesday's, then the queue-only entry", got)
	}
	q := plan.Entries[2]
	if len(q.Days) != 0 || q.UnscheduledCount != 2 || len(q.QueuedWorkoutIDs) != 1 || q.QueuedWorkoutIDs[0] != queueID {
		t.Errorf("queue entry = days %v unscheduled %d queued %v, want no days, 2 unscheduled, %s", q.Days, q.UnscheduledCount, q.QueuedWorkoutIDs, queueID)
	}
	if plan.Entries[1].UnscheduledCount != 0 {
		t.Errorf("next week's queue entry counted this week")
	}
}

func TestWeekPlan_OtherUsersWorkoutIsNotEditable(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := weekPlanUser(t, pool)
	trainerID := weekPlanUser(t, pool)
	workoutID, root := weekPlanWorkout(t, pool, trainerID, "Coach Day", "", 0)
	if _, err := pool.Exec(ctx, `INSERT INTO user_workout_library (user_id, workout_root_id) VALUES ($1, $2)`, userID, root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM user_workout_library WHERE user_id=$1`, userID) })
	weekPlanSchedule(t, pool, userID, &workoutID, "2026-12-19")

	plan, err := db.NewWeekPlanStore(pool).Get(ctx, userID, weekPlanMonday)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(plan.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(plan.Entries))
	}
	if e := plan.Entries[0]; e.Editable || e.Workout.ID != workoutID {
		t.Errorf("trainer's workout editable=%v id=%s, want not editable %s", e.Editable, e.Workout.ID, workoutID)
	}
}

func TestWeekPlan_DeletedWorkoutIsAnOrphan(t *testing.T) {
	pool := testutil.Connect(t)
	userID := weekPlanUser(t, pool)
	id := weekPlanSchedule(t, pool, userID, nil, "2026-12-16")

	plan, err := db.NewWeekPlanStore(pool).Get(context.Background(), userID, weekPlanMonday)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(plan.Entries) != 0 || len(plan.Orphans) != 1 {
		t.Fatalf("entries = %d orphans = %d, want 0 and 1", len(plan.Entries), len(plan.Orphans))
	}
	o := plan.Orphans[0]
	if o.ScheduledWorkoutID == nil || *o.ScheduledWorkoutID != id || o.Date == nil || *o.Date != "2026-12-16" {
		t.Errorf("orphan = %+v, want scheduled row %s on 2026-12-16", o, id)
	}
}

func TestWeekPlan_LoggedReadsAcrossVersions(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := weekPlanUser(t, pool)
	otherID := weekPlanUser(t, pool)
	v1, root := weekPlanWorkout(t, pool, userID, "Legs", "", 0)
	v2, _ := weekPlanWorkout(t, pool, userID, "Legs", root, 2)
	never, _ := weekPlanWorkout(t, pool, userID, "Arms", "", 0)
	weekPlanSchedule(t, pool, userID, &v2, "2026-12-15")
	weekPlanSchedule(t, pool, userID, &never, "2026-12-16")

	if _, err := pool.Exec(ctx, `INSERT INTO workout_logs (workout_id, created_by, date, duration_seconds) VALUES
		($1, $3, '2026-12-01', 3000),
		($2, $3, '2026-12-08', 4000),
		($2, $3, '2026-12-09', 0),
		($2, $4, '2026-12-10', 9999)`, v1, v2, userID, otherID); err != nil {
		t.Fatal(err)
	}

	plan, err := db.NewWeekPlanStore(pool).Get(ctx, userID, weekPlanMonday)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(plan.Entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(plan.Entries))
	}
	legs, arms := plan.Entries[0], plan.Entries[1]
	want := db.LoggedDurations{Sessions: 2, MedianSec: 3500, LastSec: 4000}
	if legs.WorkoutID != v2 || legs.Logged == nil || *legs.Logged != want {
		t.Errorf("Legs logged = %+v, want %+v from both versions, the caller's only", legs.Logged, want)
	}
	if arms.Logged != nil {
		t.Errorf("Arms logged = %+v, want null when never logged", arms.Logged)
	}
}

func TestWeekPlan_CatalogForTotals(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := weekPlanUser(t, pool)
	suffix := fmt.Sprint(time.Now().UnixNano())
	group := "Calves " + suffix

	var movementID, familyID, exerciseID string
	if err := pool.QueryRow(ctx, `INSERT INTO movements (name, category) VALUES ($1, 'Legs') RETURNING id`, "Calf Raise "+suffix).Scan(&movementID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO exercise_families (name, movement_id, is_custom) VALUES ($1, $2, true) RETURNING id`, "Calf Raise "+suffix, movementID).Scan(&familyID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO exercises (name, movement_id, family_id) VALUES ($1, $2, $3) RETURNING id`, "Seated Calf Raise "+suffix, movementID, familyID).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct {
		name    string
		group   string
		primary bool
	}{{"Soleus " + suffix, group, true}, {"Hamstring " + suffix, "Hamstrings " + suffix, false}} {
		if _, err := pool.Exec(ctx,
			`WITH mu AS (INSERT INTO muscles (name, muscle_group, body_region) VALUES ($1, $2, 'calves') RETURNING id)
			 INSERT INTO movement_muscles (movement_id, muscle_id, is_primary) SELECT $3, id, $4 FROM mu`,
			m.name, m.group, movementID, m.primary); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by = $1`, userID)
		pool.Exec(ctx, `DELETE FROM movement_muscles WHERE movement_id = $1`, movementID)
		pool.Exec(ctx, `DELETE FROM muscles WHERE name LIKE '% ' || $1`, suffix)
		pool.Exec(ctx, `DELETE FROM exercises WHERE id = $1`, exerciseID)
		pool.Exec(ctx, `DELETE FROM exercise_families WHERE id = $1`, familyID)
		pool.Exec(ctx, `DELETE FROM movements WHERE id = $1`, movementID)
	})

	workoutID, _ := weekPlanWorkout(t, pool, userID, "Calves", "", 0)
	var sectionID string
	if err := pool.QueryRow(ctx, `SELECT id FROM workout_sections WHERE workout_id = $1`, workoutID).Scan(&sectionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO workout_exercises (workout_id, movement_name, exercise_name, section, section_id, sort_order, slot_kind, muscle_groups)
		VALUES ($1, '', $2, 'main', $3, 1, 'exercise', NULL), ($1, '', '', 'main', $3, 2, 'body_area', ARRAY[$4])`,
		workoutID, "Seated Calf Raise "+suffix, sectionID, group); err != nil {
		t.Fatal(err)
	}
	weekPlanSchedule(t, pool, userID, &workoutID, "2026-12-14")

	plan, err := db.NewWeekPlanStore(pool).Get(ctx, userID, weekPlanMonday)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	c := plan.Catalog
	if x := c.Exercises[exerciseID]; x.FamilyID == nil || *x.FamilyID != familyID {
		t.Errorf("catalog exercise = %+v, want family %s", x, familyID)
	}
	if f := c.Families[familyID]; f.MovementID == nil || *f.MovementID != movementID {
		t.Errorf("family = %+v, want movement %s", f, movementID)
	}
	m := c.Movements[movementID]
	if m.Category != "Legs" || len(m.Primary) != 1 || m.Primary[0].Group != group || m.Primary[0].BodyRegion != "calves" {
		t.Errorf("movement = %+v, want its one primary muscle in %s, calves", m, group)
	}
	if got := c.MuscleGroupRegions[group]; len(got) != 1 || got[0] != "calves" {
		t.Errorf("regions of %s = %v, want [calves]", group, got)
	}
}

func TestWeekPlan_DayCarriesItsNotes(t *testing.T) {
	pool := testutil.Connect(t)
	userID := weekPlanUser(t, pool)
	workoutID, _ := weekPlanWorkout(t, pool, userID, "Noted", "", 0)
	id := weekPlanSchedule(t, pool, userID, &workoutID, "2026-12-15")
	if _, err := pool.Exec(context.Background(), `UPDATE scheduled_workouts SET notes='Gym opens late' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	plan, err := db.NewWeekPlanStore(pool).Get(context.Background(), userID, weekPlanMonday)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Entries) != 1 || len(plan.Entries[0].Days) != 1 || plan.Entries[0].Days[0].Notes == nil || *plan.Entries[0].Days[0].Notes != "Gym opens late" {
		t.Errorf("days = %+v, want the day with its notes", plan.Entries)
	}
}

// The week holds an activity by its local_date, not by started_at's UTC date.
func TestWeekPlan_ActivitiesByLocalDate(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := weekPlanUser(t, pool)
	otherID := weekPlanUser(t, pool)
	insert := func(owner, name, startedAt, localDate string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO activities (user_id, sport, name, started_at, local_date, duration_seconds, distance_meters, source, external_id, external_url)
			VALUES ($1, 'cycling', $2, $3::timestamptz, $4::date, 3600, 20000, CASE WHEN $2 = 'Imported' THEN 'strava' ELSE 'manual' END,
			        CASE WHEN $2 = 'Imported' THEN 'ext-1' END, CASE WHEN $2 = 'Imported' THEN 'https://www.strava.com/activities/1' END)`,
			owner, name, startedAt, localDate); err != nil {
			t.Fatalf("insert activity: %v", err)
		}
	}
	// Sunday evening in Honolulu is Monday in UTC: still last week.
	insert(userID, "Last Sunday", "2026-12-14T05:00:00Z", "2026-12-13")
	// Sunday evening in Los Angeles is next Monday in UTC: this week.
	insert(userID, "This Sunday", "2026-12-21T03:00:00Z", "2026-12-20")
	insert(userID, "Imported", "2026-12-15T09:00:00Z", "2026-12-15")
	// Monday morning in Auckland is Sunday in UTC: this week.
	insert(userID, "This Monday", "2026-12-13T19:00:00Z", "2026-12-14")
	insert(otherID, "Not mine", "2026-12-16T09:00:00Z", "2026-12-16")

	plan, err := db.NewWeekPlanStore(pool).Get(ctx, userID, weekPlanMonday)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	var names []string
	for _, a := range plan.Activities {
		names = append(names, a.Name)
	}
	if fmt.Sprint(names) != "[This Monday Imported This Sunday]" {
		t.Fatalf("activities = %v, want This Monday, Imported, This Sunday (oldest first)", names)
	}
	a := plan.Activities[1]
	if a.ID == "" || a.Sport != "cycling" || a.LocalDate != "2026-12-15" || a.Source != "strava" ||
		a.DurationSeconds == nil || *a.DurationSeconds != 3600 || a.DistanceMeters == nil || *a.DistanceMeters != 20000 || a.ElevationGainMeters != nil ||
		a.ExternalURL == nil || *a.ExternalURL != "https://www.strava.com/activities/1" {
		t.Errorf("activity = %+v", a)
	}
	if plan.Activities[0].ExternalURL != nil {
		t.Errorf("a manual activity has an external_url: %v", *plan.Activities[0].ExternalURL)
	}

	empty, err := db.NewWeekPlanStore(pool).Get(ctx, userID, weekPlanMonday.AddDate(0, 0, 14))
	if err != nil || empty.Activities == nil || len(empty.Activities) != 0 {
		t.Errorf("week without activities = %v (err %v), want an empty list", empty.Activities, err)
	}
}
