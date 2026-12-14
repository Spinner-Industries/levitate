package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

// ADR 031 Task 15: AI adaptive workouts, engine versions, history and revert.

func aiPlanWeeks() []db.FitnessPlanWeek {
	upper := []db.GeneratedExercise{
		{Name: "Bench Press", Sets: 3, RepsLo: 6, RepsHi: 8, TargetRirLo: intPtr(1), TargetRirHi: intPtr(3), RestSec: intPtr(150)},
		{Name: "Seated Row", Sets: 3, RepsLo: 10, RepsHi: 12, TargetRirLo: intPtr(1), TargetRirHi: intPtr(2)},
		{Name: "  "},
	}
	week := func(n int) db.FitnessPlanWeek {
		return db.FitnessPlanWeek{WeekNumber: n, Focus: "Base", Rationale: "R", Sessions: []db.PlanSession{
			{SuggestedDayOfWeek: "Monday", Title: "Upper A", Description: "Push and pull.", DurationMinutes: 60, Exercises: upper},
			{SuggestedDayOfWeek: "Wednesday", Title: "Easy Run", Description: "Zone 2.", DurationMinutes: 30},
		}}
	}
	return []db.FitnessPlanWeek{week(1), week(2)}
}

// aiWorkout saves a plan for a fresh user and returns the plan's AI workout.
func aiWorkout(t *testing.T) (*db.WorkoutStore, context.Context, string, db.WorkoutDetail) {
	t.Helper()
	store, ctx, userID := adaptiveTestUser(t)
	pool := testutil.Connect(t)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM fitness_plans WHERE user_id=$1`, userID) })
	plan, err := db.NewFitnessPlanStore(pool).SavePlan(ctx, userID, "Plan", "", nil, aiPlanWeeks())
	if err != nil {
		t.Fatalf("SavePlan: %v", err)
	}
	workoutID := plan.Weeks[0].Sessions[0].WorkoutID
	if workoutID == "" {
		t.Fatal("Upper A session has no workout")
	}
	d, err := store.GetWithExercises(ctx, workoutID, userID)
	if err != nil {
		t.Fatal(err)
	}
	return store, ctx, userID, d
}

func TestFitnessPlan_CreatesAIAdaptiveWorkouts(t *testing.T) {
	store, ctx, userID, d := aiWorkout(t)
	pool := testutil.Connect(t)

	if d.Origin != "ai" || !d.AdaptiveEnabled || d.Name != "Upper A" {
		t.Errorf("workout = %q origin=%q adaptive=%v, want Upper A, ai, adaptive", d.Name, d.Origin, d.AdaptiveEnabled)
	}
	if d.VersionAuthor != "engine" || d.VersionReason == nil || *d.VersionReason == "" {
		t.Errorf("first version author=%q reason=%v, want engine with a reason", d.VersionAuthor, d.VersionReason)
	}
	if len(d.Exercises) != 2 {
		t.Fatalf("exercises = %d, want 2 (blank name skipped)", len(d.Exercises))
	}
	bench := d.Exercises[0]
	if bench.ExerciseName != "Bench Press" || len(bench.Sets) != 3 {
		t.Fatalf("first exercise = %q with %d sets, want Bench Press with 3", bench.ExerciseName, len(bench.Sets))
	}
	set := bench.Sets[0]
	if *set.RepsLo != 6 || *set.RepsHi != 8 || *set.TargetRirLo != 1 || *set.TargetRirHi != 3 {
		t.Errorf("set = %d–%d reps RIR %d–%d, want 6–8 reps RIR 1–3", *set.RepsLo, *set.RepsHi, *set.TargetRirLo, *set.TargetRirHi)
	}

	plan, err := db.NewFitnessPlanStore(pool).GetCurrent(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.Weeks[1].Sessions[0].WorkoutID; got != d.ID {
		t.Errorf("week 2 Upper A workout = %q, want the shared workout %q", got, d.ID)
	}
	if got := plan.Weeks[0].Sessions[1].WorkoutID; got != "" {
		t.Errorf("Easy Run has workout %q, want none", got)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM workouts WHERE created_by=$1 AND origin='ai'`, userID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("AI workouts = %d, want 1", count)
	}

	adjusted, err := store.ApplyAdaptiveAdjustment(ctx, d.ID, userID, db.AdaptiveAdjustment{
		Reason:       "Last set had 4 reps in reserve.",
		ExerciseSets: map[string][]db.WorkoutExerciseSetInput{bench.ID: {{SetIndex: 0, RepsLo: intPtr(6), RepsHi: intPtr(8)}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	plan, err = db.NewFitnessPlanStore(pool).GetCurrent(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.Weeks[0].Sessions[0].WorkoutID; got != adjusted.ID {
		t.Errorf("plan session workout = %q after adjustment, want latest version %q", got, adjusted.ID)
	}
}

func TestApplyAdaptiveAdjustment_WritesNewVersion(t *testing.T) {
	store, ctx, userID, d := aiWorkout(t)
	bench := d.Exercises[0]
	weight := 140.0

	w, err := store.ApplyAdaptiveAdjustment(ctx, d.ID, userID, db.AdaptiveAdjustment{
		Reason: "Last set had 4 reps in reserve.",
		ExerciseSets: map[string][]db.WorkoutExerciseSetInput{bench.ID: {
			{SetIndex: 0, RepsLo: intPtr(6), RepsHi: intPtr(8), TargetWeight: &weight},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if w.ID == d.ID || w.RootID != d.RootID || w.Version != d.Version+1 {
		t.Fatalf("new version = %s v%d root %s, want a new row v%d on root %s", w.ID, w.Version, w.RootID, d.Version+1, d.RootID)
	}
	if w.VersionAuthor != "engine" || w.VersionReason == nil || *w.VersionReason != "Last set had 4 reps in reserve." {
		t.Errorf("author=%q reason=%v, want engine with the stated reason", w.VersionAuthor, w.VersionReason)
	}
	if w.Origin != "ai" || !w.AdaptiveEnabled {
		t.Errorf("new version origin=%q adaptive=%v, want lineage kept", w.Origin, w.AdaptiveEnabled)
	}

	next, err := store.GetWithExercises(ctx, w.ID, userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Exercises) != 2 || len(next.Exercises[0].Sets) != 1 || *next.Exercises[0].Sets[0].TargetWeight != 140 {
		t.Errorf("adjusted version exercises = %+v, want bench replaced with one 140 lb set", next.Exercises)
	}
	if len(next.Exercises[1].Sets) != 3 {
		t.Errorf("untouched exercise has %d sets, want 3 copied", len(next.Exercises[1].Sets))
	}
	prev, err := store.GetWithExercises(ctx, d.ID, userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(prev.Exercises[0].Sets) != 3 || prev.Exercises[0].Sets[0].TargetWeight != nil {
		t.Error("previous version was mutated")
	}
}

func TestApplyAdaptiveAdjustment_Rejections(t *testing.T) {
	store, ctx, userID, d := aiWorkout(t)
	benchID := d.Exercises[0].ID
	sets := map[string][]db.WorkoutExerciseSetInput{benchID: {{SetIndex: 0, RepsLo: intPtr(5)}}}

	cases := []struct {
		name string
		adj  db.AdaptiveAdjustment
		want error
	}{
		{"no reason", db.AdaptiveAdjustment{Reason: "  ", ExerciseSets: sets}, db.ErrAdjustmentReasonRequired},
		{"no changes", db.AdaptiveAdjustment{Reason: "r"}, db.ErrEmptyAdjustment},
		{"unknown exercise", db.AdaptiveAdjustment{Reason: "r", ExerciseSets: map[string][]db.WorkoutExerciseSetInput{"00000000-0000-0000-0000-000000000000": nil}}, db.ErrUnknownWorkoutExercise},
	}
	for _, tc := range cases {
		if _, err := store.ApplyAdaptiveAdjustment(ctx, d.ID, userID, tc.adj); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}

	if _, err := store.ApplyAdaptiveAdjustment(ctx, d.ID, userID, db.AdaptiveAdjustment{Reason: "r", ExerciseSets: sets}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ApplyAdaptiveAdjustment(ctx, d.ID, userID, db.AdaptiveAdjustment{Reason: "r", ExerciseSets: sets}); !errors.Is(err, db.ErrStaleWorkoutVersion) {
		t.Errorf("adjusting an old version: got %v, want ErrStaleWorkoutVersion", err)
	}

	latest, err := store.ListVersions(ctx, d.ID, userID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.SetAdaptive(ctx, latest[0].ID, userID, false, false); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ApplyAdaptiveAdjustment(ctx, latest[0].ID, userID, db.AdaptiveAdjustment{Reason: "r", ExerciseSets: sets}); !errors.Is(err, db.ErrAdaptiveWriteNotAllowed) {
		t.Errorf("opted-out workout: got %v, want ErrAdaptiveWriteNotAllowed", err)
	}
}

func TestListVersionsAndRevert(t *testing.T) {
	store, ctx, userID, d := aiWorkout(t)
	bench := d.Exercises[0]
	weight := 140.0
	adjusted, err := store.ApplyAdaptiveAdjustment(ctx, d.ID, userID, db.AdaptiveAdjustment{
		Reason: "Last set had 4 reps in reserve.",
		ExerciseSets: map[string][]db.WorkoutExerciseSetInput{bench.ID: {
			{SetIndex: 0, RepsLo: intPtr(6), RepsHi: intPtr(8), TargetRirLo: intPtr(1), TargetRirHi: intPtr(3), TargetWeight: &weight},
			{SetIndex: 1, RepsLo: intPtr(6), RepsHi: intPtr(8), TargetRirLo: intPtr(1), TargetRirHi: intPtr(3), TargetWeight: &weight},
			{SetIndex: 2, RepsLo: intPtr(6), RepsHi: intPtr(8), TargetRirLo: intPtr(1), TargetRirHi: intPtr(3), TargetWeight: &weight},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	versions, err := store.ListVersions(ctx, d.ID, userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 2 || versions[0].ID != adjusted.ID || !versions[0].IsCurrent || versions[1].IsCurrent {
		t.Fatalf("versions = %+v, want [adjusted (current), original]", versions)
	}
	if versions[0].Author != "engine" || versions[0].Reason == nil || *versions[0].Reason != "Last set had 4 reps in reserve." {
		t.Errorf("latest author=%q reason=%v, want the engine's reason", versions[0].Author, versions[0].Reason)
	}
	if len(versions[1].Changes) != 0 {
		t.Errorf("first version changes = %+v, want none", versions[1].Changes)
	}
	changes := versions[0].Changes
	if len(changes) != 1 || changes[0].ExerciseName != "Bench Press" || changes[0].Kind != "changed" {
		t.Fatalf("changes = %+v, want one change to Bench Press", changes)
	}
	if *changes[0].Before != "3 × 6–8 reps, 1–3 RIR" || *changes[0].After != "3 × 6–8 reps @ 140 lb, 1–3 RIR" {
		t.Errorf("change = %q → %q", *changes[0].Before, *changes[0].After)
	}

	reverted, err := store.Revert(ctx, adjusted.ID, userID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if reverted.Version != 3 || reverted.VersionAuthor != "user" || reverted.VersionReason == nil || *reverted.VersionReason != "Reverted to version 1." {
		t.Errorf("revert = v%d author=%q reason=%v, want v3 user 'Reverted to version 1.'", reverted.Version, reverted.VersionAuthor, reverted.VersionReason)
	}
	if !reverted.AdaptiveEnabled || reverted.Origin != "ai" {
		t.Error("revert dropped the lineage's origin or opt-in")
	}
	got, err := store.GetWithExercises(ctx, reverted.ID, userID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Exercises[0].Sets[0].TargetWeight != nil {
		t.Error("reverted version still carries the engine's load")
	}

	if _, err := store.Revert(ctx, reverted.ID, userID, 3); !errors.Is(err, db.ErrAlreadyLatestVersion) {
		t.Errorf("revert to current: got %v, want ErrAlreadyLatestVersion", err)
	}
	if _, err := store.Revert(ctx, reverted.ID, userID, 9); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("revert to missing version: got %v, want ErrNoRows", err)
	}
	pool := testutil.Connect(t)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID) })
	if _, err := store.Revert(ctx, reverted.ID, otherID, 1); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("another user's revert: got %v, want ErrNoRows", err)
	}
	if _, err := store.ListVersions(ctx, reverted.ID, otherID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("another user's history: got %v, want ErrNoRows", err)
	}
}

// A movement or family slot's loads live per equipment type, so a load step
// there must still show up in the history, and so must the revert that undoes it.
func TestListVersions_SlotLoadChange(t *testing.T) {
	store, ctx, userID, d := aiWorkout(t)
	bench := d.Exercises[0]
	slotSets := func(dumbbell float64) []db.WorkoutExerciseSetInput {
		sets := make([]db.WorkoutExerciseSetInput, 3)
		for i := range sets {
			sets[i] = db.WorkoutExerciseSetInput{SetIndex: i, RepsLo: intPtr(8), RepsHi: intPtr(10), TargetRirLo: intPtr(1), TargetRirHi: intPtr(2),
				Loads: []db.WorkoutExerciseSetLoad{{EquipmentType: "dumbbell", TargetWeight: dumbbell, TargetWeightUnit: "lb"}}}
		}
		return sets
	}
	v2, idMap, err := store.ApplyAdaptiveAdjustmentMapped(ctx, d.ID, userID, db.AdaptiveAdjustment{
		Reason: "Set up the slot.", ExerciseSets: map[string][]db.WorkoutExerciseSetInput{bench.ID: slotSets(30)},
	})
	if err != nil {
		t.Fatal(err)
	}
	v3, err := store.ApplyAdaptiveAdjustment(ctx, v2.ID, userID, db.AdaptiveAdjustment{
		Reason: "Raised Bench Press (dumbbell) from 30 to 35 lb.", ExerciseSets: map[string][]db.WorkoutExerciseSetInput{idMap[bench.ID]: slotSets(35)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Revert(ctx, v3.ID, userID, 2); err != nil {
		t.Fatal(err)
	}

	versions, err := store.ListVersions(ctx, d.ID, userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 4 {
		t.Fatalf("versions = %+v, want 4", versions)
	}
	at30, at35 := "3 × 8–10 reps @ dumbbell 30 lb, 1–2 RIR", "3 × 8–10 reps @ dumbbell 35 lb, 1–2 RIR"
	for _, tc := range []struct {
		version       int
		before, after string
	}{{3, at30, at35}, {4, at35, at30}} {
		changes := versions[len(versions)-tc.version].Changes
		if len(changes) != 1 || changes[0].ExerciseName != "Bench Press" || changes[0].Kind != "changed" {
			t.Fatalf("v%d changes = %+v, want one change to Bench Press", tc.version, changes)
		}
		if *changes[0].Before != tc.before || *changes[0].After != tc.after {
			t.Errorf("v%d change = %q → %q, want %q → %q", tc.version, *changes[0].Before, *changes[0].After, tc.before, tc.after)
		}
	}
}

func TestWorkoutStore_UpdateRefusesASupersededVersion(t *testing.T) {
	store, ctx, userID, d := aiWorkout(t)
	adjusted, err := store.ApplyAdaptiveAdjustment(ctx, d.ID, userID, db.AdaptiveAdjustment{
		Reason:       "Last set had 4 reps in reserve.",
		ExerciseSets: map[string][]db.WorkoutExerciseSetInput{d.Exercises[0].ID: {{SetIndex: 0, RepsLo: intPtr(6), RepsHi: intPtr(8)}}},
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.Update(ctx, d.ID, userID, "Upper A", "youLead", "full", 60, 0, nil, nil); !errors.Is(err, db.ErrStaleWorkoutVersion) {
		t.Fatalf("editing the version the engine superseded: got %v, want ErrStaleWorkoutVersion", err)
	}
	edited, err := store.Update(ctx, adjusted.ID, userID, "Upper A", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if edited.Version != adjusted.Version+1 {
		t.Errorf("edit of the latest version = v%d, want v%d", edited.Version, adjusted.Version+1)
	}
	versions, err := store.ListVersions(ctx, d.ID, userID)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int]bool{}
	for _, v := range versions {
		if seen[v.Version] {
			t.Errorf("version %d written twice", v.Version)
		}
		seen[v.Version] = true
	}
}

// A set edit aimed at a version the engine has superseded is refused rather
// than landing on a version nobody will open again.
func TestWorkoutStore_SetExerciseSetsRefusesASupersededVersion(t *testing.T) {
	store, ctx, userID, d := aiWorkout(t)
	adjusted, idMap, err := store.ApplyAdaptiveAdjustmentMapped(ctx, d.ID, userID, db.AdaptiveAdjustment{
		Reason:       "Last set had 4 reps in reserve.",
		ExerciseSets: map[string][]db.WorkoutExerciseSetInput{d.Exercises[0].ID: {{SetIndex: 0, SetType: "working", RepsLo: intPtr(6), RepsHi: intPtr(8)}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	edit := []db.WorkoutExerciseSetInput{{SetIndex: 0, SetType: "working", RepsLo: intPtr(10), RepsHi: intPtr(12)}}

	if _, err := store.SetExerciseSets(ctx, d.Exercises[0].ID, d.ID, userID, edit); !errors.Is(err, db.ErrStaleWorkoutVersion) {
		t.Fatalf("editing sets on the superseded version: got %v, want ErrStaleWorkoutVersion", err)
	}
	old, err := store.GetWithExercises(ctx, d.ID, userID)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := len(old.Exercises[0].Sets), len(d.Exercises[0].Sets); got != want {
		t.Errorf("superseded version has %d sets after the refused edit, want its original %d", got, want)
	}
	if _, err := store.SetExerciseSets(ctx, idMap[d.Exercises[0].ID], adjusted.ID, userID, edit); err != nil {
		t.Errorf("editing sets on the latest version: %v", err)
	}
}

// Exercise, section and superset edits aimed at a superseded version are
// refused too: the engine writes versions the client is not told about, so an
// edit landing on the old one would succeed and never be seen again.
func TestWorkoutStore_ExerciseEditsRefuseASupersededVersion(t *testing.T) {
	store, ctx, userID, d := aiWorkout(t)
	adjusted, idMap, err := store.ApplyAdaptiveAdjustmentMapped(ctx, d.ID, userID, db.AdaptiveAdjustment{
		Reason:       "Last set had 4 reps in reserve.",
		ExerciseSets: map[string][]db.WorkoutExerciseSetInput{d.Exercises[0].ID: {{SetIndex: 0, SetType: "working", RepsLo: intPtr(6), RepsHi: intPtr(8)}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	add := func(workoutID string) error {
		_, err := store.AddExercise(ctx, workoutID, userID, nil, "Curl", "Curl", "set", "main",
			nil, nil, nil, nil, "unilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil)
		return err
	}

	if err := add(d.ID); !errors.Is(err, db.ErrStaleWorkoutVersion) {
		t.Errorf("AddExercise on the superseded version: got %v, want ErrStaleWorkoutVersion", err)
	}
	if err := store.DeleteExercise(ctx, d.Exercises[0].ID, d.ID, userID); !errors.Is(err, db.ErrStaleWorkoutVersion) {
		t.Errorf("DeleteExercise on the superseded version: got %v, want ErrStaleWorkoutVersion", err)
	}
	if _, err := store.ReorderExercises(ctx, d.ID, userID, []string{d.Exercises[1].ID, d.Exercises[0].ID}); !errors.Is(err, db.ErrStaleWorkoutVersion) {
		t.Errorf("ReorderExercises on the superseded version: got %v, want ErrStaleWorkoutVersion", err)
	}
	if _, err := store.SetExerciseAlternatives(ctx, d.Exercises[0].ID, d.ID, userID, nil); !errors.Is(err, db.ErrStaleWorkoutVersion) {
		t.Errorf("SetExerciseAlternatives on the superseded version: got %v, want ErrStaleWorkoutVersion", err)
	}
	if _, err := store.CreateSection(ctx, d.ID, userID, "Finisher"); !errors.Is(err, db.ErrStaleWorkoutVersion) {
		t.Errorf("CreateSection on the superseded version: got %v, want ErrStaleWorkoutVersion", err)
	}
	old, err := store.GetWithExercises(ctx, d.ID, userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(old.Exercises) != len(d.Exercises) {
		t.Errorf("superseded version has %d exercises after the refused edits, want its original %d", len(old.Exercises), len(d.Exercises))
	}

	if err := add(adjusted.ID); err != nil {
		t.Errorf("AddExercise on the latest version: %v", err)
	}
	if err := store.DeleteExercise(ctx, idMap[d.Exercises[0].ID], adjusted.ID, userID); err != nil {
		t.Errorf("DeleteExercise on the latest version: %v", err)
	}
}

// A deload cut and the deload_workouts row that restores it commit together,
// recording the version before the cut.
func TestApplyAdaptiveAdjustment_RecordsDeloadCutWithTheVersion(t *testing.T) {
	store, ctx, userID, d := aiWorkout(t)
	pool := testutil.Connect(t)
	deloads := db.NewDeloadStore(pool)
	now := time.Now()
	deload, err := deloads.Offer(ctx, userID, "load_spike", "r", 40, now, now.Add(7*24*time.Hour), 0)
	if err != nil {
		t.Fatalf("Offer: %v", err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM deloads WHERE id=$1`, deload.ID) })

	cut := map[string][]db.WorkoutExerciseSetInput{d.Exercises[0].ID: {{SetIndex: 0, SetType: "working", RepsLo: intPtr(6), RepsHi: intPtr(8)}}}
	if _, err := store.ApplyAdaptiveAdjustment(ctx, d.ID, userID, db.AdaptiveAdjustment{
		Reason: "Deload cut.", ExerciseSets: cut, DeloadID: &deload.ID,
	}); err != nil {
		t.Fatal(err)
	}
	var recorded string
	if err := pool.QueryRow(ctx, `SELECT workout_id FROM deload_workouts WHERE deload_id=$1`, deload.ID).Scan(&recorded); err != nil {
		t.Fatalf("deload_workouts row for the cut: %v", err)
	}
	if recorded != d.ID {
		t.Errorf("deload recorded workout %s, want the version before the cut %s", recorded, d.ID)
	}

	// A cut that fails writes neither the version nor the row.
	missing := "00000000-0000-0000-0000-000000000000"
	latest, err := store.LatestVersionID(ctx, d.ID, userID)
	if err != nil {
		t.Fatal(err)
	}
	latestDetail, err := store.GetWithExercises(ctx, latest, userID)
	if err != nil {
		t.Fatal(err)
	}
	cut = map[string][]db.WorkoutExerciseSetInput{latestDetail.Exercises[0].ID: cut[d.Exercises[0].ID]}
	if _, err := store.ApplyAdaptiveAdjustment(ctx, latest, userID, db.AdaptiveAdjustment{
		Reason: "Deload cut.", ExerciseSets: cut, DeloadID: &missing,
	}); err == nil {
		t.Fatal("cut recorded against a missing deload succeeded")
	}
	if got, err := store.LatestVersionID(ctx, d.ID, userID); err != nil || got != latest {
		t.Errorf("latest version after the failed cut = %s (%v), want unchanged %s", got, err, latest)
	}
}

func TestApplyAdaptiveAdjustmentMapped_FollowsEachExercise(t *testing.T) {
	store, ctx, userID, d := aiWorkout(t)
	w, idMap, err := store.ApplyAdaptiveAdjustmentMapped(ctx, d.ID, userID, db.AdaptiveAdjustment{
		Reason:       "r",
		ExerciseSets: map[string][]db.WorkoutExerciseSetInput{d.Exercises[0].ID: {{SetIndex: 0, RepsLo: intPtr(6), RepsHi: intPtr(8)}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	next, err := store.GetWithExercises(ctx, w.ID, userID)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, ex := range next.Exercises {
		names[ex.ID] = ex.ExerciseName
	}
	for _, ex := range d.Exercises {
		if got := names[idMap[ex.ID]]; got != ex.ExerciseName {
			t.Errorf("%s maps to %q in the new version", ex.ExerciseName, got)
		}
	}
}

// GetCurrent re-points each session at its workout's latest version, and
// drops the link once the user deletes the workout.
func TestFitnessPlanStore_SessionsFollowTheLatestVersion(t *testing.T) {
	store, ctx, userID, d := aiWorkout(t)
	plans := db.NewFitnessPlanStore(testutil.Connect(t))
	adjusted, err := store.ApplyAdaptiveAdjustment(ctx, d.ID, userID, db.AdaptiveAdjustment{
		Reason:       "r",
		ExerciseSets: map[string][]db.WorkoutExerciseSetInput{d.Exercises[0].ID: {{SetIndex: 0, RepsLo: intPtr(6), RepsHi: intPtr(8)}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := plans.GetCurrent(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	for _, week := range plan.Weeks {
		if s := week.Sessions[0]; s.WorkoutID != adjusted.ID || s.WorkoutRootID != d.RootID {
			t.Errorf("week %d session = %s (root %s), want latest %s on root %s", week.WeekNumber, s.WorkoutID, s.WorkoutRootID, adjusted.ID, d.RootID)
		}
	}

	if err := store.Delete(ctx, adjusted.ID, userID); err != nil {
		t.Fatal(err)
	}
	plan, err = plans.GetCurrent(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	for _, week := range plan.Weeks {
		if s := week.Sessions[0]; s.WorkoutID != "" || s.WorkoutRootID != "" {
			t.Errorf("week %d session after delete = %q (root %q), want no workout", week.WeekNumber, s.WorkoutID, s.WorkoutRootID)
		}
	}
}

// Queue, recurring and scheduled rows keep the version they were created with,
// but read as the latest version of the user's own workout, so a user training
// from the weekly queue opens the engine's current prescription.
func TestQueuedAndScheduledWorkoutsFollowTheLatestVersion(t *testing.T) {
	store, ctx, userID, d := aiWorkout(t)
	pool := testutil.Connect(t)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM weekly_queue_items WHERE user_id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM weekly_queue_seeded WHERE user_id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM recurring_workouts WHERE user_id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM scheduled_workouts WHERE user_id=$1`, userID)
	})
	recurring := db.NewRecurringWorkoutStore(pool)
	queue := db.NewWeeklyQueueStore(pool)
	scheduled := db.NewScheduledWorkoutStore(pool)
	if _, err := recurring.Create(ctx, userID, &d.ID, 1, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := scheduled.Create(ctx, userID, &d.ID, time.Now().Format("2006-01-02"), nil); err != nil {
		t.Fatal(err)
	}
	weekStart := time.Now().UTC().Truncate(24 * time.Hour)
	items, err := queue.ListForWeek(ctx, userID, weekStart)
	if err != nil || len(items) != 1 {
		t.Fatalf("queue = %+v (%v), want the recurring item", items, err)
	}

	adjusted, err := store.ApplyAdaptiveAdjustment(ctx, d.ID, userID, db.AdaptiveAdjustment{
		Reason:       "r",
		ExerciseSets: map[string][]db.WorkoutExerciseSetInput{d.Exercises[0].ID: {{SetIndex: 0, SetType: "working", RepsLo: intPtr(6), RepsHi: intPtr(8)}}},
	})
	if err != nil {
		t.Fatal(err)
	}

	items, err = queue.ListForWeek(ctx, userID, weekStart)
	if err != nil || len(items) != 1 || items[0].WorkoutID == nil || *items[0].WorkoutID != adjusted.ID {
		t.Errorf("queue item = %+v (%v), want latest %s", items, err, adjusted.ID)
	} else if id, err := queue.GetWorkoutID(ctx, items[0].ID, userID); err != nil || id == nil || *id != adjusted.ID {
		t.Errorf("queue GetWorkoutID = %v (%v), want latest %s", id, err, adjusted.ID)
	}
	if rws, err := recurring.List(ctx, userID); err != nil || len(rws) != 1 || rws[0].WorkoutID == nil || *rws[0].WorkoutID != adjusted.ID {
		t.Errorf("recurring = %+v (%v), want latest %s", rws, err, adjusted.ID)
	}
	if sws, err := scheduled.List(ctx, userID); err != nil || len(sws) != 1 || sws[0].WorkoutID == nil || *sws[0].WorkoutID != adjusted.ID {
		t.Errorf("scheduled = %+v (%v), want latest %s", sws, err, adjusted.ID)
	}
}
