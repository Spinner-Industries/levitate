package db

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// alternativeCols selects an alternative row (aliased wea) with its linked
// exercise, read as a slot option is, and that exercise's movement's form
// cues and video. A deleted exercise leaves the link without details.
const alternativeCols = `
		SELECT wea.workout_exercise_id, wea.movement_id, wea.movement_name, wea.sort_order, wea.notes, wea.exercise_id::text,
		       x.id::text, x.name, x.resistance_type, x.weight_type, x.is_bilateral, x.laterality, x.is_custom,
		       COALESCE(f.pose, CASE WHEN f.id IS NULL OR (NOT f.is_custom AND f.pose_status = 'reviewed') THEN m.pose END),
		       m.notes,
		       CASE WHEN media_verified('movement', m.id, 'video', convert_to(m.video_url, 'UTF8')) THEN m.video_url END,
		       m.instructions
		FROM workout_exercise_alternatives wea
		LEFT JOIN exercises x ON x.id = wea.exercise_id AND x.deleted_at IS NULL
		LEFT JOIN movements m ON m.id = x.movement_id
		LEFT JOIN exercise_families f ON f.id = x.family_id`

func scanAlternatives(ctx context.Context, rows pgx.Rows) ([]WorkoutExerciseAlternative, error) {
	defer rows.Close()
	result := []WorkoutExerciseAlternative{}
	for rows.Next() {
		var a WorkoutExerciseAlternative
		var x AlternativeExercise
		var id, name, laterality *string
		var isBilateral, isCustom *bool
		if err := rows.Scan(&a.WorkoutExerciseID, &a.MovementID, &a.MovementName, &a.SortOrder, &a.Notes, &a.ExerciseID,
			&id, &name, &x.ResistanceType, &x.WeightType, &isBilateral, &laterality, &isCustom,
			&x.Pose, &x.MovementNotes, &x.VideoURL, &x.MovementInstructions); err != nil {
			return nil, err
		}
		if id != nil {
			x.ExerciseID, x.Name, x.IsBilateral, x.Laterality, x.IsCustom = *id, *name, *isBilateral, *laterality, *isCustom
			x.EquipmentType = EquipmentType(x.ResistanceType, x.WeightType)
			servePose(ctx, x.Pose)
			a.Exercise = &x
		}
		result = append(result, a)
	}
	return result, rows.Err()
}

// fetchAlternativesForWorkout retrieves all alternative rows for every exercise in the
// given workouts, keyed by exercise ID. One query for all exercises avoids N+1.
func (s *WorkoutStore) fetchAlternativesForWorkout(ctx context.Context, workoutIDs ...string) (map[string][]WorkoutExerciseAlternative, error) {
	rows, err := s.pool.Query(ctx, alternativeCols+`
		WHERE wea.workout_exercise_id IN (SELECT id FROM workout_exercises WHERE workout_id = ANY($1::uuid[]))
		ORDER BY wea.workout_exercise_id, wea.sort_order, wea.id`,
		workoutIDs,
	)
	if err != nil {
		return nil, err
	}
	alts, err := scanAlternatives(ctx, rows)
	if err != nil {
		return nil, err
	}
	result := map[string][]WorkoutExerciseAlternative{}
	for _, a := range alts {
		result[a.WorkoutExerciseID] = append(result[a.WorkoutExerciseID], a)
	}
	return result, nil
}

// populateAlternatives attaches alternative rows to a slice of exercises in-place.
func (s *WorkoutStore) populateAlternatives(ctx context.Context, exercises []WorkoutExercise, workoutIDs ...string) error {
	altsMap, err := s.fetchAlternativesForWorkout(ctx, workoutIDs...)
	if err != nil {
		return err
	}
	for i := range exercises {
		if alts, ok := altsMap[exercises[i].ID]; ok {
			exercises[i].Alternatives = alts
		} else {
			exercises[i].Alternatives = []WorkoutExerciseAlternative{}
		}
	}
	return nil
}

