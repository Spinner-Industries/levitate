package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

type commentResp struct {
	ID        string `json:"id"`
	PostID    string `json:"post_id"`
	Body      string `json:"body"`
	CanDelete bool   `json:"can_delete"`
	Author    struct {
		ID string `json:"id"`
	} `json:"author"`
}

func react(t *testing.T, url, token, postID string, wantStatus int) postResp {
	t.Helper()
	resp := doRequest(t, http.MethodPost, url+"/levitate/v1/posts/"+postID+"/reaction", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("POST /posts/%s/reaction: got %d, want %d", postID, resp.StatusCode, wantStatus)
	}
	var p postResp
	if wantStatus < 300 {
		if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func addComment(t *testing.T, url, token, postID, body string, wantStatus int) commentResp {
	t.Helper()
	resp := doRequest(t, http.MethodPost, url+"/levitate/v1/posts/"+postID+"/comments", token, fmt.Sprintf(`{"body":%q}`, body))
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		msg, _ := io.ReadAll(resp.Body)
		t.Fatalf("POST /posts/%s/comments: got %d (%s), want %d", postID, resp.StatusCode, msg, wantStatus)
	}
	var c commentResp
	if wantStatus < 300 {
		if err := json.NewDecoder(resp.Body).Decode(&c); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func listComments(t *testing.T, url, token, postID string, wantStatus int) []commentResp {
	t.Helper()
	resp := doRequest(t, http.MethodGet, url+"/levitate/v1/posts/"+postID+"/comments", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("GET /posts/%s/comments: got %d, want %d", postID, resp.StatusCode, wantStatus)
	}
	var cs []commentResp
	if wantStatus == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&cs); err != nil {
			t.Fatal(err)
		}
	}
	return cs
}

func deleteComment(t *testing.T, url, token, commentID string, wantStatus int) {
	t.Helper()
	resp := doRequest(t, http.MethodDelete, url+"/levitate/v1/comments/"+commentID, token, "")
	resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("DELETE /comments/%s: got %d, want %d", commentID, resp.StatusCode, wantStatus)
	}
}

func TestPostInteractions_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	id := "00000000-0000-0000-0000-000000000001"
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, "/posts/" + id + "/reaction", ""},
		{http.MethodDelete, "/posts/" + id + "/reaction", ""},
		{http.MethodGet, "/posts/" + id + "/comments", ""},
		{http.MethodPost, "/posts/" + id + "/comments", `{"body":"Nice"}`},
		{http.MethodDelete, "/comments/" + id, ""},
	} {
		resp := doRequest(t, tc.method, srv.URL+"/levitate/v1"+tc.path, "", tc.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: got %d, want 401", tc.method, tc.path, resp.StatusCode)
		}
	}
}

// ── Fist bumps ───────────────────────────────────────────────────────────────

func TestReaction_OnePerUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncatePosts(t, pool)
	authorID, authorToken := socialUser(t, pool)
	fanID, fanToken := socialUser(t, pool)
	_, strangerToken := socialUser(t, pool)
	activeFollow(t, pool, fanID, authorID, "active")
	post := logAndPost(t, srv.URL, authorToken)

	first := react(t, srv.URL, fanToken, post.ID, http.StatusCreated)
	if first.ReactionCount != 1 || first.ViewerReaction == nil || *first.ViewerReaction != "fist_bump" {
		t.Fatalf("after a fist bump: %d reactions, viewer reaction %v; want 1, fist_bump", first.ReactionCount, first.ViewerReaction)
	}
	if again := react(t, srv.URL, fanToken, post.ID, http.StatusOK); again.ReactionCount != 1 {
		t.Errorf("a second fist bump: %d reactions, want still 1", again.ReactionCount)
	}
	if own := react(t, srv.URL, authorToken, post.ID, http.StatusCreated); own.ReactionCount != 2 {
		t.Errorf("the author's fist bump: %d reactions, want 2", own.ReactionCount)
	}

	// A post the caller cannot see, one that does not exist, and a bad kind.
	react(t, srv.URL, strangerToken, post.ID, http.StatusNotFound)
	react(t, srv.URL, fanToken, "00000000-0000-0000-0000-000000000001", http.StatusNotFound)
	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/posts/"+post.ID+"/reaction", fanToken, `{"kind":"heart"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("kind heart: got %d, want 400", resp.StatusCode)
	}

	for range 2 { // removing none is still a 204
		resp := doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/posts/"+post.ID+"/reaction", fanToken, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("DELETE reaction: got %d, want 204", resp.StatusCode)
		}
	}
	if got := getPost(t, srv.URL, fanToken, post.ID, http.StatusOK); got.ReactionCount != 1 || got.ViewerReaction != nil {
		t.Errorf("after removing the fist bump: %d reactions, viewer reaction %v; want 1, none", got.ReactionCount, got.ViewerReaction)
	}
	resp = doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/posts/"+post.ID+"/reaction", strangerToken, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("DELETE reaction on a hidden post: got %d, want 404", resp.StatusCode)
	}
}

