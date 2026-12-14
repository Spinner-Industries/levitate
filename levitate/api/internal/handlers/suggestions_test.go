package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ADR 031 Task 21: engine decisions on a workout that is not opted in become
// suggestions; accept, reject and override are recorded per rule.

type suggestionSetup struct {
	ctx        context.Context
	pool       *pgxpool.Pool
	url        string
	token      string
	userID     string
	workoutID  string
	exerciseID string
}

// newSuggestionSetup logs two too-easy sessions of a Dumbbell Row on a
// user-made workout that is not opted in, for an experienced lifter, so load
// progression has a raise from 50 to 55 lb to suggest.
func newSuggestionSetup(t *testing.T) *suggestionSetup {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "suggestion_decisions", "engine_suggestions", "set_logs", "workout_logs", "workout_exercise_sets",
		"workout_exercises", "workout_sections", "workouts", "user_profiles", "users")
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, "user")
	s := &suggestionSetup{ctx: ctx, pool: pool, url: srv.URL + "/levitate/v1", token: testutil.SignedToken(t, userID, testSecret), userID: userID}
	resp := doRequest(t, "PUT", s.url+"/user-profile/training-start", s.token, `{"resistance_training_started_on":"2019-01-01"}`)
	resp.Body.Close()

	store := db.NewWorkoutStore(pool)
	w, err := store.CreateWithOrigin(ctx, userID, "Pull", "personalized", "youLead", "full", "user", 90, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if w.AdaptiveEnabled {
		t.Fatal("a user-made workout is opted in by default")
	}
	s.workoutID = w.ID
	if err := pool.QueryRow(ctx, `
		INSERT INTO workout_exercises (workout_id, movement_name, exercise_name, exercise_type, section, section_id,
		                               sort_order, resistance_type, weight_type)
		SELECT $1, 'Row', 'Dumbbell Row', 'set', 'main', id, 0, 'weight', 'dumbbell'
		FROM workout_sections WHERE workout_id = $1 AND name = 'Main' RETURNING id`, w.ID).Scan(&s.exerciseID); err != nil {
		t.Fatal(err)
	}
	load, lo, hi, rirLo, rirHi, lb := 50.0, 8, 12, 1, 2, "lb"
	if _, err := store.SetExerciseSets(ctx, s.exerciseID, w.ID, userID, []db.WorkoutExerciseSetInput{
		{SetIndex: 0, SetType: "working", RepsLo: &lo, RepsHi: &hi, TargetRirLo: &rirLo, TargetRirHi: &rirHi, TargetWeight: &load, TargetWeightUnit: &lb},
		{SetIndex: 1, SetType: "working", RepsLo: &lo, RepsHi: &hi, TargetRirLo: &rirLo, TargetRirHi: &rirHi, TargetWeight: &load, TargetWeightUnit: &lb},
	}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		body := fmt.Sprintf(`{"workout_id":%q,"duration_seconds":1200,"session_mode":"youLead","sets":[
			{"exercise_id":%q,"movement_name":"Row","set_number":2,"weight":50,"weight_unit":"lb","reps":12,"rir":5,
			 "set_type":"working","target_weight":50,"target_reps_lo":8,"target_reps_hi":12,"target_rir_lo":1,"target_rir_hi":2}]}`,
			w.ID, s.exerciseID)
		resp := doRequest(t, "POST", s.url+"/workout-logs", s.token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("log %d: got %d, want 201", i+1, resp.StatusCode)
		}
		if _, err := pool.Exec(ctx, `UPDATE workout_logs SET date = now() - make_interval(days => $1) WHERE id = (
			SELECT id FROM workout_logs WHERE created_by = $2 ORDER BY created_at DESC LIMIT 1)`, 10-i*5, userID); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func (s *suggestionSetup) open(t *testing.T) []db.EngineSuggestion {
	t.Helper()
	resp := doRequest(t, "GET", s.url+"/my-workouts/"+s.workoutID+"/suggestions", s.token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET suggestions: got %d, want 200", resp.StatusCode)
	}
	var out []db.EngineSuggestion
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (s *suggestionSetup) decide(t *testing.T, id, body string) (*http.Response, db.EngineSuggestion) {
	t.Helper()
	resp := doRequest(t, "POST", s.url+"/suggestions/"+id+"/decision", s.token, body)
	defer resp.Body.Close()
	var out db.EngineSuggestion
	json.NewDecoder(resp.Body).Decode(&out)
	return resp, out
}

func (s *suggestionSetup) workingLoads(t *testing.T) []float64 {
	t.Helper()
	d, err := db.NewWorkoutStore(s.pool).GetWithExercises(s.ctx, s.workoutID, s.userID)
	if err != nil {
		t.Fatal(err)
	}
	var out []float64
	for _, set := range d.Exercises[0].Sets {
		if set.SetType == "working" && set.TargetWeight != nil {
			out = append(out, *set.TargetWeight)
		}
	}
	return out
}

func (s *suggestionSetup) decisions(t *testing.T) map[string]int {
	t.Helper()
	rows, err := s.pool.Query(s.ctx, `SELECT rule || ':' || decision, count(*) FROM suggestion_decisions WHERE user_id = $1 GROUP BY 1`, s.userID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var k string
		var n int
		rows.Scan(&k, &n)
		out[k] = n
	}
	return out
}

func TestSuggestions_NonAdaptiveWorkoutGetsASuggestionNotAVersion(t *testing.T) {
	s := newSuggestionSetup(t)
	open := s.open(t)
	if len(open) != 1 {
		t.Fatalf("open suggestions = %+v, want the load raise", open)
	}
	sg := open[0]
	if sg.Rule != "load_progression" || sg.Field != "target_weight" || sg.CurrentValue != 50 || sg.SuggestedValue != 55 ||
		!strings.Contains(sg.Reason, "Raised Dumbbell Row from 50 to 55 lb") {
		t.Errorf("suggestion = %+v, want 50 → 55 lb with its reason", sg)
	}
	versions, err := db.NewWorkoutStore(s.pool).ListVersions(s.ctx, s.workoutID, s.userID)
	if err != nil || len(versions) != 1 {
		t.Errorf("versions = %d (%v), want the workout untouched", len(versions), err)
	}
	if loads := s.workingLoads(t); loads[0] != 50 {
		t.Errorf("loads = %v, want 50 until the user accepts", loads)
	}
}

func TestSuggestions_AcceptAppliesAndRecords(t *testing.T) {
	s := newSuggestionSetup(t)
	sg := s.open(t)[0]
	resp, decided := s.decide(t, sg.ID, `{"decision":"accept"}`)
	if resp.StatusCode != http.StatusOK || decided.Decision == nil || *decided.Decision != "accept" {
		t.Fatalf("accept: got %d %+v", resp.StatusCode, decided)
	}
	if loads := s.workingLoads(t); len(loads) != 2 || loads[0] != 55 || loads[1] != 55 {
		t.Errorf("loads = %v, want both working sets at the suggested 55", loads)
	}
	if got := s.decisions(t); got["load_progression:accept"] != 1 {
		t.Errorf("decisions = %v, want one load_progression accept", got)
	}
	if resp, _ := s.decide(t, sg.ID, `{"decision":"reject"}`); resp.StatusCode != http.StatusConflict {
		t.Errorf("answering twice: got %d, want 409", resp.StatusCode)
	}
}

// Two devices accepting the same suggestion at once apply it exactly once:
// the claim lets one through and answers the other 409.
func TestSuggestions_ConcurrentAcceptsApplyOnce(t *testing.T) {
	s := newSuggestionSetup(t)
	sg := s.open(t)[0]
	codes := make(chan int, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, err := http.NewRequest("POST", s.url+"/suggestions/"+sg.ID+"/decision", strings.NewReader(`{"decision":"accept"}`))
			if err != nil {
				codes <- 0
				return
			}
			req.Header.Set("Authorization", "Bearer "+s.token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				codes <- 0
				return
			}
			resp.Body.Close()
			codes <- resp.StatusCode
		}()
	}
	wg.Wait()
	close(codes)
	got := map[int]int{}
	for c := range codes {
		got[c]++
	}
	if got[http.StatusOK] != 1 || got[http.StatusConflict] != 1 {
		t.Fatalf("status codes = %v, want one 200 and one 409", got)
	}
	if loads := s.workingLoads(t); len(loads) != 2 || loads[0] != 55 || loads[1] != 55 {
		t.Errorf("loads = %v, want the raise applied once, to 55", loads)
	}
	if got := s.decisions(t); got["load_progression:accept"] != 1 {
		t.Errorf("decisions = %v, want one load_progression accept", got)
	}
}

// #1660: a suggestion on a version the user has since replaced is closed by
// that edit: it is no longer listed, and answering it is a 409 that leaves it
// without a decision.
func TestSuggestions_ReplacedVersionSupersedesSuggestion(t *testing.T) {
	s := newSuggestionSetup(t)
	sg := s.open(t)[0]
	resp := doRequest(t, "PUT", s.url+"/my-workouts/"+s.workoutID, s.token, `{"name":"Pull B","default_rest_duration":60}`)
	var edited db.Workout
	json.NewDecoder(resp.Body).Decode(&edited)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || edited.ID == "" || edited.ID == s.workoutID {
		t.Fatalf("edit: got %d %+v, want a new version", resp.StatusCode, edited)
	}
	if open := s.open(t); len(open) != 0 {
		t.Errorf("open on the replaced version = %+v, want none", open)
	}
	for _, body := range []string{`{"decision":"accept"}`, `{"decision":"override","chosen_value":52.5}`, `{"decision":"reject"}`} {
		if resp, _ := s.decide(t, sg.ID, body); resp.StatusCode != http.StatusConflict {
			t.Errorf("%s on a replaced version: got %d, want 409", body, resp.StatusCode)
		}
	}
	got, err := db.NewSuggestionStore(s.pool).Get(s.ctx, sg.ID, s.userID)
	if err != nil || got.Decision != nil || got.SupersededAt == nil {
		t.Errorf("suggestion = %+v (%v), want superseded with decision IS NULL", got, err)
	}
	if got := s.decisions(t); len(got) != 0 {
		t.Errorf("decisions = %v, want none recorded", got)
	}
}

// #1660: when the write behind an accept fails, the claim is released, so the
// suggestion is open again and the answer can be retried.
func TestSuggestions_FailedApplyReleasesTheClaim(t *testing.T) {
	s := newSuggestionSetup(t)
	sg := s.open(t)[0]
	// Two sets at one index cannot be written.
	if _, err := s.pool.Exec(s.ctx, `UPDATE engine_suggestions SET sets = '[{"set_index":0,"set_type":"working"},{"set_index":0,"set_type":"working"}]' WHERE id = $1`, sg.ID); err != nil {
		t.Fatal(err)
	}
	if resp, _ := s.decide(t, sg.ID, `{"decision":"accept"}`); resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("accept with an unwritable prescription: got %d, want 500", resp.StatusCode)
	}
	var open bool
	if err := s.pool.QueryRow(s.ctx, `SELECT decision IS NULL AND decided_at IS NULL AND superseded_at IS NULL FROM engine_suggestions WHERE id = $1`, sg.ID).Scan(&open); err != nil || !open {
		t.Errorf("after the failed write: open = %v (%v), want the claim released", open, err)
	}
	if loads := s.workingLoads(t); loads[0] != 50 {
		t.Errorf("loads = %v, want 50 untouched", loads)
	}
	if got := s.decisions(t); len(got) != 0 {
		t.Errorf("decisions = %v, want none recorded", got)
	}

	if _, err := s.pool.Exec(s.ctx, `UPDATE engine_suggestions SET sets = $2 WHERE id = $1`, sg.ID, mustJSON(t, sg.Sets)); err != nil {
		t.Fatal(err)
	}
	if resp, _ := s.decide(t, sg.ID, `{"decision":"accept"}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("retrying the accept: got %d, want 200", resp.StatusCode)
	}
	if loads := s.workingLoads(t); loads[0] != 55 {
		t.Errorf("loads after the retry = %v, want 55", loads)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSuggestions_RejectIsOneRequestAndChangesNothing(t *testing.T) {
	s := newSuggestionSetup(t)
	sg := s.open(t)[0]
	if resp, _ := s.decide(t, sg.ID, `{"decision":"reject"}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("reject: got %d, want 200", resp.StatusCode)
	}
	if loads := s.workingLoads(t); loads[0] != 50 {
		t.Errorf("loads = %v, want 50 after a rejection", loads)
	}
	if got := s.decisions(t); got["load_progression:reject"] != 1 {
		t.Errorf("decisions = %v, want one load_progression reject", got)
	}
	if open := s.open(t); len(open) != 0 {
		t.Errorf("open after rejecting = %+v, want none", open)
	}
}

func TestSuggestions_OverrideAppliesTheChosenValue(t *testing.T) {
	s := newSuggestionSetup(t)
	sg := s.open(t)[0]
	if resp, _ := s.decide(t, sg.ID, `{"decision":"override"}`); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("override without a value: got %d, want 400", resp.StatusCode)
	}
	resp, decided := s.decide(t, sg.ID, `{"decision":"override","chosen_value":52.5}`)
	if resp.StatusCode != http.StatusOK || decided.ChosenValue == nil || *decided.ChosenValue != 52.5 {
		t.Fatalf("override: got %d %+v", resp.StatusCode, decided)
	}
	if loads := s.workingLoads(t); loads[0] != 52.5 || loads[1] != 52.5 {
		t.Errorf("loads = %v, want the chosen 52.5", loads)
	}
	if got := s.decisions(t); got["load_progression:override"] != 1 {
		t.Errorf("decisions = %v, want one load_progression override", got)
	}
}

