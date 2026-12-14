package handlers_test

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/handlers"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

type botClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *botClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *botClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// botSteps is a rep step, a timed step, then another rep step, each with a
// long rest so nothing moves on its own during a test.
const botSteps = `[{"label":"Bench Press · Set 1","rest_seconds":600},` +
	`{"label":"Plank","rest_seconds":600,"work_seconds":600},` +
	`{"label":"Row · Set 1","rest_seconds":600}]`

func botStep(t *testing.T, bot *handlers.TogetherBot) {
	t.Helper()
	if err := bot.Step(context.Background()); err != nil {
		t.Fatalf("bot step: %v", err)
	}
}

// botSets counts the bot's set events in the state document.
func botSets(s togetherResp, botID string) int {
	n := 0
	for _, p := range s.RecentSets {
		if p.UserID == botID {
			n++
		}
	}
	return n
}

func TestTogetherBot_JoinsWhenInvitedAndLogsRepSteps(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	hostID, hostToken := socialUser(t, pool)
	botID, _ := socialUser(t, pool)
	mutualFollow(t, pool, hostID, botID)
	store := db.NewTogetherStore(pool)
	bot := handlers.NewTogetherBot(store, db.NewWorkoutLogStore(pool), handlers.NewTogetherHub(store), botID)
	clock := &botClock{t: time.Now()}
	bot.SetClock(clock.Now)

	// Nothing to do before an invite.
	botStep(t, bot)
	body := fmt.Sprintf(`{"workout_id":%q,"steps":%s,"invite_user_ids":[%q]}`,
		createNamedWorkout(t, srv.URL, hostToken, "Push Day"), botSteps, botID)
	session := createTogether(t, srv.URL, hostToken, body, http.StatusCreated)

	botStep(t, bot)
	s := getTogether(t, srv.URL, hostToken, session.ID, http.StatusOK)
	if participantStatus(t, s, botID) != "joined" || s.HostUserID != hostID {
		t.Fatalf("after the invite: bot %q, host %s; want the bot joined and the host unchanged", participantStatus(t, s, botID), s.HostUserID)
	}
	if n := countOwnedWorkouts(t, pool, botID); n != 1 {
		t.Errorf("bot owns %d workouts, want its session copy", n)
	}
	// In the lobby it waits for the host: it never starts the session.
	clock.Advance(10 * time.Second)
	botStep(t, bot)
	if s := getTogether(t, srv.URL, hostToken, session.ID, http.StatusOK); s.Status != "lobby" {
		t.Fatalf("the bot moved the lobby: %s", s.Status)
	}

	togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/start", "", http.StatusOK)
	botStep(t, bot) // sees step 0 open
	clock.Advance(2900 * time.Millisecond)
	botStep(t, bot)
	if n := botSets(getTogether(t, srv.URL, hostToken, session.ID, http.StatusOK), botID); n != 0 {
		t.Fatalf("bot logged before three seconds: %d sets", n)
	}
	clock.Advance(100 * time.Millisecond)
	botStep(t, bot)
	s = getTogether(t, srv.URL, hostToken, session.ID, http.StatusOK)
	if botSets(s, botID) != 1 || s.RecentSets[0].ExerciseName == nil || *s.RecentSets[0].ExerciseName != "Bench Press" {
		t.Fatalf("after three seconds: %+v, want the bot's Bench Press set", s.RecentSets)
	}
	// Once only.
	clock.Advance(10 * time.Second)
	botStep(t, bot)
	if n := botSets(getTogether(t, srv.URL, hostToken, session.ID, http.StatusOK), botID); n != 1 {
		t.Errorf("bot sets on step 0: %d, want 1", n)
	}

	// The host logs too, so the rest starts; the bot never advances it.
	rest := togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/sets", benchSet, http.StatusCreated)
	if rest.Phase != "rest" {
		t.Fatalf("with both logged: %s, want rest", rest.Phase)
	}
	botStep(t, bot)
	if s := getTogether(t, srv.URL, hostToken, session.ID, http.StatusOK); s.Phase != "rest" || s.StepIndex != 0 {
		t.Fatalf("the bot moved the rest: step %d %s", s.StepIndex, s.Phase)
	}

	// A timed step gets no set.
	togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/advance", "", http.StatusOK)
	for range 3 {
		botStep(t, bot)
		clock.Advance(2 * time.Second)
	}
	if n := botSets(getTogether(t, srv.URL, hostToken, session.ID, http.StatusOK), botID); n != 1 {
		t.Errorf("bot sets after the timed step: %d, want still 1", n)
	}

	// The next rep step gets one.
	togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/skip-step", "", http.StatusOK)
	botStep(t, bot)
	clock.Advance(3 * time.Second)
	botStep(t, bot)
	if n := botSets(getTogether(t, srv.URL, hostToken, session.ID, http.StatusOK), botID); n != 2 {
		t.Errorf("bot sets after the second rep step: %d, want 2", n)
	}
}

