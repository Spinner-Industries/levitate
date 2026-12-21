package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestWorkoutSections_LifecycleAndReorder(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Section lifecycle WRKT")
	baseURL := srv.URL + "/levitate/v1/my-workouts/" + workoutID + "/sections"

	resp := doRequest(t, "POST", baseURL, token, `{"name":"Strength"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create section: got %d, want 201", resp.StatusCode)
	}
	var created map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	sectionID := created["id"].(string)

	resp = doRequest(t, "PUT", baseURL+"/"+sectionID, token, `{"name":"Power"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update section: got %d, want 200", resp.StatusCode)
	}

	rows, err := pool.Query(context.Background(), `SELECT id FROM workout_sections WHERE workout_id=$1 ORDER BY sort_order, id`, workoutID)
	if err != nil {
		t.Fatalf("query sections: %v", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan section: %v", err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, want := range [][]string{{ids[1], ids[2], ids[3], ids[0]}, {ids[0], ids[1], ids[2], ids[3]}} {
		body, _ := json.Marshal(map[string]any{"section_ids": want})
		resp = doRequest(t, "PUT", baseURL+"/reorder", token, string(body))
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("reorder sections: got %d, want 200", resp.StatusCode)
		}
	}

	resp = doRequest(t, "DELETE", baseURL+"/"+sectionID, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete section: got %d, want 204", resp.StatusCode)
	}
}

func TestWorkoutSections_CreateAndUpdate_IsOptional(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Optional Section WRKT")
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/sections", token, `{"name":"Optional","is_optional":true}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST: got %d", resp.StatusCode)
	}
	var section map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&section); err != nil {
		t.Fatal(err)
	}
	if section["is_optional"] != true {
		t.Fatalf("created is_optional=%v", section["is_optional"])
	}
	resp2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-workouts/"+workoutID+"/sections/"+section["id"].(string), token, `{"name":"Optional Updated","is_optional":true}`)
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("PUT: got %d", resp2.StatusCode)
	}
	if err := json.NewDecoder(resp2.Body).Decode(&section); err != nil {
		t.Fatal(err)
	}
	if section["is_optional"] != true {
		t.Fatalf("updated is_optional=%v", section["is_optional"])
	}
}

