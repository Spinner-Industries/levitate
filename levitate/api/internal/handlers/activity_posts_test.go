package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

type postResp struct {
	ID           string  `json:"id"`
	WorkoutLogID string  `json:"workout_log_id"`
	Caption      *string `json:"caption"`
	Private      bool    `json:"private"`
	Author       struct {
		ID string `json:"id"`
	} `json:"author"`
	Summary struct {
		WorkoutName     string  `json:"workout_name"`
		DurationSeconds int     `json:"duration_seconds"`
		SetCount        int     `json:"set_count"`
		VolumeLb        float64 `json:"volume_lb"`
		VolumeKg        float64 `json:"volume_kg"`
		Records         []struct {
			MovementName string  `json:"movement_name"`
			Kind         string  `json:"kind"`
			Value        float64 `json:"value"`
		} `json:"records"`
		MuscleGroups []string `json:"muscle_groups"`
	} `json:"summary"`
	ReactionCount  int     `json:"reaction_count"`
	CommentCount   int     `json:"comment_count"`
	ViewerReaction *string `json:"viewer_reaction"`
}

type postPageResp struct {
	Posts      []postResp `json:"posts"`
	NextCursor *string    `json:"next_cursor"`
}

func truncatePosts(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	testutil.Truncate(t, pool, "activity_post_comments", "activity_post_reactions", "activity_posts",
		"exercise_log_notes", "set_logs", "workout_logs",
		"user_follows", "user_avatars", "user_blocks", "user_entitlements", "user_profiles", "users")
}

const benchLog = `{"session_mode":"youLead","duration_seconds":1800,"sets":[` +
	`{"movement_name":"Bench Press","set_number":1,"weight":100,"weight_unit":"lb","reps":5},` +
	`{"movement_name":"Bench Press","set_number":2,"weight":50,"weight_unit":"kg","reps":5}]}`

func createPost(t *testing.T, url, token, logID, body string, wantStatus int) postResp {
	t.Helper()
	resp := doRequest(t, http.MethodPost, url+"/levitate/v1/workout-logs/"+logID+"/post", token, body)
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("POST /workout-logs/%s/post: got %d, want %d", logID, resp.StatusCode, wantStatus)
	}
	var p postResp
	if wantStatus < 300 {
		if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

// logAndPost logs a workout for the token's user and posts it.
func logAndPost(t *testing.T, url, token string) postResp {
	t.Helper()
	return createPost(t, url, token, postLog(t, url, token, benchLog), "", http.StatusCreated)
}

func getPost(t *testing.T, url, token, postID string, wantStatus int) postResp {
	t.Helper()
	resp := doRequest(t, http.MethodGet, url+"/levitate/v1/posts/"+postID, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("GET /posts/%s: got %d, want %d", postID, resp.StatusCode, wantStatus)
	}
	var p postResp
	if wantStatus == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func getPostPage(t *testing.T, url, token, path string, wantStatus int) postPageResp {
	t.Helper()
	resp := doRequest(t, http.MethodGet, url+"/levitate/v1/"+path, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("GET /%s: got %d, want %d", path, resp.StatusCode, wantStatus)
	}
	var page postPageResp
	if wantStatus == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
			t.Fatal(err)
		}
	}
	return page
}

func postIDs(page postPageResp) []string {
	ids := []string{}
	for _, p := range page.Posts {
		ids = append(ids, p.ID)
	}
	return ids
}