func TestSuggestions_DecisionErrors(t *testing.T) {
	s := newSuggestionSetup(t)
	sg := s.open(t)[0]
	if resp, _ := s.decide(t, sg.ID, `{"decision":"maybe"}`); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("invalid decision: got %d, want 400", resp.StatusCode)
	}
	for _, id := range []string{"nope", "00000000-0000-0000-0000-000000000000"} {
		if resp, _ := s.decide(t, id, `{"decision":"reject"}`); resp.StatusCode != http.StatusNotFound {
			t.Errorf("decide %s: got %d, want 404", id, resp.StatusCode)
		}
	}
	for _, req := range [][3]string{
		{"GET", "/my-workouts/" + s.workoutID + "/suggestions", ""},
		{"POST", "/suggestions/" + sg.ID + "/decision", `{"decision":"reject"}`},
		{"POST", "/suggestion-decisions", `{"rule":"schedule_reshaping","decision":"reject","reason":"r"}`},
		{"GET", "/admin/suggestion-stats", ""},
	} {
		resp := doRequest(t, req[0], s.url+req[1], "", req[2])
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: got %d, want 401", req[0], req[1], resp.StatusCode)
		}
	}
}

func TestSuggestionDecisions_ClientHeldRule(t *testing.T) {
	s := newSuggestionSetup(t)
	resp := doRequest(t, "POST", s.url+"/suggestion-decisions", s.token,
		`{"rule":"schedule_reshaping","decision":"accept","reason":"To protect your consistency, consider planning 2 sessions a week."}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("schedule decision: got %d, want 201", resp.StatusCode)
	}
	for _, body := range []string{
		`{"rule":"deload","decision":"accept","reason":"r"}`,
		`{"rule":"schedule_reshaping","decision":"accept","reason":"  "}`,
		`{"rule":"schedule_reshaping","decision":"maybe","reason":"r"}`,
	} {
		resp := doRequest(t, "POST", s.url+"/suggestion-decisions", s.token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", body, resp.StatusCode)
		}
	}
	if got := s.decisions(t); got["schedule_reshaping:accept"] != 1 || len(got) != 1 {
		t.Errorf("decisions = %v, want only the schedule accept", got)
	}
}

func TestSuggestionStats_PerRuleForAdmins(t *testing.T) {
	s := newSuggestionSetup(t)
	sg := s.open(t)[0]
	s.decide(t, sg.ID, `{"decision":"reject"}`)

	resp := doRequest(t, "GET", s.url+"/admin/suggestion-stats", s.token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("non-admin: got %d, want 403", resp.StatusCode)
	}
	admin := testutil.SignedToken(t, testutil.UserWithProfile(t, s.pool, "admin"), testSecret)
	resp = doRequest(t, "GET", s.url+"/admin/suggestion-stats?days=0", admin, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("days=0: got %d, want 400", resp.StatusCode)
	}
	resp = doRequest(t, "GET", s.url+"/admin/suggestion-stats", admin, "")
	defer resp.Body.Close()
	var stats []db.RuleStats
	if err := json.NewDecoder(resp.Body).Decode(&stats); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("stats: %d %v", resp.StatusCode, err)
	}
	if len(stats) != 5 || stats[0].Rule != "load_progression" || stats[0].Rejected != 1 || stats[0].RejectRate == nil || *stats[0].RejectRate != 1 {
		t.Errorf("stats = %+v, want every rule with load_progression at one rejection", stats)
	}
}

func TestDeloadAndPainDecisionsAreRecorded(t *testing.T) {
	f := newDeloadFixture(t)
	f.weeks(200, 200, 200, 200, 300)
	f.past(2, nil, 600, painReport("Back Squat"))
	f.logNow(painJSON("Back Squat"))

	resp := doRequest(t, "POST", f.url+"/deloads/"+f.deloads()[0].ID+"/dismiss", f.token, "")
	resp.Body.Close()
	resp = doRequest(t, "POST", f.url+"/pain-suggestions/"+f.painSuggestions()[0].ID+"/accept", f.token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("accept pain suggestion: got %d, want 200", resp.StatusCode)
	}
	if got := f.painSuggestions(); len(got) != 0 {
		t.Errorf("open pain suggestions after accepting = %+v, want none", got)
	}

	var deloadRejects, painAccepts int
	f.pool.QueryRow(f.ctx, `SELECT count(*) FILTER (WHERE rule='deload' AND decision='reject'),
		count(*) FILTER (WHERE rule='pain_substitution' AND decision='accept') FROM suggestion_decisions WHERE user_id=$1`,
		f.userID).Scan(&deloadRejects, &painAccepts)
	if deloadRejects != 1 || painAccepts != 1 {
		t.Errorf("recorded %d deload rejections and %d pain acceptances, want 1 and 1", deloadRejects, painAccepts)
	}
}
