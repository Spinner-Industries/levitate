package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── List ─────────────────────────────────────────────────────────────────────

func TestGyms_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/gyms", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /gyms (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestGyms_List_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_gyms", "gyms", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/gyms", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /gyms: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("expected empty list for new user, got %d items", len(items))
	}
}

func TestGyms_List_IsolatedByUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_gyms", "gyms", "users")

	user1ID := testutil.User(t, pool)
	token1 := testutil.SignedToken(t, user1ID, testSecret)

	user2ID := testutil.User(t, pool)
	token2 := testutil.SignedToken(t, user2ID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-gyms", token1,
		`{"name":"User1 Gym"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create gym as user1: got %d, want 201", r1.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/gyms", token2, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /gyms as user2: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("user2 should not see user1's gyms, got %d items", len(items))
	}
}

// ─── Create ───────────────────────────────────────────────────────────────────

func TestGyms_Create_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-gyms", "",
		`{"name":"Iron Den"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /my-gyms (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestGyms_Create(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_gyms", "gyms", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-gyms", token,
		`{"name":"Iron Den","address":"123 Main St"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-gyms: got %d, want 201", resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["id"] == nil || item["id"] == "" {
		t.Errorf("expected non-empty id, got %v", item["id"])
	}
	if item["created_by"] != userID {
		t.Errorf("created_by: got %v, want %s", item["created_by"], userID)
	}
	if item["name"] != "Iron Den" {
		t.Errorf("name: got %v, want Iron Den", item["name"])
	}
	if item["catalog_status"] != "private" {
		t.Errorf("catalog_status: got %v, want private", item["catalog_status"])
	}
	var memberships int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM user_gyms WHERE user_id=$1 AND gym_id=$2`, userID, item["id"]).Scan(&memberships); err != nil {
		t.Fatalf("count membership: %v", err)
	}
	if memberships != 1 {
		t.Errorf("memberships: got %d, want 1", memberships)
	}
}

func TestGyms_Create_MissingName(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_gyms", "gyms", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-gyms", token, `{}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /my-gyms missing name: got %d, want 400", resp.StatusCode)
	}
}

func TestGyms_Create_BadBody(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_gyms", "gyms", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-gyms", token, "not-json{{{")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /my-gyms bad body: got %d, want 400", resp.StatusCode)
	}
}

// ─── Update ───────────────────────────────────────────────────────────────────

func TestGyms_Update_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/my-gyms/00000000-0000-0000-0000-000000000000",
		"", `{"name":"New Name"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /my-gyms/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestGyms_Update(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_gyms", "gyms", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-gyms", token,
		`{"name":"Iron Den"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create gym: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-gyms/"+id, token,
		`{"name":"Platinum Fitness"}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /my-gyms/%s: got %d, want 200", id, r2.StatusCode)
	}
	var updated map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&updated); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if updated["id"] != id {
		t.Errorf("id: got %v, want %s", updated["id"], id)
	}
	if updated["name"] != "Platinum Fitness" {
		t.Errorf("name: got %v, want Platinum Fitness", updated["name"])
	}
}

func TestGyms_Update_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_gyms", "gyms", "users")

	user1ID := testutil.User(t, pool)
	token1 := testutil.SignedToken(t, user1ID, testSecret)

	user2ID := testutil.User(t, pool)
	token2 := testutil.SignedToken(t, user2ID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-gyms", token1,
		`{"name":"Iron Den"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create gym as user1: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-gyms/"+id, token2,
		`{"name":"Hijacked Gym"}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT other user's gym: got %d, want 404", r2.StatusCode)
	}
}

// ─── Delete ───────────────────────────────────────────────────────────────────

func TestGyms_Delete_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/my-gyms/00000000-0000-0000-0000-000000000000",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE /my-gyms/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestGyms_Delete_NotTheirs(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_gyms", "gyms", "users")

	ownerToken := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	otherToken := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-gyms", ownerToken,
		`{"name":"Iron Den"}`)
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "DELETE", srv.URL+"/levitate/v1/my-gyms/"+id, otherToken, "")
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusNotFound {
		t.Fatalf("DELETE other user's gym: got %d, want 404", r2.StatusCode)
	}

	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/gyms", ownerToken, "")
	defer r3.Body.Close()
	var items []map[string]any
	json.NewDecoder(r3.Body).Decode(&items)
	if len(items) != 1 {
		t.Errorf("owner's gyms after another user's delete: got %d, want 1", len(items))
	}
}

