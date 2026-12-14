package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	appmiddleware "github.com/Spinner-Industries/levitate/levitate/api/internal/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestUserReports_CreateValidRelationshipInBothReporterDirections(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_reports", "user_blocks", "coach_client_relationships", "user_profiles", "users")
	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	otherCoachID := testutil.UserWithProfile(t, pool, "user")
	var firstRelationshipID, secondRelationshipID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id) VALUES ($1, $2) RETURNING id`,
		coachID, clientID,
	).Scan(&firstRelationshipID); err != nil {
		t.Fatalf("seed first relationship: %v", err)
	}
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id) VALUES ($1, $2) RETURNING id`,
		otherCoachID, coachID,
	).Scan(&secondRelationshipID); err != nil {
		t.Fatalf("seed second relationship: %v", err)
	}

	tests := []struct {
		name         string
		reporterID   string
		reportedID   string
		relationship string
	}{
		{"coach reports client", coachID, clientID, firstRelationshipID},
		{"client reports coach", coachID, otherCoachID, secondRelationshipID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := testutil.SignedToken(t, tt.reporterID, testSecret)
			body := fmt.Sprintf(`{"reported_user_id":%q,"coach_client_relationship_id":%q,"reason":"abuse"}`, tt.reportedID, tt.relationship)
			resp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-reports", token, body)
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusCreated {
				t.Fatalf("POST /user-reports: got %d, want 201", resp.StatusCode)
			}
		})
	}
}

func TestUserReports_CreateDeduplicatesUntilResolved(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_reports", "user_blocks", "coach_client_relationships", "user_profiles", "users")
	reporterID := testutil.UserWithProfile(t, pool, "user")
	reportedID := testutil.UserWithProfile(t, pool, "user")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, reporterID, testSecret)
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	body := fmt.Sprintf(`{"reported_user_id":%q,"reason":"abuse"}`, reportedID)

	first := doRequest(t, "POST", srv.URL+"/levitate/v1/user-reports", token, body)
	defer first.Body.Close()
	if first.StatusCode != http.StatusCreated {
		t.Fatalf("first report: got %d, want 201", first.StatusCode)
	}
	var created struct{ ID string `json:"id"` }
	if err := json.NewDecoder(first.Body).Decode(&created); err != nil {
		t.Fatalf("decode first report: %v", err)
	}
	duplicate := doRequest(t, "POST", srv.URL+"/levitate/v1/user-reports", token, body)
	duplicate.Body.Close()
	if duplicate.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate report: got %d, want 409", duplicate.StatusCode)
	}
	resolved := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/user-reports/"+created.ID, adminToken, `{"action":"none"}`)
	resolved.Body.Close()
	if resolved.StatusCode != http.StatusOK {
		t.Fatalf("resolve report: got %d, want 200", resolved.StatusCode)
	}
	again := doRequest(t, "POST", srv.URL+"/levitate/v1/user-reports", token, body)
	again.Body.Close()
	if again.StatusCode != http.StatusCreated {
		t.Fatalf("report after resolution: got %d, want 201", again.StatusCode)
	}
}

func TestUserReports_CreateRejectsSelfReport(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_reports", "user_profiles", "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-reports", token,
		fmt.Sprintf(`{"reported_user_id":%q,"reason":"test"}`, userID))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("self report: got %d, want 400", resp.StatusCode)
	}
}

