package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// AI adaptive workouts, engine-written versions, history and revert.

var (
	ErrAdjustmentReasonRequired = errors.New("an adaptive adjustment needs a reason")
	ErrEmptyAdjustment          = errors.New("an adaptive adjustment must change at least one exercise")
	ErrUnknownWorkoutExercise   = errors.New("exercise is not part of this workout version")
	// ErrStaleWorkoutVersion is returned when a write targets a version that
	// already has a newer one; the engine must adjust the latest version.
	ErrStaleWorkoutVersion  = errors.New("workout version is not the latest")
	ErrAlreadyLatestVersion = errors.New("that version is already the current one")
)

// AdaptiveAdjustment is one engine decision: a one-sentence reason and the new
// set prescription for each exercise it changes, keyed by workout_exercise id
// in the version being adjusted.
type AdaptiveAdjustment struct {
	Reason       string
	ExerciseSets map[string][]WorkoutExerciseSetInput
	// Escalation, when set, is recorded in the same transaction against the
	// new version (its WorkoutID is overwritten), so a version the volume
	// escalation rule wrote never lacks the row that spaces the next one.
	Escalation *VolumeEscalation
	// DeloadID, when set, records the version being adjusted as cut by that
	// deload in the same transaction, so a cut version is never committed
	// without the deload_workouts row that restores it.
	DeloadID *string
}

// requireLatestOwnedVersion locks workoutID, which must be a live workout owned
// by userID (pgx.ErrNoRows otherwise), and returns ErrStaleWorkoutVersion when
// a newer version of it exists. Every in-place edit calls it first: the engine
// writes versions the client is not told about, and an edit landing on a
// superseded version would succeed but never be seen again.
func requireLatestOwnedVersion(ctx context.Context, tx pgx.Tx, workoutID, userID string) error {
	var rootID string
	var version int
	if err := tx.QueryRow(ctx,
		`SELECT root_id, version FROM workouts WHERE id=$1 AND created_by=$2 AND deleted_at IS NULL FOR UPDATE`,
		workoutID, userID,
	).Scan(&rootID, &version); err != nil {
		return err
	}
	var stale bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM workouts WHERE root_id = $1 AND version > $2)`,
		rootID, version,
	).Scan(&stale); err != nil {
		return err
	}
	if stale {
		return ErrStaleWorkoutVersion
	}
	return nil
}

// ApplyAdaptiveAdjustment writes adj as a new version of workoutID, which must
// be the latest version of an opted-in workout owned by userID (see
// RequireAdaptiveWrite). The previous version is never mutated.
func (s *WorkoutStore) ApplyAdaptiveAdjustment(ctx context.Context, workoutID, userID string, adj AdaptiveAdjustment) (Workout, error) {
	w, _, err := s.ApplyAdaptiveAdjustmentMapped(ctx, workoutID, userID, adj)
	return w, err
}

// ApplyAdaptiveAdjustmentMapped is ApplyAdaptiveAdjustment, also returning the
// old→new workout_exercise id map, so a caller writing several versions in a
// row can follow each exercise by identity rather than by position.
func (s *WorkoutStore) ApplyAdaptiveAdjustmentMapped(ctx context.Context, workoutID, userID string, adj AdaptiveAdjustment) (Workout, map[string]string, error) {
	reason := strings.TrimSpace(adj.Reason)
	if reason == "" {
		return Workout{}, nil, ErrAdjustmentReasonRequired
	}
	if len(adj.ExerciseSets) == 0 {
		return Workout{}, nil, ErrEmptyAdjustment
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Workout{}, nil, err
	}
	defer tx.Rollback(ctx)

	current, err := RequireAdaptiveWrite(ctx, tx, workoutID, userID)
	if err != nil {
		return Workout{}, nil, err
	}
	var stale bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM workouts WHERE root_id = $1 AND version > $2)`,
		current.RootID, current.Version,
	).Scan(&stale); err != nil {
		return Workout{}, nil, err
	}
	if stale {
		return Workout{}, nil, ErrStaleWorkoutVersion
	}

	w, err := insertWorkoutVersion(ctx, tx, workoutID, workoutID, current.Version+1, "engine", &reason)
	if err != nil {
		return Workout{}, nil, err
	}
	exerciseIDMap, err := copyWorkoutContent(ctx, tx, workoutID, w.ID)
	if err != nil {
		return Workout{}, nil, err
	}
	if err := supersedeSuggestions(ctx, tx, w.ID); err != nil {
		return Workout{}, nil, err
	}
	for exerciseID, sets := range adj.ExerciseSets {
		newID, ok := exerciseIDMap[exerciseID]
		if !ok {
			return Workout{}, nil, ErrUnknownWorkoutExercise
		}
		if err := replaceExerciseSets(ctx, tx, newID, sets); err != nil {
			return Workout{}, nil, err
		}
	}
	if adj.Escalation != nil {
		esc := *adj.Escalation
		esc.WorkoutID = w.ID
		if _, err := recordEscalation(ctx, tx, esc); err != nil {
			return Workout{}, nil, err
		}
	}
	if adj.DeloadID != nil {
		if err := addDeloadWorkout(ctx, tx, *adj.DeloadID, workoutID); err != nil {
			return Workout{}, nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Workout{}, nil, err
	}
	w.ExerciseCount = len(exerciseIDMap)
	return w, exerciseIDMap, nil
}

