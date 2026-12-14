package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ADR 039 Task 2: authoring movement slots, their options and default
// selection on workout detail, and logging a slot set.

type slotFixture struct {
	pool                           *pgxpool.Pool
	srvURL, token, userID          string
	workoutID                      string
	movementID, movementName       string
	otherMovementID                string
	barbellID, dumbbellID          string
	machineID, mineID              string
	deletedID, pendingID           string
	othersPrivateID, otherMoveExID string
}

func setupSlotFixture(t *testing.T) slotFixture {
	t.Helper()
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "set_logs", "workout_logs", "workout_exercise_sets", "workout_exercises", "workout_supersets", "workouts", "users")
	ctx := context.Background()
	f := slotFixture{pool: pool, srvURL: srv.URL}
	f.userID = testutil.User(t, pool)
	otherUserID := testutil.User(t, pool)
	f.token = testutil.SignedToken(t, f.userID, testSecret)
	f.workoutID = createTestWorkout(t, pool, f.userID, "Slot Workout WRKT")

	suffix := uuid.NewString()[:8]
	f.movementName = "Slot Bench " + suffix
	for _, m := range []struct {
		id   *string
		name string
	}{{&f.movementID, f.movementName}, {&f.otherMovementID, "Slot Squat " + suffix}} {
		if err := pool.QueryRow(ctx, `INSERT INTO movements (name) VALUES ($1) RETURNING id`, m.name).Scan(m.id); err != nil {
			t.Fatalf("movement: %v", err)
		}
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM exercises WHERE movement_id = ANY($1::uuid[])`, []string{f.movementID, f.otherMovementID})
		pool.Exec(ctx, `DELETE FROM movements WHERE id = ANY($1::uuid[])`, []string{f.movementID, f.otherMovementID})
	})
	for _, ex := range []struct {
		id                     *string
		movementID, name       string
		resistance, weightType *string
		isCustom               bool
		status                 string
		createdBy              *string
		deleted                bool
	}{
		{&f.barbellID, f.movementID, "Barbell " + f.movementName, strp("weight"), strp("barbell"), false, "approved", nil, false},
		{&f.dumbbellID, f.movementID, "Dumbbell " + f.movementName, strp("weight"), strp("dumbbell"), false, "approved", nil, false},
		{&f.machineID, f.movementID, "Machine " + f.movementName, strp("machine"), nil, false, "approved", nil, false},
		{&f.mineID, f.movementID, "My " + f.movementName, strp("weight"), strp("kettlebell"), true, "private", &f.userID, false},
		{&f.deletedID, f.movementID, "Deleted " + f.movementName, strp("weight"), strp("barbell"), false, "approved", nil, true},
		{&f.pendingID, f.movementID, "Pending " + f.movementName, strp("weight"), strp("barbell"), true, "pending", &otherUserID, false},
		{&f.othersPrivateID, f.movementID, "Their " + f.movementName, strp("weight"), strp("barbell"), true, "private", &otherUserID, false},
		{&f.otherMoveExID, f.otherMovementID, "Barbell Slot Squat " + suffix, strp("weight"), strp("barbell"), false, "approved", nil, false},
	} {
		if err := pool.QueryRow(ctx, `
			INSERT INTO exercises (name, movement_id, resistance_type, weight_type, is_custom, catalog_status, created_by, deleted_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, CASE WHEN $8 THEN now() END) RETURNING id`,
			ex.name, ex.movementID, ex.resistance, ex.weightType, ex.isCustom, ex.status, ex.createdBy, ex.deleted,
		).Scan(ex.id); err != nil {
			t.Fatalf("exercise %s: %v", ex.name, err)
		}
	}
	return f
}

func strp(v string) *string { return &v }

func (f slotFixture) slotBody(extra string) string {
	return fmt.Sprintf(`{"movement_id":%q,"movement_name":%q,"exercise_name":"Anything","slot_kind":"movement"%s}`,
		f.movementID, f.movementName, extra)
}

func (f slotFixture) postExercise(t *testing.T, body string) (int, map[string]any) {
	t.Helper()
	resp := doRequest(t, "POST", f.srvURL+"/levitate/v1/my-workouts/"+f.workoutID+"/exercises", f.token, body)
	defer resp.Body.Close()
	var out map[string]any
	if resp.StatusCode < 300 {
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	return resp.StatusCode, out
}

func (f slotFixture) putExercise(t *testing.T, exerciseID, body string) int {
	t.Helper()
	resp := doRequest(t, "PUT", f.srvURL+"/levitate/v1/my-workouts/"+f.workoutID+"/exercises/"+exerciseID, f.token, body)
	resp.Body.Close()
	return resp.StatusCode
}

// createSlot adds the standard slot: default dumbbell, machine hidden, two
// working sets loaded for barbell and dumbbell.
func (f slotFixture) createSlot(t *testing.T) string {
	t.Helper()
	status, ex := f.postExercise(t, f.slotBody(fmt.Sprintf(`,"default_exercise_id":%q,"excluded_exercise_ids":[%q],"sets":[
		{"set_index":0,"set_type":"working","reps_lo":8,"reps_hi":8,"loads":[{"equipment_type":"barbell","target_weight":135},{"equipment_type":"dumbbell","target_weight":50}]},
		{"set_index":1,"set_type":"working","reps_lo":8,"reps_hi":8,"loads":[{"equipment_type":"barbell","target_weight":145},{"equipment_type":"dumbbell","target_weight":55}]}
	]`, f.dumbbellID, f.machineID)))
	if status != http.StatusCreated {
		t.Fatalf("create slot: got %d, want 201", status)
	}
	return ex["id"].(string)
}

func (f slotFixture) slotDetail(t *testing.T, exerciseID string) map[string]any {
	t.Helper()
	resp := doRequest(t, "GET", f.srvURL+"/levitate/v1/my-workouts/"+f.workoutID, f.token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET workout: got %d", resp.StatusCode)
	}
	var detail struct {
		Exercises []map[string]any `json:"exercises"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, e := range detail.Exercises {
		if e["id"] == exerciseID {
			return e
		}
	}
	t.Fatalf("exercise %s not in workout", exerciseID)
	return nil
}