func activeFollow(t *testing.T, pool *pgxpool.Pool, followerID, followeeID, status string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO user_follows (follower_id, followee_id, status, accepted_at)
		 VALUES ($1, $2, $3, CASE WHEN $3 = 'active' THEN now() END)`,
		followerID, followeeID, status,
	); err != nil {
		t.Fatalf("insert follow: %v", err)
	}
}

// ── Auth and gating ──────────────────────────────────────────────────────────

func TestActivityPosts_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	id := "00000000-0000-0000-0000-000000000001"
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/workout-logs/" + id + "/post"},
		{http.MethodGet, "/posts/" + id},
		{http.MethodDelete, "/posts/" + id},
		{http.MethodGet, "/feed"},
		{http.MethodGet, "/users/" + id + "/posts"},
	} {
		resp := doRequest(t, tc.method, srv.URL+"/levitate/v1"+tc.path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: got %d, want 401", tc.method, tc.path, resp.StatusCode)
		}
	}
}

// The feed and posting are Free (ADR 064).
func TestActivityPosts_FreeUserAllowed(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncatePosts(t, pool)
	freeID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, freeID, testSecret)

	getPostPage(t, srv.URL, token, "feed", http.StatusOK)
	logID := postLog(t, srv.URL, token, benchLog)
	createPost(t, srv.URL, token, logID, "", http.StatusCreated)
}

// ── Create, get, delete ──────────────────────────────────────────────────────

func TestActivityPosts_CreateGetDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncatePosts(t, pool)
	authorID, authorToken := socialUser(t, pool)
	_, otherToken := socialUser(t, pool)

	logID := postLog(t, srv.URL, authorToken, benchLog)
	post := createPost(t, srv.URL, authorToken, logID, `{"caption":"  Heavy day  "}`, http.StatusCreated)
	if post.WorkoutLogID != logID || post.Author.ID != authorID || post.Caption == nil || *post.Caption != "Heavy day" {
		t.Fatalf("created post: %+v, want the log, the author and the trimmed caption", post)
	}
	again := createPost(t, srv.URL, authorToken, logID, `{"caption":"Another"}`, http.StatusOK)
	if again.ID != post.ID || again.Caption == nil || *again.Caption != "Heavy day" {
		t.Errorf("posting the log again: got %+v, want the existing post unchanged", again)
	}
	if got := getPost(t, srv.URL, authorToken, post.ID, http.StatusOK); got.ID != post.ID {
		t.Errorf("GET own post: got %s, want %s", got.ID, post.ID)
	}

	// Someone else's log, or one that does not exist, is a 404.
	createPost(t, srv.URL, otherToken, logID, "", http.StatusNotFound)
	createPost(t, srv.URL, authorToken, "00000000-0000-0000-0000-000000000001", "", http.StatusNotFound)
	createPost(t, srv.URL, authorToken, "not-a-uuid", "", http.StatusNotFound)

	// Only the author deletes.
	resp := doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/posts/"+post.ID, otherToken, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("DELETE someone else's post: got %d, want 404", resp.StatusCode)
	}
	resp = doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/posts/"+post.ID, authorToken, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE own post: got %d, want 204", resp.StatusCode)
	}
	getPost(t, srv.URL, authorToken, post.ID, http.StatusNotFound)
	resp = doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/posts/"+post.ID, authorToken, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("DELETE a deleted post: got %d, want 404", resp.StatusCode)
	}

	// The log survives its post and can be posted again, with no caption.
	reposted := createPost(t, srv.URL, authorToken, logID, "", http.StatusCreated)
	if reposted.Caption != nil {
		t.Errorf("post without a body: caption %q, want none", *reposted.Caption)
	}
}

func TestActivityPosts_CreateRejectsLongCaption(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncatePosts(t, pool)
	_, token := socialUser(t, pool)
	logID := postLog(t, srv.URL, token, benchLog)

	createPost(t, srv.URL, token, logID, fmt.Sprintf(`{"caption":%q}`, strings.Repeat("é", 501)), http.StatusBadRequest)
	createPost(t, srv.URL, token, logID, `{"caption":`, http.StatusBadRequest)
	createPost(t, srv.URL, token, logID, fmt.Sprintf(`{"caption":%q}`, strings.Repeat("é", 500)), http.StatusCreated)
}

func TestActivityPosts_DeletingLogDeletesPost(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncatePosts(t, pool)
	_, token := socialUser(t, pool)
	post := logAndPost(t, srv.URL, token)

	if _, err := pool.Exec(context.Background(), `DELETE FROM workout_logs WHERE id = $1`, post.WorkoutLogID); err != nil {
		t.Fatal(err)
	}
	getPost(t, srv.URL, token, post.ID, http.StatusNotFound)
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM activity_posts WHERE id = $1`, post.ID).Scan(&n); err != nil || n != 0 {
		t.Errorf("post rows after deleting the log: %d, %v; want 0", n, err)
	}
}

