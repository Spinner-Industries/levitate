package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ADR 040 Task 2: authoring family slots, their options and selection,
// logging a family slot set, adding equipment versions, and the family
// endpoints.

type familySlotFixture struct {
	pool                                 *pgxpool.Pool
	srvURL                               string
	userID, otherID, adminID             string
	token, otherToken, adminToken        string
	workoutID                            string
	movementID, otherMovementID          string
	familyName, familyID                 string
	barbellID, dumbbellID, kettlebellID  string
	mineID, theirsID, deletedID          string
	otherFamilyID, otherFamilyExerciseID string
	theirFamilyID                        string
}

func setupFamilySlotFixture(t *testing.T) familySlotFixture {
	t.Helper()
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "set_logs", "workout_logs", "workout_exercise_sets", "workout_exercises", "workout_supersets", "workouts", "exercises", "user_profiles", "users")
	ctx := context.Background()
	f := familySlotFixture{pool: pool, srvURL: srv.URL}
	f.userID = testutil.UserWithProfile(t, pool, "user")
	f.otherID = testutil.UserWithProfile(t, pool, "user")
	f.adminID = testutil.UserWithProfile(t, pool, "admin")
	f.token = testutil.SignedToken(t, f.userID, testSecret)
	f.otherToken = testutil.SignedToken(t, f.otherID, testSecret)
	f.adminToken = testutil.SignedToken(t, f.adminID, testSecret)
	f.workoutID = createTestWorkout(t, pool, f.userID, "Family Slot Workout WRKT")

	suffix := uuid.NewString()[:8]
	f.familyName = "Family Deadlift " + suffix
	for _, m := range []*string{&f.movementID, &f.otherMovementID} {
		if err := pool.QueryRow(ctx, `INSERT INTO movements (name) VALUES ($1) RETURNING id`, "Family Hinge "+uuid.NewString()[:8]).Scan(m); err != nil {
			t.Fatalf("movement: %v", err)
		}
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM exercises WHERE movement_id = ANY($1::uuid[])`, []string{f.movementID, f.otherMovementID})
		pool.Exec(ctx, `DELETE FROM exercise_families WHERE movement_id = ANY($1::uuid[])`, []string{f.movementID, f.otherMovementID})
		pool.Exec(ctx, `DELETE FROM movements WHERE id = ANY($1::uuid[])`, []string{f.movementID, f.otherMovementID})
	})

	exercises := db.NewExerciseStore(pool)
	catalog := func(name string, movementID *string, weightType string) db.Exercise {
		t.Helper()
		e, err := exercises.AdminCreate(ctx, f.adminID, name, movementID, "Hinge", "set",
			nil, nil, strp("weight"), &weightType, nil, nil, nil, "bilateral", nil, nil, nil, "", nil, "approved", nil)
		if err != nil {
			t.Fatalf("catalog %s %s: %v", name, weightType, err)
		}
		return e
	}
	mine := func(userID, name, weightType string) db.Exercise {
		t.Helper()
		e, err := exercises.CreateMine(ctx, userID, name, &f.movementID, "Hinge", "set",
			nil, nil, strp("weight"), &weightType, nil, nil, nil, "bilateral", nil, nil, nil, "", nil)
		if err != nil {
			t.Fatalf("private %s %s: %v", name, weightType, err)
		}
		return e
	}
	barbell := catalog(f.familyName, &f.movementID, "barbell")
	f.barbellID, f.familyID = barbell.ID, *barbell.FamilyID
	f.dumbbellID = catalog(f.familyName, &f.movementID, "dumbbell").ID
	f.kettlebellID = catalog(f.familyName, &f.movementID, "kettlebell").ID
	f.deletedID = catalog(f.familyName, &f.movementID, "trap_bar").ID
	if _, err := pool.Exec(ctx, `UPDATE exercises SET deleted_at = now() WHERE id = $1`, f.deletedID); err != nil {
		t.Fatal(err)
	}
	f.mineID = mine(f.userID, f.familyName, "landmine").ID
	f.theirsID = mine(f.otherID, f.familyName, "ez_bar").ID
	other := catalog("Family Swing "+suffix, &f.movementID, "kettlebell")
	f.otherFamilyID, f.otherFamilyExerciseID = *other.FamilyID, other.ID
	f.theirFamilyID = *mine(f.otherID, "Their Hinge "+suffix, "barbell").FamilyID
	return f
}

func (f familySlotFixture) slotBody(extra string) string {
	return fmt.Sprintf(`{"movement_name":"x","exercise_name":"Anything","slot_kind":"family","family_id":%q%s}`, f.familyID, extra)
}

func (f familySlotFixture) do(t *testing.T, method, path, token, body string) (int, map[string]any) {
	t.Helper()
	resp := doRequest(t, method, f.srvURL+"/levitate/v1"+path, token, body)
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (f familySlotFixture) postExercise(t *testing.T, workoutID, token, body string) (int, map[string]any) {
	t.Helper()
	return f.do(t, "POST", "/my-workouts/"+workoutID+"/exercises", token, body)
}

// createSlot adds the standard family slot: default dumbbell, kettlebell
// hidden, two working sets loaded for barbell and dumbbell.
func (f familySlotFixture) createSlot(t *testing.T, workoutID, token string) string {
	t.Helper()
	status, ex := f.postExercise(t, workoutID, token, f.slotBody(fmt.Sprintf(`,"default_exercise_id":%q,"excluded_exercise_ids":[%q],"sets":[
		{"set_index":0,"set_type":"working","reps_lo":5,"reps_hi":5,"loads":[{"equipment_type":"barbell","target_weight":225},{"equipment_type":"dumbbell","target_weight":70}]},
		{"set_index":1,"set_type":"working","reps_lo":5,"reps_hi":5,"loads":[{"equipment_type":"barbell","target_weight":235},{"equipment_type":"dumbbell","target_weight":75}]}
	]`, f.dumbbellID, f.kettlebellID)))
	if status != http.StatusCreated {
		t.Fatalf("create family slot: got %d, want 201", status)
	}
	return ex["id"].(string)
}

func (f familySlotFixture) detail(t *testing.T, workoutID, token, exerciseID string) map[string]any {
	t.Helper()
	resp := doRequest(t, "GET", f.srvURL+"/levitate/v1/my-workouts/"+workoutID, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET workout: got %d", resp.StatusCode)
	}
	var d struct {
		Exercises []map[string]any `json:"exercises"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&d); err != nil {
		t.Fatal(err)
	}
	for _, e := range d.Exercises {
		if e["id"] == exerciseID {
			return e
		}
	}
	t.Fatalf("exercise %s not in workout", exerciseID)
	return nil
}

