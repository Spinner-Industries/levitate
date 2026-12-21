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

func newSectionTestWorkout(t *testing.T, name string) (*db.WorkoutStore, context.Context, string, string) {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})
	store := db.NewWorkoutStore(pool)
	workout, err := store.Create(ctx, userID, name, "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("create workout: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM workout_sections WHERE workout_id=$1`, workout.ID); err != nil {
		t.Fatalf("clear default sections: %v", err)
	}
	return store, ctx, userID, workout.ID
}

func TestWorkoutStore_CreateSeedsDefaultSections(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})
	store := db.NewWorkoutStore(pool)
	workout, err := store.Create(ctx, userID, "Seeded sections workout", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	rows, err := pool.Query(ctx, `SELECT name, sort_order FROM workout_sections WHERE workout_id=$1 ORDER BY sort_order, id`, workout.ID)
	if err != nil {
		t.Fatalf("query sections: %v", err)
	}
	defer rows.Close()
	want := []string{"Warmup", "Main", "Cooldown"}
	i := 0
	for rows.Next() {
		var name string
		var sortOrder int
		if err := rows.Scan(&name, &sortOrder); err != nil {
			t.Fatalf("scan section: %v", err)
		}
		if i >= len(want) || name != want[i] || sortOrder != i {
			t.Errorf("section[%d] = (%q, %d)", i, name, sortOrder)
		}
		i++
	}
	if i != len(want) {
		t.Errorf("got %d sections, want %d", i, len(want))
	}
	detail, err := store.GetWithExercises(ctx, workout.ID, userID)
	if err != nil {
		t.Fatalf("GetWithExercises: %v", err)
	}
	for _, section := range detail.Sections {
		if section.IsOptional {
			t.Errorf("section %q: default IsOptional got true, want false", section.Name)
		}
	}
}

func TestWorkoutStore_SectionNameConflict(t *testing.T) {
	store, ctx, userID, workoutID := newSectionTestWorkout(t, "Section name conflict workout")
	first, err := store.CreateSection(ctx, workoutID, userID, "Strength")
	if err != nil {
		t.Fatalf("CreateSection: %v", err)
	}
	if _, err := store.CreateSection(ctx, workoutID, userID, "STRENGTH"); !errors.Is(err, db.ErrSectionNameTaken) {
		t.Errorf("duplicate CreateSection = %v, want ErrSectionNameTaken", err)
	}
	second, err := store.CreateSection(ctx, workoutID, userID, "Power")
	if err != nil {
		t.Fatalf("CreateSection Power: %v", err)
	}
	if _, err := store.UpdateSection(ctx, second.ID, workoutID, userID, "strength"); !errors.Is(err, db.ErrSectionNameTaken) {
		t.Errorf("duplicate UpdateSection = %v, want ErrSectionNameTaken", err)
	}
	if first.Name != "Strength" {
		t.Errorf("first section name = %q, want Strength", first.Name)
	}
}

func TestWorkoutStore_PrependWarmupCreatesMissingSection(t *testing.T) {
	store, ctx, userID, workoutID := newSectionTestWorkout(t, "Missing warmup section workout")
	template, err := store.Create(ctx, userID, "Rotator Cuff Warm-Up", "professional", "appLeads", "full", 30, 0, nil, nil)
	if err != nil {
		t.Fatalf("create warmup template: %v", err)
	}
	pool := testutil.Connect(t)
	if _, err := pool.Exec(ctx, `
		UPDATE workouts
		SET version = (SELECT COALESCE(MAX(version), 0) + 1 FROM workouts WHERE name='Rotator Cuff Warm-Up')
		WHERE id=$1`, template.ID); err != nil {
		t.Fatalf("version warmup template: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO workout_exercises
			(workout_id, movement_name, exercise_name, exercise_type, section, section_id, sort_order)
		SELECT $1, 'External Rotation', 'Band External Rotation', 'set', 'warmup', id, 0
		FROM workout_sections
		WHERE workout_id=$1 AND name='Warmup'`, template.ID); err != nil {
		t.Fatalf("create warmup template exercise: %v", err)
	}
	if _, err := store.CreateSection(ctx, workoutID, userID, "Preparation"); err != nil {
		t.Fatalf("CreateSection Preparation: %v", err)
	}

	if _, err := store.PrependRotatorCuffWarmup(ctx, workoutID, userID); err != nil {
		t.Fatalf("PrependRotatorCuffWarmup: %v", err)
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM workout_sections WHERE workout_id=$1 AND name='Warmup'`, workoutID).Scan(&count); err != nil {
		t.Fatalf("query Warmup section: %v", err)
	}
	if count != 1 {
		t.Errorf("Warmup section count = %d, want 1", count)
	}
}

func TestWorkoutStore_DualWritesAssignmentsAndReturnsSections(t *testing.T) {
	store, ctx, userID, workoutID := newSectionTestWorkout(t, "Dual write workout")
	pool := testutil.Connect(t)
	main, err := store.CreateSection(ctx, workoutID, userID, "Main")
	if err != nil {
		t.Fatalf("CreateSection Main: %v", err)
	}
	strength, err := store.CreateSection(ctx, workoutID, userID, "Strength")
	if err != nil {
		t.Fatalf("CreateSection Strength: %v", err)
	}
	empty, err := store.CreateSection(ctx, workoutID, userID, "Empty")
	if err != nil {
		t.Fatalf("CreateSection Empty: %v", err)
	}

	exercise, err := store.AddExerciseWithSection(ctx, workoutID, userID, nil, "", "Legacy", "set", "MAIN", nil,
		nil, nil, nil, nil, "unilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("AddExercise legacy: %v", err)
	}
	if exercise.SectionID == nil || *exercise.SectionID != main.ID || exercise.Section != "main" {
		t.Errorf("legacy exercise assignment = (%v, %q), want (%s, main)", exercise.SectionID, exercise.Section, main.ID)
	}

	superset, err := store.CreateSupersetWithSection(ctx, workoutID, userID, "Strength pair", "", &strength.ID, 1, false, 0, 0)
	if err != nil {
		t.Fatalf("CreateSuperset section ID: %v", err)
	}
	if superset.SectionID == nil || *superset.SectionID != strength.ID || superset.Section != "strength" {
		t.Errorf("superset assignment = (%v, %q), want (%s, strength)", superset.SectionID, superset.Section, strength.ID)
	}

	foreignWorkout, err := store.Create(ctx, userID, "Foreign assignment workout", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("create foreign workout: %v", err)
	}
	var foreignSectionID string
	if err := pool.QueryRow(ctx, `SELECT id FROM workout_sections WHERE workout_id=$1 AND name='Main'`, foreignWorkout.ID).Scan(&foreignSectionID); err != nil {
		t.Fatalf("query foreign section: %v", err)
	}
	if _, err := store.UpdateExerciseWithSection(ctx, exercise.ID, workoutID, userID, nil, "", "Legacy", "set", "", &foreignSectionID,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, false, nil, nil); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("UpdateExercise foreign section = %v, want pgx.ErrNoRows", err)
	}

	detail, err := store.GetWithExercises(ctx, workoutID, userID)
	if err != nil {
		t.Fatalf("GetWithExercises: %v", err)
	}
	if len(detail.Sections) != 3 || detail.Sections[0].ID != main.ID || detail.Sections[1].ID != strength.ID || detail.Sections[2].ID != empty.ID {
		t.Errorf("detail sections = %#v, want Main/Strength/Empty in order", detail.Sections)
	}
}

func TestWorkoutStore_AssignmentWaitsForSectionRename(t *testing.T) {
	store, ctx, userID, workoutID := newSectionTestWorkout(t, "Concurrent section rename workout")
	pool := testutil.Connect(t)
	section, err := store.CreateSection(ctx, workoutID, userID, "Strength")
	if err != nil {
		t.Fatalf("CreateSection: %v", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin rename: %v", err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT id FROM workouts WHERE id=$1 FOR UPDATE`, workoutID); err != nil {
		t.Fatalf("lock workout: %v", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE workout_sections SET name='Power' WHERE id=$1`, section.ID); err != nil {
		t.Fatalf("pause rename after section update: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := store.AddExerciseWithSection(ctx, workoutID, userID, nil, "", "Concurrent", "set", "", &section.ID,
			nil, nil, nil, nil, "unilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("assignment completed before rename committed: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit rename: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("assignment after rename: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("assignment remained blocked after rename committed")
	}
	var legacyName string
	if err := pool.QueryRow(ctx, `SELECT section FROM workout_exercises WHERE workout_id=$1 AND exercise_name='Concurrent'`, workoutID).Scan(&legacyName); err != nil {
		t.Fatalf("query assignment: %v", err)
	}
	if legacyName != "power" {
		t.Errorf("legacy section = %q, want power", legacyName)
	}
}

func TestWorkoutStore_CreateAndRenameSection(t *testing.T) {
	store, ctx, userID, workoutID := newSectionTestWorkout(t, "Section rename workout")

	main, err := store.CreateSection(ctx, workoutID, userID, "Main")
	if err != nil {
		t.Fatalf("CreateSection Main: %v", err)
	}
	custom, err := store.CreateSection(ctx, workoutID, userID, "Strength")
	if err != nil {
		t.Fatalf("CreateSection Strength: %v", err)
	}
	if custom.SortOrder != main.SortOrder+1 {
		t.Errorf("custom sort order = %d, want %d", custom.SortOrder, main.SortOrder+1)
	}

	pool := testutil.Connect(t)
	var exerciseID, supersetID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO workout_exercises (workout_id, exercise_name, section, section_id)
		VALUES ($1, 'Strength exercise', 'main', $2) RETURNING id`, workoutID, main.ID).Scan(&exerciseID); err != nil {
		t.Fatalf("insert exercise: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO workout_supersets (workout_id, name, section, section_id)
		VALUES ($1, 'Strength superset', 'main', $2) RETURNING id`, workoutID, main.ID).Scan(&supersetID); err != nil {
		t.Fatalf("insert superset: %v", err)
	}

	renamed, err := store.UpdateSection(ctx, main.ID, workoutID, userID, "Strength Training")
	if err != nil {
		t.Fatalf("UpdateSection to custom name: %v", err)
	}
	if renamed.Name != "Strength Training" {
		t.Errorf("renamed section = %q, want Strength Training", renamed.Name)
	}
	assertLegacySection := func(table, id, want string) {
		t.Helper()
		var got string
		if err := pool.QueryRow(ctx, "SELECT section FROM "+table+" WHERE id=$1", id).Scan(&got); err != nil {
			t.Fatalf("query %s legacy section: %v", table, err)
		}
		if got != want {
			t.Errorf("%s legacy section = %q, want %q", table, got, want)
		}
	}
	assertLegacySection("workout_exercises", exerciseID, "strength training")
	assertLegacySection("workout_supersets", supersetID, "strength training")

	if _, err := store.UpdateSection(ctx, main.ID, workoutID, userID, "Main"); err != nil {
		t.Fatalf("UpdateSection from custom name: %v", err)
	}
	assertLegacySection("workout_exercises", exerciseID, "main")
	assertLegacySection("workout_supersets", supersetID, "main")

	otherUserID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherUserID) })
	if _, err := store.CreateSection(ctx, workoutID, otherUserID, "Hijack"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("CreateSection as non-owner = %v, want pgx.ErrNoRows", err)
	}
}

func TestWorkoutStore_DeleteSection(t *testing.T) {
	store, ctx, userID, workoutID := newSectionTestWorkout(t, "Section delete workout")
	pool := testutil.Connect(t)

	empty, err := store.CreateSection(ctx, workoutID, userID, "Empty")
	if err != nil {
		t.Fatalf("CreateSection empty: %v", err)
	}
	if err := store.DeleteSection(ctx, empty.ID, workoutID, userID, false); err != nil {
		t.Fatalf("DeleteSection empty: %v", err)
	}
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM workout_sections WHERE id=$1)`, empty.ID).Scan(&exists); err != nil {
		t.Fatalf("query deleted section: %v", err)
	}
	if exists {
		t.Error("empty section still exists after delete")
	}

	for _, child := range []string{"exercise", "superset"} {
		section, err := store.CreateSection(ctx, workoutID, userID, "Used by "+child)
		if err != nil {
			t.Fatalf("CreateSection %s: %v", child, err)
		}
		if child == "exercise" {
			_, err = pool.Exec(ctx, `INSERT INTO workout_exercises (workout_id, exercise_name, section, section_id) VALUES ($1, 'Used', 'used by exercise', $2)`, workoutID, section.ID)
		} else {
			_, err = pool.Exec(ctx, `INSERT INTO workout_supersets (workout_id, name, section, section_id) VALUES ($1, 'Used', 'used by superset', $2)`, workoutID, section.ID)
		}
		if err != nil {
			t.Fatalf("insert %s: %v", child, err)
		}
		if err := store.DeleteSection(ctx, section.ID, workoutID, userID, false); !errors.Is(err, db.ErrSectionNotEmpty) {
			t.Errorf("DeleteSection used by %s = %v, want ErrSectionNotEmpty", child, err)
		}
	}
}

// With its contents, a section goes along with its exercises, its groups and
// those groups' members; the rest of the workout stays.
func TestWorkoutStore_DeleteSectionWithContents(t *testing.T) {
	store, ctx, userID, workoutID := newSectionTestWorkout(t, "Section delete contents workout")
	pool := testutil.Connect(t)

	doomed, err := store.CreateSection(ctx, workoutID, userID, "Doomed")
	if err != nil {
		t.Fatalf("CreateSection doomed: %v", err)
	}
	kept, err := store.CreateSection(ctx, workoutID, userID, "Kept")
	if err != nil {
		t.Fatalf("CreateSection kept: %v", err)
	}
	var groupID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO workout_supersets (workout_id, name, section, section_id)
		VALUES ($1, 'Group', 'doomed', $2) RETURNING id`, workoutID, doomed.ID).Scan(&groupID); err != nil {
		t.Fatalf("insert group: %v", err)
	}
	for _, row := range []struct {
		name, section, sectionID string
		groupID                  *string
	}{
		{"Loose", "doomed", doomed.ID, nil},
		{"Member", "doomed", doomed.ID, &groupID},
		{"Survivor", "kept", kept.ID, nil},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO workout_exercises (workout_id, exercise_name, section, section_id, superset_id)
			VALUES ($1, $2, $3, $4, $5)`, workoutID, row.name, row.section, row.sectionID, row.groupID); err != nil {
			t.Fatalf("insert exercise %s: %v", row.name, err)
		}
	}

	if err := store.DeleteSection(ctx, doomed.ID, workoutID, userID, true); err != nil {
		t.Fatalf("DeleteSection with contents: %v", err)
	}

	var sections, groups int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM workout_sections WHERE workout_id=$1`, workoutID).Scan(&sections); err != nil {
		t.Fatalf("count sections: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM workout_supersets WHERE workout_id=$1`, workoutID).Scan(&groups); err != nil {
		t.Fatalf("count groups: %v", err)
	}
	if sections != 1 || groups != 0 {
		t.Errorf("after delete: %d sections, %d groups; want 1, 0", sections, groups)
	}
	rows, err := pool.Query(ctx, `SELECT exercise_name FROM workout_exercises WHERE workout_id=$1`, workoutID)
	if err != nil {
		t.Fatalf("query exercises: %v", err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan exercise: %v", err)
		}
		names = append(names, name)
	}
	if len(names) != 1 || names[0] != "Survivor" {
		t.Errorf("exercises after delete = %v, want [Survivor]", names)
	}
}

