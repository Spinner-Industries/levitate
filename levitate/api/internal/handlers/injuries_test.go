package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// insertHandlerTestExercise inserts a minimal workout + workout_exercise and returns the workout_exercise UUID.
// Registers a t.Cleanup to delete the parent workout (which cascade-deletes the exercise).
func insertHandlerTestExercise(t *testing.T, pool testutil.DBTX) string {
	t.Helper()
	var workoutID, id string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO workouts (name) VALUES ('Handler Test Workout') RETURNING id`,
	).Scan(&workoutID); err != nil {
		t.Fatalf("insertHandlerTestExercise (workout): %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM workouts WHERE id=$1`, workoutID)
	})
	sectionID := testWorkoutSectionID(t, pool, workoutID, "Main")
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO workout_exercises (workout_id, exercise_name, section_id) VALUES ($1, 'Handler Test Exercise', $2) RETURNING id`,
		workoutID, sectionID,
	).Scan(&id); err != nil {
		t.Fatalf("insertHandlerTestExercise (exercise): %v", err)
	}
	return id
}

// ── GET /reference/body-parts (public) ───────────────────────────────────────

func TestInjuries_ListBodyParts_Public(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/reference/body-parts", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /reference/body-parts: got %d, want 200", resp.StatusCode)
	}
	var parts []string
	if err := json.NewDecoder(resp.Body).Decode(&parts); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(parts) == 0 {
		t.Error("expected non-empty body_parts list")
	}
	found := false
	for _, p := range parts {
		if p == "knee" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected 'knee' in body-parts list, got %v", parts)
	}
}

// ── GET /reference/injury-types (public) ─────────────────────────────────────

func TestInjuries_ListInjuryTypes_Public(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/reference/injury-types", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /reference/injury-types: got %d, want 200", resp.StatusCode)
	}
	var types []string
	if err := json.NewDecoder(resp.Body).Decode(&types); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(types) == 0 {
		t.Error("expected non-empty injury_types list")
	}
	found := false
	for _, tp := range types {
		if tp == "strain" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected 'strain' in injury-types list, got %v", types)
	}
}

// ── GET /injuries ─────────────────────────────────────────────────────────────

func TestInjuries_List_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_pain_logs", "injuries", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/injuries", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /injuries: got %d, want 200", resp.StatusCode)
	}
	var injuries []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&injuries); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(injuries) != 0 {
		t.Errorf("expected empty list, got %d injuries", len(injuries))
	}
}

func TestInjuries_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/injuries", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /injuries without token: got %d, want 401", resp.StatusCode)
	}
}

// ── POST /injuries ────────────────────────────────────────────────────────────

func TestInjuries_Create(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_pain_logs", "injuries", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	body := `{"name":"Left knee strain","body_part":"knee","injury_type":"strain","notes":"hurts squatting"}`
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/injuries", token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /injuries: got %d, want 201", resp.StatusCode)
	}
	var inj map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&inj); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if inj["id"] == nil {
		t.Error("expected non-nil id")
	}
	if inj["name"] != "Left knee strain" {
		t.Errorf("name: got %q, want 'Left knee strain'", inj["name"])
	}
	if inj["body_part"] != "knee" {
		t.Errorf("body_part: got %q, want 'knee'", inj["body_part"])
	}
	if inj["injury_type"] != "strain" {
		t.Errorf("injury_type: got %q, want 'strain'", inj["injury_type"])
	}
}

func TestInjuries_Create_InvalidBodyPart(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_pain_logs", "injuries", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	body := `{"name":"Bad injury","body_part":"fingernail","injury_type":"strain"}`
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/injuries", token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /injuries invalid body_part: got %d, want 400", resp.StatusCode)
	}
}

func TestInjuries_Create_InvalidInjuryType(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_pain_logs", "injuries", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	body := `{"name":"Bad injury","body_part":"knee","injury_type":"papercut"}`
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/injuries", token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /injuries invalid injury_type: got %d, want 400", resp.StatusCode)
	}
}

func TestInjuries_Create_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	body := `{"name":"Knee","body_part":"knee","injury_type":"strain"}`
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/injuries", "", body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /injuries without token: got %d, want 401", resp.StatusCode)
	}
}

// ── PUT /injuries/{id} ────────────────────────────────────────────────────────

func TestInjuries_Update(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_pain_logs", "injuries", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/injuries", token,
		`{"name":"Shoulder","body_part":"shoulder","injury_type":"tendinitis"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create injury: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/injuries/"+id, token,
		`{"name":"Right shoulder","body_part":"shoulder","injury_type":"bursitis","notes":"updated"}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /injuries/%s: got %d, want 200", id, r2.StatusCode)
	}
	var updated map[string]any
	json.NewDecoder(r2.Body).Decode(&updated)
	if updated["name"] != "Right shoulder" {
		t.Errorf("name: got %q, want 'Right shoulder'", updated["name"])
	}
	if updated["injury_type"] != "bursitis" {
		t.Errorf("injury_type: got %q, want 'bursitis'", updated["injury_type"])
	}
}

func TestInjuries_Update_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_pain_logs", "injuries", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/injuries/00000000-0000-0000-0000-000000000000",
		token, `{"name":"X","body_part":"knee","injury_type":"strain"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT nonexistent injury: got %d, want 404", resp.StatusCode)
	}
}

