package handlers_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── List ─────────────────────────────────────────────────────────────────────

func TestMovementRevisions_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	movID := insertTestMovement(t, pool, "Test Rev List Unauth XQZT", "test-rev-list-unauth-xqzt", "approved")

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/movements/"+movID+"/revisions", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /movements/{id}/revisions (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestMovementRevisions_List(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)
	movID := insertTestMovement(t, pool, "Test Rev List XQZT", "test-rev-list-xqzt", "approved")

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/revisions", token,
		`{"change_summary":"initial version"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create revision setup: got %d, want 201", r1.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/movements/"+movID+"/revisions", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /movements/{id}/revisions: got %d, want 200", resp.StatusCode)
	}
	var revisions []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&revisions); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(revisions) != 1 {
		t.Errorf("expected 1 revision, got %d", len(revisions))
	}
}

// listRevisions GETs /movements/{id}/revisions as token and returns the
// decoded list, failing unless the response is 200.
func listRevisions(t *testing.T, srvURL, movID, token string) []map[string]any {
	t.Helper()
	resp := doRequest(t, "GET", srvURL+"/levitate/v1/movements/"+movID+"/revisions", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /movements/%s/revisions: got %d, want 200", movID, resp.StatusCode)
	}
	var revisions []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&revisions); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return revisions
}

func TestMovementRevisions_List_OtherUsersCustomMovement(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	ownerID := testutil.UserWithProfile(t, pool, "basic")
	ownerToken := testutil.SignedToken(t, ownerID, testSecret)
	otherToken := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "basic"), testSecret)

	var movID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO movements (name, catalog_status, slug, is_custom, created_by)
		 VALUES ('Test Rev List Custom XQZT', 'private', 'test-rev-list-custom-xqzt', true, $1) RETURNING id`,
		ownerID,
	).Scan(&movID); err != nil {
		t.Fatalf("insert custom movement: %v", err)
	}

	// The API no longer files revisions on custom movements, so seed one
	// directly. Approved, so only the custom-movement guard keeps it hidden.
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO movement_revisions (movement_id, version, change_summary, cues, created_by, status)
		 VALUES ($1, 1, 'private notes', 'secret cue', $2, 'approved')`,
		movID, ownerID,
	); err != nil {
		t.Fatalf("insert revision: %v", err)
	}

	if got := listRevisions(t, srv.URL, movID, otherToken); len(got) != 0 {
		t.Errorf("another user listed %d revisions of a custom movement they do not own, want 0: %v", len(got), got)
	}
	if got := listRevisions(t, srv.URL, movID, ownerToken); len(got) != 1 {
		t.Errorf("owner listed %d revisions of their custom movement, want 1", len(got))
	}
}

func TestMovementRevisions_List_HidesOtherUsersUnapproved(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	adminToken := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret)
	submitterToken := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "basic"), testSecret)
	otherToken := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "basic"), testSecret)
	movID := insertTestMovement(t, pool, "Test Rev List Pending XQZT", "test-rev-list-pending-xqzt", "approved")

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/revisions", submitterToken,
		`{"change_summary":"pending change"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create revision setup: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	revID := created["id"].(string)

	if got := listRevisions(t, srv.URL, movID, otherToken); len(got) != 0 {
		t.Errorf("another user listed %d pending revisions, want 0", len(got))
	}
	if got := listRevisions(t, srv.URL, movID, submitterToken); len(got) != 1 {
		t.Errorf("submitter listed %d of their own revisions, want 1", len(got))
	}

	r2 := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/movements/"+movID+"/revisions/"+revID+"/approve", adminToken, "")
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("approve revision: got %d, want 200", r2.StatusCode)
	}

	if got := listRevisions(t, srv.URL, movID, otherToken); len(got) != 1 {
		t.Errorf("another user listed %d revisions after approval, want 1", len(got))
	}
}