// ── Summary ──────────────────────────────────────────────────────────────────

func TestActivityPosts_SummaryMatchesLog(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncatePosts(t, pool)
	_, token := socialUser(t, pool)

	postLog(t, srv.URL, token, `{"session_mode":"youLead","duration_seconds":600,"sets":[`+
		`{"movement_name":"Bench Press","set_number":1,"weight":40,"weight_unit":"kg","reps":5}]}`)
	post := logAndPost(t, srv.URL, token)

	resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/workout-logs", token, "")
	defer resp.Body.Close()
	var logs []struct {
		ID              string  `json:"id"`
		WorkoutName     string  `json:"workout_name"`
		DurationSeconds int     `json:"duration_seconds"`
		SetCount        int     `json:"set_count"`
		TotalVolumeLb   float64 `json:"total_volume_lb"`
		TotalVolumeKg   float64 `json:"total_volume_kg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&logs); err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, l := range logs {
		if l.ID != post.WorkoutLogID {
			continue
		}
		found = true
		s := post.Summary
		if s.WorkoutName != l.WorkoutName || s.DurationSeconds != l.DurationSeconds || s.SetCount != l.SetCount ||
			s.VolumeLb != l.TotalVolumeLb || s.VolumeKg != l.TotalVolumeKg {
			t.Errorf("summary %+v does not match the log %+v", s, l)
		}
	}
	if !found {
		t.Fatalf("log %s not in GET /workout-logs", post.WorkoutLogID)
	}
	// 50 kg × 5 beats the earlier 40 kg × 5 (and the first set's 100 lb).
	var weight bool
	for _, r := range post.Summary.Records {
		if r.MovementName == "Bench Press" && r.Kind == "weight" && r.Value == 50 {
			weight = true
		}
	}
	if !weight {
		t.Errorf("records: %+v, want a 50 kg Bench Press weight record", post.Summary.Records)
	}
	if post.Summary.MuscleGroups == nil {
		t.Error("muscle_groups is null, want an array")
	}
}

// ── Feed ─────────────────────────────────────────────────────────────────────

func TestFeed_Membership(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncatePosts(t, pool)
	ctx := context.Background()

	viewerID, viewerToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)
	pendingID, pendingToken := socialUser(t, pool)
	_, strangerToken := socialUser(t, pool)
	privateID, privateToken := socialUser(t, pool)
	blockedID, blockedToken := socialUser(t, pool)
	suspendedID, suspendedToken := socialUser(t, pool)

	activeFollow(t, pool, viewerID, friendID, "active")
	activeFollow(t, pool, viewerID, pendingID, "pending")
	activeFollow(t, pool, viewerID, privateID, "active")
	activeFollow(t, pool, viewerID, blockedID, "active")
	activeFollow(t, pool, viewerID, suspendedID, "active")
	if _, err := pool.Exec(ctx, `UPDATE user_profiles SET activity_visibility = 'private' WHERE id = $1`, privateID); err != nil {
		t.Fatal(err)
	}
	blockUser(t, pool, blockedID, viewerID)

	own := logAndPost(t, srv.URL, viewerToken)
	friend := logAndPost(t, srv.URL, friendToken)
	pending := logAndPost(t, srv.URL, pendingToken)
	stranger := logAndPost(t, srv.URL, strangerToken)
	private := logAndPost(t, srv.URL, privateToken)
	blocked := logAndPost(t, srv.URL, blockedToken)
	suspended := logAndPost(t, srv.URL, suspendedToken)
	if _, err := pool.Exec(ctx, `UPDATE user_profiles SET suspended_at = now() WHERE id = $1`, suspendedID); err != nil {
		t.Fatal(err)
	}

	feed := getPostPage(t, srv.URL, viewerToken, "feed", http.StatusOK)
	if got, want := strings.Join(postIDs(feed), ","), friend.ID+","+own.ID; got != want {
		t.Errorf("viewer's feed: got %s, want the friend's post then their own (%s)", got, want)
	}
	for _, hidden := range []postResp{pending, stranger, private, blocked, suspended} {
		getPost(t, srv.URL, viewerToken, hidden.ID, http.StatusNotFound)
	}
	if got := getPost(t, srv.URL, viewerToken, friend.ID, http.StatusOK); got.Author.ID != friendID {
		t.Errorf("GET a followee's post: author %s, want %s", got.Author.ID, friendID)
	}

	// Following is one-way: the friend's feed holds only their own post.
	if got := postIDs(getPostPage(t, srv.URL, friendToken, "feed", http.StatusOK)); len(got) != 1 || got[0] != friend.ID {
		t.Errorf("friend's feed: got %v, want only their own post", got)
	}
	// A private author still sees their own post.
	if got := postIDs(getPostPage(t, srv.URL, privateToken, "feed", http.StatusOK)); len(got) != 1 || got[0] != private.ID {
		t.Errorf("private author's feed: got %v, want their own post", got)
	}
}

func TestFeed_Paging(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncatePosts(t, pool)
	_, token := socialUser(t, pool)

	var want []string
	for range 5 {
		want = append([]string{logAndPost(t, srv.URL, token).ID}, want...)
	}

	var got []string
	path := "feed?limit=2"
	for pages := 0; ; pages++ {
		if pages > 5 {
			t.Fatal("paging did not end")
		}
		page := getPostPage(t, srv.URL, token, path, http.StatusOK)
		got = append(got, postIDs(page)...)
		if page.NextCursor == nil {
			if len(page.Posts) != 1 {
				t.Errorf("last page: %d posts, want 1", len(page.Posts))
			}
			break
		}
		if len(page.Posts) != 2 {
			t.Errorf("page with a next cursor: %d posts, want 2", len(page.Posts))
		}
		path = "feed?limit=2&cursor=" + url.QueryEscape(*page.NextCursor)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("paged feed: got %v, want %v (newest first, each once)", got, want)
	}

	if page := getPostPage(t, srv.URL, token, "feed", http.StatusOK); len(page.Posts) != 5 || page.NextCursor != nil {
		t.Errorf("default page: %d posts, next %v; want all 5 and no cursor", len(page.Posts), page.NextCursor)
	}
	getPostPage(t, srv.URL, token, "feed?cursor=bogus", http.StatusBadRequest)
	getPostPage(t, srv.URL, token, "feed?limit=0", http.StatusBadRequest)
	getPostPage(t, srv.URL, token, "feed?limit=51", http.StatusBadRequest)
}

// ── A user's posts ───────────────────────────────────────────────────────────

func TestUserPosts(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncatePosts(t, pool)

	viewerID, viewerToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)
	strangerID, strangerToken := socialUser(t, pool)
	blockerID, blockerToken := socialUser(t, pool)
	activeFollow(t, pool, viewerID, friendID, "active")
	blockUser(t, pool, blockerID, viewerID)

	friendPost := logAndPost(t, srv.URL, friendToken)
	logAndPost(t, srv.URL, strangerToken)
	logAndPost(t, srv.URL, blockerToken)
	own := logAndPost(t, srv.URL, viewerToken)

	if got := postIDs(getPostPage(t, srv.URL, viewerToken, "users/"+friendID+"/posts", http.StatusOK)); len(got) != 1 || got[0] != friendPost.ID {
		t.Errorf("a followee's posts: got %v, want their post", got)
	}
	if got := postIDs(getPostPage(t, srv.URL, viewerToken, "users/"+viewerID+"/posts", http.StatusOK)); len(got) != 1 || got[0] != own.ID {
		t.Errorf("own posts: got %v, want own post", got)
	}
	if got := getPostPage(t, srv.URL, viewerToken, "users/"+strangerID+"/posts", http.StatusOK); len(got.Posts) != 0 {
		t.Errorf("an unfollowed user's posts: got %d, want none", len(got.Posts))
	}
	getPostPage(t, srv.URL, viewerToken, "users/"+blockerID+"/posts", http.StatusNotFound)
	getPostPage(t, srv.URL, viewerToken, "users/00000000-0000-0000-0000-000000000001/posts", http.StatusNotFound)
	getPostPage(t, srv.URL, viewerToken, "users/"+friendID+"/posts?limit=abc", http.StatusBadRequest)
}

// ── Counts and the viewer's reaction ─────────────────────────────────────────

func TestActivityPosts_ReactionAndCommentCounts(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncatePosts(t, pool)
	ctx := context.Background()

	authorID, authorToken := socialUser(t, pool)
	fanID, fanToken := socialUser(t, pool)
	otherID, _ := socialUser(t, pool)
	blockedID, _ := socialUser(t, pool)
	activeFollow(t, pool, fanID, authorID, "active")
	post := logAndPost(t, srv.URL, authorToken)

	for _, id := range []string{fanID, otherID, blockedID} {
		if _, err := pool.Exec(ctx, `INSERT INTO activity_post_reactions (post_id, user_id) VALUES ($1, $2)`, post.ID, id); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO activity_post_comments (post_id, user_id, body) VALUES ($1, $2, 'Strong')`, post.ID, id); err != nil {
			t.Fatal(err)
		}
	}
	blockUser(t, pool, fanID, blockedID)

	asFan := getPost(t, srv.URL, fanToken, post.ID, http.StatusOK)
	if asFan.ReactionCount != 2 || asFan.CommentCount != 2 || asFan.ViewerReaction == nil || *asFan.ViewerReaction != "fist_bump" {
		t.Errorf("as the fan: %d reactions, %d comments, viewer reaction %v; want 2, 2, fist_bump (the blocked user left out)",
			asFan.ReactionCount, asFan.CommentCount, asFan.ViewerReaction)
	}
	asAuthor := getPost(t, srv.URL, authorToken, post.ID, http.StatusOK)
	if asAuthor.ReactionCount != 3 || asAuthor.CommentCount != 3 || asAuthor.ViewerReaction != nil {
		t.Errorf("as the author: %d reactions, %d comments, viewer reaction %v; want 3, 3, none",
			asAuthor.ReactionCount, asAuthor.CommentCount, asAuthor.ViewerReaction)
	}
}

