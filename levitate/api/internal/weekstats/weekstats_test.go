package weekstats

import (
	"slices"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

func sp(v string) *string { return &v }
func ip(v int) *int       { return &v }

// catalog is the movements, families and catalog exercises the tests use.
func catalog() db.WeekPlanCatalog {
	muscle := func(name, group, region string) []db.WeekPlanMuscle {
		return []db.WeekPlanMuscle{{Name: name, Group: group, BodyRegion: region}}
	}
	return db.WeekPlanCatalog{
		Movements: map[string]db.WeekPlanMovement{
			"squat":    {Name: "Squat", Primary: muscle("Quadriceps Femoris", "Thighs", "quadriceps")},
			"stepdown": {Name: "Step-down", Primary: muscle("Vastus Medialis", "Thighs", "innerQuad")},
			"calf":     {Name: "Calf Raise", Primary: muscle("Gastrocnemius", "Lower Legs", "calves")},
			"row":      {Name: "Row", Primary: muscle("Latissimus Dorsi", "Back", "upperBack")},
			"press":    {Name: "Press", Primary: muscle("Pectoralis Major", "Chest", "chest")},
			"curl":     {Name: "Curl", Primary: muscle("Biceps Brachii", "Arms", "biceps")},
			"plank":    {Name: "Plank", Primary: muscle("Rectus Abdominis", "Core", "abs")},
			"hamstring": {Name: "Hamstring Stretch", Category: "Mobility",
				Primary: muscle("Biceps Femoris", "Hamstrings", "hamstring")},
		},
		Families: map[string]db.WeekPlanFamily{
			"calf-raise": {Name: "Calf Raise", MovementID: sp("calf")},
		},
		Exercises: map[string]db.WeekPlanCatalogExercise{
			"standing-calf": {FamilyID: sp("calf-raise"), MovementID: sp("calf")},
			"seated-calf":   {FamilyID: sp("calf-raise"), MovementID: sp("calf")},
			"back-squat":    {MovementID: sp("squat")},
		},
		MuscleGroupRegions: map[string][]string{"Thighs": {"quadriceps", "innerQuad"}},
	}
}

// ex is a set exercise of movement with n set rows.
func ex(id, name, movement string, n int) db.WorkoutExercise {
	e := db.WorkoutExercise{ID: id, ExerciseName: name, ExerciseType: "set", SlotKind: "exercise", Section: "main", SectionID: sp("main")}
	if movement != "" {
		e.MovementID = sp(movement)
	}
	for i := 0; i < n; i++ {
		e.Sets = append(e.Sets, db.WorkoutExerciseSet{SetIndex: i})
	}
	return e
}

func catalogEx(id, name, catalogID string, n int) db.WorkoutExercise {
	e := ex(id, name, "", n)
	e.CatalogExerciseID = sp(catalogID)
	return e
}

func optional(e db.WorkoutExercise) db.WorkoutExercise { e.IsOptional = true; return e }

func inGroup(e db.WorkoutExercise, group string) db.WorkoutExercise {
	e.SupersetID = sp(group)
	return e
}

func inSection(e db.WorkoutExercise, section string) db.WorkoutExercise {
	e.SectionID, e.Section = sp(section), section
	return e
}

func entry(id, name string, days []string, unscheduled int, exercises []db.WorkoutExercise, groups ...db.Superset) db.WeekPlanEntry {
	d := db.WorkoutDetail{Exercises: exercises, Supersets: groups, Sections: []db.WorkoutSection{
		{ID: "main", Name: "Main"},
		{ID: "warmup", Name: "Warm-up"},
		{ID: "extra", Name: "Extra", IsOptional: true},
	}}
	d.ID, d.Name = id, name
	e := db.WeekPlanEntry{WorkoutID: id, Workout: d, UnscheduledCount: unscheduled, Days: []db.WeekPlanDay{}}
	for _, day := range days {
		e.Days = append(e.Days, db.WeekPlanDay{Date: day, ScheduledWorkoutID: id + "@" + day})
	}
	return e
}

// backgroundWeek is the issue's example: two gym workouts each on two
// days and three home workouts, one of them still unscheduled.
func backgroundWeek() db.WeekPlan {
	return db.WeekPlan{WeekStart: "2026-12-14", Catalog: catalog(), Orphans: []db.WeekPlanOrphan{}, Entries: []db.WeekPlanEntry{
		entry("gym-a", "Gym A", []string{"2026-12-14", "2026-12-17"}, 0, []db.WorkoutExercise{
			catalogEx("a-squat", "Back Squat", "back-squat", 3),
			catalogEx("a-calf", "Standing Calf Raise", "standing-calf", 3),
			inGroup(ex("a-row", "Row", "row", 1), "a-ss"),
			inGroup(ex("a-press", "Press", "press", 1), "a-ss"),
			optional(ex("a-curl", "Curl", "curl", 2)),
		}, db.Superset{ID: "a-ss", GroupKind: "superset", Rounds: 3, SectionID: sp("main")}),
		entry("gym-b", "Gym B", []string{"2026-12-15", "2026-12-18"}, 0, []db.WorkoutExercise{
			ex("b-step", "Step-down", "stepdown", 3),
			catalogEx("b-calf", "Seated Calf Raise", "seated-calf", 2),
			ex("b-row", "Row", "row", 3),
		}),
		entry("home-1", "Home 1", []string{"2026-12-16"}, 0, []db.WorkoutExercise{
			ex("h1-plank", "Plank", "plank", 3),
			ex("h1-step", "Step-down", "stepdown", 2),
			catalogEx("h1-squat", "Back Squat", "back-squat", 2),
		}),
		entry("home-2", "Home 2", []string{"2026-12-19"}, 0, []db.WorkoutExercise{
			catalogEx("h2-calf", "Seated Calf Raise", "seated-calf", 3),
		}),
		entry("home-3", "Home 3", nil, 1, []db.WorkoutExercise{
			ex("h3-plank", "Plank", "plank", 2),
		}),
	}}
}

func findRow[T any](t *testing.T, rows []T, match func(T) bool) T {
	t.Helper()
	i := slices.IndexFunc(rows, match)
	if i < 0 {
		var zero T
		t.Fatalf("no matching row in %+v", rows)
		return zero
	}
	return rows[i]
}

func TestCompute_BackgroundWeek(t *testing.T) {
	totals, _ := Compute(backgroundWeek())

	t.Run("frequency row", func(t *testing.T) {
		squat := findRow(t, totals.ByExercise, func(r ExerciseRow) bool { return r.Key == "exercise:back-squat" })
		if squat.Sessions != 3 || squat.Sets != 8 || !slices.Equal(squat.Days, []string{"2026-12-14", "2026-12-16", "2026-12-17"}) {
			t.Errorf("Back Squat = %+v, want 3 sessions (Mon, Wed, Thu) and 8 sets", squat)
		}
		if squat.Area != "legs" || squat.MovementID == nil || *squat.MovementID != "squat" {
			t.Errorf("Back Squat area %q movement %v, want legs and squat", squat.Area, squat.MovementID)
		}
		seated := findRow(t, totals.ByExercise, func(r ExerciseRow) bool { return r.Key == "exercise:seated-calf" })
		if seated.Sessions != 3 || seated.Sets != 7 || seated.Area != "ankle" {
			t.Errorf("Seated Calf Raise = %+v, want 3 sessions, 7 sets, ankle", seated)
		}
	})

	t.Run("two calf raise variants add up under their family", func(t *testing.T) {
		calf := findRow(t, totals.ByMovement, func(r MovementRow) bool { return r.Key == "family:calf-raise" })
		if calf.Kind != "family" || calf.Name != "Calf Raise" || calf.Sessions != 5 || calf.Sets != 13 {
			t.Errorf("Calf Raise family = %+v, want 5 sessions and 3×2 + 2×2 + 3 = 13 sets", calf)
		}
		if slices.ContainsFunc(totals.ByMovement, func(r MovementRow) bool { return r.Key == "movement:calf" }) {
			t.Errorf("calf raises also counted under their movement")
		}
	})

	t.Run("body area sets are its movements' and a day counts once", func(t *testing.T) {
		legs := findRow(t, totals.ByBodyArea, func(r BodyAreaRow) bool { return r.Area == "legs" })
		sum := 0
		for _, key := range legs.Movements {
			sum += findRow(t, totals.ByMovement, func(r MovementRow) bool { return r.Key == key && !r.Choice }).Sets
		}
		if legs.Sets != 16 || legs.Sets != sum {
			t.Errorf("legs sets = %d, movements sum to %d, want both 16", legs.Sets, sum)
		}
		// Wednesday has a squat and a step-down: one session.
		if legs.Sessions != 5 || len(legs.Days) != 5 {
			t.Errorf("legs sessions = %d days %v, want 5 distinct days", legs.Sessions, legs.Days)
		}
	})

	t.Run("superset member sets are times the rounds", func(t *testing.T) {
		row := findRow(t, totals.ByMovement, func(r MovementRow) bool { return r.Key == "movement:row" })
		// Gym A: 1 set × 3 rounds on 2 days; Gym B: 3 sets on 2 days.
		if row.Sets != 12 || row.Sessions != 4 {
			t.Errorf("Row = %+v, want 12 sets over 4 sessions", row)
		}
	})

	t.Run("optional work stays out of the required numbers", func(t *testing.T) {
		curl := findRow(t, totals.ByExercise, func(r ExerciseRow) bool { return r.Name == "Curl" })
		if curl.Sessions != 0 || curl.Sets != 0 || curl.SessionsWithOptional != 2 || curl.SetsWithOptional != 4 || len(curl.Days) != 0 {
			t.Errorf("Curl = %+v, want nothing required and 2 sessions, 4 sets with optional", curl)
		}
		pull := findRow(t, totals.ByBodyArea, func(r BodyAreaRow) bool { return r.Area == "pull" })
		if pull.Sets != 12 || pull.SetsWithOptional != 16 {
			t.Errorf("pull = %+v, want 12 sets required and 16 with optional", pull)
		}
	})

	t.Run("unscheduled sessions count", func(t *testing.T) {
		plank := findRow(t, totals.ByExercise, func(r ExerciseRow) bool { return r.Name == "Plank" })
		if plank.Sessions != 2 || plank.Sets != 5 || !slices.Equal(plank.Days, []string{"2026-12-16"}) {
			t.Errorf("Plank = %+v, want Wednesday plus one unscheduled session, 5 sets", plank)
		}
	})

	t.Run("muscle groups from primary muscles", func(t *testing.T) {
		thighs := findRow(t, totals.ByMuscleGroup, func(r MuscleGroupRow) bool { return r.MuscleGroup == "Thighs" })
		if thighs.Sessions != 5 || thighs.Sets != 16 {
			t.Errorf("Thighs = %+v, want 5 sessions and 16 sets", thighs)
		}
		if slices.ContainsFunc(totals.ByMuscleGroup, func(r MuscleGroupRow) bool { return r.MuscleGroup == "Arms" && r.Sets > 0 }) {
			t.Errorf("optional curls counted as required Arms sets")
		}
	})
}

func TestCompute_ChoiceGroupCountsOnce(t *testing.T) {
	plan := db.WeekPlan{Catalog: catalog(), Entries: []db.WeekPlanEntry{
		entry("w", "Legs", []string{"2026-12-14"}, 0, []db.WorkoutExercise{
			inGroup(ex("c-squat", "Squat", "squat", 3), "c"),
			inGroup(ex("c-step", "Step-down", "stepdown", 4), "c"),
		}, db.Superset{ID: "c", GroupKind: "choice", Rounds: 1, SectionID: sp("main")}),
	}}
	totals, _ := Compute(plan)

	for _, name := range []string{"Squat", "Step-down"} {
		row := findRow(t, totals.ByExercise, func(r ExerciseRow) bool { return r.Name == name })
		if !row.Choice {
			t.Errorf("%s exercise row choice = false, want true", name)
		}
		mv := findRow(t, totals.ByMovement, func(r MovementRow) bool { return r.Name == name })
		if !mv.Choice {
			t.Errorf("%s movement row choice = false, want true", name)
		}
	}
	thighs := findRow(t, totals.ByMuscleGroup, func(r MuscleGroupRow) bool { return r.MuscleGroup == "Thighs" })
	if thighs.Sets != 3 || thighs.Sessions != 1 {
		t.Errorf("Thighs = %+v, want the group once through its first member: 3 sets", thighs)
	}
	legs := findRow(t, totals.ByBodyArea, func(r BodyAreaRow) bool { return r.Area == "legs" })
	if legs.Sets != 3 {
		t.Errorf("legs sets = %d, want 3", legs.Sets)
	}
}

func TestCompute_SlotsAndAreas(t *testing.T) {
	familySlot := ex("fam", "Calf Raise", "", 2)
	familySlot.SlotKind, familySlot.FamilyID = "family", sp("calf-raise")
	bodyArea := ex("area", "", "", 3)
	bodyArea.SlotKind, bodyArea.MuscleGroups = "body_area", []string{"Thighs"}
	run := ex("run", "Run", "", 0)
	run.ExerciseType = "distance"
	stretch := ex("stretch", "Hamstring Stretch", "hamstring", 1)

	plan := db.WeekPlan{Catalog: catalog(), Entries: []db.WeekPlanEntry{
		entry("w", "Mixed", []string{"2026-12-14"}, 0, []db.WorkoutExercise{familySlot, bodyArea, run, stretch}),
	}}
	totals, _ := Compute(plan)

	calf := findRow(t, totals.ByMovement, func(r MovementRow) bool { return r.Key == "family:calf-raise" })
	if calf.Sets != 2 || calf.Area != "ankle" {
		t.Errorf("family slot = %+v, want 2 sets under its family, ankle", calf)
	}
	if slices.ContainsFunc(totals.ByExercise, func(r ExerciseRow) bool { return r.Key == "name:" }) {
		t.Errorf("body-area slot has an exercise row")
	}
	thighs := findRow(t, totals.ByMuscleGroup, func(r MuscleGroupRow) bool { return r.MuscleGroup == "Thighs" })
	if thighs.Sets != 3 {
		t.Errorf("body-area slot Thighs sets = %d, want 3", thighs.Sets)
	}
	if r := findRow(t, totals.ByExercise, func(r ExerciseRow) bool { return r.Name == "Run" }); r.Area != "cardio" {
		t.Errorf("Run area = %q, want cardio", r.Area)
	}
	if r := findRow(t, totals.ByExercise, func(r ExerciseRow) bool { return r.Name == "Hamstring Stretch" }); r.Area != "stretching" {
		t.Errorf("Hamstring Stretch area = %q, want stretching", r.Area)
	}
}

func warningsOf(ws []Warning, kind string) []Warning {
	var out []Warning
	for _, w := range ws {
		if w.Kind == kind {
			out = append(out, w)
		}
	}
	return out
}

func TestWarnings(t *testing.T) {
	squat := func(id string) db.WorkoutExercise { return ex(id, "Squat", "squat", 3) }
	tests := []struct {
		name  string
		plan  db.WeekPlan
		kind  string
		count int
		days  []string
	}{
		{
			name: "same workout on back-to-back days",
			plan: db.WeekPlan{Entries: []db.WeekPlanEntry{entry("w", "Legs", []string{"2026-12-14", "2026-12-15"}, 0, nil)}},
			kind: "same_workout_consecutive_days", count: 1, days: []string{"2026-12-14", "2026-12-15"},
		},
		{
			name: "Saturday to Sunday inside the week is consecutive",
			plan: db.WeekPlan{Entries: []db.WeekPlanEntry{entry("w", "Legs", []string{"2026-12-19", "2026-12-20"}, 0, nil)}},
			kind: "same_workout_consecutive_days", count: 1, days: []string{"2026-12-19", "2026-12-20"},
		},
		{
			name: "same workout a day apart is fine",
			plan: db.WeekPlan{Entries: []db.WeekPlanEntry{entry("w", "Legs", []string{"2026-12-14", "2026-12-16"}, 0, nil)}},
			kind: "same_workout_consecutive_days", count: 0,
		},
		{
			name: "the last day of the week does not look into the next",
			plan: db.WeekPlan{Entries: []db.WeekPlanEntry{entry("w", "Legs", []string{"2026-12-20"}, 0, []db.WorkoutExercise{squat("s")})}},
			kind: "same_workout_consecutive_days", count: 0,
		},
		{
			name: "a muscle group on back-to-back days",
			plan: db.WeekPlan{Catalog: catalog(), Entries: []db.WeekPlanEntry{
				entry("a", "Squats", []string{"2026-12-14"}, 0, []db.WorkoutExercise{squat("s")}),
				entry("b", "Step-downs", []string{"2026-12-15"}, 0, []db.WorkoutExercise{ex("d", "Step-down", "stepdown", 3)}),
			}},
			kind: "muscle_group_consecutive_days", count: 1, days: []string{"2026-12-14", "2026-12-15"},
		},
		{
			name: "a muscle group a day apart is fine",
			plan: db.WeekPlan{Catalog: catalog(), Entries: []db.WeekPlanEntry{
				entry("a", "Squats", []string{"2026-12-14", "2026-12-16"}, 0, []db.WorkoutExercise{squat("s")}),
			}},
			kind: "muscle_group_consecutive_days", count: 0,
		},
		{
			name: "warm-up, optional and mobility work do not count for muscle groups",
			plan: db.WeekPlan{Catalog: catalog(), Entries: []db.WeekPlanEntry{
				entry("a", "Squats", []string{"2026-12-14"}, 0, []db.WorkoutExercise{squat("s")}),
				entry("b", "Easy", []string{"2026-12-15"}, 0, []db.WorkoutExercise{
					inSection(ex("w", "Step-down", "stepdown", 2), "warmup"),
					optional(squat("o")),
					inSection(squat("x"), "extra"),
				}),
				entry("c", "Stretch", []string{"2026-12-13"}, 0, []db.WorkoutExercise{ex("h", "Hamstring Stretch", "hamstring", 1)}),
			}},
			kind: "muscle_group_consecutive_days", count: 0,
		},
		{
			name: "the same exercise twice in a workout",
			plan: db.WeekPlan{Catalog: catalog(), Entries: []db.WeekPlanEntry{
				entry("a", "Squats", []string{"2026-12-14"}, 0, []db.WorkoutExercise{
					catalogEx("s1", "Back Squat", "back-squat", 3), catalogEx("s2", "Back squat", "back-squat", 2),
				}),
			}},
			kind: "duplicate_exercise_in_workout", count: 1, days: []string{"2026-12-14"},
		},
		{
			name: "the same exercise as two options of a choice group is fine",
			plan: db.WeekPlan{Catalog: catalog(), Entries: []db.WeekPlanEntry{
				entry("a", "Squats", []string{"2026-12-14"}, 0, []db.WorkoutExercise{
					inGroup(squat("s1"), "c"), inGroup(squat("s2"), "c"), ex("s3", "Step-down", "stepdown", 3),
				}, db.Superset{ID: "c", GroupKind: "choice", Rounds: 1}),
			}},
			kind: "duplicate_exercise_in_workout", count: 0,
		},
		{
			name: "a scheduled day whose workout is gone",
			plan: db.WeekPlan{Orphans: []db.WeekPlanOrphan{
				{ScheduledWorkoutID: sp("x"), Date: sp("2026-12-16"), WorkoutName: "Old"},
				{QueuedWorkoutID: sp("q"), WorkoutName: "Queued only"},
			}},
			kind: "orphan_schedule", count: 1, days: []string{"2026-12-16"},
		},
		{
			name: "no orphans, no warning",
			plan: db.WeekPlan{Entries: []db.WeekPlanEntry{entry("w", "Legs", []string{"2026-12-14"}, 0, nil)}},
			kind: "orphan_schedule", count: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, warnings := Compute(tt.plan)
			got := warningsOf(warnings, tt.kind)
			if len(got) != tt.count {
				t.Fatalf("%s warnings = %+v, want %d", tt.kind, got, tt.count)
			}
			if tt.count == 1 {
				w := got[0]
				if !slices.Equal(w.Days, tt.days) || w.Message == "" || w.WorkoutIDs == nil || w.ExerciseIDs == nil {
					t.Errorf("warning = %+v, want days %v and a message", w, tt.days)
				}
			}
		})
	}
}

