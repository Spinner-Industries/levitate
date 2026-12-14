package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Deloads (ADR 031 Task 17): a week of fewer working sets the engine offers
// when a fatigue signal fires. Each row records the signal, the start and end,
// and whether the user accepted or dismissed it.

const (
	DeloadAccepted  = "accepted"
	DeloadDismissed = "dismissed"

	// Statuses derived from the disposition and the dates.
	DeloadStatusOffered   = "offered"
	DeloadStatusActive    = "active"
	DeloadStatusDismissed = "dismissed"
	DeloadStatusCompleted = "completed"
	DeloadStatusExpired   = "expired"
)

var (
	ErrDeloadTooSoon = errors.New("a deload was offered too recently")
	ErrDeloadDecided = errors.New("this deload was already accepted, dismissed or has ended")
)

type Deload struct {
	ID               string     `json:"id"`
	UserID           string     `json:"user_id"`
	Signal           string     `json:"signal"`
	Reason           string     `json:"reason"`
	ReductionPercent int        `json:"reduction_percent"`
	StartsAt         time.Time  `json:"starts_at"`
	EndsAt           time.Time  `json:"ends_at"`
	Disposition      *string    `json:"disposition"`
	DecidedAt        *time.Time `json:"decided_at"`
	CreatedAt        time.Time  `json:"created_at"`
	Status           string     `json:"status"`
}

// StatusAt derives where the deload stands at now: an unanswered offer
// expires at its end, and an accepted one completes there.
func (d Deload) StatusAt(now time.Time) string {
	ended := !now.Before(d.EndsAt)
	switch {
	case d.Disposition == nil && ended:
		return DeloadStatusExpired
	case d.Disposition == nil:
		return DeloadStatusOffered
	case *d.Disposition == DeloadDismissed:
		return DeloadStatusDismissed
	case ended:
		return DeloadStatusCompleted
	}
	return DeloadStatusActive
}

type DeloadStore struct {
	pool *pgxpool.Pool
}

func NewDeloadStore(pool *pgxpool.Pool) *DeloadStore {
	return &DeloadStore{pool: pool}
}

const deloadCols = `id, user_id, signal, reason, reduction_percent, starts_at, ends_at, disposition, decided_at, created_at`

func scanDeload(row pgx.Row, now time.Time) (Deload, error) {
	var d Deload
	err := row.Scan(&d.ID, &d.UserID, &d.Signal, &d.Reason, &d.ReductionPercent, &d.StartsAt, &d.EndsAt,
		&d.Disposition, &d.DecidedAt, &d.CreatedAt)
	d.Status = d.StatusAt(now)
	return d, err
}

// List returns the user's deloads, newest first.
func (s *DeloadStore) List(ctx context.Context, userID string, now time.Time) ([]Deload, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+deloadCols+` FROM deloads WHERE user_id = $1 ORDER BY starts_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Deload{}
	for rows.Next() {
		d, err := scanDeload(rows, now)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Latest returns the user's most recently started deload, or pgx.ErrNoRows.
func (s *DeloadStore) Latest(ctx context.Context, userID string, now time.Time) (Deload, error) {
	return scanDeload(s.pool.QueryRow(ctx,
		`SELECT `+deloadCols+` FROM deloads WHERE user_id = $1 ORDER BY starts_at DESC LIMIT 1`, userID), now)
}

// Offer records a new deload offer starting at startsAt, unless another
// started less than minInterval before it (ErrDeloadTooSoon). A per-user
// advisory lock serializes concurrent offers, which NOT EXISTS alone does not
// under READ COMMITTED.
func (s *DeloadStore) Offer(ctx context.Context, userID, signal, reason string, reductionPercent int,
	startsAt, endsAt time.Time, minInterval time.Duration) (Deload, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Deload{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('deload_offer:' || $1::text))`, userID); err != nil {
		return Deload{}, err
	}
	d, err := scanDeload(tx.QueryRow(ctx,
		`INSERT INTO deloads (user_id, signal, reason, reduction_percent, starts_at, ends_at)
		 SELECT $1::uuid, $2::text, $3::text, $4::int, $5::timestamptz, $6::timestamptz
		 WHERE NOT EXISTS (SELECT 1 FROM deloads WHERE user_id = $1::uuid AND starts_at > $7::timestamptz)
		 RETURNING `+deloadCols,
		userID, signal, reason, reductionPercent, startsAt, endsAt, startsAt.Add(-minInterval)), startsAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Deload{}, ErrDeloadTooSoon
	}
	if err != nil {
		return Deload{}, err
	}
	return d, tx.Commit(ctx)
}

