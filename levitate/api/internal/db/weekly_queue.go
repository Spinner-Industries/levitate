package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type WeeklyQueueItem struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	WorkoutID   *string   `json:"workout_id"`
	WorkoutName string    `json:"workout_name"`
	WeekStart   string    `json:"week_start"` // "YYYY-MM-DD"
	RecurringID *string   `json:"recurring_id"`
	IsMissed    bool      `json:"is_missed"`
	CreatedAt   time.Time `json:"created_at"`
}

type WeeklyQueueStore struct {
	pool *pgxpool.Pool
}

func NewWeeklyQueueStore(pool *pgxpool.Pool) *WeeklyQueueStore {
	return &WeeklyQueueStore{pool: pool}
}

var weeklyQueueSelect = `
	SELECT qi.id, qi.user_id, COALESCE(lw.id, qi.workout_id), COALESCE(lw.name, w.name, ''),
	       qi.week_start, qi.recurring_id,
	       qi.week_start < date_trunc('week', CURRENT_DATE)::date AS is_missed,
	       qi.created_at
	FROM weekly_queue_items qi
	LEFT JOIN workouts w ON w.id = qi.workout_id` + latestOwnVersionJoin("qi.user_id")

func scanWeeklyQueueItem(row interface{ Scan(...any) error }, qi *WeeklyQueueItem) error {
	var weekStart time.Time
	err := row.Scan(
		&qi.ID, &qi.UserID, &qi.WorkoutID, &qi.WorkoutName,
		&weekStart, &qi.RecurringID, &qi.IsMissed, &qi.CreatedAt,
	)
	if err != nil {
		return err
	}
	qi.WeekStart = weekStart.Format("2006-01-02")
	return nil
}

// AutoPopulate inserts queue items from recurring_workouts for weekStart if not already seeded.
// Uses weekly_queue_seeded as an idempotency guard so deletion by the user does not re-trigger
// population on the next request.
func (s *WeeklyQueueStore) AutoPopulate(ctx context.Context, userID string, weekStart time.Time) error {
	tag, err := s.pool.Exec(ctx,
		`INSERT INTO weekly_queue_seeded (user_id, week_start) VALUES ($1, $2::date) ON CONFLICT DO NOTHING`,
		userID, weekStart,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil // already seeded for this week
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO weekly_queue_items (user_id, workout_id, week_start, recurring_id)
		SELECT rw.user_id, rw.workout_id, $2::date, rw.id
		FROM recurring_workouts rw
		CROSS JOIN generate_series(1, rw.times_per_week) gs
		WHERE rw.user_id = $1 AND rw.archived_at IS NULL`,
		userID, weekStart,
	)
	return err
}

// ListForWeek auto-populates from recurring workouts (idempotent) then returns
// all queue items for the given user and week, ordered by creation time.
func (s *WeeklyQueueStore) ListForWeek(ctx context.Context, userID string, weekStart time.Time) ([]WeeklyQueueItem, error) {
	if err := s.AutoPopulate(ctx, userID, weekStart); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx,
		weeklyQueueSelect+`
		WHERE qi.user_id = $1 AND qi.week_start = $2::date
		  AND (w.id IS NULL OR NOT EXISTS (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='workout' AND car.root_id=w.root_id AND car.owner_user_id <> $1::uuid))
		ORDER BY qi.created_at ASC`,
		userID, weekStart,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WeeklyQueueItem{}
	for rows.Next() {
		var qi WeeklyQueueItem
		if err := scanWeeklyQueueItem(rows, &qi); err != nil {
			return nil, err
		}
		out = append(out, qi)
	}
	return out, rows.Err()
}

// Add inserts a manually added queue item for the given week.
func (s *WeeklyQueueStore) Add(ctx context.Context, userID string, workoutID *string, weekStart time.Time) (*WeeklyQueueItem, error) {
	var qi WeeklyQueueItem
	err := scanWeeklyQueueItem(s.pool.QueryRow(ctx,
		`WITH allowed AS (SELECT w.id FROM workouts w WHERE w.id=$2::uuid AND NOT EXISTS
		     (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='workout' AND car.root_id=w.root_id AND car.owner_user_id <> $1::uuid) AND `+workoutVisibleTo("$1")+`), inserted AS (
		     INSERT INTO weekly_queue_items (user_id, workout_id, week_start)
		     SELECT $1, CASE WHEN $2::uuid IS NULL THEN NULL ELSE a.id END, $3::date FROM (SELECT 1) x
		     LEFT JOIN allowed a ON true WHERE $2::uuid IS NULL OR a.id IS NOT NULL
		     RETURNING id, user_id, workout_id, week_start, recurring_id, created_at
		 )
		 SELECT i.id, i.user_id, i.workout_id, COALESCE(w.name, ''),
		        i.week_start, i.recurring_id,
		        i.week_start < date_trunc('week', CURRENT_DATE)::date AS is_missed,
		        i.created_at
		 FROM inserted i
		 LEFT JOIN workouts w ON w.id = i.workout_id`,
		userID, workoutID, weekStart,
	), &qi)
	if err != nil {
		return nil, err
	}
	return &qi, nil
}

// Remove deletes a queue item owned by userID.
func (s *WeeklyQueueStore) Remove(ctx context.Context, id, userID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM weekly_queue_items WHERE id=$1 AND user_id=$2`,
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

// GetWorkoutID returns the workout_id for a queue item scoped to userID: the
// latest version when the workout is the user's own.
func (s *WeeklyQueueStore) GetWorkoutID(ctx context.Context, id, userID string) (*string, error) {
	var workoutID *string
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(lw.id, qi.workout_id) FROM weekly_queue_items qi LEFT JOIN workouts w ON w.id=qi.workout_id`+latestOwnVersionJoin("qi.user_id")+` WHERE qi.id=$1 AND qi.user_id=$2
		 AND (w.id IS NULL OR NOT EXISTS (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='workout' AND car.root_id=w.root_id AND car.owner_user_id <> $2::uuid))`,
		id, userID,
	).Scan(&workoutID)
	if err != nil {
		return nil, err
	}
	return workoutID, nil
}