func (f familySlotFixture) logSet(t *testing.T, exerciseID, extra string) int {
	t.Helper()
	resp := doRequest(t, "POST", f.srvURL+"/levitate/v1/workout-logs", f.token, fmt.Sprintf(`{
		"workout_id":%q,"session_mode":"youLead","duration_seconds":600,
		"sets":[{"exercise_id":%q,"movement_name":"Deadlift","set_number":1,"weight":70,"weight_unit":"lb","reps":5%s}]
	}`, f.workoutID, exerciseID, extra))
	resp.Body.Close()
	return resp.StatusCode
}

func sortedOptionIDs(e map[string]any) []string {
	ids := optionIDs(e)
	slices.Sort(ids)
	return ids
}

func sorted(ids ...string) []string {
	slices.Sort(ids)
	return ids
}

func TestFamilySlots_CreateReturnsSlot(t *testing.T) {
	f := setupFamilySlotFixture(t)
	status, ex := f.postExercise(t, f.workoutID, f.token, f.slotBody(fmt.Sprintf(`,"default_exercise_id":%q,"excluded_exercise_ids":[%q],"resistance_type":"weight","weight_type":"barbell","sets":[
		{"set_index":0,"set_type":"working","reps_lo":5,"target_weight":100,"loads":[{"equipment_type":"barbell","target_weight":225}]}
	]`, f.dumbbellID, f.kettlebellID)))
	if status != http.StatusCreated {
		t.Fatalf("POST: got %d, want 201", status)
	}
	if ex["slot_kind"] != "family" || ex["family_id"] != f.familyID || ex["default_exercise_id"] != f.dumbbellID {
		t.Errorf("slot_kind=%v family=%v default=%v, want family / %s / dumbbell", ex["slot_kind"], ex["family_id"], ex["default_exercise_id"], f.familyID)
	}
	// Old clients see the family's name and movement, with no equipment.
	if ex["exercise_name"] != f.familyName || ex["movement_id"] != f.movementID || ex["resistance_type"] != nil || ex["weight_type"] != nil {
		t.Errorf("name=%v movement=%v resistance=%v weight=%v, want the family name and movement and no equipment",
			ex["exercise_name"], ex["movement_id"], ex["resistance_type"], ex["weight_type"])
	}
	set := ex["sets"].([]any)[0].(map[string]any)
	if set["target_weight"] != nil || len(set["loads"].([]any)) != 1 {
		t.Errorf("set = %v, want loads and no shared target weight", set)
	}
}

