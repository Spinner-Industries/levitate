package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

// qaSecondToken signs in as the second QA user, as the QA agent's as_second does.
func qaSecondToken(t *testing.T, srvURL string) (token, userID string) {
	t.Helper()
	resp := postQALogin(t, srvURL, `{"secret":"`+qaSecret+`","user":"second"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second qa login = %d", resp.StatusCode)
	}
	var out struct {
		Token  string `json:"token"`
		UserID string `json:"user_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return out.Token, out.UserID
}

func qaResetServer(t *testing.T) (string, *pgxpool.Pool) {
	t.Helper()
	t.Setenv("APP_ENV", "staging")
	pool := testutil.Connect(t)
	t.Cleanup(func() {
		pool.Exec(context.Background(), //nolint:errcheck
			`DELETE FROM users WHERE email IN ('qa-agent@levitate.internal', 'qa-agent-2@levitate.internal')`)
	})
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{QALoginSecret: qaSecret})
	return srv.URL, pool
}

func qaWorkout(t *testing.T, url, token string) string {
	t.Helper()
	resp, body := qaCall(t, http.MethodPost, url+"/levitate/v1/my-workouts", token, `{"name":"QA 1 Fresh"}`)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("create workout = %d: %s", resp.StatusCode, body)
	}
	var w struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &w); err != nil || w.ID == "" {
		t.Fatalf("workout id: %v %s", err, body)
	}
	return w.ID
}

// #2076: "an account at exactly 9 workouts" is the second QA user, seeded.
func TestQAHistory_TheSecondUserMaySeedItsOwnHistory(t *testing.T) {
	url, _ := qaResetServer(t)
	token, _ := qaSecondToken(t, url)
	workoutID := qaWorkout(t, url, token)
	resp, out := qaCall(t, http.MethodPost, url+"/levitate/v1/qa/history", token,
		`{"workout_id":"`+workoutID+`","sessions":[{"days_ago":3,"sets":[{"movement_name":"QA Squat","reps":5,"rir":2}]}]}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("second user seed = %d %s, want 201", resp.StatusCode, out)
	}
}

// #1627: an open deload offer, and the 42-day spacing after it, kept a deload
// check from ever seeing a fresh offer.
func TestQAReset_OffersMovesDeloadsPastTheSpacingAndClearsPainSuggestions(t *testing.T) {
	url, pool := qaResetServer(t)
	token := qaToken(t, url)
	ctx := context.Background()
	if _, err := pool.Exec(ctx,
		`INSERT INTO deloads (user_id, signal, reason, reduction_percent, starts_at, ends_at)
		 VALUES ($1, 'form_breakdown', 'QA', 40, now() - interval '1 day', now() + interval '6 days'),
		        ($1, 'load_spike', 'QA old', 40, now() - interval '90 days', now() - interval '83 days')`,
		testQAPrimaryID); err != nil {
		t.Fatalf("insert deloads: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO pain_substitution_suggestions (user_id, movement_key, exercise_name, message, dismissed_at)
		 VALUES ($1, 'name:qa squat', 'QA Squat', 'QA', now())`, testQAPrimaryID); err != nil {
		t.Fatalf("insert pain suggestion: %v", err)
	}

	resp, out := qaCall(t, http.MethodPost, url+"/levitate/v1/qa/reset-offers", token, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reset offers = %d %s", resp.StatusCode, out)
	}
	var res struct {
		Deloads         int `json:"deloads"`
		PainSuggestions int `json:"pain_suggestions"`
	}
	if err := json.Unmarshal(out, &res); err != nil || res.Deloads != 1 || res.PainSuggestions != 1 {
		t.Fatalf("reset = %s (%v), want the one recent deload moved and the one suggestion cleared", out, err)
	}
	var latest time.Time
	if err := pool.QueryRow(ctx, `SELECT max(starts_at) FROM deloads WHERE user_id = $1`, testQAPrimaryID).
		Scan(&latest); err != nil {
		t.Fatalf("latest deload: %v", err)
	}
	if time.Since(latest) < 42*24*time.Hour {
		t.Fatalf("latest deload started %v ago, want past the 42-day spacing", time.Since(latest))
	}

	resp, out = qaCall(t, http.MethodGet, url+"/levitate/v1/deloads", token, "")
	var deloads []struct {
		Status string `json:"status"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(out, &deloads) != nil {
		t.Fatalf("deloads = %d %s", resp.StatusCode, out)
	}
	for _, d := range deloads {
		if d.Status == "offered" || d.Status == "active" {
			t.Fatalf("deloads = %s, want none still open", out)
		}
	}
}

// #2076: "a brand-new account" is the second QA user, reset.
func TestQAReset_TheSecondUserStartsOverUnderTheSameID(t *testing.T) {
	url, _ := qaResetServer(t)
	token, id := qaSecondToken(t, url)
	qaWorkout(t, url, token)

	resp, out := qaCall(t, http.MethodPost, url+"/levitate/v1/qa/reset", token, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reset = %d %s", resp.StatusCode, out)
	}
	var res struct {
		UserID string `json:"user_id"`
	}
	if err := json.Unmarshal(out, &res); err != nil || res.UserID != id {
		t.Fatalf("reset = %s, want the same id %s", out, id)
	}
	// The token from before the reset still works, on an empty account.
	resp, out = qaCall(t, http.MethodGet, url+"/levitate/v1/my-workouts", token, "")
	var workouts []any
	if resp.StatusCode != http.StatusOK || json.Unmarshal(out, &workouts) != nil || len(workouts) != 0 {
		t.Fatalf("my-workouts after reset = %d %s, want an empty list", resp.StatusCode, out)
	}
}

func TestQAReset_NeverResetsThePrimaryOrAnyoneElse(t *testing.T) {
	url, pool := qaResetServer(t)
	primary := qaToken(t, url)
	resp, out := qaCall(t, http.MethodPost, url+"/levitate/v1/qa/reset", primary, "")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("primary reset = %d %s, want 403", resp.StatusCode, out)
	}

	other := testutil.UserWithProfile(t, pool, "admin")
	pool.Exec(context.Background(), `UPDATE user_profiles SET terms_accepted_at = now() WHERE id = $1`, other) //nolint:errcheck
	otherToken := testutil.SignedToken(t, other, testSecret)
	for _, path := range []string{"/qa/reset", "/qa/reset-offers"} {
		resp, out := qaCall(t, http.MethodPost, url+"/levitate/v1"+path, otherToken, "")
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("other user %s = %d %s, want 403", path, resp.StatusCode, out)
		}
	}
}

const testQAPrimaryID = "00000000-0000-0000-0000-0000000000a1"
