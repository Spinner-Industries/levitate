package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type RecurringWorkout struct {
	ID           string    `json:"id"`
	UserID       string    `json:"user_id"`
	WorkoutID    *string   `json:"workout_id"`
	WorkoutName  string    `json:"workout_name"`
	TimesPerWeek int       `json:"times_per_week"`
	SortOrder    int       `json:"sort_order"`
	CreatedAt    time.Time `json:"created_at"`
}

type RecurringWorkoutStore struct {
	pool *pgxpool.Pool
}

func NewRecurringWorkoutStore(pool *pgxpool.Pool) *RecurringWorkoutStore {
	return &RecurringWorkoutStore{pool: pool}
}

var recurringWorkoutSelect = `
	SELECT rw.id, rw.user_id, COALESCE(lw.id, rw.workout_id), COALESCE(lw.name, w.name, ''),
	       rw.times_per_week, rw.sort_order, rw.created_at
	FROM recurring_workouts rw
	LEFT JOIN workouts w ON w.id = rw.workout_id` + latestOwnVersionJoin("rw.user_id")

func scanRecurringWorkout(row interface{ Scan(...any) error }, rw *RecurringWorkout) error {
	return row.Scan(
		&rw.ID, &rw.UserID, &rw.WorkoutID, &rw.WorkoutName,
		&rw.TimesPerWeek, &rw.SortOrder, &rw.CreatedAt,
	)
}

func (s *RecurringWorkoutStore) List(ctx context.Context, userID string) ([]RecurringWorkout, error) {
	rows, err := s.pool.Query(ctx,
		recurringWorkoutSelect+`
		WHERE rw.user_id = $1 AND rw.archived_at IS NULL
		  AND (w.id IS NULL OR NOT EXISTS (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='workout' AND car.root_id=w.root_id AND car.owner_user_id <> $1::uuid))
		ORDER BY rw.sort_order ASC, rw.created_at ASC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RecurringWorkout{}
	for rows.Next() {
		var rw RecurringWorkout
		if err := scanRecurringWorkout(rows, &rw); err != nil {
			return nil, err
		}
		out = append(out, rw)
	}
	return out, rows.Err()
}

func (s *RecurringWorkoutStore) Create(ctx context.Context, userID string, workoutID *string, timesPerWeek, sortOrder int) (*RecurringWorkout, error) {
	if err := requireNotArchived(ctx, s.pool, workoutID); err != nil {
		return nil, err
	}
	var rw RecurringWorkout
	err := scanRecurringWorkout(s.pool.QueryRow(ctx,
		`WITH allowed AS (SELECT w.id FROM workouts w WHERE w.id=$2::uuid AND NOT EXISTS
		     (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='workout' AND car.root_id=w.root_id AND car.owner_user_id <> $1::uuid) AND `+workoutVisibleTo("$1")+`), inserted AS (
		     INSERT INTO recurring_workouts (user_id, workout_id, times_per_week, sort_order)
		     SELECT $1, CASE WHEN $2::uuid IS NULL THEN NULL ELSE a.id END, $3, $4 FROM (SELECT 1) x
		     LEFT JOIN allowed a ON true WHERE $2::uuid IS NULL OR a.id IS NOT NULL
		     RETURNING id, user_id, workout_id, times_per_week, sort_order, created_at
		 )
		 SELECT i.id, i.user_id, i.workout_id, COALESCE(w.name, ''),
		        i.times_per_week, i.sort_order, i.created_at
		 FROM inserted i
		 LEFT JOIN workouts w ON w.id = i.workout_id`,
		userID, workoutID, timesPerWeek, sortOrder,
	), &rw)
	if err != nil {
		return nil, err
	}
	return &rw, nil
}

func (s *RecurringWorkoutStore) Update(ctx context.Context, id, userID string, workoutID *string, timesPerWeek, sortOrder int) (*RecurringWorkout, error) {
	if err := requireNotArchived(ctx, s.pool, workoutID); err != nil {
		return nil, err
	}
	var rw RecurringWorkout
	err := scanRecurringWorkout(s.pool.QueryRow(ctx,
		`WITH allowed AS (SELECT w.id FROM workouts w WHERE w.id=$3::uuid AND NOT EXISTS
		     (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='workout' AND car.root_id=w.root_id AND car.owner_user_id <> $2::uuid) AND `+workoutVisibleTo("$2")+`), updated AS (
		     UPDATE recurring_workouts
		     SET workout_id=CASE WHEN $3::uuid IS NULL THEN NULL ELSE a.id END, times_per_week=$4, sort_order=$5 FROM (SELECT 1) x LEFT JOIN allowed a ON true
		     WHERE recurring_workouts.id=$1 AND user_id=$2 AND archived_at IS NULL AND ($3::uuid IS NULL OR a.id IS NOT NULL)
		     RETURNING recurring_workouts.id, recurring_workouts.user_id, recurring_workouts.workout_id,
		               recurring_workouts.times_per_week, recurring_workouts.sort_order, recurring_workouts.created_at
		 )
		 SELECT u.id, u.user_id, u.workout_id, COALESCE(w.name, ''),
		        u.times_per_week, u.sort_order, u.created_at
		 FROM updated u
		 LEFT JOIN workouts w ON w.id = u.workout_id`,
		id, userID, workoutID, timesPerWeek, sortOrder,
	), &rw)
	if err != nil {
		return nil, err
	}
	return &rw, nil
}

func (s *RecurringWorkoutStore) Archive(ctx context.Context, id, userID string) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE recurring_workouts SET archived_at = now()
		 WHERE id=$1 AND user_id=$2 AND archived_at IS NULL`,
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