// Decide records the user's answer to an open offer. It returns pgx.ErrNoRows
// when the deload is not the user's, and ErrDeloadDecided when it was already
// answered or has ended.
func (s *DeloadStore) Decide(ctx context.Context, id, userID, disposition string, now time.Time) (Deload, error) {
	d, err := scanDeload(s.pool.QueryRow(ctx,
		`UPDATE deloads SET disposition = $3, decided_at = $4
		 WHERE id = $1 AND user_id = $2 AND disposition IS NULL AND ends_at > $4
		 RETURNING `+deloadCols,
		id, userID, disposition, now), now)
	if !errors.Is(err, pgx.ErrNoRows) {
		return d, err
	}
	var exists bool
	if err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM deloads WHERE id = $1 AND user_id = $2)`, id, userID,
	).Scan(&exists); err != nil {
		return Deload{}, err
	}
	if exists {
		return Deload{}, ErrDeloadDecided
	}
	return Deload{}, pgx.ErrNoRows
}

// AddWorkout records that the deload cut workoutID, the version before the cut.
func (s *DeloadStore) AddWorkout(ctx context.Context, deloadID, workoutID string) error {
	return addDeloadWorkout(ctx, s.pool, deloadID, workoutID)
}

func addDeloadWorkout(ctx context.Context, q execer, deloadID, workoutID string) error {
	_, err := q.Exec(ctx,
		`INSERT INTO deload_workouts (deload_id, workout_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		deloadID, workoutID)
	return err
}

// DeloadWorkout is a workout an ended deload cut and has not yet restored.
type DeloadWorkout struct {
	DeloadID  string
	WorkoutID string
	EndsAt    time.Time
}

// PendingRestores lists the user's cut workouts whose deload has ended.
func (s *DeloadStore) PendingRestores(ctx context.Context, userID string, now time.Time) ([]DeloadWorkout, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT dw.deload_id, dw.workout_id, d.ends_at
		 FROM deload_workouts dw JOIN deloads d ON d.id = dw.deload_id
		 WHERE d.user_id = $1 AND d.ends_at <= $2 AND dw.restored_at IS NULL
		 ORDER BY d.ends_at`, userID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DeloadWorkout
	for rows.Next() {
		var w DeloadWorkout
		if err := rows.Scan(&w.DeloadID, &w.WorkoutID, &w.EndsAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *DeloadStore) MarkRestored(ctx context.Context, deloadID, workoutID string, now time.Time) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE deload_workouts SET restored_at = $3 WHERE deload_id = $1 AND workout_id = $2`,
		deloadID, workoutID, now)
	return err
}