func TestWarnings_MuscleGroupNamesTheGroup(t *testing.T) {
	plan := db.WeekPlan{Catalog: catalog(), Entries: []db.WeekPlanEntry{
		entry("a", "Squats", []string{"2026-12-14"}, 0, []db.WorkoutExercise{ex("s", "Squat", "squat", 3)}),
		entry("b", "Step-downs", []string{"2026-12-15"}, 0, []db.WorkoutExercise{ex("d", "Step-down", "stepdown", 3)}),
	}}
	_, warnings := Compute(plan)
	w := warningsOf(warnings, "muscle_group_consecutive_days")[0]
	if w.Message != "Thighs trained on 2026-12-14 and 2026-12-15" {
		t.Errorf("message = %q", w.Message)
	}
	if !slices.Equal(w.WorkoutIDs, []string{"a", "b"}) || !slices.Equal(w.ExerciseIDs, []string{"s", "d"}) {
		t.Errorf("workouts %v exercises %v, want a, b and s, d", w.WorkoutIDs, w.ExerciseIDs)
	}
}

func TestCompute_EmptyWeek(t *testing.T) {
	totals, warnings := Compute(db.WeekPlan{})
	if totals.ByExercise == nil || totals.ByMovement == nil || totals.ByMuscleGroup == nil || totals.ByBodyArea == nil || warnings == nil {
		t.Errorf("empty week = %+v, %v; want empty lists, not null", totals, warnings)
	}
}

