package db_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func TestPersonalRecordStore_SetByLog(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID) })
	logs := db.NewWorkoutLogStore(pool)
	records := db.NewPersonalRecordStore(pool)
	bench := func(kg float64, reps int) string {
		t.Helper()
		log, err := logs.Create(ctx, nil, userID, "youLead", 600, nil, nil, db.Readiness{}, nil, nil,
			[]db.SetLogInput{{MovementName: "Bench", SetNumber: 1, Weight: f64(kg), WeightUnit: "kg", Reps: intPtr(reps)}}, nil)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		return log.ID
	}
	kinds := func(logID string) []string {
		t.Helper()
		set, err := records.SetByLog(ctx, userID, logID)
		if err != nil {
			t.Fatalf("SetByLog: %v", err)
		}
		out := []string{}
		for _, r := range set {
			out = append(out, fmt.Sprintf("%s %s %g", r.MovementName, r.Kind, r.Value))
		}
		return out
	}

	first := bench(100, 5)
	heavier := bench(110, 5)
	lighter := bench(105, 5)
	heaviest := bench(120, 1)

	if got := kinds(first); len(got) != 0 {
		t.Errorf("first attempt: %v, want no records", got)
	}
	if got, want := kinds(heavier), []string{"Bench weight 110", "Bench volume 550"}; !slices.Equal(got, want) {
		t.Errorf("heavier log: %v, want %v", got, want)
	}
	if got := kinds(lighter); len(got) != 0 {
		t.Errorf("lighter log: %v, want no records", got)
	}
	if got, want := kinds(heaviest), []string{"Bench weight 120"}; !slices.Equal(got, want) {
		t.Errorf("heaviest log: %v, want %v", got, want)
	}
	// A record keeps counting for the log that set it once a later one beats it.
	if got := kinds(heavier); len(got) != 2 {
		t.Errorf("heavier log after being beaten: %v, want its two records", got)
	}
}

func TestActivityPostStore_SummaryAndMuscleGroups(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	_, authorID := identityUser(t)
	store := db.NewActivityPostStore(pool)
	logs := db.NewWorkoutLogStore(pool)

	suffix := fmt.Sprint(time.Now().UnixNano())
	var movementID, exerciseID string
	if err := pool.QueryRow(ctx, `INSERT INTO movements (name) VALUES ($1) RETURNING id`, "Post Squat "+suffix).Scan(&movementID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO exercises (name, movement_id) VALUES ($1, $2) RETURNING id`, "Post Squat "+suffix, movementID).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct {
		group   string
		primary bool
	}{{"Legs", true}, {"Core", true}, {"Back", false}} {
		if _, err := pool.Exec(ctx,
			`WITH mu AS (INSERT INTO muscles (name, muscle_group, body_region) VALUES ($1, $2, 'quadriceps') RETURNING id)
			 INSERT INTO movement_muscles (movement_id, muscle_id, is_primary) SELECT $3, id, $4 FROM mu`,
			m.group+" "+suffix, m.group, movementID, m.primary); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM movement_muscles WHERE movement_id = $1`, movementID)
		pool.Exec(ctx, `DELETE FROM muscles WHERE name LIKE '% ' || $1`, suffix)
		pool.Exec(ctx, `DELETE FROM exercises WHERE id = $1`, exerciseID)
		pool.Exec(ctx, `DELETE FROM movements WHERE id = $1`, movementID)
	})

	log, err := logs.Create(ctx, nil, authorID, "youLead", 2400, nil, nil, db.Readiness{}, nil, nil, []db.SetLogInput{
		{MovementName: "Squat", SetNumber: 1, Weight: f64(100), WeightUnit: "kg", Reps: intPtr(5)},
		{MovementName: "Squat", SetNumber: 2, Weight: f64(225), WeightUnit: "lb", Reps: intPtr(5), WeightRight: f64(225), RepsRight: intPtr(4)},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE set_logs SET chosen_exercise_id = $2 WHERE workout_log_id = $1`, log.ID, exerciseID); err != nil {
		t.Fatal(err)
	}

	caption := "Squats"
	post, created, err := store.Create(ctx, authorID, log.ID, &caption, false)
	if err != nil || !created {
		t.Fatalf("Create: created %v, %v", created, err)
	}
	summaries, err := logs.List(ctx, authorID)
	if err != nil || len(summaries) != 1 {
		t.Fatalf("List: %v, %v", summaries, err)
	}
	want := summaries[0]
	got := post.Summary
	if got.WorkoutName != want.WorkoutName || got.DurationSeconds != 2400 || got.SetCount != want.SetCount ||
		got.VolumeLb != want.TotalVolumeLb || got.VolumeKg != want.TotalVolumeKg {
		t.Errorf("summary %+v, want the log's %+v", got, want)
	}
	if !slices.Equal(got.MuscleGroups, []string{"Core", "Legs"}) {
		t.Errorf("muscle groups %v, want the primary groups [Core Legs]", got.MuscleGroups)
	}
	if !slices.Equal(got.MuscleRegions, []string{"quadriceps"}) {
		t.Errorf("muscle regions %v, want the primary muscles' [quadriceps]", got.MuscleRegions)
	}
	if len(got.Records) != 0 {
		t.Errorf("records on a first session: %v, want none", got.Records)
	}

	// Another user cannot post the log, and posting it again is not a new post.
	_, otherID := identityUser(t)
	if _, _, err := store.Create(ctx, otherID, log.ID, nil, false); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Create by another user: %v, want pgx.ErrNoRows", err)
	}
	again, created, err := store.Create(ctx, authorID, log.ID, nil, false)
	if err != nil || created || again.ID != post.ID {
		t.Errorf("Create again: %s created %v, %v; want %s", again.ID, created, err, post.ID)
	}
	if _, err := store.Get(ctx, otherID, post.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Get by a non-follower: %v, want pgx.ErrNoRows", err)
	}
	if page, err := store.ByUser(ctx, otherID, authorID, "", 20); err != nil || len(page.Posts) != 0 {
		t.Errorf("ByUser by a non-follower: %d posts, %v; want none", len(page.Posts), err)
	}
	if err := store.Delete(ctx, otherID, post.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Delete by another user: %v, want pgx.ErrNoRows", err)
	}
	if err := store.Delete(ctx, authorID, post.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if page, err := store.Feed(ctx, authorID, "", 20); err != nil || len(page.Posts) != 0 {
		t.Errorf("Feed after Delete: %d posts, %v; want none", len(page.Posts), err)
	}
	if _, err := store.Feed(ctx, authorID, "not-a-cursor", 20); !errors.Is(err, db.ErrInvalidPostCursor) {
		t.Errorf("Feed with a bad cursor: %v, want ErrInvalidPostCursor", err)
	}
}
