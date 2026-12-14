package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── MarketplaceList ──────────────────────────────────────────────────────────

func TestProgressions_MarketplaceList_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/progressions", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /progressions (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestProgressions_MarketplaceList(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "progression_enrollments", "progressions", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/progressions", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /progressions: got %d, want 200", resp.StatusCode)
	}
	var progressions []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&progressions); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(progressions) != 0 {
		t.Errorf("expected empty marketplace list, got %d", len(progressions))
	}
}

// ─── GetByID ─────────────────────────────────────────────────────────────────

func TestProgressions_GetByID_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/progressions/00000000-0000-0000-0000-000000000000",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /progressions/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestProgressions_GetByID_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "progression_enrollments", "progressions", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/progressions/00000000-0000-0000-0000-000000000000",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /progressions/nonexistent: got %d, want 404", resp.StatusCode)
	}
}

func TestProgressions_GetByID(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "progression_enrollments", "progressions", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", token,
		`{"name":"Public Prog"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create progression: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "GET", srv.URL+"/levitate/v1/progressions/"+id, token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("GET /progressions/%s: got %d, want 200", id, r2.StatusCode)
	}
	var p map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&p); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if p["id"] != id {
		t.Errorf("id: got %v, want %s", p["id"], id)
	}
}

// TestProgressions_GetByID_OtherUsers shows another user's progression only
// when it is a Marketplace listing or one they were enrolled in, finished
// enrollments included: My Progressions fetches each enrollment's (#3384).
func TestProgressions_GetByID_OtherUsers(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "progression_enrollments", "progressions", "users")
	ctx := context.Background()

	authorID := testutil.User(t, pool)
	viewerID := testutil.User(t, pool)
	token := testutil.SignedToken(t, viewerID, testSecret)

	insert := func(name string, marketplace bool) string {
		var id string
		if err := pool.QueryRow(ctx,
			`INSERT INTO progressions (name, created_by, is_marketplace) VALUES ($1, $2, $3) RETURNING id`,
			name, authorID, marketplace,
		).Scan(&id); err != nil {
			t.Fatalf("insert progression: %v", err)
		}
		return id
	}
	privateID := insert("Private Prog", false)
	marketplaceID := insert("Marketplace Prog", true)
	enrolledID := insert("Enrolled Prog", false)
	if _, err := pool.Exec(ctx,
		`INSERT INTO progression_enrollments (user_id, progression_id, start_date, status)
		 VALUES ($1, $2, current_date, 'completed')`,
		viewerID, enrolledID,
	); err != nil {
		t.Fatalf("insert enrollment: %v", err)
	}

	for _, tc := range []struct {
		name, id string
		want     int
	}{
		{"private", privateID, http.StatusNotFound},
		{"marketplace", marketplaceID, http.StatusOK},
		{"enrolled", enrolledID, http.StatusOK},
	} {
		resp := doRequest(t, "GET", srv.URL+"/levitate/v1/progressions/"+tc.id, token, "")
		resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Errorf("GET another user's %s progression: got %d, want %d", tc.name, resp.StatusCode, tc.want)
		}
	}
}

// ─── MyList ───────────────────────────────────────────────────────────────────

func TestProgressions_MyList_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-progressions", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /my-progressions (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestProgressions_MyList(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "progression_enrollments", "progressions", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-progressions", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /my-progressions: got %d, want 200", resp.StatusCode)
	}
	var progressions []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&progressions); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(progressions) != 0 {
		t.Errorf("expected empty list for new user, got %d", len(progressions))
	}
}

// ─── MyCreate ────────────────────────────────────────────────────────────────

func TestProgressions_MyCreate_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", "",
		`{"name":"My Progression"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /my-progressions (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestProgressions_MyCreate_BadBody(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "progression_enrollments", "progressions", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", token, "not-json{{{")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /my-progressions bad body: got %d, want 400", resp.StatusCode)
	}
}

func TestProgressions_MyCreate_MissingName(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "progression_enrollments", "progressions", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", token, `{}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /my-progressions missing name: got %d, want 400", resp.StatusCode)
	}
}

func TestProgressions_MyCreate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "progression_enrollments", "progressions", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", token,
		`{"name":"Strength Builder","total_weeks":8,"workouts_per_week":4}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-progressions: got %d, want 201", resp.StatusCode)
	}
	var p map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if p["name"] != "Strength Builder" {
		t.Errorf("name: got %v, want Strength Builder", p["name"])
	}
	if p["total_weeks"] != float64(8) {
		t.Errorf("total_weeks: got %v, want 8", p["total_weeks"])
	}
	if p["id"] == nil || p["id"] == "" {
		t.Errorf("expected non-empty id, got %v", p["id"])
	}
	if p["source"] != "custom" {
		t.Errorf("source: got %v, want custom (normalized default)", p["source"])
	}
}

// ─── MyGet ────────────────────────────────────────────────────────────────────

func TestProgressions_MyGet_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/my-progressions/00000000-0000-0000-0000-000000000000",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /my-progressions/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestProgressions_MyGet(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "progression_enrollments", "progressions", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", token,
		`{"name":"My Prog"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create progression: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "GET", srv.URL+"/levitate/v1/my-progressions/"+id, token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("GET /my-progressions/%s: got %d, want 200", id, r2.StatusCode)
	}
	var p map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&p); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if p["id"] != id {
		t.Errorf("id: got %v, want %s", p["id"], id)
	}
}