func TestInjuries_Update_InvalidEnum(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_pain_logs", "injuries", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/injuries", token,
		`{"name":"Knee","body_part":"knee","injury_type":"strain"}`)
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/injuries/"+id, token,
		`{"name":"Knee","body_part":"notabodypart","injury_type":"strain"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT with invalid body_part: got %d, want 400", resp.StatusCode)
	}
}

func TestInjuries_Update_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/injuries/00000000-0000-0000-0000-000000000000",
		"", `{"name":"X","body_part":"knee","injury_type":"strain"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT without token: got %d, want 401", resp.StatusCode)
	}
}

// ── DELETE /injuries/{id} ─────────────────────────────────────────────────────

func TestInjuries_Delete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_pain_logs", "injuries", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/injuries", token,
		`{"name":"To delete","body_part":"ankle","injury_type":"sprain"}`)
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "DELETE", srv.URL+"/levitate/v1/injuries/"+id, token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /injuries/%s: got %d, want 204", id, r2.StatusCode)
	}

	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/injuries", token, "")
	defer r3.Body.Close()
	var injuries []map[string]any
	json.NewDecoder(r3.Body).Decode(&injuries)
	if len(injuries) != 0 {
		t.Errorf("expected 0 injuries after delete, got %d", len(injuries))
	}
}

func TestInjuries_Delete_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/injuries/00000000-0000-0000-0000-000000000000", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE without token: got %d, want 401", resp.StatusCode)
	}
}

// ── POST /exercise-pain-logs ──────────────────────────────────────────────────

func TestInjuries_LogPain(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_pain_logs", "injuries", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	exerciseID := insertHandlerTestExercise(t, pool)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/injuries", token,
		`{"name":"Hip flexor","body_part":"hip","injury_type":"strain"}`)
	defer r1.Body.Close()
	var inj map[string]any
	json.NewDecoder(r1.Body).Decode(&inj)
	injID := inj["id"].(string)

	body := fmt.Sprintf(`{"injury_id":%q,"exercise_id":%q,"pain_level":6,"notes":"felt tight"}`, injID, exerciseID)
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/exercise-pain-logs", token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /exercise-pain-logs: got %d, want 201", resp.StatusCode)
	}
	var log map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&log); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if log["id"] == nil {
		t.Error("expected non-nil id")
	}
	if int(log["pain_level"].(float64)) != 6 {
		t.Errorf("pain_level: got %v, want 6", log["pain_level"])
	}
}

// Regression for #756: pain logged against an exercise added mid-session. That
// exercise has no workout_exercises row, so the client sends an empty
// exercise_id; the endpoint used to reject it with 400 (and a real id would
// have hit the FK and 500'd), which the app showed as "Failed to log pain."
func TestInjuries_LogPain_EmptyExerciseID(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_pain_logs", "injuries", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/injuries", token,
		`{"name":"Shoulder","body_part":"shoulder","injury_type":"strain"}`)
	defer r1.Body.Close()
	var inj map[string]any
	json.NewDecoder(r1.Body).Decode(&inj)
	injID := inj["id"].(string)

	for _, tc := range []struct {
		name string
		body string
	}{
		{"empty exercise_id", fmt.Sprintf(`{"injury_id":%q,"exercise_id":"","pain_level":5}`, injID)},
		{"omitted exercise_id", fmt.Sprintf(`{"injury_id":%q,"pain_level":5}`, injID)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := doRequest(t, "POST", srv.URL+"/levitate/v1/exercise-pain-logs", token, tc.body)
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusCreated {
				t.Fatalf("POST /exercise-pain-logs: got %d, want 201", resp.StatusCode)
			}
			var log map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&log); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if log["id"] == nil {
				t.Error("expected non-nil id")
			}
			if int(log["pain_level"].(float64)) != 5 {
				t.Errorf("pain_level: got %v, want 5", log["pain_level"])
			}
		})
	}
}

func TestInjuries_LogPain_InvalidPainLevel(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_pain_logs", "injuries", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	body := `{"injury_id":"00000000-0000-0000-0000-000000000000","exercise_id":"00000000-0000-0000-0000-000000000001","pain_level":0}`
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/exercise-pain-logs", token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /exercise-pain-logs with pain_level=0: got %d, want 400", resp.StatusCode)
	}
}

