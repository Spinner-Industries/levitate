package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Create inserts a new workout for userID. root_id and version use DB defaults (gen_random_uuid, 1).
func (s *WorkoutStore) Create(ctx context.Context, userID, name, workoutType, defaultSessionMode, editPermission string, defaultRestDuration, setupDuration int, notes, sportID *string) (Workout, error) {
	return s.CreateWithOrigin(ctx, userID, name, workoutType, defaultSessionMode, editPermission, OriginForWorkoutType(workoutType), defaultRestDuration, setupDuration, notes, sportID)
}

// CreateWithOrigin is Create with an explicit origin. adaptive_enabled starts
// true only for origin = 'ai' (ADR 031 Task 14).
func (s *WorkoutStore) CreateWithOrigin(ctx context.Context, userID, name, workoutType, defaultSessionMode, editPermission, origin string, defaultRestDuration, setupDuration int, notes, sportID *string) (Workout, error) {
	if !ValidWorkoutOrigin(origin) {
		return Workout{}, ErrInvalidWorkoutOrigin
	}
	// Enforce per-space name uniqueness.
	var dup bool
	var err error
	if workoutType == "professional" {
		dup, err = s.nameExistsInCatalog(ctx, name, "")
	} else {
		dup, err = s.nameExistsForUser(ctx, name, userID, workoutType, "")
	}
	if err != nil {
		return Workout{}, err
	}
	if dup {
		return Workout{}, ErrDuplicateName
	}

	var sportName *string
	if sportID != nil {
		if label, err := NewSportStore(s.pool).LabelFor(ctx, *sportID); err == nil {
			sportName = &label
		}
	}
	catalogStatus := "approved"
	if workoutType == "professional" {
		catalogStatus = "pending"
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Workout{}, err
	}
	defer tx.Rollback(ctx)

	var w Workout
	err = scanWorkout(tx.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, default_session_mode, default_rest_duration, setup_duration, notes, sport_id, sport_name, created_by, edit_permission, catalog_status, origin, adaptive_enabled)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		 RETURNING `+workoutCols,
		name, workoutType, defaultSessionMode, defaultRestDuration, setupDuration, notes, sportID, sportName, userID, editPermission, catalogStatus, origin, defaultAdaptiveEnabled(origin, workoutType),
	), &w)
	if err != nil {
		return Workout{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO workout_sections (workout_id, name, sort_order)
		VALUES ($1, 'Warmup', 0), ($1, 'Main', 1), ($1, 'Cooldown', 2)`, w.ID); err != nil {
		return Workout{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Workout{}, err
	}
	w.ExerciseCount = 0
	return w, nil
}