func TestWorkoutStore_ReorderSections(t *testing.T) {
	store, ctx, userID, workoutID := newSectionTestWorkout(t, "Section reorder workout")
	sections := make([]db.WorkoutSection, 3)
	for i, name := range []string{"A", "B", "C"} {
		section, err := store.CreateSection(ctx, workoutID, userID, name)
		if err != nil {
			t.Fatalf("CreateSection %s: %v", name, err)
		}
		sections[i] = section
	}

	assertOrder := func(got []db.WorkoutSection, want []string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("got %d sections, want %d", len(got), len(want))
		}
		for i := range want {
			if got[i].ID != want[i] || got[i].SortOrder != i {
				t.Errorf("section[%d] = (%s, %d), want (%s, %d)", i, got[i].ID, got[i].SortOrder, want[i], i)
			}
		}
	}

	got, err := store.ReorderSections(ctx, workoutID, userID, []string{sections[1].ID, sections[2].ID, sections[0].ID})
	if err != nil {
		t.Fatalf("ReorderSections first to last: %v", err)
	}
	assertOrder(got, []string{sections[1].ID, sections[2].ID, sections[0].ID})

	got, err = store.ReorderSections(ctx, workoutID, userID, []string{sections[0].ID, sections[1].ID, sections[2].ID})
	if err != nil {
		t.Fatalf("ReorderSections last to first: %v", err)
	}
	assertOrder(got, []string{sections[0].ID, sections[1].ID, sections[2].ID})
}

