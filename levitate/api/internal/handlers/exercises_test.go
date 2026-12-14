package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── Catalog ──────────────────────────────────────────────────────────────────

func TestExercises_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/exercises", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /exercises (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestExercises_List(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	ctx := context.Background()

	var movementID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO movements (name, category, icon, catalog_status)
		VALUES ('Category Test Press', 'Push', '', 'approved')
		RETURNING id`).Scan(&movementID); err != nil {
		t.Fatalf("insert movement: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM exercises WHERE movement_id=$1`, movementID)
		pool.Exec(ctx, `DELETE FROM movements WHERE id=$1`, movementID)
	})
	if _, err := pool.Exec(ctx, `
		INSERT INTO exercises (name, movement_id, movement_name, catalog_status)
		VALUES ('Category Test Bench Press', $1, 'Category Test Press', 'approved')`, movementID); err != nil {
		t.Fatalf("insert exercise: %v", err)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/exercises", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /exercises: got %d, want 200", resp.StatusCode)
	}
	var exercises []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&exercises); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(exercises) != 1 {
		t.Fatalf("expected one exercise, got %d", len(exercises))
	}
	if exercises[0]["movement_category"] != "Push" {
		t.Errorf("movement_category: got %v, want Push", exercises[0]["movement_category"])
	}
}

