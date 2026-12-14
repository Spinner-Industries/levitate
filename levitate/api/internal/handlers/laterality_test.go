package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

type lateralityStep struct {
	name, method, path, body string
	wantStatus               int
	// wantLaterality is checked in the response and in both stored columns
	// when the step succeeds.
	wantLaterality string
}

// runLateralitySteps runs steps in order against one row of table. A step's
// path may contain %s, replaced with the id of the row the first step created.
func runLateralitySteps(t *testing.T, pool testutil.DBTX, srvURL, token, table string, steps []lateralityStep) {
	t.Helper()
	var id string
	for _, s := range steps {
		path := s.path
		if id != "" {
			path = fmt.Sprintf(path, id)
		}
		resp := doRequest(t, s.method, srvURL+"/levitate/v1"+path, token, s.body)
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		if resp.StatusCode != s.wantStatus {
			t.Fatalf("%s: got %d, want %d", s.name, resp.StatusCode, s.wantStatus)
		}
		if s.wantStatus >= 300 {
			continue
		}
		if id == "" {
			id = out["id"].(string)
		}
		wantBilateral := s.wantLaterality == "bilateral"
		if out["laterality"] != s.wantLaterality || out["is_bilateral"] != wantBilateral {
			t.Errorf("%s: response laterality, is_bilateral = %v, %v, want %s, %v",
				s.name, out["laterality"], out["is_bilateral"], s.wantLaterality, wantBilateral)
		}
		var laterality string
		var isBilateral bool
		if err := pool.QueryRow(context.Background(),
			`SELECT laterality, is_bilateral FROM `+table+` WHERE id = $1`, out["id"]).Scan(&laterality, &isBilateral); err != nil {
			t.Fatalf("%s: read stored row: %v", s.name, err)
		}
		if laterality != s.wantLaterality || isBilateral != wantBilateral {
			t.Errorf("%s: stored laterality, is_bilateral = %s, %v, want %s, %v",
				s.name, laterality, isBilateral, s.wantLaterality, wantBilateral)
		}
	}
}

func TestLaterality_MyExercises(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	for _, c := range []struct {
		name, extra, want string
		wantStatus        int
	}{
		{"neither", ``, "bilateral", http.StatusCreated},
		{"old client one-sided", `,"is_bilateral":false`, "unilateral", http.StatusCreated},
		{"old client two-sided", `,"is_bilateral":true`, "bilateral", http.StatusCreated},
		{"laterality", `,"laterality":"unilateral"`, "unilateral", http.StatusCreated},
		{"laterality wins", `,"laterality":"bilateral","is_bilateral":false`, "bilateral", http.StatusCreated},
		{"pinned side", `,"laterality":"left"`, "", http.StatusBadRequest},
		{"unknown", `,"laterality":"sideways"`, "", http.StatusBadRequest},
	} {
		body := `{"name":"Laterality ` + c.name + ` XQZT","exercise_type":"set"` + c.extra + `}`
		runLateralitySteps(t, pool, srv.URL, token, "exercises", []lateralityStep{
			{c.name, "POST", "/my-exercises", body, c.wantStatus, c.want},
		})
	}

	runLateralitySteps(t, pool, srv.URL, token, "exercises", []lateralityStep{
		{"create one-sided", "POST", "/my-exercises", `{"name":"Laterality Update XQZT","laterality":"unilateral"}`, http.StatusCreated, "unilateral"},
		{"update omits both", "PUT", "/my-exercises/%s", `{"name":"Laterality Update XQZT"}`, http.StatusOK, "unilateral"},
		{"old client update one-sided", "PUT", "/my-exercises/%s", `{"name":"Laterality Update XQZT","is_bilateral":false}`, http.StatusOK, "unilateral"},
		{"old client update two-sided", "PUT", "/my-exercises/%s", `{"name":"Laterality Update XQZT","is_bilateral":true}`, http.StatusOK, "bilateral"},
		{"update laterality", "PUT", "/my-exercises/%s", `{"name":"Laterality Update XQZT","laterality":"unilateral"}`, http.StatusOK, "unilateral"},
		{"update pinned side", "PUT", "/my-exercises/%s", `{"name":"Laterality Update XQZT","laterality":"right"}`, http.StatusBadRequest, ""},
	})

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-exercises", "", `{"name":"No Auth XQZT","laterality":"unilateral"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("POST /my-exercises without token: got %d, want 401", resp.StatusCode)
	}
}

