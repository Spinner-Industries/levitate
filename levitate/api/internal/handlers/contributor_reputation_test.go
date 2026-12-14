package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── Get ─────────────────────────────────────────────────────────────────────

func TestContributorReputation_Get_NoAuthRequired(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/contributors/00000000-0000-0000-0000-000000000000/reputation",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /contributors/{userId}/reputation (no auth): got %d, want 200", resp.StatusCode)
	}
}

func TestContributorReputation_Get_UnknownUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "user_profiles", "users")

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/contributors/00000000-0000-0000-0000-000000000000/reputation",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /contributors/{userId}/reputation (unknown user): got %d, want 200", resp.StatusCode)
	}
	var rep map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&rep); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if score, ok := rep["score"].(float64); !ok || score != 0 {
		t.Errorf("score: got %v, want 0", rep["score"])
	}
	if accepted, ok := rep["acceptedEdits"].(float64); !ok || accepted != 0 {
		t.Errorf("acceptedEdits: got %v, want 0", rep["acceptedEdits"])
	}
	if rejected, ok := rep["rejectedEdits"].(float64); !ok || rejected != 0 {
		t.Errorf("rejectedEdits: got %v, want 0", rep["rejectedEdits"])
	}
}

func TestContributorReputation_Get(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "basic")
	_, err := pool.Exec(context.Background(),
		`INSERT INTO contributor_reputation (user_id, score, accepted_edits, rejected_edits, flags_received)
		 VALUES ($1, 20, 2, 1, 0)`,
		userID,
	)
	if err != nil {
		t.Fatalf("seed reputation: %v", err)
	}

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/contributors/"+userID+"/reputation",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /contributors/%s/reputation: got %d, want 200", userID, resp.StatusCode)
	}
	var rep map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&rep); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if score, ok := rep["score"].(float64); !ok || score != 20 {
		t.Errorf("score: got %v, want 20", rep["score"])
	}
	if accepted, ok := rep["acceptedEdits"].(float64); !ok || accepted != 2 {
		t.Errorf("acceptedEdits: got %v, want 2", rep["acceptedEdits"])
	}
	if rejected, ok := rep["rejectedEdits"].(float64); !ok || rejected != 1 {
		t.Errorf("rejectedEdits: got %v, want 1", rep["rejectedEdits"])
	}
}

// ─── GetRevisions ─────────────────────────────────────────────────────────────

func TestContributorReputation_GetRevisions_NoAuthRequired(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/contributors/00000000-0000-0000-0000-000000000000/revisions",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /contributors/{userId}/revisions (no auth): got %d, want 200", resp.StatusCode)
	}
}

func TestContributorReputation_GetRevisions_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.User(t, pool)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/contributors/"+userID+"/revisions",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /contributors/%s/revisions: got %d, want 200", userID, resp.StatusCode)
	}
	var revisions []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&revisions); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(revisions) != 0 {
		t.Errorf("expected empty revisions, got %d", len(revisions))
	}
}