func TestExercises_DeletedScopesAndDeletedMovement(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()
	var activeMovementID, deletedMovementID string
	if err := pool.QueryRow(ctx, `INSERT INTO movements (name, catalog_status) VALUES ('active movement', 'approved') RETURNING id`).Scan(&activeMovementID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO movements (name, catalog_status, deleted_at) VALUES ('deleted movement', 'approved', now()) RETURNING id`).Scan(&deletedMovementID); err != nil {
		t.Fatal(err)
	}
	var activeID, deletedID, orphanedID string
	for _, row := range []struct {
		name, movementID string
		deleted          bool
		id               *string
	}{
		{"active exercise", activeMovementID, false, &activeID},
		{"deleted exercise", activeMovementID, true, &deletedID},
		{"orphaned exercise", deletedMovementID, false, &orphanedID},
	} {
		if err := pool.QueryRow(ctx, `INSERT INTO exercises (name, movement_id, movement_name, catalog_status, deleted_at) VALUES ($1,$2,$1,'approved',CASE WHEN $3 THEN now() END) RETURNING id`, row.name, row.movementID, row.deleted).Scan(row.id); err != nil {
			t.Fatal(err)
		}
	}

	for _, path := range []string{"/levitate/v1/exercises", "/levitate/v1/admin/exercises"} {
		resp := doRequest(t, "GET", srv.URL+path, token, "")
		var got []struct {
			ID string `json:"id"`
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: got %d", path, resp.StatusCode)
		}
		json.NewDecoder(resp.Body).Decode(&got)
		resp.Body.Close()
		if len(got) != 1 || got[0].ID != activeID {
			t.Fatalf("GET %s returned %#v; want only active exercise", path, got)
		}
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises?deleted=only", token, "")
	defer resp.Body.Close()
	var deleted []struct {
		ID string `json:"id"`
	}
	json.NewDecoder(resp.Body).Decode(&deleted)
	if resp.StatusCode != http.StatusOK || len(deleted) != 1 || deleted[0].ID != deletedID {
		t.Fatalf("deleted-only admin list: status=%d body=%#v", resp.StatusCode, deleted)
	}
}

func TestExercises_Clone_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/exercises/00000000-0000-0000-0000-000000000000/clone",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("POST /exercises/nonexistent/clone: got %d, want 404", resp.StatusCode)
	}
}

func TestExercises_Clone(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)

	// Create a catalog exercise to clone.
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", adminToken,
		`{"name":"Test Squat XQZT","exercise_type":"set","section":"main"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("admin create exercise: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	// Clone as a different user.
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/exercises/"+id+"/clone", token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusCreated {
		t.Fatalf("POST /exercises/%s/clone: got %d, want 201", id, r2.StatusCode)
	}
	var cloned map[string]any
	json.NewDecoder(r2.Body).Decode(&cloned)
	if cloned["name"] != "Copy of Test Squat XQZT" {
		t.Errorf("cloned name: got %v, want Copy of Test Squat XQZT", cloned["name"])
	}
	if cloned["is_custom"] != true {
		t.Errorf("is_custom: got %v, want true", cloned["is_custom"])
	}
	if cloned["catalog_status"] != "private" {
		t.Errorf("catalog_status: got %v, want private", cloned["catalog_status"])
	}
}

// TestExercises_Clone_OtherUsersCustom refuses to copy another user's custom
// exercise until it is approved catalog, and still copies one's own (#3384).
func TestExercises_Clone_OtherUsersCustom(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")
	ctx := context.Background()

	authorID := testutil.User(t, pool)
	viewerID := testutil.User(t, pool)
	authorToken := testutil.SignedToken(t, authorID, testSecret)
	viewerToken := testutil.SignedToken(t, viewerID, testSecret)

	insert := func(name, status string) string {
		var id string
		if err := pool.QueryRow(ctx,
			`INSERT INTO exercises (name, movement_name, exercise_type, is_custom, catalog_status, created_by)
			 VALUES ($1, $1, 'set', true, $2, $3) RETURNING id`,
			name, status, authorID,
		).Scan(&id); err != nil {
			t.Fatalf("insert exercise: %v", err)
		}
		return id
	}
	privateID := insert("Private Curl XQZT", "private")
	pendingID := insert("Pending Curl XQZT", "pending")
	approvedID := insert("Approved Curl XQZT", "approved")

	for _, tc := range []struct {
		name, id, token string
		want            int
	}{
		{"other user's private", privateID, viewerToken, http.StatusNotFound},
		{"other user's pending", pendingID, viewerToken, http.StatusNotFound},
		{"other user's approved", approvedID, viewerToken, http.StatusCreated},
		{"own private", privateID, authorToken, http.StatusCreated},
	} {
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/exercises/"+tc.id+"/clone", tc.token, "")
		resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Errorf("clone %s exercise: got %d, want %d", tc.name, resp.StatusCode, tc.want)
		}
	}

	var copies int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM exercises WHERE created_by = $1 AND name IN ('Copy of Private Curl XQZT', 'Copy of Pending Curl XQZT')`,
		viewerID,
	).Scan(&copies); err != nil {
		t.Fatalf("count copies: %v", err)
	}
	if copies != 0 {
		t.Errorf("copies of another user's custom exercises: got %d, want 0", copies)
	}
}

// ─── User custom exercises ────────────────────────────────────────────────────

func TestExercises_MyList_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-exercises", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /my-exercises (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestExercises_MyList(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-exercises", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /my-exercises: got %d, want 200", resp.StatusCode)
	}
	var exercises []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&exercises); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(exercises) != 0 {
		t.Errorf("expected empty list for new user, got %d exercises", len(exercises))
	}
}

func TestExercises_MyCreate_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-exercises", "",
		`{"name":"My Lunge","exercise_type":"set","section":"main"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /my-exercises (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestExercises_MyCreate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-exercises", token,
		`{"name":"My Custom Lunge XQZT","exercise_type":"set","section":"main"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-exercises: got %d, want 201", resp.StatusCode)
	}
	var e map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&e); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if e["name"] != "My Custom Lunge XQZT" {
		t.Errorf("name: got %v, want My Custom Lunge XQZT", e["name"])
	}
	if e["is_custom"] != true {
		t.Errorf("is_custom: got %v, want true", e["is_custom"])
	}
	if e["catalog_status"] != "private" {
		t.Errorf("catalog_status: got %v, want private", e["catalog_status"])
	}
	if e["is_bilateral"] != true {
		t.Errorf("is_bilateral: got %v, want true when omitted", e["is_bilateral"])
	}
}

func TestExercises_MyCreate_ExplicitUnilateral(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-exercises", token,
		`{"name":"My Unilateral Lunge XQZT","exercise_type":"set","is_bilateral":false}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-exercises: got %d, want 201", resp.StatusCode)
	}
	var e map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&e); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if e["is_bilateral"] != false {
		t.Errorf("is_bilateral: got %v, want false", e["is_bilateral"])
	}
}

func TestExercises_MyCreate_MissingName(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-exercises", token,
		`{"exercise_type":"set","section":"main"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /my-exercises missing name: got %d, want 400", resp.StatusCode)
	}
}

func TestExercises_MyUpdate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-exercises", token,
		`{"name":"My Press XQZT","exercise_type":"set","section":"main","is_bilateral":false}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create exercise: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-exercises/"+id, token,
		`{"name":"My Incline Press XQZT","exercise_type":"set","section":"main"}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /my-exercises/%s: got %d, want 200", id, r2.StatusCode)
	}
	var updated map[string]any
	json.NewDecoder(r2.Body).Decode(&updated)
	if updated["name"] != "My Incline Press XQZT" {
		t.Errorf("name: got %v, want My Incline Press XQZT", updated["name"])
	}
	if updated["is_bilateral"] != false || updated["laterality"] != "unilateral" {
		t.Errorf("is_bilateral, laterality: got %v, %v, want false, unilateral kept when omitted from full update", updated["is_bilateral"], updated["laterality"])
	}
}

func TestExercises_MyUpdate_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	user1ID := testutil.User(t, pool)
	token1 := testutil.SignedToken(t, user1ID, testSecret)

	user2ID := testutil.User(t, pool)
	token2 := testutil.SignedToken(t, user2ID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-exercises", token1,
		`{"name":"User1 Exercise XQZT","exercise_type":"set","section":"main"}`)
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-exercises/"+id, token2,
		`{"name":"Stolen","exercise_type":"set","section":"main"}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT other user's exercise: got %d, want 404", r2.StatusCode)
	}
}