// ── The share default ────────────────────────────────────────────────────────

func TestPatchMe_ShareWorkoutsByDefault(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncatePosts(t, pool)
	_, token := socialUser(t, pool)

	shareDefault := func() bool {
		t.Helper()
		resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/user-profile", token, "")
		defer resp.Body.Close()
		var p struct {
			ShareWorkoutsByDefault bool `json:"share_workouts_by_default"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
			t.Fatal(err)
		}
		return p.ShareWorkoutsByDefault
	}
	if shareDefault() {
		t.Fatal("share_workouts_by_default starts true, want false")
	}
	resp := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me", token, `{"share_workouts_by_default":true}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /me: got %d, want 200", resp.StatusCode)
	}
	if !shareDefault() {
		t.Error("share_workouts_by_default after PATCH true: false")
	}
	resp = doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me", token, `{"bio":"Lifting"}`)
	resp.Body.Close()
	if !shareDefault() {
		t.Error("PATCH without share_workouts_by_default reset it")
	}
}

// ── Private posts (#2568) ────────────────────────────────────────────────────

func TestActivityPosts_PrivatePostIsTheAuthorsAlone(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncatePosts(t, pool)
	authorID, authorToken := socialUser(t, pool)
	followerID, followerToken := socialUser(t, pool)
	activeFollow(t, pool, followerID, authorID, "active")

	logID := postLog(t, srv.URL, authorToken, benchLog)
	post := createPost(t, srv.URL, authorToken, logID, `{"private":true}`, http.StatusCreated)
	if !post.Private {
		t.Fatalf("created post: %+v, want private", post)
	}

	// The author opens it by id; it is in no feed, theirs included.
	if got := getPost(t, srv.URL, authorToken, post.ID, http.StatusOK); got.ID != post.ID {
		t.Errorf("author GET: got %s, want %s", got.ID, post.ID)
	}
	if ids := postIDs(getPostPage(t, srv.URL, authorToken, "feed", http.StatusOK)); len(ids) != 0 {
		t.Errorf("author feed: %v, want none", ids)
	}
	if ids := postIDs(getPostPage(t, srv.URL, authorToken, "users/"+authorID+"/posts", http.StatusOK)); len(ids) != 0 {
		t.Errorf("author's own posts: %v, want none", ids)
	}

	// A follower sees none of it and cannot react or comment.
	getPost(t, srv.URL, followerToken, post.ID, http.StatusNotFound)
	if ids := postIDs(getPostPage(t, srv.URL, followerToken, "feed", http.StatusOK)); len(ids) != 0 {
		t.Errorf("follower feed: %v, want none", ids)
	}
	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/posts/"+post.ID+"/reaction", followerToken, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("follower fist bump on a private post: got %d, want 404", resp.StatusCode)
	}

	// Posting the same log privately again changes nothing.
	again := createPost(t, srv.URL, authorToken, logID, `{"private":true}`, http.StatusOK)
	if again.ID != post.ID || !again.Private {
		t.Errorf("private again: %+v, want the same private post", again)
	}
}