// Revert makes the content of an earlier version current again by appending a
// new version that copies it. History is never rewritten.
func (s *WorkoutStore) Revert(ctx context.Context, workoutID, userID string, toVersion int) (Workout, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Workout{}, err
	}
	defer tx.Rollback(ctx)

	var rootID, workoutType string
	var latestID string
	var latestVersion int
	if err := tx.QueryRow(ctx,
		`SELECT l.root_id, l.workout_type, l.id, l.version
		 FROM workouts w
		 JOIN workouts l ON l.root_id = w.root_id
		 WHERE w.id = $1 AND w.created_by = $2 AND w.deleted_at IS NULL
		 ORDER BY l.version DESC LIMIT 1
		 FOR UPDATE OF l`,
		workoutID, userID,
	).Scan(&rootID, &workoutType, &latestID, &latestVersion); err != nil {
		return Workout{}, err
	}
	if toVersion == latestVersion {
		return Workout{}, ErrAlreadyLatestVersion
	}
	var targetID, targetName string
	if err := tx.QueryRow(ctx,
		`SELECT id, name FROM workouts WHERE root_id = $1 AND version = $2 AND created_by = $3`,
		rootID, toVersion, userID,
	).Scan(&targetID, &targetName); err != nil {
		return Workout{}, err
	}
	dup, err := s.nameExistsForUser(ctx, targetName, userID, workoutType, rootID)
	if err != nil {
		return Workout{}, err
	}
	if dup {
		return Workout{}, ErrDuplicateName
	}

	reason := fmt.Sprintf("Reverted to version %d.", toVersion)
	w, err := insertWorkoutVersion(ctx, tx, targetID, latestID, latestVersion+1, "user", &reason)
	if err != nil {
		return Workout{}, err
	}
	exerciseIDMap, err := copyWorkoutContent(ctx, tx, targetID, w.ID)
	if err != nil {
		return Workout{}, err
	}
	if err := supersedeSuggestions(ctx, tx, w.ID); err != nil {
		return Workout{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Workout{}, err
	}
	w.ExerciseCount = len(exerciseIDMap)
	return w, nil
}

// insertWorkoutVersion appends a version row whose metadata comes from
// contentFromID and whose lineage settings (origin, adaptive opt-in, source)
// come from the latest version, lineageFromID.
func insertWorkoutVersion(ctx context.Context, tx pgx.Tx, contentFromID, lineageFromID string, version int, author string, reason *string) (Workout, error) {
	var w Workout
	err := scanWorkout(tx.QueryRow(ctx,
		`INSERT INTO workouts
		   (name, workout_type, default_session_mode, default_rest_duration, setup_duration,
		    notes, sport_id, sport_name, created_by, root_id, version, edit_permission,
		    origin, adaptive_enabled, source_root_id, version_author, version_reason, archived_at)
		 SELECT c.name, c.workout_type, c.default_session_mode, c.default_rest_duration, c.setup_duration,
		        c.notes, c.sport_id, c.sport_name, c.created_by, c.root_id, $3, c.edit_permission,
		        l.origin, l.adaptive_enabled, l.source_root_id, $4, $5, l.archived_at
		 FROM workouts c, workouts l
		 WHERE c.id = $1 AND l.id = $2
		 RETURNING `+workoutCols,
		contentFromID, lineageFromID, version, author, reason,
	), &w)
	return w, err
}

