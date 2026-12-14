package db_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// fakeClock is the together store's clock in these tests: it moves only
// when told to.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type togetherFixture struct {
	t       *testing.T
	ctx     context.Context
	pool    *pgxpool.Pool
	clock   *fakeClock
	store   *db.TogetherStore
	hostID  string
	session db.TogetherSession
}

// newTogetherFixture opens a lobby with steps, hosted by a new user.
func newTogetherFixture(t *testing.T, steps ...db.TogetherStep) *togetherFixture {
	t.Helper()
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "together_set_bumps", "together_set_events", "together_participants", "together_sessions",
		"workouts", "user_profiles", "users")
	ctx := context.Background()
	f := &togetherFixture{t: t, ctx: ctx, pool: pool, clock: &fakeClock{t: time.Now().UTC().Truncate(time.Second)}}
	f.store = f.newStore()
	f.hostID = testutil.UserWithProfile(t, pool, "user")
	var workoutID string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, created_by) VALUES ('Push Day', $1) RETURNING id`, f.hostID).Scan(&workoutID); err != nil {
		t.Fatal(err)
	}
	session, err := f.store.Create(ctx, f.hostID, workoutID, steps, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.session = session
	return f
}

// newStore is a fresh store on the same clock, as after an API restart.
func (f *togetherFixture) newStore() *db.TogetherStore {
	s := db.NewTogetherStore(f.pool)
	s.SetClock(f.clock.Now)
	return s
}

func (f *togetherFixture) join() string {
	f.t.Helper()
	id := testutil.UserWithProfile(f.t, f.pool, "user")
	if _, _, err := f.store.JoinByCode(f.ctx, id, f.session.Code); err != nil {
		f.t.Fatalf("join: %v", err)
	}
	return id
}

func (f *togetherFixture) get(userID string) db.TogetherSession {
	f.t.Helper()
	s, err := f.store.Get(f.ctx, userID, f.session.ID)
	if err != nil {
		f.t.Fatalf("get: %v", err)
	}
	return s
}

func (f *togetherFixture) start() db.TogetherSession {
	f.t.Helper()
	s, err := f.store.Start(f.ctx, f.hostID, f.session.ID)
	if err != nil {
		f.t.Fatalf("start: %v", err)
	}
	return s
}

func (f *togetherFixture) log(userID string, step int) db.TogetherSession {
	f.t.Helper()
	s, err := f.store.RecordSet(f.ctx, userID, f.session.ID, db.TogetherSetInput{
		StepIndex: step, ExerciseName: ptr("Bench Press"), Weight: ptr(100.0), WeightUnit: ptr("kg"), Reps: ptr(5),
	})
	if err != nil {
		f.t.Fatalf("log step %d: %v", step, err)
	}
	return s
}

func wantPhase(t *testing.T, s db.TogetherSession, status string, step int, phase string) {
	t.Helper()
	if s.Status != status || s.StepIndex != step || s.Phase != phase {
		t.Fatalf("state %s step %d %s, want %s step %d %s", s.Status, s.StepIndex, s.Phase, status, step, phase)
	}
}

func wantEnds(t *testing.T, s db.TogetherSession, want time.Time) {
	t.Helper()
	if s.PhaseEndsAt == nil || !s.PhaseEndsAt.Equal(want) {
		t.Fatalf("phase_ends_at %v, want %v", s.PhaseEndsAt, want)
	}
}

var twoSteps = []db.TogetherStep{{Label: "Bench Press · Set 1", RestSeconds: 90}, {Label: "Bench Press · Set 2", RestSeconds: 60}}

func TestTogetherStore_StartAndAllLoggedStartsRest(t *testing.T) {
	f := newTogetherFixture(t, twoSteps...)
	joinerID := f.join()

	s := f.start()
	wantPhase(t, s, "active", 0, "work")
	if s.StartedAt == nil || s.PhaseEndsAt != nil || s.Version <= f.session.Version {
		t.Errorf("started: %+v, want an open work phase and a new version", s)
	}
	if _, err := f.store.Start(f.ctx, f.hostID, f.session.ID); !errors.Is(err, db.ErrTogetherState) {
		t.Errorf("starting twice: %v, want ErrTogetherState", err)
	}

	f.clock.Advance(20 * time.Second)
	s = f.log(f.hostID, 0)
	wantPhase(t, s, "active", 0, "work")
	for _, p := range s.Participants {
		if p.LoggedStep != (p.User.ID == f.hostID) {
			t.Errorf("participant %s logged_step %v", p.User.ID, p.LoggedStep)
		}
	}
	f.clock.Advance(5 * time.Second)
	s = f.log(joinerID, 0)
	wantPhase(t, s, "active", 0, "rest")
	wantEnds(t, s, f.clock.Now().Add(90*time.Second))
	if s.PhaseTotalSeconds == nil || *s.PhaseTotalSeconds != 90 {
		t.Errorf("rest total %v, want 90", s.PhaseTotalSeconds)
	}
	if len(s.RecentSets) != 2 || s.RecentSets[0].UserID != joinerID || s.RecentSets[0].ExerciseName == nil ||
		*s.RecentSets[0].ExerciseName != "Bench Press" || s.RecentSets[0].Weight == nil || *s.RecentSets[0].Weight != 100 {
		t.Errorf("recent sets: %+v, want the joiner's then the host's", s.RecentSets)
	}
}

func TestTogetherStore_UnseenParticipantDoesNotBlock(t *testing.T) {
	f := newTogetherFixture(t, twoSteps...)
	joinerID := f.join()
	f.start()

	// Seen 29 s ago: the joiner holds up the rest.
	f.clock.Advance(29 * time.Second)
	wantPhase(t, f.log(f.hostID, 0), "active", 0, "work")

	// Two seconds later they have not been seen for 31 s: the next read starts the rest.
	f.clock.Advance(2 * time.Second)
	s := f.get(f.hostID)
	wantPhase(t, s, "active", 0, "rest")
	wantEnds(t, s, f.clock.Now().Add(90*time.Second))

	// Being seen (a read) keeps someone in the count.
	f.clock.Advance(91 * time.Second)
	f.get(joinerID)
	wantPhase(t, f.log(f.hostID, 1), "active", 1, "work")
}

func TestTogetherStore_HostAdvanceSkipAndNonHost(t *testing.T) {
	f := newTogetherFixture(t, append(twoSteps, db.TogetherStep{Label: "Row", RestSeconds: 60})...)
	joinerID := f.join()
	if _, err := f.store.Advance(f.ctx, f.hostID, f.session.ID); !errors.Is(err, db.ErrTogetherState) {
		t.Errorf("advancing a lobby: %v, want ErrTogetherState", err)
	}
	if _, err := f.store.Start(f.ctx, joinerID, f.session.ID); !errors.Is(err, db.ErrTogetherNotHost) {
		t.Errorf("joiner starting: %v, want ErrTogetherNotHost", err)
	}
	f.start()
	for name, control := range map[string]func(context.Context, string, string) (db.TogetherSession, error){
		"advance": f.store.Advance, "skip": f.store.SkipStep, "pause": f.store.Pause, "resume": f.store.Resume,
	} {
		if _, err := control(f.ctx, joinerID, f.session.ID); !errors.Is(err, db.ErrTogetherNotHost) {
			t.Errorf("joiner %s: %v, want ErrTogetherNotHost", name, err)
		}
	}

	// The host starts the rest without waiting for anyone to log.
	f.clock.Advance(10 * time.Second)
	s, err := f.store.Advance(f.ctx, f.hostID, f.session.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantPhase(t, s, "active", 0, "rest")
	wantEnds(t, s, f.clock.Now().Add(90*time.Second))
	// ...and ends it early.
	s, _ = f.store.Advance(f.ctx, f.hostID, f.session.ID)
	wantPhase(t, s, "active", 1, "work")
	s, _ = f.store.SkipStep(f.ctx, f.hostID, f.session.ID)
	wantPhase(t, s, "active", 2, "work")
}

func TestTogetherStore_TimedStep(t *testing.T) {
	f := newTogetherFixture(t, db.TogetherStep{Label: "Plank", RestSeconds: 30, WorkSeconds: ptr(45)}, twoSteps[1])
	started := f.start()
	wantEnds(t, started, f.clock.Now().Add(45*time.Second))

	f.clock.Advance(50 * time.Second)
	s := f.get(f.hostID)
	wantPhase(t, s, "active", 0, "rest")
	wantEnds(t, s, started.StartedAt.Add(75*time.Second))

	f.clock.Advance(30 * time.Second)
	wantPhase(t, f.get(f.hostID), "active", 1, "work")
}

func TestTogetherStore_RestEndMovesStepAndLastStepFinishes(t *testing.T) {
	f := newTogetherFixture(t, twoSteps...)
	f.start()
	wantPhase(t, f.log(f.hostID, 0), "active", 0, "rest")
	f.clock.Advance(90 * time.Second)
	wantPhase(t, f.get(f.hostID), "active", 1, "work")
	wantPhase(t, f.log(f.hostID, 1), "active", 1, "rest")
	f.clock.Advance(61 * time.Second)
	s := f.get(f.hostID)
	if s.Status != "finished" || s.EndedAt == nil || s.PhaseEndsAt != nil {
		t.Errorf("after the last rest: %s ended %v, want finished", s.Status, s.EndedAt)
	}
	if _, err := f.store.RecordSet(f.ctx, f.hostID, f.session.ID, db.TogetherSetInput{StepIndex: 1, Skipped: true}); !errors.Is(err, db.ErrTogetherState) {
		t.Errorf("logging a finished session: %v, want ErrTogetherState", err)
	}
	// The participant can still finish with their log.
	if err := f.store.Finish(f.ctx, f.hostID, f.session.ID, nil); err != nil {
		t.Errorf("finishing after the clock finished: %v", err)
	}
}

func TestTogetherStore_PauseAndResumeKeepTheRemainingTime(t *testing.T) {
	f := newTogetherFixture(t, twoSteps...)
	f.start()
	f.log(f.hostID, 0)
	f.clock.Advance(30 * time.Second)
	s, err := f.store.Pause(f.ctx, f.hostID, f.session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s.PausedAt == nil || s.PhaseEndsAt != nil || s.PausedRemainingSeconds == nil || *s.PausedRemainingSeconds != 60 {
		t.Fatalf("paused: ends %v left %v, want 60 s left", s.PhaseEndsAt, s.PausedRemainingSeconds)
	}
	f.clock.Advance(10 * time.Minute)
	wantPhase(t, f.get(f.hostID), "active", 0, "rest")
	s, err = f.store.Resume(f.ctx, f.hostID, f.session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s.PausedAt != nil || s.PausedRemainingSeconds != nil {
		t.Errorf("resumed: %+v, want no pause", s)
	}
	wantEnds(t, s, f.clock.Now().Add(60*time.Second))
}

func TestTogetherStore_AdjustRest(t *testing.T) {
	f := newTogetherFixture(t, twoSteps...)
	joinerID := f.join()
	invitedID := testutil.UserWithProfile(t, f.pool, "user")
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO together_participants (session_id, user_id) VALUES ($1, $2)`, f.session.ID, invitedID); err != nil {
		t.Fatal(err)
	}
	f.start()
	if _, err := f.store.AdjustRest(f.ctx, joinerID, f.session.ID, 15); !errors.Is(err, db.ErrTogetherState) {
		t.Errorf("adjusting the work phase: %v, want ErrTogetherState", err)
	}
	s, _ := f.store.Advance(f.ctx, f.hostID, f.session.ID)
	end := *s.PhaseEndsAt

	s, err := f.store.AdjustRest(f.ctx, joinerID, f.session.ID, 15)
	if err != nil {
		t.Fatal(err)
	}
	wantEnds(t, s, end.Add(15*time.Second))
	s, _ = f.store.AdjustRest(f.ctx, f.hostID, f.session.ID, -15)
	wantEnds(t, s, end)
	if s.PhaseTotalSeconds == nil || *s.PhaseTotalSeconds != 90 {
		t.Errorf("rest total %v, want 90", s.PhaseTotalSeconds)
	}
	if _, err := f.store.AdjustRest(f.ctx, invitedID, f.session.ID, 15); !errors.Is(err, db.ErrTogetherNotHost) {
		t.Errorf("an invitee adjusting: %v, want ErrTogetherNotHost", err)
	}
}

