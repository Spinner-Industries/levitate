package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/auth-kit/apple"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

type adminUserListResponse struct {
	Users []struct {
		ID           string  `json:"id"`
		Name         string  `json:"name"`
		Email        string  `json:"email"`
		Role         string  `json:"role"`
		SignInMethod string  `json:"sign_in_method"`
		SuspendedAt  *string `json:"suspended_at"`
		Effective    []struct {
			Axis string `json:"axis"`
			Tier string `json:"tier"`
		} `json:"effective_entitlements"`
	} `json:"users"`
	Total int `json:"total"`
}

type adminUserDetailResponse struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	Email            string  `json:"email"`
	Role             string  `json:"role"`
	SignInMethod     string  `json:"sign_in_method"`
	SuspendedAt      *string `json:"suspended_at"`
	SuspensionReason *string `json:"suspension_reason"`
	IsSelf           bool    `json:"is_self"`
	Actions          []struct {
		ActorID *string        `json:"actor_id"`
		Action  string         `json:"action"`
		Details map[string]any `json:"details"`
	} `json:"actions"`
}

func decodeAdminUserJSON[T any](t *testing.T, resp *http.Response, want int) T {
	t.Helper()
	defer resp.Body.Close()
	var value T
	if resp.StatusCode != want {
		t.Fatalf("status = %d, want %d", resp.StatusCode, want)
	}
	if err := json.NewDecoder(resp.Body).Decode(&value); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return value
}

func expectAdminUserStatus(t *testing.T, resp *http.Response, want int) {
	t.Helper()
	resp.Body.Close()
	if resp.StatusCode != want {
		t.Fatalf("%s %s = %d, want %d", resp.Request.Method, resp.Request.URL.Path, resp.StatusCode, want)
	}
}

func adminUserActionCount(t *testing.T, targetID, action string) int {
	t.Helper()
	pool := testutil.Connect(t)
	var count int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM admin_user_actions WHERE target_user_id = $1 AND action = $2`, targetID, action,
	).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestAdminUsersRequireAuthentication(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	expectAdminUserStatus(t, doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/admin/users", "", ""), http.StatusUnauthorized)
}

func TestAdminUsersForbidNonAdmins(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "admin_user_actions", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	userID := testutil.UserWithProfile(t, pool, "user")
	targetID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)
	base := srv.URL + "/levitate/v1/admin/users"
	for _, request := range []struct{ method, url, body string }{
		{http.MethodGet, base, ""},
		{http.MethodGet, base + "/" + targetID, ""},
		{http.MethodPatch, base + "/" + targetID, `{"name":"Renamed"}`},
		{http.MethodGet, base + "/" + targetID + "/delete-preview", ""},
		{http.MethodDelete, base + "/" + targetID, ""},
	} {
		expectAdminUserStatus(t, doRequest(t, request.method, request.url, token, request.body), http.StatusForbidden)
	}
	var count int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM users WHERE id = $1`, targetID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("non-admin request changed the target: count=%d err=%v", count, err)
	}
}