// WorkoutVersionChange describes one exercise that differs from the previous version.
type WorkoutVersionChange struct {
	ExerciseName string  `json:"exercise_name"`
	Kind         string  `json:"kind"` // "added" | "removed" | "changed"
	Before       *string `json:"before"`
	After        *string `json:"after"`
}

// WorkoutVersion is one entry in a workout's version history.
type WorkoutVersion struct {
	ID        string                 `json:"id"`
	Version   int                    `json:"version"`
	Name      string                 `json:"name"`
	CreatedAt time.Time              `json:"created_at"`
	Author    string                 `json:"author"`
	Reason    *string                `json:"reason"`
	IsCurrent bool                   `json:"is_current"`
	Changes   []WorkoutVersionChange `json:"changes"`
}

type versionExercise struct {
	key, name, summary string
}

// ListVersions returns every version of the owner's workout lineage, newest
// first, each with what changed relative to the version before it.
func (s *WorkoutStore) ListVersions(ctx context.Context, workoutID, userID string) ([]WorkoutVersion, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT v.id, v.version, v.name, v.created_at, v.version_author, v.version_reason
		 FROM workouts w
		 JOIN workouts v ON v.root_id = w.root_id AND v.created_by = w.created_by
		 WHERE w.id = $1 AND w.created_by = $2 AND w.deleted_at IS NULL
		 ORDER BY v.version`,
		workoutID, userID,
	)
	if err != nil {
		return nil, err
	}
	var versions []WorkoutVersion
	for rows.Next() {
		var v WorkoutVersion
		if err := rows.Scan(&v.ID, &v.Version, &v.Name, &v.CreatedAt, &v.Author, &v.Reason); err != nil {
			rows.Close()
			return nil, err
		}
		v.Changes = []WorkoutVersionChange{}
		versions = append(versions, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, pgx.ErrNoRows
	}

	ids := make([]string, len(versions))
	for i, v := range versions {
		ids[i] = v.ID
	}
	content, err := s.versionExercises(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := 1; i < len(versions); i++ {
		versions[i].Changes = diffVersionExercises(content[versions[i-1].ID], content[versions[i].ID])
	}
	versions[len(versions)-1].IsCurrent = true

	for i, j := 0, len(versions)-1; i < j; i, j = i+1, j-1 {
		versions[i], versions[j] = versions[j], versions[i]
	}
	return versions, nil
}

// versionExercises loads each version's exercises, in order, with a one-line
// summary of their set prescription.
func (s *WorkoutStore) versionExercises(ctx context.Context, workoutIDs []string) (map[string][]versionExercise, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT we.id, we.workout_id, COALESCE(NULLIF(we.exercise_name, ''), we.movement_name),
		        we.suggested_sets, we.suggested_reps,
		        s.set_type, s.reps_lo, s.reps_hi, s.duration_sec, s.target_rir_lo, s.target_rir_hi,
		        s.target_weight, s.target_weight_unit, l.equipment, l.weight, l.unit
		 FROM workout_exercises we
		 LEFT JOIN workout_sections ws ON ws.id = we.section_id
		 LEFT JOIN workout_exercise_sets s ON s.workout_exercise_id = we.id
		 LEFT JOIN LATERAL (
		   SELECT array_agg(equipment_type ORDER BY equipment_type) AS equipment,
		          array_agg(target_weight::float8 ORDER BY equipment_type) AS weight,
		          array_agg(target_weight_unit ORDER BY equipment_type) AS unit
		   FROM workout_exercise_set_loads WHERE workout_exercise_set_id = s.id
		 ) l ON true
		 WHERE we.workout_id = ANY($1::uuid[])
		 ORDER BY we.workout_id, COALESCE(ws.sort_order, 0), we.sort_order, we.created_at, we.id, s.set_index`,
		workoutIDs,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type exerciseAcc struct {
		workoutID, name string
		suggestedSets   *int
		suggestedReps   *int
		sets            []string
	}
	var order []*exerciseAcc
	var last *exerciseAcc
	var lastID string
	for rows.Next() {
		var exerciseID, workoutID, name string
		var suggestedSets, suggestedReps *int
		var setType, unit *string
		var repsLo, repsHi, durationSec, rirLo, rirHi *int
		var weight *float64
		var loadEquipment, loadUnits []string
		var loadWeights []float64
		if err := rows.Scan(&exerciseID, &workoutID, &name, &suggestedSets, &suggestedReps,
			&setType, &repsLo, &repsHi, &durationSec, &rirLo, &rirHi, &weight, &unit,
			&loadEquipment, &loadWeights, &loadUnits); err != nil {
			return nil, err
		}
		if last == nil || exerciseID != lastID {
			last = &exerciseAcc{workoutID: workoutID, name: name, suggestedSets: suggestedSets, suggestedReps: suggestedReps}
			order = append(order, last)
			lastID = exerciseID
		}
		if setType != nil {
			loads := make([]WorkoutExerciseSetLoad, len(loadEquipment))
			for i := range loads {
				loads[i] = WorkoutExerciseSetLoad{EquipmentType: loadEquipment[i], TargetWeight: loadWeights[i], TargetWeightUnit: loadUnits[i]}
			}
			last.sets = append(last.sets, describeSet(*setType, repsLo, repsHi, durationSec, rirLo, rirHi, weight, unit, loads))
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := map[string][]versionExercise{}
	seen := map[string]int{}
	for _, e := range order {
		summary := summarizeSets(e.sets)
		if len(e.sets) == 0 {
			summary = summarizeSuggested(e.suggestedSets, e.suggestedReps)
		}
		occurrence := seen[e.workoutID+"|"+strings.ToLower(e.name)]
		seen[e.workoutID+"|"+strings.ToLower(e.name)]++
		out[e.workoutID] = append(out[e.workoutID], versionExercise{
			key:     fmt.Sprintf("%s#%d", strings.ToLower(e.name), occurrence),
			name:    e.name,
			summary: summary,
		})
	}
	return out, nil
}

// describeSet is one set as a line of history. A movement or family slot's
// loads live per equipment type, so each is named: "@ dumbbell 30 lb".
func describeSet(setType string, repsLo, repsHi, durationSec, rirLo, rirHi *int, weight *float64, unit *string, loads []WorkoutExerciseSetLoad) string {
	var sb strings.Builder
	if setType == "warmup" {
		sb.WriteString("warm-up ")
	}
	switch {
	case setType == "amrap" || setType == "max_unbroken":
		sb.WriteString("AMRAP")
	case repsLo != nil && repsHi != nil && *repsLo != *repsHi:
		fmt.Fprintf(&sb, "%d–%d reps", *repsLo, *repsHi)
	case repsLo != nil:
		fmt.Fprintf(&sb, "%d reps", *repsLo)
	case repsHi != nil:
		fmt.Fprintf(&sb, "%d reps", *repsHi)
	case durationSec != nil:
		fmt.Fprintf(&sb, "%ds", *durationSec)
	default:
		sb.WriteString("set")
	}
	if weight != nil {
		u := "lb"
		if unit != nil {
			u = *unit
		}
		fmt.Fprintf(&sb, " @ %s %s", formatWeight(*weight), u)
	}
	if len(loads) > 0 {
		parts := make([]string, len(loads))
		for i, l := range loads {
			parts[i] = fmt.Sprintf("%s %s %s", strings.ReplaceAll(l.EquipmentType, "_", " "), formatWeight(l.TargetWeight), l.TargetWeightUnit)
		}
		fmt.Fprintf(&sb, " @ %s", strings.Join(parts, " / "))
	}
	switch {
	case rirLo != nil && rirHi != nil && *rirLo != *rirHi:
		fmt.Fprintf(&sb, ", %d–%d RIR", *rirLo, *rirHi)
	case rirLo != nil:
		fmt.Fprintf(&sb, ", %d RIR", *rirLo)
	case rirHi != nil:
		fmt.Fprintf(&sb, ", %d RIR", *rirHi)
	}
	return sb.String()
}

func formatWeight(w float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", w), "0"), ".")
}

// summarizeSets collapses runs of identical sets: "3 × 8–10 reps @ 135 lb, 1–3 RIR".
func summarizeSets(sets []string) string {
	var parts []string
	for i := 0; i < len(sets); {
		j := i
		for j < len(sets) && sets[j] == sets[i] {
			j++
		}
		parts = append(parts, fmt.Sprintf("%d × %s", j-i, sets[i]))
		i = j
	}
	return strings.Join(parts, "; ")
}

func summarizeSuggested(sets, reps *int) string {
	switch {
	case sets != nil && reps != nil:
		return fmt.Sprintf("%d × %d reps", *sets, *reps)
	case sets != nil:
		return fmt.Sprintf("%d sets", *sets)
	case reps != nil:
		return fmt.Sprintf("%d reps", *reps)
	}
	return "no prescription"
}

func diffVersionExercises(before, after []versionExercise) []WorkoutVersionChange {
	changes := []WorkoutVersionChange{}
	prev := map[string]versionExercise{}
	for _, e := range before {
		prev[e.key] = e
	}
	matched := map[string]bool{}
	for _, e := range after {
		summary := e.summary
		old, ok := prev[e.key]
		switch {
		case !ok:
			changes = append(changes, WorkoutVersionChange{ExerciseName: e.name, Kind: "added", After: &summary})
		case old.summary != e.summary:
			oldSummary := old.summary
			changes = append(changes, WorkoutVersionChange{ExerciseName: e.name, Kind: "changed", Before: &oldSummary, After: &summary})
		}
		matched[e.key] = true
	}
	for _, e := range before {
		if !matched[e.key] {
			summary := e.summary
			changes = append(changes, WorkoutVersionChange{ExerciseName: e.name, Kind: "removed", Before: &summary})
		}
	}
	return changes
}

// aiWorkoutReason is the first version's reason on a plan-generated workout.
const aiWorkoutReason = "Created from your AI fitness plan."

// createAIWorkout creates an origin = 'ai' workout (opted in to adaptive
// changes) from a generated session, inside the plan's transaction. Exercises
// without a name are skipped; if none remain, no workout is created and id is
// empty. The name gets a numeric suffix if the user already has one like it.
func createAIWorkout(ctx context.Context, tx pgx.Tx, userID, title, description string, exercises []GeneratedExercise) (id, rootID string, err error) {
	var valid []GeneratedExercise
	for _, e := range exercises {
		if strings.TrimSpace(e.Name) != "" {
			valid = append(valid, e)
		}
	}
	if len(valid) == 0 {
		return "", "", nil
	}

	base := strings.TrimSpace(title)
	if base == "" {
		base = "AI Workout"
	}
	name := base
	for n := 2; ; n++ {
		taken, err := userWorkoutNameTaken(ctx, tx, name, userID, "personalized", "")
		if err != nil {
			return "", "", err
		}
		if !taken {
			break
		}
		name = fmt.Sprintf("%s (%d)", base, n)
	}

	var notes *string
	if d := strings.TrimSpace(description); d != "" {
		notes = &d
	}
	reason := aiWorkoutReason
	if err := tx.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, default_session_mode, default_rest_duration, notes,
		                       created_by, edit_permission, origin, adaptive_enabled, version_author, version_reason)
		 VALUES ($1, 'personalized', 'youLead', 90, $2, $3, 'full', 'ai', true, 'engine', $4)
		 RETURNING id, root_id`,
		name, notes, userID, reason,
	).Scan(&id, &rootID); err != nil {
		return "", "", err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO workout_sections (workout_id, name, sort_order)
		VALUES ($1, 'Warmup', 0), ($1, 'Main', 1), ($1, 'Cooldown', 2)`, id); err != nil {
		return "", "", err
	}
	var mainSectionID string
	if err := tx.QueryRow(ctx,
		`SELECT id FROM workout_sections WHERE workout_id = $1 AND name = 'Main'`, id,
	).Scan(&mainSectionID); err != nil {
		return "", "", err
	}

	for i, e := range valid {
		sets := clampInt(e.Sets, 1, 10)
		repsLo := clampInt(e.RepsLo, 1, 100)
		repsHi := clampInt(e.RepsHi, repsLo, 100)
		var movementID *string
		movementName := strings.TrimSpace(e.Name)
		var mID, mName string
		err := tx.QueryRow(ctx,
			`SELECT id, name FROM movements
			 WHERE LOWER(name) = LOWER($1) AND deleted_at IS NULL AND catalog_status = 'approved'
			 ORDER BY created_at LIMIT 1`, movementName,
		).Scan(&mID, &mName)
		switch {
		case err == nil:
			movementID, movementName = &mID, mName
		case !errors.Is(err, pgx.ErrNoRows):
			return "", "", err
		}

		var exerciseID string
		if err := tx.QueryRow(ctx,
			`INSERT INTO workout_exercises
			   (workout_id, movement_id, movement_name, exercise_name, exercise_type, section, section_id,
			    sort_order, suggested_sets, suggested_reps, rest_duration)
			 VALUES ($1, $2, $3, $4, 'set', 'main', $5, $6, $7, $8, $9)
			 RETURNING id`,
			id, movementID, movementName, strings.TrimSpace(e.Name), mainSectionID, i, sets, repsHi, e.RestSec,
		).Scan(&exerciseID); err != nil {
			return "", "", err
		}

		inputs := make([]WorkoutExerciseSetInput, sets)
		for j := range inputs {
			lo, hi := repsLo, repsHi
			inputs[j] = WorkoutExerciseSetInput{
				SetIndex:     j,
				SetType:      "working",
				RepsLo:       &lo,
				RepsHi:       &hi,
				TargetRirLo:  clampRIR(e.TargetRirLo),
				TargetRirHi:  clampRIR(e.TargetRirHi),
				RestAfterSec: e.RestSec,
			}
			if inputs[j].TargetRirLo != nil && inputs[j].TargetRirHi != nil && *inputs[j].TargetRirLo > *inputs[j].TargetRirHi {
				inputs[j].TargetRirLo, inputs[j].TargetRirHi = inputs[j].TargetRirHi, inputs[j].TargetRirLo
			}
		}
		if err := replaceExerciseSets(ctx, tx, exerciseID, inputs); err != nil {
			return "", "", err
		}
	}
	return id, rootID, nil
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampRIR(v *int) *int {
	if v == nil {
		return nil
	}
	c := clampInt(*v, 0, 5)
	return &c
}

// latestOwnVersionJoin joins lw, the newest live version of w's lineage, when
// w belongs to ownerCol's user. Queue, recurring and scheduled rows store the
// version they were created with; reading through lw sends the user to the
// current prescription, including every version the engine has written since.
// A trainer's or coach's workout (w owned by someone else) stays pinned, and
// lw is NULL when the whole lineage is deleted, so callers COALESCE back to
// the stored id.
func latestOwnVersionJoin(ownerCol string) string {
	return `
	LEFT JOIN LATERAL (
		SELECT l.id, l.name FROM workouts l
		WHERE l.root_id = w.root_id AND l.created_by = w.created_by
		  AND w.created_by = ` + ownerCol + ` AND l.deleted_at IS NULL
		ORDER BY l.version DESC LIMIT 1
	) lw ON true`
}

// LatestVersionID returns the id of the newest version of workoutID's lineage
// owned by userID, or pgx.ErrNoRows.
func (s *WorkoutStore) LatestVersionID(ctx context.Context, workoutID, userID string) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx,
		`SELECT l.id FROM workouts w
		 JOIN workouts l ON l.root_id = w.root_id AND l.created_by = w.created_by
		 WHERE w.id = $1 AND w.created_by = $2 AND l.deleted_at IS NULL
		 ORDER BY l.version DESC LIMIT 1`,
		workoutID, userID,
	).Scan(&id)
	return id, err
}
