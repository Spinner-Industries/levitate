package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ── Professional workout library ─────────────────────────────────────────────

// AddToLibrary adds a professional workout (by its specific version ID) to the user's
// library. The library entry tracks the root_id so the user always sees the latest version.
// Returns the workout that was added, or ErrAlreadyInLibrary if it is already present.
func (s *WorkoutStore) AddToLibrary(ctx context.Context, userID, workoutID string) (Workout, error) {
	// Fetch workout — must exist, be professional, and be an approved listing
	// unless it is the caller's own.
	var w Workout
	if err := scanWorkout(s.pool.QueryRow(ctx,
		`SELECT `+workoutCols+` FROM workouts w WHERE id = $1 AND workout_type = 'professional' AND w.deleted_at IS NULL
		 AND (w.catalog_status = 'approved' OR w.created_by = $2::uuid)
		 AND NOT EXISTS (SELECT 1 FROM workout_exercises we JOIN movements m ON m.id=we.movement_id WHERE we.workout_id=w.id AND m.deleted_at IS NOT NULL)
		 AND NOT EXISTS (SELECT 1 FROM content_access_restrictions car
		                 WHERE car.content_type='workout' AND car.root_id=w.root_id
		                   AND car.owner_user_id <> $2::uuid)`, workoutID, userID,
	), &w); err != nil {
		return Workout{}, err
	}

	_, err := s.pool.Exec(ctx,
		`INSERT INTO user_workout_library (user_id, workout_root_id, source)
		 VALUES ($1, $2, 'marketplace')`,
		userID, w.RootID,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Workout{}, ErrAlreadyInLibrary
		}
		return Workout{}, err
	}

	_ = s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM workout_exercises WHERE workout_id = $1`, w.ID,
	).Scan(&w.ExerciseCount)

	return w, nil
}

// RemoveFromLibrary removes a workout (identified by any version's id) from the user's library.
func (s *WorkoutStore) RemoveFromLibrary(ctx context.Context, userID, workoutID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM user_workout_library
		 WHERE user_id = $1
		   AND workout_root_id = (SELECT root_id FROM workouts WHERE id = $2)`,
		userID, workoutID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// ListLibrary returns the latest version of each professional workout in the user's library,
// ordered by when they were added (most recent first).
func (s *WorkoutStore) ListLibrary(ctx context.Context, userID string) ([]Workout, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT w.id, w.name, w.workout_type, w.default_session_mode, w.default_rest_duration, w.setup_duration,
		       w.notes, w.sport_id, w.sport_name, w.created_by, w.root_id, w.version,
		       w.created_at, w.updated_at, w.edit_permission, w.catalog_status, w.catalog_note, w.origin, w.adaptive_enabled, w.source_root_id, w.version_author, w.version_reason, w.archived_at,
		       (SELECT COUNT(*) FROM workout_exercises WHERE workout_id = w.id) AS exercise_count
		FROM user_workout_library ul
		JOIN (
		    SELECT DISTINCT ON (root_id)
		           id, name, workout_type, default_session_mode, default_rest_duration, setup_duration,
		           notes, sport_id, sport_name, created_by, root_id, version, created_at, updated_at,
		           edit_permission, catalog_status, catalog_note, origin, adaptive_enabled, source_root_id, version_author, version_reason, archived_at, deleted_at
		    FROM workouts w
		    WHERE workout_type = 'professional'
		    ORDER BY root_id, version DESC
		) w ON w.root_id = ul.workout_root_id
		WHERE ul.user_id = $1
		  AND w.deleted_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM workout_exercises we JOIN movements m ON m.id=we.movement_id WHERE we.workout_id=w.id AND m.deleted_at IS NOT NULL)
		  AND NOT EXISTS (SELECT 1 FROM content_access_restrictions car
		                  WHERE car.content_type='workout' AND car.root_id=w.root_id
		                    AND car.owner_user_id <> $1::uuid)
		ORDER BY ul.created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var workouts []Workout
	for rows.Next() {
		var wo Workout
		if err := scanWorkoutWithCount(rows, &wo); err != nil {
			return nil, err
		}
		workouts = append(workouts, wo)
	}
	return workouts, rows.Err()
}
