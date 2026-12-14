package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

type adminReportResp struct {
	ID                      string  `json:"id"`
	Surface                 string  `json:"surface"`
	ContentType             *string `json:"content_type"`
	ContentID               *string `json:"content_id"`
	ContentText             *string `json:"content_text"`
	ReportedBio             *string `json:"reported_bio"`
	ReportedAvatarUpdatedAt *string `json:"reported_avatar_updated_at"`
	Status                  string  `json:"status"`
	ResolutionAction        *string `json:"resolution_action"`
}

func fileReport(t *testing.T, url, token, body string, wantStatus int) adminReportResp {
	t.Helper()
	resp := doRequest(t, http.MethodPost, url+"/levitate/v1/user-reports", token, body)
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("POST /user-reports %s: got %d, want %d", body, resp.StatusCode, wantStatus)
	}
	var r adminReportResp
	if wantStatus == http.StatusCreated {
		if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func resolveReport(t *testing.T, url, token, reportID, action string, wantStatus int) adminReportResp {
	t.Helper()
	resp := doRequest(t, http.MethodPut, url+"/levitate/v1/admin/user-reports/"+reportID, token,
		fmt.Sprintf(`{"action":%q}`, action))
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("resolve %s: got %d, want %d", action, resp.StatusCode, wantStatus)
	}
	var r adminReportResp
	if wantStatus == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func listAdminReports(t *testing.T, url, token string) []adminReportResp {
	t.Helper()
	resp := doRequest(t, http.MethodGet, url+"/levitate/v1/admin/user-reports", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/user-reports: got %d, want 200", resp.StatusCode)
	}
	var reports []adminReportResp
	if err := json.NewDecoder(resp.Body).Decode(&reports); err != nil {
		t.Fatal(err)
	}
	return reports
}

func TestUserReports_PostReportNamesThePostAndRemoveTakesItDown(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_reports")
	truncatePosts(t, pool)
	authorID, authorToken := socialUser(t, pool)
	readerID, readerToken := socialUser(t, pool)
	activeFollow(t, pool, readerID, authorID, "active")
	adminToken := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret)
	post := createPost(t, srv.URL, authorToken, postLog(t, srv.URL, authorToken, benchLog), `{"caption":"Offensive caption"}`, http.StatusCreated)
	ownPost := logAndPost(t, srv.URL, readerToken)

	// The post must be the reported user's.
	fileReport(t, srv.URL, readerToken,
		fmt.Sprintf(`{"reported_user_id":%q,"content_type":"post","content_id":%q,"reason":"spam"}`, authorID, ownPost.ID),
		http.StatusBadRequest)
	created := fileReport(t, srv.URL, readerToken,
		fmt.Sprintf(`{"reported_user_id":%q,"content_type":"post","content_id":%q,"reason":"offensive"}`, authorID, post.ID),
		http.StatusCreated)
	if created.Surface != "post" || created.ContentID == nil || *created.ContentID != post.ID {
		t.Fatalf("created report: %+v, want surface post naming the post", created)
	}

	reports := listAdminReports(t, srv.URL, adminToken)
	if len(reports) != 1 || reports[0].ContentText == nil || *reports[0].ContentText != "Offensive caption" {
		t.Fatalf("admin list: %+v, want the report with the post's caption", reports)
	}

	resolved := resolveReport(t, srv.URL, adminToken, created.ID, "remove_content", http.StatusOK)
	if resolved.ResolutionAction == nil || *resolved.ResolutionAction != "remove_content" || resolved.Status != "resolved" {
		t.Fatalf("resolved report: %+v", resolved)
	}
	getPost(t, srv.URL, readerToken, post.ID, http.StatusNotFound)
	getPost(t, srv.URL, authorToken, post.ID, http.StatusNotFound)
	if ids := postIDs(getPostPage(t, srv.URL, readerToken, "feed", http.StatusOK)); slices.Contains(ids, post.ID) {
		t.Errorf("feed after removal: %v still has the removed post", ids)
	}
	// The author's logged workout stays; only the post goes.
	var logs int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM workout_logs WHERE id = $1`, post.WorkoutLogID).Scan(&logs); err != nil || logs != 1 {
		t.Errorf("workout log after removing its post: %d rows, %v; want kept", logs, err)
	}
}

func TestUserReports_RemovePhoto(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_reports")
	truncateIdentity(t, pool)
	ownerID, ownerToken := socialUser(t, pool)
	_, reporterToken := socialUser(t, pool)
	adminToken := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret)
	avatarURL := srv.URL + "/levitate/v1/users/" + ownerID + "/avatar"
	put := putAvatar(t, srv.URL, ownerToken, "image/png", pngBytes(2048))
	put.Body.Close()
	if put.StatusCode != http.StatusNoContent {
		t.Fatalf("PUT /me/avatar: got %d, want 204", put.StatusCode)
	}

	created := fileReport(t, srv.URL, reporterToken,
		fmt.Sprintf(`{"reported_user_id":%q,"surface":"photo","reason":"explicit photo"}`, ownerID), http.StatusCreated)
	if created.Surface != "photo" || created.ReportedAvatarUpdatedAt == nil {
		t.Fatalf("created report: %+v, want surface photo with the current photo", created)
	}

	resolved := resolveReport(t, srv.URL, adminToken, created.ID, "remove_photo", http.StatusOK)
	if resolved.ResolutionAction == nil || *resolved.ResolutionAction != "remove_photo" || resolved.ReportedAvatarUpdatedAt != nil {
		t.Fatalf("resolved report: %+v, want remove_photo and no photo", resolved)
	}
	gone := doRequest(t, http.MethodGet, avatarURL, reporterToken, "")
	gone.Body.Close()
	if gone.StatusCode != http.StatusNotFound {
		t.Errorf("GET removed avatar: got %d, want 404", gone.StatusCode)
	}

	// The owner can set a new photo.
	again := putAvatar(t, srv.URL, ownerToken, "image/png", pngBytes(1024))
	again.Body.Close()
	if again.StatusCode != http.StatusNoContent {
		t.Fatalf("PUT /me/avatar after removal: got %d, want 204", again.StatusCode)
	}
	back := doRequest(t, http.MethodGet, avatarURL, reporterToken, "")
	back.Body.Close()
	if back.StatusCode != http.StatusOK {
		t.Errorf("GET new avatar: got %d, want 200", back.StatusCode)
	}
}

func TestUserReports_ClearBio(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_reports")
	truncateIdentity(t, pool)
	ownerID, ownerToken := socialUser(t, pool)
	_, reporterToken := socialUser(t, pool)
	adminToken := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret)
	if _, err := pool.Exec(context.Background(), `UPDATE user_profiles SET bio = 'Rude bio' WHERE id = $1`, ownerID); err != nil {
		t.Fatal(err)
	}

	created := fileReport(t, srv.URL, reporterToken,
		fmt.Sprintf(`{"reported_user_id":%q,"reason":"rude bio"}`, ownerID), http.StatusCreated)
	if created.Surface != "profile" {
		t.Fatalf("surface: got %q, want profile", created.Surface)
	}
	reports := listAdminReports(t, srv.URL, adminToken)
	if len(reports) != 1 || reports[0].ReportedBio == nil || *reports[0].ReportedBio != "Rude bio" {
		t.Fatalf("admin list: %+v, want the reported user's bio", reports)
	}

	resolved := resolveReport(t, srv.URL, adminToken, created.ID, "clear_bio", http.StatusOK)
	if resolved.ResolutionAction == nil || *resolved.ResolutionAction != "clear_bio" || resolved.ReportedBio != nil {
		t.Fatalf("resolved report: %+v, want clear_bio and no bio", resolved)
	}
	var bio *string
	if err := pool.QueryRow(context.Background(), `SELECT bio FROM user_profiles WHERE id = $1`, ownerID).Scan(&bio); err != nil || bio != nil {
		t.Fatalf("bio after clear_bio: %v, %v; want nil", bio, err)
	}

	// The owner can write a new bio.
	resp := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me", ownerToken, `{"bio":"Lifting daily."}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /me bio after clear: got %d, want 200", resp.StatusCode)
	}
	if err := pool.QueryRow(context.Background(), `SELECT bio FROM user_profiles WHERE id = $1`, ownerID).Scan(&bio); err != nil || bio == nil || *bio != "Lifting daily." {
		t.Fatalf("new bio: %v, %v", bio, err)
	}
}

