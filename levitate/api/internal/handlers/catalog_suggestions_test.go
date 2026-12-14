package handlers_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

const serviceAgentID = "00000000-0000-0000-0099-000000000001"

func serviceAgentToken(t *testing.T, db testutil.DBTX) string {
	t.Helper()
	if _, err := db.Exec(context.Background(),
		`INSERT INTO users (id, email) VALUES ($1, 'service-agent@levitate.internal')
		 ON CONFLICT (id) DO NOTHING`, serviceAgentID); err != nil {
		t.Fatalf("insert service agent user: %v", err)
	}
	if _, err := db.Exec(context.Background(),
		`INSERT INTO user_profiles (id, name, email, role, terms_accepted_at)
		 VALUES ($1, 'Service Agent', 'service-agent@levitate.internal', 'admin', now())
		 ON CONFLICT (id) DO UPDATE SET role = 'admin', terms_accepted_at = now()`, serviceAgentID); err != nil {
		t.Fatalf("insert service agent profile: %v", err)
	}
	return testutil.SignedToken(t, serviceAgentID, testSecret)
}

func createCatalogSuggestion(t *testing.T, srvURL, token, body string) map[string]any {
	t.Helper()
	resp := doRequest(t, "POST", srvURL+"/levitate/v1/admin/catalog-suggestions", token, body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/catalog-suggestions: got %d, want 201", resp.StatusCode)
	}
	var suggestion map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&suggestion); err != nil {
		t.Fatalf("decode suggestion: %v", err)
	}
	return suggestion
}

func TestCatalogSuggestions_Create_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/catalog-suggestions", "",
		`{"entity_type":"movement","operation":"modify","payload":{},"rationale":"normalize name","confidence":"mechanical"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /admin/catalog-suggestions (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestCatalogSuggestions_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-suggestions", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /admin/catalog-suggestions (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestCatalogSuggestions_Get_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-suggestions/00000000-0000-0000-0000-000000000000", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /admin/catalog-suggestions/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestCatalogSuggestions_Approve_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/catalog-suggestions/00000000-0000-0000-0000-000000000000/approve", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /admin/catalog-suggestions/{id}/approve (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestCatalogSuggestions_Reject_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/catalog-suggestions/00000000-0000-0000-0000-000000000000/reject", "", `{"note":"not a duplicate"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /admin/catalog-suggestions/{id}/reject (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestCatalogSuggestions_Create_ServiceAgentOnly(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_suggestions")

	serviceToken := serviceAgentToken(t, pool)
	suggestion := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"movement","operation":"modify","entity_id":"00000000-0000-0000-0000-000000000010","payload":{"name":"Deadlift"},"rationale":"normalize name","confidence":"mechanical"}`)

	if suggestion["status"] != "pending" {
		t.Errorf("status: got %v, want pending", suggestion["status"])
	}
	if suggestion["created_by"] != serviceAgentID {
		t.Errorf("created_by: got %v, want %s", suggestion["created_by"], serviceAgentID)
	}

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/catalog-suggestions", adminToken,
		`{"entity_type":"movement","operation":"delete","rationale":"duplicate","confidence":"judgment"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST /admin/catalog-suggestions (human admin): got %d, want 403", resp.StatusCode)
	}
}

func TestCatalogSuggestions_Create_QAUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_suggestions")

	const qaID = "00000000-0000-0000-0000-0000000000a1"
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO users (id, email) VALUES ($1, 'qa-agent@levitate.internal') ON CONFLICT (id) DO NOTHING`, qaID); err != nil {
		t.Fatalf("insert qa user: %v", err)
	}
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO user_profiles (id, name, email, role, terms_accepted_at)
		 VALUES ($1, 'QA Agent', 'qa-agent@levitate.internal', 'admin', now())
		 ON CONFLICT (id) DO UPDATE SET role = 'admin'`, qaID); err != nil {
		t.Fatalf("insert qa profile: %v", err)
	}
	suggestion := createCatalogSuggestion(t, srv.URL, testutil.SignedToken(t, qaID, testSecret),
		`{"entity_type":"movement","operation":"modify","payload":{"name":"QA 1 Hinge"},"rationale":"QA 1 seed","confidence":"judgment"}`)
	if suggestion["created_by"] != qaID {
		t.Errorf("created_by: got %v, want %s", suggestion["created_by"], qaID)
	}
}