func TestWorkoutSections_GoldenPathRegression(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	requestJSON := func(method, path, body string, want int, target any) {
		t.Helper()
		resp := doRequest(t, method, srv.URL+"/levitate/v1"+path, token, body)
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("%s %s: got %d, want %d", method, path, resp.StatusCode, want)
		}
		if target != nil {
			if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
				t.Fatalf("decode %s %s: %v", method, path, err)
			}
		}
	}

	var workout map[string]any
	requestJSON("POST", "/my-workouts", `{"name":"Section golden path WRKT","workout_type":"personalized","default_session_mode":"youLead","default_rest_duration":60}`, http.StatusCreated, &workout)
	workoutID := workout["id"].(string)
	workoutPath := "/my-workouts/" + workoutID

	var detail map[string]any
	requestJSON("GET", workoutPath, "", http.StatusOK, &detail)
	sections := detail["sections"].([]any)
	if len(sections) != 3 {
		t.Fatalf("default sections: got %d, want 3", len(sections))
	}
	sectionIDs := map[string]string{}
	for i, want := range []string{"Warmup", "Main", "Cooldown"} {
		section := sections[i].(map[string]any)
		if section["name"] != want || section["sort_order"] != float64(i) {
			t.Errorf("default section[%d] = (%v, %v), want (%s, %d)", i, section["name"], section["sort_order"], want, i)
		}
		sectionIDs[want] = section["id"].(string)
	}

	var custom map[string]any
	requestJSON("POST", workoutPath+"/sections", `{"name":"Strength"}`, http.StatusCreated, &custom)
	customID := custom["id"].(string)
	if custom["is_optional"] != false {
		t.Errorf("created section is_optional = %v, want false", custom["is_optional"])
	}
	var customExercise map[string]any
	requestJSON("POST", workoutPath+"/exercises", fmt.Sprintf(`{"exercise_name":"Deadlift","exercise_type":"set","section_id":%q}`, customID), http.StatusCreated, &customExercise)
	requestJSON("PUT", workoutPath+"/sections/"+customID, `{"name":"Power"}`, http.StatusOK, &custom)
	if custom["name"] != "Power" {
		t.Errorf("renamed section = %v, want Power", custom["name"])
	}
	if custom["is_optional"] != false {
		t.Errorf("updated section is_optional = %v, want false", custom["is_optional"])
	}

	reorderedIDs := []string{sectionIDs["Warmup"], customID, sectionIDs["Main"], sectionIDs["Cooldown"]}
	reorderBody, err := json.Marshal(map[string]any{"section_ids": reorderedIDs})
	if err != nil {
		t.Fatalf("marshal reorder: %v", err)
	}
	var reordered []map[string]any
	requestJSON("PUT", workoutPath+"/sections/reorder", string(reorderBody), http.StatusOK, &reordered)
	for i, id := range reorderedIDs {
		if reordered[i]["id"] != id || reordered[i]["sort_order"] != float64(i) {
			t.Errorf("reordered section[%d] = (%v, %v), want (%s, %d)", i, reordered[i]["id"], reordered[i]["sort_order"], id, i)
		}
	}

	requestJSON("DELETE", workoutPath+"/sections/"+customID, "", http.StatusConflict, nil)
	requestJSON("DELETE", workoutPath+"/sections/"+customID+"?contents=keep", "", http.StatusBadRequest, nil)
	requestJSON("DELETE", workoutPath+"/sections/"+customID+"?contents=delete", "", http.StatusNoContent, nil)
	requestJSON("DELETE", workoutPath+"/exercises/"+customExercise["id"].(string), "", http.StatusNotFound, nil)

	for _, fixture := range []struct{ name, section string }{
		{"Warmup Squat", "Warmup"},
		{"Bench Press", "Main"},
		{"Cooldown Stretch", "Cooldown"},
	} {
		var exercise map[string]any
		body := fmt.Sprintf(`{"exercise_name":%q,"exercise_type":"set","section_id":%q}`, fixture.name, sectionIDs[fixture.section])
		requestJSON("POST", workoutPath+"/exercises", body, http.StatusCreated, &exercise)
	}

	var updated map[string]any
	requestJSON("PUT", workoutPath, `{"name":"Section golden path v2 WRKT","default_session_mode":"youLead","default_rest_duration":60}`, http.StatusOK, &updated)
	updatedID := updated["id"].(string)
	if updatedID == workoutID || updated["version"] != float64(2) {
		t.Fatalf("updated workout = (id %v, version %v), want new ID and version 2", updated["id"], updated["version"])
	}

	var updatedDetail map[string]any
	requestJSON("GET", "/my-workouts/"+updatedID, "", http.StatusOK, &updatedDetail)
	updatedSections := updatedDetail["sections"].([]any)
	if len(updatedSections) != 3 {
		t.Fatalf("copied default sections: got %d, want 3", len(updatedSections))
	}
	updatedSectionNames := map[string]string{}
	wantSectionNames := []string{"Warmup", "Main", "Cooldown"}
	for i, raw := range updatedSections {
		section := raw.(map[string]any)
		updatedSectionNames[section["id"].(string)] = section["name"].(string)
		if section["name"] != wantSectionNames[i] {
			t.Errorf("copied section[%d] = %v, want %s", i, section["name"], wantSectionNames[i])
		}
	}
	updatedExerciseIDs := map[string]string{}
	updatedExercises := updatedDetail["exercises"].([]any)
	if len(updatedExercises) != 3 {
		t.Fatalf("copied exercises: got %d, want 3", len(updatedExercises))
	}
	for _, raw := range updatedExercises {
		exercise := raw.(map[string]any)
		name := exercise["exercise_name"].(string)
		updatedExerciseIDs[name] = exercise["id"].(string)
		if got := updatedSectionNames[exercise["section_id"].(string)]; strings.ToLower(got) != exercise["section"].(string) {
			t.Errorf("%s copied assignment = (%s, %v)", name, got, exercise["section"])
		}
	}

	logBody := fmt.Sprintf(`{"workout_id":%q,"session_mode":"youLead","sets":[{"exercise_id":%q,"set_number":1},{"exercise_id":%q,"set_number":1},{"exercise_id":%q,"set_number":1}]}`,
		updatedID, updatedExerciseIDs["Cooldown Stretch"], updatedExerciseIDs["Bench Press"], updatedExerciseIDs["Warmup Squat"])
	var log map[string]any
	requestJSON("POST", "/workout-logs", logBody, http.StatusCreated, &log)
	var logDetail map[string]any
	requestJSON("GET", "/workout-logs/"+log["id"].(string), "", http.StatusOK, &logDetail)
	sets := logDetail["sets"].([]any)
	for i, want := range []string{"Warmup Squat", "Bench Press", "Cooldown Stretch"} {
		if got := sets[i].(map[string]any)["movement_name"]; got != want {
			t.Errorf("logged exercise[%d] = %v, want %s", i, got, want)
		}
	}
}

