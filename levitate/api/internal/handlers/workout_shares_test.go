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
	"github.com/jackc/pgx/v5/pgxpool"
)

type shareResp struct {
	ID            string  `json:"id"`
	WorkoutID     string  `json:"workout_id"`
	WorkoutName   string  `json:"workout_name"`
	ExerciseCount int     `json:"exercise_count"`
	ToUserID      string  `json:"to_user_id"`
	Message       *string `json:"message"`
	Status        string  `json:"status"`
	CanSend       bool    `json:"can_send"`
	From          struct {
		ID     string  `json:"id"`
		Handle *string `json:"handle"`
	} `json:"from"`
}

func truncateShares(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	testutil.Truncate(t, pool, "workout_shares", "activity_post_comments", "activity_post_reactions", "activity_posts",
		"exercise_log_notes", "set_logs", "workout_logs",
		"user_follows", "user_avatars", "user_blocks", "user_entitlements", "user_profiles", "users")
}

func createNamedWorkout(t *testing.T, url, token, name string) string {
	t.Helper()
	resp := doRequest(t, http.MethodPost, url+"/levitate/v1/my-workouts", token, fmt.Sprintf(`{"name":%q}`, name))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /my-workouts: got %d", resp.StatusCode)
	}
	var w struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&w); err != nil || w.ID == "" {
		t.Fatalf("workout id: %v", err)
	}
	return w.ID
}

func shareWorkout(t *testing.T, url, token, workoutID, body string, wantStatus int) shareResp {
	t.Helper()
	resp := doRequest(t, http.MethodPost, url+"/levitate/v1/workouts/"+workoutID+"/share", token, body)
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("POST /workouts/%s/share %s: got %d, want %d", workoutID, body, resp.StatusCode, wantStatus)
	}
	var s shareResp
	if wantStatus < 300 {
		if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func shareInbox(t *testing.T, url, token string, wantStatus int) []shareResp {
	t.Helper()
	resp := doRequest(t, http.MethodGet, url+"/levitate/v1/shares/inbox", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("GET /shares/inbox: got %d, want %d", resp.StatusCode, wantStatus)
	}
	var shares []shareResp
	if wantStatus == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&shares); err != nil {
			t.Fatal(err)
		}
	}
	return shares
}