func TestProgressions_MyGet_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "progression_enrollments", "progressions", "users")

	user1ID := testutil.User(t, pool)
	token1 := testutil.SignedToken(t, user1ID, testSecret)

	user2ID := testutil.User(t, pool)
	token2 := testutil.SignedToken(t, user2ID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", token1,
		`{"name":"User1 Prog"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create progression: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "GET", srv.URL+"/levitate/v1/my-progressions/"+id, token2, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNotFound {
		t.Fatalf("GET other user's progression: got %d, want 404", r2.StatusCode)
	}
}

// ─── MyUpdate ────────────────────────────────────────────────────────────────

func TestProgressions_MyUpdate_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/my-progressions/00000000-0000-0000-0000-000000000000",
		"", `{"name":"Updated"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /my-progressions/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestProgressions_MyUpdate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "progression_enrollments", "progressions", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", token,
		`{"name":"Original Name","total_weeks":6}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create progression: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-progressions/"+id, token,
		`{"name":"Updated Name","total_weeks":12}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /my-progressions/%s: got %d, want 200", id, r2.StatusCode)
	}
	var updated map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&updated); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if updated["name"] != "Updated Name" {
		t.Errorf("name: got %v, want Updated Name", updated["name"])
	}
	if updated["total_weeks"] != float64(12) {
		t.Errorf("total_weeks: got %v, want 12", updated["total_weeks"])
	}
	// Update creates a new version row; the returned id should differ from the original.
	if updated["id"] == id {
		t.Errorf("expected new version id after update, still got original id %s", id)
	}
	if updated["version"] != float64(2) {
		t.Errorf("version: got %v, want 2", updated["version"])
	}
}

// ─── MyDelete ────────────────────────────────────────────────────────────────

func TestProgressions_MyDelete_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/my-progressions/00000000-0000-0000-0000-000000000000",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE /my-progressions/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestProgressions_MyDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "progression_enrollments", "progressions", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", token,
		`{"name":"To Delete"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create progression: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "DELETE", srv.URL+"/levitate/v1/my-progressions/"+id, token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /my-progressions/%s: got %d, want 204", id, r2.StatusCode)
	}

	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/my-progressions/"+id, token, "")
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusNotFound {
		t.Fatalf("GET deleted progression: got %d, want 404", r3.StatusCode)
	}
}

// ─── Enrollment-gated access ─────────────────────────────────────────────────

func createTestProgressionEnrollment(t *testing.T, db testutil.DBTX, userID, progressionID string) string {
	t.Helper()
	var id string
	if err := db.QueryRow(context.Background(),
		`INSERT INTO progression_enrollments (user_id, progression_id, status)
		 VALUES ($1, $2, 'active') RETURNING id`,
		userID, progressionID,
	).Scan(&id); err != nil {
		t.Fatalf("createTestProgressionEnrollment: %v", err)
	}
	return id
}

// TestProgressions_MyGet_EnrollmentGrant verifies that a client with an active
// progression_enrollment can read the coach's progression via /my-progressions/{id}.
func TestProgressions_MyGet_EnrollmentGrant(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "progression_enrollments", "progressions", "users")

	coachID := testutil.User(t, pool)
	clientID := testutil.User(t, pool)
	coachToken := testutil.SignedToken(t, coachID, testSecret)
	clientToken := testutil.SignedToken(t, clientID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", coachToken,
		`{"name":"Coach Prog Grant"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create progression: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	progressionID := created["id"].(string)

	createTestProgressionEnrollment(t, pool, clientID, progressionID)

	r2 := doRequest(t, "GET", srv.URL+"/levitate/v1/my-progressions/"+progressionID, clientToken, "")
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("enrolled client GET /my-progressions/%s: got %d, want 200", progressionID, r2.StatusCode)
	}
	var p map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&p); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if p["id"] != progressionID {
		t.Errorf("id: got %v, want %s", p["id"], progressionID)
	}
}

