package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// CreateSuperset inserts a new superset into a workout owned by userID.
func (s *WorkoutStore) CreateSupersetWithSection(ctx context.Context, workoutID, userID, name, section string, sectionID *string, rounds int, isOptional bool, restBetweenExercisesSec, restAfterRoundSec int) (Superset, error) {
	return s.CreateSupersetWithSectionAndKind(ctx, workoutID, userID, name, section, sectionID, "superset", rounds, isOptional, restBetweenExercisesSec, restAfterRoundSec, 0, "")
}

func (s *WorkoutStore) CreateSupersetWithSectionAndKind(ctx context.Context, workoutID, userID, name, section string, sectionID *string, groupKind string, rounds int, isOptional bool, restBetweenExercisesSec, restAfterRoundSec, setupSec int, sideOrder string) (Superset, error) {
	groupKind = normalizeGroupKind(groupKind)
	if groupKind == "choice" {
		return Superset{}, ErrChoiceGroupInvariant
	}
	sideOrder = normalizeSideOrder(sideOrder)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Superset{}, err
	}
	defer tx.Rollback(ctx)
	if err := requireLatestOwnedVersion(ctx, tx, workoutID, userID); err != nil {
		return Superset{}, err
	}
	resolvedSectionID, canonicalSection, err := resolveWorkoutSection(ctx, tx, workoutID, section, sectionID)
	if err != nil {
		return Superset{}, err
	}

	var maxOrder int
	_ = tx.QueryRow(ctx,
		`SELECT COALESCE(MAX(sort_order), -1) FROM workout_supersets WHERE workout_id=$1 AND section_id=$2`,
		workoutID, resolvedSectionID,
	).Scan(&maxOrder)

	var sup Superset
	err = scanSuperset(tx.QueryRow(ctx,
		`INSERT INTO workout_supersets (workout_id, name, section, section_id, sort_order, rounds, group_kind, is_optional, rest_between_exercises_sec, rest_after_round_sec, setup_sec, side_order)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		 RETURNING id, workout_id, name, section, section_id, sort_order, rounds, group_kind, is_optional, rest_between_exercises_sec, rest_after_round_sec, setup_sec, side_order, created_at`,
		workoutID, name, canonicalSection, resolvedSectionID, maxOrder+1, rounds, groupKind, isOptional, restBetweenExercisesSec, restAfterRoundSec, setupSec, sideOrder,
	), &sup)
	if err != nil {
		return Superset{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Superset{}, err
	}
	return sup, nil
}

func (s *WorkoutStore) CreateSuperset(ctx context.Context, workoutID, userID, name, section string, rounds int, isOptional bool, restBetweenExercisesSec, restAfterRoundSec int) (Superset, error) {
	return s.CreateSupersetWithSection(ctx, workoutID, userID, name, section, nil, rounds, isOptional, restBetweenExercisesSec, restAfterRoundSec)
}

// UpdateSuperset edits name, rounds, is_optional, and rest timer values for a superset
// owned by userID.
func (s *WorkoutStore) UpdateSupersetWithSection(ctx context.Context, supersetID, workoutID, userID, name, section string, sectionID *string, rounds int, isOptional bool, restBetweenExercisesSec, restAfterRoundSec int) (Superset, error) {
	return s.UpdateSupersetWithSectionAndKind(ctx, supersetID, workoutID, userID, name, section, sectionID, "superset", rounds, isOptional, restBetweenExercisesSec, restAfterRoundSec, nil, nil)
}