// Update creates a new version of the workout with the given metadata changes.
// All exercises and supersets are copied from the previous version.
// Old versions are never mutated; logs referencing them remain historically accurate.
func (s *WorkoutStore) Update(ctx context.Context, id, userID, name, defaultSessionMode, editPermission string, defaultRestDuration, setupDuration int, notes, sportID *string) (Workout, error) {
	var sportName *string
	if sportID != nil {
		if label, err := NewSportStore(s.pool).LabelFor(ctx, *sportID); err == nil {
			sportName = &label
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Workout{}, err
	}
	defer tx.Rollback(ctx)

	// Verify ownership and fetch current version metadata.
	var rootID string
	var currentVersion int
	var workoutType string
	err = tx.QueryRow(ctx,
		`SELECT root_id, version, workout_type FROM workouts WHERE id=$1 AND created_by=$2 AND deleted_at IS NULL FOR UPDATE`,
		id, userID,
	).Scan(&rootID, &currentVersion, &workoutType)
	if err != nil {
		return Workout{}, err
	}

	// The engine writes versions too, so the version the client edited may no
	// longer be the latest; inserting currentVersion+1 would then duplicate it.
	var stale bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM workouts WHERE root_id = $1 AND version > $2)`,
		rootID, currentVersion,
	).Scan(&stale); err != nil {
		return Workout{}, err
	}
	if stale {
		return Workout{}, ErrStaleWorkoutVersion
	}

	// Enforce per-space name uniqueness, excluding the current root_id so a
	// same-name edit (touching other fields) is not blocked.
	var dup bool
	if workoutType == "professional" {
		dup, err = s.nameExistsInCatalog(ctx, name, rootID)
	} else {
		dup, err = s.nameExistsForUser(ctx, name, userID, workoutType, rootID)
	}
	if err != nil {
		return Workout{}, err
	}
	if dup {
		return Workout{}, ErrDuplicateName
	}

	// Insert the new version, inheriting workout_type and created_by from the current row.
	var w Workout
	err = scanWorkout(tx.QueryRow(ctx,
		`INSERT INTO workouts
		   (name, workout_type, default_session_mode, default_rest_duration, setup_duration,
		    notes, sport_id, sport_name, created_by, root_id, version, edit_permission,
		    origin, adaptive_enabled, source_root_id)
		 SELECT $1, workout_type, $2, $3, $4, $5, $6, $7, created_by, $8, $9, $10,
		        origin, adaptive_enabled, source_root_id
		 FROM workouts WHERE id = $11
		 RETURNING `+workoutCols,
		name, defaultSessionMode, defaultRestDuration, setupDuration, notes, sportID, sportName,
		rootID, currentVersion+1, editPermission, id,
	), &w)
	if err != nil {
		return Workout{}, err
	}

	if _, err := copyWorkoutContent(ctx, tx, id, w.ID); err != nil {
		return Workout{}, err
	}
	if err := supersedeSuggestions(ctx, tx, w.ID); err != nil {
		return Workout{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Workout{}, err
	}

	_ = s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM workout_exercises WHERE workout_id = $1`, w.ID,
	).Scan(&w.ExerciseCount)
	return w, nil
}