func TestLaterality_AdminExercises(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")
	token := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret)

	runLateralitySteps(t, pool, srv.URL, token, "exercises", []lateralityStep{
		{"create pinned side", "POST", "/admin/exercises", `{"name":"Admin Laterality XQZT","laterality":"left"}`, http.StatusBadRequest, ""},
		{"create", "POST", "/admin/exercises", `{"name":"Admin Laterality XQZT","laterality":"unilateral","catalog_status":"pending"}`, http.StatusCreated, "unilateral"},
		{"update omits both", "PUT", "/admin/exercises/%s", `{"name":"Admin Laterality XQZT"}`, http.StatusOK, "unilateral"},
		{"update laterality", "PUT", "/admin/exercises/%s", `{"name":"Admin Laterality XQZT","laterality":"bilateral"}`, http.StatusOK, "bilateral"},
		{"update unknown", "PUT", "/admin/exercises/%s", `{"name":"Admin Laterality XQZT","laterality":"both"}`, http.StatusBadRequest, ""},
		{"patch other field", "PATCH", "/admin/exercises/%s", `{"exercise_type":"timer"}`, http.StatusOK, "bilateral"},
		{"patch old client one-sided", "PATCH", "/admin/exercises/%s", `{"is_bilateral":false}`, http.StatusOK, "unilateral"},
		{"patch old client two-sided", "PATCH", "/admin/exercises/%s", `{"is_bilateral":true}`, http.StatusOK, "bilateral"},
		{"patch laterality", "PATCH", "/admin/exercises/%s", `{"laterality":"unilateral"}`, http.StatusOK, "unilateral"},
		{"patch pinned side", "PATCH", "/admin/exercises/%s", `{"laterality":"right"}`, http.StatusBadRequest, ""},
		{"patch unknown", "PATCH", "/admin/exercises/%s", `{"laterality":"sideways"}`, http.StatusBadRequest, ""},
	})
}

func TestLaterality_WorkoutExercises(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Laterality Workout WRKT")
	exercises := "/my-workouts/" + workoutID + "/exercises"
	one := exercises + "/%s"
	body := func(extra string) string {
		return `{"exercise_name":"Lunge","exercise_type":"set","section":"main"` + extra + `}`
	}

	for _, c := range []struct {
		name, extra, want string
		wantStatus        int
	}{
		{"neither", ``, "bilateral", http.StatusCreated},
		{"old client one-sided", `,"is_bilateral":false`, "unilateral", http.StatusCreated},
		{"left", `,"laterality":"left"`, "left", http.StatusCreated},
		{"right wins over is_bilateral", `,"laterality":"right","is_bilateral":true`, "right", http.StatusCreated},
		{"unknown", `,"laterality":"both"`, "", http.StatusBadRequest},
	} {
		runLateralitySteps(t, pool, srv.URL, token, "workout_exercises", []lateralityStep{
			{"create " + c.name, "POST", exercises, body(c.extra), c.wantStatus, c.want},
		})
	}

	runLateralitySteps(t, pool, srv.URL, token, "workout_exercises", []lateralityStep{
		{"create left", "POST", exercises, body(`,"laterality":"left"`), http.StatusCreated, "left"},
		{"old client resave keeps side", "PUT", one, body(`,"is_bilateral":false`), http.StatusOK, "left"},
		{"update omits both", "PUT", one, body(``), http.StatusOK, "left"},
		{"update right", "PUT", one, body(`,"laterality":"right"`), http.StatusOK, "right"},
		{"old client two-sided", "PUT", one, body(`,"is_bilateral":true`), http.StatusOK, "bilateral"},
		{"old client one-sided from bilateral", "PUT", one, body(`,"is_bilateral":false`), http.StatusOK, "unilateral"},
		{"update unknown", "PUT", one, body(`,"laterality":"both"`), http.StatusBadRequest, ""},
	})

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1"+exercises, "", body(`,"laterality":"left"`))
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("POST workout exercise without token: got %d, want 401", resp.StatusCode)
	}
}