// SessionLoads returns the derived session load of every session the user
// logged in [from, to) with session effort recorded.
func (s *WorkoutLogStore) SessionLoads(ctx context.Context, userID string, from, to time.Time) ([]SessionLoadAt, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT date, session_rpe, duration_seconds FROM workout_logs
		 WHERE created_by = $1 AND date >= $2 AND date < $3 AND session_rpe IS NOT NULL`,
		userID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SessionLoadAt
	for rows.Next() {
		var at time.Time
		var rpe *int
		var duration int
		if err := rows.Scan(&at, &rpe, &duration); err != nil {
			return nil, err
		}
		out = append(out, SessionLoadAt{Date: at, Load: *SessionLoad(rpe, duration)})
	}
	return out, rows.Err()
}

type SessionLoadAt struct {
	Date time.Time
	Load float64
}

// MovementSession is one session of a movement: its final working set and
// whether any set of it recorded form_breakdown. Rank counts sessions that
// have a working set, newest first, and is nil outside the requested newest.
type MovementSession struct {
	MovementKey   string
	Name          string
	WorkoutLogID  string
	Date          time.Time
	Rank          *int
	Reps          *int
	RIR           *int
	TargetRepsLo  *int
	TargetRirLo   *int
	FormBreakdown bool
}

// DeloadSessions returns, for every movement in workoutLogID, its newest
// `sessions` sessions with a working set plus every session recording
// form_breakdown, newest first within each movement. A movement is matched by
// movement_id when there is one, otherwise by exercise (or logged movement)
// name. Unilateral sets read their harder side: fewer reps, less in reserve.
func (s *WorkoutLogStore) DeloadSessions(ctx context.Context, userID, workoutLogID string, sessions int) ([]MovementSession, error) {
	rows, err := s.pool.Query(ctx,
		`WITH keyed AS (
		     SELECT wl.id AS log_id, wl.date, wl.created_at, sl.set_number,
		            (sl.set_type IS NULL OR sl.set_type = 'working') AS working,
		            COALESCE(sl.termination_reason = 'form_breakdown', false) AS form_breakdown,
		            COALESCE('movement:' || we.movement_id::text,
		                     'name:' || LOWER(BTRIM(COALESCE(NULLIF(BTRIM(we.exercise_name), ''), sl.movement_name)))) AS movement_key,
		            BTRIM(COALESCE(NULLIF(BTRIM(we.exercise_name), ''), sl.movement_name)) AS name,
		            CASE WHEN sl.reps IS NULL THEN sl.reps_right
		                 WHEN sl.reps_right IS NULL THEN sl.reps
		                 ELSE LEAST(sl.reps, sl.reps_right) END AS reps,
		            CASE WHEN sl.rir IS NULL THEN sl.rir_right
		                 WHEN sl.rir_right IS NULL THEN sl.rir
		                 ELSE LEAST(sl.rir, sl.rir_right) END AS rir,
		            sl.target_reps_lo, sl.target_rir_lo
		     FROM set_logs sl
		     JOIN workout_logs wl ON wl.id = sl.workout_log_id
		     LEFT JOIN workout_exercises we ON we.id = sl.exercise_id
		     WHERE wl.created_by = $1
		 ),
		 movement_sessions AS (
		     SELECT log_id, movement_key, MIN(date) AS date, MIN(created_at) AS created_at,
		            MIN(name) AS name, BOOL_OR(form_breakdown) AS form_breakdown
		     FROM keyed
		     WHERE movement_key IN (SELECT movement_key FROM keyed WHERE log_id = $2)
		     GROUP BY log_id, movement_key
		 ),
		 finals AS (
		     SELECT DISTINCT ON (log_id, movement_key)
		            log_id, movement_key, reps, rir, target_reps_lo, target_rir_lo
		     FROM keyed WHERE working
		     ORDER BY log_id, movement_key, set_number DESC
		 ),
		 ranked AS (
		     SELECT ms.*, f.log_id IS NOT NULL AS has_final, f.reps, f.rir, f.target_reps_lo, f.target_rir_lo,
		            ROW_NUMBER() OVER (PARTITION BY ms.movement_key, f.log_id IS NULL
		                               ORDER BY ms.date DESC, ms.created_at DESC) AS rn
		     FROM movement_sessions ms
		     LEFT JOIN finals f ON f.log_id = ms.log_id AND f.movement_key = ms.movement_key
		 )
		 SELECT movement_key, name, log_id, date, CASE WHEN has_final AND rn <= $3 THEN rn END,
		        reps, rir, target_reps_lo, target_rir_lo, form_breakdown
		 FROM ranked
		 WHERE (has_final AND rn <= $3) OR form_breakdown
		 ORDER BY movement_key, date DESC, created_at DESC`,
		userID, workoutLogID, sessions)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MovementSession
	for rows.Next() {
		var m MovementSession
		var rank *int64
		if err := rows.Scan(&m.MovementKey, &m.Name, &m.WorkoutLogID, &m.Date, &rank,
			&m.Reps, &m.RIR, &m.TargetRepsLo, &m.TargetRirLo, &m.FormBreakdown); err != nil {
			return nil, err
		}
		if rank != nil {
			r := int(*rank)
			m.Rank = &r
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// LatestAdaptiveWorkoutIDs returns the newest version of each of the user's
// workouts the engine may write to.
func (s *WorkoutStore) LatestAdaptiveWorkoutIDs(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT w.id FROM workouts w
		 WHERE w.created_by = $1 AND w.deleted_at IS NULL AND w.adaptive_enabled
		   AND w.workout_type <> 'professional'
		   AND NOT EXISTS (SELECT 1 FROM workouts n
		                   WHERE n.root_id = w.root_id AND n.created_by = w.created_by
		                     AND n.version > w.version AND n.deleted_at IS NULL)
		 ORDER BY w.created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
