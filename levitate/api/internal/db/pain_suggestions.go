package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Pain-triggered substitution suggestions (ADR 031 Task 19). A suggestion is
// only ever shown; nothing here writes to a workout.

var ErrPainSuggestionOpen = errors.New("a suggestion for this movement is already open")

type PainSuggestion struct {
	ID                   string     `json:"id"`
	UserID               string     `json:"user_id"`
	MovementKey          string     `json:"movement_key"`
	ExerciseName         string     `json:"exercise_name"`
	SubstituteMovementID *string    `json:"substitute_movement_id"`
	SubstituteName       *string    `json:"substitute_name"`
	Message              string     `json:"message"`
	CreatedAt            time.Time  `json:"created_at"`
	DismissedAt          *time.Time `json:"dismissed_at"`
	AcceptedAt           *time.Time `json:"accepted_at"`
}

type PainSuggestionStore struct {
	pool *pgxpool.Pool
}

func NewPainSuggestionStore(pool *pgxpool.Pool) *PainSuggestionStore {
	return &PainSuggestionStore{pool: pool}
}

const painSuggestionCols = `id, user_id, movement_key, exercise_name, substitute_movement_id, substitute_name, message, created_at, dismissed_at, accepted_at`

func scanPainSuggestion(row pgx.Row) (PainSuggestion, error) {
	var p PainSuggestion
	err := row.Scan(&p.ID, &p.UserID, &p.MovementKey, &p.ExerciseName, &p.SubstituteMovementID, &p.SubstituteName,
		&p.Message, &p.CreatedAt, &p.DismissedAt, &p.AcceptedAt)
	return p, err
}