func (s *WorkoutStore) UpdateSupersetWithSectionAndKind(ctx context.Context, supersetID, workoutID, userID, name, section string, sectionID *string, groupKind string, rounds int, isOptional bool, restBetweenExercisesSec, restAfterRoundSec int, setupSec *int, sideOrder *string) (Superset, error) {
	groupKind = normalizeGroupKind(groupKind)
	if groupKind == "choice" {
		rounds = 1
		if sideOrder != nil && *sideOrder == "per_side" {
			return Superset{}, ErrChoiceGroupPerSide
		}
		perExercise := "per_exercise"
		sideOrder = &perExercise
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Superset{}, err
	}
	defer tx.Rollback(ctx)
	if err := requireLatestOwnedVersion(ctx, tx, workoutID, userID); err != nil {
		return Superset{}, err
	}
	if groupKind == "choice" {
		var memberCount int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM workout_exercises WHERE superset_id=$1`, supersetID).Scan(&memberCount); err != nil {
			return Superset{}, err
		}
		if memberCount < 2 {
			return Superset{}, ErrChoiceGroupInvariant
		}
		var optionalCount int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM workout_exercises WHERE superset_id=$1 AND is_optional`, supersetID).Scan(&optionalCount); err != nil {
			return Superset{}, err
		}
		if optionalCount != 0 {
			return Superset{}, ErrChoiceGroupOptionalExercise
		}
	}
	if sectionID == nil && section == "" {
		if err := tx.QueryRow(ctx, `
			SELECT section, section_id FROM workout_supersets
			WHERE id=$1 AND workout_id=$2`, supersetID, workoutID,
		).Scan(&section, &sectionID); err != nil {
			return Superset{}, err
		}
	}
	resolvedSectionID, canonicalSection, err := resolveWorkoutSection(ctx, tx, workoutID, section, sectionID)
	if err != nil {
		return Superset{}, err
	}
	var sup Superset
	err = scanSuperset(tx.QueryRow(ctx, `
		UPDATE workout_supersets ws
		SET name=$1, section=$2, section_id=$3, group_kind=$4, rounds=$5, is_optional=$6, rest_between_exercises_sec=$7, rest_after_round_sec=$8, setup_sec=COALESCE($9, ws.setup_sec), side_order=COALESCE($10, ws.side_order), updated_at=now()
		WHERE ws.id=$11 AND ws.workout_id=$12
		RETURNING ws.id, ws.workout_id, ws.name, ws.section, ws.section_id, ws.sort_order, ws.rounds, ws.group_kind, ws.is_optional, ws.rest_between_exercises_sec, ws.rest_after_round_sec, ws.setup_sec, ws.side_order, ws.created_at`,
		name, canonicalSection, resolvedSectionID, groupKind, rounds, isOptional, restBetweenExercisesSec, restAfterRoundSec, setupSec, sideOrder, supersetID, workoutID,
	), &sup)
	if err != nil {
		return Superset{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Superset{}, err
	}
	return sup, nil
}

func (s *WorkoutStore) UpdateSuperset(ctx context.Context, supersetID, workoutID, userID, name string, rounds int, isOptional bool, restBetweenExercisesSec, restAfterRoundSec int) (Superset, error) {
	var section string
	var sectionID *string
	if err := s.pool.QueryRow(ctx, `SELECT section, section_id FROM workout_supersets WHERE id=$1 AND workout_id=$2`, supersetID, workoutID).Scan(&section, &sectionID); err != nil {
		return Superset{}, err
	}
	return s.UpdateSupersetWithSection(ctx, supersetID, workoutID, userID, name, section, sectionID, rounds, isOptional, restBetweenExercisesSec, restAfterRoundSec)
}

// CreateSupersetWithExercises creates a new superset and assigns the given exercises to it
// atomically in a single transaction. Returns the full updated WorkoutDetail.
func (s *WorkoutStore) CreateSupersetWithExercisesAndSection(ctx context.Context, workoutID, userID, name, section string, sectionID *string, rounds int, isOptional bool, restBetweenExercisesSec, restAfterRoundSec int, exerciseIDs []string) (WorkoutDetail, error) {
	return s.CreateSupersetWithExercisesSectionAndKind(ctx, workoutID, userID, name, section, sectionID, "superset", rounds, isOptional, restBetweenExercisesSec, restAfterRoundSec, 0, "", exerciseIDs)
}

