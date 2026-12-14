package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

func fitnessToken(t *testing.T, pool *pgxpool.Pool, userID string) string {
	t.Helper()
	testutil.EnsureProfile(t, pool, userID)
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO user_entitlements (user_id, axis, tier, expires_at, source)
		 VALUES ($1, 'features', 'plus', NULL, 'test')`,
		userID,
	); err != nil {
		t.Fatalf("seed features entitlement: %v", err)
	}
	return testutil.SignedToken(t, userID, testSecret)
}

// ── helpers ──────────────────────────────────────────────────────────────────

func createGoalJSON(title, category, targetDate string) string {
	return fmt.Sprintf(`{"title":%q,"category":%q,"target_date":%q}`, title, category, targetDate)
}

func doRequest(t *testing.T, method, url, token, body string) *http.Response {
	t.Helper()
	var req *http.Request
	if body != "" {
		req, _ = http.NewRequest(method, url, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req, _ = http.NewRequest(method, url, nil)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, url, err)
	}
	return resp
}

// ── GET /fitness-goals ────────────────────────────────────────────────────────

func TestFitnessGoals_List_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "fitness_goals", "user_entitlements", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := fitnessToken(t, pool, userID)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/fitness-goals", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /fitness-goals: got %d, want 200", resp.StatusCode)
	}
	var goals []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&goals); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(goals) != 0 {
		t.Errorf("expected empty list, got %d goals", len(goals))
	}
}

func TestFitnessGoals_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/fitness-goals", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /fitness-goals without token: got %d, want 401", resp.StatusCode)
	}
}

// ── POST /fitness-goals ───────────────────────────────────────────────────────

func TestFitnessGoals_Create(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "fitness_goals", "user_entitlements", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := fitnessToken(t, pool, userID)

	body := createGoalJSON("Run a 5K", "endurance_event", "2026-12-31")
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/fitness-goals", token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /fitness-goals: got %d, want 201", resp.StatusCode)
	}
	var goal map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&goal); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if goal["title"] != "Run a 5K" {
		t.Errorf("title: got %q, want %q", goal["title"], "Run a 5K")
	}
	if goal["status"] != "active" {
		t.Errorf("status: got %q, want %q", goal["status"], "active")
	}
}

func TestFitnessGoals_Create_MissingTitle(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "fitness_goals", "user_entitlements", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := fitnessToken(t, pool, userID)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/fitness-goals", token,
		`{"category":"strength_milestone","target_date":"2026-12-31"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /fitness-goals missing title: got %d, want 400", resp.StatusCode)
	}
}

func TestFitnessGoals_Create_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/fitness-goals", "",
		createGoalJSON("Run a 5K", "endurance_event", "2026-12-31"))
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /fitness-goals without token: got %d, want 401", resp.StatusCode)
	}
}

// ── PUT /fitness-goals/{id} ───────────────────────────────────────────────────

func TestFitnessGoals_Update(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "fitness_goals", "user_entitlements", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := fitnessToken(t, pool, userID)

	// Create a goal first.
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/fitness-goals", token,
		createGoalJSON("Run a 5K", "endurance_event", "2026-12-31"))
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create goal: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	// Update it.
	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/fitness-goals/"+id, token,
		createGoalJSON("Run a 10K", "endurance_event", "2026-12-31"))
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /fitness-goals/%s: got %d, want 200", id, r2.StatusCode)
	}
	var updated map[string]any
	json.NewDecoder(r2.Body).Decode(&updated)
	if updated["title"] != "Run a 10K" {
		t.Errorf("title: got %q, want %q", updated["title"], "Run a 10K")
	}
}

func TestFitnessGoals_Update_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "fitness_goals", "user_entitlements", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := fitnessToken(t, pool, userID)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/fitness-goals/00000000-0000-0000-0000-000000000000",
		token, createGoalJSON("Run", "endurance_event", "2026-12-31"))
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT nonexistent goal: got %d, want 404", resp.StatusCode)
	}
}

func TestFitnessGoals_Update_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/fitness-goals/00000000-0000-0000-0000-000000000000",
		"", createGoalJSON("Run", "endurance_event", "2026-12-31"))
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT without token: got %d, want 401", resp.StatusCode)
	}
}

// ── DELETE /fitness-goals/{id} ────────────────────────────────────────────────

func TestFitnessGoals_Delete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "fitness_goals", "user_entitlements", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := fitnessToken(t, pool, userID)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/fitness-goals", token,
		createGoalJSON("Deadlift 200kg", "strength_milestone", "2026-09-01"))
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "DELETE", srv.URL+"/levitate/v1/fitness-goals/"+id, token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /fitness-goals/%s: got %d, want 204", id, r2.StatusCode)
	}

	// Confirm it's gone from the list.
	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/fitness-goals", token, "")
	defer r3.Body.Close()
	var goals []map[string]any
	json.NewDecoder(r3.Body).Decode(&goals)
	if len(goals) != 0 {
		t.Errorf("expected 0 goals after delete, got %d", len(goals))
	}
}

func TestFitnessGoals_Delete_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/fitness-goals/00000000-0000-0000-0000-000000000000",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE without token: got %d, want 401", resp.StatusCode)
	}
}

// ── PUT /fitness-goals/{id}/complete ─────────────────────────────────────────

func TestFitnessGoals_Complete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "fitness_goals", "user_entitlements", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := fitnessToken(t, pool, userID)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/fitness-goals", token,
		createGoalJSON("Bench 100kg", "strength_milestone", "2026-08-01"))
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/fitness-goals/"+id+"/complete", token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /complete: got %d, want 200", r2.StatusCode)
	}
	var updated map[string]any
	json.NewDecoder(r2.Body).Decode(&updated)
	if updated["status"] != "completed" {
		t.Errorf("status: got %q, want completed", updated["status"])
	}
}

func TestFitnessGoals_Complete_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/fitness-goals/00000000-0000-0000-0000-000000000000/complete",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /complete without token: got %d, want 401", resp.StatusCode)
	}
}

// ── PUT /fitness-goals/{id}/abandon ──────────────────────────────────────────

func TestFitnessGoals_Abandon(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "fitness_goals", "user_entitlements", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := fitnessToken(t, pool, userID)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/fitness-goals", token,
		createGoalJSON("Do a marathon", "endurance_event", "2027-01-01"))
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/fitness-goals/"+id+"/abandon", token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /abandon: got %d, want 200", r2.StatusCode)
	}
	var updated map[string]any
	json.NewDecoder(r2.Body).Decode(&updated)
	if updated["status"] != "abandoned" {
		t.Errorf("status: got %q, want abandoned", updated["status"])
	}
}

func TestFitnessGoals_Abandon_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/fitness-goals/00000000-0000-0000-0000-000000000000/abandon",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /abandon without token: got %d, want 401", resp.StatusCode)
	}
}

// Abandoned goals must not appear in the list (only active + completed).
func TestFitnessGoals_AbandonedNotInList(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "fitness_goals", "user_entitlements", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := fitnessToken(t, pool, userID)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/fitness-goals", token,
		createGoalJSON("Lose weight", "body_composition", "2026-06-01"))
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/fitness-goals/"+id+"/abandon", token, "")
	defer r2.Body.Close()

	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/fitness-goals", token, "")
	defer r3.Body.Close()
	var goals []map[string]any
	json.NewDecoder(r3.Body).Decode(&goals)
	if len(goals) != 0 {
		t.Errorf("expected abandoned goal excluded from list, got %d goals", len(goals))
	}
}