func TestExercises_MySubmit(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-exercises", token,
		`{"name":"My Handstand Push-up XQZT","exercise_type":"set","section":"main"}`)
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-exercises/"+id+"/submit", token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /my-exercises/%s/submit: got %d, want 200", id, r2.StatusCode)
	}
	var e map[string]any
	json.NewDecoder(r2.Body).Decode(&e)
	if e["catalog_status"] != "pending" {
		t.Errorf("catalog_status after submit: got %v, want pending", e["catalog_status"])
	}
}

func TestExercises_MyDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-exercises", token,
		`{"name":"Temp Exercise XQZT","exercise_type":"set","section":"main"}`)
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "DELETE", srv.URL+"/levitate/v1/my-exercises/"+id, token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /my-exercises/%s: got %d, want 204", id, r2.StatusCode)
	}

	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/my-exercises", token, "")
	defer r3.Body.Close()
	var exercises []map[string]any
	json.NewDecoder(r3.Body).Decode(&exercises)
	if len(exercises) != 0 {
		t.Errorf("expected empty list after delete, got %d", len(exercises))
	}
}

// ─── Admin ────────────────────────────────────────────────────────────────────

func TestExercises_AdminList_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /admin/exercises (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestExercises_AdminList_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET /admin/exercises (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestExercises_AdminList(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	// Create an approved and a pending exercise.
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"AdminList Approved XQZT","exercise_type":"set","section":"main"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create approved exercise: got %d", r1.StatusCode)
	}

	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"AdminList Pending XQZT","exercise_type":"set","section":"main","catalog_status":"pending"}`)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusCreated {
		t.Fatalf("create pending exercise: got %d", r2.StatusCode)
	}

	// No filter — both exercises returned.
	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises", token, "")
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/exercises: got %d, want 200", r3.StatusCode)
	}
	var all []map[string]any
	if err := json.NewDecoder(r3.Body).Decode(&all); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(all) < 2 {
		t.Errorf("expected at least 2 exercises, got %d", len(all))
	}

	// Filter by catalog_status=pending — only the pending exercise returned.
	r4 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises?catalog_status=pending", token, "")
	defer r4.Body.Close()
	if r4.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/exercises?catalog_status=pending: got %d, want 200", r4.StatusCode)
	}
	var pending []map[string]any
	if err := json.NewDecoder(r4.Body).Decode(&pending); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, e := range pending {
		if e["catalog_status"] != "pending" {
			t.Errorf("expected catalog_status=pending, got %v", e["catalog_status"])
		}
	}

	// Filter by created_by=adminID — exercises created by this admin.
	r5 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises?created_by="+adminID, token, "")
	defer r5.Body.Close()
	if r5.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/exercises?created_by: got %d, want 200", r5.StatusCode)
	}
	var byAdmin []map[string]any
	if err := json.NewDecoder(r5.Body).Decode(&byAdmin); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(byAdmin) < 2 {
		t.Errorf("expected at least 2 exercises by admin, got %d", len(byAdmin))
	}
}

func TestExercises_AdminCreate_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"Forbidden Exercise","exercise_type":"set","section":"main"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST /admin/exercises (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestExercises_AdminCreate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"Test Bench Press XQZT","exercise_type":"set","section":"main"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/exercises: got %d, want 201", resp.StatusCode)
	}
	var e map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&e); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if e["name"] != "Test Bench Press XQZT" {
		t.Errorf("name: got %v, want Test Bench Press XQZT", e["name"])
	}
	if e["catalog_status"] != "approved" {
		t.Errorf("catalog_status: got %v, want approved", e["catalog_status"])
	}
	if e["is_custom"] != false {
		t.Errorf("is_custom: got %v, want false", e["is_custom"])
	}
}

func TestExercises_AdminCreate_WithPendingStatus(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"Test Pending Exercise XQZT","exercise_type":"set","section":"main","catalog_status":"pending"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/exercises with pending: got %d, want 201", resp.StatusCode)
	}
	var e map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&e); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if e["catalog_status"] != "pending" {
		t.Errorf("catalog_status: got %v, want pending", e["catalog_status"])
	}
}

func TestExercises_AdminCreate_InvalidCatalogStatus(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"Bad Status Exercise XQZT","exercise_type":"set","section":"main","catalog_status":"bogus"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /admin/exercises with invalid catalog_status: got %d, want 400", resp.StatusCode)
	}
}

func TestExercises_AdminUpdate_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000",
		token,
		`{"name":"Updated","exercise_type":"set","section":"main"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/exercises/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestExercises_AdminUpdate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"Test Deadlift XQZT","exercise_type":"set","section":"main","is_bilateral":false}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create exercise for update: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/exercises/"+id, token,
		`{"name":"Test Romanian Deadlift XQZT","exercise_type":"set","section":"main"}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/exercises/%s: got %d, want 200", id, r2.StatusCode)
	}
	var updated map[string]any
	json.NewDecoder(r2.Body).Decode(&updated)
	if updated["name"] != "Test Romanian Deadlift XQZT" {
		t.Errorf("name: got %v, want Test Romanian Deadlift XQZT", updated["name"])
	}
	if updated["is_bilateral"] != false || updated["laterality"] != "unilateral" {
		t.Errorf("is_bilateral, laterality: got %v, %v, want false, unilateral kept when omitted from full update", updated["is_bilateral"], updated["laterality"])
	}
}

// Two admin tabs open on the same exercise: the second save carries the
// version its form loaded, so it is refused rather than reverting the first.
func TestExercises_AdminUpdate_StaleVersion(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"Test Press STALE","exercise_type":"set","section":"main"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create exercise: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)
	loaded, _ := created["updated_at"].(string)
	if loaded == "" {
		t.Fatalf("updated_at missing from exercise response: %v", created)
	}

	tab1 := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/exercises/"+id, token,
		`{"name":"Test Press STALE","exercise_type":"set","notes":"tab1","expected_updated_at":"`+loaded+`"}`)
	defer tab1.Body.Close()
	if tab1.StatusCode != http.StatusOK {
		t.Fatalf("tab 1 save: got %d, want 200", tab1.StatusCode)
	}
	var saved map[string]any
	json.NewDecoder(tab1.Body).Decode(&saved)
	if saved["updated_at"] == loaded {
		t.Errorf("updated_at did not advance on save: %v", saved["updated_at"])
	}

	tab2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/exercises/"+id, token,
		`{"name":"Test Press STALE","exercise_type":"set","suggested_sets":4,"expected_updated_at":"`+loaded+`"}`)
	defer tab2.Body.Close()
	if tab2.StatusCode != http.StatusConflict {
		t.Fatalf("stale tab 2 save: got %d, want 409", tab2.StatusCode)
	}

	get := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises/"+id, token, "")
	defer get.Body.Close()
	var current map[string]any
	json.NewDecoder(get.Body).Decode(&current)
	if current["notes"] != "tab1" || current["suggested_sets"] != nil {
		t.Errorf("notes, suggested_sets: got %v, %v, want tab1, nil", current["notes"], current["suggested_sets"])
	}

	fresh := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/exercises/"+id, token,
		`{"name":"Test Press STALE","exercise_type":"set","notes":"tab1","suggested_sets":4,"expected_updated_at":"`+saved["updated_at"].(string)+`"}`)
	defer fresh.Body.Close()
	if fresh.StatusCode != http.StatusOK {
		t.Fatalf("save from reloaded form: got %d, want 200", fresh.StatusCode)
	}

	missing := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000", token,
		`{"name":"Nope","exercise_type":"set","expected_updated_at":"`+loaded+`"}`)
	defer missing.Body.Close()
	if missing.StatusCode != http.StatusNotFound {
		t.Errorf("unknown id: got %d, want 404", missing.StatusCode)
	}
}

func TestExercises_AdminUpdate_ChangesCatalogStatus(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	// Create a movement to link when approving.
	rm := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Promote Test Movement XQZT","category":"strength","catalog_status":"approved"}`)
	defer rm.Body.Close()
	if rm.StatusCode != http.StatusCreated {
		t.Fatalf("create movement: got %d", rm.StatusCode)
	}
	var movement map[string]any
	json.NewDecoder(rm.Body).Decode(&movement)
	movementID := movement["id"].(string)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"Test Promote XQZT","exercise_type":"set","section":"main","catalog_status":"pending"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create pending exercise: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)
	if created["catalog_status"] != "pending" {
		t.Fatalf("initial catalog_status: got %v, want pending", created["catalog_status"])
	}

	body := `{"name":"Test Promote XQZT","exercise_type":"set","section":"main","catalog_status":"approved","movement_id":"` + movementID + `"}`
	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/exercises/"+id, token, body)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/exercises/%s: got %d, want 200", id, r2.StatusCode)
	}
	var updated map[string]any
	json.NewDecoder(r2.Body).Decode(&updated)
	if updated["catalog_status"] != "approved" {
		t.Errorf("catalog_status after promote: got %v, want approved", updated["catalog_status"])
	}
}