func TestUserReports_CreateRejectsMismatchedAndMissingRelationship(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_reports", "coach_client_relationships", "user_profiles", "users")
	reporterID := testutil.UserWithProfile(t, pool, "user")
	reportedID := testutil.UserWithProfile(t, pool, "user")
	thirdID := testutil.UserWithProfile(t, pool, "user")
	var relationshipID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id) VALUES ($1, $2) RETURNING id`,
		reporterID, thirdID,
	).Scan(&relationshipID); err != nil {
		t.Fatalf("seed relationship: %v", err)
	}
	token := testutil.SignedToken(t, reporterID, testSecret)

	mismatched := doRequest(t, "POST", srv.URL+"/levitate/v1/user-reports", token,
		fmt.Sprintf(`{"reported_user_id":%q,"coach_client_relationship_id":%q,"reason":"abuse"}`, reportedID, relationshipID))
	mismatched.Body.Close()
	if mismatched.StatusCode != http.StatusBadRequest {
		t.Fatalf("mismatched relationship: got %d, want 400", mismatched.StatusCode)
	}
	missing := doRequest(t, "POST", srv.URL+"/levitate/v1/user-reports", token,
		fmt.Sprintf(`{"reported_user_id":%q,"coach_client_relationship_id":"00000000-0000-0000-0000-000000000000","reason":"abuse"}`, reportedID))
	missing.Body.Close()
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("missing relationship: got %d, want 404", missing.StatusCode)
	}
}

func TestUserReports_EndpointAuthAndValidation(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_reports", "user_profiles", "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	userToken := testutil.SignedToken(t, userID, testSecret)
	adminToken := testutil.SignedToken(t, adminID, testSecret)

	tests := []struct {
		name, method, path, token, body string
		want                            int
	}{
		{"create unauthorized", "POST", "/user-reports", "", `{}`, 401},
		{"create missing reason", "POST", "/user-reports", userToken, fmt.Sprintf(`{"reported_user_id":%q}`, adminID), 400},
		{"list unauthorized", "GET", "/admin/user-reports", "", "", 401},
		{"list forbidden", "GET", "/admin/user-reports", userToken, "", 403},
		{"resolve unauthorized", "PUT", "/admin/user-reports/00000000-0000-0000-0000-000000000000", "", `{"action":"none"}`, 401},
		{"resolve invalid action", "PUT", "/admin/user-reports/00000000-0000-0000-0000-000000000000", adminToken, `{"action":"bad"}`, 400},
		{"resolve not found", "PUT", "/admin/user-reports/00000000-0000-0000-0000-000000000000", adminToken, `{"action":"none"}`, 404},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := doRequest(t, tt.method, srv.URL+"/levitate/v1"+tt.path, tt.token, tt.body)
			defer resp.Body.Close()
			if resp.StatusCode != tt.want {
				t.Fatalf("got %d, want %d", resp.StatusCode, tt.want)
			}
		})
	}
}

func TestUserReports_AdminResolveSuspendUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_reports", "coach_profiles", "coach_client_relationships", "user_entitlements", "user_profiles", "users")
	reporterID := testutil.UserWithProfile(t, pool, "user")
	reportedID := testutil.UserWithProfile(t, pool, "user")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	for _, id := range []string{reporterID, reportedID} {
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO coach_profiles (id, is_listed, approved_at, approved_by) VALUES ($1, true, now(), $1)`, id,
		); err != nil {
			t.Fatalf("seed coach profile: %v", err)
		}
	}
	var reportID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO user_reports (reporter_user_id, reported_user_id, reason)
		 VALUES ($1, $2, 'dangerous conduct') RETURNING id`, reporterID, reportedID,
	).Scan(&reportID); err != nil {
		t.Fatalf("seed report: %v", err)
	}

	resp := doRequest(t, http.MethodPut, srv.URL+"/levitate/v1/admin/user-reports/"+reportID,
		testutil.SignedToken(t, adminID, testSecret), `{"action":"suspend_user"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("resolve suspend_user: got %d, want 200", resp.StatusCode)
	}
	var result map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result["resolution_action"] != "suspend_user" {
		t.Fatalf("resolution_action: got %v", result["resolution_action"])
	}

	// The suspension revoked the session the user had (#3389)...
	revoked := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/home",
		testutil.SignedToken(t, reportedID, testSecret), "")
	revoked.Body.Close()
	if revoked.StatusCode != http.StatusUnauthorized {
		t.Fatalf("session from before the suspension: got %d, want 401", revoked.StatusCode)
	}
	// ...and a fresh sign-in is refused as suspended.
	signedIn, err := appmiddleware.Tokens(pool).SignToken(context.Background(), testSecret, reportedID, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	tokens := map[string]string{
		reporterID: testutil.SignedToken(t, reporterID, testSecret),
		reportedID: signedIn,
	}
	blocked := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/home", signedIn, "")
	blocked.Body.Close()
	if blocked.StatusCode != http.StatusForbidden {
		t.Fatalf("suspended authenticated request: got %d, want 403", blocked.StatusCode)
	}

	for _, request := range []struct {
		name, requesterID, coachID string
	}{
		{"active user asks suspended coach", reporterID, reportedID},
		{"suspended user asks active coach", reportedID, reporterID},
	} {
		t.Run(request.name, func(t *testing.T) {
			response := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/marketplace/coaches/"+request.coachID+"/connect",
				tokens[request.requesterID], `{}`)
			response.Body.Close()
			if response.StatusCode != http.StatusForbidden {
				t.Fatalf("got %d, want 403", response.StatusCode)
			}
		})
	}
}