// A workout still to schedule counts once per session in a row, however many
// of its exercises fall in that row.
func TestCompute_UnscheduledCountsOncePerSession(t *testing.T) {
	totals, _ := Compute(db.WeekPlan{WeekStart: "2026-12-14", Catalog: catalog(), Entries: []db.WeekPlanEntry{
		entry("legs", "Legs", nil, 2, []db.WorkoutExercise{
			ex("l-squat", "Squat", "squat", 3),
			ex("l-step", "Step-down", "stepdown", 3),
			catalogEx("l-back-squat", "Back Squat", "back-squat", 3),
			catalogEx("l-standing-calf", "Standing Calf Raise", "standing-calf", 2),
			catalogEx("l-seated-calf", "Seated Calf Raise", "seated-calf", 2),
			optional(ex("l-squat-2", "Squat", "squat", 2)),
		}),
	}})

	legs := findRow(t, totals.ByBodyArea, func(r BodyAreaRow) bool { return r.Area == "legs" })
	if legs.Sessions != 2 || legs.SessionsWithOptional != 2 {
		t.Errorf("legs sessions = %d (%d with optional), want 2: the one workout twice", legs.Sessions, legs.SessionsWithOptional)
	}
	if legs.Sets != 18 || legs.SetsWithOptional != 22 {
		t.Errorf("legs sets = %d (%d with optional), want 18 (22): every set still counts", legs.Sets, legs.SetsWithOptional)
	}
	calf := findRow(t, totals.ByMovement, func(r MovementRow) bool { return r.Key == "family:calf-raise" })
	if calf.Sessions != 2 {
		t.Errorf("Calf Raise family sessions = %d, want 2", calf.Sessions)
	}
	thighs := findRow(t, totals.ByMuscleGroup, func(r MuscleGroupRow) bool { return r.MuscleGroup == "Thighs" })
	if thighs.Sessions != 2 {
		t.Errorf("Thighs sessions = %d, want 2", thighs.Sessions)
	}
}

