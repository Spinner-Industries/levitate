package db

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Movement slots: a workout_exercises row with slot_kind 'movement'
// names a movement, and the trainee picks any exercise of it at workout time.

// SlotRuleError reports a write that breaks one of the movement slot rules.
type SlotRuleError struct{ Reason string }

func (e *SlotRuleError) Error() string { return e.Reason }

func slotRule(reason string) error { return &SlotRuleError{Reason: reason} }

// ErrChosenExerciseNotOption rejects a logged slot set whose chosen exercise
// is not one of the slot's options for the logging user.
var ErrChosenExerciseNotOption = errors.New("chosen_exercise_id must be one of the slot's options")

// SlotInput is the slot part of a workout exercise write. On an update a nil
// Kind or ExcludedExerciseIDs, or SetDefault false, keeps the stored value.
type SlotInput struct {
	Kind                *string
	SetDefault          bool
	DefaultExerciseID   *string
	ExcludedExerciseIDs *[]string
	// FamilyID names a family slot's family; nil keeps the stored one.
	FamilyID *string
	// MuscleGroups names a body-area slot's groups; nil keeps the
	// stored ones.
	MuscleGroups *[]string
}

// SlotExerciseRef names one exercise of a slot, e.g. a hidden one. A family
// slot's versions share a name, so it also carries the equipment.
type SlotExerciseRef struct {
	ExerciseID    string `json:"exercise_id"`
	Name          string `json:"name"`
	EquipmentType string `json:"equipment_type"`
}

// SlotOption is one exercise the trainee may pick for a slot. Options of a
// movement or body-area slot also name their movement and family, so the
// client can build the drill-down tree.
type SlotOption struct {
	ExerciseID     string  `json:"exercise_id"`
	Name           string  `json:"name"`
	EquipmentType  string  `json:"equipment_type"`
	ResistanceType *string `json:"resistance_type"`
	WeightType     *string `json:"weight_type"`
	IsBilateral    bool    `json:"is_bilateral"`
	Laterality     string  `json:"laterality"`
	IsCustom       bool    `json:"is_custom"`
	MovementID     *string `json:"movement_id,omitempty"`
	MovementName   *string `json:"movement_name,omitempty"`
	FamilyID       *string `json:"family_id,omitempty"`
	FamilyName     *string `json:"family_name,omitempty"`
	// Pose is the option's figure: its family's, else its
	// movement's unless the family is custom or 'none'. MovementPose, sent with the movement fields, is the
	// movement's own, for the drill-down's movement rows.
	Pose         *Pose `json:"pose,omitempty"`
	MovementPose *Pose `json:"movement_pose,omitempty"`
	// The equipment the option needs, for the inventory filter.
	machineTypeID, bandTypeID *string
}

// EquipmentType reduces an exercise's resistance_type / weight_type to the key
// load increments are configured by, accepting the retired style that put the
// implement in resistance_type. Empty means no external load to step.
func EquipmentType(resistanceType, weightType *string) string {
	rt := ""
	if resistanceType != nil {
		rt = *resistanceType
	}
	switch rt {
	case "weight":
		if weightType != nil {
			return *weightType
		}
		return ""
	case "machine":
		return "machine"
	case "dumbbell", "barbell", "kettlebell":
		return rt
	case "cable":
		return "cable_pulley"
	}
	return ""
}

// isSlotKind reports whether kind is a slot whose exercise the trainee picks
// at workout time: a movement slot, a family slot or a
// body-area slot.
func isSlotKind(kind string) bool {
	return kind == "movement" || kind == "family" || kind == "body_area"
}

// bodyAreaMovements selects the movements with a primary muscle in the
// muscle groups the enclosing query binds in place of %s.
const bodyAreaMovements = `SELECT mm.movement_id FROM movement_muscles mm JOIN muscles mu ON mu.id = mm.muscle_id
	WHERE mm.is_primary AND mu.muscle_group = ANY(%s)`

