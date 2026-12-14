package handlers_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/handlers"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

type togetherResp struct {
	ID          string  `json:"id"`
	HostUserID  string  `json:"host_user_id"`
	Code        string  `json:"code"`
	WorkoutID   string  `json:"workout_id"`
	WorkoutName string  `json:"workout_name"`
	Status      string  `json:"status"`
	StepIndex   int     `json:"step_index"`
	Phase       string  `json:"phase"`
	Version     int     `json:"version"`
	ServerNow   string  `json:"server_now"`
	MyWorkoutID *string `json:"my_workout_id"`
	PhaseEndsAt *string `json:"phase_ends_at"`
	PausedAt    *string `json:"paused_at"`
	Steps       []struct {
		Label       string `json:"label"`
		RestSeconds int    `json:"rest_seconds"`
		WorkSeconds *int   `json:"work_seconds"`
	} `json:"steps"`
	Participants []struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
		Status     string `json:"status"`
		IsHost     bool   `json:"is_host"`
		LoggedStep bool   `json:"logged_step"`
	} `json:"participants"`
	RecentSets []struct {
		ExerciseName *string  `json:"exercise_name"`
		ID           string   `json:"id"`
		UserID       string   `json:"user_id"`
		Skipped      bool     `json:"skipped"`
		BumpedBy     []string `json:"bumped_by"`
	} `json:"recent_sets"`
}

type togetherJoinResp struct {
	WorkoutID string       `json:"workout_id"`
	Session   togetherResp `json:"session"`
}

const togetherSteps = `[{"label":"Bench Press · Set 1","rest_seconds":90},{"label":"Plank","rest_seconds":30,"work_seconds":45}]`

func truncateTogether(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	testutil.Truncate(t, pool, "together_set_bumps", "together_set_events", "together_participants", "together_sessions", "notification_outbox", "device_tokens",
		"workout_shares", "activity_post_comments", "activity_post_reactions", "activity_posts",
		"exercise_log_notes", "set_logs", "workout_logs", "workouts",
		"user_follows", "user_avatars", "user_blocks", "user_entitlements", "user_profiles", "users")
}

func togetherBody(workoutID string, invites ...string) string {
	ids, _ := json.Marshal(invites)
	if invites == nil {
		ids = []byte("[]")
	}
	return fmt.Sprintf(`{"workout_id":%q,"steps":%s,"invite_user_ids":%s}`, workoutID, togetherSteps, ids)
}

func createTogether(t *testing.T, url, token, body string, wantStatus int) togetherResp {
	t.Helper()
	resp := doRequest(t, http.MethodPost, url+"/levitate/v1/together", token, body)
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("POST /together %s: got %d, want %d", body, resp.StatusCode, wantStatus)
	}
	var s togetherResp
	if wantStatus == http.StatusCreated {
		if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func joinTogether(t *testing.T, url, token, path, body string, wantStatus int) togetherJoinResp {
	t.Helper()
	resp := doRequest(t, http.MethodPost, url+"/levitate/v1"+path, token, body)
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("POST %s %s: got %d, want %d", path, body, resp.StatusCode, wantStatus)
	}
	var j togetherJoinResp
	if wantStatus == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&j); err != nil {
			t.Fatal(err)
		}
	}
	return j
}

func joinByCode(t *testing.T, url, token, code string, wantStatus int) togetherJoinResp {
	t.Helper()
	return joinTogether(t, url, token, "/together/join", `{"code":"`+code+`"}`, wantStatus)
}

func getTogether(t *testing.T, url, token, id string, wantStatus int) togetherResp {
	t.Helper()
	resp := doRequest(t, http.MethodGet, url+"/levitate/v1/together/"+id, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("GET /together/%s: got %d, want %d", id, resp.StatusCode, wantStatus)
	}
	var s togetherResp
	if wantStatus == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func togetherAction(t *testing.T, url, token, id, action, body string, wantStatus int) {
	t.Helper()
	resp := doRequest(t, http.MethodPost, url+"/levitate/v1/together/"+id+"/"+action, token, body)
	resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("POST /together/%s/%s: got %d, want %d", id, action, resp.StatusCode, wantStatus)
	}
}

func togetherInvites(t *testing.T, url, token string) []map[string]any {
	t.Helper()
	resp := doRequest(t, http.MethodGet, url+"/levitate/v1/together/invites", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /together/invites: got %d, want 200", resp.StatusCode)
	}
	var out []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

// libraryIDs is the ids GET /my-workouts lists for token.
func libraryIDs(t *testing.T, url, token string) map[string]bool {
	t.Helper()
	resp := doRequest(t, http.MethodGet, url+"/levitate/v1/my-workouts", token, "")
	defer resp.Body.Close()
	var ws []struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&ws); err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, w := range ws {
		ids[w.ID] = true
	}
	return ids
}

func workoutOrigin(t *testing.T, pool *pgxpool.Pool, id string) string {
	t.Helper()
	var origin string
	if err := pool.QueryRow(context.Background(), `SELECT origin FROM workouts WHERE id = $1`, id).Scan(&origin); err != nil {
		t.Fatal(err)
	}
	return origin
}

