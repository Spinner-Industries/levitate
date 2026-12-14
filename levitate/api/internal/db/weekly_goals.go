package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type WeeklyGoal struct {
	ID            string    `json:"id"`
	UserID        string    `json:"user_id"`
	Name          string    `json:"name"`
	WorkoutID     *string   `json:"workout_id"`
	SortOrder     int       `json:"sort_order"`
	GoalType      string    `json:"goal_type"`
	TargetMinutes *int      `json:"target_minutes"`
	CreatedAt     time.Time `json:"created_at"`
}

type WeeklyGoalWithStatus struct {
	ID              string     `json:"id"`
	UserID          string     `json:"user_id"`
	Name            string     `json:"name"`
	WorkoutID       *string    `json:"workout_id"`
	SortOrder       int        `json:"sort_order"`
	GoalType        string     `json:"goal_type"`
	TargetMinutes   *int       `json:"target_minutes"`
	ProgressMinutes int        `json:"progress_minutes"`
	IsCompleted     bool       `json:"is_completed"`
	RolledOver      bool       `json:"rolled_over"`
	CompletedAt     *time.Time `json:"completed_at"`
	Streak          int        `json:"streak"`
	CreatedAt       time.Time  `json:"created_at"`
}

type WeeklyGoalCompletion struct {
	ID          string     `json:"id"`
	GoalID      string     `json:"goal_id"`
	WeekStart   string     `json:"week_start"`
	CompletedAt *time.Time `json:"completed_at"`
	RolledOver  bool       `json:"rolled_over"`
}

type WeeklyGoalProgressLog struct {
	ID        string    `json:"id"`
	GoalID    string    `json:"goal_id"`
	WeekStart string    `json:"week_start"`
	Minutes   int       `json:"minutes"`
	LoggedAt  time.Time `json:"logged_at"`
}

type WeeklyGoalStore struct {
	pool *pgxpool.Pool
}

func NewWeeklyGoalStore(pool *pgxpool.Pool) *WeeklyGoalStore {
	return &WeeklyGoalStore{pool: pool}
}

func scanWeeklyGoal(row pgx.Row) (WeeklyGoalWithStatus, error) {
	var g WeeklyGoalWithStatus
	err := row.Scan(
		&g.ID, &g.UserID, &g.Name, &g.WorkoutID, &g.SortOrder,
		&g.GoalType, &g.TargetMinutes, &g.ProgressMinutes,
		&g.IsCompleted, &g.RolledOver, &g.CompletedAt, &g.Streak, &g.CreatedAt,
	)
	return g, err
}

