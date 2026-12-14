package handlers_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// ADR 031 Task 19: pain suggestions made after POST /workout-logs, and
// GET /pain-suggestions and POST /pain-suggestions/{id}/dismiss.

func painJSON(movement string) string {
	return `{"movement_name":"` + movement + `","set_number":1,"weight":100,"weight_unit":"lb","reps":5,"rir":2,"termination_reason":"pain"}`
}

func (f *deloadFixture) painSuggestions() []db.PainSuggestion {
	f.t.Helper()
	resp := doRequest(f.t, "GET", f.url+"/pain-suggestions", f.token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		f.t.Fatalf("GET /pain-suggestions: got %d, want 200", resp.StatusCode)
	}
	var out []db.PainSuggestion
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		f.t.Fatal(err)
	}
	return out
}

func painReport(movement string) db.SetLogInput {
	return db.SetLogInput{MovementName: movement, SetNumber: 1, Weight: ptrTo(100.0), WeightUnit: "lb",
		Reps: ptrTo(5), RIR: ptrTo(2), TerminationReason: ptrTo("pain")}
}

func TestPainSuggestions_WindowEndpoints(t *testing.T) {
	for _, tc := range []struct {
		daysApart int
		want      bool
	}{{14, true}, {15, false}} {
		f := newDeloadFixture(t)
		f.past(tc.daysApart, nil, 600, painReport("Back Squat"))
		f.logNow(painJSON("Back Squat"))
		got := f.painSuggestions()
		if fired := len(got) == 1; fired != tc.want {
			t.Fatalf("pain reports %d days apart: suggestions = %+v, want fired=%v", tc.daysApart, got, tc.want)
		}
		if tc.want {
			msg := strings.ToLower(got[0].Message)
			if got[0].ExerciseName != "Back Squat" || !strings.Contains(msg, "professional") || !strings.Contains(msg, "persists") {
				t.Errorf("suggestion = %+v, want Back Squat with a recommendation to see a professional", got[0])
			}
		}
	}
}

func TestPainSuggestions_DifferentMovementsDoNotCombine(t *testing.T) {
	f := newDeloadFixture(t)
	f.past(3, nil, 600, painReport("Bench Press"))
	f.logNow(painJSON("Back Squat"))
	if got := f.painSuggestions(); len(got) != 0 {
		t.Errorf("suggestions = %+v, want none from pain on two different movements", got)
	}
}

func TestPainSuggestions_NeverChangesAnAdaptiveWorkout(t *testing.T) {
	f := newDeloadFixture(t)
	workoutID := f.adaptiveWorkout(3)
	f.past(2, nil, 600, painReport("Back Squat"))
	f.logNow(painJSON("Back Squat"))
	if got := f.painSuggestions(); len(got) != 1 {
		t.Fatalf("suggestions = %+v, want one", got)
	}
	versions, err := db.NewWorkoutStore(f.pool).ListVersions(f.ctx, workoutID, f.userID)
	if err != nil || len(versions) != 1 {
		t.Errorf("versions = %d (%v), want the opted-in workout untouched", len(versions), err)
	}
}

func TestPainSuggestions_DismissSuppressesForThirtyDays(t *testing.T) {
	f := newDeloadFixture(t)
	f.past(2, nil, 600, painReport("Back Squat"))
	f.logNow(painJSON("Back Squat"))
	s := f.painSuggestions()[0]

	resp := doRequest(t, "POST", f.url+"/pain-suggestions/"+s.ID+"/dismiss", f.token, "")
	var dismissed db.PainSuggestion
	json.NewDecoder(resp.Body).Decode(&dismissed)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || dismissed.DismissedAt == nil {
		t.Fatalf("dismiss: got %d %+v, want 200 with dismissed_at", resp.StatusCode, dismissed)
	}

	f.logNow(painJSON("Back Squat"))
	if got := f.painSuggestions(); len(got) != 0 {
		t.Fatalf("right after dismissal: suggestions = %+v, want none", got)
	}

	if _, err := f.pool.Exec(f.ctx, `UPDATE pain_substitution_suggestions SET dismissed_at = now() - interval '30 days' WHERE id = $1`, s.ID); err != nil {
		t.Fatal(err)
	}
	f.logNow(painJSON("Back Squat"))
	if got := f.painSuggestions(); len(got) != 1 {
		t.Errorf("30 days after dismissal: suggestions = %+v, want a new one", got)
	}
}

func TestPainSuggestions_Errors(t *testing.T) {
	f := newDeloadFixture(t)
	for _, id := range []string{"nope", "00000000-0000-0000-0000-000000000000"} {
		resp := doRequest(t, "POST", f.url+"/pain-suggestions/"+id+"/dismiss", f.token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("dismiss %s: got %d, want 404", id, resp.StatusCode)
		}
	}
	for _, req := range [][2]string{{"GET", "/pain-suggestions"}, {"POST", "/pain-suggestions/00000000-0000-0000-0000-000000000000/dismiss"}} {
		resp := doRequest(t, req[0], f.url+req[1], "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: got %d, want 401", req[0], req[1], resp.StatusCode)
		}
	}
}