func TestTogetherBot_FinishesWithTheSession(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	hostID, hostToken := socialUser(t, pool)
	botID, botToken := socialUser(t, pool)
	mutualFollow(t, pool, hostID, botID)
	store := db.NewTogetherStore(pool)
	bot := handlers.NewTogetherBot(store, db.NewWorkoutLogStore(pool), handlers.NewTogetherHub(store), botID)
	body := fmt.Sprintf(`{"workout_id":%q,"steps":%s,"invite_user_ids":[%q]}`,
		createNamedWorkout(t, srv.URL, hostToken, "Push Day"), botSteps, botID)
	session := createTogether(t, srv.URL, hostToken, body, http.StatusCreated)
	botStep(t, bot)
	togetherAction(t, srv.URL, hostToken, session.ID, "finish", "", http.StatusNoContent)

	botStep(t, bot)
	s := getTogether(t, srv.URL, hostToken, session.ID, http.StatusOK)
	if s.Status != "finished" || participantStatus(t, s, botID) != "finished" {
		t.Errorf("after the host finished: session %s, bot %q; want both finished", s.Status, participantStatus(t, s, botID))
	}
	if ids := libraryIDs(t, srv.URL, botToken); len(ids) != 0 {
		t.Errorf("bot library after the session: %v, want its copy gone", ids)
	}
}

// A bot that logged sets saves a log of them when the session finishes, so
// the host's post names it (#2701).
func TestTogetherBot_SavesALogSoPostsNameIt(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	hostID, hostToken := socialUser(t, pool)
	botID, _ := socialUser(t, pool)
	mutualFollow(t, pool, hostID, botID)
	store := db.NewTogetherStore(pool)
	bot := handlers.NewTogetherBot(store, db.NewWorkoutLogStore(pool), handlers.NewTogetherHub(store), botID)
	clock := &botClock{t: time.Now()}
	bot.SetClock(clock.Now)
	body := fmt.Sprintf(`{"workout_id":%q,"steps":%s,"invite_user_ids":[%q]}`,
		createNamedWorkout(t, srv.URL, hostToken, "Push Day"), botSteps, botID)
	session := createTogether(t, srv.URL, hostToken, body, http.StatusCreated)
	botStep(t, bot)
	togetherCall(t, srv.URL, hostToken, http.MethodPost, session.ID+"/start", "", http.StatusOK)
	botStep(t, bot)
	clock.Advance(3 * time.Second)
	botStep(t, bot)

	hostLog := postLog(t, srv.URL, hostToken, sessionLog(session.ID, 600, benchSet100lb))
	hostPost := createPost(t, srv.URL, hostToken, hostLog, "", http.StatusCreated)
	botStep(t, bot)

	s := getTogether(t, srv.URL, hostToken, session.ID, http.StatusOK)
	if participantStatus(t, s, botID) != "finished" {
		t.Fatalf("bot after the host's log: %q, want finished", participantStatus(t, s, botID))
	}
	var sets int
	var movement string
	if err := pool.QueryRow(context.Background(),
		`SELECT COUNT(sl.id), COALESCE(min(sl.movement_name), '') FROM workout_logs wl
		 LEFT JOIN set_logs sl ON sl.workout_log_id = wl.id
		 WHERE wl.created_by = $1 AND wl.together_session_id = $2`, botID, session.ID,
	).Scan(&sets, &movement); err != nil {
		t.Fatal(err)
	}
	if sets != 1 || movement != "Bench Press" {
		t.Errorf("bot's log: %d sets of %q, want its one Bench Press set", sets, movement)
	}
	if got := trainedWith(t, srv.URL, hostToken, hostPost.ID); fmt.Sprint(got) != fmt.Sprint([]string{botID}) {
		t.Errorf("host's post trained_with: %v, want the bot %s", got, botID)
	}
}

// Off, there is no bot: an invite to the partner stays an invite.
func TestTogetherBot_NothingWhenUnset(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	hostID, hostToken := socialUser(t, pool)
	botID, _ := socialUser(t, pool)
	mutualFollow(t, pool, hostID, botID)
	store := db.NewTogetherStore(pool)
	if bot := handlers.StartTogetherBot(context.Background(), store, db.NewWorkoutLogStore(pool), handlers.NewTogetherHub(store), ""); bot != nil {
		t.Fatal("StartTogetherBot with no user started a bot")
	}
	body := fmt.Sprintf(`{"workout_id":%q,"steps":%s,"invite_user_ids":[%q]}`,
		createNamedWorkout(t, srv.URL, hostToken, "Push Day"), botSteps, botID)
	session := createTogether(t, srv.URL, hostToken, body, http.StatusCreated)
	time.Sleep(1500 * time.Millisecond)
	if got := participantStatus(t, getTogether(t, srv.URL, hostToken, session.ID, http.StatusOK), botID); got != "invited" {
		t.Errorf("partner with the bot off: %q, want invited", got)
	}
}

// On, the running bot joins within a few seconds.
func TestTogetherBot_StartedBotJoinsWithinSeconds(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	truncateTogether(t, pool)
	hostID, hostToken := socialUser(t, pool)
	botID, _ := socialUser(t, pool)
	mutualFollow(t, pool, hostID, botID)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	store := db.NewTogetherStore(pool)
	if bot := handlers.StartTogetherBot(ctx, store, db.NewWorkoutLogStore(pool), handlers.NewTogetherHub(store), botID); bot == nil {
		t.Fatal("StartTogetherBot with a user started nothing")
	}
	body := fmt.Sprintf(`{"workout_id":%q,"steps":%s,"invite_user_ids":[%q]}`,
		createNamedWorkout(t, srv.URL, hostToken, "Push Day"), botSteps, botID)
	session := createTogether(t, srv.URL, hostToken, body, http.StatusCreated)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if participantStatus(t, getTogether(t, srv.URL, hostToken, session.ID, http.StatusOK), botID) == "joined" {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("the running bot did not join within 5 s")
}