// Open returns the user's unanswered suggestions, newest first.
func (s *PainSuggestionStore) Open(ctx context.Context, userID string) ([]PainSuggestion, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+painSuggestionCols+` FROM pain_substitution_suggestions
		 WHERE user_id = $1 AND dismissed_at IS NULL AND accepted_at IS NULL ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PainSuggestion{}
	for rows.Next() {
		p, err := scanPainSuggestion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Create records a new open suggestion, or returns ErrPainSuggestionOpen when
// the movement already has one.
func (s *PainSuggestionStore) Create(ctx context.Context, p PainSuggestion) (PainSuggestion, error) {
	created, err := scanPainSuggestion(s.pool.QueryRow(ctx,
		`INSERT INTO pain_substitution_suggestions (user_id, movement_key, exercise_name, substitute_movement_id, substitute_name, message)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 ON CONFLICT (user_id, movement_key) WHERE dismissed_at IS NULL AND accepted_at IS NULL DO NOTHING
		 RETURNING `+painSuggestionCols,
		p.UserID, p.MovementKey, p.ExerciseName, p.SubstituteMovementID, p.SubstituteName, p.Message))
	if errors.Is(err, pgx.ErrNoRows) {
		return PainSuggestion{}, ErrPainSuggestionOpen
	}
	return created, err
}

// Dismiss closes an open suggestion. It returns pgx.ErrNoRows when the user
// has no open suggestion with that id.
func (s *PainSuggestionStore) Dismiss(ctx context.Context, id, userID string, now time.Time) (PainSuggestion, error) {
	return scanPainSuggestion(s.pool.QueryRow(ctx,
		`UPDATE pain_substitution_suggestions SET dismissed_at = $3
		 WHERE id = $1 AND user_id = $2 AND dismissed_at IS NULL AND accepted_at IS NULL
		 RETURNING `+painSuggestionCols, id, userID, now))
}

// Accept closes an open suggestion the user took up. Unlike a dismissal it
// suppresses nothing. It returns pgx.ErrNoRows when the user has no open
// suggestion with that id.
func (s *PainSuggestionStore) Accept(ctx context.Context, id, userID string, now time.Time) (PainSuggestion, error) {
	return scanPainSuggestion(s.pool.QueryRow(ctx,
		`UPDATE pain_substitution_suggestions SET accepted_at = $3
		 WHERE id = $1 AND user_id = $2 AND dismissed_at IS NULL AND accepted_at IS NULL
		 RETURNING `+painSuggestionCols, id, userID, now))
}

// LastDismissal returns when the user last dismissed a suggestion for the
// movement, or nil.
func (s *PainSuggestionStore) LastDismissal(ctx context.Context, userID, movementKey string) (*time.Time, error) {
	var at *time.Time
	err := s.pool.QueryRow(ctx,
		`SELECT MAX(dismissed_at) FROM pain_substitution_suggestions WHERE user_id = $1 AND movement_key = $2`,
		userID, movementKey).Scan(&at)
	return at, err
}

// PainReports are one movement's sessions recording pain, newest first.
type PainReports struct {
	MovementKey  string
	ExerciseName string
	// MovementID and MovementName identify the catalog movement to substitute.
	MovementID   *string
	MovementName string
	// InSlot is true when the newest report was on a movement slot (ADR 039);
	// ExerciseName is then the exercise the user picked for it.
	InSlot bool
	Dates  []time.Time
}

// PainReports returns, for each movement with pain recorded in workoutLogID,
// every session of it recording pain. Movements are keyed by movement_id when
// there is one, otherwise by exercise (or logged movement) name, so different
// movements never combine.
func (s *PainSuggestionStore) PainReports(ctx context.Context, userID, workoutLogID string) ([]PainReports, error) {
	rows, err := s.pool.Query(ctx,
		`WITH keyed AS (
		     SELECT wl.id AS log_id, wl.date, we.movement_id, sl.movement_name,
		            COALESCE('movement:' || we.movement_id::text,
		                     'name:' || LOWER(BTRIM(COALESCE(NULLIF(BTRIM(we.exercise_name), ''), sl.movement_name)))) AS movement_key,
		            BTRIM(CASE WHEN we.slot_kind IN ('movement', 'family', 'body_area') THEN COALESCE(NULLIF(BTRIM(sl.movement_name), ''), we.exercise_name)
		                       ELSE COALESCE(NULLIF(BTRIM(we.exercise_name), ''), sl.movement_name) END) AS name,
		            we.slot_kind IN ('movement', 'family', 'body_area') AS in_slot
		     FROM set_logs sl
		     JOIN workout_logs wl ON wl.id = sl.workout_log_id
		     LEFT JOIN workout_exercises we ON we.id = sl.exercise_id
		     WHERE wl.created_by = $1 AND sl.termination_reason = 'pain'
		 )
		 SELECT movement_key, MIN(name), MIN(movement_id::text), MIN(movement_name), COALESCE(BOOL_OR(in_slot), false), log_id, MIN(date) AS date
		 FROM keyed
		 WHERE movement_key IN (SELECT movement_key FROM keyed WHERE log_id = $2)
		 GROUP BY movement_key, log_id
		 ORDER BY movement_key, date DESC`,
		userID, workoutLogID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PainReports
	for rows.Next() {
		var key, name, movementName, logID string
		var movementID *string
		var inSlot bool
		var at time.Time
		if err := rows.Scan(&key, &name, &movementID, &movementName, &inSlot, &logID, &at); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].MovementKey != key {
			out = append(out, PainReports{MovementKey: key, ExerciseName: name, MovementID: movementID, MovementName: movementName, InSlot: inSlot})
		}
		last := &out[len(out)-1]
		last.Dates = append(last.Dates, at)
	}
	return out, rows.Err()
}

// Substitute picks an approved catalog movement from the same movement pattern
// (category) as the movement given by id, or else by name: a recorded
// variation first, then the one sharing the most muscles, then by name.
// Returns pgx.ErrNoRows when there is none.
func (s *PainSuggestionStore) Substitute(ctx context.Context, movementID *string, movementName string) (id, name string, err error) {
	err = s.pool.QueryRow(ctx,
		`WITH src AS (
		     SELECT id, category FROM movements
		     WHERE deleted_at IS NULL
		       AND (id = $1::uuid OR ($1::uuid IS NULL AND LOWER(BTRIM(name)) = LOWER(BTRIM($2))))
		     ORDER BY (catalog_status = 'approved') DESC
		     LIMIT 1
		 )
		 SELECT m.id, m.name
		 FROM movements m, src
		 WHERE src.category <> '' AND m.category = src.category AND m.id <> src.id
		   AND m.deleted_at IS NULL AND m.catalog_status = 'approved'
		 ORDER BY EXISTS (
		              SELECT 1 FROM movement_relations r
		              WHERE r.type = 'variation'
		                AND ((r.parent_movement_id = src.id AND r.child_movement_id = m.id)
		                  OR (r.child_movement_id = src.id AND r.parent_movement_id = m.id))
		          ) DESC,
		          (SELECT COUNT(*) FROM movement_muscles a JOIN movement_muscles b ON b.muscle_id = a.muscle_id
		           WHERE a.movement_id = src.id AND b.movement_id = m.id) DESC,
		          m.name
		 LIMIT 1`,
		movementID, movementName).Scan(&id, &name)
	return id, name, err
}
