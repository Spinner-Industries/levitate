package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

// sessionLog is a log body naming together session sessionID, with sets.
func sessionLog(sessionID string, duration int, sets string) string {
	return fmt.Sprintf(`{"session_mode":"appLeads","duration_seconds":%d,"together_session_id":%q,"sets":[%s]}`,
		duration, sessionID, sets)
}

const (
	benchSet100lb = `{"movement_name":"Bench Press","set_number":1,"weight":100,"weight_unit":"lb","reps":5}`
	benchSet50kg  = `{"movement_name":"Bench Press","set_number":2,"weight":50,"weight_unit":"kg","reps":5}`
)

func logStatus(t *testing.T, url, token, body string) int {
	t.Helper()
	resp := doRequest(t, http.MethodPost, url+"/levitate/v1/workout-logs", token, body)
	resp.Body.Close()
	return resp.StatusCode
}

func participantStatus(t *testing.T, s togetherResp, userID string) string {
	t.Helper()
	for _, p := range s.Participants {
		if p.User.ID == userID {
			return p.Status
		}
	}
	return ""
}

type trainedWithPost struct {
	ID          string `json:"id"`
	TrainedWith []struct {
		ID          string  `json:"id"`
		DisplayName *string `json:"display_name"`
	} `json:"trained_with"`
}

func trainedWith(t *testing.T, url, token, postID string) []string {
	t.Helper()
	resp := doRequest(t, http.MethodGet, url+"/levitate/v1/posts/"+postID, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /posts/%s: got %d", postID, resp.StatusCode)
	}
	var p trainedWithPost
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	if p.TrainedWith == nil {
		t.Fatal("trained_with is null")
	}
	ids := []string{}
	for _, u := range p.TrainedWith {
		ids = append(ids, u.ID)
	}
	return ids
}

// threeInSession is a host and two joiners in one lobby.
func threeInSession(t *testing.T, pool *pgxpool.Pool, url string) (session togetherResp, ids, tokens [3]string) {
	t.Helper()
	for i := range 3 {
		ids[i], tokens[i] = socialUser(t, pool)
	}
	session = createTogether(t, url, tokens[0], togetherBody(createNamedWorkout(t, url, tokens[0], "Push Day")), http.StatusCreated)
	joinByCode(t, url, tokens[1], session.Code, http.StatusOK)
	joinByCode(t, url, tokens[2], session.Code, http.StatusOK)
	return session, ids, tokens
}