// ── Comments ─────────────────────────────────────────────────────────────────

func TestComments_AddListDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncatePosts(t, pool)
	authorID, authorToken := socialUser(t, pool)
	fanID, fanToken := socialUser(t, pool)
	otherFanID, otherFanToken := socialUser(t, pool)
	_, strangerToken := socialUser(t, pool)
	activeFollow(t, pool, fanID, authorID, "active")
	activeFollow(t, pool, otherFanID, authorID, "active")
	post := logAndPost(t, srv.URL, authorToken)

	fanComment := addComment(t, srv.URL, fanToken, post.ID, "  Strong session  ", http.StatusCreated)
	if fanComment.Body != "Strong session" || fanComment.Author.ID != fanID || !fanComment.CanDelete {
		t.Fatalf("new comment: %+v, want the trimmed body by the fan", fanComment)
	}
	otherComment := addComment(t, srv.URL, otherFanToken, post.ID, "Nice", http.StatusCreated)

	asOther := listComments(t, srv.URL, otherFanToken, post.ID, http.StatusOK)
	if len(asOther) != 2 || asOther[0].ID != fanComment.ID || asOther[0].CanDelete || !asOther[1].CanDelete {
		t.Fatalf("comments as the other fan: %+v, want both oldest first, only their own deletable", asOther)
	}
	if got := getPost(t, srv.URL, authorToken, post.ID, http.StatusOK); got.CommentCount != 2 {
		t.Errorf("comment_count: %d, want 2", got.CommentCount)
	}

	// Invalid bodies and hidden posts.
	addComment(t, srv.URL, fanToken, post.ID, "   ", http.StatusBadRequest)
	addComment(t, srv.URL, fanToken, post.ID, strings.Repeat("a", 501), http.StatusBadRequest)
	addComment(t, srv.URL, strangerToken, post.ID, "Hi", http.StatusNotFound)
	listComments(t, srv.URL, strangerToken, post.ID, http.StatusNotFound)
	listComments(t, srv.URL, fanToken, "00000000-0000-0000-0000-000000000001", http.StatusNotFound)

	// Another commenter cannot delete the fan's comment; the post owner can.
	deleteComment(t, srv.URL, otherFanToken, fanComment.ID, http.StatusNotFound)
	deleteComment(t, srv.URL, authorToken, fanComment.ID, http.StatusNoContent)
	deleteComment(t, srv.URL, otherFanToken, otherComment.ID, http.StatusNoContent)
	deleteComment(t, srv.URL, otherFanToken, otherComment.ID, http.StatusNotFound)
	deleteComment(t, srv.URL, otherFanToken, "not-a-uuid", http.StatusNotFound)
	if got := listComments(t, srv.URL, authorToken, post.ID, http.StatusOK); len(got) != 0 {
		t.Errorf("comments after both were deleted: %d, want none", len(got))
	}
}

func TestComments_FilterRejects(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncatePosts(t, pool)
	_, token := socialUser(t, pool)
	post := logAndPost(t, srv.URL, token)

	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/posts/"+post.ID+"/comments", token, `{"body":"That was OBJECTIONABLE"}`)
	defer resp.Body.Close()
	msg, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(msg), "prohibited content") {
		t.Fatalf("filtered comment: got %d %q, want 400 saying it contains prohibited content", resp.StatusCode, msg)
	}
	if got := listComments(t, srv.URL, token, post.ID, http.StatusOK); len(got) != 0 {
		t.Errorf("a rejected comment was saved: %+v", got)
	}
}

