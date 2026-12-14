package db

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
)

// The shared clock of a together session (ADR 063). The server owns the
// step and the phase's absolute end time; phones render from them. Time
// transitions are applied whenever the session is read or changed, so
// nothing depends on a timer having fired.

const (
	// TogetherSeenWindow is how recently a participant must have been seen
	// (a stream, a poll or a request) to hold up the rest.
	TogetherSeenWindow = 30 * time.Second
	// TogetherRestAdjustSeconds is the one step a rest can be moved by.
	TogetherRestAdjustSeconds = 15
	// togetherRecentSets is how many set events the state document carries.
	togetherRecentSets = 20
)

var (
	// ErrTogetherNotHost refuses a host control to anyone else.
	ErrTogetherNotHost = errors.New("only the host can do that")
	// ErrTogetherState refuses an action the session is not at a point for:
	// starting a session already started, moving a rest outside a rest.
	ErrTogetherState = errors.New("the session is not at a point where that can happen")
	// ErrTogetherStep refuses a set for a step the session has not reached.
	ErrTogetherStep = errors.New("step_index is not a step the session has reached")
	// ErrTogetherOwnSet refuses a fist bump on one's own set.
	ErrTogetherOwnSet = errors.New("you cannot fist-bump your own set")
)

// TogetherSetInput is one person logging, or skipping, one step.
type TogetherSetInput struct {
	StepIndex    int
	ExerciseName *string
	Weight       *float64
	WeightUnit   *string
	Reps         *int
	IsPR         bool
	Skipped      bool
}

// TogetherSetEvent is a logged step as the state document carries it, with
// who has fist-bumped it.
type TogetherSetEvent struct {
	ID           string    `json:"id"`
	UserID       string    `json:"user_id"`
	StepIndex    int       `json:"step_index"`
	ExerciseName *string   `json:"exercise_name"`
	Weight       *float64  `json:"weight"`
	WeightUnit   *string   `json:"weight_unit"`
	Reps         *int      `json:"reps"`
	IsPR         bool      `json:"is_pr"`
	Skipped      bool      `json:"skipped"`
	CreatedAt    time.Time `json:"created_at"`
	BumpedBy     []string  `json:"bumped_by"`
}

// togetherClock is the part of a session the clock moves.
type togetherClock struct {
	Status                 string
	HostUserID             string
	StepIndex              int
	Phase                  string
	PhaseEndsAt            *time.Time
	PhaseTotalSeconds      *int
	PausedRemainingSeconds *int
	PausedAt               *time.Time
	StartedAt              *time.Time
	EndedAt                *time.Time
	Steps                  []TogetherStep `json:"-"`
}

func (c *togetherClock) snapshot() string {
	b, _ := json.Marshal(c)
	return string(b)
}

func seconds(n int) time.Duration { return time.Duration(n) * time.Second }

func (c *togetherClock) running() bool { return c.Status == "active" && c.PausedAt == nil }

// enterWork opens step i's work phase at at: open-ended, or ending after
// work_seconds for a timed step.
func (c *togetherClock) enterWork(i int, at time.Time) {
	c.StepIndex, c.Phase = i, "work"
	c.PhaseEndsAt, c.PhaseTotalSeconds = nil, nil
	if w := c.Steps[i].WorkSeconds; w != nil {
		end, total := at.Add(seconds(*w)), *w
		c.PhaseEndsAt, c.PhaseTotalSeconds = &end, &total
	}
}

// enterRest starts the current step's rest at at.
func (c *togetherClock) enterRest(at time.Time) {
	rest := c.Steps[c.StepIndex].RestSeconds
	end := at.Add(seconds(rest))
	c.Phase, c.PhaseEndsAt, c.PhaseTotalSeconds = "rest", &end, &rest
}

// nextStep opens the next step's work phase at at, or finishes the session
// after the last step.
func (c *togetherClock) nextStep(at time.Time) {
	c.PausedAt, c.PausedRemainingSeconds = nil, nil
	if c.StepIndex+1 >= len(c.Steps) {
		c.Status, c.EndedAt = "finished", &at
		c.PhaseEndsAt, c.PhaseTotalSeconds = nil, nil
		return
	}
	c.enterWork(c.StepIndex+1, at)
}