func TestWorkoutStore_ReorderSectionsRejectsInvalidPermutation(t *testing.T) {
	store, ctx, userID, workoutID := newSectionTestWorkout(t, "Invalid section reorder workout")
	sections := make([]db.WorkoutSection, 3)
	for i, name := range []string{"A", "B", "C"} {
		section, err := store.CreateSection(ctx, workoutID, userID, name)
		if err != nil {
			t.Fatalf("CreateSection %s: %v", name, err)
		}
		sections[i] = section
	}
	foreignWorkout, err := store.Create(ctx, userID, "Foreign section workout", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("create foreign workout: %v", err)
	}
	foreignWorkoutID := foreignWorkout.ID
	foreign, err := store.CreateSection(ctx, foreignWorkoutID, userID, "Foreign")
	if err != nil {
		t.Fatalf("CreateSection foreign: %v", err)
	}

	cases := map[string][]string{
		"duplicate":       {sections[0].ID, sections[0].ID, sections[2].ID},
		"missing":         {sections[0].ID, sections[1].ID},
		"unknown":         {sections[0].ID, sections[1].ID, "00000000-0000-0000-0000-000000000000"},
		"foreign workout": {sections[0].ID, sections[1].ID, foreign.ID},
	}
	pool := testutil.Connect(t)
	for name, ids := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := store.ReorderSections(ctx, workoutID, userID, ids); !errors.Is(err, db.ErrInvalidSectionOrder) {
				t.Fatalf("ReorderSections = %v, want ErrInvalidSectionOrder", err)
			}
			rows, err := pool.Query(ctx, `SELECT id, sort_order FROM workout_sections WHERE workout_id=$1 ORDER BY sort_order, id`, workoutID)
			if err != nil {
				t.Fatalf("query order: %v", err)
			}
			defer rows.Close()
			i := 0
			for rows.Next() {
				var id string
				var sortOrder int
				if err := rows.Scan(&id, &sortOrder); err != nil {
					t.Fatalf("scan order: %v", err)
				}
				if i >= len(sections) || id != sections[i].ID || sortOrder != i {
					t.Errorf("order changed at %d: got (%s, %d)", i, id, sortOrder)
				}
				i++
			}
			if err := rows.Err(); err != nil {
				t.Fatalf("iterate order: %v", err)
			}
			if i != len(sections) {
				t.Errorf("section count changed: got %d, want %d", i, len(sections))
			}
		})
	}
}

