package handlers_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"
)

// ADR 041 Task 4: body-area slots, their rules, their options and the
// option tree fields.

type bodyAreaFixture struct {
	familySlotFixture
	chestExerciseID, timerExerciseID string
}

// setupBodyAreaFixture links the family fixture's movement to Hamstrings as a
// primary muscle and its other movement to Hamstrings as a secondary and Chest
// as a primary one, with a catalog exercise on the other movement and a timer
// exercise on the first.
func setupBodyAreaFixture(t *testing.T) bodyAreaFixture {
	t.Helper()
	f := bodyAreaFixture{familySlotFixture: setupFamilySlotFixture(t)}
	ctx := context.Background()
	for _, link := range []struct {
		movementID, muscle string
		primary            bool
	}{
		{f.movementID, "Biceps Femoris", true},
		{f.otherMovementID, "Biceps Femoris", false},
		{f.otherMovementID, "Pectoralis Major", true},
	} {
		if _, err := f.pool.Exec(ctx, `
			INSERT INTO movement_muscles (movement_id, muscle_id, is_primary)
			SELECT $1, id, $3 FROM muscles WHERE name = $2`, link.movementID, link.muscle, link.primary); err != nil {
			t.Fatal(err)
		}
	}
	for _, ex := range []struct {
		id                         *string
		name, movementID, exerType string
	}{
		{&f.chestExerciseID, "Body Area Press " + uuid.NewString()[:8], f.otherMovementID, "set"},
		{&f.timerExerciseID, "Body Area Hold " + uuid.NewString()[:8], f.movementID, "timer"},
	} {
		if err := f.pool.QueryRow(ctx, `
			INSERT INTO exercises (name, movement_id, movement_name, exercise_type, resistance_type, weight_type)
			VALUES ($1, $2, 'x', $3, 'weight', 'barbell') RETURNING id`, ex.name, ex.movementID, ex.exerType).Scan(ex.id); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func bodyAreaBody(groups, extra string) string {
	return fmt.Sprintf(`{"movement_name":"x","exercise_name":"x","slot_kind":"body_area","muscle_groups":%s%s}`, groups, extra)
}

func TestBodyAreaSlots_Create(t *testing.T) {
	f := setupBodyAreaFixture(t)
	if status, _ := f.postExercise(t, f.workoutID, "", bodyAreaBody(`["Hamstrings"]`, "")); status != http.StatusUnauthorized {
		t.Errorf("no token: got %d, want 401", status)
	}
	status, e := f.postExercise(t, f.workoutID, f.token, bodyAreaBody(`["Hamstrings","Hips / Glutes"]`,
		`,"sets":[{"set_index":0,"set_type":"working","reps_lo":8,"reps_hi":8,"target_rir_lo":2,"target_rir_hi":2}]`))
	if status != http.StatusCreated {
		t.Fatalf("create body-area slot: got %d, want 201", status)
	}
	if e["slot_kind"] != "body_area" || e["exercise_name"] != "Hamstrings + Hips / Glutes" || e["movement_id"] != nil {
		t.Errorf("created = %v, want a body-area slot named after its groups", e)
	}
	if groups, _ := e["muscle_groups"].([]any); len(groups) != 2 || groups[0] != "Hamstrings" || groups[1] != "Hips / Glutes" {
		t.Errorf("muscle_groups = %v", e["muscle_groups"])
	}
}

func TestBodyAreaSlots_ValidationRules(t *testing.T) {
	f := setupBodyAreaFixture(t)
	loads := `,"sets":[{"set_index":0,"set_type":"working","reps_lo":8,"reps_hi":8,"loads":[{"equipment_type":"barbell","target_weight":135}]}]`
	cases := map[string]string{
		"no groups":                    `{"movement_name":"x","exercise_name":"x","slot_kind":"body_area"}`,
		"empty groups":                 bodyAreaBody(`[]`, ""),
		"unknown group":                bodyAreaBody(`["Posterior Legs"]`, ""),
		"with a movement":              bodyAreaBody(`["Hamstrings"]`, fmt.Sprintf(`,"movement_id":%q`, f.movementID)),
		"with a family":                bodyAreaBody(`["Hamstrings"]`, fmt.Sprintf(`,"family_id":%q`, f.familyID)),
		"not a set exercise":           bodyAreaBody(`["Hamstrings"]`, `,"exercise_type":"timer"`),
		"with loads":                   bodyAreaBody(`["Hamstrings"]`, loads),
		"default outside the groups":   bodyAreaBody(`["Hamstrings"]`, fmt.Sprintf(`,"default_exercise_id":%q`, f.chestExerciseID)),
		"exclusion outside the groups": bodyAreaBody(`["Hamstrings"]`, fmt.Sprintf(`,"excluded_exercise_ids":[%q]`, f.chestExerciseID)),
		"muscle_groups on a plain row": `{"movement_name":"x","exercise_name":"Plain","muscle_groups":["Hamstrings"]}`,
		"muscle_groups on a movement":  fmt.Sprintf(`{"movement_id":%q,"movement_name":"x","exercise_name":"x","slot_kind":"movement","muscle_groups":["Hamstrings"]}`, f.movementID),
		"alternatives on a body area":  bodyAreaBody(`["Hamstrings"]`, fmt.Sprintf(`,"alternatives":[{"movement_id":%q,"movement_name":"Hinge","sort_order":0}]`, f.movementID)),
	}
	for name, body := range cases {
		if status, _ := f.postExercise(t, f.workoutID, f.token, body); status != http.StatusUnprocessableEntity {
			t.Errorf("%s: got %d, want 422", name, status)
		}
	}
	var count int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM workout_exercises WHERE workout_id = $1`, f.workoutID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("rejected writes left %d exercises behind", count)
	}

	// A stored body-area slot rejects new loads on its sets.
	_, e := f.postExercise(t, f.workoutID, f.token, bodyAreaBody(`["Hamstrings"]`, ""))
	slotID := e["id"].(string)
	if status, _ := f.do(t, "PUT", "/my-workouts/"+f.workoutID+"/exercises/"+slotID, f.token,
		`{"movement_name":"x","exercise_name":"x"`+loads+`}`); status != http.StatusUnprocessableEntity {
		t.Errorf("loads on a stored body-area slot: got %d, want 422", status)
	}
}

func TestBodyAreaSlots_Options(t *testing.T) {
	f := setupBodyAreaFixture(t)
	status, e := f.postExercise(t, f.workoutID, f.token, bodyAreaBody(`["Hamstrings"]`,
		fmt.Sprintf(`,"default_exercise_id":%q,"excluded_exercise_ids":[%q]`, f.dumbbellID, f.kettlebellID)))
	if status != http.StatusCreated {
		t.Fatalf("create: got %d", status)
	}
	slotID := e["id"].(string)

	// Visible set exercises of movements with a primary Hamstrings muscle,
	// minus the hidden one: not the deleted, timer, another user's private,
	// or secondary-muscle movement's exercises.
	e = f.detail(t, f.workoutID, f.token, slotID)
	if got, want := sortedOptionIDs(e), sorted(f.barbellID, f.dumbbellID, f.mineID, f.otherFamilyExerciseID); !slices.Equal(got, want) {
		t.Errorf("options = %v, want %v", got, want)
	}
	if e["selected_exercise_id"] != f.dumbbellID {
		t.Errorf("selected = %v, want the default", e["selected_exercise_id"])
	}
	for _, raw := range e["options"].([]any) {
		o := raw.(map[string]any)
		if o["movement_id"] != f.movementID || o["movement_name"] == nil || o["movement_name"] == "" {
			t.Errorf("option %v lacks its movement", o)
		}
		if o["exercise_id"] == f.barbellID && (o["family_id"] != f.familyID || o["family_name"] != f.familyName) {
			t.Errorf("barbell option family = %v / %v, want %s / %s", o["family_id"], o["family_name"], f.familyID, f.familyName)
		}
	}

	// Chest is a primary group of the other movement only.
	_, chest := f.postExercise(t, f.workoutID, f.token, bodyAreaBody(`["Chest"]`, ""))
	if got := optionIDs(f.detail(t, f.workoutID, f.token, chest["id"].(string))); !slices.Equal(got, []string{f.chestExerciseID}) {
		t.Errorf("chest options = %v, want [%s]", got, f.chestExerciseID)
	}

	// Movement slot options carry the tree fields too.
	_, mv := f.postExercise(t, f.workoutID, f.token,
		fmt.Sprintf(`{"movement_id":%q,"movement_name":"x","exercise_name":"x","slot_kind":"movement"}`, f.movementID))
	for _, raw := range f.detail(t, f.workoutID, f.token, mv["id"].(string))["options"].([]any) {
		o := raw.(map[string]any)
		if o["movement_id"] != f.movementID || (o["exercise_id"] == f.barbellID && o["family_id"] != f.familyID) {
			t.Errorf("movement slot option %v lacks its movement or family", o)
		}
	}
}

func TestBodyAreaSlots_LoggingASet(t *testing.T) {
	f := setupBodyAreaFixture(t)
	_, e := f.postExercise(t, f.workoutID, f.token, bodyAreaBody(`["Hamstrings"]`, ""))
	slotID := e["id"].(string)
	for name, extra := range map[string]string{
		"outside the groups":     fmt.Sprintf(`,"chosen_exercise_id":%q`, f.chestExerciseID),
		"another user's private": fmt.Sprintf(`,"chosen_exercise_id":%q`, f.theirsID),
	} {
		if status := f.logSet(t, slotID, extra); status != http.StatusUnprocessableEntity {
			t.Errorf("%s: got %d, want 422", name, status)
		}
	}
	// An old client logs without a choice.
	if status := f.logSet(t, slotID, ""); status != http.StatusCreated {
		t.Errorf("old-client log: got %d, want 201", status)
	}
	if status := f.logSet(t, slotID, fmt.Sprintf(`,"chosen_exercise_id":%q`, f.barbellID)); status != http.StatusCreated {
		t.Fatalf("chosen barbell: got %d, want 201", status)
	}
	var equipment string
	if err := f.pool.QueryRow(context.Background(),
		`SELECT equipment_type FROM set_logs WHERE exercise_id = $1 AND chosen_exercise_id IS NOT NULL`, slotID).Scan(&equipment); err != nil {
		t.Fatal(err)
	}
	if equipment != "barbell" {
		t.Errorf("logged equipment = %s, want barbell", equipment)
	}
}