func TestTogetherStore_HostHandOver(t *testing.T) {
	f := newTogetherFixture(t, twoSteps...)
	firstID := f.join()
	f.clock.Advance(time.Second)
	f.join()
	f.start()

	if err := f.store.Leave(f.ctx, f.hostID, f.session.ID); err != nil {
		t.Fatal(err)
	}
	s := f.get(firstID)
	if s.HostUserID != firstID {
		t.Fatalf("host after the host left: %s, want the longest-joined %s", s.HostUserID, firstID)
	}
	if _, err := f.store.Advance(f.ctx, f.hostID, f.session.ID); !errors.Is(err, db.ErrTogetherNotHost) {
		t.Errorf("the old host advancing: %v, want ErrTogetherNotHost", err)
	}
	s, err := f.store.Advance(f.ctx, firstID, f.session.ID)
	if err != nil {
		t.Fatalf("the new host advancing: %v", err)
	}
	wantPhase(t, s, "active", 0, "rest")
}

// Nothing lives outside the database: a fresh store, as after a restart,
// applies what came due while nothing was running.
func TestTogetherStore_StateSurvivesARestart(t *testing.T) {
	f := newTogetherFixture(t, twoSteps...)
	f.start()
	f.log(f.hostID, 0)
	before := f.get(f.hostID)

	f.clock.Advance(100 * time.Second)
	restarted := f.newStore()
	s, err := restarted.State(f.ctx, f.session.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantPhase(t, s, "active", 1, "work")
	if s.Version <= before.Version || s.MyWorkoutID != nil {
		t.Errorf("shared state: version %d my_workout_id %v, want past %d and no viewer", s.Version, s.MyWorkoutID, before.Version)
	}
	// Reading again changes nothing.
	again, _ := restarted.State(f.ctx, f.session.ID)
	if again.Version != s.Version {
		t.Errorf("a second read moved the version %d → %d", s.Version, again.Version)
	}
}

func TestTogetherStore_RecordSet(t *testing.T) {
	f := newTogetherFixture(t, twoSteps...)
	joinerID := f.join()
	outsiderID := testutil.UserWithProfile(t, f.pool, "user")
	if _, err := f.store.RecordSet(f.ctx, f.hostID, f.session.ID, db.TogetherSetInput{StepIndex: 0, Skipped: true}); !errors.Is(err, db.ErrTogetherState) {
		t.Errorf("logging in the lobby: %v, want ErrTogetherState", err)
	}
	f.start()
	if _, err := f.store.RecordSet(f.ctx, f.hostID, f.session.ID, db.TogetherSetInput{StepIndex: 1, Skipped: true}); !errors.Is(err, db.ErrTogetherStep) {
		t.Errorf("logging a step not reached: %v, want ErrTogetherStep", err)
	}
	if _, err := f.store.RecordSet(f.ctx, outsiderID, f.session.ID, db.TogetherSetInput{StepIndex: 0, Skipped: true}); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("an outsider logging: %v, want pgx.ErrNoRows", err)
	}
	f.log(joinerID, 0)
	// Logging again replaces; a skip counts as logged.
	s, err := f.store.RecordSet(f.ctx, joinerID, f.session.ID, db.TogetherSetInput{StepIndex: 0, Skipped: true, ExerciseName: ptr("ignored")})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.RecentSets) != 1 || !s.RecentSets[0].Skipped || s.RecentSets[0].ExerciseName != nil {
		t.Errorf("recent sets after a re-log: %+v, want one skip", s.RecentSets)
	}
	wantPhase(t, s, "active", 0, "work")
	wantPhase(t, f.log(f.hostID, 0), "active", 0, "rest")
}

