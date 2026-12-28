package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// AddExercise inserts a new exercise into a workout owned by userID.
func (s *WorkoutStore) AddExerciseWithSection(ctx context.Context, workoutID, userID string,
	movementID *string, movementName, exerciseName, exerciseType, section string, sectionID *string,
	suggestedSets, suggestedReps *int, resistanceType, weightType *string, laterality string,
	suggestedDuration *int, suggestedDistance *float64, distanceUnit *string,
	restDuration *int, interSideRestSec *int, notes *string, supersetID *string,
	photo []byte, videoURL *string,
) (WorkoutExercise, error) {
	return s.AddExerciseWithSectionAndOptional(ctx, workoutID, userID, movementID, movementName, exerciseName, exerciseType, section, sectionID,
		suggestedSets, suggestedReps, resistanceType, weightType, laterality, suggestedDuration, suggestedDistance,
		distanceUnit, restDuration, interSideRestSec, notes, supersetID, false, photo, videoURL)
}

func (s *WorkoutStore) AddExerciseWithSectionAndOptional(ctx context.Context, workoutID, userID string,
	movementID *string, movementName, exerciseName, exerciseType, section string, sectionID *string,
	suggestedSets, suggestedReps *int, resistanceType, weightType *string, laterality string,
	suggestedDuration *int, suggestedDistance *float64, distanceUnit *string,
	restDuration *int, interSideRestSec *int, notes *string, supersetID *string, isOptional bool,
	photo []byte, videoURL *string,
) (WorkoutExercise, error) {
	return s.AddExerciseWithSlot(ctx, workoutID, userID, movementID, movementName, exerciseName, exerciseType, section, sectionID,
		suggestedSets, suggestedReps, resistanceType, weightType, laterality, suggestedDuration, suggestedDistance,
		distanceUnit, restDuration, interSideRestSec, notes, supersetID, isOptional, photo, videoURL, SlotInput{}, nil)
}

// AddExerciseWithSlot inserts an exercise, applies its movement slot fields
// and, when sets is non-nil, writes its sets, all in one
// transaction, so a write that breaks a slot rule leaves nothing behind.
func (s *WorkoutStore) AddExerciseWithSlot(ctx context.Context, workoutID, userID string,
	movementID *string, movementName, exerciseName, exerciseType, section string, sectionID *string,
	suggestedSets, suggestedReps *int, resistanceType, weightType *string, laterality string,
	suggestedDuration *int, suggestedDistance *float64, distanceUnit *string,
	restDuration *int, interSideRestSec *int, notes *string, supersetID *string, isOptional bool,
	photo []byte, videoURL *string, slot SlotInput, sets *[]WorkoutExerciseSetInput,
) (WorkoutExercise, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return WorkoutExercise{}, err
	}
	defer tx.Rollback(ctx)
	if err := requireLatestOwnedVersion(ctx, tx, workoutID, userID); err != nil {
		return WorkoutExercise{}, err
	}
	if err := validateChoiceAssignment(ctx, tx, supersetID, isOptional); err != nil {
		return WorkoutExercise{}, err
	}
	resolvedSectionID, canonicalSection, err := resolveWorkoutSection(ctx, tx, workoutID, section, sectionID)
	if err != nil {
		return WorkoutExercise{}, err
	}

	var maxOrder int
	_ = tx.QueryRow(ctx,
		`SELECT COALESCE(MAX(sort_order), -1) FROM workout_exercises WHERE workout_id=$1 AND section_id=$2`,
		workoutID, resolvedSectionID,
	).Scan(&maxOrder)

	var e WorkoutExercise
	err = scanWorkoutExercise(ctx, tx.QueryRow(ctx,
		`INSERT INTO workout_exercises
		 (workout_id, movement_id, movement_name, exercise_name, exercise_type, section, section_id, sort_order,
		  suggested_sets, suggested_reps, resistance_type, weight_type, laterality, is_bilateral,
		  suggested_duration, suggested_distance, distance_unit, rest_duration, inter_side_rest_sec,
		  notes, superset_id, is_optional, video_url, photo)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,($13::text = 'bilateral'),$14,$15,$16,$17,$18,$19,$20,$21,$22,$23)
		 RETURNING `+workoutExerciseCols,
		workoutID, movementID, movementName, exerciseName, exerciseType, canonicalSection, resolvedSectionID, maxOrder+1,
		suggestedSets, suggestedReps, resistanceType, weightType, laterality,
		suggestedDuration, suggestedDistance, distanceUnit, restDuration, interSideRestSec,
		notes, supersetID, isOptional, videoURL, photo,
	), &e)
	if err != nil {
		return WorkoutExercise{}, missingReference(err)
	}
	if err := finishExerciseWrite(ctx, tx, &e, slot, sets); err != nil {
		return WorkoutExercise{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return WorkoutExercise{}, err
	}
	return e, nil
}

