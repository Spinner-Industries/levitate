package handlers_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

type exerciseSides struct {
	ExerciseName   string `json:"exercise_name"`
	ResistanceType string `json:"resistance_type"`
	WeightType     string `json:"weight_type"`
	Laterality     string `json:"laterality"`
}

func TestExerciseSides(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_exercise_sides", "users")
	url := srv.URL + "/levitate/v1/exercise-sides"
	mine := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	other := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	put := func(token, body string, want int) {
		t.Helper()
		resp := doRequest(t, "PUT", url, token, body)
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("PUT %s: got %d, want %d", body, resp.StatusCode, want)
		}
	}
	list := func(token string) []exerciseSides {
		t.Helper()
		resp := doRequest(t, "GET", url, token, "")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET: got %d, want 200", resp.StatusCode)
		}
		var got []exerciseSides
		if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return got
	}

	if got := list(mine); got == nil || len(got) != 0 {
		t.Errorf("before any choice: got %v, want []", got)
	}

	put(mine, `{"exercise_name":"Bicep Curl","resistance_type":"weight","weight_type":"dumbbell","laterality":"unilateral"}`, 200)
	put(mine, `{"exercise_name":"Bicep Curl","resistance_type":"weight","weight_type":"barbell","laterality":"bilateral"}`, 200)
	put(mine, `{"exercise_name":"Plank","laterality":"left"}`, 200)
	// The newer choice replaces the older one, whatever the name's case.
	put(mine, `{"exercise_name":" bicep curl ","resistance_type":"weight","weight_type":"dumbbell","laterality":"right"}`, 200)

	want := []exerciseSides{
		{"bicep curl", "weight", "barbell", "bilateral"},
		{"bicep curl", "weight", "dumbbell", "right"},
		{"plank", "", "", "left"},
	}
	got := list(mine)
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d: got %v, want %v", i, got[i], want[i])
		}
	}
	if got := list(other); len(got) != 0 {
		t.Errorf("another user sees %v, want none", got)
	}

	put(mine, `{"exercise_name":" ","laterality":"left"}`, 400)
	put(mine, `{"exercise_name":"Plank","laterality":"both"}`, 400)
	put(mine, `not json`, 400)
	put("", `{"exercise_name":"Plank","laterality":"left"}`, 401)
	resp := doRequest(t, "GET", url, "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("GET without a token: got %d, want 401", resp.StatusCode)
	}
}
