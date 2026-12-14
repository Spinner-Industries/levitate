package handlers_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── Sources: List ────────────────────────────────────────────────────────────

func TestMovementSources_List_NoAuthRequired(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	movID := insertTestMovement(t, pool, "Test Src List Noauth XQZT", "test-src-list-noauth-xqzt", "approved")

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/movements/"+movID+"/sources", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /movements/{id}/sources (no auth): got %d, want 200", resp.StatusCode)
	}
}

func TestMovementSources_List(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_sources", "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, userID, testSecret)
	movID := insertTestMovement(t, pool, "Test Src List XQZT", "test-src-list-xqzt", "approved")

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/sources", token,
		`{"type":"study","title":"Test Study Source"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create source setup: got %d, want 201", r1.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/movements/"+movID+"/sources", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /movements/{id}/sources: got %d, want 200", resp.StatusCode)
	}
	var sources []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&sources); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(sources) != 1 {
		t.Errorf("expected 1 source, got %d", len(sources))
	}
	if sources[0]["title"] != "Test Study Source" {
		t.Errorf("title: got %v, want Test Study Source", sources[0]["title"])
	}
}

// ─── Sources: Create ─────────────────────────────────────────────────────────

func TestMovementSources_Create_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	movID := insertTestMovement(t, pool, "Test Src Create Unauth XQZT", "test-src-create-unauth-xqzt", "approved")

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/sources", "",
		`{"type":"study","title":"Test Study"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /movements/{id}/sources (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestMovementSources_Create(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_sources", "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, userID, testSecret)
	movID := insertTestMovement(t, pool, "Test Src Create XQZT", "test-src-create-xqzt", "approved")

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/sources", token,
		`{"type":"article","title":"Best Practices Article","url":"https://example.com"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /movements/{id}/sources: got %d, want 201", resp.StatusCode)
	}
	var src map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&src); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if src["type"] != "article" {
		t.Errorf("type: got %v, want article", src["type"])
	}
	if src["title"] != "Best Practices Article" {
		t.Errorf("title: got %v, want Best Practices Article", src["title"])
	}
	if src["is_verified"] != false {
		t.Errorf("is_verified: got %v, want false", src["is_verified"])
	}
	if src["movement_id"] != movID {
		t.Errorf("movement_id: got %v, want %v", src["movement_id"], movID)
	}
}

func TestMovementSources_Create_MissingTitle(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	userID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, userID, testSecret)
	movID := insertTestMovement(t, pool, "Test Src Create NoTitle XQZT", "test-src-create-notitle-xqzt", "approved")

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/sources", token,
		`{"type":"study"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST .../sources (missing title): got %d, want 400", resp.StatusCode)
	}
}

func TestMovementSources_Create_NonAdminForbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_sources", "movement_muscles", "movements", "user_profiles", "users")

	token := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "basic"), testSecret)
	movID := insertTestMovement(t, pool, "Test Src Create Basic XQZT", "test-src-create-basic-xqzt", "approved")

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/sources", token,
		`{"type":"article","title":"Unreviewed","url":"https://example.com"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST .../sources (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestMovementSources_Create_RejectsNonHTTPURL(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_sources", "movement_muscles", "movements", "user_profiles", "users")

	token := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret)
	movID := insertTestMovement(t, pool, "Test Src Create URL XQZT", "test-src-create-url-xqzt", "approved")

	for _, url := range []string{
		"javascript:alert(1)",
		"JavaScript:alert(1)",
		"data:text/html,<script>alert(1)</script>",
		"//evil.example.com",
		"example.com",
		"ftp://example.com/file",
		"https://",
	} {
		body, _ := json.Marshal(map[string]string{"type": "article", "title": "Bad", "url": url})
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/sources", token, string(body))
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("POST .../sources url=%q: got %d, want 400", url, resp.StatusCode)
		}
	}

	for _, url := range []string{"https://example.com/a?b=c", "http://example.com"} {
		body, _ := json.Marshal(map[string]string{"type": "article", "title": "Good", "url": url})
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/sources", token, string(body))
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Errorf("POST .../sources url=%q: got %d, want 201", url, resp.StatusCode)
		}
	}
}

// The web form's types (SourcesSection.tsx) must all save: the column's CHECK
// once allowed only study/article/expert/textbook, so every one answered 500.
func TestMovementSources_Create_WebFormTypes(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_sources", "movement_muscles", "movements", "user_profiles", "users")

	token := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret)
	movID := insertTestMovement(t, pool, "Test Src Create Types XQZT", "test-src-create-types-xqzt", "approved")

	for _, typ := range []string{"website", "journal", "book", "video", "podcast", "other"} {
		body, _ := json.Marshal(map[string]string{"type": typ, "title": "QA source", "url": "https://example.com/"})
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/sources", token, string(body))
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Errorf("POST .../sources type=%q: got %d, want 201", typ, resp.StatusCode)
		}
	}
}

func TestMovementSources_Create_InvalidType(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_sources", "movement_muscles", "movements", "user_profiles", "users")

	token := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret)
	movID := insertTestMovement(t, pool, "Test Src Create BadType XQZT", "test-src-create-badtype-xqzt", "approved")

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/sources", token,
		`{"type":"invalid_type_xyz","title":"Bad type"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST .../sources (invalid type): got %d, want 400", resp.StatusCode)
	}
}