func optionIDs(e map[string]any) []string {
	var ids []string
	for _, o := range e["options"].([]any) {
		ids = append(ids, o.(map[string]any)["exercise_id"].(string))
	}
	return ids
}

func setLoads(e map[string]any, i int) []any {
	return e["sets"].([]any)[i].(map[string]any)["loads"].([]any)
}

func (f slotFixture) logSet(t *testing.T, exerciseID, extra string) int {
	t.Helper()
	resp := doRequest(t, "POST", f.srvURL+"/levitate/v1/workout-logs", f.token, fmt.Sprintf(`{
		"workout_id":%q,"session_mode":"youLead","duration_seconds":600,
		"sets":[{"exercise_id":%q,"movement_name":"Bench","set_number":1,"weight":50,"weight_unit":"lb","reps":8%s}]
	}`, f.workoutID, exerciseID, extra))
	resp.Body.Close()
	return resp.StatusCode
}

func TestMovementSlots_CreateReturnsSlotWithLoads(t *testing.T) {
	f := setupSlotFixture(t)
	status, ex := f.postExercise(t, f.slotBody(fmt.Sprintf(`,"default_exercise_id":%q,"excluded_exercise_ids":[%q],"resistance_type":"weight","sets":[
		{"set_index":0,"set_type":"working","reps_lo":8,"target_weight":100,"loads":[{"equipment_type":"barbell","target_weight":135},{"equipment_type":"dumbbell","target_weight":22.5,"target_weight_unit":"kg"}]}
	]`, f.dumbbellID, f.machineID)))
	if status != http.StatusCreated {
		t.Fatalf("POST: got %d, want 201", status)
	}
	if ex["slot_kind"] != "movement" || ex["default_exercise_id"] != f.dumbbellID {
		t.Errorf("slot_kind=%v default=%v, want movement and dumbbell", ex["slot_kind"], ex["default_exercise_id"])
	}
	if ex["exercise_name"] != f.movementName || ex["resistance_type"] != nil {
		t.Errorf("exercise_name=%v resistance_type=%v, want the movement name and no equipment", ex["exercise_name"], ex["resistance_type"])
	}
	if got := ex["excluded_exercise_ids"].([]any); len(got) != 1 || got[0] != f.machineID {
		t.Errorf("excluded = %v, want [machine]", got)
	}
	set := ex["sets"].([]any)[0].(map[string]any)
	if set["target_weight"] != nil {
		t.Errorf("slot set target_weight = %v, want null", set["target_weight"])
	}
	loads := set["loads"].([]any)
	if len(loads) != 2 || loads[0].(map[string]any)["target_weight_unit"] != "lb" || loads[1].(map[string]any)["target_weight"] != 22.5 {
		t.Errorf("loads = %v, want barbell 135 lb and dumbbell 22.5 kg", loads)
	}
}