// An unscheduled workout whose only exercise in a row is optional counts in
// the with-optional sessions alone.
func TestCompute_UnscheduledOptionalOnly(t *testing.T) {
	totals, _ := Compute(db.WeekPlan{WeekStart: "2026-12-14", Catalog: catalog(), Entries: []db.WeekPlanEntry{
		entry("upper", "Upper", nil, 1, []db.WorkoutExercise{
			ex("u-row", "Row", "row", 3),
			optional(ex("u-curl", "Curl", "curl", 2)),
			optional(ex("u-curl-2", "Curl", "curl", 2)),
		}),
	}})

	curl := findRow(t, totals.ByMovement, func(r MovementRow) bool { return r.Key == "movement:curl" })
	if curl.Sessions != 0 || curl.SessionsWithOptional != 1 {
		t.Errorf("Curl sessions = %d (%d with optional), want 0 (1)", curl.Sessions, curl.SessionsWithOptional)
	}
}

func TestCompute_RowsListTheirExercises(t *testing.T) {
	totals, _ := Compute(backgroundWeek())

	calf := findRow(t, totals.ByMovement, func(r MovementRow) bool { return r.Key == "family:calf-raise" })
	if !slices.Equal(calf.ExerciseIDs, []string{"a-calf", "b-calf", "h2-calf"}) {
		t.Errorf("Calf Raise family exercises = %v, want each workout's calf raise", calf.ExerciseIDs)
	}
	curl := findRow(t, totals.ByExercise, func(r ExerciseRow) bool { return r.Name == "Curl" })
	if !slices.Equal(curl.ExerciseIDs, []string{"a-curl"}) {
		t.Errorf("optional Curl exercises = %v, want it listed", curl.ExerciseIDs)
	}
	legs := findRow(t, totals.ByBodyArea, func(r BodyAreaRow) bool { return r.Area == "legs" })
	if len(legs.ExerciseIDs) != 4 {
		t.Errorf("legs exercises = %v, want the two squats and two step-downs", legs.ExerciseIDs)
	}
	if empty, _ := Compute(db.WeekPlan{}); empty.ByExercise == nil {
		t.Fatal("no rows")
	}
}