func countOwnedWorkouts(t *testing.T, pool *pgxpool.Pool, userID string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM workouts WHERE created_by = $1`, userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// ── Auth and gating ──────────────────────────────────────────────────────────

func TestTogether_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	id := "00000000-0000-0000-0000-000000000001"
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/together"},
		{http.MethodPost, "/together/join"},
		{http.MethodGet, "/together/invites"},
		{http.MethodGet, "/together/" + id},
		{http.MethodPost, "/together/" + id + "/join"},
		{http.MethodPost, "/together/" + id + "/leave"},
		{http.MethodPost, "/together/" + id + "/finish"},
		{http.MethodGet, "/together/" + id + "/events"},
		{http.MethodPost, "/together/" + id + "/start"},
		{http.MethodPost, "/together/" + id + "/advance"},
		{http.MethodPost, "/together/" + id + "/skip-step"},
		{http.MethodPost, "/together/" + id + "/pause"},
		{http.MethodPost, "/together/" + id + "/resume"},
		{http.MethodPost, "/together/" + id + "/rest-adjust"},
		{http.MethodPost, "/together/" + id + "/sets"},
		{http.MethodPost, "/together/" + id + "/sets/" + id + "/bump"},
		{http.MethodGet, "/together/" + id + "/summary"},
		{http.MethodPost, "/together/" + id + "/invites"},
	} {
		resp := doRequest(t, tc.method, srv.URL+"/levitate/v1"+tc.path, "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: got %d, want 401", tc.method, tc.path, resp.StatusCode)
		}
	}
}

// Hosting, joining and taking part are free (ADR 069).
func TestTogether_FreeUserCanHostAndJoin(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	freeID := levelUser(t, pool, "", "")
	freeToken := testutil.SignedToken(t, freeID, testSecret)
	hostToken := testutil.SignedToken(t, levelUser(t, pool, "", ""), testSecret)
	session := createTogether(t, srv.URL, hostToken, togetherBody(createNamedWorkout(t, srv.URL, hostToken, "Push Day")), http.StatusCreated)
	joined := joinByCode(t, srv.URL, freeToken, session.Code, http.StatusOK)
	if joined.WorkoutID == "" || len(joined.Session.Participants) != 2 {
		t.Fatalf("free join: %+v, want a workout and two participants", joined)
	}
	getTogether(t, srv.URL, freeToken, session.ID, http.StatusOK)
	if got := togetherInvites(t, srv.URL, freeToken); len(got) != 0 {
		t.Errorf("free invites: %v, want none", got)
	}
	togetherAction(t, srv.URL, freeToken, session.ID, "finish", "", http.StatusNoContent)
}

func TestTogether_CoachCanHost(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	coachToken := testutil.SignedToken(t, levelUser(t, pool, "coaching", "4"), testSecret)
	createTogether(t, srv.URL, coachToken, togetherBody(createNamedWorkout(t, srv.URL, coachToken, "Push Day")), http.StatusCreated)
}

// ── Create ───────────────────────────────────────────────────────────────────

func TestTogether_CreateAndGet(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	hostID, hostToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)
	mutualFollow(t, pool, hostID, friendID)
	workoutID := createNamedWorkout(t, srv.URL, hostToken, "Push Day")

	session := createTogether(t, srv.URL, hostToken, togetherBody(workoutID, friendID), http.StatusCreated)
	if len(session.Code) != 6 || strings.ToUpper(session.Code) != session.Code || strings.ContainsAny(session.Code, "01IO") {
		t.Errorf("code %q: want six upper-case characters without 0, 1, I or O", session.Code)
	}
	if session.Status != "lobby" || session.Phase != "work" || session.StepIndex != 0 || session.HostUserID != hostID {
		t.Errorf("new session: %+v, want lobby at step 0 hosted by the caller", session)
	}
	if session.WorkoutID != workoutID || session.WorkoutName != "Push Day" || session.MyWorkoutID == nil || *session.MyWorkoutID != workoutID {
		t.Errorf("session workout: %+v, want the host's Push Day", session)
	}
	if session.ServerNow == "" {
		t.Error("session has no server_now")
	}
	if len(session.Steps) != 2 || session.Steps[0].RestSeconds != 90 || session.Steps[1].WorkSeconds == nil || *session.Steps[1].WorkSeconds != 45 {
		t.Errorf("steps: %+v, want the two steps sent", session.Steps)
	}
	statuses := map[string]string{}
	for _, p := range session.Participants {
		statuses[p.User.ID] = p.Status
		if p.IsHost != (p.User.ID == hostID) {
			t.Errorf("participant %s is_host %v", p.User.ID, p.IsHost)
		}
	}
	if statuses[hostID] != "joined" || statuses[friendID] != "invited" || len(statuses) != 2 {
		t.Errorf("participants: %v, want the host joined and the friend invited", statuses)
	}

	// The invitee can read the lobby; a stranger cannot.
	if got := getTogether(t, srv.URL, friendToken, session.ID, http.StatusOK); got.MyWorkoutID != nil {
		t.Errorf("invitee my_workout_id: %v, want none before joining", *got.MyWorkoutID)
	}
	_, strangerToken := socialUser(t, pool)
	getTogether(t, srv.URL, strangerToken, session.ID, http.StatusNotFound)
	getTogether(t, srv.URL, strangerToken, "not-a-uuid", http.StatusNotFound)
}

func TestTogether_CreateValidation(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	hostID, hostToken := socialUser(t, pool)
	workoutID := createNamedWorkout(t, srv.URL, hostToken, "Push Day")

	for _, body := range []string{
		`not json`,
		`{"steps":` + togetherSteps + `}`,
		fmt.Sprintf(`{"workout_id":%q,"steps":[]}`, workoutID),
		fmt.Sprintf(`{"workout_id":%q,"steps":[{"label":" ","rest_seconds":60}]}`, workoutID),
		fmt.Sprintf(`{"workout_id":%q,"steps":[{"label":"Row","rest_seconds":-1}]}`, workoutID),
		fmt.Sprintf(`{"workout_id":%q,"steps":[{"label":"Row","rest_seconds":60,"work_seconds":0}]}`, workoutID),
		togetherBody(workoutID, hostID),
		togetherBody(workoutID, "not-a-uuid"),
	} {
		createTogether(t, srv.URL, hostToken, body, http.StatusBadRequest)
	}
	createTogether(t, srv.URL, hostToken, togetherBody("00000000-0000-0000-0000-000000000001"), http.StatusNotFound)
	// Someone else's workout is not the caller's to host.
	_, otherToken := socialUser(t, pool)
	createTogether(t, srv.URL, otherToken, togetherBody(workoutID), http.StatusNotFound)
}

// ── Invites ──────────────────────────────────────────────────────────────────

func TestTogether_InviteOnlyFriends(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	hostID, hostToken := socialUser(t, pool)
	followerID, _ := socialUser(t, pool)
	blockedID, _ := socialUser(t, pool)
	activeFollow(t, pool, followerID, hostID, "active")
	mutualFollow(t, pool, hostID, blockedID)
	blockUser(t, pool, blockedID, hostID)
	workoutID := createNamedWorkout(t, srv.URL, hostToken, "Push Day")

	createTogether(t, srv.URL, hostToken, togetherBody(workoutID, followerID), http.StatusForbidden)
	createTogether(t, srv.URL, hostToken, togetherBody(workoutID, blockedID), http.StatusForbidden)
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM together_sessions`).Scan(&n); err != nil || n != 0 {
		t.Errorf("sessions after refused invites: %d, %v; want 0", n, err)
	}
}