func TestUserReports_ProfileActionsAreAdminOnly(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_reports")
	truncatePosts(t, pool)
	ownerID, ownerToken := socialUser(t, pool)
	reporterID, reporterToken := socialUser(t, pool)
	activeFollow(t, pool, reporterID, ownerID, "active")
	post := logAndPost(t, srv.URL, ownerToken)
	if _, err := pool.Exec(context.Background(), `UPDATE user_profiles SET bio = 'Rude bio' WHERE id = $1`, ownerID); err != nil {
		t.Fatal(err)
	}
	put := putAvatar(t, srv.URL, ownerToken, "image/png", pngBytes(2048))
	put.Body.Close()
	created := fileReport(t, srv.URL, reporterToken,
		fmt.Sprintf(`{"reported_user_id":%q,"content_type":"post","content_id":%q,"reason":"bad"}`, ownerID, post.ID),
		http.StatusCreated)

	for _, action := range []string{"remove_content", "remove_photo", "clear_bio"} {
		t.Run(action, func(t *testing.T) {
			resolveReport(t, srv.URL, "", created.ID, action, http.StatusUnauthorized)
			resolveReport(t, srv.URL, reporterToken, created.ID, action, http.StatusForbidden)
			resolveReport(t, srv.URL, ownerToken, created.ID, action, http.StatusForbidden)
		})
	}

	var status string
	var bio *string
	var avatars, posts int
	if err := pool.QueryRow(context.Background(),
		`SELECT (SELECT status FROM user_reports WHERE id = $1),
		        (SELECT bio FROM user_profiles WHERE id = $2),
		        (SELECT count(*) FROM user_avatars WHERE user_id = $2),
		        (SELECT count(*) FROM activity_posts WHERE id = $3)`,
		created.ID, ownerID, post.ID,
	).Scan(&status, &bio, &avatars, &posts); err != nil {
		t.Fatal(err)
	}
	if status != "open" || bio == nil || avatars != 1 || posts != 1 {
		t.Errorf("after non-admin attempts: status %q, bio %v, avatars %d, posts %d; want all untouched", status, bio, avatars, posts)
	}
}

func TestUserReports_CreateRejectsUnknownSurface(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_reports", "user_profiles", "users")
	reporterID := testutil.UserWithProfile(t, pool, "user")
	reportedID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, reporterID, testSecret)

	fileReport(t, srv.URL, token, fmt.Sprintf(`{"reported_user_id":%q,"surface":"post","reason":"x"}`, reportedID), http.StatusBadRequest)
	fileReport(t, srv.URL, token, fmt.Sprintf(`{"reported_user_id":%q,"surface":"nonsense","reason":"x"}`, reportedID), http.StatusBadRequest)
}