func TestGyms_Delete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_gyms", "gyms", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-gyms", token,
		`{"name":"Iron Den"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create gym: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "DELETE", srv.URL+"/levitate/v1/my-gyms/"+id, token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /my-gyms/%s: got %d, want 204", id, r2.StatusCode)
	}

	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/gyms", token, "")
	defer r3.Body.Close()
	var items []map[string]any
	json.NewDecoder(r3.Body).Decode(&items)
	if len(items) != 0 {
		t.Errorf("expected 0 items after delete, got %d", len(items))
	}
}

func TestGyms_LegacyListShapeForApprovedGym(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_gyms", "gyms", "users")
	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	var gymID string
	if err := pool.QueryRow(ctx, `INSERT INTO gyms(name,catalog_status) VALUES('Public Gym','approved') RETURNING id`).Scan(&gymID); err != nil { t.Fatal(err) }
	if _, err := pool.Exec(ctx, `INSERT INTO user_gyms(user_id,gym_id,notes) VALUES($1,$2,'locker 4')`, userID, gymID); err != nil { t.Fatal(err) }
	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-gyms", token, "")
	defer resp.Body.Close()
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil { t.Fatal(err) }
	if resp.StatusCode != http.StatusOK || len(items) != 1 { t.Fatalf("GET /my-gyms = %d, %d items", resp.StatusCode, len(items)) }
	if items[0]["user_id"] != userID || items[0]["notes"] != "locker 4" { t.Errorf("legacy shape = %#v", items[0]) }
}

func TestGyms_UpdateApprovedOnlyChangesNotes(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_gyms", "gyms", "users")
	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	var gymID string
	if err := pool.QueryRow(ctx, `INSERT INTO gyms(name,address,catalog_status) VALUES('Public Gym','Old','approved') RETURNING id`).Scan(&gymID); err != nil { t.Fatal(err) }
	if _, err := pool.Exec(ctx, `INSERT INTO user_gyms(user_id,gym_id) VALUES($1,$2)`, userID, gymID); err != nil { t.Fatal(err) }
	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-gyms/"+gymID, token, `{"name":"Changed","address":"New","notes":"mine"}`)
	defer resp.Body.Close()
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil { t.Fatal(err) }
	if resp.StatusCode != http.StatusOK || item["name"] != "Public Gym" || item["address"] != "Old" || item["notes"] != "mine" { t.Errorf("approved update = %d %#v", resp.StatusCode, item) }
}

func TestGyms_DeleteLeavesSharedGymAndDeletesUnsharedPrivateGym(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_gyms", "gyms", "users")
	ctx := context.Background()
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	var approvedID, privateID string
	if err := pool.QueryRow(ctx, `INSERT INTO gyms(name,catalog_status) VALUES('Shared','approved') RETURNING id`).Scan(&approvedID); err != nil { t.Fatal(err) }
	if err := pool.QueryRow(ctx, `INSERT INTO gyms(name,catalog_status,created_by) VALUES('Private','private',$1) RETURNING id`, userID).Scan(&privateID); err != nil { t.Fatal(err) }
	if _, err := pool.Exec(ctx, `INSERT INTO user_gyms(user_id,gym_id) VALUES($1,$2),($1,$3)`, userID, approvedID, privateID); err != nil { t.Fatal(err) }
	for _, id := range []string{approvedID, privateID} { r := doRequest(t, "DELETE", srv.URL+"/levitate/v1/my-gyms/"+id, token, ""); r.Body.Close(); if r.StatusCode != http.StatusNoContent { t.Fatalf("delete %s = %d", id, r.StatusCode) } }
	var approved, private int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM gyms WHERE id=$1`, approvedID).Scan(&approved)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM gyms WHERE id=$1`, privateID).Scan(&private)
	if approved != 1 || private != 0 { t.Errorf("remaining approved=%d private=%d", approved, private) }
}

func TestGyms_JoinRulesAndIdempotency(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_gyms", "gyms", "users")
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	var approvedID, privateID string
	_ = pool.QueryRow(ctx, `INSERT INTO gyms(name,catalog_status) VALUES('Approved','approved') RETURNING id`).Scan(&approvedID)
	_ = pool.QueryRow(ctx, `INSERT INTO gyms(name,catalog_status,created_by) VALUES('Hidden','private',$1) RETURNING id`, ownerID).Scan(&privateID)
	for i := 0; i < 2; i++ { r := doRequest(t, "POST", srv.URL+"/levitate/v1/my-gyms", token, `{"gym_id":"`+approvedID+`","notes":"joined"}`); r.Body.Close(); if r.StatusCode != http.StatusCreated { t.Fatalf("join %d = %d", i, r.StatusCode) } }
	r := doRequest(t, "POST", srv.URL+"/levitate/v1/my-gyms", token, `{"gym_id":"`+privateID+`"}`); r.Body.Close()
	if r.StatusCode != http.StatusNotFound { t.Fatalf("join hidden = %d, want 404", r.StatusCode) }
	var count int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM user_gyms WHERE user_id=$1 AND gym_id=$2`, userID, approvedID).Scan(&count)
	if count != 1 { t.Errorf("memberships=%d", count) }
}