func TestTogether_InviteWritesOutboxRow(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	hostID, hostToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)
	mutedID, mutedToken := socialUser(t, pool)
	mutualFollow(t, pool, hostID, friendID)
	mutualFollow(t, pool, hostID, mutedID)
	putDevice(t, srv.URL, friendToken, pushTokenA, "", http.StatusOK)
	putDevice(t, srv.URL, mutedToken, pushTokenB, "", http.StatusOK)
	resp := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me/notification-prefs", mutedToken, `{"together":false}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("turning together pushes off: got %d", resp.StatusCode)
	}

	session := createTogether(t, srv.URL, hostToken, togetherBody(createNamedWorkout(t, srv.URL, hostToken, "Push Day"), friendID, mutedID), http.StatusCreated)
	rows := outbox(t, pool, friendID)
	if len(rows) != 1 || rows[0].Kind != "together_invite" || rows[0].ActorID != hostID ||
		rows[0].Data["session_id"] != session.ID || rows[0].Data["code"] != session.Code {
		t.Errorf("friend's outbox: %+v, want one together_invite from the host for the session", rows)
	}
	if rows := outbox(t, pool, mutedID); len(rows) != 0 {
		t.Errorf("muted friend's outbox: %+v, want none", rows)
	}

	invites := togetherInvites(t, srv.URL, friendToken)
	if len(invites) != 1 || invites[0]["session_id"] != session.ID || invites[0]["workout_name"] != "Push Day" {
		t.Fatalf("friend's invites: %v, want the session", invites)
	}
	if host, _ := invites[0]["host"].(map[string]any); host["id"] != hostID {
		t.Errorf("invite host: %v, want %s", invites[0]["host"], hostID)
	}
}

// ── Joining ──────────────────────────────────────────────────────────────────

func TestTogether_JoinByCode(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	_, hostToken := socialUser(t, pool)
	joinerID, joinerToken := socialUser(t, pool)
	session := createTogether(t, srv.URL, hostToken, togetherBody(createNamedWorkout(t, srv.URL, hostToken, "Push Day")), http.StatusCreated)

	joinByCode(t, srv.URL, joinerToken, "", http.StatusBadRequest)
	joinByCode(t, srv.URL, joinerToken, "ZZZZZZ", http.StatusNotFound)

	joined := joinByCode(t, srv.URL, joinerToken, strings.ToLower(session.Code), http.StatusOK)
	if joined.Session.ID != session.ID || joined.Session.Version <= session.Version {
		t.Errorf("join: session %s version %d, want %s past %d", joined.Session.ID, joined.Session.Version, session.ID, session.Version)
	}
	if joined.Session.MyWorkoutID == nil || *joined.Session.MyWorkoutID != joined.WorkoutID {
		t.Errorf("my_workout_id %v, want %s", joined.Session.MyWorkoutID, joined.WorkoutID)
	}
	if origin := workoutOrigin(t, pool, joined.WorkoutID); origin != "together" {
		t.Errorf("session copy origin %q, want together", origin)
	}
	if !libraryIDs(t, srv.URL, joinerToken)[joined.WorkoutID] {
		t.Error("the session copy is not in the joiner's library during the session")
	}
	var name string
	pool.QueryRow(context.Background(), `SELECT name FROM workouts WHERE id = $1`, joined.WorkoutID).Scan(&name)
	if name != "Push Day" {
		t.Errorf("session copy name %q, want Push Day", name)
	}

	// Joining again gives the same workout and makes no second copy.
	again := joinByCode(t, srv.URL, joinerToken, session.Code, http.StatusOK)
	if again.WorkoutID != joined.WorkoutID || countOwnedWorkouts(t, pool, joinerID) != 1 {
		t.Errorf("joining again: workout %s, %d owned; want %s and 1", again.WorkoutID, countOwnedWorkouts(t, pool, joinerID), joined.WorkoutID)
	}
}