// populateExclusions attaches each movement slot's hidden exercise IDs to a
// slice of exercises in-place.
func (s *WorkoutStore) populateExclusions(ctx context.Context, exercises []WorkoutExercise, workoutIDs ...string) error {
	rows, err := s.pool.Query(ctx, `
		SELECT wee.workout_exercise_id, wee.exercise_id, x.name, x.resistance_type, x.weight_type
		FROM workout_exercise_exclusions wee
		JOIN workout_exercises we ON we.id = wee.workout_exercise_id
		JOIN exercises x ON x.id = wee.exercise_id
		WHERE we.workout_id = ANY($1::uuid[])
		ORDER BY wee.workout_exercise_id, wee.exercise_id`,
		workoutIDs,
	)
	if err != nil {
		return err
	}
	defer rows.Close()
	excluded := map[string][]SlotExerciseRef{}
	for rows.Next() {
		var exerciseID string
		var ref SlotExerciseRef
		var resistanceType, weightType *string
		if err := rows.Scan(&exerciseID, &ref.ExerciseID, &ref.Name, &resistanceType, &weightType); err != nil {
			return err
		}
		ref.EquipmentType = EquipmentType(resistanceType, weightType)
		excluded[exerciseID] = append(excluded[exerciseID], ref)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range exercises {
		exercises[i].ExcludedExerciseIDs = []string{}
		for _, ref := range excluded[exercises[i].ID] {
			exercises[i].ExcludedExerciseIDs = append(exercises[i].ExcludedExerciseIDs, ref.ExerciseID)
		}
		if isSlotKind(exercises[i].SlotKind) {
			exercises[i].ExcludedExercises = excluded[exercises[i].ID]
			if exercises[i].ExcludedExercises == nil {
				exercises[i].ExcludedExercises = []SlotExerciseRef{}
			}
		}
	}
	return nil
}

// SetExerciseAlternatives atomically replaces all alternative rows for an exercise
// owned by userID. Passing an empty slice clears the alternatives.
func (s *WorkoutStore) SetExerciseAlternatives(ctx context.Context, exerciseID, workoutID, userID string, alternatives []WorkoutExerciseAlternativeInput) ([]WorkoutExerciseAlternative, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err := requireLatestOwnedVersion(ctx, tx, workoutID, userID); err != nil {
		return nil, err
	}

	var exWorkoutID string
	if err := tx.QueryRow(ctx,
		`SELECT workout_id FROM workout_exercises WHERE id=$1`, exerciseID,
	).Scan(&exWorkoutID); err != nil {
		return nil, err
	}
	if exWorkoutID != workoutID {
		return nil, pgx.ErrNoRows
	}
	if len(alternatives) > 0 {
		var slotKind string
		if err := tx.QueryRow(ctx, `SELECT slot_kind FROM workout_exercises WHERE id=$1`, exerciseID).Scan(&slotKind); err != nil {
			return nil, err
		}
		if isSlotKind(slotKind) {
			return nil, slotRule("a " + slotKind + " slot cannot have alternatives")
		}
	}

	if _, err := tx.Exec(ctx,
		`DELETE FROM workout_exercise_alternatives WHERE workout_exercise_id = $1`, exerciseID,
	); err != nil {
		return nil, err
	}

	alternatives, err = resolveAlternatives(ctx, tx, userID, alternatives)
	if err != nil {
		return nil, err
	}
	for _, alt := range alternatives {
		if _, err := tx.Exec(ctx, `
			INSERT INTO workout_exercise_alternatives
			  (workout_exercise_id, movement_id, movement_name, sort_order, notes, exercise_id)
			VALUES ($1,$2,$3,$4,$5,$6)`,
			exerciseID, alt.MovementID, alt.MovementName, alt.SortOrder, alt.Notes, alt.ExerciseID,
		); err != nil {
			return nil, missingReference(err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, alternativeCols+`
		WHERE wea.workout_exercise_id = $1
		ORDER BY wea.sort_order, wea.id`,
		exerciseID,
	)
	if err != nil {
		return nil, err
	}
	return scanAlternatives(ctx, rows)
}

// CheckAlternatives checks alternatives userID is about to save, as
// SetExerciseAlternatives would, so a write can be refused before anything
// else of it is stored.
func (s *WorkoutStore) CheckAlternatives(ctx context.Context, userID string, alternatives []WorkoutExerciseAlternativeInput) error {
	_, err := resolveAlternatives(ctx, s.pool, userID, alternatives)
	return err
}

// resolveAlternatives returns alternatives with each linked one's movement
// and name taken from its exercise. A link must name an exercise userID can
// see that has a movement, an unlinked one a movement, and an exercise lists
// an alternative once. Unlinked rows have no unique key in the database, so
// this is what keeps them from repeating a movement.
func resolveAlternatives(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, userID string, alternatives []WorkoutExerciseAlternativeInput) ([]WorkoutExerciseAlternativeInput, error) {
	resolved := slices.Clone(alternatives)
	var linked, unlinked []string
	for i := range resolved {
		alt := &resolved[i]
		if alt.ExerciseID == nil {
			if uuid.Validate(alt.MovementID) != nil {
				return nil, slotRule("an alternative needs a movement_id or an exercise_id")
			}
			if slices.Contains(unlinked, alt.MovementID) {
				return nil, slotRule("an exercise cannot list the same alternative twice")
			}
			unlinked = append(unlinked, alt.MovementID)
			continue
		}
		if uuid.Validate(*alt.ExerciseID) != nil {
			return nil, slotRule("exercise_id must be an exercise you can see")
		}
		if slices.Contains(linked, *alt.ExerciseID) {
			return nil, slotRule("an exercise cannot list the same alternative twice")
		}
		linked = append(linked, *alt.ExerciseID)
		if err := q.QueryRow(ctx, `
			SELECT movement_id::text, name FROM exercises
			WHERE id = $1 AND movement_id IS NOT NULL AND deleted_at IS NULL
			  AND (catalog_status = 'approved' OR (is_custom AND created_by = $2::uuid))`,
			*alt.ExerciseID, userID,
		).Scan(&alt.MovementID, &alt.MovementName); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, slotRule("exercise_id must be an exercise you can see")
			}
			return nil, err
		}
	}
	return resolved, nil
}

// fetchIntervalsForWorkout retrieves all interval rows for every exercise in the
// given workouts, keyed by exercise ID.
func (s *WorkoutStore) fetchIntervalsForWorkout(ctx context.Context, workoutIDs ...string) (map[string]*WorkoutExerciseInterval, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT wei.id, wei.workout_exercise_id, wei.work_duration_sec, wei.rest_duration_sec, wei.rounds, wei.notes, wei.created_at
		FROM workout_exercise_intervals wei
		JOIN workout_exercises we ON we.id = wei.workout_exercise_id
		WHERE we.workout_id = ANY($1::uuid[])`,
		workoutIDs,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := map[string]*WorkoutExerciseInterval{}
	for rows.Next() {
		var iv WorkoutExerciseInterval
		if err := rows.Scan(&iv.ID, &iv.WorkoutExerciseID, &iv.WorkDurationSec, &iv.RestDurationSec, &iv.Rounds, &iv.Notes, &iv.CreatedAt); err != nil {
			return nil, err
		}
		result[iv.WorkoutExerciseID] = &iv
	}
	return result, rows.Err()
}

// populateIntervals attaches interval rows to a slice of exercises in-place.
func (s *WorkoutStore) populateIntervals(ctx context.Context, exercises []WorkoutExercise, workoutIDs ...string) error {
	ivMap, err := s.fetchIntervalsForWorkout(ctx, workoutIDs...)
	if err != nil {
		return err
	}
	for i := range exercises {
		if iv, ok := ivMap[exercises[i].ID]; ok {
			exercises[i].Interval = iv
		}
	}
	return nil
}

// SetExerciseInterval upserts the interval prescription for an exercise owned by userID.
func (s *WorkoutStore) SetExerciseInterval(ctx context.Context, exerciseID, workoutID, userID string, input WorkoutExerciseIntervalInput) (*WorkoutExerciseInterval, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err := requireLatestOwnedVersion(ctx, tx, workoutID, userID); err != nil {
		return nil, err
	}

	var exWorkoutID string
	if err := tx.QueryRow(ctx,
		`SELECT workout_id FROM workout_exercises WHERE id=$1`, exerciseID,
	).Scan(&exWorkoutID); err != nil {
		return nil, err
	}
	if exWorkoutID != workoutID {
		return nil, pgx.ErrNoRows
	}

	if input.Rounds <= 0 {
		input.Rounds = 1
	}

	var iv WorkoutExerciseInterval
	err = tx.QueryRow(ctx, `
		INSERT INTO workout_exercise_intervals (workout_exercise_id, work_duration_sec, rest_duration_sec, rounds, notes)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (workout_exercise_id) DO UPDATE
		  SET work_duration_sec = EXCLUDED.work_duration_sec,
		      rest_duration_sec = EXCLUDED.rest_duration_sec,
		      rounds            = EXCLUDED.rounds,
		      notes             = EXCLUDED.notes
		RETURNING id, workout_exercise_id, work_duration_sec, rest_duration_sec, rounds, notes, created_at`,
		exerciseID, input.WorkDurationSec, input.RestDurationSec, input.Rounds, input.Notes,
	).Scan(&iv.ID, &iv.WorkoutExerciseID, &iv.WorkDurationSec, &iv.RestDurationSec, &iv.Rounds, &iv.Notes, &iv.CreatedAt)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &iv, nil
}

// fetchCardioForWorkout retrieves all cardio rows for every exercise in the given workouts,
// keyed by exercise ID.
func (s *WorkoutStore) fetchCardioForWorkout(ctx context.Context, workoutIDs ...string) (map[string]*WorkoutExerciseCardio, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT wec.id, wec.workout_exercise_id, wec.modality, wec.notes, wec.created_at
		FROM workout_exercise_cardio wec
		JOIN workout_exercises we ON we.id = wec.workout_exercise_id
		WHERE we.workout_id = ANY($1::uuid[])`,
		workoutIDs,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := map[string]*WorkoutExerciseCardio{}
	for rows.Next() {
		var c WorkoutExerciseCardio
		if err := rows.Scan(&c.ID, &c.WorkoutExerciseID, &c.Modality, &c.Notes, &c.CreatedAt); err != nil {
			return nil, err
		}
		result[c.WorkoutExerciseID] = &c
	}
	return result, rows.Err()
}

// populateCardio attaches cardio rows to a slice of exercises in-place.
func (s *WorkoutStore) populateCardio(ctx context.Context, exercises []WorkoutExercise, workoutIDs ...string) error {
	cardioMap, err := s.fetchCardioForWorkout(ctx, workoutIDs...)
	if err != nil {
		return err
	}
	for i := range exercises {
		if c, ok := cardioMap[exercises[i].ID]; ok {
			exercises[i].Cardio = c
		}
	}
	return nil
}

// SetExerciseCardio upserts the cardio-of-choice prescription for an exercise owned by userID.
func (s *WorkoutStore) SetExerciseCardio(ctx context.Context, exerciseID, workoutID, userID string, input WorkoutExerciseCardioInput) (*WorkoutExerciseCardio, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err := requireLatestOwnedVersion(ctx, tx, workoutID, userID); err != nil {
		return nil, err
	}

	var exWorkoutID string
	if err := tx.QueryRow(ctx,
		`SELECT workout_id FROM workout_exercises WHERE id=$1`, exerciseID,
	).Scan(&exWorkoutID); err != nil {
		return nil, err
	}
	if exWorkoutID != workoutID {
		return nil, pgx.ErrNoRows
	}

	if input.Modality == "" {
		input.Modality = "any"
	}

	var c WorkoutExerciseCardio
	err = tx.QueryRow(ctx, `
		INSERT INTO workout_exercise_cardio (workout_exercise_id, modality, notes)
		VALUES ($1, $2, $3)
		ON CONFLICT (workout_exercise_id) DO UPDATE
		  SET modality = EXCLUDED.modality,
		      notes    = EXCLUDED.notes
		RETURNING id, workout_exercise_id, modality, notes, created_at`,
		exerciseID, input.Modality, input.Notes,
	).Scan(&c.ID, &c.WorkoutExerciseID, &c.Modality, &c.Notes, &c.CreatedAt)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &c, nil
}