// ─── Sources: Delete ─────────────────────────────────────────────────────────

func TestMovementSources_Delete_NotOwner(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_sources", "movement_muscles", "movements", "user_profiles", "users")

	ownerID := testutil.UserWithProfile(t, pool, "admin")
	ownerToken := testutil.SignedToken(t, ownerID, testSecret)
	otherID := testutil.UserWithProfile(t, pool, "basic")
	otherToken := testutil.SignedToken(t, otherID, testSecret)
	movID := insertTestMovement(t, pool, "Test Src Del NotOwner XQZT", "test-src-del-notowner-xqzt", "approved")

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/sources", ownerToken,
		`{"type":"study","title":"Owner Study"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create source: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	srcID := created["id"].(string)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/movements/"+movID+"/sources/"+srcID, otherToken, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("DELETE .../sources/{id} (not owner): got %d, want 403", resp.StatusCode)
	}
}

func TestMovementSources_Delete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_sources", "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, userID, testSecret)
	movID := insertTestMovement(t, pool, "Test Src Delete XQZT", "test-src-delete-xqzt", "approved")

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/sources", token,
		`{"type":"textbook","title":"Exercise Science 101"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create source: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	srcID := created["id"].(string)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/movements/"+movID+"/sources/"+srcID, token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE .../sources/{id}: got %d, want 204", resp.StatusCode)
	}
}

// ─── Sources: Verify ─────────────────────────────────────────────────────────

func TestMovementSources_Verify_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/movements/00000000-0000-0000-0000-000000000000/sources/00000000-0000-0000-0000-000000000000/verify",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT .../sources/{id}/verify (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestMovementSources_Verify(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_sources", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	movID := insertTestMovement(t, pool, "Test Src Verify XQZT", "test-src-verify-xqzt", "approved")

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/sources", adminToken,
		`{"type":"expert","title":"Expert Opinion"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create source: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	srcID := created["id"].(string)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/movements/"+movID+"/sources/"+srcID+"/verify",
		adminToken, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT .../sources/{id}/verify: got %d, want 200", resp.StatusCode)
	}
	var verified map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&verified); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if verified["is_verified"] != true {
		t.Errorf("is_verified: got %v, want true", verified["is_verified"])
	}
}

// ─── Votes: Vote ─────────────────────────────────────────────────────────────

func TestMovementVotes_Vote_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	movID := insertTestMovement(t, pool, "Test Vote Unauth XQZT", "test-vote-unauth-xqzt", "approved")

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/votes", "",
		`{"value":1}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /movements/{id}/votes (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestMovementVotes_Vote(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_votes", "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)
	movID := insertTestMovement(t, pool, "Test Vote XQZT", "test-vote-xqzt", "approved")

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/votes", token, `{"value":1}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /movements/{id}/votes: got %d, want 200", resp.StatusCode)
	}
	var result map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result["score"] != float64(1) {
		t.Errorf("score: got %v, want 1", result["score"])
	}
}

func TestMovementVotes_Vote_Upsert(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_votes", "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)
	movID := insertTestMovement(t, pool, "Test Vote Upsert XQZT", "test-vote-upsert-xqzt", "approved")

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/votes", token, `{"value":1}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusOK {
		t.Fatalf("first vote: got %d, want 200", r1.StatusCode)
	}

	// Second vote by the same user updates the existing row rather than inserting a duplicate.
	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/votes", token, `{"value":-1}`)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("second vote: got %d, want 200", r2.StatusCode)
	}
	var result map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result["score"] != float64(-1) {
		t.Errorf("score after upsert: got %v, want -1", result["score"])
	}
}

// ─── Relations: List ─────────────────────────────────────────────────────────

func TestMovementRelations_List_NoAuthRequired(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	movID := insertTestMovement(t, pool, "Test Rel List Noauth XQZT", "test-rel-list-noauth-xqzt", "approved")

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/movements/"+movID+"/relations", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /movements/{id}/relations (no auth): got %d, want 200", resp.StatusCode)
	}
}