func TestTogetherLogs_RefusedForNonParticipant(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	hostID, hostToken := socialUser(t, pool)
	invitedID, invitedToken := socialUser(t, pool)
	strangerID, strangerToken := socialUser(t, pool)
	mutualFollow(t, pool, hostID, invitedID)
	session := createTogether(t, srv.URL, hostToken, togetherBody(createNamedWorkout(t, srv.URL, hostToken, "Push Day"), invitedID), http.StatusCreated)

	if got := logStatus(t, srv.URL, strangerToken, sessionLog(session.ID, 600, benchSet100lb)); got != http.StatusForbidden {
		t.Errorf("a stranger naming the session: got %d, want 403", got)
	}
	if got := logStatus(t, srv.URL, invitedToken, sessionLog(session.ID, 600, benchSet100lb)); got != http.StatusForbidden {
		t.Errorf("an invitee who never joined: got %d, want 403", got)
	}
	if got := logStatus(t, srv.URL, strangerToken, sessionLog("00000000-0000-0000-0000-000000000001", 600, benchSet100lb)); got != http.StatusForbidden {
		t.Errorf("an unknown session: got %d, want 403", got)
	}
	if got := logStatus(t, srv.URL, strangerToken, sessionLog("not-a-uuid", 600, benchSet100lb)); got != http.StatusBadRequest {
		t.Errorf("a malformed session id: got %d, want 400", got)
	}
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM workout_logs WHERE created_by IN ($1, $2)`, invitedID, strangerID,
	).Scan(&n); err != nil || n != 0 {
		t.Errorf("refused logs saved: %d, %v; want 0", n, err)
	}
	// A log without a session is unchanged.
	if got := logStatus(t, srv.URL, strangerToken, benchLog); got != http.StatusCreated {
		t.Errorf("a log with no session: got %d, want 201", got)
	}
}

func TestTogetherLogs_SavingALogFinishesTheParticipant(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	session, ids, tokens := threeInSession(t, pool, srv.URL)
	joined := joinByCode(t, srv.URL, tokens[1], session.Code, http.StatusOK)

	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/workout-logs", tokens[1],
		strings.Replace(sessionLog(session.ID, 600, benchSet100lb), `{`, `{"workout_id":"`+joined.WorkoutID+`",`, 1))
	var created struct {
		ID                string  `json:"id"`
		TogetherSessionID *string `json:"together_session_id"`
	}
	json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || created.TogetherSessionID == nil || *created.TogetherSessionID != session.ID {
		t.Fatalf("saving the joiner's log: %d %+v", resp.StatusCode, created)
	}

	s := getTogether(t, srv.URL, tokens[0], session.ID, http.StatusOK)
	if participantStatus(t, s, ids[1]) != "finished" || s.Status != "lobby" {
		t.Errorf("after one log: joiner %q, session %s; want finished and lobby", participantStatus(t, s, ids[1]), s.Status)
	}
	var logID *string
	pool.QueryRow(context.Background(),
		`SELECT workout_log_id::text FROM together_participants WHERE session_id = $1 AND user_id = $2`, session.ID, ids[1],
	).Scan(&logID)
	if logID == nil || *logID != created.ID {
		t.Errorf("participant workout_log_id %v, want %s", logID, created.ID)
	}
	if libraryIDs(t, srv.URL, tokens[1])[joined.WorkoutID] {
		t.Error("the joiner's session copy is still in their library")
	}
	resp = doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/workout-logs/"+created.ID, tokens[1], "")
	var detail struct {
		TogetherSessionID *string `json:"together_session_id"`
	}
	json.NewDecoder(resp.Body).Decode(&detail)
	resp.Body.Close()
	if detail.TogetherSessionID == nil || *detail.TogetherSessionID != session.ID {
		t.Errorf("log detail together_session_id %v, want %s", detail.TogetherSessionID, session.ID)
	}

	// The host finishing finishes the session, with the third still in it.
	if got := logStatus(t, srv.URL, tokens[0], sessionLog(session.ID, 600, benchSet100lb)); got != http.StatusCreated {
		t.Fatalf("saving the host's log: got %d", got)
	}
	s = getTogether(t, srv.URL, tokens[2], session.ID, http.StatusOK)
	if s.Status != "finished" || participantStatus(t, s, ids[2]) != "joined" {
		t.Errorf("after the host's log: session %s, third %q; want finished and joined", s.Status, participantStatus(t, s, ids[2]))
	}
	// The one still in can save theirs to the finished session.
	if got := logStatus(t, srv.URL, tokens[2], sessionLog(session.ID, 600, benchSet100lb)); got != http.StatusCreated {
		t.Errorf("saving a log to a finished session: got %d, want 201", got)
	}
}

func TestTogetherLogs_TrainedWithListsFinishersAndRespectsBlocks(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	session, ids, tokens := threeInSession(t, pool, srv.URL)
	viewerID, viewerToken := socialUser(t, pool)
	activeFollow(t, pool, viewerID, ids[0], "active")
	activeFollow(t, pool, ids[0], ids[1], "active")

	hostLog := postLog(t, srv.URL, tokens[0], sessionLog(session.ID, 600, benchSet100lb))
	friendLog := postLog(t, srv.URL, tokens[1], sessionLog(session.ID, 600, benchSet100lb))
	// The third never saves a log, and the viewer's own solo log has no session.
	hostPost := createPost(t, srv.URL, tokens[0], hostLog, "", http.StatusCreated)
	friendPost := createPost(t, srv.URL, tokens[1], friendLog, "", http.StatusCreated)
	soloPost := createPost(t, srv.URL, viewerToken, postLog(t, srv.URL, viewerToken, benchLog), "", http.StatusCreated)

	if got := trainedWith(t, srv.URL, tokens[0], hostPost.ID); fmt.Sprint(got) != fmt.Sprint([]string{ids[1]}) {
		t.Errorf("host's post as the host sees it: %v, want only the other finisher %s", got, ids[1])
	}
	if got := trainedWith(t, srv.URL, tokens[0], friendPost.ID); fmt.Sprint(got) != fmt.Sprint([]string{ids[0]}) {
		t.Errorf("friend's post as the host sees it: %v, want the host", got)
	}
	if got := trainedWith(t, srv.URL, viewerToken, hostPost.ID); len(got) != 1 {
		t.Errorf("host's post as a follower sees it: %v, want the friend", got)
	}
	if got := trainedWith(t, srv.URL, viewerToken, soloPost.ID); len(got) != 0 {
		t.Errorf("a solo post: %v, want nobody", got)
	}

	// The friend blocks the viewer: the viewer no longer sees them on the post, in the feed too.
	blockUser(t, pool, ids[1], viewerID)
	if got := trainedWith(t, srv.URL, viewerToken, hostPost.ID); len(got) != 0 {
		t.Errorf("host's post for a viewer the friend blocked: %v, want nobody", got)
	}
	resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/feed", viewerToken, "")
	var feed struct {
		Posts []trainedWithPost `json:"posts"`
	}
	json.NewDecoder(resp.Body).Decode(&feed)
	resp.Body.Close()
	for _, p := range feed.Posts {
		if p.ID == hostPost.ID && len(p.TrainedWith) != 0 {
			t.Errorf("the feed's host post for the blocked viewer: %+v, want nobody", p.TrainedWith)
		}
	}
	if got := trainedWith(t, srv.URL, tokens[0], hostPost.ID); len(got) != 1 {
		t.Errorf("the host still sees the friend: %v", got)
	}

	// A deleted log drops out.
	if _, err := pool.Exec(context.Background(), `DELETE FROM workout_logs WHERE id = $1`, friendLog); err != nil {
		t.Fatal(err)
	}
	if got := trainedWith(t, srv.URL, tokens[0], hostPost.ID); len(got) != 0 {
		t.Errorf("after the friend's log was deleted: %v, want nobody", got)
	}
}

func TestTogetherLogs_PublicSummaryShowsOptedInDisplayNamesOnly(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	session, ids, tokens := threeInSession(t, pool, srv.URL)
	setHandle(t, pool, ids[1], "alex", "Alex")
	setHandle(t, pool, ids[2], "sam", "Sam")
	if _, err := pool.Exec(context.Background(), `UPDATE user_profiles SET public_cards = true WHERE id = ANY($1)`, ids[:2]); err != nil {
		t.Fatal(err)
	}
	hostPost := createPost(t, srv.URL, tokens[0], postLog(t, srv.URL, tokens[0], sessionLog(session.ID, 600, benchSet100lb)), "", http.StatusCreated)
	postLog(t, srv.URL, tokens[1], sessionLog(session.ID, 600, benchSet100lb))
	// The third has not turned public cards on, so the public card leaves them out.
	postLog(t, srv.URL, tokens[2], sessionLog(session.ID, 600, benchSet100lb))

	resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/posts/"+hostPost.ID+"/public", "", "")
	var public struct {
		TrainedWith []any `json:"trained_with"`
	}
	json.NewDecoder(resp.Body).Decode(&public)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || fmt.Sprint(public.TrainedWith) != "[Alex]" {
		t.Errorf("public trained_with: %d %v, want [Alex]", resp.StatusCode, public.TrainedWith)
	}
}

func TestTogetherLogs_SummaryMatchesTheLogs(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	session, ids, tokens := threeInSession(t, pool, srv.URL)
	_, strangerToken := socialUser(t, pool)

	// An earlier, lighter bench gives the host's session log a record to set.
	postLog(t, srv.URL, tokens[0], `{"session_mode":"youLead","duration_seconds":600,"sets":[`+
		`{"movement_name":"Bench Press","set_number":1,"weight":80,"weight_unit":"lb","reps":5}]}`)
	hostLog := postLog(t, srv.URL, tokens[0], sessionLog(session.ID, 1800, benchSet100lb+","+benchSet50kg))
	postLog(t, srv.URL, tokens[1], sessionLog(session.ID, 1500, benchSet50kg))
	hostPost := createPost(t, srv.URL, tokens[0], hostLog, "", http.StatusCreated)

	togetherCall(t, srv.URL, strangerToken, http.MethodGet, session.ID+"/summary", "", http.StatusNotFound)
	togetherCall(t, srv.URL, tokens[2], http.MethodGet, "not-a-uuid/summary", "", http.StatusNotFound)
	resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/together/"+session.ID+"/summary", tokens[2], "")
	var summary struct {
		SessionID    string `json:"session_id"`
		WorkoutName  string `json:"workout_name"`
		Participants []struct {
			User struct {
				ID string `json:"id"`
			} `json:"user"`
			WorkoutLogID    *string `json:"workout_log_id"`
			DurationSeconds *int    `json:"duration_seconds"`
			SetCount        int     `json:"set_count"`
			VolumeLb        float64 `json:"volume_lb"`
			VolumeKg        float64 `json:"volume_kg"`
			PRCount         int     `json:"pr_count"`
		} `json:"participants"`
	}
	json.NewDecoder(resp.Body).Decode(&summary)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || summary.SessionID != session.ID || summary.WorkoutName != "Push Day" || len(summary.Participants) != 3 {
		t.Fatalf("summary: %d %+v", resp.StatusCode, summary)
	}

	// Each finisher's numbers are their log's, as the log list totals it.
	list := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/workout-logs", tokens[0], "")
	var logs []struct {
		ID              string  `json:"id"`
		DurationSeconds int     `json:"duration_seconds"`
		SetCount        int     `json:"set_count"`
		TotalVolumeLb   float64 `json:"total_volume_lb"`
		TotalVolumeKg   float64 `json:"total_volume_kg"`
	}
	json.NewDecoder(list.Body).Decode(&logs)
	list.Body.Close()
	host := summary.Participants[0]
	if host.User.ID != ids[0] || host.WorkoutLogID == nil || *host.WorkoutLogID != hostLog {
		t.Fatalf("first entry: %+v, want the host's session log", host)
	}
	for _, l := range logs {
		if l.ID == hostLog && (host.DurationSeconds == nil || *host.DurationSeconds != l.DurationSeconds ||
			host.SetCount != l.SetCount || host.VolumeLb != l.TotalVolumeLb || host.VolumeKg != l.TotalVolumeKg) {
			t.Errorf("host summary %+v, want the log's %+v", host, l)
		}
	}
	if host.PRCount != len(hostPost.Summary.Records) || host.PRCount == 0 {
		t.Errorf("host pr_count %d, want the post's %d records (more than none)", host.PRCount, len(hostPost.Summary.Records))
	}
	friend := summary.Participants[1]
	if friend.User.ID != ids[1] || friend.SetCount != 1 || friend.DurationSeconds == nil || *friend.DurationSeconds != 1500 || friend.PRCount != 0 {
		t.Errorf("friend summary %+v, want one set over 1500 s and no records", friend)
	}
	third := summary.Participants[2]
	if third.User.ID != ids[2] || third.WorkoutLogID != nil || third.DurationSeconds != nil || third.SetCount != 0 {
		t.Errorf("third summary %+v, want no log yet", third)
	}
}