func TestWorkoutSections_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	baseURL := srv.URL + "/levitate/v1/my-workouts/00000000-0000-0000-0000-000000000000/sections"
	requests := []struct{ method, path, body string }{
		{"POST", baseURL, `{"name":"X"}`},
		{"PUT", baseURL + "/00000000-0000-0000-0000-000000000001", `{"name":"X"}`},
		{"DELETE", baseURL + "/00000000-0000-0000-0000-000000000001", ""},
		{"PUT", baseURL + "/reorder", `{"section_ids":[]}`},
	}
	for _, request := range requests {
		resp := doRequest(t, request.method, request.path, "", request.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s: got %d, want 401", request.method, request.path, resp.StatusCode)
		}
	}
}

func TestWorkoutSections_WrongOwner(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, otherID, testSecret)
	workoutID := createTestWorkout(t, pool, ownerID, "Wrong owner sections WRKT")
	sectionID := testWorkoutSectionID(t, pool, workoutID, "main")

	rows, err := pool.Query(context.Background(), `SELECT id FROM workout_sections WHERE workout_id=$1 ORDER BY sort_order`, workoutID)
	if err != nil {
		t.Fatalf("query section IDs: %v", err)
	}
	var sectionIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan section ID: %v", err)
		}
		sectionIDs = append(sectionIDs, id)
	}
	rows.Close()
	reorderBody, err := json.Marshal(map[string]any{"section_ids": sectionIDs})
	if err != nil {
		t.Fatalf("marshal reorder: %v", err)
	}

	baseURL := srv.URL + "/levitate/v1/my-workouts/" + workoutID + "/sections"
	requests := []struct{ method, path, body string }{
		{"PUT", baseURL + "/" + sectionID, `{"name":"Renamed"}`},
		{"DELETE", baseURL + "/" + sectionID, ""},
		{"PUT", baseURL + "/reorder", string(reorderBody)},
	}
	for _, request := range requests {
		resp := doRequest(t, request.method, request.path, token, request.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s %s: got %d, want 404", request.method, request.path, resp.StatusCode)
		}
	}
}

func TestWorkoutSections_InvalidRequests(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Invalid sections WRKT")
	baseURL := srv.URL + "/levitate/v1/my-workouts/" + workoutID + "/sections"

	tests := []struct {
		method, path, body string
		want               int
	}{
		{"POST", baseURL, `{}`, http.StatusBadRequest},
		{"PUT", baseURL + "/00000000-0000-0000-0000-000000000001", `{"name":"X"}`, http.StatusNotFound},
		{"DELETE", baseURL + "/00000000-0000-0000-0000-000000000001", "", http.StatusNotFound},
		{"PUT", baseURL + "/reorder", `{"section_ids":["00000000-0000-0000-0000-000000000001"]}`, http.StatusBadRequest},
		{"PUT", baseURL + "/reorder", `{"section_ids":[],"extra":true}`, http.StatusBadRequest},
	}
	for i, test := range tests {
		resp := doRequest(t, test.method, test.path, token, test.body)
		resp.Body.Close()
		if resp.StatusCode != test.want {
			t.Errorf("case %d %s: got %d, want %d (%s)", i, test.path, resp.StatusCode, test.want, fmt.Sprint(test.body))
		}
	}
}