func shareAction(t *testing.T, url, token, shareID, action string, wantStatus int) map[string]any {
	t.Helper()
	resp := doRequest(t, http.MethodPost, url+"/levitate/v1/shares/"+shareID+"/"+action, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("POST /shares/%s/%s: got %d, want %d", shareID, action, resp.StatusCode, wantStatus)
	}
	var out map[string]any
	if wantStatus == http.StatusCreated {
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func toUser(id string) string { return `{"to_user_id":"` + id + `"}` }

func countWorkoutsNamed(t *testing.T, pool *pgxpool.Pool, userID, name string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM workouts WHERE created_by = $1 AND name = $2`, userID, name,
	).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// ── Auth and gating ──────────────────────────────────────────────────────────

func TestWorkoutShares_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	id := "00000000-0000-0000-0000-000000000001"
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/workouts/" + id + "/share"},
		{http.MethodGet, "/shares/inbox"},
		{http.MethodPost, "/shares/" + id + "/accept"},
		{http.MethodPost, "/shares/" + id + "/dismiss"},
	} {
		resp := doRequest(t, tc.method, srv.URL+"/levitate/v1"+tc.path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: got %d, want 401", tc.method, tc.path, resp.StatusCode)
		}
	}
}

// Sending a workout and the inbox are free (ADR 069).
func TestWorkoutShares_FreeUserCanSend(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateShares(t, pool)
	freeID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, freeID, testSecret)
	friendID, _ := socialUser(t, pool)
	mutualFollow(t, pool, freeID, friendID)

	workoutID := createNamedWorkout(t, srv.URL, token, "Push Day")
	shareWorkout(t, srv.URL, token, workoutID, toUser(friendID), http.StatusCreated)
	shareInbox(t, srv.URL, token, http.StatusOK)
}

// ── Share ────────────────────────────────────────────────────────────────────

func TestWorkoutShares_OnlyToAMutualFollow(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateShares(t, pool)
	senderID, senderToken := socialUser(t, pool)
	mutualID, _ := socialUser(t, pool)
	followingID, _ := socialUser(t, pool)
	followerID, _ := socialUser(t, pool)
	strangerID, _ := socialUser(t, pool)
	requestedID, _ := socialUser(t, pool)
	mutualFollow(t, pool, senderID, mutualID)
	activeFollow(t, pool, senderID, followingID, "active")
	activeFollow(t, pool, followerID, senderID, "active")
	activeFollow(t, pool, senderID, requestedID, "pending")
	activeFollow(t, pool, requestedID, senderID, "active")

	workoutID := createNamedWorkout(t, srv.URL, senderToken, "Push Day")

	share := shareWorkout(t, srv.URL, senderToken, workoutID,
		`{"to_user_id":"`+mutualID+`","message":"  Try this  "}`, http.StatusCreated)
	if share.WorkoutID != workoutID || share.ToUserID != mutualID || share.From.ID != senderID ||
		share.Status != "pending" || share.WorkoutName != "Push Day" || share.Message == nil || *share.Message != "Try this" {
		t.Errorf("share: %+v, want a pending share of Push Day from the sender with the trimmed message", share)
	}
	if !share.CanSend {
		t.Errorf("share of the sender's own workout: can_send false, want true")
	}

	// Sending it again while it is pending returns the same share.
	again := shareWorkout(t, srv.URL, senderToken, workoutID, toUser(mutualID), http.StatusOK)
	if again.ID != share.ID {
		t.Errorf("sending again: got share %s, want %s", again.ID, share.ID)
	}

	// A one-way follow either way, no follow, or a pending request is not
	// enough (ADR 064).
	shareWorkout(t, srv.URL, senderToken, workoutID, toUser(followingID), http.StatusForbidden)
	shareWorkout(t, srv.URL, senderToken, workoutID, toUser(followerID), http.StatusForbidden)
	shareWorkout(t, srv.URL, senderToken, workoutID, toUser(strangerID), http.StatusForbidden)
	shareWorkout(t, srv.URL, senderToken, workoutID, toUser(requestedID), http.StatusForbidden)

	// A blocked or unknown recipient is a 404.
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO user_blocks (blocker_user_id, blocked_user_id) VALUES ($1, $2)`, mutualID, senderID,
	); err != nil {
		t.Fatal(err)
	}
	other := createNamedWorkout(t, srv.URL, senderToken, "Pull Day")
	shareWorkout(t, srv.URL, senderToken, other, toUser(mutualID), http.StatusNotFound)
	shareWorkout(t, srv.URL, senderToken, other, toUser("00000000-0000-0000-0000-000000000001"), http.StatusNotFound)

	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM workout_shares`).Scan(&n); err != nil || n != 1 {
		t.Errorf("share rows: %d, %v; want 1", n, err)
	}
}

func TestWorkoutShares_ShareRejectsBadInput(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateShares(t, pool)
	senderID, senderToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)
	mutualFollow(t, pool, senderID, friendID)
	workoutID := createNamedWorkout(t, srv.URL, senderToken, "Push Day")

	shareWorkout(t, srv.URL, senderToken, workoutID, `{}`, http.StatusBadRequest)
	shareWorkout(t, srv.URL, senderToken, workoutID, `{"to_user_id":`, http.StatusBadRequest)
	shareWorkout(t, srv.URL, senderToken, workoutID, toUser(senderID), http.StatusBadRequest)
	shareWorkout(t, srv.URL, senderToken, workoutID,
		fmt.Sprintf(`{"to_user_id":%q,"message":%q}`, friendID, strings.Repeat("é", 501)), http.StatusBadRequest)

	// A workout the sender cannot see, or none, is a 404.
	friendWorkout := createNamedWorkout(t, srv.URL, friendToken, "Secret Day")
	shareWorkout(t, srv.URL, senderToken, friendWorkout, toUser(friendID), http.StatusNotFound)
	shareWorkout(t, srv.URL, senderToken, "00000000-0000-0000-0000-000000000001", toUser(friendID), http.StatusNotFound)
	shareWorkout(t, srv.URL, senderToken, "not-a-uuid", toUser(friendID), http.StatusNotFound)

	shareWorkout(t, srv.URL, senderToken, workoutID,
		fmt.Sprintf(`{"to_user_id":%q,"message":%q}`, friendID, strings.Repeat("é", 500)), http.StatusCreated)
}

// ── Inbox, accept, dismiss ───────────────────────────────────────────────────

func TestWorkoutShares_AcceptCopiesOnce(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateShares(t, pool)
	senderID, senderToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)
	mutualFollow(t, pool, friendID, senderID)
	workoutID := createNamedWorkout(t, srv.URL, senderToken, "Push Day")

	share := shareWorkout(t, srv.URL, senderToken, workoutID, toUser(friendID), http.StatusCreated)
	inbox := shareInbox(t, srv.URL, friendToken, http.StatusOK)
	if len(inbox) != 1 || inbox[0].ID != share.ID || inbox[0].From.ID != senderID {
		t.Fatalf("recipient inbox: %+v, want the one share from the sender", inbox)
	}
	if got := shareInbox(t, srv.URL, senderToken, http.StatusOK); len(got) != 0 {
		t.Errorf("sender inbox: %+v, want empty", got)
	}

	// Only the recipient accepts.
	shareAction(t, srv.URL, senderToken, share.ID, "accept", http.StatusNotFound)

	copied := shareAction(t, srv.URL, friendToken, share.ID, "accept", http.StatusCreated)
	if copied["name"] != "Push Day" || copied["created_by"] != friendID || copied["id"] == workoutID {
		t.Errorf("accepted workout: %v, want the recipient's own Push Day", copied)
	}
	var status string
	var acceptedID *string
	if err := pool.QueryRow(context.Background(),
		`SELECT status, accepted_workout_id::text FROM workout_shares WHERE id = $1`, share.ID,
	).Scan(&status, &acceptedID); err != nil || status != "accepted" || acceptedID == nil || *acceptedID != copied["id"] {
		t.Errorf("share after accept: %s %v %v, want accepted with the copy", status, acceptedID, err)
	}

	// Accepting again copies nothing.
	shareAction(t, srv.URL, friendToken, share.ID, "accept", http.StatusNotFound)
	if n := countWorkoutsNamed(t, pool, friendID, "Push Day"); n != 1 {
		t.Errorf("recipient's Push Day workouts: %d, want 1", n)
	}
	if got := shareInbox(t, srv.URL, friendToken, http.StatusOK); len(got) != 0 {
		t.Errorf("inbox after accept: %+v, want empty", got)
	}
	shareAction(t, srv.URL, friendToken, share.ID, "dismiss", http.StatusNotFound)

	// Once accepted, the same workout may be sent again.
	shareWorkout(t, srv.URL, senderToken, workoutID, toUser(friendID), http.StatusCreated)
}

func TestWorkoutShares_AcceptKeepsTheNameWhenFree(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateShares(t, pool)
	senderID, senderToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)
	mutualFollow(t, pool, senderID, friendID)
	workoutID := createNamedWorkout(t, srv.URL, senderToken, "Push Day")
	createNamedWorkout(t, srv.URL, friendToken, "Push Day")

	first := shareWorkout(t, srv.URL, senderToken, workoutID, toUser(friendID), http.StatusCreated)
	copied := shareAction(t, srv.URL, friendToken, first.ID, "accept", http.StatusCreated)
	if copied["name"] != "Copy of Push Day" {
		t.Errorf("copy of a name the recipient uses: %v, want Copy of Push Day", copied["name"])
	}

	// With both names taken the accept is refused and the share stays pending.
	second := shareWorkout(t, srv.URL, senderToken, workoutID, toUser(friendID), http.StatusCreated)
	shareAction(t, srv.URL, friendToken, second.ID, "accept", http.StatusConflict)
	if inbox := shareInbox(t, srv.URL, friendToken, http.StatusOK); len(inbox) != 1 || inbox[0].ID != second.ID {
		t.Errorf("inbox after a refused accept: %+v, want the share still pending", inbox)
	}
}

func TestWorkoutShares_Dismiss(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateShares(t, pool)
	senderID, senderToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)
	mutualFollow(t, pool, senderID, friendID)
	workoutID := createNamedWorkout(t, srv.URL, senderToken, "Push Day")
	share := shareWorkout(t, srv.URL, senderToken, workoutID, toUser(friendID), http.StatusCreated)

	shareAction(t, srv.URL, senderToken, share.ID, "dismiss", http.StatusNotFound)
	shareAction(t, srv.URL, friendToken, "not-a-uuid", "dismiss", http.StatusNotFound)
	shareAction(t, srv.URL, friendToken, share.ID, "dismiss", http.StatusNoContent)
	if got := shareInbox(t, srv.URL, friendToken, http.StatusOK); len(got) != 0 {
		t.Errorf("inbox after dismiss: %+v, want empty", got)
	}
	shareAction(t, srv.URL, friendToken, share.ID, "dismiss", http.StatusNotFound)
	shareAction(t, srv.URL, friendToken, share.ID, "accept", http.StatusNotFound)
	if n := countWorkoutsNamed(t, pool, friendID, "Push Day"); n != 0 {
		t.Errorf("recipient's Push Day workouts after dismiss: %d, want 0", n)
	}
}

func TestWorkoutShares_InboxHidesBlockedSendersAndDeletedWorkouts(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateShares(t, pool)
	senderID, senderToken := socialUser(t, pool)
	otherID, otherToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)
	mutualFollow(t, pool, senderID, friendID)
	mutualFollow(t, pool, otherID, friendID)

	blocked := shareWorkout(t, srv.URL, senderToken, createNamedWorkout(t, srv.URL, senderToken, "Push Day"), toUser(friendID), http.StatusCreated)
	deletedWorkout := createNamedWorkout(t, srv.URL, otherToken, "Leg Day")
	shareWorkout(t, srv.URL, otherToken, deletedWorkout, toUser(friendID), http.StatusCreated)
	kept := shareWorkout(t, srv.URL, otherToken, createNamedWorkout(t, srv.URL, otherToken, "Arm Day"), toUser(friendID), http.StatusCreated)

	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO user_blocks (blocker_user_id, blocked_user_id) VALUES ($1, $2)`, friendID, senderID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE workouts SET deleted_at = now() WHERE id = $1`, deletedWorkout); err != nil {
		t.Fatal(err)
	}

	inbox := shareInbox(t, srv.URL, friendToken, http.StatusOK)
	if len(inbox) != 1 || inbox[0].ID != kept.ID {
		t.Errorf("inbox: %+v, want only the Arm Day share", inbox)
	}
	shareAction(t, srv.URL, friendToken, blocked.ID, "accept", http.StatusNotFound)
}

// ── Public post summary ──────────────────────────────────────────────────────

func TestPublicPost_RespectsPublicCards(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateShares(t, pool)
	authorID, token := socialUser(t, pool)
	setHandle(t, pool, authorID, "lifter", "Lifter One")
	post := logAndPost(t, srv.URL, token)

	get := func(id string, want int) map[string]any {
		t.Helper()
		resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/posts/"+id+"/public", "", "")
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("GET /posts/%s/public: got %d, want %d", id, resp.StatusCode, want)
		}
		var out map[string]any
		if want == http.StatusOK {
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				t.Fatal(err)
			}
		}
		return out
	}

	// Off by default.
	get(post.ID, http.StatusNotFound)

	resp := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me", token, `{"public_cards":true}`)
	var me struct {
		PublicCards bool `json:"public_cards"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&me); err != nil || resp.StatusCode != http.StatusOK || !me.PublicCards {
		t.Fatalf("PATCH /me public_cards: %d %+v %v, want 200 with it on", resp.StatusCode, me, err)
	}
	resp.Body.Close()

	// No token needed once it is on.
	got := get(post.ID, http.StatusOK)
	if got["id"] != post.ID || got["display_name"] != "Lifter One" || got["handle"] != "lifter" ||
		got["workout_name"] != post.Summary.WorkoutName || got["duration_seconds"] != float64(post.Summary.DurationSeconds) ||
		got["volume_lb"] != post.Summary.VolumeLb || got["volume_kg"] != post.Summary.VolumeKg || got["date"] == nil {
		t.Errorf("public summary: %v, want the post's summary (%+v)", got, post.Summary)
	}
	for _, private := range []string{"caption", "author", "summary", "reaction_count", "workout_log_id"} {
		if _, ok := got[private]; ok {
			t.Errorf("public summary carries %q", private)
		}
	}

	// A suspended author's, a missing, or a malformed post is a 404.
	if _, err := pool.Exec(context.Background(), `UPDATE user_profiles SET suspended_at = now() WHERE id = $1`, authorID); err != nil {
		t.Fatal(err)
	}
	get(post.ID, http.StatusNotFound)
	get("00000000-0000-0000-0000-000000000001", http.StatusNotFound)
	get("not-a-uuid", http.StatusNotFound)
}

func TestWorkoutShares_AcceptCopiesSectionSessionMode(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateShares(t, pool)
	senderID, senderToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)
	mutualFollow(t, pool, friendID, senderID)
	workoutID := createNamedWorkout(t, srv.URL, senderToken, "Guided Day")
	if _, err := pool.Exec(context.Background(),
		`UPDATE workout_sections SET session_mode='appLeads' WHERE workout_id=$1 AND lower(name)='main'`, workoutID); err != nil {
		t.Fatal(err)
	}

	share := shareWorkout(t, srv.URL, senderToken, workoutID, toUser(friendID), http.StatusCreated)
	copied := shareAction(t, srv.URL, friendToken, share.ID, "accept", http.StatusCreated)
	var mode *string
	if err := pool.QueryRow(context.Background(),
		`SELECT session_mode FROM workout_sections WHERE workout_id=$1 AND lower(name)='main'`, copied["id"],
	).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode == nil || *mode != "appLeads" {
		t.Errorf("shared copy's Main session_mode = %v, want appLeads", mode)
	}
	found := false
	for _, raw := range copied["sections"].([]any) {
		section := raw.(map[string]any)
		if section["name"] == "Main" {
			found = true
			if section["session_mode"] != "appLeads" {
				t.Errorf("accept response Main session_mode = %v, want appLeads", section["session_mode"])
			}
		}
	}
	if !found {
		t.Error("accept response has no Main section")
	}
}

