package db

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The suggestion surface. On a workout the engine may not
// write to, its decisions are kept here as suggestions the user accepts,
// rejects or overrides; every answer to every rule's suggestion is recorded in
// suggestion_decisions, the dataset for judging whether a rule works.

// Rules, as recorded in suggestion_decisions.
const (
	RuleLoadProgression   = "load_progression"
	RuleVolumeEscalation  = "volume_escalation"
	RuleDeload            = "deload"
	RulePainSubstitution  = "pain_substitution"
	RuleScheduleReshaping = "schedule_reshaping"
)

// Rules lists every rule in display order.
var Rules = []string{RuleLoadProgression, RuleVolumeEscalation, RuleDeload, RulePainSubstitution, RuleScheduleReshaping}

// Decisions.
const (
	DecisionAccept   = "accept"
	DecisionReject   = "reject"
	DecisionOverride = "override"
)

// Fields an engine suggestion changes.
const (
	FieldTargetWeight = "target_weight"
	FieldWorkingSets  = "working_sets"
)

var (
	ErrInvalidDecision      = errors.New("decision must be accept, reject or override")
	ErrSuggestionReasonless = errors.New("a suggestion needs a reason")
	ErrSuggestionDecided    = errors.New("this suggestion was already answered")
)

// EngineSuggestion is one engine decision on a workout the engine may not
// write to: Sets is the proposed prescription for the exercise.
type EngineSuggestion struct {
	ID                string  `json:"id"`
	UserID            string  `json:"user_id"`
	Rule              string  `json:"rule"`
	WorkoutID         string  `json:"workout_id"`
	WorkoutExerciseID string  `json:"workout_exercise_id"`
	ExerciseName      string  `json:"exercise_name"`
	MuscleGroup       *string `json:"muscle_group"`
	Reason            string  `json:"reason"`
	Field             string  `json:"field"`
	CurrentValue      float64 `json:"current_value"`
	SuggestedValue    float64 `json:"suggested_value"`
	Unit              *string `json:"unit"`
	// EquipmentType names the equipment whose movement slot loads a load
	// progression suggestion steps; nil for a plain exercise.
	EquipmentType *string                   `json:"equipment_type"`
	Sets          []WorkoutExerciseSetInput `json:"sets"`
	Decision      *string                   `json:"decision"`
	ChosenValue   *float64                  `json:"chosen_value"`
	DecidedAt     *time.Time                `json:"decided_at"`
	SupersededAt  *time.Time                `json:"superseded_at"`
	CreatedAt     time.Time                 `json:"created_at"`
}

type SuggestionStore struct {
	pool *pgxpool.Pool
}

func NewSuggestionStore(pool *pgxpool.Pool) *SuggestionStore {
	return &SuggestionStore{pool: pool}
}

const engineSuggestionCols = `id, user_id, rule, workout_id, workout_exercise_id, exercise_name, muscle_group, reason,
	field, current_value, suggested_value, unit, sets, decision, chosen_value, decided_at, superseded_at, created_at, equipment_type`

func scanEngineSuggestion(row pgx.Row) (EngineSuggestion, error) {
	var s EngineSuggestion
	var sets []byte
	if err := row.Scan(&s.ID, &s.UserID, &s.Rule, &s.WorkoutID, &s.WorkoutExerciseID, &s.ExerciseName, &s.MuscleGroup,
		&s.Reason, &s.Field, &s.CurrentValue, &s.SuggestedValue, &s.Unit, &sets, &s.Decision, &s.ChosenValue,
		&s.DecidedAt, &s.SupersededAt, &s.CreatedAt, &s.EquipmentType); err != nil {
		return s, err
	}
	return s, json.Unmarshal(sets, &s.Sets)
}