func TestAdminUsersListSearchAndPagination(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "admin_user_actions", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	ctx := context.Background()
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	var ids []string
	for i, name := range []string{"Alice Archer", "Bob Baker", "Alicia Keys"} {
		id := testutil.UserWithProfile(t, pool, "user")
		if _, err := pool.Exec(ctx, `UPDATE user_profiles SET name = $2 WHERE id = $1`, id, name); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE users SET email = $2, created_at = now() + make_interval(mins => $3) WHERE id = $1`,
			id, fmt.Sprintf("person%d@Example.com", i), i+1); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET apple_id = 'apple-bob', password_hash = NULL WHERE id = $1`, ids[1]); err != nil {
		t.Fatal(err)
	}
	base := srv.URL + "/levitate/v1/admin/users"

	all := decodeAdminUserJSON[adminUserListResponse](t, doRequest(t, http.MethodGet, base, token, ""), http.StatusOK)
	if all.Total != 4 || len(all.Users) != 4 || all.Users[0].ID != ids[2] {
		t.Fatalf("list = %+v, want 4 users newest first", all)
	}

	search := decodeAdminUserJSON[adminUserListResponse](t, doRequest(t, http.MethodGet, base+"?q=ALIC", token, ""), http.StatusOK)
	if search.Total != 2 || len(search.Users) != 2 || search.Users[0].ID != ids[2] || search.Users[1].ID != ids[0] {
		t.Fatalf("name search = %+v, want Alicia then Alice", search)
	}
	byEmail := decodeAdminUserJSON[adminUserListResponse](t, doRequest(t, http.MethodGet, base+"?q=person1@example", token, ""), http.StatusOK)
	if byEmail.Total != 1 || byEmail.Users[0].ID != ids[1] || byEmail.Users[0].SignInMethod != "apple" || byEmail.Users[0].Role != "user" {
		t.Fatalf("email search = %+v, want Bob signed in with Apple", byEmail)
	}

	page := decodeAdminUserJSON[adminUserListResponse](t, doRequest(t, http.MethodGet, base+"?limit=2&offset=2", token, ""), http.StatusOK)
	if page.Total != 4 || len(page.Users) != 2 || page.Users[0].ID != ids[0] || page.Users[1].ID != adminID {
		t.Fatalf("second page = %+v", page)
	}
	if page.Users[1].SignInMethod != "password" || page.Users[1].Role != "admin" {
		t.Fatalf("admin row = %+v", page.Users[1])
	}

	expectAdminUserStatus(t, doRequest(t, http.MethodGet, base+"?limit=0", token, ""), http.StatusBadRequest)
	expectAdminUserStatus(t, doRequest(t, http.MethodGet, base+"?offset=-1", token, ""), http.StatusBadRequest)
}

func TestAdminUsersGet(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "admin_user_actions", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	targetID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, adminID, testSecret)
	base := srv.URL + "/levitate/v1/admin/users/"

	target := decodeAdminUserJSON[adminUserDetailResponse](t, doRequest(t, http.MethodGet, base+targetID, token, ""), http.StatusOK)
	if target.ID != targetID || target.IsSelf || target.Actions == nil || len(target.Actions) != 0 {
		t.Fatalf("detail = %+v", target)
	}
	self := decodeAdminUserJSON[adminUserDetailResponse](t, doRequest(t, http.MethodGet, base+adminID, token, ""), http.StatusOK)
	if !self.IsSelf || self.Role != "admin" {
		t.Fatalf("self detail = %+v", self)
	}
	expectAdminUserStatus(t, doRequest(t, http.MethodGet, base+"00000000-0000-0000-0000-000000000000", token, ""), http.StatusNotFound)
}

func TestAdminUsersPatchEachFieldWritesAudit(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "admin_user_actions", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	targetID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, adminID, testSecret)
	url := srv.URL + "/levitate/v1/admin/users/" + targetID

	renamed := decodeAdminUserJSON[adminUserDetailResponse](t, doRequest(t, http.MethodPatch, url, token, `{"name":"  New Name  "}`), http.StatusOK)
	if renamed.Name != "New Name" || len(renamed.Actions) != 1 || renamed.Actions[0].Action != "name_change" ||
		renamed.Actions[0].Details["before"] != "Test User" || renamed.Actions[0].Details["after"] != "New Name" ||
		renamed.Actions[0].ActorID == nil || *renamed.Actions[0].ActorID != adminID {
		t.Fatalf("rename = %+v", renamed)
	}

	promoted := decodeAdminUserJSON[adminUserDetailResponse](t, doRequest(t, http.MethodPatch, url, token, `{"role":"admin"}`), http.StatusOK)
	if promoted.Role != "admin" || promoted.Actions[0].Action != "role_change" ||
		promoted.Actions[0].Details["before"] != "user" || promoted.Actions[0].Details["after"] != "admin" {
		t.Fatalf("promote = %+v", promoted)
	}
	demoted := decodeAdminUserJSON[adminUserDetailResponse](t, doRequest(t, http.MethodPatch, url, token, `{"role":"user"}`), http.StatusOK)
	if demoted.Role != "user" || demoted.Actions[0].Details["after"] != "user" {
		t.Fatalf("demote = %+v", demoted)
	}

	suspended := decodeAdminUserJSON[adminUserDetailResponse](t, doRequest(t, http.MethodPatch, url, token, `{"suspended":true,"suspension_reason":"Spam"}`), http.StatusOK)
	if suspended.SuspendedAt == nil || suspended.SuspensionReason == nil || *suspended.SuspensionReason != "Spam" ||
		suspended.Actions[0].Action != "suspend" || suspended.Actions[0].Details["after"] != "Spam" {
		t.Fatalf("suspend = %+v", suspended)
	}
	unsuspended := decodeAdminUserJSON[adminUserDetailResponse](t, doRequest(t, http.MethodPatch, url, token, `{"suspended":false}`), http.StatusOK)
	if unsuspended.SuspendedAt != nil || unsuspended.SuspensionReason != nil ||
		unsuspended.Actions[0].Action != "unsuspend" || unsuspended.Actions[0].Details["before"] != "Spam" {
		t.Fatalf("unsuspend = %+v", unsuspended)
	}

	// Unchanged values write no audit row.
	unchanged := decodeAdminUserJSON[adminUserDetailResponse](t, doRequest(t, http.MethodPatch, url, token, `{"name":"New Name","role":"user","suspended":false}`), http.StatusOK)
	if len(unchanged.Actions) != 5 {
		t.Fatalf("audit rows = %d, want 5", len(unchanged.Actions))
	}
}

