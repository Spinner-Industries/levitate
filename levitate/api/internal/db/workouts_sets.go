package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// fetchSetsForWorkout retrieves all per-set prescription rows for every exercise
// in the given workouts, keyed by exercise ID. One query for all exercises avoids N+1.
func (s *WorkoutStore) fetchSetsForWorkout(ctx context.Context, workoutIDs ...string) (map[string][]WorkoutExerciseSet, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT wes.id, wes.workout_exercise_id, wes.set_index, wes.set_type,
		       wes.reps_lo, wes.reps_hi, wes.duration_sec, wes.tempo,
		       wes.target_rpe_lo, wes.target_rpe_hi, wes.target_rir_lo, wes.target_rir_hi, wes.target_weight, wes.target_weight_unit, wes.weight_hint,
		       wes.rest_after_sec, wes.notes, wes.created_at
		FROM workout_exercise_sets wes
		JOIN workout_exercises we ON we.id = wes.workout_exercise_id
		WHERE we.workout_id = ANY($1::uuid[])
		ORDER BY wes.workout_exercise_id, wes.set_index`,
		workoutIDs,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := map[string][]WorkoutExerciseSet{}
	for rows.Next() {
		var set WorkoutExerciseSet
		if err := rows.Scan(
			&set.ID, &set.WorkoutExerciseID, &set.SetIndex, &set.SetType,
			&set.RepsLo, &set.RepsHi, &set.DurationSec, &set.Tempo,
			&set.TargetRpeLo, &set.TargetRpeHi, &set.TargetRirLo, &set.TargetRirHi, &set.TargetWeight, &set.TargetWeightUnit, &set.WeightHint,
			&set.RestAfterSec, &set.Notes, &set.CreatedAt,
		); err != nil {
			return nil, err
		}
		result[set.WorkoutExerciseID] = append(result[set.WorkoutExerciseID], set)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	loads, err := fetchSetLoads(ctx, s.pool, "we.workout_id", workoutIDs...)
	if err != nil {
		return nil, err
	}
	for _, sets := range result {
		attachSetLoads(sets, loads)
	}
	return result, nil
}

// fetchSetLoads returns the per-equipment loads of every set whose filter
// column ("we.workout_id" or "wes.workout_exercise_id") is one of ids, keyed
// by set ID.
func fetchSetLoads(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, filter string, ids ...string) (map[string][]WorkoutExerciseSetLoad, error) {
	rows, err := q.Query(ctx, `
		SELECT l.workout_exercise_set_id, l.equipment_type, l.target_weight, l.target_weight_unit
		FROM workout_exercise_set_loads l
		JOIN workout_exercise_sets wes ON wes.id = l.workout_exercise_set_id
		JOIN workout_exercises we ON we.id = wes.workout_exercise_id
		WHERE `+filter+` = ANY($1::uuid[])
		ORDER BY l.workout_exercise_set_id, l.equipment_type`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string][]WorkoutExerciseSetLoad{}
	for rows.Next() {
		var setID string
		var load WorkoutExerciseSetLoad
		if err := rows.Scan(&setID, &load.EquipmentType, &load.TargetWeight, &load.TargetWeightUnit); err != nil {
			return nil, err
		}
		result[setID] = append(result[setID], load)
	}
	return result, rows.Err()
}

// attachSetLoads sets each set's Loads from loads, keyed by set ID.
func attachSetLoads(sets []WorkoutExerciseSet, loads map[string][]WorkoutExerciseSetLoad) {
	for i := range sets {
		if l, ok := loads[sets[i].ID]; ok {
			sets[i].Loads = l
		} else {
			sets[i].Loads = []WorkoutExerciseSetLoad{}
		}
	}
}

// populateSets attaches per-set rows to a slice of exercises in-place.
func (s *WorkoutStore) populateSets(ctx context.Context, exercises []WorkoutExercise, workoutIDs ...string) error {
	setsMap, err := s.fetchSetsForWorkout(ctx, workoutIDs...)
	if err != nil {
		return err
	}
	for i := range exercises {
		if sets, ok := setsMap[exercises[i].ID]; ok {
			exercises[i].Sets = sets
		} else {
			exercises[i].Sets = []WorkoutExerciseSet{}
		}
	}
	return nil
}

// replaceExerciseSets deletes an exercise's set prescription and writes sets in
// its place, normalising effort (RIR/RPE) and target weight.
func replaceExerciseSets(ctx context.Context, tx pgx.Tx, exerciseID string, sets []WorkoutExerciseSetInput) error {
	if _, err := tx.Exec(ctx,
		`DELETE FROM workout_exercise_sets WHERE workout_exercise_id = $1`, exerciseID,
	); err != nil {
		return err
	}

	for _, set := range sets {
		if err := set.NormalizeEffort(); err != nil {
			return err
		}
		if err := set.NormalizeTargetWeight(); err != nil {
			return err
		}
		if err := set.NormalizeLoads(); err != nil {
			return err
		}
		setType := set.SetType
		if setType == "" {
			setType = "working"
		}
		var setID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO workout_exercise_sets
			  (workout_exercise_id, set_index, set_type, reps_lo, reps_hi, duration_sec, tempo,
			   target_rpe_lo, target_rpe_hi, target_rir_lo, target_rir_hi, target_weight, target_weight_unit,
			   weight_hint, rest_after_sec, notes)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
			RETURNING id`,
			exerciseID, set.SetIndex, setType, set.RepsLo, set.RepsHi, set.DurationSec, set.Tempo,
			set.TargetRpeLo, set.TargetRpeHi, set.TargetRirLo, set.TargetRirHi, set.TargetWeight, set.TargetWeightUnit,
			set.WeightHint, set.RestAfterSec, set.Notes,
		).Scan(&setID); err != nil {
			return err
		}
		for _, load := range set.Loads {
			if _, err := tx.Exec(ctx, `
				INSERT INTO workout_exercise_set_loads
				  (workout_exercise_set_id, equipment_type, target_weight, target_weight_unit)
				VALUES ($1, $2, $3, $4)`,
				setID, load.EquipmentType, load.TargetWeight, load.TargetWeightUnit,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

// SetExerciseSets atomically replaces all per-set prescription rows for an exercise
// owned by userID. Passing an empty slice clears the prescription. Returns
// ErrStaleWorkoutVersion when workoutID already has a newer version, so an
// edit never lands on a version the engine has superseded.
func (s *WorkoutStore) SetExerciseSets(ctx context.Context, exerciseID, workoutID, userID string, sets []WorkoutExerciseSetInput) ([]WorkoutExerciseSet, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if err := requireLatestOwnedVersion(ctx, tx, workoutID, userID); err != nil {
		return nil, err
	}

	// Verify exercise belongs to this workout.
	var exWorkoutID string
	if err := tx.QueryRow(ctx,
		`SELECT workout_id FROM workout_exercises WHERE id=$1`, exerciseID,
	).Scan(&exWorkoutID); err != nil {
		return nil, err
	}
	if exWorkoutID != workoutID {
		return nil, pgx.ErrNoRows
	}

	if err := writeExerciseSets(ctx, tx, exerciseID, sets); err != nil {
		return nil, err
	}

	// Read the sets back before committing, so once the write has committed
	// nothing after it can fail and report it as not written.
	result, err := readExerciseSets(ctx, tx, exerciseID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	if result == nil {
		result = []WorkoutExerciseSet{}
	}
	return result, nil
}