func TestTogether_JoinByInvite(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	hostID, hostToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)
	_, strangerToken := socialUser(t, pool)
	mutualFollow(t, pool, hostID, friendID)
	session := createTogether(t, srv.URL, hostToken, togetherBody(createNamedWorkout(t, srv.URL, hostToken, "Push Day"), friendID), http.StatusCreated)

	joinTogether(t, srv.URL, strangerToken, "/together/"+session.ID+"/join", "", http.StatusNotFound)
	joinTogether(t, srv.URL, friendToken, "/together/not-a-uuid/join", "", http.StatusNotFound)
	joined := joinTogether(t, srv.URL, friendToken, "/together/"+session.ID+"/join", "", http.StatusOK)
	if joined.WorkoutID == "" || workoutOrigin(t, pool, joined.WorkoutID) != "together" {
		t.Errorf("invite join workout %q, want a session copy", joined.WorkoutID)
	}
	for _, p := range joined.Session.Participants {
		if p.User.ID == friendID && p.Status != "joined" {
			t.Errorf("friend status %q, want joined", p.Status)
		}
	}
	if invites := togetherInvites(t, srv.URL, friendToken); len(invites) != 0 {
		t.Errorf("invites after joining: %v, want none", invites)
	}
}

func TestTogether_DeclineInvite(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	hostID, hostToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)
	mutualFollow(t, pool, hostID, friendID)
	session := createTogether(t, srv.URL, hostToken, togetherBody(createNamedWorkout(t, srv.URL, hostToken, "Push Day"), friendID), http.StatusCreated)

	togetherAction(t, srv.URL, friendToken, session.ID, "leave", "", http.StatusNoContent)
	if invites := togetherInvites(t, srv.URL, friendToken); len(invites) != 0 {
		t.Errorf("invites after declining: %v, want none", invites)
	}
	if got := getTogether(t, srv.URL, hostToken, session.ID, http.StatusOK); got.Status != "lobby" {
		t.Errorf("session after a decline: %s, want lobby", got.Status)
	}
}

// A joiner who already holds a copy of the host's workout runs that copy.
func TestTogether_JoinReusesACopyOfTheSameRoot(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	hostID, hostToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)
	mutualFollow(t, pool, hostID, friendID)
	workoutID := createNamedWorkout(t, srv.URL, hostToken, "Push Day")
	share := shareWorkout(t, srv.URL, hostToken, workoutID, toUser(friendID), http.StatusCreated)
	copied := shareAction(t, srv.URL, friendToken, share.ID, "accept", http.StatusCreated)
	copyID, _ := copied["id"].(string)

	session := createTogether(t, srv.URL, hostToken, togetherBody(workoutID, friendID), http.StatusCreated)
	joined := joinTogether(t, srv.URL, friendToken, "/together/"+session.ID+"/join", "", http.StatusOK)
	if joined.WorkoutID != copyID {
		t.Errorf("joined with %s, want the copy already held, %s", joined.WorkoutID, copyID)
	}
	if n := countOwnedWorkouts(t, pool, friendID); n != 1 {
		t.Errorf("friend owns %d workouts, want 1", n)
	}
	// Leaving does not hide a workout the joiner already had.
	togetherAction(t, srv.URL, friendToken, session.ID, "leave", "", http.StatusNoContent)
	if !libraryIDs(t, srv.URL, friendToken)[copyID] {
		t.Error("leaving hid the joiner's own copy")
	}
}

func TestTogether_SixPersonCap(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	_, hostToken := socialUser(t, pool)
	session := createTogether(t, srv.URL, hostToken, togetherBody(createNamedWorkout(t, srv.URL, hostToken, "Push Day")), http.StatusCreated)
	for i := 0; i < 5; i++ {
		_, token := socialUser(t, pool)
		joinByCode(t, srv.URL, token, session.Code, http.StatusOK)
	}
	_, seventhToken := socialUser(t, pool)
	joinByCode(t, srv.URL, seventhToken, session.Code, http.StatusConflict)
	if got := getTogether(t, srv.URL, hostToken, session.ID, http.StatusOK); len(got.Participants) != 6 {
		t.Errorf("participants: %d, want 6", len(got.Participants))
	}
}

func TestTogether_BlockedJoinRefused(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	hostID, hostToken := socialUser(t, pool)
	blockerID, blockerToken := socialUser(t, pool)
	blockedID, blockedToken := socialUser(t, pool)
	blockUser(t, pool, blockerID, hostID)
	blockUser(t, pool, hostID, blockedID)
	session := createTogether(t, srv.URL, hostToken, togetherBody(createNamedWorkout(t, srv.URL, hostToken, "Push Day")), http.StatusCreated)

	joinByCode(t, srv.URL, blockerToken, session.Code, http.StatusNotFound)
	joinByCode(t, srv.URL, blockedToken, session.Code, http.StatusNotFound)
	if n := countOwnedWorkouts(t, pool, blockedID); n != 0 {
		t.Errorf("refused joiner owns %d workouts, want 0", n)
	}
}

// ── Leaving and finishing ────────────────────────────────────────────────────