func TestExercises_AdminDelete_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("DELETE /admin/exercises/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestExercises_AdminDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_deletions", "deleted_exercises", "exercises", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"Test Temp Admin Exercise XQZT","exercise_type":"set","section":"main"}`)
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)
	softDelete := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/exercises/"+id+"/soft-delete", token, "")
	softDelete.Body.Close()
	if softDelete.StatusCode != http.StatusOK {
		t.Fatalf("soft-delete before permanent delete: got %d", softDelete.StatusCode)
	}

	r2 := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/exercises/"+id, token,
		`{"expected_counts":{"workout_exercise_name_matches":0}}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /admin/exercises/%s: got %d, want 204", id, r2.StatusCode)
	}
	var remaining int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM exercises WHERE id=$1`, id).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("source exercise remains after delete: count=%d err=%v", remaining, err)
	}

	var archivedName, archivedBy, archiveOperationID string
	if err := pool.QueryRow(context.Background(), `
		SELECT name, deleted_by, deletion_operation_id
		FROM deleted_exercises WHERE exercise_id=$1`, id,
	).Scan(&archivedName, &archivedBy, &archiveOperationID); err != nil {
		t.Fatalf("read exercise archive: %v", err)
	}
	if archivedName != "Test Temp Admin Exercise XQZT" || archivedBy != adminID {
		t.Errorf("archive = name %q, deleted_by %q", archivedName, archivedBy)
	}
	var auditOperationID, counts string
	if err := pool.QueryRow(context.Background(), `
		SELECT deletion_operation_id, dependent_row_counts::text
		FROM catalog_deletions WHERE entity_type='exercise' AND entity_id=$1`, id,
	).Scan(&auditOperationID, &counts); err != nil {
		t.Fatalf("read deletion audit: %v", err)
	}
	if auditOperationID != archiveOperationID {
		t.Errorf("audit operation %s != archive operation %s", auditOperationID, archiveOperationID)
	}
	if counts != `{"workout_exercise_name_matches": 0}` {
		t.Errorf("dependent counts = %s", counts)
	}
}

func TestExercises_AdminDelete_RejectsStalePreviewAtomically(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_deletions", "deleted_exercises", "workout_exercises", "workout_sections", "workouts", "exercises", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()
	var exerciseID string
	if err := pool.QueryRow(ctx, `INSERT INTO exercises (name, movement_name, deleted_at) VALUES ('stale exercise preview', '', now()) RETURNING id`).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}
	workoutID := createTestWorkout(t, pool, adminID, "stale exercise preview workout")
	sectionID := testWorkoutSectionID(t, pool, workoutID, "main")
	if _, err := pool.Exec(ctx, `INSERT INTO workout_exercises (workout_id, movement_name, exercise_name, section_id) VALUES ($1, '', 'stale exercise preview', $2)`, workoutID, sectionID); err != nil {
		t.Fatal(err)
	}

	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/exercises/"+exerciseID, token,
		`{"expected_counts":{"workout_exercise_name_matches":0}}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("stale delete: got %d, want 409", resp.StatusCode)
	}
	var body struct {
		Error   string `json:"error"`
		Preview struct {
			WorkoutExerciseNameMatches int `json:"workout_exercise_name_matches"`
		} `json:"preview"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Error != "stale_delete_preview" || body.Preview.WorkoutExerciseNameMatches != 1 {
		t.Errorf("stale response = %#v", body)
	}
	for table := range map[string]struct{}{"exercises": {}, "deleted_exercises": {}, "catalog_deletions": {}} {
		var count int
		query := "SELECT count(*) FROM " + table
		if table == "exercises" {
			query += " WHERE id=$1"
		} else if table == "deleted_exercises" {
			query += " WHERE exercise_id=$1"
		} else {
			query += " WHERE entity_id=$1"
		}
		if err := pool.QueryRow(ctx, query, exerciseID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		want := 0
		if table == "exercises" {
			want = 1
		}
		if count != want {
			t.Errorf("%s rows = %d, want %d", table, count, want)
		}
	}
}

func TestExercises_AdminDelete_RequiresExpectedCounts(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000", token, `{}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing expected counts: got %d, want 400", resp.StatusCode)
	}
}