func TestFamilySlots_CreateRequiresAuth(t *testing.T) {
	f := setupFamilySlotFixture(t)
	if status, _ := f.postExercise(t, f.workoutID, "", f.slotBody("")); status != http.StatusUnauthorized {
		t.Errorf("got %d, want 401", status)
	}
}

func TestFamilySlots_OptionsAndSelection(t *testing.T) {
	f := setupFamilySlotFixture(t)
	slotID := f.createSlot(t, f.workoutID, f.token)

	// Approved versions plus the caller's private one, minus the hidden and
	// deleted ones and another user's private one.
	e := f.detail(t, f.workoutID, f.token, slotID)
	if got, want := sortedOptionIDs(e), sorted(f.barbellID, f.dumbbellID, f.mineID); !slices.Equal(got, want) {
		t.Errorf("options = %v, want %v", got, want)
	}
	if e["selected_exercise_id"] != f.dumbbellID {
		t.Errorf("never logged: selected = %v, want the default dumbbell", e["selected_exercise_id"])
	}
	if names := e["excluded_exercises"].([]any); len(names) != 1 || names[0].(map[string]any)["exercise_id"] != f.kettlebellID ||
		names[0].(map[string]any)["equipment_type"] != "kettlebell" {
		t.Errorf("excluded_exercises = %v, want the kettlebell by name and equipment", names)
	}

	// The last-logged version wins over the default.
	if status := f.logSet(t, slotID, fmt.Sprintf(`,"chosen_exercise_id":%q`, f.barbellID)); status != http.StatusCreated {
		t.Fatalf("log barbell: got %d", status)
	}
	if got := f.detail(t, f.workoutID, f.token, slotID)["selected_exercise_id"]; got != f.barbellID {
		t.Errorf("after barbell log: selected = %v, want barbell", got)
	}
	if status := f.logSet(t, slotID, fmt.Sprintf(`,"chosen_exercise_id":%q`, f.mineID)); status != http.StatusCreated {
		t.Fatalf("log own version: got %d", status)
	}
	if got := f.detail(t, f.workoutID, f.token, slotID)["selected_exercise_id"]; got != f.mineID {
		t.Errorf("after own version log: selected = %v, want it", got)
	}
}

func TestFamilySlots_NewVersionAppearsOnlyForItsOwner(t *testing.T) {
	f := setupFamilySlotFixture(t)
	slotID := f.createSlot(t, f.workoutID, f.token)
	otherWorkoutID := createTestWorkout(t, f.pool, f.otherID, "Their Family Workout WRKT")
	otherSlotID := f.createSlot(t, otherWorkoutID, f.otherToken)

	status, v := f.do(t, "POST", "/exercises/"+f.barbellID+"/variants", f.token, `{"resistance_type":"weight","weight_type":"safety_bar"}`)
	if status != http.StatusCreated {
		t.Fatalf("POST variants: got %d, want 201", status)
	}
	newID := v["id"].(string)
	if got := optionIDs(f.detail(t, f.workoutID, f.token, slotID)); !slices.Contains(got, newID) {
		t.Errorf("owner's options %v miss the new version %s", got, newID)
	}
	if got := optionIDs(f.detail(t, otherWorkoutID, f.otherToken, otherSlotID)); slices.Contains(got, newID) {
		t.Errorf("another user's options %v include the new private version", got)
	}
}