func TestMovementRevisions_List_MalformedMovementID(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	token := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "basic"), testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/movements/not-a-uuid/revisions", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /movements/not-a-uuid/revisions: got %d, want 404", resp.StatusCode)
	}
}

// ─── ListApproved ─────────────────────────────────────────────────────────────

func TestMovementRevisions_ListApproved_NoAuthRequired(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	movID := insertTestMovement(t, pool, "Test Rev ListApproved Noauth XQZT", "test-rev-listapproved-noauth-xqzt", "approved")

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/movements/"+movID+"/revisions/approved", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /movements/{id}/revisions/approved (no auth): got %d, want 200", resp.StatusCode)
	}
}

func TestMovementRevisions_ListApproved(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	submitterID := testutil.UserWithProfile(t, pool, "basic")
	submitterToken := testutil.SignedToken(t, submitterID, testSecret)
	movID := insertTestMovement(t, pool, "Test Rev ListApproved XQZT", "test-rev-listapproved-xqzt", "approved")

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/revisions", submitterToken,
		`{"change_summary":"approved change"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create revision: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	revID := created["id"].(string)

	r2 := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/movements/"+movID+"/revisions/"+revID+"/approve",
		adminToken, "")
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("approve revision: got %d, want 200", r2.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/movements/"+movID+"/revisions/approved", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /movements/{id}/revisions/approved: got %d, want 200", resp.StatusCode)
	}
	var revisions []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&revisions); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(revisions) != 1 {
		t.Errorf("expected 1 approved revision, got %d", len(revisions))
	}
}

// ─── GetRevision ──────────────────────────────────────────────────────────────

func TestMovementRevisions_GetRevision_NoAuthRequired(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	submitterID := testutil.UserWithProfile(t, pool, "basic")
	submitterToken := testutil.SignedToken(t, submitterID, testSecret)
	movID := insertTestMovement(t, pool, "Test Rev GetRevision Noauth XQZT", "test-rev-getrevision-noauth-xqzt", "approved")

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/revisions", submitterToken,
		`{"change_summary":"snapshot"}`)
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	revID := created["id"].(string)

	r2 := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/movements/"+movID+"/revisions/"+revID+"/approve",
		adminToken, "")
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("approve revision: got %d, want 200", r2.StatusCode)
	}

	// No token — should still succeed for approved revision.
	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/movements/"+movID+"/revisions/"+revID, "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /movements/{id}/revisions/{revId} (no auth): got %d, want 200", resp.StatusCode)
	}
	var revision map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&revision); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if revision["id"] != revID {
		t.Errorf("id: got %v, want %v", revision["id"], revID)
	}
}

// The snapshot's approved_at is when the admin approved it, not when the
// revision was submitted (#2820).
func TestMovementRevisions_GetRevision_ApprovedAtIsReviewTime(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	submitterID := testutil.UserWithProfile(t, pool, "basic")
	submitterToken := testutil.SignedToken(t, submitterID, testSecret)
	movID := insertTestMovement(t, pool, "Test Rev ApprovedAt XQZT", "test-rev-approvedat-xqzt", "approved")

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/revisions", submitterToken,
		`{"change_summary":"approved later"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create revision: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	revID := created["id"].(string)

	if _, err := pool.Exec(context.Background(),
		`UPDATE movement_revisions SET created_at = now() - interval '1 hour' WHERE id = $1`, revID); err != nil {
		t.Fatalf("backdate revision: %v", err)
	}

	r2 := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/movements/"+movID+"/revisions/"+revID+"/approve",
		adminToken, "")
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("approve revision: got %d, want 200", r2.StatusCode)
	}

	check := func(name string, rev map[string]any) {
		t.Helper()
		createdAt, err := time.Parse(time.RFC3339Nano, rev["created_at"].(string))
		if err != nil {
			t.Fatalf("%s: parse created_at %v: %v", name, rev["created_at"], err)
		}
		approvedRaw, ok := rev["approved_at"].(string)
		if !ok {
			t.Fatalf("%s: approved_at missing: %v", name, rev)
		}
		approvedAt, err := time.Parse(time.RFC3339Nano, approvedRaw)
		if err != nil {
			t.Fatalf("%s: parse approved_at %q: %v", name, approvedRaw, err)
		}
		if approvedAt.Sub(createdAt) < 30*time.Minute {
			t.Errorf("%s: approved_at %v should be the approval time, not near created_at %v", name, approvedAt, createdAt)
		}
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/movements/"+movID+"/revisions/"+revID, "", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET revision: got %d, want 200", resp.StatusCode)
	}
	var revision map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&revision); err != nil {
		t.Fatalf("decode: %v", err)
	}
	check("GetRevision", revision)

	listResp := doRequest(t, "GET", srv.URL+"/levitate/v1/movements/"+movID+"/revisions/approved", "", "")
	defer listResp.Body.Close()
	var revisions []map[string]any
	if err := json.NewDecoder(listResp.Body).Decode(&revisions); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(revisions) != 1 {
		t.Fatalf("expected 1 approved revision, got %d", len(revisions))
	}
	check("ListApproved", revisions[0])
}