// ── A received workout cannot be passed on (ADR 064) ─────────────────────────

func TestWorkoutShares_SharedCopyCannotBeSentOnOrPublished(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateShares(t, pool)
	senderID, senderToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)
	thirdID, _ := socialUser(t, pool)
	mutualFollow(t, pool, senderID, friendID)
	mutualFollow(t, pool, friendID, thirdID)
	adminToken := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret)
	workoutID := createNamedWorkout(t, srv.URL, senderToken, "Push Day")

	share := shareWorkout(t, srv.URL, senderToken, workoutID, toUser(friendID), http.StatusCreated)
	inbox := shareInbox(t, srv.URL, friendToken, http.StatusOK)
	if len(inbox) != 1 || inbox[0].CanSend {
		t.Fatalf("recipient inbox: %+v, want one share with can_send false", inbox)
	}
	copied := shareAction(t, srv.URL, friendToken, share.ID, "accept", http.StatusCreated)
	if copied["origin"] != "shared" {
		t.Fatalf("accepted copy origin: %v, want shared", copied["origin"])
	}
	copyID, _ := copied["id"].(string)

	// The copy keeps who sent it: its share row names the sender.
	var from string
	if err := pool.QueryRow(context.Background(),
		`SELECT from_user_id::text FROM workout_shares WHERE accepted_workout_id = $1`, copyID,
	).Scan(&from); err != nil || from != senderID {
		t.Errorf("copy's sender: %q, %v; want %s", from, err, senderID)
	}

	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/workouts/"+copyID+"/share", friendToken, toUser(thirdID))
	msg, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(msg), "cannot be sent on") {
		t.Errorf("re-sending the copy: got %d %q, want 403 with a plain message", resp.StatusCode, msg)
	}

	resp = doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/admin/workouts/"+copyID, adminToken, `{"workout_type":"professional"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("publishing the copy: got %d, want 403", resp.StatusCode)
	}

	// Editing it is unchanged, and a new version stays shared.
	resp = doRequest(t, http.MethodPut, srv.URL+"/levitate/v1/my-workouts/"+copyID, friendToken, `{"name":"Push Day B"}`)
	var edited map[string]any
	json.NewDecoder(resp.Body).Decode(&edited)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || edited["origin"] != "shared" {
		t.Errorf("editing the copy: got %d origin %v, want 200 and shared", resp.StatusCode, edited["origin"])
	}
	if editedID, _ := edited["id"].(string); editedID != "" {
		shareWorkout(t, srv.URL, friendToken, editedID, toUser(thirdID), http.StatusForbidden)
	}

	// The sender's own workout can still be sent, and published by an admin.
	resp = doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/admin/workouts/"+workoutID, adminToken, `{"workout_type":"professional"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("publishing the original: got %d, want 200", resp.StatusCode)
	}
}

func TestWorkoutShares_ShareUnknownWorkout(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateShares(t, pool)
	senderID, senderToken := socialUser(t, pool)
	friendID, _ := socialUser(t, pool)
	mutualFollow(t, pool, senderID, friendID)

	shareWorkout(t, srv.URL, senderToken, "00000000-0000-0000-0000-000000000001", toUser(friendID), http.StatusNotFound)
}