func TestCatalogSuggestions_ListWithFilters(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_suggestions")
	serviceToken := serviceAgentToken(t, pool)

	createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"movement","operation":"modify","payload":{},"rationale":"mechanical cleanup","confidence":"mechanical"}`)
	createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"exercise","operation":"merge","payload":{},"rationale":"duplicate","confidence":"judgment"}`)

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-suggestions?entity_type=movement&operation=modify&status=pending&confidence=mechanical", adminToken, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/catalog-suggestions: got %d, want 200", resp.StatusCode)
	}
	var suggestions []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&suggestions); err != nil {
		t.Fatalf("decode suggestions: %v", err)
	}
	if len(suggestions) != 1 || suggestions[0]["entity_type"] != "movement" || suggestions[0]["confidence"] != "mechanical" {
		t.Fatalf("filtered suggestions: got %#v", suggestions)
	}
}

func TestCatalogSuggestions_SummaryRoundTripsAndIsOptional(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_suggestions")
	serviceToken := serviceAgentToken(t, pool)

	summary := "Delete workout 'Persist PL3x W2D5 — Rest'"
	withSummary := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"workout","operation":"delete","payload":{},"summary":"`+summary+`","rationale":"Workout has no exercises","confidence":"mechanical"}`)
	if withSummary["summary"] != summary {
		t.Errorf("created summary: got %#v, want %q", withSummary["summary"], summary)
	}
	// The agent may not send the field yet; the API stores null.
	withoutSummary := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"workout","operation":"delete","payload":{},"rationale":"older agent","confidence":"mechanical"}`)
	if got, ok := withoutSummary["summary"]; !ok || got != nil {
		t.Errorf("created without summary: got %#v (present=%v), want null", got, ok)
	}

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	getResp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-suggestions/"+withSummary["id"].(string), adminToken, "")
	defer getResp.Body.Close()
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/catalog-suggestions/{id}: got %d, want 200", getResp.StatusCode)
	}
	var fetched map[string]any
	if err := json.NewDecoder(getResp.Body).Decode(&fetched); err != nil {
		t.Fatal(err)
	}
	if fetched["summary"] != summary {
		t.Errorf("get summary: got %#v, want %q", fetched["summary"], summary)
	}

	listResp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-suggestions", adminToken, "")
	defer listResp.Body.Close()
	if listResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/catalog-suggestions: got %d, want 200", listResp.StatusCode)
	}
	var listed []map[string]any
	if err := json.NewDecoder(listResp.Body).Decode(&listed); err != nil {
		t.Fatal(err)
	}
	summaries := map[string]any{}
	for _, item := range listed {
		summaries[item["id"].(string)] = item["summary"]
	}
	if summaries[withSummary["id"].(string)] != summary || summaries[withoutSummary["id"].(string)] != nil {
		t.Errorf("listed summaries: got %#v", summaries)
	}
}

func TestCatalogSuggestions_ListRequiresAdmin(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	userID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-suggestions", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET /admin/catalog-suggestions (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestCatalogSuggestions_GetApproveAndReject(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_suggestions")
	serviceToken := serviceAgentToken(t, pool)
	movementID := insertTestMovement(t, pool, "Suggestion Approval Movement XQZT", "suggestion-approval-movement-xqzt", "pending")
	first := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"movement","operation":"approve","entity_id":"`+movementID+`","payload":{},"rationale":"complete","confidence":"judgment"}`)
	second := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"exercise","operation":"delete","payload":{},"rationale":"duplicate","confidence":"mechanical"}`)

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	firstID := first["id"].(string)
	getResp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-suggestions/"+firstID, adminToken, "")
	defer getResp.Body.Close()
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/catalog-suggestions/{id}: got %d, want 200", getResp.StatusCode)
	}

	approveResp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/catalog-suggestions/"+firstID+"/approve", adminToken, "")
	defer approveResp.Body.Close()
	var approved map[string]any
	if approveResp.StatusCode != http.StatusOK {
		t.Fatalf("PUT .../approve: got %d, want 200", approveResp.StatusCode)
	}
	if err := json.NewDecoder(approveResp.Body).Decode(&approved); err != nil {
		t.Fatal(err)
	}
	if approved["status"] != "approved" || approved["reviewed_by"] != adminID || approved["reviewed_at"] == nil {
		t.Errorf("approved suggestion: got %#v", approved)
	}
	repeatResp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/catalog-suggestions/"+firstID+"/approve", adminToken, "")
	defer repeatResp.Body.Close()
	if repeatResp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT .../approve (already decided): got %d, want 404", repeatResp.StatusCode)
	}

	secondID := second["id"].(string)
	rejectResp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/catalog-suggestions/"+secondID+"/reject", adminToken, `{"note":"not a duplicate"}`)
	defer rejectResp.Body.Close()
	var rejected map[string]any
	if rejectResp.StatusCode != http.StatusOK {
		t.Fatalf("PUT .../reject: got %d, want 200", rejectResp.StatusCode)
	}
	if err := json.NewDecoder(rejectResp.Body).Decode(&rejected); err != nil {
		t.Fatal(err)
	}
	if rejected["status"] != "rejected" || rejected["review_note"] != "not a duplicate" {
		t.Errorf("rejected suggestion: got %#v", rejected)
	}
}