func TestMovementRevisions_GetRevision_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	movID := insertTestMovement(t, pool, "Test Rev GetRevision NotFound XQZT", "test-rev-getrevision-notfound-xqzt", "approved")

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/movements/"+movID+"/revisions/00000000-0000-0000-0000-000000000000", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /movements/{id}/revisions/{revId} (not found): got %d, want 404", resp.StatusCode)
	}
}

func TestMovementRevisions_GetRevision_OtherMovement(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	submitterID := testutil.UserWithProfile(t, pool, "basic")
	submitterToken := testutil.SignedToken(t, submitterID, testSecret)
	movA := insertTestMovement(t, pool, "Test Rev GetRevision OwnerA XQZT", "test-rev-getrevision-ownera-xqzt", "approved")
	movB := insertTestMovement(t, pool, "Test Rev GetRevision OtherB XQZT", "test-rev-getrevision-otherb-xqzt", "approved")

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movA+"/revisions", submitterToken,
		`{"change_summary":"snapshot"}`)
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	revID := created["id"].(string)

	r2 := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/movements/"+movA+"/revisions/"+revID+"/approve",
		adminToken, "")
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("approve revision: got %d, want 200", r2.StatusCode)
	}

	// A's approved revision requested under B's id must not be served.
	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/movements/"+movB+"/revisions/"+revID, "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /movements/{other}/revisions/{revId}: got %d, want 404", resp.StatusCode)
	}
}

// ─── GetDetail ────────────────────────────────────────────────────────────────