// applySlot writes in onto a workout exercise inside tx after enforcing the
// slot rules against the row as it now stands. It reports whether the row
// changed. A row that stops being a slot loses its default, exclusions and
// loads; one that changes slot kind or family loses its default and
// exclusions unless the write sends new ones.
func applySlot(ctx context.Context, tx pgx.Tx, exerciseID string, in SlotInput) (bool, error) {
	var storedKind, exerciseType, ownerID string
	var movementID, defaultID, familyID *string
	var groups []string
	var alternatives int
	if err := tx.QueryRow(ctx, `
		SELECT we.slot_kind, we.exercise_type, we.movement_id, we.default_exercise_id, we.family_id, we.muscle_groups,
		       (SELECT created_by::text FROM workouts WHERE id = we.workout_id),
		       (SELECT count(*) FROM workout_exercise_alternatives WHERE workout_exercise_id = we.id)
		FROM workout_exercises we WHERE we.id = $1 FOR UPDATE`, exerciseID,
	).Scan(&storedKind, &exerciseType, &movementID, &defaultID, &familyID, &groups, &ownerID, &alternatives); err != nil {
		return false, err
	}
	kind := storedKind
	if in.Kind != nil {
		kind = *in.Kind
	}
	if kind != "family" && in.FamilyID != nil {
		return false, slotRule("family_id is only allowed on a family slot")
	}
	if kind != "body_area" && in.MuscleGroups != nil {
		return false, slotRule("muscle_groups is only allowed on a body-area slot")
	}
	if !isSlotKind(kind) {
		if (in.SetDefault && in.DefaultExerciseID != nil) || (in.ExcludedExerciseIDs != nil && len(*in.ExcludedExerciseIDs) > 0) {
			return false, slotRule("default_exercise_id and excluded_exercise_ids are only allowed on a movement, family or body-area slot")
		}
		if !isSlotKind(storedKind) {
			return false, nil
		}
		if _, err := tx.Exec(ctx,
			`UPDATE workout_exercises SET slot_kind = 'exercise', default_exercise_id = NULL, family_id = NULL, muscle_groups = NULL WHERE id = $1`, exerciseID); err != nil {
			return false, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM workout_exercise_exclusions WHERE workout_exercise_id = $1`, exerciseID); err != nil {
			return false, err
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM workout_exercise_set_loads
			WHERE workout_exercise_set_id IN (SELECT id FROM workout_exercise_sets WHERE workout_exercise_id = $1)`, exerciseID); err != nil {
			return false, err
		}
		return true, nil
	}

	fresh := kind != storedKind
	if kind == "family" && in.FamilyID != nil {
		if familyID == nil || *familyID != *in.FamilyID {
			fresh = true
			if uuid.Validate(*in.FamilyID) != nil {
				return false, slotRule("family_id must be an exercise family you can see")
			}
			// A family the author can see: approved catalog, or their own.
			var visible bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS (SELECT 1 FROM exercise_families
				               WHERE id = $1 AND deleted_at IS NULL
				                 AND ((is_custom = false AND catalog_status = 'approved') OR (is_custom AND created_by = $2::uuid)))`,
				*in.FamilyID, ownerID,
			).Scan(&visible); err != nil {
				return false, err
			}
			if !visible {
				return false, slotRule("family_id must be an exercise family you can see")
			}
		}
		familyID = in.FamilyID
	}
	if kind == "body_area" && in.MuscleGroups != nil {
		var named []string
		for _, g := range *in.MuscleGroups {
			if g = strings.TrimSpace(g); g != "" && !slices.Contains(named, g) {
				named = append(named, g)
			}
		}
		if !slices.Equal(named, groups) {
			fresh = true
		}
		groups = named
	}
	if kind == "body_area" && len(groups) > 0 {
		var known int
		if err := tx.QueryRow(ctx,
			`SELECT count(DISTINCT muscle_group) FROM muscles WHERE muscle_group = ANY($1::text[])`, groups,
		).Scan(&known); err != nil {
			return false, err
		}
		if known != len(groups) {
			return false, slotRule("muscle_groups must be known muscle groups")
		}
	}
	slotName := map[string]string{"movement": "a movement slot", "family": "a family slot", "body_area": "a body-area slot"}[kind]
	switch {
	case kind == "movement" && movementID == nil:
		return false, slotRule("a movement slot needs a movement_id")
	case kind == "family" && familyID == nil:
		return false, slotRule("a family slot needs a family_id")
	case kind == "body_area" && len(groups) == 0:
		return false, slotRule("a body-area slot needs muscle_groups")
	case kind == "body_area" && movementID != nil:
		return false, slotRule("a body-area slot cannot name a movement")
	case exerciseType != "set":
		return false, slotRule(slotName + " must have exercise_type set")
	case alternatives > 0:
		return false, slotRule(slotName + " cannot have alternatives")
	}

	if in.SetDefault {
		defaultID = in.DefaultExerciseID
	} else if fresh {
		defaultID = nil
	}
	excluded := []string{}
	replaceExclusions := in.ExcludedExerciseIDs != nil || fresh
	if in.ExcludedExerciseIDs != nil {
		for _, id := range *in.ExcludedExerciseIDs {
			if !slices.Contains(excluded, id) {
				excluded = append(excluded, id)
			}
		}
	} else if !fresh {
		if err := scanStrings(ctx, tx, &excluded,
			`SELECT exercise_id::text FROM workout_exercise_exclusions WHERE workout_exercise_id = $1`, exerciseID); err != nil {
			return false, err
		}
	}
	check := slices.Clone(excluded)
	if defaultID != nil && !slices.Contains(check, *defaultID) {
		check = append(check, *defaultID)
	}
	memberRule := "default_exercise_id and excluded_exercise_ids must be exercises of the slot's movement"
	memberSQL := `SELECT count(*) FROM exercises WHERE id = ANY($1::uuid[]) AND movement_id = $2`
	var memberOf any = movementID
	switch kind {
	case "family":
		memberRule = "default_exercise_id and excluded_exercise_ids must be equipment versions of the slot's family"
		memberSQL = `SELECT count(*) FROM exercises WHERE id = ANY($1::uuid[]) AND family_id = $2`
		memberOf = familyID
	case "body_area":
		memberRule = "default_exercise_id and excluded_exercise_ids must be exercises of a movement training the slot's muscle groups"
		memberSQL = `SELECT count(*) FROM exercises WHERE id = ANY($1::uuid[]) AND movement_id IN (` +
			fmt.Sprintf(bodyAreaMovements, "$2::text[]") + `)`
		memberOf = groups
	}
	for _, id := range check {
		if uuid.Validate(id) != nil {
			return false, slotRule(memberRule)
		}
	}
	if len(check) > 0 {
		var matched int
		if err := tx.QueryRow(ctx, memberSQL, check, memberOf).Scan(&matched); err != nil {
			return false, err
		}
		if matched != len(check) {
			return false, slotRule(memberRule)
		}
	}

	// Old clients display exercise_name, so a slot carries the movement's (or
	// family's) name; equipment and a single target weight belong to the
	// chosen exercise. A family slot's movement is the family's; a body-area
	// slot is named after its groups and carries no loads.
	switch kind {
	case "movement":
		if _, err := tx.Exec(ctx, `
			UPDATE workout_exercises we
			SET slot_kind = 'movement', default_exercise_id = $2, family_id = NULL, muscle_groups = NULL,
			    resistance_type = NULL, weight_type = NULL, exercise_name = m.name, movement_name = m.name
			FROM movements m
			WHERE we.id = $1 AND m.id = we.movement_id`, exerciseID, defaultID); err != nil {
			return false, err
		}
	case "family":
		if _, err := tx.Exec(ctx, `
			UPDATE workout_exercises we
			SET slot_kind = 'family', family_id = f.id, default_exercise_id = $3, muscle_groups = NULL,
			    resistance_type = NULL, weight_type = NULL, exercise_name = f.name, movement_id = f.movement_id,
			    movement_name = COALESCE((SELECT name FROM movements WHERE id = f.movement_id), '')
			FROM exercise_families f
			WHERE we.id = $1 AND f.id = $2`, exerciseID, *familyID, defaultID); err != nil {
			return false, err
		}
	case "body_area":
		if _, err := tx.Exec(ctx, `
			UPDATE workout_exercises
			SET slot_kind = 'body_area', muscle_groups = $2::text[], default_exercise_id = $3, family_id = NULL,
			    resistance_type = NULL, weight_type = NULL,
			    exercise_name = array_to_string($2::text[], ' + '), movement_name = array_to_string($2::text[], ' + ')
			WHERE id = $1`, exerciseID, groups, defaultID); err != nil {
			return false, err
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM workout_exercise_set_loads
			WHERE workout_exercise_set_id IN (SELECT id FROM workout_exercise_sets WHERE workout_exercise_id = $1)`, exerciseID); err != nil {
			return false, err
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE workout_exercise_sets SET target_weight = NULL, target_weight_unit = NULL
		WHERE workout_exercise_id = $1`, exerciseID); err != nil {
		return false, err
	}
	if replaceExclusions {
		if _, err := tx.Exec(ctx, `DELETE FROM workout_exercise_exclusions WHERE workout_exercise_id = $1`, exerciseID); err != nil {
			return false, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO workout_exercise_exclusions (workout_exercise_id, exercise_id)
			SELECT $1, unnest($2::uuid[]) ON CONFLICT DO NOTHING`, exerciseID, excluded); err != nil {
			return false, err
		}
	}
	return true, nil
}