func TestGyms_CatalogVisibilitySearchAndSubmit(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_gyms", "gyms", "users")
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	var mineID string
	_, _ = pool.Exec(ctx, `INSERT INTO gyms(name,city,catalog_status) VALUES('Harbor Strength','Boston','approved')`)
	_, _ = pool.Exec(ctx, `INSERT INTO gyms(name,city,catalog_status,created_by) VALUES('Secret Harbor','Boston','private',$1)`, otherID)
	_ = pool.QueryRow(ctx, `INSERT INTO gyms(name,city,catalog_status,created_by) VALUES('My Garage','Cambridge','private',$1) RETURNING id`, userID).Scan(&mineID)
	r := doRequest(t, "GET", srv.URL+"/levitate/v1/gym-catalog?q=harbor", token, "")
	defer r.Body.Close()
	var items []map[string]any
	_ = json.NewDecoder(r.Body).Decode(&items)
	if r.StatusCode != http.StatusOK || len(items) != 1 || items[0]["name"] != "Harbor Strength" { t.Fatalf("catalog = %d %#v", r.StatusCode, items) }
	s := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-gyms/"+mineID+"/submit", token, "")
	defer s.Body.Close()
	var submitted map[string]any
	_ = json.NewDecoder(s.Body).Decode(&submitted)
	if s.StatusCode != http.StatusOK || submitted["catalog_status"] != "pending" { t.Errorf("submit = %d %#v", s.StatusCode, submitted) }
}

func TestGyms_NewRoutesUnauthorizedAndInvalid(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	if r := doRequest(t, "GET", srv.URL+"/levitate/v1/gym-catalog", "", ""); r.StatusCode != http.StatusUnauthorized { r.Body.Close(); t.Fatalf("catalog unauthorized=%d", r.StatusCode) } else { r.Body.Close() }
	if r := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-gyms/00000000-0000-0000-0000-000000000000/submit", "", ""); r.StatusCode != http.StatusUnauthorized { r.Body.Close(); t.Fatalf("submit unauthorized=%d", r.StatusCode) } else { r.Body.Close() }
	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	if r := doRequest(t, "GET", srv.URL+"/levitate/v1/gym-catalog?near=bad", token, ""); r.StatusCode != http.StatusBadRequest { r.Body.Close(); t.Fatalf("bad near=%d", r.StatusCode) } else { r.Body.Close() }
	if r := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-gyms/00000000-0000-0000-0000-000000000000/submit", token, ""); r.StatusCode != http.StatusNotFound { r.Body.Close(); t.Fatalf("missing submit=%d", r.StatusCode) } else { r.Body.Close() }
}