func TestAdminUsersPatchRejectsInvalidInput(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "admin_user_actions", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	targetID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, adminID, testSecret)
	url := srv.URL + "/levitate/v1/admin/users/" + targetID
	for _, body := range []string{
		`{"suspended":true}`,
		`{"suspended":true,"suspension_reason":"   "}`,
		`{"suspension_reason":"no flag"}`,
		`{"role":"owner"}`,
		`{"name":" "}`,
		`{"email":"new@example.com"}`,
		`not json`,
	} {
		resp := doRequest(t, http.MethodPatch, url, token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("PATCH %s = %d, want 400", body, resp.StatusCode)
		}
	}
	expectAdminUserStatus(t, doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/admin/users/00000000-0000-0000-0000-000000000000", token, `{"name":"Ghost"}`), http.StatusNotFound)
	if n := adminUserActionCount(t, targetID, "suspend"); n != 0 {
		t.Fatalf("rejected patch wrote %d audit rows", n)
	}
}

func TestAdminUsersRejectSelfTarget(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "admin_user_actions", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	url := srv.URL + "/levitate/v1/admin/users/" + adminID

	expectAdminUserStatus(t, doRequest(t, http.MethodPatch, url, token, `{"role":"user"}`), http.StatusConflict)
	expectAdminUserStatus(t, doRequest(t, http.MethodPatch, url, token, `{"suspended":true,"suspension_reason":"oops"}`), http.StatusConflict)
	expectAdminUserStatus(t, doRequest(t, http.MethodDelete, url, token, ""), http.StatusConflict)
	// An admin may still rename themselves.
	renamed := decodeAdminUserJSON[adminUserDetailResponse](t, doRequest(t, http.MethodPatch, url, token, `{"name":"Me"}`), http.StatusOK)
	if renamed.Name != "Me" || renamed.Role != "admin" || renamed.SuspendedAt != nil {
		t.Fatalf("self rename = %+v", renamed)
	}
}

