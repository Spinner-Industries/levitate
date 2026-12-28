package handlers_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ── GET /weekly-queue ─────────────────────────────────────────────────────────

func TestWeeklyQueue_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/weekly-queue", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /weekly-queue (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWeeklyQueue_List_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "weekly_queue_seeded", "weekly_queue_items", "recurring_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/weekly-queue", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /weekly-queue: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("expected empty queue for new user, got %d items", len(items))
	}
}

func TestWeeklyQueue_List_IsolatedByUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "weekly_queue_seeded", "weekly_queue_items", "recurring_workouts", "users")

	user1ID := testutil.User(t, pool)
	token1 := testutil.SignedToken(t, user1ID, testSecret)
	user2ID := testutil.User(t, pool)
	token2 := testutil.SignedToken(t, user2ID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/weekly-queue", token1, `{}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("add to queue as user1: got %d, want 201", r1.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/weekly-queue", token2, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /weekly-queue as user2: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("user2 should not see user1's queue items, got %d items", len(items))
	}
}

func TestWeeklyQueue_List_AutoPopulatesFromRecurring(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "weekly_queue_seeded", "weekly_queue_items", "recurring_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	// Create a recurring workout with 2 times per week.
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/recurring-workouts", token,
		`{"times_per_week":2}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create recurring workout: got %d, want 201", r1.StatusCode)
	}

	// First queue request should auto-populate 2 items.
	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/weekly-queue", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /weekly-queue: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) != 2 {
		t.Errorf("expected 2 auto-populated items, got %d", len(items))
	}

	// Second request must not duplicate.
	resp2 := doRequest(t, "GET", srv.URL+"/levitate/v1/weekly-queue", token, "")
	defer resp2.Body.Close()
	var items2 []map[string]any
	json.NewDecoder(resp2.Body).Decode(&items2)
	if len(items2) != 2 {
		t.Errorf("expected 2 items on second request (no duplicates), got %d", len(items2))
	}
}

// ── POST /weekly-queue ────────────────────────────────────────────────────────

func TestWeeklyQueue_Add_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/weekly-queue", "", `{}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /weekly-queue (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWeeklyQueue_Add(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "weekly_queue_seeded", "weekly_queue_items", "recurring_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/weekly-queue", token, `{}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /weekly-queue: got %d, want 201", resp.StatusCode)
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
}

func TestWeeklyQueue_Add_BadJSON(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "weekly_queue_seeded", "weekly_queue_items", "recurring_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/weekly-queue", token, "not-json{{{")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /weekly-queue bad JSON: got %d, want 400", resp.StatusCode)
	}
}

// ── DELETE /weekly-queue/{id} ─────────────────────────────────────────────────

func TestWeeklyQueue_Remove_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/weekly-queue/00000000-0000-0000-0000-000000000000",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE /weekly-queue/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWeeklyQueue_Remove(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "weekly_queue_seeded", "weekly_queue_items", "recurring_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/weekly-queue", token, `{}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("add to queue: got %d, want 201", r1.StatusCode)
	}
	var added map[string]any
	json.NewDecoder(r1.Body).Decode(&added)
	id := added["id"].(string)

	r2 := doRequest(t, "DELETE", srv.URL+"/levitate/v1/weekly-queue/"+id, token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /weekly-queue/%s: got %d, want 204", id, r2.StatusCode)
	}

	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/weekly-queue", token, "")
	defer r3.Body.Close()
	var items []map[string]any
	json.NewDecoder(r3.Body).Decode(&items)
	for _, it := range items {
		if it["id"] == id {
			t.Errorf("item %s should have been removed from the queue", id)
		}
	}
}

func TestWeeklyQueue_Remove_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "weekly_queue_seeded", "weekly_queue_items", "recurring_workouts", "users")

	user1ID := testutil.User(t, pool)
	token1 := testutil.SignedToken(t, user1ID, testSecret)
	user2ID := testutil.User(t, pool)
	token2 := testutil.SignedToken(t, user2ID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/weekly-queue", token1, `{}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("add to queue as user1: got %d, want 201", r1.StatusCode)
	}
	var added map[string]any
	json.NewDecoder(r1.Body).Decode(&added)
	id := added["id"].(string)

	r2 := doRequest(t, "DELETE", srv.URL+"/levitate/v1/weekly-queue/"+id, token2, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNotFound {
		t.Fatalf("DELETE other user's queue item: got %d, want 404", r2.StatusCode)
	}
}

// ── POST /weekly-queue/{id}/assign ────────────────────────────────────────────

func TestWeeklyQueue_AssignDate_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/weekly-queue/00000000-0000-0000-0000-000000000000/assign",
		"", `{"date":"2026-06-01"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /weekly-queue/{id}/assign (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestWeeklyQueue_AssignDate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "weekly_queue_seeded", "weekly_queue_items", "recurring_workouts", "scheduled_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/weekly-queue", token, `{}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("add to queue: got %d, want 201", r1.StatusCode)
	}
	var added map[string]any
	json.NewDecoder(r1.Body).Decode(&added)
	id := added["id"].(string)

	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/weekly-queue/"+id+"/assign", token,
		`{"date":"2026-07-04"}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusCreated {
		t.Fatalf("POST /weekly-queue/%s/assign: got %d, want 201", id, r2.StatusCode)
	}
	var sw map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&sw); err != nil {
		t.Fatalf("decode scheduled workout: %v", err)
	}
	if sw["id"] == nil || sw["id"] == "" {
		t.Errorf("expected non-empty scheduled workout id")
	}
	if sw["user_id"] != userID {
		t.Errorf("scheduled workout user_id: got %v, want %s", sw["user_id"], userID)
	}
}

func TestWeeklyQueue_AssignDate_MissingDate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "weekly_queue_seeded", "weekly_queue_items", "recurring_workouts", "scheduled_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/weekly-queue", token, `{}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("add to queue: got %d, want 201", r1.StatusCode)
	}
	var added map[string]any
	json.NewDecoder(r1.Body).Decode(&added)
	id := added["id"].(string)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/weekly-queue/"+id+"/assign", token, `{}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("assign missing date: got %d, want 400", resp.StatusCode)
	}
}

func TestWeeklyQueue_AssignDate_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "weekly_queue_seeded", "weekly_queue_items", "recurring_workouts", "scheduled_workouts", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/weekly-queue/00000000-0000-0000-0000-000000000099/assign",
		token, `{"date":"2026-07-04"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("assign non-existent item: got %d, want 404", resp.StatusCode)
	}
}

func TestWeeklyQueue_AssignDate_MalformedDate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "scheduled_workouts", "weekly_queue_seeded", "weekly_queue_items", "recurring_workouts", "users")
	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/weekly-queue", token, `{}`)
	defer r1.Body.Close()
	var added map[string]any
	json.NewDecoder(r1.Body).Decode(&added)
	id := added["id"].(string)

	for _, date := range badDates {
		wantBadDate(t, doRequest(t, "POST", srv.URL+"/levitate/v1/weekly-queue/"+id+"/assign", token,
			`{"date":"`+date+`"}`), date, "date must be YYYY-MM-DD")
	}
	if queued, scheduled := countRows(t, pool, "weekly_queue_items"), countRows(t, pool, "scheduled_workouts"); queued != 1 || scheduled != 0 {
		t.Errorf("after malformed dates: %d queued, %d scheduled, want 1 and 0", queued, scheduled)
	}
}