// settle applies everything that has happened by now: a phase whose end has
// passed moves on from the moment it ended, so a late read lands exactly
// where a timer would have; and a work phase becomes a rest once allLogged
// says everyone seen lately has logged the step.
func (c *togetherClock) settle(now time.Time, allLogged func(step int) (bool, error)) error {
	for range 2*len(c.Steps) + 2 {
		if !c.running() {
			return nil
		}
		if c.PhaseEndsAt != nil && !now.Before(*c.PhaseEndsAt) {
			at := *c.PhaseEndsAt
			if c.Phase == "work" {
				c.enterRest(at)
			} else {
				c.nextStep(at)
			}
			continue
		}
		if c.Phase == "work" && allLogged != nil {
			done, err := allLogged(c.StepIndex)
			if err != nil {
				return err
			}
			if done {
				c.enterRest(now)
				continue
			}
		}
		return nil
	}
	return nil
}

func (c *togetherClock) start(now time.Time) error {
	if c.Status != "lobby" || len(c.Steps) == 0 {
		return ErrTogetherState
	}
	c.Status, c.StartedAt = "active", &now
	c.enterWork(0, now)
	return nil
}

// advance starts the rest without waiting, or ends the rest.
func (c *togetherClock) advance(now time.Time) error {
	if c.Status != "active" {
		return ErrTogetherState
	}
	c.PausedAt, c.PausedRemainingSeconds = nil, nil
	if c.Phase == "work" {
		c.enterRest(now)
	} else {
		c.nextStep(now)
	}
	return nil
}

// skipStep moves straight to the next step's work, with no rest.
func (c *togetherClock) skipStep(now time.Time) error {
	if c.Status != "active" {
		return ErrTogetherState
	}
	c.nextStep(now)
	return nil
}

// pause stops the clock, keeping a timed phase's remaining whole seconds.
func (c *togetherClock) pause(now time.Time) error {
	if c.Status != "active" {
		return ErrTogetherState
	}
	if c.PausedAt != nil {
		return nil
	}
	c.PausedAt = &now
	if c.PhaseEndsAt != nil {
		left := max(0, int(math.Ceil(c.PhaseEndsAt.Sub(now).Seconds())))
		c.PausedRemainingSeconds, c.PhaseEndsAt = &left, nil
	}
	return nil
}

// resume restarts the clock with the time that was left.
func (c *togetherClock) resume(now time.Time) error {
	if c.Status != "active" {
		return ErrTogetherState
	}
	if c.PausedAt == nil {
		return nil
	}
	if c.PausedRemainingSeconds != nil {
		end := now.Add(seconds(*c.PausedRemainingSeconds))
		c.PhaseEndsAt = &end
	}
	c.PausedAt, c.PausedRemainingSeconds = nil, nil
	return nil
}

// adjustRest moves the rest's end by delta seconds, never before now.
func (c *togetherClock) adjustRest(now time.Time, delta int) error {
	if c.Status != "active" || c.Phase != "rest" {
		return ErrTogetherState
	}
	if c.PausedRemainingSeconds != nil {
		left := max(0, *c.PausedRemainingSeconds+delta)
		c.PausedRemainingSeconds = &left
	} else if c.PhaseEndsAt != nil {
		end := c.PhaseEndsAt.Add(seconds(delta))
		if end.Before(now) {
			end = now
		}
		c.PhaseEndsAt = &end
	}
	if c.PhaseTotalSeconds != nil {
		total := max(0, *c.PhaseTotalSeconds+delta)
		c.PhaseTotalSeconds = &total
	}
	return nil
}

// togetherAction changes a locked session for userID, whose participant
// status is member. It reports whether it changed anything besides the
// clock (a set event, a bump), which also moves the version.
type togetherAction func(tx pgx.Tx, c *togetherClock, member string, now time.Time) (bool, error)