func TestMovementRevisions_GetDetail_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/admin/revisions/00000000-0000-0000-0000-000000000000",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET /admin/revisions/{revId} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestMovementRevisions_GetDetail(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	submitterID := testutil.UserWithProfile(t, pool, "basic")
	submitterToken := testutil.SignedToken(t, submitterID, testSecret)
	movID := insertTestMovement(t, pool, "Test Rev GetDetail XQZT", "test-rev-getdetail-xqzt", "approved")

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/revisions", submitterToken,
		`{"change_summary":"needs admin review"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create revision: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	revID := created["id"].(string)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/admin/revisions/"+revID, adminToken, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/revisions/{revId}: got %d, want 200", resp.StatusCode)
	}
	var detail map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if detail["id"] != revID {
		t.Errorf("id: got %v, want %v", detail["id"], revID)
	}
	if detail["movement_name"] == nil {
		t.Errorf("movement_name should be present in detail response")
	}
}

// ─── Create ───────────────────────────────────────────────────────────────────

func TestMovementRevisions_Create_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	movID := insertTestMovement(t, pool, "Test Rev Create Unauth XQZT", "test-rev-create-unauth-xqzt", "approved")

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/movements/"+movID+"/revisions", "",
		`{"change_summary":"new version"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /movements/{id}/revisions (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestMovementRevisions_Create_UnknownMovement(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/movements/00000000-0000-0000-0000-000000000000/revisions", token,
		`{"change_summary":"x"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("POST /movements/{unknown}/revisions: got %d, want 404", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "movement not found") {
		t.Errorf("POST /movements/{unknown}/revisions: body %q, want 'movement not found'", body)
	}
}

// A revision's base is copied from the movement, so a custom movement (another
// user's private notes) or a soft-deleted one must not take a revision.
func TestMovementRevisions_Create_NotCatalogMovement(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	ownerID := testutil.UserWithProfile(t, pool, "basic")
	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)

	var customID, deletedID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO movements (name, catalog_status, is_custom, created_by, notes)
		 VALUES ('Private Rev Target XQZT', 'private', true, $1, 'my private notes') RETURNING id`,
		ownerID,
	).Scan(&customID); err != nil {
		t.Fatalf("insert custom movement: %v", err)
	}
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO movements (name, catalog_status, slug, deleted_at)
		 VALUES ('Deleted Rev Target XQZT', 'approved', 'deleted-rev-target-xqzt', now()) RETURNING id`,
	).Scan(&deletedID); err != nil {
		t.Fatalf("insert deleted movement: %v", err)
	}

	for name, movID := range map[string]string{"custom": customID, "deleted": deletedID} {
		resp := doRequest(t, "POST",
			srv.URL+"/levitate/v1/movements/"+movID+"/revisions", token,
			`{"change_summary":"x"}`)
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("POST /movements/{%s}/revisions: got %d, want 404", name, resp.StatusCode)
		}
	}

	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM movement_revisions`).Scan(&n); err != nil {
		t.Fatalf("count revisions: %v", err)
	}
	if n != 0 {
		t.Errorf("movement_revisions rows: got %d, want 0", n)
	}
}

func TestMovementRevisions_Create_MalformedMovementID(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/movements/not-a-uuid/revisions", token,
		`{"change_summary":"x"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("POST /movements/{malformed}/revisions: got %d, want 404", resp.StatusCode)
	}
}

func TestMovementRevisions_Create(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)
	movID := insertTestMovement(t, pool, "Test Rev Create XQZT", "test-rev-create-xqzt", "approved")

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/movements/"+movID+"/revisions", token,
		`{"change_summary":"improved cues","cues":"squeeze at top"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /movements/{id}/revisions: got %d, want 201", resp.StatusCode)
	}
	var revision map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&revision); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if revision["status"] != "pending" {
		t.Errorf("status: got %v, want pending", revision["status"])
	}
	if revision["movement_id"] != movID {
		t.Errorf("movement_id: got %v, want %v", revision["movement_id"], movID)
	}
	if revision["version"] != float64(1) {
		t.Errorf("version: got %v, want 1", revision["version"])
	}
}

func TestMovementRevisions_Create_BlankChangeSummary(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)
	movID := insertTestMovement(t, pool, "Test Rev Create Blank XQZT", "test-rev-create-blank-xqzt", "approved")

	for name, body := range map[string]string{
		"missing": `{"description":"a valid description","cues":"squeeze at top"}`,
		"null":    `{"description":"a valid description","change_summary":null}`,
		"empty":   `{"description":"a valid description","change_summary":""}`,
		"spaces":  `{"description":"a valid description","change_summary":"   "}`,
	} {
		resp := doRequest(t, "POST",
			srv.URL+"/levitate/v1/movements/"+movID+"/revisions", token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s change_summary: got %d, want 400", name, resp.StatusCode)
		}
	}

	var count int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM movement_revisions WHERE movement_id = $1`, movID).Scan(&count); err != nil {
		t.Fatalf("count revisions: %v", err)
	}
	if count != 0 {
		t.Errorf("revisions created: got %d, want 0", count)
	}
}

func TestMovementRevisions_Create_TrimsChangeSummary(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)
	movID := insertTestMovement(t, pool, "Test Rev Create Trim XQZT", "test-rev-create-trim-xqzt", "approved")

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/movements/"+movID+"/revisions", token,
		`{"change_summary":"  fixed typo  "}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /movements/{id}/revisions: got %d, want 201", resp.StatusCode)
	}
	var revision map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&revision); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if revision["change_summary"] != "fixed typo" {
		t.Errorf("change_summary: got %q, want %q", revision["change_summary"], "fixed typo")
	}
}