// TestProgressions_MyGet_InactiveEnrollment verifies that once an enrollment is
// deactivated (status != 'active'), the client can no longer read the progression.
func TestProgressions_MyGet_InactiveEnrollment(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "progression_enrollments", "progressions", "users")

	coachID := testutil.User(t, pool)
	clientID := testutil.User(t, pool)
	coachToken := testutil.SignedToken(t, coachID, testSecret)
	clientToken := testutil.SignedToken(t, clientID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", coachToken,
		`{"name":"Coach Prog Inactive"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create progression: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	progressionID := created["id"].(string)

	enrollmentID := createTestProgressionEnrollment(t, pool, clientID, progressionID)

	r2 := doRequest(t, "GET", srv.URL+"/levitate/v1/my-progressions/"+progressionID, clientToken, "")
	r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("before deactivation: got %d, want 200", r2.StatusCode)
	}

	if _, err := pool.Exec(context.Background(),
		`UPDATE progression_enrollments SET status='completed' WHERE id=$1`, enrollmentID); err != nil {
		t.Fatalf("deactivate enrollment: %v", err)
	}

	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/my-progressions/"+progressionID, clientToken, "")
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusNotFound {
		t.Fatalf("after deactivation: got %d, want 404", r3.StatusCode)
	}
}

// TestProgressions_MyList_IncludesEnrolled verifies that /my-progressions returns
// progressions the caller is enrolled in, in addition to their own.
func TestProgressions_MyList_IncludesEnrolled(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "progression_enrollments", "progressions", "users")

	coachID := testutil.User(t, pool)
	clientID := testutil.User(t, pool)
	coachToken := testutil.SignedToken(t, coachID, testSecret)
	clientToken := testutil.SignedToken(t, clientID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", coachToken,
		`{"name":"Coach Prog List"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create coach progression: got %d, want 201", r1.StatusCode)
	}
	var coachCreated map[string]any
	json.NewDecoder(r1.Body).Decode(&coachCreated)
	coachProgressionID := coachCreated["id"].(string)

	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-progressions", clientToken,
		`{"name":"Client Own Prog"}`)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusCreated {
		t.Fatalf("create own progression: got %d, want 201", r2.StatusCode)
	}
	var clientCreated map[string]any
	json.NewDecoder(r2.Body).Decode(&clientCreated)
	clientProgressionID := clientCreated["id"].(string)

	createTestProgressionEnrollment(t, pool, clientID, coachProgressionID)

	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/my-progressions", clientToken, "")
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("GET /my-progressions: got %d, want 200", r3.StatusCode)
	}
	var progressions []map[string]any
	if err := json.NewDecoder(r3.Body).Decode(&progressions); err != nil {
		t.Fatalf("decode: %v", err)
	}

	ids := make(map[string]bool)
	for _, p := range progressions {
		ids[p["id"].(string)] = true
	}
	if !ids[clientProgressionID] {
		t.Errorf("expected own progression %s in list", clientProgressionID)
	}
	if !ids[coachProgressionID] {
		t.Errorf("expected enrolled progression %s in list", coachProgressionID)
	}
}
