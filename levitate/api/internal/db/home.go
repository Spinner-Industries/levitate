package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type HomeFeed struct {
	ThisWeek            []QueuedWorkout      `json:"this_week"`
	TodayScheduled      []ScheduledWorkout   `json:"today_scheduled"`
	UnscheduledWorkouts []HomeWorkoutSummary `json:"unscheduled_workouts"`
	DailyMessage        string               `json:"daily_message"`
}

type HomeWorkoutSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type HomeStore struct {
	pool *pgxpool.Pool
}

func NewHomeStore(pool *pgxpool.Pool) *HomeStore {
	return &HomeStore{pool: pool}
}

// GetTodayScheduled returns scheduled workouts for the user on the given date,
// with AssignedByCoach / CoachName resolved so the Home screen badges
// coach-assigned workouts (mirrors ScheduledWorkoutStore.List).
func (s *HomeStore) GetTodayScheduled(ctx context.Context, userID string, today time.Time) ([]ScheduledWorkout, error) {
	rows, err := s.pool.Query(ctx,
		scheduledWorkoutSelectWithCoach+`
		 WHERE sw.user_id = $1
		   AND sw.date::date = $2::date
		 ORDER BY sw.created_at ASC`,
		userID, today,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []ScheduledWorkout{}
	for rows.Next() {
		var sw ScheduledWorkout
		if err := scanScheduledWorkoutWithCoach(rows, &sw); err != nil {
			return nil, err
		}
		out = append(out, sw)
	}
	return out, rows.Err()
}

// GetUnscheduledWorkouts returns the latest version of user workouts that have
// not been scheduled in the week [weekStart, nextMonday).
func (s *HomeStore) GetUnscheduledWorkouts(ctx context.Context, userID string, weekStart, nextMonday time.Time) ([]HomeWorkoutSummary, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT ranked.id, ranked.name
		FROM (
			SELECT id, name, root_id,
			       ROW_NUMBER() OVER (PARTITION BY root_id ORDER BY version DESC) AS rn
			FROM workouts
			WHERE created_by = $1
		) ranked
		WHERE ranked.rn = 1
		  AND NOT EXISTS (
			SELECT 1
			FROM scheduled_workouts sw
			JOIN workouts w2 ON w2.id = sw.workout_id
			WHERE w2.root_id = ranked.root_id
			  AND sw.date >= $2::date
			  AND sw.date < $3::date
			  AND sw.user_id = $1
		  )
		ORDER BY ranked.name`,
		userID, weekStart, nextMonday,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []HomeWorkoutSummary{}
	for rows.Next() {
		var w HomeWorkoutSummary
		if err := rows.Scan(&w.ID, &w.Name); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// GetDailyMessage returns the cached message for the user on the given date,
// or "" if no message has been stored yet.
func (s *HomeStore) GetDailyMessage(ctx context.Context, userID string, date time.Time) (string, error) {
	var msg string
	err := s.pool.QueryRow(ctx,
		`SELECT message FROM home_daily_messages WHERE user_id = $1 AND date = $2::date`,
		userID, date,
	).Scan(&msg)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", nil
		}
		return "", err
	}
	return msg, nil
}

// SetDailyMessage upserts a daily message for the user.
func (s *HomeStore) SetDailyMessage(ctx context.Context, userID string, date time.Time, message string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO home_daily_messages (user_id, date, message)
		 VALUES ($1, $2::date, $3)
		 ON CONFLICT (user_id, date) DO UPDATE SET message = EXCLUDED.message`,
		userID, date, message,
	)
	return err
}
