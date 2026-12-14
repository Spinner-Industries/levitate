package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	GoalCategoryStrengthMilestone = "strength_milestone"
	GoalCategoryEnduranceEvent    = "endurance_event"
	GoalCategoryBodyComposition   = "body_composition"
	GoalCategoryCustom            = "custom"
)

var ErrInvalidCategory = errors.New("invalid category")

var validGoalCategories = map[string]bool{
	GoalCategoryStrengthMilestone: true,
	GoalCategoryEnduranceEvent:    true,
	GoalCategoryBodyComposition:   true,
	GoalCategoryCustom:            true,
}

type FitnessGoal struct {
	ID         string    `json:"id"`
	UserID     string    `json:"user_id"`
	Title      string    `json:"title"`
	Category   string    `json:"category"`
	TargetDate string    `json:"target_date"` // "YYYY-MM-DD"
	Notes      string    `json:"notes"`
	Status     string    `json:"status"` // active | completed | abandoned
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type FitnessGoalStore struct {
	pool *pgxpool.Pool
}

func NewFitnessGoalStore(pool *pgxpool.Pool) *FitnessGoalStore {
	return &FitnessGoalStore{pool: pool}
}

func scanGoal(row interface{ Scan(...any) error }, g *FitnessGoal) error {
	return row.Scan(&g.ID, &g.UserID, &g.Title, &g.Category, &g.TargetDate,
		&g.Notes, &g.Status, &g.CreatedAt, &g.UpdatedAt)
}

const goalCols = `id, user_id, title, category, target_date::text, notes, status, created_at, updated_at`

// List returns active and completed goals for the user (not abandoned), ordered by target_date ASC.
func (s *FitnessGoalStore) List(ctx context.Context, userID string) ([]FitnessGoal, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+goalCols+`
		 FROM fitness_goals
		 WHERE user_id = $1 AND status IN ('active', 'completed')
		 ORDER BY target_date ASC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	goals := []FitnessGoal{}
	for rows.Next() {
		var g FitnessGoal
		if err := scanGoal(rows, &g); err != nil {
			return nil, err
		}
		goals = append(goals, g)
	}
	return goals, rows.Err()
}

// ListActive returns only active goals for the user (used by plan generator).
func (s *FitnessGoalStore) ListActive(ctx context.Context, userID string) ([]FitnessGoal, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+goalCols+`
		 FROM fitness_goals
		 WHERE user_id = $1 AND status = 'active'
		 ORDER BY target_date ASC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var goals []FitnessGoal
	for rows.Next() {
		var g FitnessGoal
		if err := scanGoal(rows, &g); err != nil {
			return nil, err
		}
		goals = append(goals, g)
	}
	return goals, rows.Err()
}

func (s *FitnessGoalStore) Create(ctx context.Context, userID, title, category, notes string, targetDate time.Time) (FitnessGoal, error) {
	if !validGoalCategories[category] {
		return FitnessGoal{}, ErrInvalidCategory
	}
	var g FitnessGoal
	err := scanGoal(s.pool.QueryRow(ctx,
		`INSERT INTO fitness_goals (user_id, title, category, target_date, notes)
		 VALUES ($1, $2, $3, $4::date, $5)
		 RETURNING `+goalCols,
		userID, title, category, targetDate, notes,
	), &g)
	return g, err
}

func (s *FitnessGoalStore) Update(ctx context.Context, id, userID, title, category, notes string, targetDate time.Time) (FitnessGoal, error) {
	var g FitnessGoal
	err := scanGoal(s.pool.QueryRow(ctx,
		`UPDATE fitness_goals
		 SET title=$3, category=$4, target_date=$5::date, notes=$6, updated_at=now()
		 WHERE id=$1 AND user_id=$2
		 RETURNING `+goalCols,
		id, userID, title, category, targetDate, notes,
	), &g)
	return g, err
}

// SetStatus sets the goal status (e.g. "completed" or "abandoned").
func (s *FitnessGoalStore) SetStatus(ctx context.Context, id, userID, status string) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE fitness_goals SET status=$3, updated_at=now() WHERE id=$1 AND user_id=$2`,
		id, userID, status,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (s *FitnessGoalStore) Delete(ctx context.Context, id, userID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM fitness_goals WHERE id=$1 AND user_id=$2`,
		id, userID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (s *FitnessGoalStore) setStatus(ctx context.Context, id, userID, status string) (FitnessGoal, error) {
	var g FitnessGoal
	err := scanGoal(s.pool.QueryRow(ctx,
		`UPDATE fitness_goals
		 SET status=$3, updated_at=now()
		 WHERE id=$1 AND user_id=$2
		 RETURNING `+goalCols,
		id, userID, status,
	), &g)
	return g, err
}

func (s *FitnessGoalStore) Complete(ctx context.Context, id, userID string) (FitnessGoal, error) {
	return s.setStatus(ctx, id, userID, "completed")
}

func (s *FitnessGoalStore) Abandon(ctx context.Context, id, userID string) (FitnessGoal, error) {
	return s.setStatus(ctx, id, userID, "abandoned")
}