// seedPrivateTrainingData gives userID one row that account deletion removes
// for every privateTrainingDataDeletes statement, and one it must keep.
func seedPrivateTrainingData(t *testing.T, userID, otherUserID string) (gone, kept map[string]string) {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	insertID := func(query string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, query+" RETURNING id", args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	personal := insertID(`INSERT INTO workouts (name, created_by) VALUES ('My workout', $1)`, userID)
	shared := insertID(`INSERT INTO workouts (name, created_by) VALUES ('Shared workout', $1)`, userID)
	gone = map[string]string{
		"workouts":                personal,
		"workout_logs":            insertID(`INSERT INTO workout_logs (workout_id, created_by) VALUES ($1, $2)`, personal, userID),
		"progressions":            insertID(`INSERT INTO progressions (name, created_by) VALUES ('My plan', $1)`, userID),
		"gyms":                    insertID(`INSERT INTO gyms (name, created_by, catalog_status) VALUES ('Garage', $1, 'private')`, userID),
		"band_types":              insertID(`INSERT INTO band_types (company, color, resistance_level, is_custom, catalog_status, created_by) VALUES ('Mine', 'Red', 'medium', true, 'private', $1)`, userID),
		"machine_types":           insertID(`INSERT INTO machine_types (name, is_custom, catalog_status, created_by) VALUES ('My machine', true, 'private', $1)`, userID),
		"bug_reports":             insertID(`INSERT INTO bug_reports (id, user_id, description) VALUES (gen_random_uuid(), $1, 'The timer froze')`, userID),
		"crash_reports":           insertID(`INSERT INTO crash_reports (id, user_id, kind, payload) VALUES (gen_random_uuid(), $1, 'crash', '{}')`, userID),
		"activities":              insertID(`INSERT INTO activities (user_id, sport, name, started_at, local_date) VALUES ($1, 'climbing', 'Crag day', now(), CURRENT_DATE)`, userID),
		"integration_connections": insertID(`INSERT INTO integration_connections (user_id, provider, external_account_id, access_token_encrypted) VALUES ($1, 'strava', '1', '\x01')`, userID),
	}
	insertID(`INSERT INTO workout_logs (workout_id, created_by) VALUES ($1, $2)`, shared, otherUserID)
	kept = map[string]string{
		"workouts":      shared,
		"progressions":  insertID(`INSERT INTO progressions (name, created_by, is_marketplace) VALUES ('Published plan', $1, true)`, userID),
		"band_types":    insertID(`INSERT INTO band_types (company, color, resistance_level, catalog_status, created_by) VALUES ('Shared', 'Blue', 'heavy', 'approved', $1)`, userID),
		"machine_types": insertID(`INSERT INTO machine_types (name, catalog_status, created_by) VALUES ('Catalog machine', 'approved', $1)`, userID),
	}
	return gone, kept
}

func assertRowsDeleted(t *testing.T, who string, gone, kept map[string]string) {
	t.Helper()
	pool := testutil.Connect(t)
	exists := func(table, id string) bool {
		var n int
		if err := pool.QueryRow(context.Background(), fmt.Sprintf(`SELECT count(*) FROM %s WHERE id = $1`, table), id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 1
	}
	for table, id := range gone {
		if exists(table, id) {
			t.Errorf("%s: private %s row was retained", who, table)
		}
	}
	for table, id := range kept {
		if !exists(table, id) {
			t.Errorf("%s: shared %s row was deleted", who, table)
		}
	}
}

func TestAdminDeleteUserRemovesSameDataAsSelfDeletion(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "admin_user_actions", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	ctx := context.Background()
	adminID := testutil.UserWithProfile(t, pool, "admin")
	otherUserID := testutil.User(t, pool)
	selfDeleterID := testutil.UserWithProfile(t, pool, "user")
	targetID := testutil.UserWithProfile(t, pool, "user")
	selfGone, selfKept := seedPrivateTrainingData(t, selfDeleterID, otherUserID)
	adminGone, adminKept := seedPrivateTrainingData(t, targetID, otherUserID)
	var targetEmail string
	if err := pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, targetID).Scan(&targetEmail); err != nil {
		t.Fatal(err)
	}
	token := testutil.SignedToken(t, adminID, testSecret)
	url := srv.URL + "/levitate/v1/admin/users/" + targetID

	preview := decodeAdminUserJSON[struct {
		Counts          map[string]int64 `json:"counts"`
		AppleRevocation string           `json:"apple_revocation"`
	}](t, doRequest(t, http.MethodGet, url+"/delete-preview", token, ""), http.StatusOK)
	if preview.AppleRevocation != "not_apple" {
		t.Errorf("apple_revocation = %q, want not_apple", preview.AppleRevocation)
	}
	for kind := range adminGone {
		if preview.Counts[kind] != 1 {
			t.Errorf("preview %s = %d, want 1 (%v)", kind, preview.Counts[kind], preview.Counts)
		}
	}
	assertRowsDeleted(t, "after preview", map[string]string{}, adminGone)

	expectAdminUserStatus(t, doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/users/me", testutil.SignedToken(t, selfDeleterID, testSecret), ""), http.StatusNoContent)
	expectAdminUserStatus(t, doRequest(t, http.MethodDelete, url, token, ""), http.StatusNoContent)
	assertRowsDeleted(t, "self deletion", selfGone, selfKept)
	assertRowsDeleted(t, "admin deletion", adminGone, adminKept)

	var users int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE id = $1`, targetID).Scan(&users); err != nil || users != 0 {
		t.Fatalf("target user retained: count=%d err=%v", users, err)
	}
	var email, revocation string
	var actorID *string
	if err := pool.QueryRow(ctx,
		`SELECT actor_id, target_email, details->>'apple_revocation' FROM admin_user_actions WHERE target_user_id = $1 AND action = 'delete'`,
		targetID).Scan(&actorID, &email, &revocation); err != nil {
		t.Fatalf("delete audit row: %v", err)
	}
	if actorID == nil || *actorID != adminID || email != targetEmail || revocation != "not_apple" {
		t.Fatalf("audit row = actor %v email %q revocation %q", actorID, email, revocation)
	}

	expectAdminUserStatus(t, doRequest(t, http.MethodDelete, url, token, ""), http.StatusNotFound)
	expectAdminUserStatus(t, doRequest(t, http.MethodGet, url+"/delete-preview", token, ""), http.StatusNotFound)
}

func TestAdminDeleteAppleUserWithoutCredentialIsAudited(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "admin_user_actions", "apple_credentials", "users")
	ctx := context.Background()
	revoker := &fakeAppleRevoker{}
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{AppleClient: revoker})
	adminID := testutil.UserWithProfile(t, pool, "admin")
	targetID := testutil.UserWithProfile(t, pool, "user")
	if _, err := pool.Exec(ctx, `UPDATE users SET apple_id = 'admin-no-credential', password_hash = NULL WHERE id = $1`, targetID); err != nil {
		t.Fatal(err)
	}
	token := testutil.SignedToken(t, adminID, testSecret)
	url := srv.URL + "/levitate/v1/admin/users/" + targetID

	preview := decodeAdminUserJSON[struct {
		AppleRevocation string `json:"apple_revocation"`
	}](t, doRequest(t, http.MethodGet, url+"/delete-preview", token, ""), http.StatusOK)
	if preview.AppleRevocation != "no_credential" {
		t.Fatalf("apple_revocation = %q, want no_credential", preview.AppleRevocation)
	}

	expectAdminUserStatus(t, doRequest(t, http.MethodDelete, url, token, ""), http.StatusNoContent)
	if revoker.calls != 0 {
		t.Fatalf("revoke calls = %d, want 0", revoker.calls)
	}
	var revocation string
	if err := pool.QueryRow(ctx,
		`SELECT details->>'apple_revocation' FROM admin_user_actions WHERE target_user_id = $1 AND action = 'delete'`, targetID,
	).Scan(&revocation); err != nil || revocation != "skipped_no_credential" {
		t.Fatalf("audit apple_revocation = %q, %v", revocation, err)
	}
}

func TestAdminDeleteAppleUserRevokesAndRetriesAfterFailure(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "admin_user_actions", "apple_credentials", "users")
	ctx := context.Background()
	cipher, err := apple.NewTokenCipher(bytes.Repeat([]byte{5}, 32))
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := cipher.Encrypt("admin-refresh-token")
	if err != nil {
		t.Fatal(err)
	}
	revoker := &fakeAppleRevoker{err: errors.New("temporary Apple failure")}
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{AppleClient: revoker, AppleTokenCipher: cipher})
	adminID := testutil.UserWithProfile(t, pool, "admin")
	targetID := testutil.UserWithProfile(t, pool, "user")
	if _, err := pool.Exec(ctx, `UPDATE users SET apple_id = 'admin-with-credential', password_hash = NULL WHERE id = $1`, targetID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO apple_credentials (user_id, client_id, encrypted_refresh_token) VALUES ($1, 'ScotSpinner.Levitate', $2)`,
		targetID, encrypted); err != nil {
		t.Fatal(err)
	}
	token := testutil.SignedToken(t, adminID, testSecret)
	url := srv.URL + "/levitate/v1/admin/users/" + targetID

	preview := decodeAdminUserJSON[struct {
		AppleRevocation string `json:"apple_revocation"`
	}](t, doRequest(t, http.MethodGet, url+"/delete-preview", token, ""), http.StatusOK)
	if preview.AppleRevocation != "will_revoke" {
		t.Fatalf("apple_revocation = %q, want will_revoke", preview.AppleRevocation)
	}

	expectAdminUserStatus(t, doRequest(t, http.MethodDelete, url, token, ""), http.StatusServiceUnavailable)
	if n := adminUserActionCount(t, targetID, "delete"); n != 0 {
		t.Fatalf("failed delete wrote %d audit rows", n)
	}
	revoker.err = nil
	expectAdminUserStatus(t, doRequest(t, http.MethodDelete, url, token, ""), http.StatusNoContent)
	if revoker.calls != 2 || revoker.revokedTokens[1] != "admin-refresh-token" {
		t.Fatalf("revoke calls = %d tokens = %v", revoker.calls, revoker.revokedTokens)
	}
	var revocation string
	if err := pool.QueryRow(ctx,
		`SELECT details->>'apple_revocation' FROM admin_user_actions WHERE target_user_id = $1 AND action = 'delete'`, targetID,
	).Scan(&revocation); err != nil || revocation != "revoked" {
		t.Fatalf("audit apple_revocation = %q, %v", revocation, err)
	}
}

type adminEntitlementRow struct {
	Axis      string  `json:"axis"`
	Tier      string  `json:"tier"`
	Source    string  `json:"source"`
	ExpiresAt *string `json:"expires_at"`
}

type adminUserEntitlementsResponse struct {
	adminUserDetailResponse
	EffectiveEntitlements []adminEntitlementRow `json:"effective_entitlements"`
	EntitlementRows       []adminEntitlementRow `json:"entitlement_rows"`
}

func findEntitlement(rows []adminEntitlementRow, axis, source string) *adminEntitlementRow {
	for i := range rows {
		if rows[i].Axis == axis && (source == "" || rows[i].Source == source) {
			return &rows[i]
		}
	}
	return nil
}

func TestAdminEntitlementsRequireAdmin(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "admin_user_actions", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	userID := testutil.UserWithProfile(t, pool, "user")
	targetID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)
	base := srv.URL + "/levitate/v1/admin/users/" + targetID + "/entitlements"
	body := `[{"axis":"features","tier":"plus"}]`

	expectAdminUserStatus(t, doRequest(t, http.MethodPut, base, "", body), http.StatusUnauthorized)
	expectAdminUserStatus(t, doRequest(t, http.MethodDelete, base+"/features", "", ""), http.StatusUnauthorized)
	expectAdminUserStatus(t, doRequest(t, http.MethodPut, base, token, body), http.StatusForbidden)
	expectAdminUserStatus(t, doRequest(t, http.MethodDelete, base+"/features", token, ""), http.StatusForbidden)

	var count int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM user_entitlements WHERE user_id = $1`, targetID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("non-admin request wrote entitlements: count=%d err=%v", count, err)
	}
	if n := adminUserActionCount(t, targetID, "entitlement"); n != 0 {
		t.Fatalf("non-admin request wrote %d audit rows", n)
	}
}

func TestAdminEntitlementsGrantRevokeAndAudit(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "admin_user_actions", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	ctx := context.Background()
	adminID := testutil.UserWithProfile(t, pool, "admin")
	targetID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, adminID, testSecret)
	if _, err := pool.Exec(ctx,
		`INSERT INTO user_entitlements (user_id, axis, tier, source) VALUES ($1, 'features', 'plus', 'purchase')`, targetID); err != nil {
		t.Fatal(err)
	}
	url := srv.URL + "/levitate/v1/admin/users/" + targetID

	granted := decodeAdminUserJSON[adminUserEntitlementsResponse](t, doRequest(t, http.MethodPut, url+"/entitlements", token,
		`[{"axis":"features","tier":"plus"},{"axis":"ai","tier":"full","expires_at":"2099-01-01T00:00:00Z"},{"axis":"coaching","tier":"25"}]`),
		http.StatusOK)
	if len(granted.EntitlementRows) != 4 {
		t.Fatalf("rows = %+v, want 3 admin rows and the purchase", granted.EntitlementRows)
	}
	if e := findEntitlement(granted.EntitlementRows, "features", "admin"); e == nil || e.Tier != "plus" {
		t.Fatalf("admin features row = %+v, want plus", e)
	}
	if e := findEntitlement(granted.EntitlementRows, "ai", "admin"); e == nil || e.ExpiresAt == nil {
		t.Fatalf("ai row = %+v, want an expiry", e)
	}
	if n := adminUserActionCount(t, targetID, "entitlement"); n != 3 {
		t.Fatalf("audit rows = %d, want one per axis", n)
	}
	audit := granted.Actions[0]
	if audit.Action != "entitlement" || audit.ActorID == nil || *audit.ActorID != adminID || audit.Details["before"] != nil {
		t.Fatalf("audit = %+v", audit)
	}

	changed := decodeAdminUserJSON[adminUserEntitlementsResponse](t, doRequest(t, http.MethodPut, url+"/entitlements", token,
		`[{"axis":"features","tier":"plus"},{"axis":"coaching","tier":"10"}]`), http.StatusOK)
	change := changed.Actions[0]
	before, _ := change.Details["before"].(map[string]any)
	after, _ := change.Details["after"].(map[string]any)
	if change.Details["axis"] != "coaching" || before["tier"] != "25" || after["tier"] != "10" {
		t.Fatalf("change audit = %+v", change)
	}
	if n := adminUserActionCount(t, targetID, "entitlement"); n != 4 {
		t.Fatalf("audit rows = %d, want 4 (unchanged features is not audited)", n)
	}

	revoked := decodeAdminUserJSON[adminUserEntitlementsResponse](t, doRequest(t, http.MethodDelete, url+"/entitlements/features", token, ""), http.StatusOK)
	if findEntitlement(revoked.EntitlementRows, "features", "admin") != nil {
		t.Fatalf("admin features row survived the delete: %+v", revoked.EntitlementRows)
	}
	if e := findEntitlement(revoked.EntitlementRows, "features", "purchase"); e == nil || e.Tier != "plus" {
		t.Fatalf("purchase row = %+v, want it untouched", e)
	}
	if e := findEntitlement(revoked.EffectiveEntitlements, "features", ""); e == nil || e.Source != "purchase" {
		t.Fatalf("effective features after revoke = %+v, want the purchase", e)
	}
	if revoked.Actions[0].Details["axis"] != "features" || revoked.Actions[0].Details["after"] != nil {
		t.Fatalf("revoke audit = %+v", revoked.Actions[0])
	}
	if n := adminUserActionCount(t, targetID, "entitlement"); n != 5 {
		t.Fatalf("audit rows = %d, want 5", n)
	}

	// The axis now has no admin row: a second delete changes nothing.
	expectAdminUserStatus(t, doRequest(t, http.MethodDelete, url+"/entitlements/features", token, ""), http.StatusOK)
	if n := adminUserActionCount(t, targetID, "entitlement"); n != 5 {
		t.Fatalf("no-op delete wrote an audit row: %d", n)
	}
}

func TestAdminEntitlementsRejectInvalidInput(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "admin_user_actions", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	targetID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, adminID, testSecret)
	url := srv.URL + "/levitate/v1/admin/users/" + targetID + "/entitlements"
	for _, body := range []string{
		`[{"axis":"features","tier":"gold"}]`,
		`[{"axis":"features","tier":"pro"}]`,
		`[{"axis":"ai","tier":"pro"}]`,
		`[{"axis":"coaching","tier":"5"}]`,
		`[{"axis":"coaching","tier":10}]`,
		`[{"axis":"social","tier":"plus"}]`,
		`[{"axis":"features","tier":"plus"},{"axis":"features","tier":"pro"}]`,
		`[{"axis":"features","tier":"plus","expires_at":"2000-01-01T00:00:00Z"}]`,
		`[{"axis":"features","tier":"plus","source":"purchase"}]`,
		`{"axis":"features","tier":"plus"}`,
		`not json`,
	} {
		resp := doRequest(t, http.MethodPut, url, token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("PUT %s = %d, want 400", body, resp.StatusCode)
		}
	}
	expectAdminUserStatus(t, doRequest(t, http.MethodDelete, url+"/social", token, ""), http.StatusBadRequest)
	missing := srv.URL + "/levitate/v1/admin/users/00000000-0000-0000-0000-000000000000/entitlements"
	expectAdminUserStatus(t, doRequest(t, http.MethodPut, missing, token, `[{"axis":"ai","tier":"full"}]`), http.StatusNotFound)
	expectAdminUserStatus(t, doRequest(t, http.MethodDelete, missing+"/ai", token, ""), http.StatusNotFound)

	var count int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM user_entitlements WHERE user_id = $1`, targetID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("rejected requests wrote entitlements: count=%d err=%v", count, err)
	}
	if n := adminUserActionCount(t, targetID, "entitlement"); n != 0 {
		t.Fatalf("rejected requests wrote %d audit rows", n)
	}
}