func TestExercises_AdminLifecycle(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_deletions", "deleted_exercises", "exercises", "movements", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()
	var movementID, exerciseID string
	if err := pool.QueryRow(ctx, `INSERT INTO movements (name,catalog_status) VALUES ('lifecycle movement','approved') RETURNING id`).Scan(&movementID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO exercises (name,movement_id,movement_name,catalog_status) VALUES ('lifecycle exercise',$1,'lifecycle movement','approved') RETURNING id`, movementID).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{
		"/levitate/v1/admin/exercises/" + exerciseID + "/soft-delete",
		"/levitate/v1/admin/exercises/" + exerciseID + "/restore",
	} {
		resp := doRequest(t, "PUT", srv.URL+path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("PUT %s without token: got %d", path, resp.StatusCode)
		}
	}

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/exercises/"+exerciseID+"/soft-delete", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("soft-delete: got %d", resp.StatusCode)
	}
	if _, err := pool.Exec(ctx, `UPDATE movements SET deleted_at=now() WHERE id=$1`, movementID); err != nil {
		t.Fatal(err)
	}
	resp = doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/exercises/"+exerciseID+"/restore", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("blocked restore: got %d", resp.StatusCode)
	}
	var deleted bool
	if err := pool.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM exercises WHERE id=$1`, exerciseID).Scan(&deleted); err != nil || !deleted {
		t.Fatalf("blocked restore mutated row: deleted=%v err=%v", deleted, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE movements SET deleted_at=NULL WHERE id=$1`, movementID); err != nil {
		t.Fatal(err)
	}
	resp = doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/exercises/"+exerciseID+"/restore", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("restore: got %d", resp.StatusCode)
	}
	resp = doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/exercises/"+exerciseID, token, `{"expected_counts":{"workout_exercise_name_matches":0}}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("permanent-delete active row: got %d", resp.StatusCode)
	}
	resp = doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/exercises/"+exerciseID+"/soft-delete", token, "")
	resp.Body.Close()
	resp = doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/exercises/"+exerciseID, token, `{"expected_counts":{"workout_exercise_name_matches":0}}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("permanent-delete deleted row: got %d", resp.StatusCode)
	}
}