func TestCatalogSuggestions_FailedDispatchRemainsPending(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_suggestions")
	serviceToken := serviceAgentToken(t, pool)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	workoutID := createTestWorkout(t, pool, adminID, "unsupported suggestion workout")
	suggestion := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"workout","operation":"approve","entity_id":"`+workoutID+`","payload":{},"rationale":"unsupported pair","confidence":"judgment"}`)

	id := suggestion["id"].(string)
	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/catalog-suggestions/"+id+"/approve", adminToken, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("PUT unsupported suggestion /approve: got %d, want 422", resp.StatusCode)
	}

	getResp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-suggestions/"+id, adminToken, "")
	defer getResp.Body.Close()
	var persisted map[string]any
	if err := json.NewDecoder(getResp.Body).Decode(&persisted); err != nil {
		t.Fatal(err)
	}
	if persisted["status"] != "pending" || persisted["reviewed_at"] != nil {
		t.Errorf("failed dispatch suggestion changed: %#v", persisted)
	}
}

func TestCatalogSuggestions_ApproveWorkoutDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_suggestions", "catalog_deletions", "deleted_workouts", "workout_logs", "workout_exercises", "workout_sections", "workouts", "user_profiles", "users")
	serviceToken := serviceAgentToken(t, pool)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	workoutID := createTestWorkout(t, pool, adminID, "suggestion delete workout")
	suggestion := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"workout","operation":"delete","entity_id":"`+workoutID+`","payload":{},"rationale":"workout has no exercises","confidence":"mechanical"}`)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/catalog-suggestions/"+suggestion["id"].(string)+"/approve", adminToken, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT workout delete suggestion /approve: got %d, want 200", resp.StatusCode)
	}
	var approved map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&approved); err != nil {
		t.Fatal(err)
	}
	if approved["status"] != "approved" {
		t.Fatalf("approved suggestion: got %#v", approved)
	}
	var count int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM workouts WHERE id=$1`, workoutID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("workout still exists after approved delete suggestion")
	}
}

// The cleaner proposes overlapping suggestions for one row. Approving one that
// removes the row closes the others that name it, rather than leaving them in
// the queue to fail with 404; suggestions about other rows stay pending.
func TestCatalogSuggestions_ApproveSupersedesSuggestionsForRemovedRow(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_suggestions", "catalog_deletions", "deleted_workouts", "workout_logs", "workout_exercises", "workout_sections", "workouts", "user_profiles", "users")
	serviceToken := serviceAgentToken(t, pool)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	removedID := createTestWorkout(t, pool, adminID, "superseded workout")
	keptID := createTestWorkout(t, pool, adminID, "kept workout")
	deletion := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"workout","operation":"delete","entity_id":"`+removedID+`","payload":{},"rationale":"workout has no exercises","confidence":"mechanical"}`)
	stale := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"workout","operation":"merge","entity_id":"`+keptID+`","related_entity_id":"`+removedID+`","payload":{},"rationale":"duplicate","confidence":"judgment"}`)
	unrelated := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"workout","operation":"modify","entity_id":"`+keptID+`","payload":{"name":"Kept"},"rationale":"rename","confidence":"mechanical"}`)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/catalog-suggestions/"+deletion["id"].(string)+"/approve", adminToken, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT workout delete suggestion /approve: got %d, want 200", resp.StatusCode)
	}

	for id, want := range map[string]string{stale["id"].(string): "rejected", unrelated["id"].(string): "pending"} {
		var status string
		if err := pool.QueryRow(context.Background(), `SELECT status FROM catalog_suggestions WHERE id=$1`, id).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if status != want {
			t.Errorf("suggestion %s: got status %q, want %q", id, status, want)
		}
	}
}