// copyWorkoutContent copies sections, supersets and exercises (with their sets,
// alternatives, intervals and cardio) from one workout version into another,
// returning the old→new workout_exercise ID map.
func copyWorkoutContent(ctx context.Context, tx pgx.Tx, fromID, toID string) (map[string]string, error) {
	// Copy sections into the new version, building an old→new ID map.
	sectionIDMap := map[string]string{}
	exerciseIDMap := map[string]string{}
	sectionRows, err := tx.Query(ctx,
		`SELECT id, name, sort_order, is_optional, session_mode FROM workout_sections WHERE workout_id = $1`, fromID)
	if err != nil {
		return nil, err
	}
	type sectionRow struct {
		id, name    string
		sortOrder   int
		isOptional  bool
		sessionMode *string
	}
	var oldSections []sectionRow
	for sectionRows.Next() {
		var section sectionRow
		if err := sectionRows.Scan(&section.id, &section.name, &section.sortOrder, &section.isOptional, &section.sessionMode); err != nil {
			sectionRows.Close()
			return nil, err
		}
		oldSections = append(oldSections, section)
	}
	sectionRows.Close()

	for _, section := range oldSections {
		var newID string
		if err := tx.QueryRow(ctx,
			`INSERT INTO workout_sections (workout_id, name, sort_order, is_optional, session_mode)
			 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			toID, section.name, section.sortOrder, section.isOptional, section.sessionMode,
		).Scan(&newID); err != nil {
			return nil, err
		}
		sectionIDMap[section.id] = newID
	}

	// Copy supersets into the new version, building an old→new ID map.
	supersetIDMap := map[string]string{}
	ssRows, err := tx.Query(ctx,
		`SELECT id, name, section, section_id, sort_order, rounds, group_kind, is_optional, rest_between_exercises_sec, rest_after_round_sec, setup_sec, side_order FROM workout_supersets WHERE workout_id = $1`, fromID)
	if err != nil {
		return nil, err
	}
	type supersetRow struct {
		id, name, section       string
		oldSectionID            *string
		sortOrder               int
		rounds                  int
		groupKind               string
		isOptional              bool
		restBetweenExercisesSec int
		restAfterRoundSec       int
		setupSec                int
		sideOrder               string
	}
	var oldSupersets []supersetRow
	for ssRows.Next() {
		var r supersetRow
		if err := ssRows.Scan(&r.id, &r.name, &r.section, &r.oldSectionID, &r.sortOrder, &r.rounds, &r.groupKind, &r.isOptional, &r.restBetweenExercisesSec, &r.restAfterRoundSec, &r.setupSec, &r.sideOrder); err != nil {
			ssRows.Close()
			return nil, err
		}
		oldSupersets = append(oldSupersets, r)
	}
	ssRows.Close()

	for _, ss := range oldSupersets {
		var newSectionID *string
		if ss.oldSectionID != nil {
			if mapped, ok := sectionIDMap[*ss.oldSectionID]; ok {
				newSectionID = &mapped
			}
		}
		var newID string
		if err := tx.QueryRow(ctx,
			`INSERT INTO workout_supersets (workout_id, name, section, section_id, sort_order, rounds, group_kind, is_optional, rest_between_exercises_sec, rest_after_round_sec, setup_sec, side_order)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING id`,
			toID, ss.name, ss.section, newSectionID, ss.sortOrder, ss.rounds, ss.groupKind, ss.isOptional, ss.restBetweenExercisesSec, ss.restAfterRoundSec, ss.setupSec, ss.sideOrder,
		).Scan(&newID); err != nil {
			return nil, err
		}
		supersetIDMap[ss.id] = newID
	}

	// Copy exercises into the new version, remapping section_id and superset_id references.
	exRows, err := tx.Query(ctx,
		`SELECT id, movement_id, movement_name, exercise_name, exercise_type, section, section_id,
		        sort_order, suggested_sets, suggested_reps, resistance_type, weight_type, laterality,
		        suggested_duration, suggested_distance, distance_unit, rest_duration, inter_side_rest_sec,
		        notes, superset_id, is_optional, slot_kind, default_exercise_id, family_id, muscle_groups
		 FROM workout_exercises WHERE workout_id = $1`, fromID)
	if err != nil {
		return nil, err
	}
	type exRow struct {
		id                           string
		movementID                   *string
		movementName, exerciseName   string
		exerciseType, section        string
		oldSectionID                 *string
		sortOrder                    int
		suggestedSets, suggestedReps *int
		resistanceType, weightType   *string
		laterality                   string
		suggestedDuration            *int
		suggestedDistance            *float64
		distanceUnit                 *string
		restDuration                 *int
		interSideRestSec             *int
		notes, oldSupersetID         *string
		isOptional                   bool
		slotKind                     string
		defaultExerciseID            *string
		familyID                     *string
		muscleGroups                 []string
	}
	var exercises []exRow
	for exRows.Next() {
		var e exRow
		if err := exRows.Scan(
			&e.id, &e.movementID, &e.movementName, &e.exerciseName, &e.exerciseType, &e.section,
			&e.oldSectionID,
			&e.sortOrder, &e.suggestedSets, &e.suggestedReps, &e.resistanceType, &e.weightType, &e.laterality,
			&e.suggestedDuration, &e.suggestedDistance, &e.distanceUnit, &e.restDuration, &e.interSideRestSec,
			&e.notes, &e.oldSupersetID, &e.isOptional, &e.slotKind, &e.defaultExerciseID, &e.familyID, &e.muscleGroups,
		); err != nil {
			exRows.Close()
			return nil, err
		}
		exercises = append(exercises, e)
	}
	exRows.Close()

	for _, e := range exercises {
		var newSectionID *string
		if e.oldSectionID != nil {
			if mapped, ok := sectionIDMap[*e.oldSectionID]; ok {
				newSectionID = &mapped
			}
		}
		var newSupersetID *string
		if e.oldSupersetID != nil {
			if mapped, ok := supersetIDMap[*e.oldSupersetID]; ok {
				newSupersetID = &mapped
			}
		}
		var newExerciseID string
		if err := tx.QueryRow(ctx,
			`INSERT INTO workout_exercises
			   (workout_id, movement_id, movement_name, exercise_name, exercise_type, section, section_id,
			    sort_order, suggested_sets, suggested_reps, resistance_type, weight_type, laterality, is_bilateral,
			    suggested_duration, suggested_distance, distance_unit, rest_duration, inter_side_rest_sec,
			    notes, superset_id, is_optional, slot_kind, default_exercise_id, family_id, muscle_groups)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,($13::text = 'bilateral'),$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25)
			 RETURNING id`,
			toID, e.movementID, e.movementName, e.exerciseName, e.exerciseType, e.section, newSectionID,
			e.sortOrder, e.suggestedSets, e.suggestedReps, e.resistanceType, e.weightType, e.laterality,
			e.suggestedDuration, e.suggestedDistance, e.distanceUnit, e.restDuration, e.interSideRestSec,
			e.notes, newSupersetID, e.isOptional, e.slotKind, e.defaultExerciseID, e.familyID, e.muscleGroups,
		).Scan(&newExerciseID); err != nil {
			return nil, err
		}
		exerciseIDMap[e.id] = newExerciseID
		if _, err := tx.Exec(ctx, `
			INSERT INTO workout_exercise_sets
			  (workout_exercise_id, set_index, set_type, reps_lo, reps_hi, duration_sec, tempo,
			   target_rpe_lo, target_rpe_hi, target_rir_lo, target_rir_hi, target_weight, target_weight_unit,
			   weight_hint, rest_after_sec, notes)
			SELECT $1, set_index, set_type, reps_lo, reps_hi, duration_sec, tempo,
			       target_rpe_lo, target_rpe_hi, target_rir_lo, target_rir_hi, target_weight, target_weight_unit,
			       weight_hint, rest_after_sec, notes
			FROM workout_exercise_sets
			WHERE workout_exercise_id = $2`,
			newExerciseID, e.id,
		); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO workout_exercise_set_loads
			  (workout_exercise_set_id, equipment_type, target_weight, target_weight_unit)
			SELECT ns.id, l.equipment_type, l.target_weight, l.target_weight_unit
			FROM workout_exercise_set_loads l
			JOIN workout_exercise_sets os ON os.id = l.workout_exercise_set_id
			JOIN workout_exercise_sets ns ON ns.workout_exercise_id = $1 AND ns.set_index = os.set_index
			WHERE os.workout_exercise_id = $2`,
			newExerciseID, e.id,
		); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO workout_exercise_exclusions (workout_exercise_id, exercise_id)
			SELECT $1, exercise_id
			FROM workout_exercise_exclusions
			WHERE workout_exercise_id = $2`,
			newExerciseID, e.id,
		); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO workout_exercise_alternatives
			  (workout_exercise_id, movement_id, movement_name, sort_order, notes)
			SELECT $1, movement_id, movement_name, sort_order, notes
			FROM workout_exercise_alternatives
			WHERE workout_exercise_id = $2`,
			newExerciseID, e.id,
		); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO workout_exercise_intervals
			  (workout_exercise_id, work_duration_sec, rest_duration_sec, rounds, notes)
			SELECT $1, work_duration_sec, rest_duration_sec, rounds, notes
			FROM workout_exercise_intervals
			WHERE workout_exercise_id = $2`,
			newExerciseID, e.id,
		); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO workout_exercise_cardio (workout_exercise_id, modality, notes)
			SELECT $1, modality, notes
			FROM workout_exercise_cardio
			WHERE workout_exercise_id = $2`,
			newExerciseID, e.id,
		); err != nil {
			return nil, err
		}
	}

	return exerciseIDMap, nil
}