func TestContributorReputation_GetRevisions(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	contributorID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, contributorID, testSecret)

	mvID := insertTestMovement(t, pool, "Test Revision Movement CRXQZT", "test-revision-movement-crxqzt", "approved")

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/movements/"+mvID+"/revisions",
		token, `{"change_summary":"fix typo"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /movements/%s/revisions: got %d, want 201", mvID, resp.StatusCode)
	}
	var rev map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&rev); err != nil {
		t.Fatalf("decode revision: %v", err)
	}
	adminToken := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret)
	approve := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/movements/"+mvID+"/revisions/"+rev["id"].(string)+"/approve",
		adminToken, "")
	approve.Body.Close()
	if approve.StatusCode != http.StatusOK {
		t.Fatalf("PUT approve: got %d, want 200", approve.StatusCode)
	}

	resp2 := doRequest(t, "GET",
		srv.URL+"/levitate/v1/contributors/"+contributorID+"/revisions",
		"", "")
	defer resp2.Body.Close()

	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("GET /contributors/%s/revisions: got %d, want 200", contributorID, resp2.StatusCode)
	}
	var revisions []map[string]any
	if err := json.NewDecoder(resp2.Body).Decode(&revisions); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(revisions) != 1 {
		t.Errorf("expected 1 revision, got %d", len(revisions))
	}
	if revisions[0]["movement_name"] != "Test Revision Movement CRXQZT" {
		t.Errorf("movement_name: got %v, want 'Test Revision Movement CRXQZT'", revisions[0]["movement_name"])
	}
}

// ─── Approve increments reputation ────────────────────────────────────────────

func TestContributorReputation_ApproveRevision_IncrementsReputation(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)

	contributorID := testutil.UserWithProfile(t, pool, "basic")
	contributorToken := testutil.SignedToken(t, contributorID, testSecret)

	mvID := insertTestMovement(t, pool, "Test Approve Reputation CRXQZT", "test-approve-reputation-crxqzt", "approved")

	// Submit a revision.
	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/movements/"+mvID+"/revisions",
		contributorToken, `{"change_summary":"improve description"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST revisions: got %d, want 201", resp.StatusCode)
	}
	var rev map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&rev); err != nil {
		t.Fatalf("decode revision: %v", err)
	}
	revID, ok := rev["id"].(string)
	if !ok {
		t.Fatalf("revision id not a string: %v", rev["id"])
	}

	// Approve the revision as admin.
	resp2 := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/movements/"+mvID+"/revisions/"+revID+"/approve",
		adminToken, "")
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("PUT approve: got %d, want 200", resp2.StatusCode)
	}

	// Verify reputation was incremented.
	resp3 := doRequest(t, "GET",
		srv.URL+"/levitate/v1/contributors/"+contributorID+"/reputation",
		"", "")
	defer resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("GET reputation: got %d, want 200", resp3.StatusCode)
	}
	var rep map[string]any
	if err := json.NewDecoder(resp3.Body).Decode(&rep); err != nil {
		t.Fatalf("decode reputation: %v", err)
	}
	if score, ok := rep["score"].(float64); !ok || score != 10 {
		t.Errorf("score: got %v, want 10", rep["score"])
	}
	if accepted, ok := rep["acceptedEdits"].(float64); !ok || accepted != 1 {
		t.Errorf("acceptedEdits: got %v, want 1", rep["acceptedEdits"])
	}
}

func TestContributorReputation_GetRevisions_ApprovedOnlyWithoutReview(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	contributorID := testutil.UserWithProfile(t, pool, "basic")
	contributorToken := testutil.SignedToken(t, contributorID, testSecret)

	submit := func(name, slug string) (mvID, revID string) {
		t.Helper()
		mvID = insertTestMovement(t, pool, name, slug, "approved")
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+mvID+"/revisions",
			contributorToken, `{"change_summary":"`+name+`"}`)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST revisions: got %d, want 201", resp.StatusCode)
		}
		var rev map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&rev); err != nil {
			t.Fatalf("decode revision: %v", err)
		}
		return mvID, rev["id"].(string)
	}
	review := func(mvID, revID, action, body string) {
		t.Helper()
		resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/movements/"+mvID+"/revisions/"+revID+"/"+action,
			adminToken, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT %s: got %d, want 200", action, resp.StatusCode)
		}
	}

	approvedMv, approvedRev := submit("Approved Edit CRXQZT", "approved-edit-crxqzt")
	review(approvedMv, approvedRev, "approve", "")
	rejectedMv, rejectedRev := submit("Rejected Edit CRXQZT", "rejected-edit-crxqzt")
	review(rejectedMv, rejectedRev, "reject", `{"note":"private reviewer note"}`)
	submit("Pending Edit CRXQZT", "pending-edit-crxqzt")

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/contributors/"+contributorID+"/revisions", "", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /contributors/%s/revisions: got %d, want 200", contributorID, resp.StatusCode)
	}
	var revisions []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&revisions); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(revisions) != 1 || revisions[0]["id"] != approvedRev {
		t.Fatalf("revisions: got %v, want only the approved one (%s)", revisions, approvedRev)
	}
	for _, key := range []string{"reviewed_by", "review_note"} {
		if _, ok := revisions[0][key]; ok {
			t.Errorf("public revision carries %q: %v", key, revisions[0])
		}
	}
}