// A suggestion written before the catalog changed under it must fail with a
// 4xx that says why, and stay pending, rather than surface a 500 or a bare 404.
func TestCatalogSuggestions_ApproveStaleSuggestionExplainsAndRemainsPending(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_suggestions")
	serviceToken := serviceAgentToken(t, pool)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	movementID := insertTestMovement(t, pool, "Stale Suggestion Movement QZWX", "stale-suggestion-movement-qzwx", "approved")
	var exerciseID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO exercises (name, movement_id, movement_name, catalog_status) VALUES ('Stale Suggestion Exercise QZWX', $1, 'stale', 'approved') RETURNING id`,
		movementID,
	).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM exercises WHERE id=$1`, exerciseID) })
	goneMovementID := "4c323461-624d-43ee-9004-be5029ef0ca9"
	goneExerciseID := "4c323461-624d-43ee-9004-be5029ef0caa"

	tests := []struct {
		name    string
		body    string
		status  int
		message string
	}{
		{
			name:    "movement merged away",
			body:    `{"entity_type":"exercise","operation":"modify","entity_id":"` + exerciseID + `","payload":{"movement_id":"` + goneMovementID + `"},"rationale":"remap","confidence":"mechanical"}`,
			status:  http.StatusConflict,
			message: "movement " + goneMovementID + " no longer exists",
		},
		{
			name:    "empty payload",
			body:    `{"entity_type":"exercise","operation":"modify","entity_id":"` + exerciseID + `","payload":{},"rationale":"nothing","confidence":"judgment"}`,
			status:  http.StatusBadRequest,
			message: "modify suggestion has no changes",
		},
		{
			name:    "exercise gone",
			body:    `{"entity_type":"exercise","operation":"modify","entity_id":"` + goneExerciseID + `","payload":{"is_bilateral":true},"rationale":"gone","confidence":"mechanical"}`,
			status:  http.StatusConflict,
			message: "exercise " + goneExerciseID + " no longer exists",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			id := createCatalogSuggestion(t, srv.URL, serviceToken, test.body)["id"].(string)
			resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/catalog-suggestions/"+id+"/approve", adminToken, "")
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != test.status || strings.TrimSpace(string(body)) != test.message {
				t.Fatalf("PUT .../approve: got %d %q, want %d %q", resp.StatusCode, body, test.status, test.message)
			}

			getResp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-suggestions/"+id, adminToken, "")
			defer getResp.Body.Close()
			var persisted map[string]any
			if err := json.NewDecoder(getResp.Body).Decode(&persisted); err != nil {
				t.Fatal(err)
			}
			if persisted["status"] != "pending" {
				t.Errorf("stale suggestion status: got %v, want pending", persisted["status"])
			}
		})
	}
}