func target(kind, subject, unit string, min, max *int) db.WeeklyTrainingTarget {
	t := db.WeeklyTrainingTarget{ID: kind + ":" + subject + ":" + unit, Kind: kind, Unit: unit, MinPerWeek: min, MaxPerWeek: max}
	switch kind {
	case "movement":
		t.MovementID = sp(subject)
	case "family":
		t.FamilyID = sp(subject)
	case "body_area":
		t.BodyArea = sp(subject)
	default:
		t.MuscleGroup = sp(subject)
	}
	return t
}

func result(t *testing.T, results []TargetResult, id string) TargetResult {
	t.Helper()
	return findRow(t, results, func(r TargetResult) bool { return r.ID == id })
}

func TestEvaluateTargets(t *testing.T) {
	week := backgroundWeek()
	results := EvaluateTargets(week, []db.WeeklyTrainingTarget{
		target("family", "calf-raise", "sets", ip(10), ip(14)),
		target("family", "calf-raise", "sessions", ip(2), ip(3)),
		target("body_area", "legs", "sessions", ip(3), nil),
		target("movement", "squat", "sets", ip(8), ip(8)),
		target("movement", "curl", "sessions", ip(1), nil),
		target("muscle_group", "Thighs", "sets", nil, ip(15)),
		target("movement", "row", "sessions", ip(5), nil),
	})

	// Standing 3×2 + seated 2×2 + 3 = 13 sets over 5 days: two variants add up.
	if r := result(t, results, "family:calf-raise:sets"); r.Actual != 13 || r.Status != "met" {
		t.Errorf("calf raise family sets = %+v, want 13, met", r)
	}
	if r := result(t, results, "family:calf-raise:sessions"); r.Actual != 5 || r.Status != "over" {
		t.Errorf("calf raise family sessions = %+v, want 5, over", r)
	}
	// Wednesday has a squat and a step-down: legs counts it once.
	if r := result(t, results, "body_area:legs:sessions"); r.Actual != 5 || r.Status != "met" {
		t.Errorf("legs sessions = %+v, want 5 distinct days, met", r)
	}
	if r := result(t, results, "movement:squat:sets"); r.Actual != 8 || r.Status != "met" {
		t.Errorf("squat sets = %+v, want exactly 8, met at both bounds", r)
	}
	// Optional work is reported but does not meet a target.
	if r := result(t, results, "movement:curl:sessions"); r.Actual != 0 || r.ActualWithOptional != 2 || r.Status != "under" {
		t.Errorf("curl sessions = %+v, want 0 required, 2 with optional, under", r)
	}
	if r := result(t, results, "muscle_group:Thighs:sets"); r.Actual != 16 || r.Status != "over" {
		t.Errorf("thigh sets = %+v, want 16, over a max of 15", r)
	}
	if r := result(t, results, "movement:row:sessions"); r.Actual != 4 || r.Status != "under" {
		t.Errorf("row sessions = %+v, want 4, under a min of 5", r)
	}
	if len(EvaluateTargets(week, nil)) != 0 || EvaluateTargets(week, nil) == nil {
		t.Errorf("no targets should give an empty list, not null")
	}
}