func TestTogether_SessionCopyLeavesLibraryOnFinishAndLogResolves(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	hostID, hostToken := socialUser(t, pool)
	_, joinerToken := socialUser(t, pool)
	_, otherToken := socialUser(t, pool)
	session := createTogether(t, srv.URL, hostToken, togetherBody(createNamedWorkout(t, srv.URL, hostToken, "Push Day")), http.StatusCreated)
	joined := joinByCode(t, srv.URL, joinerToken, session.Code, http.StatusOK)

	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/workout-logs", joinerToken, fmt.Sprintf(`{
		"workout_id":%q,"session_mode":"appLeads","duration_seconds":600,
		"sets":[{"movement_name":"Bench Press","set_number":1,"weight":140,"weight_unit":"lb","reps":5}]}`, joined.WorkoutID))
	var log struct {
		ID string `json:"id"`
	}
	json.NewDecoder(resp.Body).Decode(&log)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || log.ID == "" {
		t.Fatalf("logging the session copy: got %d", resp.StatusCode)
	}

	togetherAction(t, srv.URL, otherToken, session.ID, "finish", "", http.StatusNotFound)
	togetherAction(t, srv.URL, joinerToken, session.ID, "finish", `{"workout_log_id":"00000000-0000-0000-0000-000000000001"}`, http.StatusNotFound)
	togetherAction(t, srv.URL, joinerToken, session.ID, "finish", `{"workout_log_id":"`+log.ID+`"}`, http.StatusNoContent)

	if libraryIDs(t, srv.URL, joinerToken)[joined.WorkoutID] {
		t.Error("the session copy is still in the library after finishing")
	}
	resp = doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/workout-logs/"+log.ID, joinerToken, "")
	var detail struct {
		WorkoutID   *string `json:"workout_id"`
		WorkoutName string  `json:"workout_name"`
		Sets        []any   `json:"sets"`
	}
	json.NewDecoder(resp.Body).Decode(&detail)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || detail.WorkoutID == nil || *detail.WorkoutID != joined.WorkoutID ||
		detail.WorkoutName != "Push Day" || len(detail.Sets) != 1 {
		t.Errorf("log after finishing: %d %+v, want it to resolve the session copy", resp.StatusCode, detail)
	}
	var savedLog *string
	pool.QueryRow(context.Background(),
		`SELECT workout_log_id::text FROM together_participants WHERE session_id = $1 AND workout_log_id IS NOT NULL`, session.ID,
	).Scan(&savedLog)
	if savedLog == nil || *savedLog != log.ID {
		t.Errorf("participant workout_log_id %v, want %s", savedLog, log.ID)
	}

	// The host is still in, so the session goes on; once they finish too it is finished.
	if got := getTogether(t, srv.URL, hostToken, session.ID, http.StatusOK); got.Status != "lobby" || got.HostUserID != hostID {
		t.Errorf("session after one finish: %s host %s, want lobby with the same host", got.Status, got.HostUserID)
	}
	togetherAction(t, srv.URL, hostToken, session.ID, "finish", "", http.StatusNoContent)
	if got := getTogether(t, srv.URL, hostToken, session.ID, http.StatusOK); got.Status != "finished" {
		t.Errorf("session after everyone finished: %s, want finished", got.Status)
	}
	// The host's own workout stays in their library.
	if !libraryIDs(t, srv.URL, hostToken)[session.WorkoutID] {
		t.Error("finishing hid the host's own workout")
	}
	joinByCode(t, srv.URL, otherToken, session.Code, http.StatusNotFound)
}

func TestTogether_LeaveHandsOverHostAndEnds(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	_, hostToken := socialUser(t, pool)
	firstID, firstToken := socialUser(t, pool)
	_, secondToken := socialUser(t, pool)
	session := createTogether(t, srv.URL, hostToken, togetherBody(createNamedWorkout(t, srv.URL, hostToken, "Push Day")), http.StatusCreated)
	first := joinByCode(t, srv.URL, firstToken, session.Code, http.StatusOK)
	time.Sleep(10 * time.Millisecond)
	joinByCode(t, srv.URL, secondToken, session.Code, http.StatusOK)

	togetherAction(t, srv.URL, hostToken, session.ID, "leave", "", http.StatusNoContent)
	got := getTogether(t, srv.URL, firstToken, session.ID, http.StatusOK)
	if got.HostUserID != firstID || got.Status != "lobby" {
		t.Errorf("after the host left: host %s status %s, want %s and lobby", got.HostUserID, got.Status, firstID)
	}
	togetherAction(t, srv.URL, hostToken, session.ID, "leave", "", http.StatusNotFound)

	togetherAction(t, srv.URL, firstToken, session.ID, "leave", "", http.StatusNoContent)
	if libraryIDs(t, srv.URL, firstToken)[first.WorkoutID] {
		t.Error("the session copy is still in the library after leaving")
	}
	togetherAction(t, srv.URL, secondToken, session.ID, "leave", "", http.StatusNoContent)
	if got := getTogether(t, srv.URL, secondToken, session.ID, http.StatusOK); got.Status != "abandoned" {
		t.Errorf("session with nobody left: %s, want abandoned", got.Status)
	}
	joinTogether(t, srv.URL, firstToken, "/together/"+session.ID+"/join", "", http.StatusConflict)
}

// ── A session copy cannot be passed on ───────────────────────────────────────

func TestTogether_SessionCopyCannotBeSentOrPublished(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	_, hostToken := socialUser(t, pool)
	joinerID, joinerToken := socialUser(t, pool)
	friendID, _ := socialUser(t, pool)
	mutualFollow(t, pool, joinerID, friendID)
	adminToken := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret)
	session := createTogether(t, srv.URL, hostToken, togetherBody(createNamedWorkout(t, srv.URL, hostToken, "Push Day")), http.StatusCreated)
	joined := joinByCode(t, srv.URL, joinerToken, session.Code, http.StatusOK)

	shareWorkout(t, srv.URL, joinerToken, joined.WorkoutID, toUser(friendID), http.StatusForbidden)
	resp := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/admin/workouts/"+joined.WorkoutID, adminToken, `{"workout_type":"professional"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("publishing the session copy: got %d, want 403", resp.StatusCode)
	}
}

// ── Staleness ────────────────────────────────────────────────────────────────

