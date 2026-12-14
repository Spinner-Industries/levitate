package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

type boardResp struct {
	WeekStart string `json:"week_start"`
	TZ        string `json:"tz"`
	OptedIn   bool   `json:"opted_in"`
	Entries   []struct {
		UserID      string  `json:"user_id"`
		Handle      *string `json:"handle"`
		Sessions    int     `json:"sessions"`
		VolumeLb    float64 `json:"volume_lb"`
		VolumeKg    float64 `json:"volume_kg"`
		StreakWeeks int     `json:"streak_weeks"`
	} `json:"entries"`
}

func truncateBoard(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	truncatePosts(t, pool)
	testutil.Truncate(t, pool, "user_badges")
}

func getBoard(t *testing.T, srvURL, token, tz string, wantStatus int) boardResp {
	t.Helper()
	path := srvURL + "/levitate/v1/board/weekly"
	if tz != "" {
		path += "?tz=" + url.QueryEscape(tz)
	}
	resp := doRequest(t, http.MethodGet, path, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("GET /board/weekly?tz=%s: got %d, want %d", tz, resp.StatusCode, wantStatus)
	}
	var b boardResp
	if wantStatus == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&b); err != nil {
			t.Fatal(err)
		}
		if b.Entries == nil {
			t.Fatal("GET /board/weekly: entries must be a list")
		}
	}
	return b
}

func boardUserIDs(b boardResp) string {
	ids := []string{}
	for _, e := range b.Entries {
		ids = append(ids, e.UserID)
	}
	return strings.Join(ids, ",")
}