func TestMovementSlots_CreateRequiresAuth(t *testing.T) {
	f := setupSlotFixture(t)
	resp := doRequest(t, "POST", f.srvURL+"/levitate/v1/my-workouts/"+f.workoutID+"/exercises", "", f.slotBody(""))
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("got %d, want 401", resp.StatusCode)
	}
}

func TestMovementSlots_DetailOptionsAndSelection(t *testing.T) {
	f := setupSlotFixture(t)
	slotID := f.createSlot(t)

	e := f.slotDetail(t, slotID)
	// Deleted, unapproved, another user's private and excluded exercises are
	// left out; the requesting user's private one is in. Ordered by name.
	if got, want := optionIDs(e), []string{f.barbellID, f.dumbbellID, f.mineID}; !slices.Equal(got, want) {
		t.Errorf("options = %v, want %v", got, want)
	}
	opt := e["options"].([]any)[1].(map[string]any)
	if opt["equipment_type"] != "dumbbell" || opt["is_custom"] != false {
		t.Errorf("dumbbell option = %v", opt)
	}
	if e["selected_exercise_id"] != f.dumbbellID {
		t.Errorf("never logged: selected = %v, want the default dumbbell", e["selected_exercise_id"])
	}
	if len(setLoads(e, 1)) != 2 {
		t.Errorf("set 1 loads = %v, want two", setLoads(e, 1))
	}

	// The default wins over the exercise logged last time (ADR 041).
	if status := f.logSet(t, slotID, fmt.Sprintf(`,"chosen_exercise_id":%q`, f.barbellID)); status != http.StatusCreated {
		t.Fatalf("log barbell: got %d", status)
	}
	if got := f.slotDetail(t, slotID)["selected_exercise_id"]; got != f.dumbbellID {
		t.Errorf("after barbell log: selected = %v, want the default dumbbell", got)
	}

	if status := f.putExercise(t, slotID, fmt.Sprintf(`{"movement_id":%q,"movement_name":"x","exercise_name":"x","default_exercise_id":null}`,
		f.movementID)); status != http.StatusOK {
		t.Fatalf("clear default: got %d", status)
	}
	// With no default, a random option that holds between reads.
	e = f.slotDetail(t, slotID)
	selected, _ := e["selected_exercise_id"].(string)
	if e["default_exercise_id"] != nil || !slices.Contains(optionIDs(e), selected) {
		t.Errorf("no default: default=%v selected=%v, want null and one of the options %v", e["default_exercise_id"], selected, optionIDs(e))
	}
	if again := f.slotDetail(t, slotID)["selected_exercise_id"]; again != selected {
		t.Errorf("second read: selected = %v, want %v again", again, selected)
	}
}