func TestAdminUsersListShowsTiers(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "admin_user_actions", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	targetID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, adminID, testSecret)
	base := srv.URL + "/levitate/v1/admin/users"
	expectAdminUserStatus(t, doRequest(t, http.MethodPut, base+"/"+targetID+"/entitlements", token, `[{"axis":"features","tier":"plus"}]`), http.StatusOK)

	list := decodeAdminUserJSON[adminUserListResponse](t, doRequest(t, http.MethodGet, base, token, ""), http.StatusOK)
	for _, user := range list.Users {
		switch user.ID {
		case targetID:
			if len(user.Effective) != 1 || user.Effective[0].Axis != "features" || user.Effective[0].Tier != "plus" {
				t.Fatalf("target tiers = %+v", user.Effective)
			}
		case adminID:
			if len(user.Effective) != 3 {
				t.Fatalf("admin tiers = %+v, want the implicit max on all three axes", user.Effective)
			}
		}
	}
}

// Neither the list nor the detail names a level: no feature waits on one,
// whatever the rows hold.
func TestAdminUsersShowNoLevel(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "admin_user_actions", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	targetID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, adminID, testSecret)
	base := srv.URL + "/levitate/v1/admin/users"
	expectAdminUserStatus(t, doRequest(t, http.MethodPut, base+"/"+targetID+"/entitlements", token, `[{"axis":"coaching","tier":"4"}]`), http.StatusOK)

	detail := decodeAdminUserJSON[map[string]any](t, doRequest(t, http.MethodGet, base+"/"+targetID, token, ""), http.StatusOK)
	if _, ok := detail["level"]; ok {
		t.Errorf("detail carries a level: %v", detail["level"])
	}
	list := decodeAdminUserJSON[struct {
		Users []map[string]any `json:"users"`
	}](t, doRequest(t, http.MethodGet, base, token, ""), http.StatusOK)
	if len(list.Users) == 0 {
		t.Fatal("no users listed")
	}
	for _, user := range list.Users {
		if _, ok := user["level"]; ok {
			t.Errorf("list row %v carries a level", user["id"])
		}
	}
}