func scanStrings(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, out *[]string, sql string, args ...any) error {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return err
		}
		*out = append(*out, v)
	}
	return rows.Err()
}

// writeExerciseSets replaces an exercise's sets, applying the slot rules: only
// a movement or family slot carries loads, and it never carries a single
// target weight.
// A slot set sent without loads (an old client) keeps the stored loads of the
// set at its set_index; one past the stored sets copies the last stored
// working set's loads.
func writeExerciseSets(ctx context.Context, tx pgx.Tx, exerciseID string, sets []WorkoutExerciseSetInput) error {
	var kind string
	if err := tx.QueryRow(ctx, `SELECT slot_kind FROM workout_exercises WHERE id = $1`, exerciseID).Scan(&kind); err != nil {
		return err
	}
	if !isSlotKind(kind) || kind == "body_area" {
		for _, set := range sets {
			if len(set.Loads) > 0 {
				return slotRule("loads are only allowed on a movement or family slot")
			}
		}
		if kind == "body_area" {
			sets = slices.Clone(sets)
			for i := range sets {
				sets[i].TargetWeight, sets[i].TargetWeightUnit = nil, nil
			}
		}
		return replaceExerciseSets(ctx, tx, exerciseID, sets)
	}
	stored, err := readExerciseSets(ctx, tx, exerciseID)
	if err != nil {
		return err
	}
	byIndex := map[int][]WorkoutExerciseSetLoad{}
	var lastWorking []WorkoutExerciseSetLoad
	for _, s := range stored {
		byIndex[s.SetIndex] = s.Loads
		if s.SetType == "working" {
			lastWorking = s.Loads
		}
	}
	sets = slices.Clone(sets)
	for i := range sets {
		sets[i].TargetWeight, sets[i].TargetWeightUnit = nil, nil
		if sets[i].Loads != nil {
			continue
		}
		if loads, ok := byIndex[sets[i].SetIndex]; ok {
			sets[i].Loads = slices.Clone(loads)
		} else if sets[i].SetIndex >= len(stored) {
			sets[i].Loads = slices.Clone(lastWorking)
		}
	}
	return replaceExerciseSets(ctx, tx, exerciseID, sets)
}