func TestTargetStatusBoundaries(t *testing.T) {
	for _, tt := range []struct {
		actual   int
		min, max *int
		want     string
	}{
		{1, ip(2), ip(3), "under"},
		{2, ip(2), ip(3), "met"},
		{3, ip(2), ip(3), "met"},
		{4, ip(2), ip(3), "over"},
		{0, nil, ip(0), "met"},
		{1, nil, ip(0), "over"},
		{9, ip(2), nil, "met"},
	} {
		if got := targetStatus(tt.actual, tt.min, tt.max); got != tt.want {
			t.Errorf("targetStatus(%d, %v, %v) = %q, want %q", tt.actual, tt.min, tt.max, got, tt.want)
		}
	}
}

func TestIsBodyArea(t *testing.T) {
	for _, a := range []string{"legs", "ankle", "pull", "push_shoulder", "core_back", "cardio", "stretching"} {
		if !IsBodyArea(a) {
			t.Errorf("IsBodyArea(%q) = false", a)
		}
	}
	for _, a := range []string{"other", "arms", "Legs", ""} {
		if IsBodyArea(a) {
			t.Errorf("IsBodyArea(%q) = true", a)
		}
	}
}

func TestSportArea(t *testing.T) {
	for sport, want := range map[string]string{
		"cycling": "cardio", "running": "cardio", "swimming": "cardio", "rowing": "cardio", "triathlon": "cardio",
		"climbing": "pull", "yoga": "stretching", "pilates": "stretching",
		"golf": "other", "surfing": "other", "": "other",
	} {
		if got := SportArea(sport); got != want {
			t.Errorf("SportArea(%q) = %q, want %q", sport, got, want)
		}
	}
}