// mutate locks session id, applies what time and the group have done, then
// act (nil to only read), and settles again; any change moves the version.
// With a userID the session must have them as a participant (else
// pgx.ErrNoRows), the read counts as them being seen, and the document is
// as they see it. Without one it is the shared document.
func (s *TogetherStore) mutate(ctx context.Context, sessionID, userID string, act togetherAction) (TogetherSession, error) {
	now := s.now()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return TogetherSession{}, err
	}
	defer tx.Rollback(ctx)

	if err := abandonStale(ctx, tx, now); err != nil {
		return TogetherSession{}, err
	}
	var viewer any
	if userID != "" {
		viewer = userID
	}
	var c togetherClock
	var steps []byte
	var member *string
	if err := tx.QueryRow(ctx,
		`SELECT s.status, s.host_user_id, s.step_index, s.phase, s.phase_ends_at, s.phase_total_seconds,
		        s.paused_remaining_seconds, s.paused_at, s.started_at, s.ended_at, s.steps,
		        (SELECT p.status FROM together_participants p WHERE p.session_id = s.id AND p.user_id = $2::uuid)
		 FROM together_sessions s WHERE s.id = $1 FOR UPDATE OF s`,
		sessionID, viewer,
	).Scan(&c.Status, &c.HostUserID, &c.StepIndex, &c.Phase, &c.PhaseEndsAt, &c.PhaseTotalSeconds,
		&c.PausedRemainingSeconds, &c.PausedAt, &c.StartedAt, &c.EndedAt, &steps, &member); err != nil {
		return TogetherSession{}, err
	}
	if userID != "" && member == nil {
		return TogetherSession{}, pgx.ErrNoRows
	}
	if err := json.Unmarshal(steps, &c.Steps); err != nil {
		return TogetherSession{}, err
	}
	status := ""
	if member != nil {
		status = *member
	}
	if status == "joined" && (c.Status == "lobby" || c.Status == "active") {
		if _, err := tx.Exec(ctx,
			`UPDATE together_participants SET last_seen_at = $3 WHERE session_id = $1 AND user_id = $2`,
			sessionID, userID, now,
		); err != nil {
			return TogetherSession{}, err
		}
	}

	allLogged := func(step int) (bool, error) {
		var done bool
		err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM together_set_events e WHERE e.session_id = $1 AND e.step_index = $2)
			    AND NOT EXISTS (
			        SELECT 1 FROM together_participants p
			        WHERE p.session_id = $1 AND p.status = 'joined' AND p.last_seen_at >= $3
			          AND NOT EXISTS (SELECT 1 FROM together_set_events e
			                          WHERE e.session_id = $1 AND e.step_index = $2 AND e.user_id = p.user_id))`,
			sessionID, step, now.Add(-TogetherSeenWindow),
		).Scan(&done)
		return done, err
	}
	before := c.snapshot()
	if err := c.settle(now, allLogged); err != nil {
		return TogetherSession{}, err
	}
	touched := false
	if act != nil {
		if touched, err = act(tx, &c, status, now); err != nil {
			return TogetherSession{}, err
		}
		if err := c.settle(now, allLogged); err != nil {
			return TogetherSession{}, err
		}
	}
	if touched || c.snapshot() != before {
		if _, err := tx.Exec(ctx,
			`UPDATE together_sessions
			 SET status = $2, step_index = $3, phase = $4, phase_ends_at = $5, phase_total_seconds = $6,
			     paused_remaining_seconds = $7, paused_at = $8, started_at = $9, ended_at = $10,
			     version = version + 1
			 WHERE id = $1`,
			sessionID, c.Status, c.StepIndex, c.Phase, c.PhaseEndsAt, c.PhaseTotalSeconds,
			c.PausedRemainingSeconds, c.PausedAt, c.StartedAt, c.EndedAt,
		); err != nil {
			return TogetherSession{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return TogetherSession{}, err
	}
	return s.load(ctx, sessionID, userID)
}

// host runs a host control: anyone else is ErrTogetherNotHost.
func (s *TogetherStore) host(ctx context.Context, userID, sessionID string, control func(c *togetherClock, now time.Time) error) (TogetherSession, error) {
	return s.mutate(ctx, sessionID, userID, func(_ pgx.Tx, c *togetherClock, _ string, now time.Time) (bool, error) {
		if c.HostUserID != userID {
			return false, ErrTogetherNotHost
		}
		return false, control(c, now)
	})
}

// Get returns session id as userID, a participant, sees it, with every
// transition due by now applied, and counts the read as userID being seen.
// A session userID has no place in is pgx.ErrNoRows.
func (s *TogetherStore) Get(ctx context.Context, userID, sessionID string) (TogetherSession, error) {
	return s.mutate(ctx, sessionID, userID, nil)
}

// State returns session id's shared state document (no viewer), with every
// transition due by now applied. The hub calls it when a phase ends.
func (s *TogetherStore) State(ctx context.Context, sessionID string) (TogetherSession, error) {
	return s.mutate(ctx, sessionID, "", nil)
}

// Start moves a lobby to step 0's work phase. Host only.
func (s *TogetherStore) Start(ctx context.Context, userID, sessionID string) (TogetherSession, error) {
	return s.host(ctx, userID, sessionID, (*togetherClock).start)
}

// Advance starts the rest without waiting for everyone, or ends the rest.
// Host only.
func (s *TogetherStore) Advance(ctx context.Context, userID, sessionID string) (TogetherSession, error) {
	return s.host(ctx, userID, sessionID, (*togetherClock).advance)
}

// SkipStep moves to the next step with no rest. Host only.
func (s *TogetherStore) SkipStep(ctx context.Context, userID, sessionID string) (TogetherSession, error) {
	return s.host(ctx, userID, sessionID, (*togetherClock).skipStep)
}

// Pause stops the clock, keeping the time left. Host only.
func (s *TogetherStore) Pause(ctx context.Context, userID, sessionID string) (TogetherSession, error) {
	return s.host(ctx, userID, sessionID, (*togetherClock).pause)
}

// Resume restarts the clock with the time left at the pause. Host only.
func (s *TogetherStore) Resume(ctx context.Context, userID, sessionID string) (TogetherSession, error) {
	return s.host(ctx, userID, sessionID, (*togetherClock).resume)
}

// AdjustRest moves the current rest's end by delta seconds (the caller has
// checked it is ±15). Any joined participant; others are ErrTogetherNotHost.
func (s *TogetherStore) AdjustRest(ctx context.Context, userID, sessionID string, delta int) (TogetherSession, error) {
	return s.mutate(ctx, sessionID, userID, func(_ pgx.Tx, c *togetherClock, member string, now time.Time) (bool, error) {
		if member != "joined" {
			return false, ErrTogetherNotHost
		}
		return false, c.adjustRest(now, delta)
	})
}

// RecordSet records userID's set (or skip) for a step the active session
// has reached, replacing one they logged for it before. Once everyone seen
// in the last 30 seconds has logged the current step, its rest starts. A
// session that is not active is ErrTogetherState; a step it has not reached
// is ErrTogetherStep; someone not joined is ErrTogetherNotHost.
func (s *TogetherStore) RecordSet(ctx context.Context, userID, sessionID string, in TogetherSetInput) (TogetherSession, error) {
	return s.mutate(ctx, sessionID, userID, func(tx pgx.Tx, c *togetherClock, member string, now time.Time) (bool, error) {
		if member != "joined" {
			return false, ErrTogetherNotHost
		}
		if c.Status != "active" {
			return false, ErrTogetherState
		}
		if in.StepIndex < 0 || in.StepIndex > c.StepIndex {
			return false, ErrTogetherStep
		}
		if in.Skipped {
			in.ExerciseName, in.Weight, in.WeightUnit, in.Reps, in.IsPR = nil, nil, nil, nil, false
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO together_set_events
			     (session_id, user_id, step_index, exercise_name, weight, weight_unit, reps, is_pr, skipped, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			 ON CONFLICT (session_id, step_index, user_id) DO UPDATE
			   SET exercise_name = EXCLUDED.exercise_name, weight = EXCLUDED.weight,
			       weight_unit = EXCLUDED.weight_unit, reps = EXCLUDED.reps, is_pr = EXCLUDED.is_pr,
			       skipped = EXCLUDED.skipped, created_at = EXCLUDED.created_at`,
			sessionID, userID, in.StepIndex, in.ExerciseName, in.Weight, in.WeightUnit, in.Reps, in.IsPR, in.Skipped, now,
		)
		return err == nil, err
	})
}

// Bump adds userID's fist bump to set event setID in the session, once. A
// set not in the session is pgx.ErrNoRows; one's own set is
// ErrTogetherOwnSet; someone who never joined is ErrTogetherNotHost.
func (s *TogetherStore) Bump(ctx context.Context, userID, sessionID, setID string) (TogetherSession, error) {
	return s.mutate(ctx, sessionID, userID, func(tx pgx.Tx, _ *togetherClock, member string, now time.Time) (bool, error) {
		if member != "joined" && member != "finished" {
			return false, ErrTogetherNotHost
		}
		var author string
		if err := tx.QueryRow(ctx,
			`SELECT user_id FROM together_set_events WHERE id = $1 AND session_id = $2`, setID, sessionID,
		).Scan(&author); err != nil {
			return false, err
		}
		if author == userID {
			return false, ErrTogetherOwnSet
		}
		tag, err := tx.Exec(ctx,
			`INSERT INTO together_set_bumps (set_event_id, user_id, created_at) VALUES ($1, $2, $3)
			 ON CONFLICT DO NOTHING`,
			setID, userID, now,
		)
		if err != nil {
			return false, err
		}
		return tag.RowsAffected() > 0, nil
	})
}