func TestFamilySlots_ValidationRules(t *testing.T) {
	f := setupFamilySlotFixture(t)
	ctx := context.Background()
	cases := map[string]string{
		"no family":                     `{"movement_name":"x","exercise_name":"x","slot_kind":"family"}`,
		"unknown family":                fmt.Sprintf(`{"movement_name":"x","exercise_name":"x","slot_kind":"family","family_id":%q}`, uuid.NewString()),
		"family not a uuid":             `{"movement_name":"x","exercise_name":"x","slot_kind":"family","family_id":"deadlift"}`,
		"another user's private":        fmt.Sprintf(`{"movement_name":"x","exercise_name":"x","slot_kind":"family","family_id":%q}`, f.theirFamilyID),
		"not a set exercise":            f.slotBody(`,"exercise_type":"timer"`),
		"alternatives":                  f.slotBody(fmt.Sprintf(`,"alternatives":[{"movement_id":%q,"movement_name":"Hinge","sort_order":0}]`, f.otherMovementID)),
		"default of another family":     f.slotBody(fmt.Sprintf(`,"default_exercise_id":%q`, f.otherFamilyExerciseID)),
		"exclusion of another family":   f.slotBody(fmt.Sprintf(`,"excluded_exercise_ids":[%q]`, f.otherFamilyExerciseID)),
		"family_id on a plain exercise": fmt.Sprintf(`{"movement_name":"x","exercise_name":"Plain","family_id":%q}`, f.familyID),
		"family_id on a movement slot":  fmt.Sprintf(`{"movement_id":%q,"movement_name":"x","exercise_name":"x","slot_kind":"movement","family_id":%q}`, f.movementID, f.familyID),
		"unknown slot_kind":             `{"movement_name":"x","exercise_name":"x","slot_kind":"variant"}`,
	}
	for name, body := range cases {
		if status, _ := f.postExercise(t, f.workoutID, f.token, body); status != http.StatusUnprocessableEntity {
			t.Errorf("%s: got %d, want 422", name, status)
		}
	}
	var count int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM workout_exercises WHERE workout_id = $1`, f.workoutID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("rejected writes left %d exercises behind", count)
	}

	// A stored family slot rejects alternatives from the other endpoints but
	// may join a choose-one group, and an old-client edit keeps the slot.
	slotID := f.createSlot(t, f.workoutID, f.token)
	_, plain := f.postExercise(t, f.workoutID, f.token, `{"movement_name":"x","exercise_name":"Plain"}`)
	if status, _ := f.do(t, "PUT", "/my-workouts/"+f.workoutID+"/exercises/"+slotID+"/alternatives", f.token,
		fmt.Sprintf(`{"alternatives":[{"movement_id":%q,"movement_name":"Hinge","sort_order":0}]}`, f.otherMovementID)); status != http.StatusUnprocessableEntity {
		t.Errorf("alternatives on a family slot: got %d, want 422", status)
	}
	if status, _ := f.do(t, "POST", "/my-workouts/"+f.workoutID+"/supersets/with-exercises", f.token,
		fmt.Sprintf(`{"name":"Pick","group_kind":"choice","rounds":1,"exercise_ids":[%q,%q]}`, slotID, plain["id"])); status != http.StatusCreated {
		t.Fatalf("family slot into a choice group: got %d, want 201", status)
	}
	// Like any edit, the PUT carries the exercise's group; omitting it would
	// ungroup the slot and leave a one-member choice.
	groupID, _ := f.detail(t, f.workoutID, f.token, slotID)["superset_id"].(string)
	if status, _ := f.do(t, "PUT", "/my-workouts/"+f.workoutID+"/exercises/"+slotID, f.token,
		fmt.Sprintf(`{"movement_name":"x","exercise_name":%q,"superset_id":%q,"sets":[{"set_index":0,"set_type":"working","reps_lo":6,"reps_hi":6}]}`, f.familyName, groupID)); status != http.StatusOK {
		t.Fatalf("old-client PUT: got %d, want 200", status)
	}
	e := f.detail(t, f.workoutID, f.token, slotID)
	if e["slot_kind"] != "family" || e["family_id"] != f.familyID || e["default_exercise_id"] != f.dumbbellID || len(setLoads(e, 0)) != 2 {
		t.Errorf("after old-client edit: %v, want the family slot, its default and its loads kept", e)
	}
	if e["superset_id"] == nil || len(optionIDs(e)) == 0 || e["selected_exercise_id"] != f.dumbbellID {
		t.Errorf("family slot in a choice group: superset=%v options=%v selected=%v, want it grouped with options and its default selected",
			e["superset_id"], e["options"], e["selected_exercise_id"])
	}
}

func TestFamilySlots_SwitchingSlotKinds(t *testing.T) {
	f := setupFamilySlotFixture(t)
	slotID := f.createSlot(t, f.workoutID, f.token)

	// Another family drops the old default and exclusions, which belong to
	// the first family.
	if status, _ := f.do(t, "PUT", "/my-workouts/"+f.workoutID+"/exercises/"+slotID, f.token,
		fmt.Sprintf(`{"movement_name":"x","exercise_name":"x","family_id":%q}`, f.otherFamilyID)); status != http.StatusOK {
		t.Fatalf("change family: got %d", status)
	}
	e := f.detail(t, f.workoutID, f.token, slotID)
	if e["family_id"] != f.otherFamilyID || e["default_exercise_id"] != nil || len(e["excluded_exercise_ids"].([]any)) != 0 {
		t.Errorf("after family change: family=%v default=%v excluded=%v", e["family_id"], e["default_exercise_id"], e["excluded_exercise_ids"])
	}
	if got := optionIDs(e); !slices.Equal(got, []string{f.otherFamilyExerciseID}) {
		t.Errorf("options = %v, want the other family's version", got)
	}

	// A movement slot keeps the loads but no longer names a family.
	if status, _ := f.do(t, "PUT", "/my-workouts/"+f.workoutID+"/exercises/"+slotID, f.token,
		fmt.Sprintf(`{"movement_id":%q,"movement_name":"x","exercise_name":"x","slot_kind":"movement"}`, f.movementID)); status != http.StatusOK {
		t.Fatalf("to movement slot: got %d", status)
	}
	e = f.detail(t, f.workoutID, f.token, slotID)
	if e["slot_kind"] != "movement" || e["family_id"] != nil || len(setLoads(e, 0)) != 2 {
		t.Errorf("as movement slot: kind=%v family=%v loads=%v", e["slot_kind"], e["family_id"], setLoads(e, 0))
	}

	// A plain exercise loses all slot data.
	if status, _ := f.do(t, "PUT", "/my-workouts/"+f.workoutID+"/exercises/"+slotID, f.token,
		fmt.Sprintf(`{"movement_id":%q,"movement_name":"x","exercise_name":"Deadlift","slot_kind":"family","family_id":%q}`, f.movementID, f.familyID)); status != http.StatusOK {
		t.Fatalf("back to family slot: got %d", status)
	}
	if status, _ := f.do(t, "PUT", "/my-workouts/"+f.workoutID+"/exercises/"+slotID, f.token,
		`{"movement_name":"x","exercise_name":"Deadlift","slot_kind":"exercise"}`); status != http.StatusOK {
		t.Fatalf("to exercise: got %d", status)
	}
	e = f.detail(t, f.workoutID, f.token, slotID)
	if e["slot_kind"] != "exercise" || e["family_id"] != nil || e["options"] != nil || len(setLoads(e, 0)) != 0 {
		t.Errorf("as exercise: %v", e)
	}
}

func TestFamilySlots_LoggingASet(t *testing.T) {
	f := setupFamilySlotFixture(t)
	slotID := f.createSlot(t, f.workoutID, f.token)
	for name, extra := range map[string]string{
		"excluded version":       fmt.Sprintf(`,"chosen_exercise_id":%q`, f.kettlebellID),
		"another family":         fmt.Sprintf(`,"chosen_exercise_id":%q`, f.otherFamilyExerciseID),
		"another user's private": fmt.Sprintf(`,"chosen_exercise_id":%q`, f.theirsID),
		"deleted version":        fmt.Sprintf(`,"chosen_exercise_id":%q`, f.deletedID),
	} {
		if status := f.logSet(t, slotID, extra); status != http.StatusUnprocessableEntity {
			t.Errorf("%s: got %d, want 422", name, status)
		}
	}
	if status := f.logSet(t, slotID, fmt.Sprintf(`,"chosen_exercise_id":%q,"equipment_type":"machine"`, f.dumbbellID)); status != http.StatusCreated {
		t.Fatalf("chosen dumbbell: got %d, want 201", status)
	}
	var chosen, equipment string
	if err := f.pool.QueryRow(context.Background(),
		`SELECT chosen_exercise_id::text, equipment_type FROM set_logs WHERE exercise_id = $1`, slotID).Scan(&chosen, &equipment); err != nil {
		t.Fatal(err)
	}
	if chosen != f.dumbbellID || equipment != "dumbbell" {
		t.Errorf("logged %s / %s, want the dumbbell version and its equipment", chosen, equipment)
	}
}

func TestExerciseVariants_Create(t *testing.T) {
	f := setupFamilySlotFixture(t)

	status, v := f.do(t, "POST", "/exercises/"+f.barbellID+"/variants", f.token, `{"resistance_type":"weight","weight_type":"safety_bar","is_bilateral":false}`)
	if status != http.StatusCreated {
		t.Fatalf("user variant: got %d, want 201", status)
	}
	if v["name"] != f.familyName || v["movement_id"] != f.movementID || v["family_id"] != f.familyID || v["family_name"] != f.familyName ||
		v["is_custom"] != true || v["catalog_status"] != "private" || v["weight_type"] != "safety_bar" || v["is_bilateral"] != false {
		t.Errorf("user variant = %v, want a private safety bar version in the family", v)
	}

	status, v = f.do(t, "POST", "/exercises/"+f.mineID+"/variants", f.adminToken, `{"resistance_type":"weight","weight_type":"safety_bar"}`)
	if status != http.StatusNotFound {
		t.Errorf("admin variant of another user's private exercise: got %d, want 404", status)
	}
	status, v = f.do(t, "POST", "/exercises/"+f.barbellID+"/variants", f.adminToken, `{"resistance_type":"weight","weight_type":"safety_bar"}`)
	if status != http.StatusCreated {
		t.Fatalf("admin variant: got %d, want 201", status)
	}
	if v["is_custom"] != false || v["catalog_status"] != "approved" || v["family_id"] != f.familyID {
		t.Errorf("admin variant = %v, want an approved catalog version in the family", v)
	}

	// Equipment the family already has, visible to the caller, is a 409
	// naming it.
	for _, c := range []struct{ body, want string }{
		{`{"resistance_type":"weight","weight_type":"dumbbell"}`, f.dumbbellID},
		{`{"resistance_type":"weight","weight_type":"landmine"}`, f.mineID},
	} {
		status, out := f.do(t, "POST", "/exercises/"+f.barbellID+"/variants", f.token, c.body)
		if status != http.StatusConflict || out["exercise_id"] != c.want {
			t.Errorf("duplicate %s: got %d %v, want 409 naming %s", c.body, status, out, c.want)
		}
	}
	// Another user's private version does not block one of the caller's own.
	if status, _ := f.do(t, "POST", "/exercises/"+f.barbellID+"/variants", f.token, `{"resistance_type":"weight","weight_type":"ez_bar"}`); status != http.StatusCreated {
		t.Errorf("equipment only another user has: got %d, want 201", status)
	}
}

func TestExerciseVariants_Errors(t *testing.T) {
	f := setupFamilySlotFixture(t)
	for _, c := range []struct {
		name, id, token, body string
		want                  int
	}{
		{"no token", f.barbellID, "", `{"resistance_type":"weight","weight_type":"safety_bar"}`, http.StatusUnauthorized},
		{"no resistance type", f.barbellID, f.token, `{}`, http.StatusBadRequest},
		{"weight without weight type", f.barbellID, f.token, `{"resistance_type":"weight"}`, http.StatusBadRequest},
		{"unknown exercise", uuid.NewString(), f.token, `{"resistance_type":"machine"}`, http.StatusNotFound},
		{"another user's private", f.theirsID, f.token, `{"resistance_type":"machine"}`, http.StatusNotFound},
		{"deleted exercise", f.deletedID, f.token, `{"resistance_type":"machine"}`, http.StatusNotFound},
	} {
		if status, _ := f.do(t, "POST", "/exercises/"+c.id+"/variants", c.token, c.body); status != c.want {
			t.Errorf("%s: got %d, want %d", c.name, status, c.want)
		}
	}
}

func TestExerciseFamilies_List(t *testing.T) {
	f := setupFamilySlotFixture(t)
	if status, _ := f.do(t, "GET", "/exercise-families", "", ""); status != http.StatusUnauthorized {
		t.Errorf("no token: got %d, want 401", status)
	}
	if status, _ := f.do(t, "GET", "/exercise-families?movement_id=nope", f.token, ""); status != http.StatusBadRequest {
		t.Errorf("bad movement_id: got %d, want 400", status)
	}

	resp := doRequest(t, "GET", f.srvURL+"/levitate/v1/exercise-families?movement_id="+f.movementID, f.token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET: got %d, want 200", resp.StatusCode)
	}
	var families []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Versions []struct {
			ExerciseID    string `json:"exercise_id"`
			EquipmentType string `json:"equipment_type"`
		} `json:"versions"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&families); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, fam := range families {
		ids = append(ids, fam.ID)
		if fam.ID != f.familyID {
			continue
		}
		var versions []string
		for _, v := range fam.Versions {
			versions = append(versions, v.ExerciseID)
		}
		slices.Sort(versions)
		if want := sorted(f.barbellID, f.dumbbellID, f.kettlebellID, f.mineID); fam.Name != f.familyName || !slices.Equal(versions, want) {
			t.Errorf("family %s versions = %v, want %v", fam.Name, versions, want)
		}
	}
	if !slices.Contains(ids, f.familyID) || !slices.Contains(ids, f.otherFamilyID) || slices.Contains(ids, f.theirFamilyID) {
		t.Errorf("families = %v, want both catalog families and not another user's private one", ids)
	}
}