func TestComments_BlocksHideBothWays(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncatePosts(t, pool)
	authorID, authorToken := socialUser(t, pool)
	fanID, fanToken := socialUser(t, pool)
	trollID, trollToken := socialUser(t, pool)
	activeFollow(t, pool, fanID, authorID, "active")
	activeFollow(t, pool, trollID, authorID, "active")
	post := logAndPost(t, srv.URL, authorToken)

	fanComment := addComment(t, srv.URL, fanToken, post.ID, "Great", http.StatusCreated)
	trollComment := addComment(t, srv.URL, trollToken, post.ID, "Weak", http.StatusCreated)
	blockUser(t, pool, fanID, trollID)

	// The fan blocked the troll: neither sees the other's comment.
	if got := listComments(t, srv.URL, fanToken, post.ID, http.StatusOK); len(got) != 1 || got[0].ID != fanComment.ID {
		t.Errorf("fan's view: %+v, want only their own comment", got)
	}
	if got := listComments(t, srv.URL, trollToken, post.ID, http.StatusOK); len(got) != 1 || got[0].ID != trollComment.ID {
		t.Errorf("troll's view: %+v, want only their own comment", got)
	}
	if got := getPost(t, srv.URL, fanToken, post.ID, http.StatusOK); got.CommentCount != 1 {
		t.Errorf("fan's comment_count: %d, want 1", got.CommentCount)
	}
	if got := listComments(t, srv.URL, authorToken, post.ID, http.StatusOK); len(got) != 2 {
		t.Errorf("author's view: %d comments, want both", len(got))
	}

	// Blocking the author hides the post itself, so its comments too.
	blockUser(t, pool, authorID, fanID)
	listComments(t, srv.URL, fanToken, post.ID, http.StatusNotFound)
	addComment(t, srv.URL, fanToken, post.ID, "Still here", http.StatusNotFound)
	react(t, srv.URL, fanToken, post.ID, http.StatusNotFound)
}

// ── Comment reports ──────────────────────────────────────────────────────────

func TestUserReports_Comment(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_reports")
	truncatePosts(t, pool)
	authorID, authorToken := socialUser(t, pool)
	trollID, trollToken := socialUser(t, pool)
	activeFollow(t, pool, trollID, authorID, "active")
	adminToken := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret)
	post := logAndPost(t, srv.URL, authorToken)
	comment := addComment(t, srv.URL, trollToken, post.ID, "Mean words", http.StatusCreated)
	ownComment := addComment(t, srv.URL, authorToken, post.ID, "Thanks", http.StatusCreated)

	report := func(reportedID, commentID string, wantStatus int) string {
		t.Helper()
		resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/user-reports", authorToken,
			fmt.Sprintf(`{"reported_user_id":%q,"content_type":"comment","content_id":%q,"reason":"harassment"}`, reportedID, commentID))
		defer resp.Body.Close()
		if resp.StatusCode != wantStatus {
			t.Fatalf("report comment: got %d, want %d", resp.StatusCode, wantStatus)
		}
		var r struct{ ID string }
		if wantStatus == http.StatusCreated {
			json.NewDecoder(resp.Body).Decode(&r)
		}
		return r.ID
	}
	// The comment must be the reported user's.
	report(trollID, ownComment.ID, http.StatusBadRequest)
	reportID := report(trollID, comment.ID, http.StatusCreated)

	list := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/admin/user-reports", adminToken, "")
	defer list.Body.Close()
	var reports []struct {
		ID          string  `json:"id"`
		ContentType *string `json:"content_type"`
		ContentText *string `json:"content_text"`
	}
	if err := json.NewDecoder(list.Body).Decode(&reports); err != nil {
		t.Fatal(err)
	}
	if len(reports) != 1 || reports[0].ID != reportID || reports[0].ContentText == nil || *reports[0].ContentText != "Mean words" {
		t.Fatalf("admin list: %+v, want the report with the comment text", reports)
	}

	resp := doRequest(t, http.MethodPut, srv.URL+"/levitate/v1/admin/user-reports/"+reportID, adminToken, `{"action":"remove_content"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("resolve remove_content: got %d, want 200", resp.StatusCode)
	}
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM activity_post_comments WHERE id = $1`, comment.ID).Scan(&n); err != nil || n != 0 {
		t.Errorf("reported comment after remove_content: %d rows, %v; want deleted", n, err)
	}
}
