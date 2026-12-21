package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

func (s *WorkoutStore) CreateSection(ctx context.Context, workoutID, userID, name string) (WorkoutSection, error) {
	return s.CreateSectionWithOptional(ctx, workoutID, userID, name, false, nil)
}

func (s *WorkoutStore) CreateSectionWithOptional(ctx context.Context, workoutID, userID, name string, isOptional bool, sessionMode *string) (WorkoutSection, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return WorkoutSection{}, err
	}
	defer tx.Rollback(ctx)

	if err := requireLatestOwnedVersion(ctx, tx, workoutID, userID); err != nil {
		return WorkoutSection{}, err
	}

	var section WorkoutSection
	err = scanWorkoutSection(tx.QueryRow(ctx, `
		INSERT INTO workout_sections (workout_id, name, sort_order, is_optional, session_mode)
		VALUES ($1, $2, (SELECT COALESCE(MAX(sort_order), -1) + 1 FROM workout_sections WHERE workout_id=$1), $3, $4)
		RETURNING id, workout_id, name, sort_order, is_optional, session_mode, created_at, updated_at`,
		workoutID, name, isOptional, sessionMode,
	), &section)
	if err != nil {
		if isSectionNameTakenErr(err) {
			return WorkoutSection{}, ErrSectionNameTaken
		}
		return WorkoutSection{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return WorkoutSection{}, err
	}
	return section, nil
}

func (s *WorkoutStore) UpdateSection(ctx context.Context, sectionID, workoutID, userID, name string) (WorkoutSection, error) {
	return s.UpdateSectionWithOptional(ctx, sectionID, workoutID, userID, name, false, nil, false)
}

// UpdateSectionWithOptional replaces session_mode only when setSessionMode is
// true, so a client that does not send it leaves it alone.
func (s *WorkoutStore) UpdateSectionWithOptional(ctx context.Context, sectionID, workoutID, userID, name string, isOptional bool, sessionMode *string, setSessionMode bool) (WorkoutSection, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return WorkoutSection{}, err
	}
	defer tx.Rollback(ctx)

	if err := requireLatestOwnedVersion(ctx, tx, workoutID, userID); err != nil {
		return WorkoutSection{}, err
	}

	var section WorkoutSection
	err = scanWorkoutSection(tx.QueryRow(ctx, `
		UPDATE workout_sections
		SET name=$1, is_optional=$2,
		    session_mode=CASE WHEN $5::boolean THEN $6::text ELSE session_mode END, updated_at=now()
		WHERE id=$3 AND workout_id=$4
		RETURNING id, workout_id, name, sort_order, is_optional, session_mode, created_at, updated_at`,
		name, isOptional, sectionID, workoutID, setSessionMode, sessionMode,
	), &section)
	if err != nil {
		if isSectionNameTakenErr(err) {
			return WorkoutSection{}, ErrSectionNameTaken
		}
		return WorkoutSection{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE workout_exercises
		SET section=lower($1), updated_at=now()
		WHERE workout_id=$2 AND section_id=$3`, name, workoutID, sectionID); err != nil {
		return WorkoutSection{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE workout_supersets
		SET section=lower($1), updated_at=now()
		WHERE workout_id=$2 AND section_id=$3`, name, workoutID, sectionID); err != nil {
		return WorkoutSection{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return WorkoutSection{}, err
	}
	return section, nil
}

// DeleteSection removes a section from a workout owned by userID. A section
// that still holds exercises or groups is refused with ErrSectionNotEmpty
// unless withContents is set, in which case they are deleted with it: every
// exercise in the section, every group in it, and those groups' members.
func (s *WorkoutStore) DeleteSection(ctx context.Context, sectionID, workoutID, userID string, withContents bool) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := requireLatestOwnedVersion(ctx, tx, workoutID, userID); err != nil {
		return err
	}

	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM workout_sections WHERE id=$1 AND workout_id=$2
		)`, sectionID, workoutID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return pgx.ErrNoRows
	}

	var inUse bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM workout_exercises WHERE workout_id=$1 AND section_id=$2
			UNION ALL
			SELECT 1 FROM workout_supersets WHERE workout_id=$1 AND section_id=$2
		)`, workoutID, sectionID).Scan(&inUse); err != nil {
		return err
	}
	if inUse && !withContents {
		return ErrSectionNotEmpty
	}
	if inUse {
		const inSection = `workout_id=$1 AND (section_id=$2 OR superset_id IN (
			SELECT id FROM workout_supersets WHERE workout_id=$1 AND section_id=$2))`
		// exercise_log_notes.exercise_id is a bare FK, as in DeleteExercise:
		// detach the notes so they do not block the delete.
		if _, err := tx.Exec(ctx, `
			UPDATE exercise_log_notes SET exercise_id=NULL
			WHERE exercise_id IN (SELECT id FROM workout_exercises WHERE `+inSection+`)`,
			workoutID, sectionID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM workout_exercises WHERE `+inSection, workoutID, sectionID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM workout_supersets WHERE workout_id=$1 AND section_id=$2`, workoutID, sectionID); err != nil {
			return err
		}
	}

	tag, err := tx.Exec(ctx, `DELETE FROM workout_sections WHERE id=$1 AND workout_id=$2`, sectionID, workoutID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return tx.Commit(ctx)
}