// ADR 042 Task 1: the unfiltered listing includes families with no movement,
// and ?movement_id= still filters.
func TestExerciseFamilies_ListIncludesMovementless(t *testing.T) {
	f := setupFamilySlotFixture(t)
	ctx := context.Background()
	loose, err := db.NewExerciseStore(f.pool).AdminCreate(ctx, f.adminID, "Loose Carry "+uuid.NewString()[:8], nil, "Carry", "set",
		nil, nil, strp("weight"), strp("kettlebell"), nil, nil, nil, "bilateral", nil, nil, nil, "", nil, "approved", nil)
	if err != nil {
		t.Fatalf("movement-less catalog exercise: %v", err)
	}
	looseFamilyID := *loose.FamilyID
	t.Cleanup(func() {
		f.pool.Exec(ctx, `DELETE FROM exercises WHERE family_id = $1`, looseFamilyID)
		f.pool.Exec(ctx, `DELETE FROM exercise_families WHERE id = $1`, looseFamilyID)
	})

	type family struct {
		ID           string  `json:"id"`
		MovementID   *string `json:"movement_id"`
		MovementName *string `json:"movement_name"`
		Versions     []struct {
			ExerciseID string `json:"exercise_id"`
		} `json:"versions"`
	}
	list := func(query string) map[string]family {
		t.Helper()
		resp := doRequest(t, "GET", f.srvURL+"/levitate/v1/exercise-families"+query, f.token, "")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %q: got %d, want 200", query, resp.StatusCode)
		}
		var families []family
		if err := json.NewDecoder(resp.Body).Decode(&families); err != nil {
			t.Fatal(err)
		}
		byID := map[string]family{}
		for _, fam := range families {
			byID[fam.ID] = fam
		}
		return byID
	}

	all := list("")
	got, ok := all[looseFamilyID]
	if !ok {
		t.Fatalf("unfiltered listing is missing the movement-less family %s", looseFamilyID)
	}
	if got.MovementID != nil || got.MovementName != nil {
		t.Errorf("movement-less family movement_id = %v, movement_name = %v, want both null", got.MovementID, got.MovementName)
	}
	if len(got.Versions) != 1 || got.Versions[0].ExerciseID != loose.ID {
		t.Errorf("movement-less family versions = %+v, want only %s", got.Versions, loose.ID)
	}
	if _, ok := all[f.familyID]; !ok {
		t.Errorf("unfiltered listing is missing the movement's family %s", f.familyID)
	}

	filtered := list("?movement_id=" + f.movementID)
	if _, ok := filtered[looseFamilyID]; ok {
		t.Errorf("?movement_id= listing includes the movement-less family")
	}
	if _, ok := filtered[f.familyID]; !ok {
		t.Errorf("?movement_id= listing is missing the movement's family %s", f.familyID)
	}
	for id, fam := range filtered {
		if fam.MovementID == nil || *fam.MovementID != f.movementID {
			t.Errorf("?movement_id= listing includes family %s on movement %v", id, fam.MovementID)
		}
	}
	if other := list("?movement_id=" + f.otherMovementID); len(other) != 0 {
		t.Errorf("listing for a movement with no families = %d families, want none", len(other))
	}
}