func TestMovementSlots_ValidationRules(t *testing.T) {
	f := setupSlotFixture(t)
	ctx := context.Background()
	loads := `,"sets":[{"set_index":0,"reps_lo":8,"loads":[{"equipment_type":"barbell","target_weight":135}]}]`
	cases := map[string]string{
		"no movement":                 `{"movement_name":"x","exercise_name":"x","slot_kind":"movement"}`,
		"not a set exercise":          f.slotBody(`,"exercise_type":"timer"`),
		"alternatives":                f.slotBody(fmt.Sprintf(`,"alternatives":[{"movement_id":%q,"movement_name":"Squat","sort_order":0}]`, f.otherMovementID)),
		"default of another movement": f.slotBody(fmt.Sprintf(`,"default_exercise_id":%q`, f.otherMoveExID)),
		"exclusion of another move":   f.slotBody(fmt.Sprintf(`,"excluded_exercise_ids":[%q]`, f.otherMoveExID)),
		"exclusion not a uuid":        f.slotBody(`,"excluded_exercise_ids":["nope"]`),
		"unknown slot_kind":           `{"movement_name":"x","exercise_name":"x","slot_kind":"group"}`,
		"loads on a plain exercise":   fmt.Sprintf(`{"movement_name":"x","exercise_name":"Plain"%s}`, loads),
		"default on a plain exercise": fmt.Sprintf(`{"movement_name":"x","exercise_name":"Plain","default_exercise_id":%q}`, f.barbellID),
		"invalid load":                f.slotBody(`,"sets":[{"set_index":0,"loads":[{"equipment_type":"barbell","target_weight":0}]}]`),
	}
	for name, body := range cases {
		if status, _ := f.postExercise(t, body); status != http.StatusUnprocessableEntity {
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

	// A stored slot rejects alternatives from the other endpoints.
	slotID := f.createSlot(t)
	_, plain := f.postExercise(t, `{"movement_name":"x","exercise_name":"Plain"}`)
	resp := doRequest(t, "PUT", f.srvURL+"/levitate/v1/my-workouts/"+f.workoutID+"/exercises/"+slotID+"/alternatives", f.token,
		fmt.Sprintf(`{"alternatives":[{"movement_id":%q,"movement_name":"Squat","sort_order":0}]}`, f.otherMovementID))
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("alternatives on a slot: got %d, want 422", resp.StatusCode)
	}
	resp = putExerciseSets(t, f.srvURL, f.token, f.workoutID, plain["id"].(string), `{"sets":[{"set_index":0,"loads":[{"equipment_type":"barbell","target_weight":135}]}]}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("loads on a plain exercise's sets: got %d, want 422", resp.StatusCode)
	}
}

func (f slotFixture) createChoice(t *testing.T, exerciseIDs ...string) (int, map[string]any) {
	t.Helper()
	ids, _ := json.Marshal(exerciseIDs)
	resp := doRequest(t, "POST", f.srvURL+"/levitate/v1/my-workouts/"+f.workoutID+"/supersets/with-exercises", f.token,
		fmt.Sprintf(`{"name":"Pick","group_kind":"choice","rounds":3,"exercise_ids":%s}`, ids))
	defer resp.Body.Close()
	var out map[string]any
	if resp.StatusCode < 300 {
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	return resp.StatusCode, out
}

// assertChoiceMember checks exerciseID sits in a choose-one group and, being
// a slot, still carries its options and selection like a standalone slot.
func (f slotFixture) assertChoiceMember(t *testing.T, label, exerciseID string) string {
	t.Helper()
	e := f.slotDetail(t, exerciseID)
	groupID, _ := e["superset_id"].(string)
	if groupID == "" || e["slot_kind"] != "movement" {
		t.Fatalf("%s: superset=%v slot_kind=%v, want a movement slot in a group", label, e["superset_id"], e["slot_kind"])
	}
	var kind string
	var rounds int
	if err := f.pool.QueryRow(context.Background(), `SELECT group_kind, rounds FROM workout_supersets WHERE id = $1`, groupID).Scan(&kind, &rounds); err != nil {
		t.Fatal(err)
	}
	if kind != "choice" || rounds != 1 {
		t.Errorf("%s: group %s rounds %d, want choice with 1 round", label, kind, rounds)
	}
	if got, want := optionIDs(e), []string{f.barbellID, f.dumbbellID, f.mineID}; !slices.Equal(got, want) {
		t.Errorf("%s: options = %v, want %v", label, got, want)
	}
	if e["selected_exercise_id"] != f.dumbbellID {
		t.Errorf("%s: selected = %v, want the default dumbbell", label, e["selected_exercise_id"])
	}
	return groupID
}

func TestMovementSlots_InChoiceGroups(t *testing.T) {
	f := setupSlotFixture(t)

	// Any Bench or Any Bench: a choice of two slots.
	first, second := f.createSlot(t), f.createSlot(t)
	if status, _ := f.createChoice(t, first, second); status != http.StatusCreated {
		t.Fatalf("choice of two slots: got %d, want 201", status)
	}
	f.assertChoiceMember(t, "two slots", first)
	f.assertChoiceMember(t, "two slots", second)

	// Any Bench or a plain exercise.
	mixed := f.createSlot(t)
	_, plain := f.postExercise(t, `{"movement_name":"x","exercise_name":"Barbell Hip Thrust"}`)
	if status, _ := f.createChoice(t, mixed, plain["id"].(string)); status != http.StatusCreated {
		t.Fatalf("choice of a slot and an exercise: got %d, want 201", status)
	}
	groupID := f.assertChoiceMember(t, "slot and exercise", mixed)

	// A new slot added straight into an existing choice group.
	status, added := f.postExercise(t, f.slotBody(fmt.Sprintf(`,"superset_id":%q,"default_exercise_id":%q,"excluded_exercise_ids":[%q]`, groupID, f.dumbbellID, f.machineID)))
	if status != http.StatusCreated {
		t.Fatalf("slot into an existing choice group: got %d, want 201", status)
	}
	if got := f.assertChoiceMember(t, "added slot", added["id"].(string)); got != groupID {
		t.Errorf("added slot group = %s, want %s", got, groupID)
	}

	// A superset holding a slot switched to Choose one.
	switched := f.createSlot(t)
	_, other := f.postExercise(t, `{"movement_name":"x","exercise_name":"Row"}`)
	resp := doRequest(t, "POST", f.srvURL+"/levitate/v1/my-workouts/"+f.workoutID+"/supersets/with-exercises", f.token,
		fmt.Sprintf(`{"name":"Pair","group_kind":"superset","rounds":3,"exercise_ids":[%q,%q]}`, switched, other["id"]))
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("superset: got %d, want 201", resp.StatusCode)
	}
	supersetID := f.slotDetail(t, switched)["superset_id"].(string)
	resp = doRequest(t, "PUT", f.srvURL+"/levitate/v1/my-workouts/"+f.workoutID+"/supersets/"+supersetID, f.token, `{"name":"Pair","group_kind":"choice","rounds":3}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("switch to choice: got %d, want 200", resp.StatusCode)
	}
	f.assertChoiceMember(t, "switched", switched)

	// The other choice rules still hold for a slot member.
	lone := f.createSlot(t)
	if status, _ := f.createChoice(t, lone); status != http.StatusBadRequest {
		t.Errorf("choice of one slot: got %d, want 400", status)
	}
	optional := f.createSlot(t)
	if status := f.putExercise(t, optional, fmt.Sprintf(`{"movement_id":%q,"movement_name":"x","exercise_name":"x","is_optional":true}`, f.movementID)); status != http.StatusOK {
		t.Fatalf("make slot optional: got %d", status)
	}
	if status, _ := f.createChoice(t, optional, lone); status < 400 {
		t.Errorf("choice with an optional slot: got %d, want an error", status)
	}
}

func TestMovementSlots_LoggingAChoiceGroupSlot(t *testing.T) {
	f := setupSlotFixture(t)
	slotID := f.createSlot(t)
	_, plain := f.postExercise(t, `{"movement_name":"x","exercise_name":"Barbell Hip Thrust"}`)
	if status, _ := f.createChoice(t, slotID, plain["id"].(string)); status != http.StatusCreated {
		t.Fatalf("choice: got %d, want 201", status)
	}

	for name, extra := range map[string]string{
		"excluded exercise": fmt.Sprintf(`,"chosen_exercise_id":%q`, f.machineID),
		"another movement":  fmt.Sprintf(`,"chosen_exercise_id":%q`, f.otherMoveExID),
	} {
		if status := f.logSet(t, slotID, extra); status != http.StatusUnprocessableEntity {
			t.Errorf("%s: got %d, want 422", name, status)
		}
	}
	if status := f.logSet(t, slotID, fmt.Sprintf(`,"chosen_exercise_id":%q`, f.barbellID)); status != http.StatusCreated {
		t.Fatalf("chosen barbell: got %d, want 201", status)
	}
	var name, chosen, equipment string
	if err := f.pool.QueryRow(context.Background(),
		`SELECT movement_name, chosen_exercise_id::text, equipment_type FROM set_logs WHERE exercise_id = $1`, slotID,
	).Scan(&name, &chosen, &equipment); err != nil {
		t.Fatal(err)
	}
	if name != "Barbell "+f.movementName || chosen != f.barbellID || equipment != "barbell" {
		t.Errorf("set_log = %s|%s|%s, want the barbell choice", name, chosen, equipment)
	}
}

func TestMovementSlots_OldClientEditKeepsSlotAndLoads(t *testing.T) {
	f := setupSlotFixture(t)
	slotID := f.createSlot(t)

	// An old build knows nothing of slot fields or loads, and adds a set.
	if status := f.putExercise(t, slotID, fmt.Sprintf(`{"movement_id":%q,"movement_name":%q,"exercise_name":%q,"exercise_type":"set","sets":[
		{"set_index":0,"set_type":"working","reps_lo":10,"reps_hi":10},
		{"set_index":1,"set_type":"working","reps_lo":10,"reps_hi":10},
		{"set_index":2,"set_type":"working","reps_lo":10,"reps_hi":10}
	]}`, f.movementID, f.movementName, f.movementName)); status != http.StatusOK {
		t.Fatalf("old-client PUT: got %d, want 200", status)
	}
	e := f.slotDetail(t, slotID)
	if e["slot_kind"] != "movement" || e["default_exercise_id"] != f.dumbbellID {
		t.Errorf("slot_kind=%v default=%v, want the slot kept with its default", e["slot_kind"], e["default_exercise_id"])
	}
	if got := e["excluded_exercise_ids"].([]any); len(got) != 1 || got[0] != f.machineID {
		t.Errorf("excluded = %v, want [machine] kept", got)
	}
	for i, want := range []float64{135, 145, 145} {
		loads := setLoads(e, i)
		if len(loads) != 2 || loads[0].(map[string]any)["target_weight"] != want {
			t.Errorf("set %d loads = %v, want barbell %v (an added set copies the last working set)", i, loads, want)
		}
	}

	// An explicit [] clears a set's loads.
	resp := putExerciseSets(t, f.srvURL, f.token, f.workoutID, slotID, `{"sets":[{"set_index":0,"set_type":"working","reps_lo":8,"loads":[]}]}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("clear loads: got %d", resp.StatusCode)
	}
	if loads := setLoads(f.slotDetail(t, slotID), 0); len(loads) != 0 {
		t.Errorf("loads after [] = %v, want none", loads)
	}
}

func TestMovementSlots_SetBackToExerciseClearsSlotData(t *testing.T) {
	f := setupSlotFixture(t)
	slotID := f.createSlot(t)
	if status := f.putExercise(t, slotID, fmt.Sprintf(`{"movement_id":%q,"movement_name":"x","exercise_name":"Bench","slot_kind":"exercise"}`,
		f.movementID)); status != http.StatusOK {
		t.Fatalf("PUT: got %d", status)
	}
	e := f.slotDetail(t, slotID)
	if e["slot_kind"] != "exercise" || e["default_exercise_id"] != nil || len(e["excluded_exercise_ids"].([]any)) != 0 || len(setLoads(e, 0)) != 0 {
		t.Errorf("after demotion: %v", e)
	}
}

func TestMovementSlots_LoggingASlotSet(t *testing.T) {
	f := setupSlotFixture(t)
	slotID := f.createSlot(t)

	for name, extra := range map[string]string{
		"excluded exercise":      fmt.Sprintf(`,"chosen_exercise_id":%q`, f.machineID),
		"another movement":       fmt.Sprintf(`,"chosen_exercise_id":%q`, f.otherMoveExID),
		"another user's private": fmt.Sprintf(`,"chosen_exercise_id":%q`, f.othersPrivateID),
		"not a uuid":             `,"chosen_exercise_id":"barbell"`,
	} {
		if status := f.logSet(t, slotID, extra); status != http.StatusUnprocessableEntity {
			t.Errorf("%s: got %d, want 422", name, status)
		}
	}

	// The server fills equipment and name from the choice, not the client.
	if status := f.logSet(t, slotID, fmt.Sprintf(`,"chosen_exercise_id":%q,"equipment_type":"machine"`, f.dumbbellID)); status != http.StatusCreated {
		t.Fatalf("chosen dumbbell: got %d, want 201", status)
	}
	// An old client sends no choice; the set is accepted with no equipment.
	if status := f.logSet(t, slotID, ""); status != http.StatusCreated {
		t.Fatalf("old client: got %d, want 201", status)
	}
	rows, err := f.pool.Query(context.Background(),
		`SELECT movement_name, chosen_exercise_id::text, equipment_type FROM set_logs WHERE exercise_id = $1 ORDER BY created_at`, slotID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var name string
		var chosen, equipment *string
		if err := rows.Scan(&name, &chosen, &equipment); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%s|%v|%v", name, deref(chosen), deref(equipment)))
	}
	want := []string{
		fmt.Sprintf("Dumbbell %s|%s|dumbbell", f.movementName, f.dumbbellID),
		"Bench|<nil>|<nil>",
	}
	if !slices.Equal(got, want) {
		t.Errorf("set_logs = %v, want %v", got, want)
	}
}

func deref(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}