func (s *WorkoutStore) ReorderSections(ctx context.Context, workoutID, userID string, sectionIDs []string) ([]WorkoutSection, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if err := requireLatestOwnedVersion(ctx, tx, workoutID, userID); err != nil {
		return nil, err
	}

	rows, err := tx.Query(ctx, `SELECT id FROM workout_sections WHERE workout_id=$1`, workoutID)
	if err != nil {
		return nil, err
	}
	existing := make(map[string]struct{})
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		existing[id] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	if len(sectionIDs) != len(existing) {
		return nil, ErrInvalidSectionOrder
	}
	seen := make(map[string]struct{}, len(sectionIDs))
	for _, id := range sectionIDs {
		if _, ok := existing[id]; !ok {
			return nil, ErrInvalidSectionOrder
		}
		if _, duplicate := seen[id]; duplicate {
			return nil, ErrInvalidSectionOrder
		}
		seen[id] = struct{}{}
	}

	for sortOrder, id := range sectionIDs {
		if _, err := tx.Exec(ctx, `
			UPDATE workout_sections SET sort_order=$1, updated_at=now()
			WHERE id=$2 AND workout_id=$3`, sortOrder, id, workoutID); err != nil {
			return nil, err
		}
	}

	rows, err = tx.Query(ctx, `
		SELECT id, workout_id, name, sort_order, is_optional, session_mode, created_at, updated_at
		FROM workout_sections
		WHERE workout_id=$1
		ORDER BY sort_order, id`, workoutID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sections := make([]WorkoutSection, 0, len(sectionIDs))
	for rows.Next() {
		var section WorkoutSection
		if err := scanWorkoutSection(rows, &section); err != nil {
			return nil, err
		}
		sections = append(sections, section)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return sections, nil
}

// PrependRotatorCuffWarmup inserts the "Rotator Cuff Warm-Up" template exercises
// at the start of the workout's warmup section, shifting any existing warmup exercises up.
// Returns the full updated WorkoutDetail.
func (s *WorkoutStore) PrependRotatorCuffWarmup(ctx context.Context, workoutID, userID string) (WorkoutDetail, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return WorkoutDetail{}, err
	}
	defer tx.Rollback(ctx)

	// Verify ownership.
	if err := requireLatestOwnedVersion(ctx, tx, workoutID, userID); err != nil {
		return WorkoutDetail{}, err
	}
	warmupSectionID, canonicalSection, err := resolveWorkoutSection(ctx, tx, workoutID, "warmup", nil)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
			INSERT INTO workout_sections (workout_id, name, sort_order)
			VALUES ($1, 'Warmup', (SELECT COALESCE(MAX(sort_order), -1) + 1 FROM workout_sections WHERE workout_id=$1))
			RETURNING id, lower(name)`, workoutID).Scan(&warmupSectionID, &canonicalSection)
	}
	if err != nil {
		return WorkoutDetail{}, err
	}

	// Fetch exercises from the latest version of the built-in template.
	type templateExercise struct {
		movementID     *string
		movementName   string
		exerciseName   string
		exerciseType   string
		suggestedSets  *int
		suggestedReps  *int
		resistanceType *string
		weightType     *string
		notes          *string
	}

	rows, err := tx.Query(ctx, `
		SELECT we.movement_id, we.movement_name, we.exercise_name, we.exercise_type,
		       we.suggested_sets, we.suggested_reps, we.resistance_type, we.weight_type, we.notes
		FROM workout_exercises we
		WHERE we.workout_id = (
		    SELECT id FROM workouts
		    WHERE name = 'Rotator Cuff Warm-Up' AND workout_type = 'professional'
		    ORDER BY version DESC
		    LIMIT 1
		)
		ORDER BY we.sort_order`,
	)
	if err != nil {
		return WorkoutDetail{}, err
	}
	var templates []templateExercise
	for rows.Next() {
		var t templateExercise
		if err := rows.Scan(&t.movementID, &t.movementName, &t.exerciseName, &t.exerciseType,
			&t.suggestedSets, &t.suggestedReps, &t.resistanceType, &t.weightType, &t.notes); err != nil {
			rows.Close()
			return WorkoutDetail{}, err
		}
		templates = append(templates, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return WorkoutDetail{}, err
	}
	if len(templates) == 0 {
		return WorkoutDetail{}, pgx.ErrNoRows
	}

	n := len(templates)

	// Shift existing warmup exercises up by n so the template occupies sort_order 0..n-1.
	if _, err := tx.Exec(ctx,
		`UPDATE workout_exercises SET sort_order = sort_order + $1
		 WHERE workout_id = $2 AND section_id = $3`,
		n, workoutID, warmupSectionID,
	); err != nil {
		return WorkoutDetail{}, err
	}

	// Insert template exercises at the front of the warmup section.
	for i, t := range templates {
		if _, err := tx.Exec(ctx, `
			INSERT INTO workout_exercises
			    (workout_id, movement_id, movement_name, exercise_name, exercise_type, section, section_id,
			     sort_order, suggested_sets, suggested_reps, resistance_type, weight_type, notes)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
			workoutID, t.movementID, t.movementName, t.exerciseName, t.exerciseType,
			canonicalSection, warmupSectionID, i, t.suggestedSets, t.suggestedReps, t.resistanceType, t.weightType, t.notes,
		); err != nil {
			return WorkoutDetail{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return WorkoutDetail{}, err
	}

	return s.GetWithExercises(ctx, workoutID, userID)
}