func activity(id, sport, date string, durationSec *int, distance *float64) db.WeekPlanActivity {
	return db.WeekPlanActivity{ID: id, Sport: sport, Name: sport + " " + date, LocalDate: date, DurationSeconds: durationSec, DistanceMeters: distance, Source: "manual"}
}

func fp(v float64) *float64 { return &v }

func TestDoneOutside(t *testing.T) {
	week := backgroundWeek()
	planned, _ := Compute(week)
	week.Activities = []db.WeekPlanActivity{
		activity("ride1", "cycling", "2026-12-14", ip(3600), fp(30000)),
		activity("ride2", "cycling", "2026-12-16", ip(1800), nil),
		activity("crag", "climbing", "2026-12-19", nil, nil),
		activity("yoga", "yoga", "2026-12-20", ip(1200), nil),
		activity("golf", "golf", "2026-12-20", ip(600), nil),
	}
	totals, _ := Compute(week)
	d := totals.DoneOutside

	// An activity with no duration is a session that adds no time.
	if d.Sessions != 5 || d.DurationSec != 7200 {
		t.Errorf("done_outside = %d sessions, %d s; want 5, 7200", d.Sessions, d.DurationSec)
	}
	if got := []string{d.BySport[0].Sport, d.BySport[1].Sport, d.BySport[2].Sport, d.BySport[3].Sport}; len(d.BySport) != 4 ||
		!slices.Equal(got, []string{"climbing", "cycling", "golf", "yoga"}) {
		t.Errorf("by_sport = %+v, want climbing, cycling, golf, yoga", d.BySport)
	}
	cycling := findRow(t, d.BySport, func(r SportRow) bool { return r.Sport == "cycling" })
	if cycling.Sessions != 2 || cycling.DurationSec != 5400 || cycling.DistanceMeters != 30000 {
		t.Errorf("cycling = %+v, want 2 sessions, 5400 s, 30000 m", cycling)
	}
	climbing := findRow(t, d.BySport, func(r SportRow) bool { return r.Sport == "climbing" })
	if climbing.Sessions != 1 || climbing.DurationSec != 0 || climbing.DistanceMeters != 0 {
		t.Errorf("climbing = %+v, want 1 session and nothing else", climbing)
	}

	var areas []string
	for _, r := range d.ByBodyArea {
		areas = append(areas, r.Area)
	}
	if !slices.Equal(areas, []string{"pull", "cardio", "stretching", "other"}) {
		t.Errorf("by_body_area areas = %v, want pull, cardio, stretching, other", areas)
	}
	if r := findRow(t, d.ByBodyArea, func(r OutsideAreaRow) bool { return r.Area == "cardio" }); r.Sessions != 2 || r.DurationSec != 5400 {
		t.Errorf("cardio = %+v, want 2 sessions, 5400 s", r)
	}
	if r := findRow(t, d.ByBodyArea, func(r OutsideAreaRow) bool { return r.Area == "pull" }); r.Sessions != 1 || r.DurationSec != 0 {
		t.Errorf("pull = %+v, want 1 session, 0 s", r)
	}

	// The planned counts do not change.
	if !slices.EqualFunc(totals.ByBodyArea, planned.ByBodyArea, func(a, b BodyAreaRow) bool {
		return a.Area == b.Area && a.Sessions == b.Sessions && a.Sets == b.Sets
	}) {
		t.Errorf("by_body_area changed with activities: %+v, want %+v", totals.ByBodyArea, planned.ByBodyArea)
	}
}