// Suggest opens a suggestion, or refreshes the open one for the same exercise
// and rule with the newest values.
func (s *SuggestionStore) Suggest(ctx context.Context, sg EngineSuggestion) (EngineSuggestion, error) {
	if sg.Reason == "" {
		return EngineSuggestion{}, ErrSuggestionReasonless
	}
	sets, err := json.Marshal(sg.Sets)
	if err != nil {
		return EngineSuggestion{}, err
	}
	return scanEngineSuggestion(s.pool.QueryRow(ctx,
		`INSERT INTO engine_suggestions (user_id, rule, workout_id, workout_exercise_id, exercise_name, muscle_group,
		                                 reason, field, current_value, suggested_value, unit, sets, equipment_type)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		 ON CONFLICT (user_id, workout_exercise_id, rule, (COALESCE(equipment_type, ''))) WHERE decision IS NULL DO UPDATE
		 SET workout_id = EXCLUDED.workout_id, muscle_group = EXCLUDED.muscle_group, reason = EXCLUDED.reason,
		     field = EXCLUDED.field, current_value = EXCLUDED.current_value, suggested_value = EXCLUDED.suggested_value,
		     unit = EXCLUDED.unit, sets = EXCLUDED.sets, created_at = now()
		 RETURNING `+engineSuggestionCols,
		sg.UserID, sg.Rule, sg.WorkoutID, sg.WorkoutExerciseID, sg.ExerciseName, sg.MuscleGroup,
		sg.Reason, sg.Field, sg.CurrentValue, sg.SuggestedValue, sg.Unit, sets, sg.EquipmentType))
}

// OpenForWorkout returns the open suggestions on a workout version, in the
// order they were made. A suggestion is open until it is answered or a newer
// version of its workout supersedes it.
func (s *SuggestionStore) OpenForWorkout(ctx context.Context, userID, workoutID string) ([]EngineSuggestion, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+engineSuggestionCols+` FROM engine_suggestions
		 WHERE user_id = $1 AND workout_id = $2 AND decision IS NULL AND superseded_at IS NULL ORDER BY created_at`, userID, workoutID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EngineSuggestion{}
	for rows.Next() {
		sg, err := scanEngineSuggestion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sg)
	}
	return out, rows.Err()
}

// Get returns one of the user's suggestions, or pgx.ErrNoRows.
func (s *SuggestionStore) Get(ctx context.Context, id, userID string) (EngineSuggestion, error) {
	return scanEngineSuggestion(s.pool.QueryRow(ctx,
		`SELECT `+engineSuggestionCols+` FROM engine_suggestions WHERE id = $1 AND user_id = $2`, id, userID))
}

// Decide records the answer on an open suggestion, or returns
// ErrSuggestionDecided (also for a superseded one).
func (s *SuggestionStore) Decide(ctx context.Context, id, userID, decision string, chosen *float64, now time.Time) (EngineSuggestion, error) {
	sg, err := scanEngineSuggestion(s.pool.QueryRow(ctx,
		`UPDATE engine_suggestions SET decision = $3, chosen_value = $4, decided_at = $5
		 WHERE id = $1 AND user_id = $2 AND decision IS NULL AND superseded_at IS NULL
		 RETURNING `+engineSuggestionCols, id, userID, decision, chosen, now))
	if errors.Is(err, pgx.ErrNoRows) {
		return EngineSuggestion{}, ErrSuggestionDecided
	}
	return sg, err
}