// With sends off, an admin deletion of an Apple user with a stored
// credential and a configured client still makes no Apple call: the preview
// says so and the audit row records the skip.
func TestAdminDeleteAppleUserWithSendsOffSkipsRevocation(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "admin_user_actions", "apple_credentials", "users")
	ctx := context.Background()
	cipher, err := apple.NewTokenCipher(bytes.Repeat([]byte{6}, 32))
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := cipher.Encrypt("refresh-token")
	if err != nil {
		t.Fatal(err)
	}
	revoker := &fakeAppleRevoker{}
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		AppleClient: revoker, AppleTokenCipher: cipher, SendsOff: true,
	})
	adminID := testutil.UserWithProfile(t, pool, "admin")
	targetID := testutil.UserWithProfile(t, pool, "user")
	if _, err := pool.Exec(ctx, `UPDATE users SET apple_id = 'admin-sends-off', password_hash = NULL WHERE id = $1`, targetID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO apple_credentials (user_id, client_id, encrypted_refresh_token) VALUES ($1, 'ScotSpinner.Levitate', $2)`,
		targetID, encrypted); err != nil {
		t.Fatal(err)
	}
	token := testutil.SignedToken(t, adminID, testSecret)
	url := srv.URL + "/levitate/v1/admin/users/" + targetID

	preview := decodeAdminUserJSON[struct {
		AppleRevocation string `json:"apple_revocation"`
	}](t, doRequest(t, http.MethodGet, url+"/delete-preview", token, ""), http.StatusOK)
	if preview.AppleRevocation != "sends_off" {
		t.Fatalf("apple_revocation = %q, want sends_off", preview.AppleRevocation)
	}

	expectAdminUserStatus(t, doRequest(t, http.MethodDelete, url, token, ""), http.StatusNoContent)
	if revoker.calls != 0 {
		t.Fatalf("revoke calls = %d, want 0", revoker.calls)
	}
	var revocation string
	if err := pool.QueryRow(ctx,
		`SELECT details->>'apple_revocation' FROM admin_user_actions WHERE target_user_id = $1 AND action = 'delete'`, targetID,
	).Scan(&revocation); err != nil || revocation != "skipped_sends_off" {
		t.Fatalf("audit apple_revocation = %q, %v", revocation, err)
	}
}