func TestTogether_StaleSessionAbandonedOnRead(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	_, hostToken := socialUser(t, pool)
	_, joinerToken := socialUser(t, pool)
	_, lateToken := socialUser(t, pool)
	session := createTogether(t, srv.URL, hostToken, togetherBody(createNamedWorkout(t, srv.URL, hostToken, "Push Day")), http.StatusCreated)
	joined := joinByCode(t, srv.URL, joinerToken, session.Code, http.StatusOK)

	// Three hours idle is still live.
	ctx := context.Background()
	age := func(hours int) {
		t.Helper()
		if _, err := pool.Exec(ctx, `UPDATE together_sessions SET created_at = now() - make_interval(hours => $2) WHERE id = $1`, session.ID, hours); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx,
			`UPDATE together_participants SET joined_at = now() - make_interval(hours => $2), last_seen_at = now() - make_interval(hours => $2)
			 WHERE session_id = $1`, session.ID, hours); err != nil {
			t.Fatal(err)
		}
	}
	age(3)
	if got := togetherInvites(t, srv.URL, lateToken); len(got) != 0 {
		t.Fatalf("late user's invites: %v", got)
	}
	var status string
	pool.QueryRow(ctx, `SELECT status FROM together_sessions WHERE id = $1`, session.ID).Scan(&status)
	if status != "lobby" {
		t.Fatalf("after three idle hours: %s, want lobby", status)
	}

	age(5)
	got := getTogether(t, srv.URL, hostToken, session.ID, http.StatusOK)
	if got.Status != "abandoned" {
		t.Errorf("after five idle hours: %s, want abandoned", got.Status)
	}
	if libraryIDs(t, srv.URL, joinerToken)[joined.WorkoutID] {
		t.Error("an abandoned session's copy is still in the library")
	}
	joinByCode(t, srv.URL, lateToken, session.Code, http.StatusNotFound)
}

// ── The shared clock (#2671) ─────────────────────────────────────────────────

// clockStepsBody is two untimed steps with rests of rest seconds; one
// second lets a test watch the hub's timer end a rest.
func clockStepsBody(workoutID string, rest int) string {
	return fmt.Sprintf(`{"workout_id":%q,"steps":[{"label":"Bench · 1","rest_seconds":%d},{"label":"Bench · 2","rest_seconds":%d}]}`,
		workoutID, rest, rest)
}

func togetherCall(t *testing.T, url, token, method, path, body string, wantStatus int) togetherResp {
	t.Helper()
	resp := doRequest(t, method, url+"/levitate/v1/together/"+path, token, body)
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("%s /together/%s %s: got %d, want %d", method, path, body, resp.StatusCode, wantStatus)
	}
	var s togetherResp
	if wantStatus < 300 {
		if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

const benchSet = `{"step_index":0,"exercise_name":"Bench Press","weight":100,"weight_unit":"kg","reps":5}`

// startedTogether is a host and one joiner in a started session whose
// rests last rest seconds.
func startedTogether(t *testing.T, pool *pgxpool.Pool, url string, rest int) (session togetherResp, hostToken, joinerID, joinerToken string) {
	t.Helper()
	_, hostToken = socialUser(t, pool)
	joinerID, joinerToken = socialUser(t, pool)
	session = createTogether(t, url, hostToken, clockStepsBody(createNamedWorkout(t, url, hostToken, "Push Day"), rest), http.StatusCreated)
	joinByCode(t, url, joinerToken, session.Code, http.StatusOK)
	togetherCall(t, url, hostToken, http.MethodPost, session.ID+"/start", "", http.StatusOK)
	return session, hostToken, joinerID, joinerToken
}

type sseStream struct {
	docs chan togetherResp
}

// openEvents opens GET /together/{id}/events and decodes each state
// document it sends.
func openEvents(t *testing.T, url, token, id string) *sseStream {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url+"/levitate/v1/together/"+id+"/events", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		resp.Body.Close()
	})
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("GET /together/%s/events: got %d %q", id, resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	s := &sseStream{docs: make(chan togetherResp, 64)}
	go func() {
		defer close(s.docs)
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			data, ok := strings.CutPrefix(sc.Text(), "data: ")
			if !ok {
				continue
			}
			var doc togetherResp
			if json.Unmarshal([]byte(data), &doc) == nil {
				s.docs <- doc
			}
		}
	}()
	return s
}

func (s *sseStream) next(t *testing.T) togetherResp {
	t.Helper()
	select {
	case doc, ok := <-s.docs:
		if !ok {
			t.Fatal("the stream closed")
		}
		return doc
	case <-time.After(5 * time.Second):
		t.Fatal("no state document within 5 s")
	}
	return togetherResp{}
}

// until reads documents up to and including version, returning their
// versions in the order they came.
func (s *sseStream) until(t *testing.T, version int) []int {
	t.Helper()
	var versions []int
	for {
		doc := s.next(t)
		versions = append(versions, doc.Version)
		if doc.Version >= version {
			return versions
		}
	}
}

func TestTogetherClock_HostControlsAndNonHost403(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	_, hostToken := socialUser(t, pool)
	_, joinerToken := socialUser(t, pool)
	_, strangerToken := socialUser(t, pool)
	session := createTogether(t, srv.URL, hostToken, clockStepsBody(createNamedWorkout(t, srv.URL, hostToken, "Push Day"), 600), http.StatusCreated)
	joinByCode(t, srv.URL, joinerToken, session.Code, http.StatusOK)

	togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/advance", "", http.StatusConflict)
	for _, control := range []string{"start", "advance", "skip-step", "pause", "resume"} {
		togetherCall(t, srv.URL, joinerToken, http.MethodPost, session.ID+"/"+control, "", http.StatusForbidden)
		togetherCall(t, srv.URL, strangerToken, http.MethodPost, session.ID+"/"+control, "", http.StatusNotFound)
	}
	togetherCall(t, srv.URL, hostToken, http.MethodPost, "not-a-uuid/start", "", http.StatusNotFound)

	started := togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/start", "", http.StatusOK)
	if started.Status != "active" || started.StepIndex != 0 || started.Phase != "work" {
		t.Fatalf("started: %s step %d %s", started.Status, started.StepIndex, started.Phase)
	}
	togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/start", "", http.StatusConflict)

	paused := togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/pause", "", http.StatusOK)
	if paused.PausedAt == nil {
		t.Error("pause: no paused_at")
	}
	if resumed := togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/resume", "", http.StatusOK); resumed.PausedAt != nil {
		t.Error("resume: still paused")
	}
	rest := togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/advance", "", http.StatusOK)
	if rest.Phase != "rest" || rest.PhaseEndsAt == nil {
		t.Errorf("advance: %s ends %v, want a rest with an end", rest.Phase, rest.PhaseEndsAt)
	}
	if skipped := togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/skip-step", "", http.StatusOK); skipped.StepIndex != 1 {
		t.Errorf("skip-step: step %d, want 1", skipped.StepIndex)
	}
}

