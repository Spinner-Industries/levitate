package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

type badgesBody struct {
	Earned []struct {
		BadgeKey    string `json:"badge_key"`
		Subject     string `json:"subject"`
		SubjectName string `json:"subject_name"`
		Tier        int    `json:"tier"`
	} `json:"earned"`
	Progress []struct {
		BadgeKey    string  `json:"badge_key"`
		Subject     string  `json:"subject"`
		SubjectName string  `json:"subject_name"`
		Current     float64 `json:"current"`
		NextTier    *int    `json:"next_tier"`
		Tiers       []int   `json:"tiers"`
	} `json:"progress"`
}

func getBadges(t *testing.T, url, token string) badgesBody {
	t.Helper()
	resp := doRequest(t, "GET", url+"/levitate/v1/badges", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /badges: got %d, want 200", resp.StatusCode)
	}
	var body badgesBody
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Earned == nil || body.Progress == nil {
		t.Fatalf("GET /badges: earned and progress must be lists, got %+v", body)
	}
	return body
}

func TestBadges_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/badges", "", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /badges (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestBadges_List_NoHistory(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_badges", "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")

	userID := testutil.User(t, pool)
	body := getBadges(t, srv.URL, testutil.SignedToken(t, userID, testSecret))
	if len(body.Earned) != 0 {
		t.Errorf("earned = %+v, want empty", body.Earned)
	}
	want := map[string]int{"workouts": 10, "streak_weeks": 2, "tonnage_kg": 10000}
	if len(body.Progress) != len(want) {
		t.Fatalf("progress = %+v, want one row per family and no movement rows", body.Progress)
	}
	for _, p := range body.Progress {
		next, ok := want[p.BadgeKey]
		if !ok || p.Current != 0 || p.NextTier == nil || *p.NextTier != next || len(p.Tiers) == 0 || p.Tiers[0] != next || p.Subject != "" {
			t.Errorf("progress row %+v, want current 0 toward %d", p, next)
		}
	}
}

func TestBadges_List_MidwayAndFullyEarned(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_badges", "exercise_log_notes", "set_logs", "workout_logs", "workout_exercises", "workouts", "users")
	ctx := context.Background()

	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	otherToken := testutil.SignedToken(t, otherID, testSecret)
	for _, tok := range []string{token, token, token, otherToken} {
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/workout-logs", tok,
			`{"duration_seconds":600,"sets":[{"movement_name":"Squat","set_number":1,"weight":100,"weight_unit":"kg","reps":5}]}`)
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create log: got %d, want 201", resp.StatusCode)
		}
	}
	// Every workouts tier earned (as if a long history were later deleted), a
	// movement badge, and badges of another user that must never show.
	for _, tier := range []int{10, 25, 50, 100, 250, 500, 1000} {
		if _, err := pool.Exec(ctx, `INSERT INTO user_badges (user_id, badge_key, tier, earned_at) VALUES ($1, 'workouts', $2, now())`, userID, tier); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO user_badges (user_id, badge_key, subject, tier, earned_at) VALUES ($1, 'movement_sessions', 'name:squat', 10, now())`, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO user_badges (user_id, badge_key, tier, earned_at) VALUES ($1, 'streak_weeks', 2, now())`, otherID); err != nil {
		t.Fatal(err)
	}

	body := getBadges(t, srv.URL, token)
	if len(body.Earned) != 8 {
		t.Fatalf("earned = %+v, want the user's 8 badges only", body.Earned)
	}
	for _, b := range body.Earned {
		if b.BadgeKey == "streak_weeks" {
			t.Errorf("earned another user's badge: %+v", b)
		}
		if b.BadgeKey == "movement_sessions" && (b.Subject != "name:squat" || b.SubjectName != "Squat") {
			t.Errorf("movement badge = %+v, want subject name:squat named Squat", b)
		}
	}

	next := func(n int) *int { return &n }
	want := map[string]struct {
		current float64
		next    *int
	}{
		"workouts":          {3, nil},     // fully earned
		"streak_weeks":      {1, next(2)}, // the other user's tier 2 doesn't count
		"tonnage_kg":        {1500, next(10000)},
		"movement_sessions": {3, next(25)}, // tier 10 earned, so 25 is next
	}
	if len(body.Progress) != len(want) {
		t.Fatalf("progress = %+v, want %d rows", body.Progress, len(want))
	}
	for _, p := range body.Progress {
		w, ok := want[p.BadgeKey]
		if !ok || p.Current != w.current || (p.NextTier == nil) != (w.next == nil) || (w.next != nil && *p.NextTier != *w.next) {
			t.Errorf("progress %s = %+v (next %v), want current %v next %v", p.BadgeKey, p, p.NextTier, w.current, w.next)
		}
		if p.BadgeKey == "movement_sessions" && (p.Subject != "name:squat" || p.SubjectName != "Squat" || len(p.Tiers) != 4) {
			t.Errorf("movement progress = %+v, want name:squat named Squat with 4 tiers", p)
		}
	}

	other := getBadges(t, srv.URL, otherToken)
	if len(other.Earned) != 1 || other.Earned[0].BadgeKey != "streak_weeks" {
		t.Errorf("other user's earned = %+v, want only their streak badge", other.Earned)
	}
}
