package db

import "context"

const latestVersionExpr = `ROW_NUMBER() OVER (PARTITION BY root_id ORDER BY version DESC) AS rn`

// ListProfessional returns the latest version of all professional (marketplace) workouts,
// optionally filtered by sport.
func (s *WorkoutStore) ListProfessional(ctx context.Context, userID string, sportID *string) ([]Workout, error) {
	sportFilter := ""
	args := []any{userID}
	if sportID != nil {
		sportFilter = " AND sport_id = $2"
		args = append(args, *sportID)
	}

	q := `
	SELECT id, name, workout_type, default_session_mode, default_rest_duration, setup_duration,
	       notes, sport_id, sport_name, created_by, root_id, version, created_at, updated_at,
	       edit_permission, catalog_status, catalog_note, origin, adaptive_enabled, source_root_id, version_author, version_reason, archived_at, exercise_count
	FROM (
	    SELECT id, name, workout_type, default_session_mode, default_rest_duration, setup_duration,
	           notes, sport_id, sport_name, created_by, root_id, version, created_at, updated_at,
	           edit_permission, catalog_status, catalog_note, origin, adaptive_enabled, source_root_id, version_author, version_reason, archived_at,
	           (SELECT COUNT(*) FROM workout_exercises WHERE workout_id = w.id) AS exercise_count,
	           w.deleted_at IS NULL AS active,
	           NOT EXISTS (SELECT 1 FROM workout_exercises we JOIN movements m ON m.id=we.movement_id WHERE we.workout_id=w.id AND m.deleted_at IS NOT NULL) AS movements_active,
	           ` + latestVersionExpr + `
	    FROM workouts w
	    WHERE workout_type = 'professional'
	      AND catalog_status = 'approved'
	      AND NOT EXISTS (SELECT 1 FROM content_access_restrictions car
	                      WHERE car.content_type='workout' AND car.root_id=w.root_id
	                        AND car.owner_user_id <> $1::uuid)` + sportFilter + `
	) ranked
	WHERE rn = 1 AND active AND movements_active
	ORDER BY name`

	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var workouts []Workout
	for rows.Next() {
		var w Workout
		if err := scanWorkoutWithCount(rows, &w); err != nil {
			return nil, err
		}
		workouts = append(workouts, w)
	}
	return workouts, rows.Err()
}

// GetPublic returns a professional workout with all exercises: an approved
// listing, or the caller's own while it is pending review or rejected.
func (s *WorkoutStore) GetPublic(ctx context.Context, id, userID string) (WorkoutDetail, error) {
	var d WorkoutDetail
	err := scanWorkout(s.pool.QueryRow(ctx,
		`SELECT `+workoutCols+` FROM workouts w
		 WHERE id=$1 AND workout_type='professional' AND w.deleted_at IS NULL
		   AND (w.catalog_status = 'approved' OR w.created_by = $2::uuid)
		   AND NOT EXISTS (SELECT 1 FROM workout_exercises we JOIN movements m ON m.id=we.movement_id WHERE we.workout_id=w.id AND m.deleted_at IS NOT NULL)
		   AND NOT EXISTS (SELECT 1 FROM content_access_restrictions car
		                   WHERE car.content_type='workout' AND car.root_id=w.root_id
		                     AND car.owner_user_id <> $2::uuid)`, id, userID,
	), &d.Workout)
	if err != nil {
		return d, err
	}

	rows, err := s.pool.Query(ctx,
		`SELECT `+workoutExerciseCols+`
		 FROM workout_exercises
		 WHERE workout_id = $1
		 ORDER BY section, sort_order, created_at`,
		id,
	)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var e WorkoutExercise
		if err := scanWorkoutExercise(ctx, rows, &e); err != nil {
			return d, err
		}
		d.Exercises = append(d.Exercises, e)
	}
	if d.Exercises == nil {
		d.Exercises = []WorkoutExercise{}
	}
	d.ExerciseCount = len(d.Exercises)

	if err := s.populateSets(ctx, d.Exercises, id); err != nil {
		return d, err
	}

	if err := s.populateAlternatives(ctx, d.Exercises, id); err != nil {
		return d, err
	}

	if err := s.populateExclusions(ctx, d.Exercises, id); err != nil {
		return d, err
	}

	if err := s.populateIntervals(ctx, d.Exercises, id); err != nil {
		return d, err
	}

	if err := s.populateCardio(ctx, d.Exercises, id); err != nil {
		return d, err
	}

	if err := s.populateSlotOptions(ctx, d.Exercises, userID); err != nil {
		return d, err
	}

	d.Supersets, err = s.fetchSupersets(ctx, id)
	if err != nil {
		return d, err
	}
	d.Sections, err = s.fetchSections(ctx, id)
	if err != nil {
		return d, err
	}
	return d, rows.Err()
}

// ListMine returns the latest version of each workout owned by userID, with
// exercise count, newest first.
//
// Workouts owned by someone else but scheduled for the user (e.g. assigned by a
// coach or by a trainer import) are deliberately NOT included here — they are
// surfaced only in the user's schedule, not under "My Workouts", since the user
// does not own them. The client still reads their full detail on demand via
// GetWithExercises, whose auth grants access to scheduled-but-unowned workouts.
//
// archived picks archived lineages: left out (ArchivedExclude, the default),
// only them, or both.
func (s *WorkoutStore) ListMine(ctx context.Context, userID string, archived ArchivedFilter) ([]Workout, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, name, workout_type, default_session_mode, default_rest_duration, setup_duration,
		        notes, sport_id, sport_name, created_by, root_id, version, created_at, updated_at,
		        edit_permission, catalog_status, catalog_note, origin, adaptive_enabled, source_root_id, version_author, version_reason, archived_at, exercise_count
		 FROM (
		     SELECT id, name, workout_type, default_session_mode, default_rest_duration, setup_duration,
		            notes, sport_id, sport_name, created_by, root_id, version, created_at, updated_at,
		            edit_permission, catalog_status, catalog_note, origin, adaptive_enabled, source_root_id, version_author, version_reason, archived_at,
		            (SELECT COUNT(*) FROM workout_exercises WHERE workout_id = w.id) AS exercise_count,
		            w.deleted_at IS NULL AS active,
		            NOT EXISTS (SELECT 1 FROM workout_exercises we JOIN movements m ON m.id=we.movement_id WHERE we.workout_id=w.id AND m.deleted_at IS NOT NULL) AS movements_active,
		            `+latestVersionExpr+`
		     FROM workouts w
		     WHERE created_by = $1
		 ) combined
		 WHERE rn = 1 AND active AND movements_active`+archived.where()+`
		 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var workouts []Workout
	for rows.Next() {
		var w Workout
		if err := scanWorkoutWithCount(rows, &w); err != nil {
			return nil, err
		}
		workouts = append(workouts, w)
	}
	return workouts, rows.Err()
}