// Reopen clears the answer on a suggestion, so a decision whose changes could
// not be written can be retried. If a newer version of its workout was written
// meanwhile (which skipped it, being claimed), it is closed as superseded
// instead, since it could never be answered again.
func (s *SuggestionStore) Reopen(ctx context.Context, id, userID string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE engine_suggestions es SET decision = NULL, chosen_value = NULL, decided_at = NULL,
		        superseded_at = CASE WHEN EXISTS (`+newerVersionOf+`) THEN now() END
		 WHERE es.id = $1 AND es.user_id = $2`, id, userID)
	return err
}

// newerVersionOf is true when es's workout has a newer version.
const newerVersionOf = `SELECT 1 FROM workouts w JOIN workouts l ON l.root_id = w.root_id AND l.version > w.version
	WHERE w.id = es.workout_id`

// supersedeSuggestions closes the open suggestions on workoutID and every
// older version of its lineage, inside the transaction that wrote it as a new
// version or changed it in place. They point at exercises of a version that
// is no longer the latest, or that an in-place move changed, so they could
// never be shown or answered as made. A new version has none of its own yet.
func supersedeSuggestions(ctx context.Context, tx pgx.Tx, workoutID string) error {
	_, err := tx.Exec(ctx,
		`UPDATE engine_suggestions es SET superseded_at = now()
		 WHERE es.decision IS NULL AND es.superseded_at IS NULL AND es.workout_id IN (
		   SELECT o.id FROM workouts n JOIN workouts o ON o.root_id = n.root_id AND o.version <= n.version
		   WHERE n.id = $1)`, workoutID)
	return err
}

// DecisionRecord is one answer to one rule's suggestion.
type DecisionRecord struct {
	UserID         string
	Rule           string
	Ref            *string
	Decision       string
	Reason         string
	SuggestedValue *float64
	ChosenValue    *float64
}

func validRule(rule string) bool {
	for _, r := range Rules {
		if r == rule {
			return true
		}
	}
	return false
}

// RecordDecision adds a row to the evaluation dataset.
func (s *SuggestionStore) RecordDecision(ctx context.Context, d DecisionRecord) error {
	switch {
	case !validRule(d.Rule):
		return errors.New("unknown rule " + d.Rule)
	case d.Decision != DecisionAccept && d.Decision != DecisionReject && d.Decision != DecisionOverride:
		return ErrInvalidDecision
	case d.Reason == "":
		return ErrSuggestionReasonless
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO suggestion_decisions (user_id, rule, suggestion_ref, decision, reason, suggested_value, chosen_value)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		d.UserID, d.Rule, d.Ref, d.Decision, d.Reason, d.SuggestedValue, d.ChosenValue)
	return err
}

// RuleStats is how users answered one rule's suggestions. Rates are nil when
// there were no decisions.
type RuleStats struct {
	Rule         string   `json:"rule"`
	Accepted     int      `json:"accepted"`
	Rejected     int      `json:"rejected"`
	Overridden   int      `json:"overridden"`
	Total        int      `json:"total"`
	AcceptRate   *float64 `json:"accept_rate"`
	RejectRate   *float64 `json:"reject_rate"`
	OverrideRate *float64 `json:"override_rate"`
}

func (r *RuleStats) fillRates() {
	r.Total = r.Accepted + r.Rejected + r.Overridden
	if r.Total == 0 {
		return
	}
	rate := func(n int) *float64 {
		v := float64(n) / float64(r.Total)
		return &v
	}
	r.AcceptRate, r.RejectRate, r.OverrideRate = rate(r.Accepted), rate(r.Rejected), rate(r.Overridden)
}

// DecisionStats returns every rule's accept, reject and override counts and
// rates for decisions made at or after since, in Rules order.
func (s *SuggestionStore) DecisionStats(ctx context.Context, since time.Time) ([]RuleStats, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT rule,
		        COUNT(*) FILTER (WHERE decision = 'accept')::int,
		        COUNT(*) FILTER (WHERE decision = 'reject')::int,
		        COUNT(*) FILTER (WHERE decision = 'override')::int
		 FROM suggestion_decisions WHERE created_at >= $1 GROUP BY rule`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byRule := map[string]RuleStats{}
	for rows.Next() {
		var r RuleStats
		if err := rows.Scan(&r.Rule, &r.Accepted, &r.Rejected, &r.Overridden); err != nil {
			return nil, err
		}
		byRule[r.Rule] = r
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]RuleStats, 0, len(Rules))
	for _, rule := range Rules {
		r := byRule[rule]
		r.Rule = rule
		r.fillRates()
		out = append(out, r)
	}
	return out, nil
}