func TestExercises_AdminCreate_IgnoresLegacyDifficulty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"Test Advanced Exercise XQZT","exercise_type":"set","section":"main","difficulty":"advanced"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/exercises with difficulty: got %d, want 201", resp.StatusCode)
	}
	var e map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&e); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if _, exists := e["difficulty"]; exists {
		t.Error("difficulty should not be returned for catalog exercises")
	}
}

func TestExercises_AdminCreate_IgnoresInvalidLegacyDifficulty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"Bad Difficulty XQZT","exercise_type":"set","section":"main","difficulty":"expert"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/exercises with legacy difficulty: got %d, want 201", resp.StatusCode)
	}
}

func TestExercises_AdminUpdate_DoesNotReturnDifficulty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"Test Difficulty Update XQZT","exercise_type":"set","section":"main"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create exercise: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/exercises/"+id, token,
		`{"name":"Test Difficulty Update XQZT","exercise_type":"set","section":"main","difficulty":"beginner"}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/exercises/%s: got %d, want 200", id, r2.StatusCode)
	}
	var updated map[string]any
	json.NewDecoder(r2.Body).Decode(&updated)
	if _, exists := updated["difficulty"]; exists {
		t.Error("difficulty should not be returned after update")
	}
}

func TestExercises_AdminList_SourceFilter(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	// Create two admin users: one acts as the trainer bot, one as a regular admin.
	trainerBotID := testutil.UserWithProfile(t, pool, "admin")
	adminID := testutil.UserWithProfile(t, pool, "admin")

	// Server configured so source=trainer-importer resolves to trainerBotID.
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		TrainerBotUserID: trainerBotID,
	})

	trainerToken := testutil.SignedToken(t, trainerBotID, testSecret)
	adminToken := testutil.SignedToken(t, adminID, testSecret)

	// Create one exercise as trainer bot and one as regular admin.
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", trainerToken,
		`{"name":"Trainer Bot Exercise XQZT","exercise_type":"set","section":"main"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create trainer bot exercise: got %d", r1.StatusCode)
	}
	var trainerExercise map[string]any
	json.NewDecoder(r1.Body).Decode(&trainerExercise)
	trainerExerciseID := trainerExercise["id"].(string)

	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", adminToken,
		`{"name":"Regular Admin Exercise XQZT","exercise_type":"set","section":"main"}`)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusCreated {
		t.Fatalf("create admin exercise: got %d", r2.StatusCode)
	}
	var adminExercise map[string]any
	json.NewDecoder(r2.Body).Decode(&adminExercise)
	adminExerciseID := adminExercise["id"].(string)

	// Query with source=trainer-importer — only trainer bot's exercise should appear.
	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises?source=trainer-importer", adminToken, "")
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/exercises?source=trainer-importer: got %d, want 200", r3.StatusCode)
	}
	var filtered []map[string]any
	json.NewDecoder(r3.Body).Decode(&filtered)

	foundTrainer, foundAdmin := false, false
	for _, e := range filtered {
		if e["id"] == trainerExerciseID {
			foundTrainer = true
		}
		if e["id"] == adminExerciseID {
			foundAdmin = true
		}
	}
	if !foundTrainer {
		t.Error("source=trainer-importer: expected trainer bot exercise, not found")
	}
	if foundAdmin {
		t.Error("source=trainer-importer: unexpected regular admin exercise in results")
	}
}

func TestExercises_AdminList_CreatedAfterFilter(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"Created After Test XQZT","exercise_type":"set","section":"main"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create exercise: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	exerciseID := created["id"].(string)

	// created_after in the past — exercise should appear.
	past := time.Now().Add(-24 * time.Hour).UTC().Format(time.RFC3339)
	r2 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises?created_after="+past, token, "")
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/exercises?created_after=past: got %d, want 200", r2.StatusCode)
	}
	var pastResults []map[string]any
	json.NewDecoder(r2.Body).Decode(&pastResults)
	found := false
	for _, e := range pastResults {
		if e["id"] == exerciseID {
			found = true
		}
	}
	if !found {
		t.Error("created_after=yesterday: exercise not found in results")
	}

	// created_after in the future — exercise should not appear.
	future := time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)
	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises?created_after="+future, token, "")
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/exercises?created_after=future: got %d, want 200", r3.StatusCode)
	}
	var futureResults []map[string]any
	json.NewDecoder(r3.Body).Decode(&futureResults)
	for _, e := range futureResults {
		if e["id"] == exerciseID {
			t.Error("created_after=tomorrow: exercise should not appear")
		}
	}
}