// readExerciseSets returns an exercise's sets, with their loads, in order.
func readExerciseSets(ctx context.Context, tx pgx.Tx, exerciseID string) ([]WorkoutExerciseSet, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, workout_exercise_id, set_index, set_type,
		       reps_lo, reps_hi, duration_sec, tempo,
		       target_rpe_lo, target_rpe_hi, target_rir_lo, target_rir_hi, target_weight, target_weight_unit, weight_hint,
		       rest_after_sec, notes, created_at
		FROM workout_exercise_sets
		WHERE workout_exercise_id = $1
		ORDER BY set_index`,
		exerciseID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []WorkoutExerciseSet{}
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
		result = append(result, set)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	loads, err := fetchSetLoads(ctx, tx, "wes.workout_exercise_id", exerciseID)
	if err != nil {
		return nil, err
	}
	attachSetLoads(result, loads)
	return result, nil
}

// slotOptions resolves the live option list of every listed slot in one query:
// approved, non-deleted exercises of a movement slot's movement or of a family
// slot's family, plus userID's own private ones, minus the slot's exclusions,
// ordered by name.
func slotOptions(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, userID string, slotIDs []string) (map[string][]SlotOption, error) {
	result := map[string][]SlotOption{}
	if len(slotIDs) == 0 {
		return result, nil
	}
	rows, err := q.Query(ctx, `
		SELECT we.id, x.id, x.name, x.resistance_type, x.weight_type, x.is_bilateral, x.laterality, x.is_custom,
		       we.slot_kind <> 'family', x.movement_id, m.name, x.family_id, f.name,
		       x.machine_type_id::text, x.band_type_id::text,
		       COALESCE(f.pose, CASE WHEN f.id IS NULL OR (NOT f.is_custom AND f.pose_status = 'reviewed') THEN m.pose END), m.pose
		FROM workout_exercises we
		JOIN exercises x ON (we.slot_kind = 'movement' AND x.movement_id = we.movement_id)
		                 OR (we.slot_kind = 'family' AND x.family_id = we.family_id)
		                 OR (we.slot_kind = 'body_area' AND x.exercise_type = 'set'
		                     AND x.movement_id IN (`+fmt.Sprintf(bodyAreaMovements, "we.muscle_groups")+`))
		LEFT JOIN movements m ON m.id = x.movement_id
		LEFT JOIN exercise_families f ON f.id = x.family_id
		WHERE we.id = ANY($1::uuid[]) AND we.slot_kind IN ('movement', 'family', 'body_area')
		  AND x.deleted_at IS NULL
		  AND (x.catalog_status = 'approved' OR (x.is_custom AND x.created_by = NULLIF($2, '')::uuid))
		  AND (we.slot_kind <> 'body_area' OR m.deleted_at IS NULL)
		  AND NOT EXISTS (SELECT 1 FROM workout_exercise_exclusions wee
		                  WHERE wee.workout_exercise_id = we.id AND wee.exercise_id = x.id)
		ORDER BY we.id, LOWER(x.name), x.id`, slotIDs, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var slotID string
		var o SlotOption
		var tree bool
		var movementID, movementName, familyID, familyName *string
		var movementPose *Pose
		if err := rows.Scan(&slotID, &o.ExerciseID, &o.Name, &o.ResistanceType, &o.WeightType, &o.IsBilateral, &o.Laterality, &o.IsCustom,
			&tree, &movementID, &movementName, &familyID, &familyName, &o.machineTypeID, &o.bandTypeID, &o.Pose, &movementPose); err != nil {
			return nil, err
		}
		servePose(ctx, o.Pose)
		servePose(ctx, movementPose)
		if tree {
			o.MovementID, o.MovementName, o.FamilyID, o.FamilyName = movementID, movementName, familyID, familyName
			o.MovementPose = movementPose
		}
		o.EquipmentType = EquipmentType(o.ResistanceType, o.WeightType)
		result[slotID] = append(result[slotID], o)
	}
	return result, rows.Err()
}

// lastLoggedFamilyVersions returns, per family, the version userID most
// recently logged for it: a slot set's chosen exercise, or the catalog
// exercise a plain workout exercise names.
func lastLoggedFamilyVersions(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, userID string, familyIDs []string) (map[string]string, error) {
	result := map[string]string{}
	if userID == "" || len(familyIDs) == 0 {
		return result, nil
	}
	rows, err := q.Query(ctx, `
		SELECT DISTINCT ON (x.family_id) x.family_id, x.id
		FROM set_logs sl
		JOIN workout_logs wl ON wl.id = sl.workout_log_id
		LEFT JOIN workout_exercises we ON we.id = sl.exercise_id
		JOIN exercises x ON x.id = COALESCE(sl.chosen_exercise_id, CASE WHEN we.slot_kind = 'exercise' THEN (
		    SELECT c.id FROM exercises c
		    WHERE c.movement_id = we.movement_id AND LOWER(c.name) = LOWER(we.exercise_name)
		    ORDER BY (c.resistance_type IS NOT DISTINCT FROM we.resistance_type
		          AND c.weight_type IS NOT DISTINCT FROM we.weight_type) DESC,
		          c.is_custom, c.created_at
		    LIMIT 1) END)
		WHERE wl.created_by = $1
		  AND (sl.chosen_exercise_id IS NOT NULL
		       OR we.movement_id IN (SELECT movement_id FROM exercise_families WHERE id = ANY($2::uuid[])))
		  AND x.family_id = ANY($2::uuid[])
		ORDER BY x.family_id, wl.date DESC, sl.created_at DESC, sl.id DESC`, userID, familyIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var familyID, exerciseID string
		if err := rows.Scan(&familyID, &exerciseID); err != nil {
			return nil, err
		}
		result[familyID] = exerciseID
	}
	return result, rows.Err()
}

// selectSlotExercise picks a family slot's preselected option: the
// last-logged version if it is still an option, else the author's default if
// it is, else the first option.
func selectSlotExercise(options []SlotOption, lastLogged string, defaultID *string) *string {
	has := func(id string) bool {
		return slices.ContainsFunc(options, func(o SlotOption) bool { return o.ExerciseID == id })
	}
	switch {
	case lastLogged != "" && has(lastLogged):
		return &lastLogged
	case defaultID != nil && has(*defaultID):
		id := *defaultID
		return &id
	case len(options) > 0:
		id := options[0].ExerciseID
		return &id
	}
	return nil
}

// populateSlotOptions attaches options and the preselected exercise to every
// slot in exercises, as seen by userID ("" for no user: catalog options only,
// no history). A family slot preselects the version last logged; a
// movement or body-area slot a random, stable suggestion.
func (s *WorkoutStore) populateSlotOptions(ctx context.Context, exercises []WorkoutExercise, userID string) error {
	var slotIDs, familyIDs []string
	var suggested []suggestSlot
	for _, e := range exercises {
		switch {
		case isSuggestedSlot(e.SlotKind):
			slotIDs = append(slotIDs, e.ID)
			suggested = append(suggested, suggestSlot{id: e.ID, defaultID: e.DefaultExerciseID})
		case e.SlotKind == "family" && e.FamilyID != nil:
			slotIDs = append(slotIDs, e.ID)
			familyIDs = append(familyIDs, *e.FamilyID)
		}
	}
	if len(slotIDs) == 0 {
		return nil
	}
	options, err := slotOptions(ctx, s.pool, userID, slotIDs)
	if err != nil {
		return err
	}
	suggestions, err := slotSuggestions(ctx, s.pool, userID, suggested, options, nil)
	if err != nil {
		return err
	}
	lastVersion, err := lastLoggedFamilyVersions(ctx, s.pool, userID, familyIDs)
	if err != nil {
		return err
	}
	for i := range exercises {
		e := &exercises[i]
		if !isSlotKind(e.SlotKind) {
			continue
		}
		opts := options[e.ID]
		if opts == nil {
			opts = []SlotOption{}
		}
		e.Options = &opts
		if isSuggestedSlot(e.SlotKind) {
			e.SelectedExerciseID = suggestions[e.ID]
			continue
		}
		var lastLogged string
		if e.FamilyID != nil {
			lastLogged = lastVersion[*e.FamilyID]
		}
		e.SelectedExerciseID = selectSlotExercise(opts, lastLogged, e.DefaultExerciseID)
	}
	return nil
}

// resolveSlotChoices validates every logged set that belongs to a movement or
// family slot: a chosen exercise must be one of the slot's options for userID, and
// the set takes that exercise's name and equipment. A slot set without a
// choice (an old client) logs as-is with no equipment. A set of a plain
// exercise keeps a choice only when it is one of the exercise's linked
// alternatives, and takes that exercise's equipment; any other is dropped.
func resolveSlotChoices(ctx context.Context, tx pgx.Tx, userID string, sets []SetLogInput) error {
	var ids []string
	for _, s := range sets {
		if uuid.Validate(s.ExerciseID) == nil && !slices.Contains(ids, s.ExerciseID) {
			ids = append(ids, s.ExerciseID)
		}
	}
	var slotIDs []string
	if len(ids) > 0 {
		if err := scanStrings(ctx, tx, &slotIDs,
			`SELECT id::text FROM workout_exercises WHERE id = ANY($1::uuid[]) AND slot_kind IN ('movement', 'family', 'body_area')`, ids); err != nil {
			return err
		}
	}
	options, err := slotOptions(ctx, tx, userID, slotIDs)
	if err != nil {
		return err
	}
	// Each plain exercise's linked alternatives' equipment, by exercise.
	linked := map[[2]string]string{}
	if len(ids) > len(slotIDs) {
		rows, err := tx.Query(ctx, `
			SELECT wea.workout_exercise_id::text, x.id::text, x.resistance_type, x.weight_type
			FROM workout_exercise_alternatives wea
			JOIN exercises x ON x.id = wea.exercise_id
			WHERE wea.workout_exercise_id = ANY($1::uuid[])`, ids)
		if err != nil {
			return err
		}
		for rows.Next() {
			var exerciseID, alternativeID string
			var resistanceType, weightType *string
			if err := rows.Scan(&exerciseID, &alternativeID, &resistanceType, &weightType); err != nil {
				rows.Close()
				return err
			}
			linked[[2]string{exerciseID, alternativeID}] = EquipmentType(resistanceType, weightType)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	for i := range sets {
		s := &sets[i]
		s.EquipmentType = nil
		if s.ChosenExerciseID == nil {
			continue
		}
		if !slices.Contains(slotIDs, s.ExerciseID) {
			equipment, ok := linked[[2]string{s.ExerciseID, *s.ChosenExerciseID}]
			if !ok {
				s.ChosenExerciseID = nil
			} else if equipment != "" {
				s.EquipmentType = &equipment
			}
			continue
		}
		idx := slices.IndexFunc(options[s.ExerciseID], func(o SlotOption) bool { return o.ExerciseID == *s.ChosenExerciseID })
		if idx < 0 {
			return ErrChosenExerciseNotOption
		}
		chosen := options[s.ExerciseID][idx]
		s.MovementName = chosen.Name
		if chosen.EquipmentType != "" {
			equipment := chosen.EquipmentType
			s.EquipmentType = &equipment
		}
	}
	return nil
}