func TestMovementRelations_List(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_relations", "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, userID, testSecret)
	parentID := insertTestMovement(t, pool, "Test Rel List Parent XQZT", "test-rel-list-parent-xqzt", "approved")
	childID := insertTestMovement(t, pool, "Test Rel List Child XQZT", "test-rel-list-child-xqzt", "approved")

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+parentID+"/relations", token,
		`{"childMovementId":"`+childID+`","type":"variation"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create relation setup: got %d, want 201", r1.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/movements/"+parentID+"/relations", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /movements/{id}/relations: got %d, want 200", resp.StatusCode)
	}
	var relations []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&relations); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(relations) != 1 {
		t.Errorf("expected 1 relation, got %d", len(relations))
	}
	if relations[0]["type"] != "variation" {
		t.Errorf("type: got %v, want variation", relations[0]["type"])
	}
}

// ─── Relations: Create ───────────────────────────────────────────────────────

func TestMovementRelations_Create_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	movID := insertTestMovement(t, pool, "Test Rel Create Unauth XQZT", "test-rel-create-unauth-xqzt", "approved")

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/relations", "",
		`{"childMovementId":"00000000-0000-0000-0000-000000000000","type":"variation"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /movements/{id}/relations (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestMovementRelations_Create(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_relations", "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, userID, testSecret)
	parentID := insertTestMovement(t, pool, "Test Rel Create Parent XQZT", "test-rel-create-parent-xqzt", "approved")
	childID := insertTestMovement(t, pool, "Test Rel Create Child XQZT", "test-rel-create-child-xqzt", "approved")

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+parentID+"/relations", token,
		`{"childMovementId":"`+childID+`","type":"progression"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /movements/{id}/relations: got %d, want 201", resp.StatusCode)
	}
	var rel map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if rel["type"] != "progression" {
		t.Errorf("type: got %v, want progression", rel["type"])
	}
	if rel["parent_movement_id"] != parentID {
		t.Errorf("parent_movement_id: got %v, want %v", rel["parent_movement_id"], parentID)
	}
	if rel["child_movement_id"] != childID {
		t.Errorf("child_movement_id: got %v, want %v", rel["child_movement_id"], childID)
	}
}

func TestMovementRelations_Create_InvalidType(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	userID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, userID, testSecret)
	movID := insertTestMovement(t, pool, "Test Rel Create Invalid XQZT", "test-rel-create-invalid-xqzt", "approved")

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/relations", token,
		`{"childMovementId":"00000000-0000-0000-0000-000000000000","type":"invalid_type_xyz"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST .../relations (invalid type): got %d, want 400", resp.StatusCode)
	}
}

func TestMovementRelations_Create_NonAdminForbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_relations", "movement_muscles", "movements", "user_profiles", "users")

	token := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "basic"), testSecret)
	parentID := insertTestMovement(t, pool, "Test Rel Basic Parent XQZT", "test-rel-basic-parent-xqzt", "approved")
	childID := insertTestMovement(t, pool, "Test Rel Basic Child XQZT", "test-rel-basic-child-xqzt", "approved")

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+parentID+"/relations", token,
		`{"childMovementId":"`+childID+`","type":"variation"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST .../relations (non-admin): got %d, want 403", resp.StatusCode)
	}
}

// ─── Relations: Delete ───────────────────────────────────────────────────────

func TestMovementRelations_Delete_NotOwner(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_relations", "movement_muscles", "movements", "user_profiles", "users")

	ownerID := testutil.UserWithProfile(t, pool, "admin")
	ownerToken := testutil.SignedToken(t, ownerID, testSecret)
	otherID := testutil.UserWithProfile(t, pool, "basic")
	otherToken := testutil.SignedToken(t, otherID, testSecret)
	parentID := insertTestMovement(t, pool, "Test Rel Del NotOwner Parent XQZT", "test-rel-del-notowner-parent-xqzt", "approved")
	childID := insertTestMovement(t, pool, "Test Rel Del NotOwner Child XQZT", "test-rel-del-notowner-child-xqzt", "approved")

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+parentID+"/relations", ownerToken,
		`{"childMovementId":"`+childID+`","type":"regression"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create relation: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	relID := created["id"].(string)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/movements/"+parentID+"/relations/"+relID, otherToken, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("DELETE .../relations/{id} (not owner): got %d, want 403", resp.StatusCode)
	}
}

func TestMovementRelations_Delete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_relations", "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, userID, testSecret)
	parentID := insertTestMovement(t, pool, "Test Rel Delete Parent XQZT", "test-rel-delete-parent-xqzt", "approved")
	childID := insertTestMovement(t, pool, "Test Rel Delete Child XQZT", "test-rel-delete-child-xqzt", "approved")

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+parentID+"/relations", token,
		`{"childMovementId":"`+childID+`","type":"variation"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create relation: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	relID := created["id"].(string)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/movements/"+parentID+"/relations/"+relID, token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE .../relations/{id}: got %d, want 204", resp.StatusCode)
	}
}
