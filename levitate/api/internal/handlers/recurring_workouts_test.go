package handlers_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ── GET /recurring-workouts ───────────────────────────────────────────────────

func TestRecurringWorkouts_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/recurring-workouts", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /recurring-workouts (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestRecurringWorkouts_List_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "recurring_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/recurring-workouts", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /recurring-workouts: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("expected empty list for new user, got %d items", len(items))
	}
}

// ── POST /recurring-workouts ──────────────────────────────────────────────────

func TestRecurringWorkouts_Create_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/recurring-workouts", "",
		`{"times_per_week":3}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /recurring-workouts (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestRecurringWorkouts_Create(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "recurring_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/recurring-workouts", token,
		`{"times_per_week":2}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /recurring-workouts: got %d, want 201", resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["id"] == nil || item["id"] == "" {
		t.Errorf("expected non-empty id, got %v", item["id"])
	}
	if item["user_id"] != userID {
		t.Errorf("user_id: got %v, want %s", item["user_id"], userID)
	}
	if v, _ := item["times_per_week"].(float64); int(v) != 2 {
		t.Errorf("times_per_week: got %v, want 2", item["times_per_week"])
	}
}

func TestRecurringWorkouts_Create_BadTimesPerWeek(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "recurring_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	for _, body := range []string{`{"times_per_week":0}`, `{"times_per_week":8}`} {
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/recurring-workouts", token, body)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("POST with %s: got %d, want 400", body, resp.StatusCode)
		}
	}
}

func TestRecurringWorkouts_Create_BadJSON(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "recurring_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/recurring-workouts", token, "not-json")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST bad JSON: got %d, want 400", resp.StatusCode)
	}
}

// ── PUT /recurring-workouts/{id} ──────────────────────────────────────────────

func TestRecurringWorkouts_Update_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/recurring-workouts/00000000-0000-0000-0000-000000000000",
		"", `{"times_per_week":1}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /recurring-workouts/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestRecurringWorkouts_Update(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "recurring_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/recurring-workouts", token,
		`{"times_per_week":1}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/recurring-workouts/"+id, token,
		`{"times_per_week":3}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /recurring-workouts/%s: got %d, want 200", id, r2.StatusCode)
	}
	var updated map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&updated); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if v, _ := updated["times_per_week"].(float64); int(v) != 3 {
		t.Errorf("times_per_week after update: got %v, want 3", updated["times_per_week"])
	}
}

func TestRecurringWorkouts_Update_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "recurring_workouts", "users")

	user1ID := testutil.User(t, pool)
	token1 := testutil.SignedToken(t, user1ID, testSecret)
	user2ID := testutil.User(t, pool)
	token2 := testutil.SignedToken(t, user2ID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/recurring-workouts", token1,
		`{"times_per_week":2}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create as user1: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/recurring-workouts/"+id, token2,
		`{"times_per_week":1}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT other user's recurring workout: got %d, want 404", r2.StatusCode)
	}
}

// ── DELETE /recurring-workouts/{id} ──────────────────────────────────────────

func TestRecurringWorkouts_Delete_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/recurring-workouts/00000000-0000-0000-0000-000000000000",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE /recurring-workouts/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestRecurringWorkouts_Delete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "recurring_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/recurring-workouts", token,
		`{"times_per_week":1}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "DELETE", srv.URL+"/levitate/v1/recurring-workouts/"+id, token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /recurring-workouts/%s: got %d, want 204", id, r2.StatusCode)
	}

	// Verify it no longer appears in the list.
	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/recurring-workouts", token, "")
	defer r3.Body.Close()
	var items []map[string]any
	json.NewDecoder(r3.Body).Decode(&items)
	if len(items) != 0 {
		t.Errorf("expected 0 items after delete, got %d", len(items))
	}
}

func TestRecurringWorkouts_Delete_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "recurring_workouts", "users")

	user1ID := testutil.User(t, pool)
	token1 := testutil.SignedToken(t, user1ID, testSecret)
	user2ID := testutil.User(t, pool)
	token2 := testutil.SignedToken(t, user2ID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/recurring-workouts", token1,
		`{"times_per_week":1}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create as user1: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "DELETE", srv.URL+"/levitate/v1/recurring-workouts/"+id, token2, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNotFound {
		t.Fatalf("DELETE other user's recurring workout: got %d, want 404", r2.StatusCode)
	}
}