func TestInjuries_LogPain_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	body := `{"injury_id":"00000000-0000-0000-0000-000000000000","exercise_id":"00000000-0000-0000-0000-000000000001","pain_level":5}`
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/exercise-pain-logs", "", body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /exercise-pain-logs without token: got %d, want 401", resp.StatusCode)
	}
}

// ── GET /injuries/{id}/pain-history ──────────────────────────────────────────

func TestInjuries_PainHistory(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_pain_logs", "injuries", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	exerciseID := insertHandlerTestExercise(t, pool)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/injuries", token,
		`{"name":"Wrist tendinitis","body_part":"wrist","injury_type":"tendinitis"}`)
	defer r1.Body.Close()
	var inj map[string]any
	json.NewDecoder(r1.Body).Decode(&inj)
	injID := inj["id"].(string)

	body := fmt.Sprintf(`{"injury_id":%q,"exercise_id":%q,"pain_level":4}`, injID, exerciseID)
	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/exercise-pain-logs", token, body)
	defer r2.Body.Close()

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/injuries/"+injID+"/pain-history", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /injuries/%s/pain-history: got %d, want 200", injID, resp.StatusCode)
	}
	var history []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&history); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(history) != 1 {
		t.Fatalf("expected 1 pain log, got %d", len(history))
	}
	if history[0]["exercise_name"] == nil {
		t.Error("expected exercise_name in pain history entry")
	}
}

func TestInjuries_PainHistory_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/injuries/00000000-0000-0000-0000-000000000000/pain-history", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /injuries/.../pain-history without token: got %d, want 401", resp.StatusCode)
	}
}

// ── GET /exercises/{id}/pain-history ─────────────────────────────────────────

func TestInjuries_ExercisePainHistory(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_pain_logs", "injuries", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	exerciseID := insertHandlerTestExercise(t, pool)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/injuries", token,
		`{"name":"Lower back strain","body_part":"lower_back","injury_type":"strain"}`)
	defer r1.Body.Close()
	var inj map[string]any
	json.NewDecoder(r1.Body).Decode(&inj)
	injID := inj["id"].(string)

	body := fmt.Sprintf(`{"injury_id":%q,"exercise_id":%q,"pain_level":7,"notes":"sharp"}`, injID, exerciseID)
	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/exercise-pain-logs", token, body)
	defer r2.Body.Close()

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/exercises/"+exerciseID+"/pain-history", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /exercises/%s/pain-history: got %d, want 200", exerciseID, resp.StatusCode)
	}
	var history []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&history); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(history) != 1 {
		t.Fatalf("expected 1 pain log, got %d", len(history))
	}
	if history[0]["injury_name"] == nil {
		t.Error("expected injury_name in exercise pain history entry")
	}
}

func TestInjuries_ExercisePainHistory_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/exercises/00000000-0000-0000-0000-000000000000/pain-history", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /exercises/.../pain-history without token: got %d, want 401", resp.StatusCode)
	}
}

// ── POST /injuries/{id}/suggestions ──────────────────────────────────────────

func TestInjuries_Suggestions_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/injuries/00000000-0000-0000-0000-000000000000/suggestions", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /injuries/.../suggestions without token: got %d, want 401", resp.StatusCode)
	}
}

func TestInjuries_Suggestions_NoBin(t *testing.T) {
	if os.Getenv("CLAUDE_BIN") != "" {
		t.Skip("CLAUDE_BIN is set — skipping no-bin test")
	}
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_pain_logs", "injuries", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/injuries", token,
		`{"name":"Knee","body_part":"knee","injury_type":"strain"}`)
	defer r1.Body.Close()
	var inj map[string]any
	json.NewDecoder(r1.Body).Decode(&inj)
	injID := inj["id"].(string)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/injuries/"+injID+"/suggestions", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("POST /injuries/.../suggestions without CLAUDE_BIN: got %d, want 503", resp.StatusCode)
	}
}

func TestInjuries_Suggestions_HappyPath(t *testing.T) {
	if os.Getenv("CLAUDE_BIN") == "" {
		t.Skip("CLAUDE_BIN not set — skipping live suggestions test")
	}

	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_pain_logs", "injuries", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/injuries", token,
		`{"name":"Left knee strain","body_part":"knee","injury_type":"strain","notes":"hurts during squats"}`)
	defer r1.Body.Close()
	var inj map[string]any
	json.NewDecoder(r1.Body).Decode(&inj)
	injID := inj["id"].(string)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/injuries/"+injID+"/suggestions", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /injuries/%s/suggestions: got %d, want 200", injID, resp.StatusCode)
	}
	var result map[string]any
	json.NewDecoder(resp.Body).Decode(&result)
	if result["suggestions"] == nil {
		t.Error("expected 'suggestions' key in response")
	}
}