// ─── ListPending ──────────────────────────────────────────────────────────────

func TestMovementRevisions_ListPending_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/revisions", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET /admin/revisions (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestMovementRevisions_ListPending(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	submitterID := testutil.UserWithProfile(t, pool, "basic")
	submitterToken := testutil.SignedToken(t, submitterID, testSecret)
	movID := insertTestMovement(t, pool, "Test Rev ListPending XQZT", "test-rev-listpending-xqzt", "approved")

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/revisions", submitterToken,
		`{"change_summary":"pending revision"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create revision: got %d, want 201", r1.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/revisions", adminToken, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/revisions: got %d, want 200", resp.StatusCode)
	}
	var revisions []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&revisions); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(revisions) < 1 {
		t.Errorf("expected at least 1 pending revision, got %d", len(revisions))
	}
}

// ─── Approve ──────────────────────────────────────────────────────────────────

func TestMovementRevisions_Approve_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/movements/00000000-0000-0000-0000-000000000000/revisions/00000000-0000-0000-0000-000000000000/approve",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT .../approve (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestMovementRevisions_Approve(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	submitterID := testutil.UserWithProfile(t, pool, "basic")
	submitterToken := testutil.SignedToken(t, submitterID, testSecret)
	movID := insertTestMovement(t, pool, "Test Rev Approve XQZT", "test-rev-approve-xqzt", "approved")

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/revisions", submitterToken,
		`{"change_summary":"better instructions","cues":"drive through heels"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create revision: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	revID := created["id"].(string)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/movements/"+movID+"/revisions/"+revID+"/approve",
		adminToken, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT .../approve: got %d, want 200", resp.StatusCode)
	}
	var approved map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&approved); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if approved["status"] != "approved" {
		t.Errorf("status: got %v, want approved", approved["status"])
	}

	// Verify movement.current_revision_id was updated to the approved revision.
	var currentRevID *string
	if err := pool.QueryRow(context.Background(),
		`SELECT current_revision_id FROM movements WHERE id = $1`, movID,
	).Scan(&currentRevID); err != nil {
		t.Fatalf("query movement current_revision_id: %v", err)
	}
	if currentRevID == nil || *currentRevID != revID {
		t.Errorf("movement.current_revision_id: got %v, want %s", currentRevID, revID)
	}

	// Verify contributor reputation was incremented (+10 score, +1 accepted_edits).
	var score, acceptedEdits int
	if err := pool.QueryRow(context.Background(),
		`SELECT score, accepted_edits FROM contributor_reputation WHERE user_id = $1`, submitterID,
	).Scan(&score, &acceptedEdits); err != nil {
		t.Fatalf("query contributor_reputation: %v", err)
	}
	if score != 10 {
		t.Errorf("contributor score: got %d, want 10", score)
	}
	if acceptedEdits != 1 {
		t.Errorf("accepted_edits: got %d, want 1", acceptedEdits)
	}
}