func TestActivityPosts_SharingAPrivatePostToFollowersPublishesIt(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncatePosts(t, pool)
	authorID, authorToken := socialUser(t, pool)
	followerID, followerToken := socialUser(t, pool)
	activeFollow(t, pool, followerID, authorID, "active")

	logID := postLog(t, srv.URL, authorToken, benchLog)
	private := createPost(t, srv.URL, authorToken, logID, `{"private":true}`, http.StatusCreated)

	public := createPost(t, srv.URL, authorToken, logID, `{"caption":"Heavy day"}`, http.StatusOK)
	if public.ID != private.ID || public.Private || public.Caption == nil || *public.Caption != "Heavy day" {
		t.Fatalf("shared to followers: %+v, want the same post, public, with the caption", public)
	}
	if got := getPost(t, srv.URL, followerToken, public.ID, http.StatusOK); got.ID != public.ID {
		t.Errorf("follower GET after publishing: got %s", got.ID)
	}
	if ids := postIDs(getPostPage(t, srv.URL, followerToken, "feed", http.StatusOK)); len(ids) != 1 || ids[0] != public.ID {
		t.Errorf("follower feed: %v, want the published post", ids)
	}

	// A public post stays public when the link is shared afterwards.
	still := createPost(t, srv.URL, authorToken, logID, `{"private":true}`, http.StatusOK)
	if still.Private {
		t.Errorf("private share of a public post: %+v, want it still public", still)
	}
}

func TestPublicPost_ServesAPrivatePostWhenPublicCardsAreOn(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncatePosts(t, pool)
	authorID, authorToken := socialUser(t, pool)
	post := createPost(t, srv.URL, authorToken, postLog(t, srv.URL, authorToken, benchLog), `{"private":true}`, http.StatusCreated)

	get := func(want int) {
		t.Helper()
		resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/posts/"+post.ID+"/public", "", "")
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("GET /posts/%s/public: got %d, want %d", post.ID, resp.StatusCode, want)
		}
	}
	get(http.StatusNotFound)
	if _, err := pool.Exec(context.Background(), `UPDATE user_profiles SET public_cards = true WHERE id = $1`, authorID); err != nil {
		t.Fatal(err)
	}
	get(http.StatusOK)
}