func (s *WorkoutStore) CreateSupersetWithExercisesSectionAndKind(ctx context.Context, workoutID, userID, name, section string, sectionID *string, groupKind string, rounds int, isOptional bool, restBetweenExercisesSec, restAfterRoundSec, setupSec int, sideOrder string, exerciseIDs []string) (WorkoutDetail, error) {
	groupKind = normalizeGroupKind(groupKind)
	sideOrder = normalizeSideOrder(sideOrder)
	if groupKind == "choice" {
		if sideOrder == "per_side" {
			return WorkoutDetail{}, ErrChoiceGroupPerSide
		}
		rounds = 1
		seen := make(map[string]struct{}, len(exerciseIDs))
		for _, id := range exerciseIDs {
			seen[id] = struct{}{}
		}
		if len(seen) < 2 {
			return WorkoutDetail{}, ErrChoiceGroupInvariant
		}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return WorkoutDetail{}, err
	}
	defer tx.Rollback(ctx)

	// Verify ownership.
	if err := requireLatestOwnedVersion(ctx, tx, workoutID, userID); err != nil {
		return WorkoutDetail{}, err
	}
	resolvedSectionID, canonicalSection, err := resolveWorkoutSection(ctx, tx, workoutID, section, sectionID)
	if err != nil {
		return WorkoutDetail{}, err
	}

	// Create the superset.
	var maxOrder int
	_ = tx.QueryRow(ctx,
		`SELECT COALESCE(MAX(sort_order), -1) FROM workout_supersets WHERE workout_id=$1 AND section_id=$2`,
		workoutID, resolvedSectionID,
	).Scan(&maxOrder)

	var sup Superset
	err = scanSuperset(tx.QueryRow(ctx,
		`INSERT INTO workout_supersets (workout_id, name, section, section_id, sort_order, rounds, group_kind, is_optional, rest_between_exercises_sec, rest_after_round_sec, setup_sec, side_order)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		 RETURNING id, workout_id, name, section, section_id, sort_order, rounds, group_kind, is_optional, rest_between_exercises_sec, rest_after_round_sec, setup_sec, side_order, created_at`,
		workoutID, name, canonicalSection, resolvedSectionID, maxOrder+1, rounds, groupKind, isOptional, restBetweenExercisesSec, restAfterRoundSec, setupSec, sideOrder,
	), &sup)
	if err != nil {
		return WorkoutDetail{}, err
	}

	// Assign each exercise to the superset.
	for _, exerciseID := range exerciseIDs {
		var oldGroupID *string
		var exerciseIsOptional bool
		if err := tx.QueryRow(ctx, `SELECT superset_id, is_optional FROM workout_exercises WHERE id=$1 AND workout_id=$2 FOR UPDATE`, exerciseID, workoutID).Scan(&oldGroupID, &exerciseIsOptional); err != nil {
			return WorkoutDetail{}, missingReference(err)
		}
		if oldGroupID != nil && *oldGroupID != sup.ID {
			if err := ensureChoiceCanLoseMember(ctx, tx, oldGroupID); err != nil {
				return WorkoutDetail{}, err
			}
		}
		if groupKind == "choice" && exerciseIsOptional {
			return WorkoutDetail{}, ErrChoiceGroupOptionalExercise
		}
		tag, err := tx.Exec(ctx,
			`UPDATE workout_exercises
			 SET superset_id = $1
			 WHERE id = $2 AND workout_id = $3`,
			sup.ID, exerciseID, workoutID,
		)
		if err != nil {
			return WorkoutDetail{}, err
		}
		if tag.RowsAffected() == 0 {
			return WorkoutDetail{}, pgx.ErrNoRows
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return WorkoutDetail{}, err
	}

	// Return the full updated detail.
	return s.GetWithExercises(ctx, workoutID, userID)
}

func (s *WorkoutStore) CreateSupersetWithExercises(ctx context.Context, workoutID, userID, name, section string, rounds int, isOptional bool, restBetweenExercisesSec, restAfterRoundSec int, exerciseIDs []string) (WorkoutDetail, error) {
	return s.CreateSupersetWithExercisesAndSection(ctx, workoutID, userID, name, section, nil, rounds, isOptional, restBetweenExercisesSec, restAfterRoundSec, exerciseIDs)
}

// DeleteSuperset removes a superset from a workout owned by userID.
// Exercises in the superset have their superset_id set to NULL (they remain standalone).
func (s *WorkoutStore) DeleteSuperset(ctx context.Context, supersetID, workoutID, userID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := requireLatestOwnedVersion(ctx, tx, workoutID, userID); err != nil {
		return err
	}
	var lockedID string
	if err := tx.QueryRow(ctx, `SELECT id FROM workout_supersets WHERE id=$1 AND workout_id=$2 FOR UPDATE`, supersetID, workoutID).Scan(&lockedID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE workout_exercises SET superset_id=NULL WHERE workout_id=$1 AND superset_id=$2`, workoutID, supersetID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx,
		`DELETE FROM workout_supersets ws
		 USING workouts w
		 WHERE ws.id=$1 AND ws.workout_id=$2 AND w.id=ws.workout_id AND w.created_by=$3 AND w.deleted_at IS NULL`,
		supersetID, workoutID, userID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return tx.Commit(ctx)
}