func TestExercises_AdminList_CreatedAfterInvalidFormat(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises?created_after=not-a-date", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("GET /admin/exercises?created_after=bad: got %d, want 400", resp.StatusCode)
	}
}

func TestExercises_AdminUpdate_ApproveWithoutMovement(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	// Create a pending exercise without a movement_id.
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"No Movement Exercise XQZT","exercise_type":"set","section":"main","catalog_status":"pending"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create exercise: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	// Try to approve without providing a movement_id — expect 422.
	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/exercises/"+id, token,
		`{"name":"No Movement Exercise XQZT","exercise_type":"set","section":"main","catalog_status":"approved"}`)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("PUT approve without movement_id: got %d, want 422", r2.StatusCode)
	}
}

func TestExercises_AdminUpdate_ApproveWithMovement(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	// Create a movement first.
	rm := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Test Movement For Exercise XQZT","category":"strength","catalog_status":"approved"}`)
	defer rm.Body.Close()
	if rm.StatusCode != http.StatusCreated {
		t.Fatalf("create movement: got %d", rm.StatusCode)
	}
	var movement map[string]any
	json.NewDecoder(rm.Body).Decode(&movement)
	movementID := movement["id"].(string)

	// Create a pending exercise without a movement_id.
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"Has Movement Exercise XQZT","exercise_type":"set","section":"main","catalog_status":"pending"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create exercise: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	// Approve with a movement_id — should succeed.
	body := `{"name":"Has Movement Exercise XQZT","exercise_type":"set","section":"main","catalog_status":"approved","movement_id":"` + movementID + `"}`
	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/exercises/"+id, token, body)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT approve with movement_id: got %d, want 200", r2.StatusCode)
	}
	var updated map[string]any
	json.NewDecoder(r2.Body).Decode(&updated)
	if updated["catalog_status"] != "approved" {
		t.Errorf("catalog_status: got %v, want approved", updated["catalog_status"])
	}
}

func TestExercises_AdminList_Pagination(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	// Create 3 pending exercises.
	for _, name := range []string{"Pagination A XQZT", "Pagination B XQZT", "Pagination C XQZT"} {
		r := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
			`{"name":"`+name+`","exercise_type":"set","section":"main","catalog_status":"pending"}`)
		defer r.Body.Close()
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("create exercise %q: got %d", name, r.StatusCode)
		}
	}

	// limit=2&offset=0 — first page.
	r1 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises?catalog_status=pending&limit=2&offset=0", token, "")
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/exercises?limit=2&offset=0: got %d, want 200", r1.StatusCode)
	}
	var page1 []map[string]any
	if err := json.NewDecoder(r1.Body).Decode(&page1); err != nil {
		t.Fatalf("decode page1: %v", err)
	}
	if len(page1) != 2 {
		t.Errorf("page1: got %d exercises, want 2", len(page1))
	}

	// limit=2&offset=2 — second page.
	r2 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises?catalog_status=pending&limit=2&offset=2", token, "")
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/exercises?limit=2&offset=2: got %d, want 200", r2.StatusCode)
	}
	var page2 []map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&page2); err != nil {
		t.Fatalf("decode page2: %v", err)
	}
	if len(page2) != 1 {
		t.Errorf("page2: got %d exercises, want 1", len(page2))
	}

	// Pages must not overlap.
	p1ids := map[any]bool{}
	for _, e := range page1 {
		p1ids[e["id"]] = true
	}
	for _, e := range page2 {
		if p1ids[e["id"]] {
			t.Errorf("exercise %v appears on both pages", e["id"])
		}
	}
}