func TestTogetherStore_Bump(t *testing.T) {
	f := newTogetherFixture(t, twoSteps...)
	joinerID := f.join()
	f.start()
	s := f.log(f.hostID, 0)
	setID := s.RecentSets[0].ID

	if _, err := f.store.Bump(f.ctx, f.hostID, f.session.ID, setID); !errors.Is(err, db.ErrTogetherOwnSet) {
		t.Errorf("bumping one's own set: %v, want ErrTogetherOwnSet", err)
	}
	if _, err := f.store.Bump(f.ctx, joinerID, f.session.ID, "00000000-0000-0000-0000-000000000001"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("bumping an unknown set: %v, want pgx.ErrNoRows", err)
	}
	s, err := f.store.Bump(f.ctx, joinerID, f.session.ID, setID)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.RecentSets[0].BumpedBy; len(got) != 1 || got[0] != joinerID {
		t.Errorf("bumped_by %v, want the joiner", got)
	}
	again, _ := f.store.Bump(f.ctx, joinerID, f.session.ID, setID)
	if again.Version != s.Version || len(again.RecentSets[0].BumpedBy) != 1 {
		t.Errorf("a second bump: version %d → %d, %v; want no change", s.Version, again.Version, again.RecentSets[0].BumpedBy)
	}
}