// List returns non-archived goals for the user with status for weekStart.
func (s *WeeklyGoalStore) List(ctx context.Context, userID string, weekStart time.Time) ([]WeeklyGoalWithStatus, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT
			g.id, g.user_id, g.name, g.workout_id, g.sort_order,
			g.goal_type, g.target_minutes,
			COALESCE((
				SELECT SUM(minutes)
				FROM weekly_goal_progress_logs
				WHERE goal_id = g.id AND week_start = $2::date
			), 0) AS progress_minutes,
			CASE
				WHEN g.goal_type = 'progress' THEN
					COALESCE((
						SELECT SUM(minutes) FROM weekly_goal_progress_logs
						WHERE goal_id = g.id AND week_start = $2::date
					), 0) >= COALESCE(g.target_minutes, 1)
				ELSE c.completed_at IS NOT NULL
			END AS is_completed,
			COALESCE(c.rolled_over, false) AS rolled_over,
			c.completed_at,
			(
				SELECT COUNT(*)
				FROM (
					SELECT week_start,
					       ROW_NUMBER() OVER (ORDER BY week_start DESC) AS rn
					FROM weekly_goal_completions
					WHERE goal_id = g.id
					  AND week_start < $2::date
					  AND completed_at IS NOT NULL
				) ranked
				WHERE week_start = $2::date - (rn * 7)::int
			) AS streak,
			g.created_at
		FROM weekly_goals g
		LEFT JOIN weekly_goal_completions c
			ON c.goal_id = g.id AND c.week_start = $2::date
		WHERE g.user_id = $1
		  AND g.archived_at IS NULL
		ORDER BY g.sort_order ASC, g.created_at ASC`,
		userID, weekStart,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []WeeklyGoalWithStatus{}
	for rows.Next() {
		var g WeeklyGoalWithStatus
		if err := rows.Scan(
			&g.ID, &g.UserID, &g.Name, &g.WorkoutID, &g.SortOrder,
			&g.GoalType, &g.TargetMinutes, &g.ProgressMinutes,
			&g.IsCompleted, &g.RolledOver, &g.CompletedAt, &g.Streak, &g.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// Get returns a single goal with status for weekStart, scoped to userID.
func (s *WeeklyGoalStore) Get(ctx context.Context, id, userID string, weekStart time.Time) (WeeklyGoalWithStatus, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT
			g.id, g.user_id, g.name, g.workout_id, g.sort_order,
			g.goal_type, g.target_minutes,
			COALESCE((
				SELECT SUM(minutes)
				FROM weekly_goal_progress_logs
				WHERE goal_id = g.id AND week_start = $3::date
			), 0) AS progress_minutes,
			CASE
				WHEN g.goal_type = 'progress' THEN
					COALESCE((
						SELECT SUM(minutes) FROM weekly_goal_progress_logs
						WHERE goal_id = g.id AND week_start = $3::date
					), 0) >= COALESCE(g.target_minutes, 1)
				ELSE c.completed_at IS NOT NULL
			END AS is_completed,
			COALESCE(c.rolled_over, false) AS rolled_over,
			c.completed_at,
			(
				SELECT COUNT(*)
				FROM (
					SELECT week_start,
					       ROW_NUMBER() OVER (ORDER BY week_start DESC) AS rn
					FROM weekly_goal_completions
					WHERE goal_id = g.id
					  AND week_start < $3::date
					  AND completed_at IS NOT NULL
				) ranked
				WHERE week_start = $3::date - (rn * 7)::int
			) AS streak,
			g.created_at
		FROM weekly_goals g
		LEFT JOIN weekly_goal_completions c
			ON c.goal_id = g.id AND c.week_start = $3::date
		WHERE g.id = $1 AND g.user_id = $2 AND g.archived_at IS NULL`,
		id, userID, weekStart,
	)
	return scanWeeklyGoal(row)
}