func TestExerciseFamilies_AdminPatch(t *testing.T) {
	f := setupFamilySlotFixture(t)
	path := "/admin/exercise-families/" + f.familyID
	body := fmt.Sprintf(`{"movement_id":%q,"notes":"Hips back."}`, f.otherMovementID)
	if status, _ := f.do(t, "PATCH", path, "", body); status != http.StatusUnauthorized {
		t.Errorf("no token: got %d, want 401", status)
	}
	if status, _ := f.do(t, "PATCH", path, f.token, body); status != http.StatusForbidden {
		t.Errorf("non-admin: got %d, want 403", status)
	}
	if status, _ := f.do(t, "PATCH", "/admin/exercise-families/"+uuid.NewString(), f.adminToken, body); status != http.StatusNotFound {
		t.Errorf("unknown family: got %d, want 404", status)
	}
	if status, _ := f.do(t, "PATCH", path, f.adminToken, `{"name":"  "}`); status != http.StatusBadRequest {
		t.Errorf("blank name: got %d, want 400", status)
	}

	status, fam := f.do(t, "PATCH", path, f.adminToken, body)
	if status != http.StatusOK {
		t.Fatalf("admin PATCH: got %d, want 200", status)
	}
	if fam["movement_id"] != f.otherMovementID || fam["notes"] != "Hips back." || fam["name"] != f.familyName {
		t.Errorf("patched family = %v", fam)
	}
	var moved int
	if err := f.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM exercises WHERE family_id = $1 AND movement_id = $2`, f.familyID, f.otherMovementID).Scan(&moved); err != nil {
		t.Fatal(err)
	}
	if moved != 6 {
		t.Errorf("%d of the family's 6 exercises moved with it", moved)
	}

	// Renaming onto another catalog family's name and movement collides.
	var otherName string
	if err := f.pool.QueryRow(context.Background(), `SELECT name FROM exercise_families WHERE id = $1`, f.otherFamilyID).Scan(&otherName); err != nil {
		t.Fatal(err)
	}
	status, out := f.do(t, "PATCH", path, f.adminToken, fmt.Sprintf(`{"name":%q,"movement_id":%q}`, otherName, f.movementID))
	if status != http.StatusConflict || out["family_id"] != f.otherFamilyID {
		t.Errorf("collision: got %d %v, want 409 naming %s", status, out, f.otherFamilyID)
	}
}

func TestExercises_ResponsesCarryFamily(t *testing.T) {
	f := setupFamilySlotFixture(t)
	resp := doRequest(t, "GET", f.srvURL+"/levitate/v1/my-exercises", f.token, "")
	defer resp.Body.Close()
	var mine []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&mine); err != nil {
		t.Fatal(err)
	}
	if len(mine) != 1 || mine[0]["family_id"] != f.familyID || mine[0]["family_name"] != f.familyName {
		t.Errorf("my exercises = %v, want the private version carrying its catalog family", mine)
	}
}