// finishExerciseWrite applies the slot fields and sets of an exercise write
// inside its transaction, then refreshes e with what was stored.
func finishExerciseWrite(ctx context.Context, tx pgx.Tx, e *WorkoutExercise, slot SlotInput, sets *[]WorkoutExerciseSetInput) error {
	changed, err := applySlot(ctx, tx, e.ID, slot)
	if err != nil {
		return err
	}
	if changed {
		if err := scanWorkoutExercise(ctx, tx.QueryRow(ctx,
			`SELECT `+workoutExerciseCols+` FROM workout_exercises WHERE id = $1`, e.ID), e); err != nil {
			return err
		}
	}
	e.ExcludedExerciseIDs = []string{}
	if err := scanStrings(ctx, tx, &e.ExcludedExerciseIDs,
		`SELECT exercise_id::text FROM workout_exercise_exclusions WHERE workout_exercise_id = $1 ORDER BY exercise_id`, e.ID); err != nil {
		return err
	}
	if sets != nil {
		if err := writeExerciseSets(ctx, tx, e.ID, *sets); err != nil {
			return err
		}
		if e.Sets, err = readExerciseSets(ctx, tx, e.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *WorkoutStore) AddExercise(ctx context.Context, workoutID, userID string,
	movementID *string, movementName, exerciseName, exerciseType, section string,
	suggestedSets, suggestedReps *int, resistanceType, weightType *string, laterality string,
	suggestedDuration *int, suggestedDistance *float64, distanceUnit *string,
	restDuration *int, interSideRestSec *int, notes *string, supersetID *string,
	photo []byte, videoURL *string,
) (WorkoutExercise, error) {
	return s.AddExerciseWithSection(ctx, workoutID, userID, movementID, movementName, exerciseName, exerciseType, section, nil,
		suggestedSets, suggestedReps, resistanceType, weightType, laterality, suggestedDuration, suggestedDistance,
		distanceUnit, restDuration, interSideRestSec, notes, supersetID, photo, videoURL)
}

// UpdateExercise modifies an exercise within a workout owned by userID.
// updatePhoto controls whether the photo column is changed: true replaces it with photo
// (nil clears it), false leaves the existing value untouched.
func (s *WorkoutStore) UpdateExerciseWithSection(ctx context.Context, exerciseID, workoutID, userID string,
	movementID *string, movementName, exerciseName, exerciseType, section string, sectionID *string,
	suggestedSets, suggestedReps *int, resistanceType, weightType *string, laterality *string, isBilateral *bool,
	suggestedDuration *int, suggestedDistance *float64, distanceUnit *string,
	restDuration *int, interSideRestSec *int, notes *string, supersetID *string,
	updatePhoto bool, photo []byte, videoURL *string,
) (WorkoutExercise, error) {
	return s.UpdateExerciseWithSectionAndOptional(ctx, exerciseID, workoutID, userID, movementID, movementName, exerciseName, exerciseType, section, sectionID,
		suggestedSets, suggestedReps, resistanceType, weightType, laterality, isBilateral, suggestedDuration, suggestedDistance, distanceUnit,
		restDuration, interSideRestSec, notes, supersetID, false, updatePhoto, photo, videoURL)
}

func (s *WorkoutStore) UpdateExerciseWithSectionAndOptional(ctx context.Context, exerciseID, workoutID, userID string,
	movementID *string, movementName, exerciseName, exerciseType, section string, sectionID *string,
	suggestedSets, suggestedReps *int, resistanceType, weightType *string, laterality *string, isBilateral *bool,
	suggestedDuration *int, suggestedDistance *float64, distanceUnit *string,
	restDuration *int, interSideRestSec *int, notes *string, supersetID *string, isOptional bool,
	updatePhoto bool, photo []byte, videoURL *string,
) (WorkoutExercise, error) {
	return s.UpdateExerciseWithSlot(ctx, exerciseID, workoutID, userID, movementID, movementName, exerciseName, exerciseType, section, sectionID,
		suggestedSets, suggestedReps, resistanceType, weightType, laterality, isBilateral, suggestedDuration, suggestedDistance, distanceUnit,
		restDuration, interSideRestSec, notes, supersetID, isOptional, updatePhoto, photo, videoURL, SlotInput{}, nil)
}

// UpdateExerciseWithSlot is UpdateExerciseWithSectionAndOptional plus the
// movement slot fields and, when sets is non-nil, the exercise's
// sets, all in one transaction. Omitted slot fields keep their stored values.
func (s *WorkoutStore) UpdateExerciseWithSlot(ctx context.Context, exerciseID, workoutID, userID string,
	movementID *string, movementName, exerciseName, exerciseType, section string, sectionID *string,
	suggestedSets, suggestedReps *int, resistanceType, weightType *string, laterality *string, isBilateral *bool,
	suggestedDuration *int, suggestedDistance *float64, distanceUnit *string,
	restDuration *int, interSideRestSec *int, notes *string, supersetID *string, isOptional bool,
	updatePhoto bool, photo []byte, videoURL *string, slot SlotInput, sets *[]WorkoutExerciseSetInput,
) (WorkoutExercise, error) {
	// Verify ownership before mutating. Doing this as a separate query avoids a
	// JOIN in the UPDATE statement whose shared column names (id, notes, created_at)
	// make the RETURNING clause ambiguous (SQLSTATE 42702).
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return WorkoutExercise{}, err
	}
	defer tx.Rollback(ctx)
	if err := requireLatestOwnedVersion(ctx, tx, workoutID, userID); err != nil {
		return WorkoutExercise{}, err
	}
	var oldSupersetID *string
	var currentLaterality string
	if err := tx.QueryRow(ctx, `SELECT superset_id, laterality FROM workout_exercises WHERE id=$1 AND workout_id=$2 FOR UPDATE`, exerciseID, workoutID).Scan(&oldSupersetID, &currentLaterality); err != nil {
		return WorkoutExercise{}, err
	}
	changingGroup := (oldSupersetID == nil) != (supersetID == nil) || (oldSupersetID != nil && supersetID != nil && *oldSupersetID != *supersetID)
	if changingGroup {
		if err := ensureChoiceCanLoseMember(ctx, tx, oldSupersetID); err != nil {
			return WorkoutExercise{}, err
		}
	}
	if err := validateChoiceAssignment(ctx, tx, supersetID, isOptional); err != nil {
		return WorkoutExercise{}, err
	}
	if sectionID == nil && section == "" {
		if err := tx.QueryRow(ctx, `
			SELECT section, section_id FROM workout_exercises
			WHERE id=$1 AND workout_id=$2`, exerciseID, workoutID,
		).Scan(&section, &sectionID); err != nil {
			return WorkoutExercise{}, err
		}
	}
	resolvedSectionID, canonicalSection, err := resolveWorkoutSection(ctx, tx, workoutID, section, sectionID)
	if err != nil {
		return WorkoutExercise{}, err
	}

	var e WorkoutExercise
	err = scanWorkoutExercise(ctx, tx.QueryRow(ctx,
		`UPDATE workout_exercises
		 SET movement_id=$1, movement_name=$2, exercise_name=$3, exercise_type=$4, section=$5, section_id=$6,
		     suggested_sets=$7, suggested_reps=$8, resistance_type=$9, weight_type=$10, laterality=$11, is_bilateral=($11::text = 'bilateral'),
		     suggested_duration=$12, suggested_distance=$13, distance_unit=$14,
		     rest_duration=$15, inter_side_rest_sec=$16, notes=$17, superset_id=$18, is_optional=$19,
		     video_url=$20,
		     photo = CASE WHEN $21 THEN $22 ELSE photo END,
		     updated_at=now()
		 WHERE id=$23 AND workout_id=$24
		 RETURNING `+workoutExerciseCols,
		movementID, movementName, exerciseName, exerciseType, canonicalSection, resolvedSectionID,
		suggestedSets, suggestedReps, resistanceType, weightType, ResolveLaterality(laterality, isBilateral, currentLaterality),
		suggestedDuration, suggestedDistance, distanceUnit,
		restDuration, interSideRestSec, notes, supersetID, isOptional,
		videoURL, updatePhoto, photo, exerciseID, workoutID,
	), &e)
	if err != nil {
		return WorkoutExercise{}, missingReference(err)
	}
	if err := finishExerciseWrite(ctx, tx, &e, slot, sets); err != nil {
		return WorkoutExercise{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return WorkoutExercise{}, err
	}
	return e, nil
}

func (s *WorkoutStore) UpdateExercise(ctx context.Context, exerciseID, workoutID, userID string,
	movementID *string, movementName, exerciseName, exerciseType, section string,
	suggestedSets, suggestedReps *int, resistanceType, weightType *string, laterality *string, isBilateral *bool,
	suggestedDuration *int, suggestedDistance *float64, distanceUnit *string,
	restDuration *int, interSideRestSec *int, notes *string, supersetID *string,
	updatePhoto bool, photo []byte, videoURL *string,
) (WorkoutExercise, error) {
	return s.UpdateExerciseWithSection(ctx, exerciseID, workoutID, userID, movementID, movementName, exerciseName,
		exerciseType, section, nil, suggestedSets, suggestedReps, resistanceType, weightType, laterality, isBilateral,
		suggestedDuration, suggestedDistance, distanceUnit, restDuration, interSideRestSec, notes, supersetID,
		updatePhoto, photo, videoURL)
}

// ReorderExercises sets sort_order for a subset of exercises based on their position in exerciseIDs.
// Only exercises belonging to workoutID and owned by userID are updated; others are silently skipped.
func (s *WorkoutStore) ReorderExercises(ctx context.Context, workoutID, userID string, exerciseIDs []string) ([]WorkoutExercise, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err := requireLatestOwnedVersion(ctx, tx, workoutID, userID); err != nil {
		return nil, err
	}

	for i, id := range exerciseIDs {
		if _, err := tx.Exec(ctx,
			`UPDATE workout_exercises SET sort_order=$1, updated_at=now() WHERE id=$2 AND workout_id=$3`,
			i, id, workoutID,
		); err != nil {
			return nil, missingReference(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx,
		`SELECT `+workoutExerciseCols+`
		 FROM workout_exercises WHERE workout_id=$1 ORDER BY section, sort_order, created_at`,
		workoutID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var exercises []WorkoutExercise
	for rows.Next() {
		var e WorkoutExercise
		if err := scanWorkoutExercise(ctx, rows, &e); err != nil {
			return nil, err
		}
		exercises = append(exercises, e)
	}
	return exercises, rows.Err()
}

// DeleteExercise removes an exercise from a workout owned by userID.
func (s *WorkoutStore) DeleteExercise(ctx context.Context, exerciseID, workoutID, userID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := requireLatestOwnedVersion(ctx, tx, workoutID, userID); err != nil {
		return err
	}
	var supersetID *string
	if err := tx.QueryRow(ctx, `
		SELECT we.superset_id FROM workout_exercises we
		JOIN workouts w ON w.id=we.workout_id
		WHERE we.id=$1 AND we.workout_id=$2 AND w.created_by=$3 AND w.deleted_at IS NULL
		FOR UPDATE OF we, w`, exerciseID, workoutID, userID).Scan(&supersetID); err != nil {
		return err
	}
	if err := ensureChoiceCanLoseMember(ctx, tx, supersetID); err != nil {
		return err
	}
	// exercise_log_notes.exercise_id is a bare FK, so a note logged against
	// this exercise would block the delete. Detach it; the note keeps its
	// movement name, like set logs (ON DELETE SET NULL).
	if _, err := tx.Exec(ctx, `UPDATE exercise_log_notes SET exercise_id=NULL WHERE exercise_id=$1`, exerciseID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx,
		`DELETE FROM workout_exercises we
		 USING workouts w
		 WHERE we.id=$1 AND we.workout_id=$2 AND w.id=we.workout_id AND w.created_by=$3 AND w.deleted_at IS NULL`,
		exerciseID, workoutID, userID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return tx.Commit(ctx)
}

// SetExerciseOptional marks an exercise of a workout owned by userID optional
// or required and changes nothing else, so a client that holds only part of
// the row can toggle it. A choice group takes no optional member.
func (s *WorkoutStore) SetExerciseOptional(ctx context.Context, exerciseID, workoutID, userID string, optional bool) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := requireLatestOwnedVersion(ctx, tx, workoutID, userID); err != nil {
		return err
	}
	var groupID *string
	if err := tx.QueryRow(ctx,
		`SELECT superset_id FROM workout_exercises WHERE id=$1 AND workout_id=$2 FOR UPDATE`, exerciseID, workoutID,
	).Scan(&groupID); err != nil {
		return err
	}
	if err := validateChoiceAssignment(ctx, tx, groupID, optional); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE workout_exercises SET is_optional=$3, updated_at=now() WHERE id=$1 AND workout_id=$2`,
		exerciseID, workoutID, optional,
	); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