func TestUserReports_AdminResolveRemoveContent(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_reports", "workouts", "user_profiles", "users")
	ctx := context.Background()
	reporterID := testutil.UserWithProfile(t, pool, "user")
	reportedID := testutil.UserWithProfile(t, pool, "user")
	adminID := testutil.UserWithProfile(t, pool, "admin")

	var workoutID, reportID string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, created_by) VALUES ('reported workout', $1) RETURNING id`, reportedID).Scan(&workoutID); err != nil {
		t.Fatalf("seed workout: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO user_reports (reporter_user_id, reported_user_id, content_type, content_id, reason) VALUES ($1, $2, 'workout', $3, 'abuse') RETURNING id`, reporterID, reportedID, workoutID).Scan(&reportID); err != nil {
		t.Fatalf("seed report: %v", err)
	}

	resp := doRequest(t, http.MethodPut, srv.URL+"/levitate/v1/admin/user-reports/"+reportID,
		testutil.SignedToken(t, adminID, testSecret), `{"action":"remove_content"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("resolve remove_content: got %d, want 200", resp.StatusCode)
	}
	var result map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result["resolution_action"] != "remove_content" {
		t.Fatalf("resolution_action: got %v", result["resolution_action"])
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM workouts WHERE id=$1`, workoutID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("removed workout count: got %d, err %v", count, err)
	}
}

func TestUserReports_AdminListAndResolveBlock(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_reports", "user_blocks", "coach_profiles", "coach_client_relationships", "user_entitlements", "user_profiles", "users")
	n := time.Now().UnixNano()
	coachEmail := fmt.Sprintf("report-coach-%d@example.com", n)
	clientEmail := fmt.Sprintf("report-client-%d@example.com", n)
	coachID := userWithEmail(t, pool, coachEmail)
	clientID := userWithEmail(t, pool, clientEmail)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	var relationshipID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at)
		 VALUES ($1, $2, 'active', now()) RETURNING id`, coachID, clientID,
	).Scan(&relationshipID); err != nil {
		t.Fatalf("seed relationship: %v", err)
	}
	clientToken := testutil.SignedToken(t, clientID, testSecret)
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	createdResp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-reports", clientToken,
		fmt.Sprintf(`{"reported_user_id":%q,"coach_client_relationship_id":%q,"reason":"abuse"}`, coachID, relationshipID))
	defer createdResp.Body.Close()
	if createdResp.StatusCode != http.StatusCreated {
		t.Fatalf("create report: got %d, want 201", createdResp.StatusCode)
	}
	var created struct{ ID string `json:"id"` }
	if err := json.NewDecoder(createdResp.Body).Decode(&created); err != nil {
		t.Fatalf("decode report: %v", err)
	}

	list := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/user-reports", adminToken, "")
	defer list.Body.Close()
	if list.StatusCode != http.StatusOK {
		t.Fatalf("admin list: got %d, want 200", list.StatusCode)
	}
	var reports []map[string]any
	if err := json.NewDecoder(list.Body).Decode(&reports); err != nil || len(reports) != 1 {
		t.Fatalf("admin list reports: got %+v, err %v", reports, err)
	}

	resolved := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/user-reports/"+created.ID, adminToken, `{"action":"block"}`)
	defer resolved.Body.Close()
	if resolved.StatusCode != http.StatusOK {
		t.Fatalf("resolve block: got %d, want 200", resolved.StatusCode)
	}
	var result map[string]any
	if err := json.NewDecoder(resolved.Body).Decode(&result); err != nil {
		t.Fatalf("decode resolved: %v", err)
	}
	if result["resolution_action"] != "block" || result["resolved_at"] == nil {
		t.Fatalf("resolved report: %+v", result)
	}

	var status string
	if err := pool.QueryRow(context.Background(), `SELECT status FROM coach_client_relationships WHERE id=$1`, relationshipID).Scan(&status); err != nil || status != "removed" {
		t.Fatalf("relationship status: got %q, err %v", status, err)
	}
	for _, id := range []string{coachID, clientID} {
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO coach_profiles (id, is_listed, approved_at, approved_by) VALUES ($1, true, now(), $1)`, id,
		); err != nil {
			t.Fatalf("seed coach profile: %v", err)
		}
	}
	for _, request := range []struct{ token, coachID string }{
		{clientToken, coachID},
		{testutil.SignedToken(t, coachID, testSecret), clientID},
	} {
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/marketplace/coaches/"+request.coachID+"/connect", request.token, `{}`)
		resp.Body.Close()
		if resp.StatusCode != http.StatusConflict {
			t.Fatalf("blocked request: got %d, want 409", resp.StatusCode)
		}
	}
}