func TestTogetherClock_RestAdjust(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	session, hostToken, _, joinerToken := startedTogether(t, pool, srv.URL, 600)

	togetherCall(t, srv.URL, joinerToken, http.MethodPost, session.ID+"/rest-adjust", `{"delta_seconds":15}`, http.StatusConflict)
	togetherCall(t, srv.URL, joinerToken, http.MethodPost, session.ID+"/rest-adjust", `{"delta_seconds":10}`, http.StatusBadRequest)
	togetherCall(t, srv.URL, joinerToken, http.MethodPost, session.ID+"/rest-adjust", `nope`, http.StatusBadRequest)
	rest := togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/advance", "", http.StatusOK)
	moved := togetherCall(t, srv.URL, joinerToken, http.MethodPost, session.ID+"/rest-adjust", `{"delta_seconds":15}`, http.StatusOK)
	before, _ := time.Parse(time.RFC3339Nano, *rest.PhaseEndsAt)
	after, _ := time.Parse(time.RFC3339Nano, *moved.PhaseEndsAt)
	if after.Sub(before) != 15*time.Second {
		t.Errorf("rest-adjust moved the end by %v, want 15 s", after.Sub(before))
	}
}

func TestTogetherClock_SetsAndBumps(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	session, hostToken, joinerID, joinerToken := startedTogether(t, pool, srv.URL, 600)
	_, strangerToken := socialUser(t, pool)

	for _, body := range []string{
		`nope`,
		`{"exercise_name":"Bench Press"}`,
		`{"step_index":0}`,
		`{"step_index":0,"exercise_name":"Bench Press","weight_unit":"stone"}`,
		`{"step_index":0,"exercise_name":"Bench Press","reps":-1}`,
		`{"step_index":5,"skipped":true}`,
	} {
		togetherCall(t, srv.URL, joinerToken, http.MethodPost, session.ID+"/sets", body, http.StatusBadRequest)
	}
	togetherCall(t, srv.URL, strangerToken, http.MethodPost, session.ID+"/sets", benchSet, http.StatusNotFound)

	logged := togetherCall(t, srv.URL, joinerToken, http.MethodPost, session.ID+"/sets", benchSet, http.StatusCreated)
	if logged.Phase != "work" || len(logged.RecentSets) != 1 || logged.RecentSets[0].UserID != joinerID {
		t.Fatalf("after the joiner logged: %s, %+v", logged.Phase, logged.RecentSets)
	}
	for _, p := range logged.Participants {
		if p.User.ID == joinerID && !p.LoggedStep {
			t.Error("the joiner is not shown as logged")
		}
	}
	setID := logged.RecentSets[0].ID

	togetherCall(t, srv.URL, joinerToken, http.MethodPost, session.ID+"/sets/"+setID+"/bump", "", http.StatusBadRequest)
	togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/sets/not-a-uuid/bump", "", http.StatusNotFound)
	togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/sets/00000000-0000-0000-0000-000000000001/bump", "", http.StatusNotFound)
	bumped := togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/sets/"+setID+"/bump", "", http.StatusOK)
	if len(bumped.RecentSets[0].BumpedBy) != 1 {
		t.Errorf("bumped_by %v, want the host", bumped.RecentSets[0].BumpedBy)
	}

	rest := togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/sets", `{"step_index":0,"skipped":true}`, http.StatusCreated)
	if rest.Phase != "rest" {
		t.Errorf("once everyone logged: %s, want rest", rest.Phase)
	}
}

func TestTogetherClock_EventsNotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	session, _, _, _ := startedTogether(t, pool, srv.URL, 600)
	_, strangerToken := socialUser(t, pool)
	for _, id := range []string{session.ID, "not-a-uuid"} {
		resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/together/"+id+"/events", strangerToken, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("a stranger's stream of %s: got %d, want 404", id, resp.StatusCode)
		}
	}
}

// Two streams on one session get the same versions, in order.
func TestTogetherClock_TwoSubscribersSeeTheSameVersions(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	_, hostToken := socialUser(t, pool)
	_, joinerToken := socialUser(t, pool)
	session := createTogether(t, srv.URL, hostToken, clockStepsBody(createNamedWorkout(t, srv.URL, hostToken, "Push Day"), 600), http.StatusCreated)
	joined := joinByCode(t, srv.URL, joinerToken, session.Code, http.StatusOK)

	host := openEvents(t, srv.URL, hostToken, session.ID)
	joiner := openEvents(t, srv.URL, joinerToken, session.ID)
	hostFirst, joinerFirst := host.next(t), joiner.next(t)
	if hostFirst.Version != joinerFirst.Version {
		t.Fatalf("first documents: %d and %d", hostFirst.Version, joinerFirst.Version)
	}
	if joinerFirst.MyWorkoutID == nil || *joinerFirst.MyWorkoutID != joined.WorkoutID {
		t.Errorf("the joiner's stream my_workout_id %v, want %s", joinerFirst.MyWorkoutID, joined.WorkoutID)
	}

	togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/start", "", http.StatusOK)
	togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/sets", benchSet, http.StatusCreated)
	togetherCall(t, srv.URL, joinerToken, http.MethodPost, session.ID+"/sets", benchSet, http.StatusCreated)
	togetherCall(t, srv.URL, joinerToken, http.MethodPost, session.ID+"/rest-adjust", `{"delta_seconds":-15}`, http.StatusOK)
	last := togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/advance", "", http.StatusOK)
	if last.StepIndex != 1 {
		t.Fatalf("after advance: step %d", last.StepIndex)
	}

	hostVersions, joinerVersions := host.until(t, last.Version), joiner.until(t, last.Version)
	if fmt.Sprint(hostVersions) != fmt.Sprint(joinerVersions) {
		t.Errorf("host saw %v, joiner saw %v", hostVersions, joinerVersions)
	}
	if len(hostVersions) != 5 {
		t.Errorf("versions %v, want one per change (5)", hostVersions)
	}
	for i := 1; i < len(hostVersions); i++ {
		if hostVersions[i] <= hostVersions[i-1] {
			t.Errorf("versions out of order: %v", hostVersions)
		}
	}
}