func TestWorkoutSections_NameConflicts(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Section conflicts WRKT")
	baseURL := srv.URL + "/levitate/v1/my-workouts/" + workoutID + "/sections"

	resp := doRequest(t, "POST", baseURL, token, `{"name":"Strength"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create section: got %d, want 201", resp.StatusCode)
	}
	var created map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode create: %v", err)
	}

	for _, request := range []struct {
		method, path, body string
	}{
		{"POST", baseURL, `{"name":"STRENGTH"}`},
		{"PUT", baseURL + "/" + created["id"].(string), `{"name":"main"}`},
	} {
		resp := doRequest(t, request.method, request.path, token, request.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusConflict {
			t.Errorf("%s name conflict: got %d, want 409", request.method, resp.StatusCode)
		}
	}
}

func TestWorkoutAssignments_DualWriteAndDetail(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Dual write API WRKT")
	baseURL := srv.URL + "/levitate/v1/my-workouts/" + workoutID

	resp := doRequest(t, "POST", baseURL+"/sections", token, `{"name":"Strength"}`)
	defer resp.Body.Close()
	var section map[string]any
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create custom section: %d", resp.StatusCode)
	}
	json.NewDecoder(resp.Body).Decode(&section)
	sectionID := section["id"].(string)

	resp = doRequest(t, "POST", baseURL+"/exercises", token, `{"exercise_name":"Press","exercise_type":"set","section":"STRENGTH"}`)
	defer resp.Body.Close()
	var exercise map[string]any
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create exercise: %d", resp.StatusCode)
	}
	json.NewDecoder(resp.Body).Decode(&exercise)
	if exercise["section"] != "strength" || exercise["section_id"] != sectionID {
		t.Errorf("created exercise assignment = (%v, %v)", exercise["section"], exercise["section_id"])
	}
	exerciseID := exercise["id"].(string)

	resp = doRequest(t, "PUT", baseURL+"/exercises/"+exerciseID, token,
		fmt.Sprintf(`{"exercise_name":"Press","exercise_type":"set","section_id":%q}`, sectionID))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update exercise by section ID: %d", resp.StatusCode)
	}

	resp = doRequest(t, "POST", baseURL+"/supersets", token,
		fmt.Sprintf(`{"name":"Pair","section_id":%q}`, sectionID))
	defer resp.Body.Close()
	var superset map[string]any
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create superset: %d", resp.StatusCode)
	}
	json.NewDecoder(resp.Body).Decode(&superset)
	if superset["section"] != "strength" || superset["section_id"] != sectionID {
		t.Errorf("created superset assignment = (%v, %v)", superset["section"], superset["section_id"])
	}
	supersetID := superset["id"].(string)

	resp = doRequest(t, "PUT", baseURL+"/supersets/"+supersetID, token,
		`{"name":"Pair","section":"Strength"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update superset by legacy section: %d", resp.StatusCode)
	}

	resp = doRequest(t, "GET", baseURL, token, "")
	defer resp.Body.Close()
	var detail map[string]any
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get workout detail: %d", resp.StatusCode)
	}
	json.NewDecoder(resp.Body).Decode(&detail)
	if len(detail["sections"].([]any)) != 4 {
		t.Errorf("detail sections count = %d, want 4", len(detail["sections"].([]any)))
	}

	foreignWorkoutID := createTestWorkout(t, pool, userID, "Foreign section API WRKT")
	var foreignSectionID string
	if err := pool.QueryRow(context.Background(), `SELECT id FROM workout_sections WHERE workout_id=$1 AND name='Main'`, foreignWorkoutID).Scan(&foreignSectionID); err != nil {
		t.Fatalf("query foreign section: %v", err)
	}
	badBodies := []struct {
		method, path, body string
	}{
		{"POST", baseURL + "/exercises", fmt.Sprintf(`{"exercise_name":"Bad","exercise_type":"set","section_id":%q}`, foreignSectionID)},
		{"PUT", baseURL + "/exercises/" + exerciseID, fmt.Sprintf(`{"exercise_name":"Press","exercise_type":"set","section_id":%q}`, foreignSectionID)},
		{"POST", baseURL + "/supersets", fmt.Sprintf(`{"name":"Bad","section_id":%q}`, foreignSectionID)},
		{"PUT", baseURL + "/supersets/" + supersetID, fmt.Sprintf(`{"name":"Pair","section_id":%q}`, foreignSectionID)},
	}
	for _, request := range badBodies {
		resp := doRequest(t, request.method, request.path, token, request.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("foreign section %s %s: got %d, want 404", request.method, request.path, resp.StatusCode)
		}
	}
	var exerciseSectionID, supersetSectionID string
	if err := pool.QueryRow(context.Background(), `SELECT section_id FROM workout_exercises WHERE id=$1`, exerciseID).Scan(&exerciseSectionID); err != nil {
		t.Fatalf("query exercise after rejection: %v", err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT section_id FROM workout_supersets WHERE id=$1`, supersetID).Scan(&supersetSectionID); err != nil {
		t.Fatalf("query superset after rejection: %v", err)
	}
	if exerciseSectionID != sectionID || supersetSectionID != sectionID {
		t.Errorf("foreign section rejection changed assignments: exercise=%q superset=%q", exerciseSectionID, supersetSectionID)
	}
	var badCount int
	if err := pool.QueryRow(context.Background(), `
		SELECT (SELECT count(*) FROM workout_exercises WHERE workout_id=$1 AND exercise_name='Bad')
		     + (SELECT count(*) FROM workout_supersets WHERE workout_id=$1 AND name='Bad')`, workoutID).Scan(&badCount); err != nil {
		t.Fatalf("query rejected creates: %v", err)
	}
	if badCount != 0 {
		t.Errorf("foreign section creates inserted %d rows", badCount)
	}
}

func TestWorkoutSections_SessionMode(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Session mode WRKT")
	baseURL := srv.URL + "/levitate/v1/my-workouts/" + workoutID + "/sections"

	send := func(method, url, body string, want int) map[string]any {
		t.Helper()
		resp := doRequest(t, method, url, token, body)
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("%s %s: got %d, want %d", method, body, resp.StatusCode, want)
		}
		var section map[string]any
		if want < 300 {
			if err := json.NewDecoder(resp.Body).Decode(&section); err != nil {
				t.Fatal(err)
			}
		}
		return section
	}
	readBack := func(sectionID string) any {
		t.Helper()
		resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+workoutID, token, "")
		defer resp.Body.Close()
		var detail map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
			t.Fatal(err)
		}
		for _, raw := range detail["sections"].([]any) {
			section := raw.(map[string]any)
			if section["id"] == sectionID {
				mode, ok := section["session_mode"]
				if !ok {
					t.Fatalf("section %s has no session_mode key", sectionID)
				}
				return mode
			}
		}
		t.Fatalf("section %s not in workout detail", sectionID)
		return nil
	}

	plain := send("POST", baseURL, `{"name":"Warm"}`, http.StatusCreated)
	if mode, ok := plain["session_mode"]; !ok || mode != nil {
		t.Errorf("created without session_mode: %v, want null", mode)
	}

	created := send("POST", baseURL, `{"name":"Strength","session_mode":"appLeads"}`, http.StatusCreated)
	sectionID := created["id"].(string)
	if created["session_mode"] != "appLeads" {
		t.Errorf("created session_mode = %v, want appLeads", created["session_mode"])
	}
	if got := readBack(sectionID); got != "appLeads" {
		t.Errorf("read back after create = %v, want appLeads", got)
	}

	sectionURL := baseURL + "/" + sectionID
	send("PUT", sectionURL, `{"name":"Strength","session_mode":"youLead"}`, http.StatusOK)
	if got := readBack(sectionID); got != "youLead" {
		t.Errorf("read back after set = %v, want youLead", got)
	}

	// A client that does not send session_mode leaves it alone.
	send("PUT", sectionURL, `{"name":"Strength Renamed","is_optional":true}`, http.StatusOK)
	if got := readBack(sectionID); got != "youLead" {
		t.Errorf("read back after omitting = %v, want youLead", got)
	}

	cleared := send("PUT", sectionURL, `{"name":"Strength","session_mode":null}`, http.StatusOK)
	if mode, ok := cleared["session_mode"]; !ok || mode != nil {
		t.Errorf("cleared session_mode = %v, want null", mode)
	}
	if got := readBack(sectionID); got != nil {
		t.Errorf("read back after clear = %v, want null", got)
	}

	for _, body := range []string{`{"name":"Bad","session_mode":"guided"}`, `{"name":"Bad","session_mode":""}`, `{"name":"Bad","session_mode":3}`} {
		send("POST", baseURL, body, http.StatusBadRequest)
		send("PUT", sectionURL, body, http.StatusBadRequest)
	}
	if got := readBack(sectionID); got != nil {
		t.Errorf("read back after rejected writes = %v, want null", got)
	}

	resp := doRequest(t, "PUT", sectionURL, "", `{"name":"Strength","session_mode":"appLeads"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("unauthenticated PUT: got %d, want 401", resp.StatusCode)
	}
}

func TestWorkoutSections_SessionModeInMarketplaceDetail(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercises", "workout_supersets", "workouts", "users")
	coachID := testutil.User(t, pool)
	athleteID := testutil.User(t, pool)
	token := testutil.SignedToken(t, athleteID, testSecret)
	workoutID := createTestProfessionalWorkout(t, pool, coachID, "Marketplace session mode WRKT")
	if _, err := pool.Exec(context.Background(),
		`UPDATE workout_sections SET session_mode='appLeads' WHERE workout_id=$1 AND lower(name)='main'`, workoutID); err != nil {
		t.Fatal(err)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/workouts/"+workoutID, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /workouts/%s: got %d", workoutID, resp.StatusCode)
	}
	var detail struct {
		Sections []struct {
			Name        string  `json:"name"`
			SessionMode *string `json:"session_mode"`
		} `json:"sections"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, section := range detail.Sections {
		if strings.EqualFold(section.Name, "main") {
			found = true
			if section.SessionMode == nil || *section.SessionMode != "appLeads" {
				t.Errorf("marketplace Main session_mode = %v, want appLeads", section.SessionMode)
			}
		}
	}
	if !found {
		t.Fatalf("marketplace detail has no Main section: %+v", detail.Sections)
	}
}