func TestLaterality_ExerciseVariants(t *testing.T) {
	f := setupFamilySlotFixture(t)
	path := "/exercises/" + f.barbellID + "/variants"

	for _, c := range []struct {
		name, body string
		wantStatus int
	}{
		{"pinned side", `{"resistance_type":"weight","weight_type":"safety_bar","laterality":"left"}`, http.StatusBadRequest},
		{"unknown", `{"resistance_type":"weight","weight_type":"safety_bar","laterality":"both"}`, http.StatusBadRequest},
		{"no token", `{"resistance_type":"weight","weight_type":"safety_bar","laterality":"unilateral"}`, http.StatusUnauthorized},
	} {
		token := f.token
		if c.wantStatus == http.StatusUnauthorized {
			token = ""
		}
		if status, _ := f.do(t, "POST", path, token, c.body); status != c.wantStatus {
			t.Errorf("%s: got %d, want %d", c.name, status, c.wantStatus)
		}
	}

	runLateralitySteps(t, f.pool, f.srvURL, f.token, "exercises", []lateralityStep{
		{"laterality overrides the bilateral source", "POST", path,
			`{"resistance_type":"weight","weight_type":"safety_bar","laterality":"unilateral","is_bilateral":true}`, http.StatusCreated, "unilateral"},
	})
}

func TestLaterality_WorkoutLogDetailLabelsSetsWithTheirSide(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	workoutID := createTestWorkout(t, pool, userID, "Laterality Log WRKT")
	exerciseID := createTestWorkoutExercise(t, pool, workoutID, "Lunge")
	if _, err := pool.Exec(context.Background(),
		`UPDATE workout_exercises SET laterality = 'right', is_bilateral = false WHERE id = $1`, exerciseID); err != nil {
		t.Fatal(err)
	}

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", token, fmt.Sprintf(`{
		"workout_id": %q, "session_mode": "appLeads", "duration_seconds": 600,
		"sets": [
			{"exercise_id": %q, "movement_name": "Lunge", "set_number": 1, "weight": 20, "weight_unit": "kg", "reps": 8},
			{"movement_name": "Plank", "set_number": 1, "weight_unit": "kg", "duration_seconds": 30}
		]
	}`, workoutID, exerciseID))
	var created map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create log: got %d, want 201", resp.StatusCode)
	}

	resp = doRequest(t, "GET", srv.URL+"/levitate/v1/workout-logs/"+created["id"].(string), token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET detail: got %d, want 200", resp.StatusCode)
	}
	var detail struct {
		Sets []map[string]any `json:"sets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatal(err)
	}
	byName := map[string]map[string]any{}
	for _, s := range detail.Sets {
		byName[s["movement_name"].(string)] = s
	}
	if got := byName["Lunge"]["laterality"]; got != "right" {
		t.Errorf("workout exercise set laterality = %v, want right", got)
	}
	if _, ok := byName["Plank"]["laterality"]; ok {
		t.Errorf("free-form set has laterality %v, want none", byName["Plank"]["laterality"])
	}

	resp2 := doRequest(t, "GET", srv.URL+"/levitate/v1/workout-logs/"+created["id"].(string), "", "")
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusUnauthorized {
		t.Errorf("GET detail without token: got %d, want 401", resp2.StatusCode)
	}
}