// The catalog cleaner's mechanical muscle mapping is a movement `modify`
// carrying muscle_links. Approving it must replace the movement's links; before
// #1641 the PATCH it dispatches to ignored the field and returned 200.
func TestCatalogSuggestions_ApproveMovementMuscleLinks(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_suggestions", "movement_muscles", "movements", "user_profiles", "users")
	serviceToken := serviceAgentToken(t, pool)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	movementID := createTestMovement(t, pool, "suggestion muscle links movement")
	ctx := context.Background()
	for _, name := range []string{"Suggestion Quads 1641", "Suggestion Glutes 1641", "Suggestion Calves 1641"} {
		if _, err := pool.Exec(ctx, `INSERT INTO muscles (name, body_region) VALUES ($1, 'quadriceps') ON CONFLICT (name) DO NOTHING`, name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO movement_muscles (movement_id, muscle_id, is_primary)
		 SELECT $1, id, true FROM muscles WHERE name = 'Suggestion Calves 1641'`, movementID); err != nil {
		t.Fatal(err)
	}
	suggestion := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"movement","operation":"modify","entity_id":"`+movementID+`",`+
			`"payload":{"muscle_links":[{"name":"Suggestion Quads 1641","is_primary":true},{"name":"Suggestion Glutes 1641","is_primary":false}]},`+
			`"rationale":"first listed becomes primary","confidence":"mechanical"}`)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/catalog-suggestions/"+suggestion["id"].(string)+"/approve", adminToken, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT movement muscle_links suggestion /approve: got %d, want 200", resp.StatusCode)
	}

	rows, err := pool.Query(ctx,
		`SELECT mu.name, mm.is_primary FROM movement_muscles mm JOIN muscles mu ON mu.id = mm.muscle_id
		 WHERE mm.movement_id = $1 ORDER BY mu.name`, movementID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]bool{}
	for rows.Next() {
		var name string
		var primary bool
		if err := rows.Scan(&name, &primary); err != nil {
			t.Fatal(err)
		}
		got[name] = primary
	}
	glutesPrimary, hasGlutes := got["Suggestion Glutes 1641"]
	if len(got) != 2 || !got["Suggestion Quads 1641"] || !hasGlutes || glutesPrimary {
		t.Errorf("movement muscle links after approval: got %v, want Quads primary + Glutes secondary", got)
	}
}

func TestCatalogSuggestions_CreateAdviseValidation(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_suggestions")
	serviceToken := serviceAgentToken(t, pool)
	const entity = `"entity_type":"exercise","operation":"advise","entity_id":"00000000-0000-0000-0000-000000000010","rationale":"coach view"`

	created := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{`+entity+`,"confidence":"judgment","payload":{"field":"sets/reps","current":null,"proposed":"3x8-10"}}`)
	if created["operation"] != "advise" {
		t.Errorf("created advise suggestion: got %#v", created)
	}

	for name, body := range map[string]string{
		"mechanical confidence": `{` + entity + `,"confidence":"mechanical","payload":{"field":"notes","current":"a","proposed":"b"}}`,
		"missing confidence":    `{` + entity + `,"payload":{"field":"notes","current":"a","proposed":"b"}}`,
		"missing payload":       `{` + entity + `,"confidence":"judgment"}`,
		"missing field":         `{` + entity + `,"confidence":"judgment","payload":{"current":"a","proposed":"b"}}`,
		"empty proposed":        `{` + entity + `,"confidence":"judgment","payload":{"field":"notes","current":"a","proposed":""}}`,
		"non-string current":    `{` + entity + `,"confidence":"judgment","payload":{"field":"notes","current":3,"proposed":"b"}}`,
		"extra payload key":     `{` + entity + `,"confidence":"judgment","payload":{"field":"notes","current":"a","proposed":"b","name":"x"}}`,
	} {
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/catalog-suggestions", serviceToken, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", name, resp.StatusCode)
		}
	}
}

// Approving an advise suggestion acknowledges it with the reviewer and note and
// changes nothing in the catalog.
func TestCatalogSuggestions_ApproveAdviseDispatchesNothing(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_suggestions")
	serviceToken := serviceAgentToken(t, pool)
	movementID := insertTestMovement(t, pool, "Advise Movement XQZT", "advise-movement-xqzt", "approved")
	ctx := context.Background()
	var before string
	if err := pool.QueryRow(ctx, `SELECT row_to_json(m)::text FROM movements m WHERE id = $1`, movementID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	suggestion := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"movement","operation":"advise","entity_id":"`+movementID+`",`+
			`"payload":{"field":"name","current":"Advise Movement XQZT","proposed":"Advised Movement"},`+
			`"rationale":"clearer name","confidence":"judgment"}`)

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/catalog-suggestions/"+suggestion["id"].(string)+"/approve", adminToken, `{"note":"renamed by hand"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT advise suggestion /approve: got %d, want 200", resp.StatusCode)
	}
	var approved map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&approved); err != nil {
		t.Fatal(err)
	}
	if approved["status"] != "approved" || approved["reviewed_by"] != adminID || approved["reviewed_at"] == nil || approved["review_note"] != "renamed by hand" {
		t.Errorf("approved advise suggestion: got %#v", approved)
	}

	var after string
	if err := pool.QueryRow(ctx, `SELECT row_to_json(m)::text FROM movements m WHERE id = $1`, movementID).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Errorf("approving advise changed the movement:\n before %s\n after  %s", before, after)
	}
}