func TestUserReports_CreateNotifiesAdmins(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_reports")
	truncateNotifications(t, pool)
	reporterID := testutil.UserWithProfile(t, pool, "user")
	reportedID := testutil.UserWithProfile(t, pool, "user")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	putDevice(t, srv.URL, testutil.SignedToken(t, adminID, testSecret), pushTokenA, "", http.StatusOK)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-reports", testutil.SignedToken(t, reporterID, testSecret),
		fmt.Sprintf(`{"reported_user_id":%q,"reason":"private details here"}`, reportedID))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /user-reports: got %d, want 201", resp.StatusCode)
	}
	var created struct{ ID string `json:"id"` }
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	got := outbox(t, pool, adminID)
	if len(got) != 1 || got[0].Kind != "user_report" || got[0].Data["report_id"] != created.ID ||
		got[0].Data["report_type"] != "profile" {
		t.Fatalf("admin's outbox: %+v", got)
	}
	if got := outbox(t, pool, reportedID); len(got) != 0 {
		t.Errorf("reported user's outbox: %+v, want none", got)
	}

	// A rejected report sends nothing.
	dup := doRequest(t, "POST", srv.URL+"/levitate/v1/user-reports", testutil.SignedToken(t, reporterID, testSecret),
		fmt.Sprintf(`{"reported_user_id":%q,"reason":"again"}`, reportedID))
	dup.Body.Close()
	if dup.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate report: got %d, want 409", dup.StatusCode)
	}
	if got := outbox(t, pool, adminID); len(got) != 1 {
		t.Errorf("admin's outbox after a rejected report: %+v, want one", got)
	}
}

func TestUserReports_AdminQueueShowsBlocks(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_reports", "user_blocks", "coach_client_relationships", "user_profiles", "users")
	reporterID := testutil.UserWithProfile(t, pool, "user")
	reportedID := testutil.UserWithProfile(t, pool, "user")
	otherID := testutil.UserWithProfile(t, pool, "user")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	userToken := testutil.SignedToken(t, reporterID, testSecret)
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	for _, blocker := range []string{reporterID, otherID} {
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/user-blocks", testutil.SignedToken(t, blocker, testSecret),
			fmt.Sprintf(`{"blocked_user_id":%q}`, reportedID))
		resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("POST /user-blocks: got %d, want 204", resp.StatusCode)
		}
	}
	created := doRequest(t, "POST", srv.URL+"/levitate/v1/user-reports", userToken,
		fmt.Sprintf(`{"reported_user_id":%q,"reason":"abuse"}`, reportedID))
	created.Body.Close()
	if created.StatusCode != http.StatusCreated {
		t.Fatalf("create report: got %d, want 201", created.StatusCode)
	}

	list := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/user-reports", adminToken, "")
	defer list.Body.Close()
	var reports []map[string]any
	if err := json.NewDecoder(list.Body).Decode(&reports); err != nil || len(reports) != 1 {
		t.Fatalf("admin list: %+v, %v", reports, err)
	}
	if reports[0]["reported_user_block_count"] != float64(2) {
		t.Errorf("reported_user_block_count: got %v, want 2", reports[0]["reported_user_block_count"])
	}

	blocks := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/user-blocks", adminToken, "")
	defer blocks.Body.Close()
	if blocks.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/user-blocks: got %d, want 200", blocks.StatusCode)
	}
	var accounts []struct {
		UserID     string `json:"user_id"`
		BlockCount int    `json:"block_count"`
		Blocks     []struct {
			BlockerUserID string `json:"blocker_user_id"`
			CreatedAt     string `json:"created_at"`
		} `json:"blocks"`
	}
	if err := json.NewDecoder(blocks.Body).Decode(&accounts); err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 1 || accounts[0].UserID != reportedID || accounts[0].BlockCount != 2 ||
		len(accounts[0].Blocks) != 2 || accounts[0].Blocks[0].BlockerUserID != otherID {
		t.Fatalf("blocked accounts: %+v", accounts)
	}

	for _, tt := range []struct {
		name, token string
		want        int
	}{
		{"unauthorized", "", http.StatusUnauthorized},
		{"forbidden", userToken, http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/user-blocks", tt.token, "")
			resp.Body.Close()
			if resp.StatusCode != tt.want {
				t.Fatalf("got %d, want %d", resp.StatusCode, tt.want)
			}
		})
	}
}