func TestExercises_List_ExcludesRejected(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)

	// Create an approved exercise.
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", adminToken,
		`{"name":"Approved Exercise XQZT","exercise_type":"set","section":"main"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create approved exercise: got %d", r1.StatusCode)
	}
	var approvedEx map[string]any
	json.NewDecoder(r1.Body).Decode(&approvedEx)
	approvedID := approvedEx["id"].(string)

	// Create a pending exercise and reject it.
	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", adminToken,
		`{"name":"Rejected Exercise XQZT","exercise_type":"set","section":"main","catalog_status":"pending"}`)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusCreated {
		t.Fatalf("create pending exercise: got %d", r2.StatusCode)
	}
	var pendingEx map[string]any
	json.NewDecoder(r2.Body).Decode(&pendingEx)
	rejectedID := pendingEx["id"].(string)

	r3 := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/exercises/"+rejectedID+"/reject", adminToken,
		`{"catalog_note":"test rejection"}`)
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("reject exercise: got %d", r3.StatusCode)
	}

	userID := testutil.User(t, pool)
	userToken := testutil.SignedToken(t, userID, testSecret)

	// User-facing list must exclude the rejected exercise.
	r4 := doRequest(t, "GET", srv.URL+"/levitate/v1/exercises", userToken, "")
	defer r4.Body.Close()
	if r4.StatusCode != http.StatusOK {
		t.Fatalf("GET /exercises: got %d, want 200", r4.StatusCode)
	}
	var userList []map[string]any
	json.NewDecoder(r4.Body).Decode(&userList)
	for _, e := range userList {
		if e["id"] == rejectedID {
			t.Errorf("GET /exercises returned rejected exercise — should be excluded")
		}
	}
	foundApproved := false
	for _, e := range userList {
		if e["id"] == approvedID {
			foundApproved = true
		}
	}
	if !foundApproved {
		t.Errorf("GET /exercises did not return approved exercise %s", approvedID)
	}

	// Admin list must include the rejected exercise.
	r5 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises", adminToken, "")
	defer r5.Body.Close()
	if r5.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/exercises: got %d, want 200", r5.StatusCode)
	}
	var adminList []map[string]any
	json.NewDecoder(r5.Body).Decode(&adminList)
	foundRejected := false
	for _, e := range adminList {
		if e["id"] == rejectedID {
			foundRejected = true
		}
	}
	if !foundRejected {
		t.Errorf("GET /admin/exercises did not return rejected exercise %s", rejectedID)
	}
}

// ─── AdminGet ─────────────────────────────────────────────────────────────────

func TestExercises_AdminGet_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /admin/exercises/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestExercises_AdminGet_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET /admin/exercises/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestExercises_AdminGet(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"AdminGet Test XQZT","exercise_type":"set","section":"main"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create exercise: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises/"+id, token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/exercises/%s: got %d, want 200", id, r2.StatusCode)
	}
	var e map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&e); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if e["id"] != id {
		t.Errorf("id: got %v, want %s", e["id"], id)
	}
	if e["name"] != "AdminGet Test XQZT" {
		t.Errorf("name: got %v, want AdminGet Test XQZT", e["name"])
	}
}

func TestExercises_AdminGet_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /admin/exercises/nonexistent: got %d, want 404", resp.StatusCode)
	}
}

// ─── AdminPatch ───────────────────────────────────────────────────────────────

func TestExercises_AdminPatch_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000",
		"", `{"section":"warmup"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PATCH /admin/exercises/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestExercises_AdminPatch_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000",
		token, `{"section":"warmup"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PATCH /admin/exercises/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestExercises_AdminPatch(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"Patch Target XQZT","exercise_type":"set","section":"main","catalog_status":"pending"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create exercise: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/exercises/"+id, token,
		`{"exercise_type":"timer","section":"warmup","is_bilateral":true}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /admin/exercises/%s: got %d, want 200", id, r2.StatusCode)
	}
	var updated map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&updated); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if updated["exercise_type"] != "timer" {
		t.Errorf("exercise_type: got %v, want timer", updated["exercise_type"])
	}
	if _, exists := updated["section"]; exists {
		t.Error("section should not be returned for catalog exercises")
	}
	if updated["is_bilateral"] != true {
		t.Errorf("is_bilateral: got %v, want true", updated["is_bilateral"])
	}
	if updated["catalog_status"] != "pending" {
		t.Errorf("catalog_status should be unchanged: got %v, want pending", updated["catalog_status"])
	}
}

func TestExercises_AdminPatch_ApprovesWithMovement(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	rm := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Patch Approve Movement XQZT","category":"strength","catalog_status":"approved"}`)
	defer rm.Body.Close()
	if rm.StatusCode != http.StatusCreated {
		t.Fatalf("create movement: got %d", rm.StatusCode)
	}
	var movement map[string]any
	json.NewDecoder(rm.Body).Decode(&movement)
	movementID := movement["id"].(string)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"Patch Approve Exercise XQZT","exercise_type":"set","section":"main","catalog_status":"pending"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create exercise: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	body := `{"catalog_status":"approved","movement_id":"` + movementID + `","movement_name":"Patch Approve Movement XQZT"}`
	r2 := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/exercises/"+id, token, body)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PATCH approve with movement_id: got %d, want 200", r2.StatusCode)
	}
	var updated map[string]any
	json.NewDecoder(r2.Body).Decode(&updated)
	if updated["catalog_status"] != "approved" {
		t.Errorf("catalog_status: got %v, want approved", updated["catalog_status"])
	}
}

func TestExercises_AdminPatch_ApproveWithoutMovement(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/exercises", token,
		`{"name":"No Movement Patch XQZT","exercise_type":"set","section":"main","catalog_status":"pending"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create exercise: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/exercises/"+id, token,
		`{"catalog_status":"approved"}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("PATCH approve without movement_id: got %d, want 422", r2.StatusCode)
	}
}

func TestExercises_AdminPatch_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000",
		token, `{"section":"warmup"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PATCH /admin/exercises/nonexistent: got %d, want 404", resp.StatusCode)
	}
}