// #3260: trashing a movement from the admin rejects the pending suggestions
// that point at it, with the reason, and leaves the rest pending.
func TestCatalogSuggestions_TrashingMovementRejectsItsSuggestions(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_suggestions")
	serviceToken := serviceAgentToken(t, pool)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	lunge := insertTestMovement(t, pool, "Lunge (Forward) TRSH", "lunge-forward-trsh", "approved")
	squat := insertTestMovement(t, pool, "Squat TRSH", "squat-trsh", "approved")
	var exerciseID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO exercises (name, movement_id, movement_name, catalog_status) VALUES ('Split Squat TRSH', $1, 'Squat TRSH', 'approved') RETURNING id`,
		squat).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM exercises WHERE id=$1`, exerciseID) })

	relink := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"exercise","operation":"modify","entity_id":"`+exerciseID+`","payload":{"movement_id":"`+lunge+`"},"rationale":"relink","confidence":"judgment"}`)
	modify := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"movement","operation":"modify","entity_id":"`+lunge+`","payload":{"notes":"x"},"rationale":"notes","confidence":"judgment"}`)
	other := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"exercise","operation":"modify","entity_id":"`+exerciseID+`","payload":{"is_bilateral":true},"rationale":"other","confidence":"judgment"}`)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/movements/"+lunge+"/soft-delete", adminToken, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT soft-delete: got %d, want 200", resp.StatusCode)
	}

	const note = `Movement "Lunge (Forward) TRSH" was moved to the trash`
	for id, want := range map[string][2]string{
		relink["id"].(string): {"rejected", note},
		modify["id"].(string): {"rejected", note},
		other["id"].(string):  {"pending", ""},
	} {
		getResp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-suggestions/"+id, adminToken, "")
		var got map[string]any
		_ = json.NewDecoder(getResp.Body).Decode(&got)
		getResp.Body.Close()
		gotNote, _ := got["review_note"].(string)
		if got["status"] != want[0] || gotNote != want[1] {
			t.Errorf("suggestion %s = %v %q, want %s %q", id, got["status"], gotNote, want[0], want[1])
		}
	}
}

// #3260: approving a suggestion that points at a trashed movement is a 409
// naming it, and writes nothing.
func TestCatalogSuggestions_ApproveTrashedMovementConflicts(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_suggestions")
	serviceToken := serviceAgentToken(t, pool)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	lunge := insertTestMovement(t, pool, "Lunge (Forward) APRV", "lunge-forward-aprv", "approved")
	squat := insertTestMovement(t, pool, "Squat APRV", "squat-aprv", "approved")
	var exerciseID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO exercises (name, movement_id, movement_name, catalog_status) VALUES ('Split Squat APRV', $1, 'Squat APRV', 'approved') RETURNING id`,
		squat).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM exercises WHERE id=$1`, exerciseID) })
	if _, err := pool.Exec(context.Background(), `UPDATE movements SET deleted_at = now() WHERE id = $1`, lunge); err != nil {
		t.Fatal(err)
	}
	id := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"exercise","operation":"modify","entity_id":"`+exerciseID+`","payload":{"movement_id":"`+lunge+`"},"rationale":"relink","confidence":"judgment"}`)["id"].(string)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/catalog-suggestions/"+id+"/approve", adminToken, "")
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if want := `Movement "Lunge (Forward) APRV" is in the trash`; resp.StatusCode != http.StatusConflict || strings.TrimSpace(string(body)) != want {
		t.Fatalf("PUT .../approve: got %d %q, want 409 %q", resp.StatusCode, body, want)
	}
	var movementID, status string
	if err := pool.QueryRow(context.Background(), `SELECT movement_id FROM exercises WHERE id = $1`, exerciseID).Scan(&movementID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT status FROM catalog_suggestions WHERE id = $1`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if movementID != squat || status != "pending" {
		t.Errorf("after a refused approve: exercise movement %s, suggestion %s; want %s and pending", movementID, status, squat)
	}
}