// The hub's timer ends a rest with nobody asking.
func TestTogetherClock_TimerEndsTheRest(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	session, hostToken, _, joinerToken := startedTogether(t, pool, srv.URL, 1)
	stream := openEvents(t, srv.URL, joinerToken, session.ID)
	stream.next(t)

	togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/advance", "", http.StatusOK)
	for {
		doc := stream.next(t)
		if doc.StepIndex == 1 && doc.Phase == "work" {
			return
		}
	}
}

// A new hub, as after a restart, knows nothing, and loses nothing: the
// first read applies the rest that ended while no timer was running.
func TestTogetherClock_StateSurvivesARebuiltHub(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	_, hostToken := socialUser(t, pool)
	session := createTogether(t, srv.URL, hostToken, clockStepsBody(createNamedWorkout(t, srv.URL, hostToken, "Push Day"), 1), http.StatusCreated)
	hostID := session.HostUserID

	// Driven through a store of its own, so no hub sets a timer.
	ctx := context.Background()
	store := db.NewTogetherStore(pool)
	if _, err := store.Start(ctx, hostID, session.ID); err != nil {
		t.Fatal(err)
	}
	rest, err := store.Advance(ctx, hostID, session.ID)
	if err != nil || rest.Phase != "rest" {
		t.Fatalf("advance: %v %s", err, rest.Phase)
	}
	time.Sleep(1200 * time.Millisecond)

	hub := handlers.NewTogetherHub(db.NewTogetherStore(pool))
	docs, unsubscribe := hub.Subscribe(session.ID)
	defer unsubscribe()
	hub.Refresh(ctx, session.ID)
	select {
	case doc := <-docs:
		if doc.StepIndex != 1 || doc.Phase != "work" || doc.Version <= rest.Version {
			t.Errorf("after the rebuild: step %d %s v%d, want step 1's work past v%d", doc.StepIndex, doc.Phase, doc.Version, rest.Version)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the rebuilt hub published nothing")
	}
}

// The host invites more friends from the lobby (#2675).
func TestTogether_InviteFromTheLobby(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	hostID, hostToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)
	strangerID, _ := socialUser(t, pool)
	joinerID, joinerToken := socialUser(t, pool)
	mutualFollow(t, pool, hostID, friendID)
	putDevice(t, srv.URL, friendToken, pushTokenA, "", http.StatusOK)
	session := createTogether(t, srv.URL, hostToken, togetherBody(createNamedWorkout(t, srv.URL, hostToken, "Push Day")), http.StatusCreated)
	joinByCode(t, srv.URL, joinerToken, session.Code, http.StatusOK)
	invite := func(ids string) string { return `{"invite_user_ids":[` + ids + `]}` }

	for _, body := range []string{`nope`, invite(""), invite(`"`+hostID+`"`), invite(`"x"`)} {
		togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/invites", body, http.StatusBadRequest)
	}
	togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/invites", invite(`"`+strangerID+`"`), http.StatusForbidden)
	togetherCall(t, srv.URL, joinerToken, http.MethodPost, session.ID+"/invites", invite(`"`+friendID+`"`), http.StatusForbidden)
	_, outsiderToken := socialUser(t, pool)
	togetherCall(t, srv.URL, outsiderToken, http.MethodPost, session.ID+"/invites", invite(`"`+friendID+`"`), http.StatusNotFound)

	s := togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/invites", invite(`"`+friendID+`"`), http.StatusOK)
	if participantStatus(t, s, friendID) != "invited" || participantStatus(t, s, joinerID) != "joined" {
		t.Errorf("after the invite: friend %q, joiner %q", participantStatus(t, s, friendID), participantStatus(t, s, joinerID))
	}
	if rows := outbox(t, pool, friendID); len(rows) != 1 || rows[0].Kind != "together_invite" || rows[0].Data["session_id"] != session.ID {
		t.Errorf("friend's outbox: %+v, want one together_invite", rows)
	}
	// Inviting again sends nothing more; a decline can be invited again.
	togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/invites", invite(`"`+friendID+`"`), http.StatusOK)
	if rows := outbox(t, pool, friendID); len(rows) != 1 {
		t.Errorf("a repeat invite wrote %d rows, want still 1", len(rows))
	}
	togetherAction(t, srv.URL, friendToken, session.ID, "leave", "", http.StatusNoContent)
	s = togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/invites", invite(`"`+friendID+`"`), http.StatusOK)
	if participantStatus(t, s, friendID) != "invited" {
		t.Errorf("a decline invited again: %q, want invited", participantStatus(t, s, friendID))
	}

	togetherAction(t, srv.URL, hostToken, session.ID, "finish", "", http.StatusNoContent)
	togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/invites", invite(`"`+friendID+`"`), http.StatusConflict)
}