// createRevision submits a revision as token and returns its id.
func createRevision(t *testing.T, srvURL, movID, token, body string) string {
	t.Helper()
	resp := doRequest(t, "POST", srvURL+"/levitate/v1/movements/"+movID+"/revisions", token, body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create revision: got %d, want 201", resp.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(resp.Body).Decode(&created)
	return created["id"].(string)
}

// Two stale edits that each repeat the fields they did not change: approving
// the second must not revert the first's approved change (#2819).
func TestMovementRevisions_Approve_StaleEditKeepsEarlierApprovedChange(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	adminToken := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret)
	submitterToken := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "basic"), testSecret)
	movID := insertTestMovement(t, pool, "Test Rev Stale XQZT", "test-rev-stale-xqzt", "approved")
	if _, err := pool.Exec(context.Background(),
		`UPDATE movements SET cues = 'C0', common_mistakes = 'M0' WHERE id = $1`, movID); err != nil {
		t.Fatalf("seed movement: %v", err)
	}

	revA := createRevision(t, srv.URL, movID, submitterToken, `{"change_summary":"stale edit","cues":"A-cue","common_mistakes":"M0"}`)
	revB := createRevision(t, srv.URL, movID, submitterToken, `{"change_summary":"stale edit","cues":"C0","common_mistakes":"B-mistake"}`)

	respA := doRequest(t, "PUT", srv.URL+"/levitate/v1/movements/"+movID+"/revisions/"+revA+"/approve", adminToken, "")
	respA.Body.Close()
	if respA.StatusCode != http.StatusOK {
		t.Fatalf("approve A: got %d, want 200", respA.StatusCode)
	}

	detail := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/revisions/"+revB, adminToken, "")
	defer detail.Body.Close()
	var d struct {
		ChangedFields  []string `json:"changed_fields"`
		ConflictFields []string `json:"conflict_fields"`
	}
	if err := json.NewDecoder(detail.Body).Decode(&d); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if len(d.ChangedFields) != 1 || d.ChangedFields[0] != "common_mistakes" || len(d.ConflictFields) != 0 {
		t.Errorf("B detail: changed=%v conflicts=%v, want [common_mistakes] and []", d.ChangedFields, d.ConflictFields)
	}

	respB := doRequest(t, "PUT", srv.URL+"/levitate/v1/movements/"+movID+"/revisions/"+revB+"/approve", adminToken, "")
	respB.Body.Close()
	if respB.StatusCode != http.StatusOK {
		t.Fatalf("approve B: got %d, want 200", respB.StatusCode)
	}

	var cues, mistakes, currentRevID string
	if err := pool.QueryRow(context.Background(),
		`SELECT cues, common_mistakes, current_revision_id FROM movements WHERE id = $1`, movID,
	).Scan(&cues, &mistakes, &currentRevID); err != nil {
		t.Fatalf("query movement: %v", err)
	}
	if cues != "A-cue" || mistakes != "B-mistake" {
		t.Errorf("movement cues=%q common_mistakes=%q, want A-cue and B-mistake", cues, mistakes)
	}
	if currentRevID != revB {
		t.Errorf("current_revision_id = %s, want %s", currentRevID, revB)
	}
}

func TestMovementRevisions_Approve_ConflictingEditRefused(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	adminToken := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret)
	submitterToken := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "basic"), testSecret)
	movID := insertTestMovement(t, pool, "Test Rev Conflict XQZT", "test-rev-conflict-xqzt", "approved")
	if _, err := pool.Exec(context.Background(),
		`UPDATE movements SET cues = 'C0' WHERE id = $1`, movID); err != nil {
		t.Fatalf("seed movement: %v", err)
	}

	revA := createRevision(t, srv.URL, movID, submitterToken, `{"change_summary":"conflicting edit","cues":"A-cue"}`)
	revB := createRevision(t, srv.URL, movID, submitterToken, `{"change_summary":"conflicting edit","cues":"B-cue"}`)

	respA := doRequest(t, "PUT", srv.URL+"/levitate/v1/movements/"+movID+"/revisions/"+revA+"/approve", adminToken, "")
	respA.Body.Close()
	if respA.StatusCode != http.StatusOK {
		t.Fatalf("approve A: got %d, want 200", respA.StatusCode)
	}

	respB := doRequest(t, "PUT", srv.URL+"/levitate/v1/movements/"+movID+"/revisions/"+revB+"/approve", adminToken, "")
	defer respB.Body.Close()
	if respB.StatusCode != http.StatusConflict {
		t.Fatalf("approve B: got %d, want 409", respB.StatusCode)
	}

	var cues, statusB string
	if err := pool.QueryRow(context.Background(),
		`SELECT m.cues, r.status FROM movements m JOIN movement_revisions r ON r.movement_id = m.id
		 WHERE m.id = $1 AND r.id = $2`, movID, revB,
	).Scan(&cues, &statusB); err != nil {
		t.Fatalf("query: %v", err)
	}
	if cues != "A-cue" {
		t.Errorf("movement cues = %q, want A-cue", cues)
	}
	if statusB != "pending" {
		t.Errorf("revision B status = %q, want pending", statusB)
	}
}