func (s *WeeklyGoalStore) Create(ctx context.Context, userID, name string, workoutID *string, goalType string, targetMinutes *int, weekStart time.Time) (WeeklyGoalWithStatus, error) {
	if goalType == "" {
		goalType = "checkbox"
	}
	var id string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO weekly_goals (user_id, name, workout_id, goal_type, target_minutes)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id`,
		userID, name, workoutID, goalType, targetMinutes,
	).Scan(&id)
	if err != nil {
		return WeeklyGoalWithStatus{}, err
	}
	return s.Get(ctx, id, userID, weekStart)
}

func (s *WeeklyGoalStore) Update(ctx context.Context, id, userID, name string, workoutID *string, sortOrder int) (WeeklyGoal, error) {
	var g WeeklyGoal
	err := s.pool.QueryRow(ctx, `
		UPDATE weekly_goals
		SET name=$3, workout_id=$4, sort_order=$5
		WHERE id=$1 AND user_id=$2
		RETURNING id, user_id, name, workout_id, sort_order, goal_type, target_minutes, created_at`,
		id, userID, name, workoutID, sortOrder,
	).Scan(&g.ID, &g.UserID, &g.Name, &g.WorkoutID, &g.SortOrder, &g.GoalType, &g.TargetMinutes, &g.CreatedAt)
	return g, err
}

func (s *WeeklyGoalStore) Archive(ctx context.Context, id, userID string) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE weekly_goals SET archived_at = now() WHERE id=$1 AND user_id=$2`,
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

// Complete upserts a completion row for the goal and week. When rolledOver is true,
// completed_at is set to NULL unless a real completion already exists for that week.
func (s *WeeklyGoalStore) Complete(ctx context.Context, goalID, userID string, weekStart time.Time, rolledOver bool) (WeeklyGoalWithStatus, error) {
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO weekly_goal_completions (goal_id, week_start, completed_at, rolled_over)
		SELECT $1::uuid, $2::date,
		       CASE WHEN $3::bool THEN NULL ELSE now() END,
		       $3::bool
		FROM weekly_goals
		WHERE id = $1::uuid AND user_id = $4::uuid
		ON CONFLICT (goal_id, week_start) DO UPDATE
		SET completed_at = CASE
		        WHEN EXCLUDED.rolled_over AND weekly_goal_completions.completed_at IS NOT NULL
		        THEN weekly_goal_completions.completed_at
		        WHEN EXCLUDED.rolled_over
		        THEN NULL
		        ELSE now()
		    END,
		    rolled_over = EXCLUDED.rolled_over`,
		goalID, weekStart, rolledOver, userID,
	)
	if err != nil {
		return WeeklyGoalWithStatus{}, err
	}
	if tag.RowsAffected() == 0 {
		return WeeklyGoalWithStatus{}, pgx.ErrNoRows
	}
	return s.Get(ctx, goalID, userID, weekStart)
}

// Uncomplete deletes the completion row for the goal and week, scoped to userID.
func (s *WeeklyGoalStore) Uncomplete(ctx context.Context, goalID, userID string, weekStart time.Time) (WeeklyGoalWithStatus, error) {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM weekly_goal_completions
		USING weekly_goals
		WHERE weekly_goal_completions.goal_id = $1::uuid
		  AND weekly_goal_completions.week_start = $2::date
		  AND weekly_goal_completions.goal_id = weekly_goals.id
		  AND weekly_goals.user_id = $3::uuid`,
		goalID, weekStart, userID,
	)
	if err != nil {
		return WeeklyGoalWithStatus{}, err
	}
	if tag.RowsAffected() == 0 {
		return WeeklyGoalWithStatus{}, pgx.ErrNoRows
	}
	return s.Get(ctx, goalID, userID, weekStart)
}

// LogProgress adds a progress entry for a progress-type goal and returns the log entry.
func (s *WeeklyGoalStore) LogProgress(ctx context.Context, goalID, userID string, weekStart time.Time, minutes int) (WeeklyGoalProgressLog, error) {
	var log WeeklyGoalProgressLog
	var weekStartTime time.Time
	err := s.pool.QueryRow(ctx, `
		INSERT INTO weekly_goal_progress_logs (goal_id, week_start, minutes)
		SELECT $1::uuid, $2::date, $3
		FROM weekly_goals
		WHERE id = $1::uuid AND user_id = $4::uuid AND goal_type = 'progress'
		RETURNING id, goal_id, week_start, minutes, logged_at`,
		goalID, weekStart, minutes, userID,
	).Scan(&log.ID, &log.GoalID, &weekStartTime, &log.Minutes, &log.LoggedAt)
	if err != nil {
		return log, err
	}
	log.WeekStart = weekStartTime.Format("2006-01-02")
	return log, nil
}

// History returns completions and rolled-over entries for a goal (newest first),
// scoped to userID. Missed weeks (no row) are not included.
func (s *WeeklyGoalStore) History(ctx context.Context, goalID, userID string, limit int) ([]WeeklyGoalCompletion, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT wgc.id, wgc.goal_id, wgc.week_start, wgc.completed_at, wgc.rolled_over
		FROM weekly_goal_completions wgc
		JOIN weekly_goals g ON g.id = wgc.goal_id
		WHERE wgc.goal_id = $1
		  AND g.user_id = $2
		  AND (wgc.completed_at IS NOT NULL OR wgc.rolled_over = true)
		ORDER BY wgc.week_start DESC
		LIMIT $3`,
		goalID, userID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []WeeklyGoalCompletion{}
	for rows.Next() {
		var c WeeklyGoalCompletion
		var weekStart time.Time
		if err := rows.Scan(&c.ID, &c.GoalID, &weekStart, &c.CompletedAt, &c.RolledOver); err != nil {
			return nil, err
		}
		c.WeekStart = weekStart.Format("2006-01-02")
		out = append(out, c)
	}
	return out, rows.Err()
}
