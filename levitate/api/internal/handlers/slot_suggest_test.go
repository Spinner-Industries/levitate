package handlers_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"
)

// ADR 041 Task 5: Shuffle, and the suggestion following the client's local
// date.

func (f slotFixture) suggest(t *testing.T, slotID, token, query string) (int, map[string]any) {
	t.Helper()
	resp := doRequest(t, "GET", f.srvURL+"/levitate/v1/workout-exercises/"+slotID+"/suggest"+query, token, "")
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (f slotFixture) selectedOn(t *testing.T, slotID, date string) any {
	t.Helper()
	req, _ := http.NewRequest("GET", f.srvURL+"/levitate/v1/my-workouts/"+f.workoutID, nil)
	req.Header.Set("Authorization", "Bearer "+f.token)
	req.Header.Set("X-Local-Date", date)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var detail struct {
		Exercises []map[string]any `json:"exercises"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatal(err)
	}
	for _, e := range detail.Exercises {
		if e["id"] == slotID {
			return e["selected_exercise_id"]
		}
	}
	t.Fatalf("slot %s not in workout", slotID)
	return nil
}

func TestSlotSuggest_Shuffle(t *testing.T) {
	f := setupSlotFixture(t)
	slotID := f.createSlot(t) // default dumbbell, machine hidden

	if status, _ := f.suggest(t, slotID, "", ""); status != http.StatusUnauthorized {
		t.Errorf("no token: got %d, want 401", status)
	}
	if status, _ := f.suggest(t, slotID, f.token, "?exclude=nope"); status != http.StatusBadRequest {
		t.Errorf("bad exclude: got %d, want 400", status)
	}
	if status, _ := f.suggest(t, uuid.NewString(), f.token, ""); status != http.StatusNotFound {
		t.Errorf("unknown slot: got %d, want 404", status)
	}
	_, plain := f.postExercise(t, `{"movement_name":"x","exercise_name":"Plain"}`)
	if status, _ := f.suggest(t, plain["id"].(string), f.token, ""); status != http.StatusUnprocessableEntity {
		t.Errorf("plain exercise: got %d, want 422", status)
	}

	status, out := f.suggest(t, slotID, f.token, "")
	if status != http.StatusOK || out["selected_exercise_id"] != f.dumbbellID {
		t.Fatalf("no exclude: got %d %v, want 200 and the default", status, out)
	}
	// Each shuffle skips what was shown, never offers the hidden machine,
	// and starts over once every option was shown.
	shown := []string{f.dumbbellID}
	options := []string{f.barbellID, f.dumbbellID, f.mineID}
	for range 2 {
		query := "?exclude=" + shown[0]
		for _, id := range shown[1:] {
			query += "," + id
		}
		status, out := f.suggest(t, slotID, f.token, query)
		next, _ := out["selected_exercise_id"].(string)
		if status != http.StatusOK || slices.Contains(shown, next) || !slices.Contains(options, next) {
			t.Fatalf("shuffle after %v: got %d %v", shown, status, out)
		}
		if _, again := f.suggest(t, slotID, f.token, query); again["selected_exercise_id"] != next {
			t.Errorf("same exclude list: %v then %v", next, again["selected_exercise_id"])
		}
		shown = append(shown, next)
	}
	_, out = f.suggest(t, slotID, f.token, fmt.Sprintf("?exclude=%s,%s,%s", shown[0], shown[1], shown[2]))
	if next, _ := out["selected_exercise_id"].(string); !slices.Contains(options, next) {
		t.Errorf("after every option: got %v, want one of %v", out, options)
	}
}

func TestSlotSuggest_FollowsTheLocalDate(t *testing.T) {
	f := setupSlotFixture(t)
	slotID := f.createSlot(t)
	if status := f.putExercise(t, slotID, fmt.Sprintf(`{"movement_id":%q,"movement_name":"x","exercise_name":"x","default_exercise_id":null}`,
		f.movementID)); status != http.StatusOK {
		t.Fatalf("clear default: got %d", status)
	}
	if a, b := f.selectedOn(t, slotID, "2026-11-03"), f.selectedOn(t, slotID, "2026-11-03"); a != b {
		t.Errorf("same date: %v then %v", a, b)
	}
	seen := map[any]bool{}
	for day := 1; day <= 30; day++ {
		seen[f.selectedOn(t, slotID, fmt.Sprintf("2026-11-%02d", day))] = true
	}
	if len(seen) < 2 || seen[f.machineID] {
		t.Errorf("30 days suggested %v, want variety and never the hidden machine", seen)
	}
}
