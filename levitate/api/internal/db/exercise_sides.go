package db

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrExerciseSidesName       = errors.New("exercise_name is required")
	ErrExerciseSidesLaterality = errors.New("laterality must be bilateral, unilateral, left or right")
)

// ExerciseSides is the laterality a user chose for an exercise during a
// session, which the app starts their later sessions with. Like the catalog,
// it tells exercises apart by name and implement: a barbell and a dumbbell
// "Bicep Curl" each have their own. ExerciseName is lowercased, and an
// exercise with no resistance or weight type has "" for it.
type ExerciseSides struct {
	ExerciseName   string    `json:"exercise_name"`
	ResistanceType string    `json:"resistance_type"`
	WeightType     string    `json:"weight_type"`
	Laterality     string    `json:"laterality"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type ExerciseSidesStore struct {
	pool *pgxpool.Pool
}

func NewExerciseSidesStore(pool *pgxpool.Pool) *ExerciseSidesStore {
	return &ExerciseSidesStore{pool: pool}
}

const exerciseSidesCols = `exercise_name, resistance_type, weight_type, laterality, updated_at`

// List returns every choice userID has saved, by exercise name.
func (s *ExerciseSidesStore) List(ctx context.Context, userID string) ([]ExerciseSides, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+exerciseSidesCols+` FROM user_exercise_sides
		 WHERE user_id = $1 ORDER BY exercise_name, resistance_type, weight_type`, userID)
	if err != nil {
		return nil, err
	}
	sides, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ExerciseSides])
	if sides == nil {
		sides = []ExerciseSides{}
	}
	return sides, err
}

// Set saves userID's choice for an exercise, replacing an earlier one.
func (s *ExerciseSidesStore) Set(ctx context.Context, userID string, in ExerciseSides) (ExerciseSides, error) {
	name := strings.ToLower(strings.TrimSpace(in.ExerciseName))
	if name == "" {
		return ExerciseSides{}, ErrExerciseSidesName
	}
	switch in.Laterality {
	case "bilateral", "unilateral", "left", "right":
	default:
		return ExerciseSides{}, ErrExerciseSidesLaterality
	}
	rows, err := s.pool.Query(ctx,
		`INSERT INTO user_exercise_sides (user_id, exercise_name, resistance_type, weight_type, laterality)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (user_id, exercise_name, resistance_type, weight_type)
		 DO UPDATE SET laterality = EXCLUDED.laterality, updated_at = now()
		 RETURNING `+exerciseSidesCols,
		userID, name, in.ResistanceType, in.WeightType, in.Laterality)
	if err != nil {
		return ExerciseSides{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[ExerciseSides])
}