// A queued revision must not be applied to a movement that is a user's custom
// movement or has been soft-deleted since it was submitted (#3018).
func TestMovementRevisions_Approve_RefusesCustomOrDeletedMovement(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	cases := []struct {
		name, change string
	}{
		{"custom", `UPDATE movements SET is_custom = true WHERE id = $1`},
		{"deleted", `UPDATE movements SET deleted_at = now() WHERE id = $1`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

			adminToken := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret)
			submitterToken := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "basic"), testSecret)
			movID := insertTestMovement(t, pool, "Test Rev Refuse XQZT", "test-rev-refuse-xqzt", "approved")
			if _, err := pool.Exec(context.Background(),
				`UPDATE movements SET cues = 'C0' WHERE id = $1`, movID); err != nil {
				t.Fatalf("seed movement: %v", err)
			}

			revID := createRevision(t, srv.URL, movID, submitterToken, `{"change_summary":"edit","cues":"new-cue"}`)
			if _, err := pool.Exec(context.Background(), tc.change, movID); err != nil {
				t.Fatalf("make movement %s: %v", tc.name, err)
			}

			resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/movements/"+movID+"/revisions/"+revID+"/approve", adminToken, "")
			resp.Body.Close()
			if resp.StatusCode != http.StatusNotFound {
				t.Fatalf("approve on %s movement: got %d, want 404", tc.name, resp.StatusCode)
			}

			var cues, status string
			var currentRevID *string
			if err := pool.QueryRow(context.Background(),
				`SELECT m.cues, m.current_revision_id, r.status FROM movements m JOIN movement_revisions r ON r.movement_id = m.id
				 WHERE m.id = $1 AND r.id = $2`, movID, revID,
			).Scan(&cues, &currentRevID, &status); err != nil {
				t.Fatalf("query: %v", err)
			}
			if cues != "C0" || currentRevID != nil {
				t.Errorf("movement cues=%q current_revision_id=%v, want C0 and nil", cues, currentRevID)
			}
			if status != "pending" {
				t.Errorf("revision status = %q, want pending", status)
			}
		})
	}
}

// ─── Reject ───────────────────────────────────────────────────────────────────

func TestMovementRevisions_Reject_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/movements/00000000-0000-0000-0000-000000000000/revisions/00000000-0000-0000-0000-000000000000/reject",
		token, `{"note":"not acceptable"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT .../reject (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestMovementRevisions_Reject(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "movement_revisions", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	submitterID := testutil.UserWithProfile(t, pool, "basic")
	submitterToken := testutil.SignedToken(t, submitterID, testSecret)
	movID := insertTestMovement(t, pool, "Test Rev Reject XQZT", "test-rev-reject-xqzt", "approved")

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/movements/"+movID+"/revisions", submitterToken,
		`{"change_summary":"questionable change"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create revision: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	revID := created["id"].(string)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/movements/"+movID+"/revisions/"+revID+"/reject",
		adminToken, `{"note":"does not meet quality standards"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT .../reject: got %d, want 200", resp.StatusCode)
	}
	var rejected map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&rejected); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if rejected["status"] != "rejected" {
		t.Errorf("status: got %v, want rejected", rejected["status"])
	}
	if rejected["review_note"] != "does not meet quality standards" {
		t.Errorf("review_note: got %v, want 'does not meet quality standards'", rejected["review_note"])
	}
}