func TestDoneOutside_NoActivities(t *testing.T) {
	totals, _ := Compute(backgroundWeek())
	d := totals.DoneOutside
	if d.Sessions != 0 || d.DurationSec != 0 || d.BySport == nil || len(d.BySport) != 0 || d.ByBodyArea == nil || len(d.ByBodyArea) != 0 {
		t.Errorf("done_outside = %+v, want zeros and empty lists, not null", d)
	}
}

func TestEvaluateTargets_BodyAreaDoneOutside(t *testing.T) {
	week := backgroundWeek()
	before := EvaluateTargets(week, []db.WeeklyTrainingTarget{target("body_area", "cardio", "sessions", ip(3), nil)})
	week.Activities = []db.WeekPlanActivity{
		activity("ride1", "cycling", "2026-12-14", ip(3600), nil),
		activity("run", "running", "2026-12-15", nil, nil),
		activity("crag", "climbing", "2026-12-19", ip(7200), nil),
	}
	results := EvaluateTargets(week, []db.WeeklyTrainingTarget{
		target("body_area", "cardio", "sessions", ip(3), nil),
		target("body_area", "legs", "sessions", ip(3), nil),
		target("movement", "squat", "sets", ip(8), ip(8)),
	})

	cardio := result(t, results, "body_area:cardio:sessions")
	if cardio.DoneOutside == nil || *cardio.DoneOutside != 2 {
		t.Errorf("cardio done_outside = %v, want 2", cardio.DoneOutside)
	}
	// The planned number and its status are unchanged.
	if cardio.Actual != before[0].Actual || cardio.Status != before[0].Status {
		t.Errorf("cardio = %+v, want actual %d and status %s as without activities", cardio, before[0].Actual, before[0].Status)
	}
	if legs := result(t, results, "body_area:legs:sessions"); legs.DoneOutside == nil || *legs.DoneOutside != 0 {
		t.Errorf("legs done_outside = %v, want 0", legs.DoneOutside)
	}
	if squat := result(t, results, "movement:squat:sets"); squat.DoneOutside != nil {
		t.Errorf("movement target done_outside = %v, want null", *squat.DoneOutside)
	}
}