func TestWorkoutStore_UpdateCopiesSectionsAndAssignments(t *testing.T) {
	store, ctx, userID, workoutID := newSectionTestWorkout(t, "Section version copy workout")
	pool := testutil.Connect(t)

	section, err := store.CreateSection(ctx, workoutID, userID, "Strength")
	if err != nil {
		t.Fatalf("CreateSection: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE workout_sections SET sort_order=7 WHERE id=$1`, section.ID); err != nil {
		t.Fatalf("set custom sort order: %v", err)
	}

	var oldSupersetID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO workout_supersets (workout_id, name, section, section_id)
		VALUES ($1, 'Strength pair', 'strength', $2)
		RETURNING id`, workoutID, section.ID).Scan(&oldSupersetID); err != nil {
		t.Fatalf("insert superset: %v", err)
	}
	var oldExerciseID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO workout_exercises (workout_id, exercise_name, section, section_id, superset_id)
		VALUES ($1, 'Strength exercise', 'strength', $2, $3)
		RETURNING id`, workoutID, section.ID, oldSupersetID).Scan(&oldExerciseID); err != nil {
		t.Fatalf("insert exercise: %v", err)
	}

	updated, err := store.Update(ctx, workoutID, userID, "Section version copy workout", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}

	var newSectionID, newSectionName string
	var newSortOrder int
	if err := pool.QueryRow(ctx, `
		SELECT id, name, sort_order
		FROM workout_sections
		WHERE workout_id=$1`, updated.ID).Scan(&newSectionID, &newSectionName, &newSortOrder); err != nil {
		t.Fatalf("query copied section: %v", err)
	}
	if newSectionID == section.ID {
		t.Error("copied section reused the old section ID")
	}
	if newSectionName != "Strength" || newSortOrder != 7 {
		t.Errorf("copied section = (%q, %d), want (Strength, 7)", newSectionName, newSortOrder)
	}

	var newSupersetID, supersetSectionID string
	if err := pool.QueryRow(ctx, `
		SELECT id, section_id
		FROM workout_supersets
		WHERE workout_id=$1`, updated.ID).Scan(&newSupersetID, &supersetSectionID); err != nil {
		t.Fatalf("query copied superset: %v", err)
	}
	if newSupersetID == oldSupersetID {
		t.Error("copied superset reused the old superset ID")
	}
	if supersetSectionID != newSectionID {
		t.Errorf("copied superset section_id = %q, want %q", supersetSectionID, newSectionID)
	}

	var newExerciseID, exerciseSectionID, exerciseSupersetID string
	if err := pool.QueryRow(ctx, `
		SELECT id, section_id, superset_id
		FROM workout_exercises
		WHERE workout_id=$1`, updated.ID).Scan(&newExerciseID, &exerciseSectionID, &exerciseSupersetID); err != nil {
		t.Fatalf("query copied exercise: %v", err)
	}
	if newExerciseID == oldExerciseID {
		t.Error("copied exercise reused the old exercise ID")
	}
	if exerciseSectionID != newSectionID {
		t.Errorf("copied exercise section_id = %q, want %q", exerciseSectionID, newSectionID)
	}
	if exerciseSupersetID != newSupersetID {
		t.Errorf("copied exercise superset_id = %q, want %q", exerciseSupersetID, newSupersetID)
	}

	var oldSectionName string
	var oldSortOrder int
	if err := pool.QueryRow(ctx, `SELECT name, sort_order FROM workout_sections WHERE id=$1 AND workout_id=$2`, section.ID, workoutID).Scan(&oldSectionName, &oldSortOrder); err != nil {
		t.Fatalf("query old section: %v", err)
	}
	if oldSectionName != "Strength" || oldSortOrder != 7 {
		t.Errorf("old section changed to (%q, %d)", oldSectionName, oldSortOrder)
	}
	var oldExerciseSectionID, oldSupersetSectionID string
	if err := pool.QueryRow(ctx, `SELECT section_id FROM workout_exercises WHERE id=$1`, oldExerciseID).Scan(&oldExerciseSectionID); err != nil {
		t.Fatalf("query old exercise: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT section_id FROM workout_supersets WHERE id=$1`, oldSupersetID).Scan(&oldSupersetSectionID); err != nil {
		t.Fatalf("query old superset: %v", err)
	}
	if oldExerciseSectionID != section.ID || oldSupersetSectionID != section.ID {
		t.Errorf("old assignments changed: exercise=%q superset=%q want=%q", oldExerciseSectionID, oldSupersetSectionID, section.ID)
	}
}