func joinBoard(t *testing.T, pool *pgxpool.Pool, ids ...string) {
	t.Helper()
	for _, id := range ids {
		if _, err := pool.Exec(context.Background(), `UPDATE user_profiles SET board_opt_in = true WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
	}
}

func mutualFollow(t *testing.T, pool *pgxpool.Pool, a, b string) {
	t.Helper()
	activeFollow(t, pool, a, b, "active")
	activeFollow(t, pool, b, a, "active")
}

func setLogDate(t *testing.T, pool *pgxpool.Pool, logID string, date time.Time) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `UPDATE workout_logs SET date = $2 WHERE id = $1`, logID, date); err != nil {
		t.Fatal(err)
	}
}

// weekStartIn is Monday 00:00 of t's week in loc.
func weekStartIn(t time.Time, loc *time.Location) time.Time {
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day()-(int(t.Weekday())+6)%7, 0, 0, 0, 0, loc)
}

// ── Auth, gating and input ───────────────────────────────────────────────────

func TestBoard_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	getBoard(t, srv.URL, "", "", http.StatusUnauthorized)
}

func TestBoard_FreeUserAllowed(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateBoard(t, pool)
	freeID := testutil.UserWithProfile(t, pool, "user")
	getBoard(t, srv.URL, testutil.SignedToken(t, freeID, testSecret), "", http.StatusOK)
}

func TestBoard_InvalidTZ(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateBoard(t, pool)
	_, token := socialUser(t, pool)
	getBoard(t, srv.URL, token, "Mars/Olympus_Mons", http.StatusBadRequest)
}

// ── Membership and ranking ───────────────────────────────────────────────────

func TestBoard_OnlyMutualFollowsWhoJoined(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateBoard(t, pool)

	viewerID, viewerToken := socialUser(t, pool)
	friendID, friendToken := socialUser(t, pool)
	optedOutID, optedOutToken := socialUser(t, pool)
	followerID, followerToken := socialUser(t, pool)
	followeeID, followeeToken := socialUser(t, pool)
	pendingID, pendingToken := socialUser(t, pool)
	blockedID, blockedToken := socialUser(t, pool)
	suspendedID, suspendedToken := socialUser(t, pool)

	mutualFollow(t, pool, viewerID, friendID)
	mutualFollow(t, pool, viewerID, optedOutID)
	activeFollow(t, pool, followerID, viewerID, "active")
	activeFollow(t, pool, viewerID, followeeID, "active")
	activeFollow(t, pool, viewerID, pendingID, "active")
	activeFollow(t, pool, pendingID, viewerID, "pending")
	mutualFollow(t, pool, viewerID, blockedID)
	blockUser(t, pool, blockedID, viewerID)
	mutualFollow(t, pool, viewerID, suspendedID)
	joinBoard(t, pool, viewerID, friendID, followerID, followeeID, pendingID, blockedID, suspendedID)

	// The friend out-trains the viewer, so ranks first.
	for _, token := range []string{viewerToken, friendToken, friendToken, optedOutToken, followerToken,
		followeeToken, pendingToken, blockedToken, suspendedToken} {
		postLog(t, srv.URL, token, benchLog)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE user_profiles SET suspended_at = now() WHERE id = $1`, suspendedID); err != nil {
		t.Fatal(err)
	}

	board := getBoard(t, srv.URL, viewerToken, "", http.StatusOK)
	if !board.OptedIn || board.TZ != "UTC" {
		t.Errorf("board: opted_in %v, tz %q; want true, UTC", board.OptedIn, board.TZ)
	}
	if got, want := boardUserIDs(board), friendID+","+viewerID; got != want {
		t.Fatalf("board members: got %s, want the friend then the viewer (%s)", got, want)
	}
	friend, viewer := board.Entries[0], board.Entries[1]
	if friend.Sessions != 2 || viewer.Sessions != 1 {
		t.Errorf("sessions: friend %d, viewer %d; want 2, 1", friend.Sessions, viewer.Sessions)
	}
	// 100 lb × 5 + 50 kg × 5, as the workout-log list totals it.
	if viewer.VolumeLb != 1051.2 || viewer.VolumeKg != 476.8 {
		t.Errorf("viewer volume: %v lb, %v kg; want 1051.2 lb, 476.8 kg", viewer.VolumeLb, viewer.VolumeKg)
	}

	// The board is the viewer's friends, not a public one: the friend sees
	// the viewer, and the one-way follower sees only themself.
	if got, want := boardUserIDs(getBoard(t, srv.URL, friendToken, "", http.StatusOK)), friendID+","+viewerID; got != want {
		t.Errorf("friend's board: got %s, want %s", got, want)
	}
	if got := boardUserIDs(getBoard(t, srv.URL, followerToken, "", http.StatusOK)); got != followerID {
		t.Errorf("one-way follower's board: got %s, want only themself", got)
	}

	// Within five minutes a new log is not counted yet: the board is cached.
	postLog(t, srv.URL, viewerToken, benchLog)
	if got := getBoard(t, srv.URL, viewerToken, "", http.StatusOK).Entries[1].Sessions; got != 1 {
		t.Errorf("cached board: viewer sessions %d, want 1", got)
	}
}

func TestBoard_OptIn(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateBoard(t, pool)

	userID, token := socialUser(t, pool)
	friendID, _ := socialUser(t, pool)
	mutualFollow(t, pool, userID, friendID)
	joinBoard(t, pool, friendID)

	optIn := func() bool {
		t.Helper()
		resp := doRequest(t, http.MethodGet, srv.URL+"/levitate/v1/user-profile", token, "")
		defer resp.Body.Close()
		var p struct {
			BoardOptIn bool `json:"board_opt_in"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
			t.Fatal(err)
		}
		return p.BoardOptIn
	}
	if optIn() {
		t.Fatal("board_opt_in starts true, want false")
	}
	// Until the user joins, they see no one, not even friends who have.
	if b := getBoard(t, srv.URL, token, "", http.StatusOK); b.OptedIn || len(b.Entries) != 0 {
		t.Errorf("opted-out board: opted_in %v, %d entries; want false, none", b.OptedIn, len(b.Entries))
	}

	resp := doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me", token, `{"board_opt_in":true}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /me: got %d, want 200", resp.StatusCode)
	}
	if !optIn() {
		t.Error("board_opt_in after PATCH true: false")
	}
	// Joining shows at once, cache or not.
	b := getBoard(t, srv.URL, token, "", http.StatusOK)
	if !b.OptedIn || len(b.Entries) != 2 {
		t.Errorf("after joining: opted_in %v, members %s; want true, the user and the friend", b.OptedIn, boardUserIDs(b))
	}
	resp = doRequest(t, http.MethodPatch, srv.URL+"/levitate/v1/me", token, `{"bio":"Lifting"}`)
	resp.Body.Close()
	if !optIn() {
		t.Error("PATCH without board_opt_in reset it")
	}
}

// ── The week and the streak ──────────────────────────────────────────────────

func TestBoard_WeekStartsMondayInTZ(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateBoard(t, pool)
	la, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Skipf("no zoneinfo: %v", err)
	}

	userID, token := socialUser(t, pool)
	joinBoard(t, pool, userID)
	// Half an hour either side of Monday 00:00 in Los Angeles: Sunday night
	// is last week there, though it is already Monday in UTC.
	now := time.Now()
	laStart := weekStartIn(now, la)
	logs := []time.Time{laStart.Add(-30 * time.Minute), laStart.Add(30 * time.Minute)}
	for _, date := range logs {
		setLogDate(t, pool, postLog(t, srv.URL, token, benchLog), date)
	}

	b := getBoard(t, srv.URL, token, "America/Los_Angeles", http.StatusOK)
	if b.WeekStart != laStart.Format(time.DateOnly) || b.TZ != "America/Los_Angeles" {
		t.Errorf("week_start %s, tz %s; want %s, America/Los_Angeles", b.WeekStart, b.TZ, laStart.Format(time.DateOnly))
	}
	if len(b.Entries) != 1 || b.Entries[0].Sessions != 1 {
		t.Fatalf("Los Angeles week: %+v, want one entry with 1 session", b.Entries)
	}

	utcStart := weekStartIn(now, time.UTC)
	want := 0
	for _, date := range logs {
		if !date.Before(utcStart) && date.Before(utcStart.AddDate(0, 0, 7)) {
			want++
		}
	}
	if got := getBoard(t, srv.URL, token, "UTC", http.StatusOK).Entries[0].Sessions; got != want {
		t.Errorf("UTC week: %d sessions, want %d", got, want)
	}
}

func TestBoard_StreakMatchesBadges(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateBoard(t, pool)

	userID, token := socialUser(t, pool)
	lapsedID, lapsedToken := socialUser(t, pool)
	mutualFollow(t, pool, userID, lapsedID)
	joinBoard(t, pool, userID, lapsedID)

	// This week, last week and three weeks ago: a streak of two. The friend
	// trained two and three weeks ago, so theirs has lapsed.
	now := time.Now()
	for _, ago := range []int{0, 7, 21} {
		setLogDate(t, pool, postLog(t, srv.URL, token, benchLog), now.AddDate(0, 0, -ago))
	}
	for _, ago := range []int{14, 21} {
		setLogDate(t, pool, postLog(t, srv.URL, lapsedToken, benchLog), now.AddDate(0, 0, -ago))
	}

	badgeStreak := func(token string) int {
		t.Helper()
		for _, p := range getBadges(t, srv.URL, token).Progress {
			if p.BadgeKey == "streak_weeks" {
				return int(p.Current)
			}
		}
		t.Fatal("no streak_weeks progress")
		return 0
	}
	streaks := map[string]int{}
	for _, e := range getBoard(t, srv.URL, token, "UTC", http.StatusOK).Entries {
		streaks[e.UserID] = e.StreakWeeks
	}
	if streaks[userID] != 2 || streaks[userID] != badgeStreak(token) {
		t.Errorf("user's streak: board %d, badges %d; want 2 for both", streaks[userID], badgeStreak(token))
	}
	if streaks[lapsedID] != 0 || streaks[lapsedID] != badgeStreak(lapsedToken) {
		t.Errorf("lapsed friend's streak: board %d, badges %d; want 0 for both", streaks[lapsedID], badgeStreak(lapsedToken))
	}
}