// Clone copies a workout the user may see — their own, one their coach
// scheduled for them, one in their library, or an approved professional
// listing — into their personal routines.
// The new workout gets a fresh root_id, version 1, workout_type="personalized",
// and the name "Copy of <original name>". Exercises and supersets are duplicated.
// A copy of a marketplace or coach workout keeps that origin and links back to
// the trainer's lineage through source_root_id.
func (s *WorkoutStore) Clone(ctx context.Context, fromID, toUserID string) (WorkoutDetail, error) {
	return s.clone(ctx, fromID, toUserID, false)
}

func (s *WorkoutStore) clone(ctx context.Context, fromID, toUserID string, adaptive bool) (WorkoutDetail, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return WorkoutDetail{}, err
	}
	defer tx.Rollback(ctx)

	// Only a workout the user may already see: their own, one their coach
	// scheduled for them, one in their library, or an approved professional listing.
	var visible bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM workouts w WHERE w.id = $1
		   AND `+workoutVisibleTo("$2")+`)`,
		fromID, toUserID,
	).Scan(&visible); err != nil {
		return WorkoutDetail{}, err
	}
	if !visible {
		return WorkoutDetail{}, pgx.ErrNoRows
	}

	w, exerciseCount, err := s.cloneInTx(ctx, tx, fromID, toUserID, adaptive, false, "")
	if err != nil {
		return WorkoutDetail{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return WorkoutDetail{}, err
	}

	// Build WorkoutDetail to return.
	detail := WorkoutDetail{Workout: w}
	detail.ExerciseCount = exerciseCount

	// Fetch the newly inserted exercises and supersets for the response.
	rows, err := s.pool.Query(ctx,
		`SELECT `+workoutExerciseCols+`
		 FROM workout_exercises WHERE workout_id = $1 ORDER BY section, sort_order, created_at`, w.ID)
	if err != nil {
		return detail, nil // commit succeeded; return partial
	}
	defer rows.Close()
	for rows.Next() {
		var ex WorkoutExercise
		if err := scanWorkoutExercise(ctx, rows, &ex); err != nil {
			return detail, nil
		}
		detail.Exercises = append(detail.Exercises, ex)
	}
	if detail.Exercises == nil {
		detail.Exercises = []WorkoutExercise{}
	}
	_ = s.populateSets(ctx, detail.Exercises, w.ID)
	_ = s.populateAlternatives(ctx, detail.Exercises, w.ID)
	_ = s.populateExclusions(ctx, detail.Exercises, w.ID)
	_ = s.populateIntervals(ctx, detail.Exercises, w.ID)
	_ = s.populateCardio(ctx, detail.Exercises, w.ID)
	_ = s.populateSlotOptions(ctx, detail.Exercises, toUserID)
	detail.Supersets, _ = s.fetchSupersets(ctx, w.ID)
	if detail.Supersets == nil {
		detail.Supersets = []Superset{}
	}
	detail.Sections, _ = s.fetchSections(ctx, w.ID)
	return detail, nil
}

// cloneInTx copies fromID into toUserID's personal routines inside tx, as
// Clone describes, returning the new workout and its exercise count. With
// keepName the copy keeps the original name unless toUserID already has a
// workout by that name, when it falls back to "Copy of <name>".
// A non-empty copyOrigin overrides the copy's origin, whatever the source's:
// shared for an accepted workout share, together for a session copy.
func (s *WorkoutStore) cloneInTx(ctx context.Context, tx pgx.Tx, fromID, toUserID string, adaptive, keepName bool, copyOrigin string) (Workout, int, error) {
	// Fetch only content the destination user may access.
	var src Workout
	if err := scanWorkout(tx.QueryRow(ctx,
		`SELECT `+workoutCols+` FROM workouts w WHERE id = $1 AND w.deleted_at IS NULL
		 AND NOT EXISTS (SELECT 1 FROM workout_exercises we JOIN movements m ON m.id=we.movement_id WHERE we.workout_id=w.id AND m.deleted_at IS NOT NULL)
		 AND NOT EXISTS (SELECT 1 FROM content_access_restrictions car
		                 WHERE car.content_type='workout' AND car.root_id=w.root_id
		                   AND car.owner_user_id <> $2::uuid)`, fromID, toUserID,
	), &src); err != nil {
		return Workout{}, 0, err
	}

	origin, sourceRootID := src.Origin, src.SourceRootID
	if src.WorkoutType == "professional" {
		origin, sourceRootID = "marketplace", &src.RootID
		var assigned bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM user_workout_library
			                WHERE user_id = $1 AND workout_root_id = $2 AND source = 'assigned')`,
			toUserID, src.RootID,
		).Scan(&assigned); err != nil {
			return Workout{}, 0, err
		}
		if assigned {
			origin = "coach"
		}
	}
	if copyOrigin != "" {
		origin, sourceRootID = copyOrigin, src.SourceRootID
	}

	// Enforce uniqueness in destination user's space.
	names := []string{"Copy of " + src.Name}
	if keepName {
		names = []string{src.Name, "Copy of " + src.Name}
	}
	cloneName := ""
	for _, name := range names {
		taken, err := userWorkoutNameTaken(ctx, tx, name, toUserID, "personalized", "")
		if err != nil {
			return Workout{}, 0, err
		}
		if !taken {
			cloneName = name
			break
		}
	}
	if cloneName == "" {
		return Workout{}, 0, ErrDuplicateName
	}

	// Insert new workout row.
	var w Workout
	if err := scanWorkout(tx.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, default_session_mode, default_rest_duration,
		                       notes, sport_id, sport_name, created_by, origin, adaptive_enabled, source_root_id)
		 VALUES ($1, 'personalized', $2, $3, $4, $5, $6, $7, $8, $9, $10)
		 RETURNING `+workoutCols,
		cloneName, src.DefaultSessionMode, src.DefaultRestDuration,
		src.Notes, src.SportID, src.SportName, toUserID,
		origin, adaptive || defaultAdaptiveEnabled(origin, "personalized"), sourceRootID,
	), &w); err != nil {
		return Workout{}, 0, err
	}

	exerciseIDMap, err := copyWorkoutContent(ctx, tx, fromID, w.ID)
	if err != nil {
		return Workout{}, 0, err
	}
	return w, len(exerciseIDMap), nil
}

// Delete removes all versions of the workout owned by userID (identified by root_id).
func (s *WorkoutStore) Delete(ctx context.Context, id, userID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM workouts
		 WHERE root_id = (SELECT root_id FROM workouts WHERE id=$1 AND created_by=$2 AND deleted_at IS NULL)
		   AND created_by=$2`,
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

// GetWithExercises returns the workout and all its exercises to a user who may
// see it (workoutVisibleTo).
func (s *WorkoutStore) GetWithExercises(ctx context.Context, id, userID string) (WorkoutDetail, error) {
	var d WorkoutDetail
	err := scanWorkout(s.pool.QueryRow(ctx,
		`SELECT `+workoutCols+`
		 FROM workouts w
		 WHERE w.id = $1 AND w.deleted_at IS NULL
		   AND NOT EXISTS (SELECT 1 FROM workout_exercises we JOIN movements m ON m.id=we.movement_id WHERE we.workout_id=w.id AND m.deleted_at IS NOT NULL)
		   AND NOT EXISTS (SELECT 1 FROM content_access_restrictions car
		                   WHERE car.content_type='workout' AND car.root_id=w.root_id
		                     AND car.owner_user_id <> $2::uuid)
		   AND `+workoutVisibleTo("$2"),
		id, userID,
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
