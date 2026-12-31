package db

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrAlreadyInLibrary is returned when a user tries to add a workout that is
// already in their professional workout library.
var ErrAlreadyInLibrary = errors.New("workout already in library")

var ErrSectionNotEmpty = errors.New("workout section is not empty")

var ErrSectionNameTaken = errors.New("workout section name already exists")

var ErrInvalidSectionOrder = errors.New("section IDs must be an exact permutation of the workout sections")

var ErrChoiceGroupInvariant = errors.New("choice groups require at least two exercises")

var ErrChoiceGroupOptionalExercise = errors.New("choice groups cannot contain optional exercises")

// ErrChoiceGroupPerSide: only one exercise of a choose-one group is done, so
// there are no sides to run across exercises.
var ErrChoiceGroupPerSide = errors.New("a choose-one group does only one of its exercises, so it cannot run all left sides then all right sides")

func normalizeGroupKind(groupKind string) string {
	if groupKind == "" {
		return "superset"
	}
	return groupKind
}

func normalizeSideOrder(sideOrder string) string {
	if sideOrder == "" {
		return "per_exercise"
	}
	return sideOrder
}

func ensureChoiceCanLoseMember(ctx context.Context, tx pgx.Tx, groupID *string) error {
	if groupID == nil {
		return nil
	}
	var kind string
	if err := tx.QueryRow(ctx, `SELECT group_kind FROM workout_supersets WHERE id=$1 FOR UPDATE`, *groupID).Scan(&kind); err != nil {
		return err
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM workout_exercises WHERE superset_id=$1`, *groupID).Scan(&count); err != nil {
		return err
	}
	if kind == "choice" && count <= 2 {
		return ErrChoiceGroupInvariant
	}
	return nil
}

func validateChoiceAssignment(ctx context.Context, tx pgx.Tx, groupID *string, isOptional bool) error {
	if groupID == nil {
		return nil
	}
	var kind string
	if err := tx.QueryRow(ctx, `SELECT group_kind FROM workout_supersets WHERE id=$1 FOR UPDATE`, *groupID).Scan(&kind); err != nil {
		return missingReference(err)
	}
	if kind == "choice" && isOptional {
		return ErrChoiceGroupOptionalExercise
	}
	return nil
}

func isSectionNameTakenErr(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" &&
		pgErr.ConstraintName == "workout_sections_workout_id_name_idx"
}

// nameExistsForUser returns true when another workout (different root_id) in
// the same space already uses this name in its latest version.
// excludeRootID should be the current workout's root_id on edits, or "" on creates.
func (s *WorkoutStore) nameExistsForUser(ctx context.Context, name, userID, workoutType, excludeRootID string) (bool, error) {
	return userWorkoutNameTaken(ctx, s.pool, name, userID, workoutType, excludeRootID)
}

func userWorkoutNameTaken(ctx context.Context, q queryRower, name, userID, workoutType, excludeRootID string) (bool, error) {
	var exists bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS(
		    SELECT 1 FROM (
		        SELECT name, root_id,
		               ROW_NUMBER() OVER (PARTITION BY root_id ORDER BY version DESC) AS rn
		        FROM workouts
		        WHERE created_by = $1 AND workout_type = $2 AND deleted_at IS NULL
		    ) ranked
		    WHERE rn = 1
		      AND LOWER(name) = LOWER($3)
		      AND ($4 = '' OR root_id::text != $4)
		)`,
		userID, workoutType, name, excludeRootID,
	).Scan(&exists)
	return exists, err
}

// nameExistsInCatalog returns true when an approved professional workout with
// this name already exists in its latest approved version (excludes the current
// root_id on edits). Pending, rejected and private workouts are not in the
// catalog, so they claim no name.
func (s *WorkoutStore) nameExistsInCatalog(ctx context.Context, name, excludeRootID string) (bool, error) {
	return catalogWorkoutNameTaken(ctx, s.pool, name, excludeRootID)
}

func catalogWorkoutNameTaken(ctx context.Context, q queryRower, name, excludeRootID string) (bool, error) {
	var exists bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS(
		    SELECT 1 FROM (
		        SELECT name, root_id,
		               ROW_NUMBER() OVER (PARTITION BY root_id ORDER BY version DESC) AS rn
		        FROM workouts
		        WHERE workout_type = 'professional' AND catalog_status = 'approved' AND deleted_at IS NULL
		    ) ranked
		    WHERE rn = 1
		      AND LOWER(name) = LOWER($1)
		      AND ($2 = '' OR root_id::text != $2)
		)`,
		name, excludeRootID,
	).Scan(&exists)
	return exists, err
}

type Workout struct {
	ID                  string    `json:"id"`
	Name                string    `json:"name"`
	WorkoutType         string    `json:"workout_type"`
	DefaultSessionMode  string    `json:"default_session_mode"`
	DefaultRestDuration int       `json:"default_rest_duration"`
	SetupDuration       int       `json:"setup_duration"`
	Notes               *string   `json:"notes"`
	SportID             *string   `json:"sport_id"`
	SportName           *string   `json:"sport_name"`
	ExerciseCount       int       `json:"exercise_count"`
	CreatedBy           *string   `json:"created_by"`
	RootID              string    `json:"root_id"`
	Version             int       `json:"version"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
	EditPermission      string    `json:"edit_permission"`
	CatalogStatus       string    `json:"catalog_status"`
	CatalogNote         *string   `json:"catalog_note"`
	Origin              string    `json:"origin"`
	AdaptiveEnabled     bool      `json:"adaptive_enabled"`
	SourceRootID        *string   `json:"source_root_id"`
	VersionAuthor       string    `json:"version_author"`
	VersionReason       *string   `json:"version_reason"`
	// ArchivedAt is when the lineage was archived: hidden from My Workouts
	// and the pickers until restored. Every version carries it.
	ArchivedAt *time.Time `json:"archived_at"`
}

// WorkoutExercise is one exercise slot in a workout.
//
// # Superset contract (Option A)
//
// When SupersetID is non-nil, this exercise belongs to a Superset group.
// In that case SuggestedSets MUST be nil and is ignored by all read paths;
// use the parent Superset.Rounds as the set count instead.
//
// When SupersetID is nil (standalone), SuggestedSets is the set count as
// usual.
//
// Per-set ramp: each WorkoutExerciseSet row describes the prescription for
// ONE round of the exercise. Superset.Rounds controls how many times that
// ramp plays (e.g. Rounds=3 with one WorkoutExerciseSet row = that
// prescription repeated 3 times through the circuit).
type WorkoutExercise struct {
	ID                   string          `json:"id"`
	WorkoutID            string          `json:"workout_id"`
	MovementID           *string         `json:"movement_id"`
	MovementName         string          `json:"movement_name"`
	ExerciseName         string          `json:"exercise_name"`
	ExerciseType         string          `json:"exercise_type"`
	Section              string          `json:"section"`
	SectionID            *string         `json:"section_id"`
	SortOrder            int             `json:"sort_order"`
	SuggestedSets        *int            `json:"suggested_sets"`
	SuggestedReps        *int            `json:"suggested_reps"`
	ResistanceType       *string         `json:"resistance_type"`
	WeightType           *string         `json:"weight_type"`
	IsBilateral          bool            `json:"is_bilateral"`
	Laterality           string          `json:"laterality"`
	SuggestedDuration    *int            `json:"suggested_duration"`
	SuggestedDistance    *float64        `json:"suggested_distance"`
	DistanceUnit         *string         `json:"distance_unit"`
	RestDuration         *int            `json:"rest_duration"`
	InterSideRestSec     *int            `json:"inter_side_rest_sec"`
	Notes                *string         `json:"notes"`
	SupersetID           *string         `json:"superset_id"`
	IsOptional           bool            `json:"is_optional"`
	CreatedAt            time.Time       `json:"created_at"`
	MovementNotes        *string         `json:"movement_notes"`
	VideoURL             *string         `json:"video_url"`
	HasPhoto             bool            `json:"has_photo"`
	MovementInstructions json.RawMessage `json:"movement_instructions"`
	CatalogExerciseID    *string         `json:"catalog_exercise_id"`
	// Pose is the figure: the slot's family, else the catalog
	// exercise's family, else the movement unless that family is custom or
	// 'none'. A custom exercise is matched only for the workout's owner.
	Pose *Pose `json:"pose"`
	// SlotKind is "exercise" for a concrete exercise, "movement" for a
	// movement slot whose exercise the trainee picks at workout time,
	// "family" for a family slot whose equipment they pick, or
	// "body_area" for a body-area slot naming muscle groups.
	SlotKind            string   `json:"slot_kind"`
	FamilyID            *string  `json:"family_id"`
	MuscleGroups        []string `json:"muscle_groups"`
	DefaultExerciseID   *string  `json:"default_exercise_id"`
	ExcludedExerciseIDs []string `json:"excluded_exercise_ids"`
	// DefaultExerciseName and ExcludedExercises name a slot's default and
	// hidden exercises for read-only views; hidden ones are never in Options.
	DefaultExerciseName *string           `json:"default_exercise_name,omitempty"`
	ExcludedExercises   []SlotExerciseRef `json:"excluded_exercises,omitempty"`
	// Options and SelectedExerciseID are resolved per request for a movement
	// slot, as seen by the requesting user.
	Options            *[]SlotOption                `json:"options,omitempty"`
	SelectedExerciseID *string                      `json:"selected_exercise_id,omitempty"`
	Sets               []WorkoutExerciseSet         `json:"sets"`
	Alternatives       []WorkoutExerciseAlternative `json:"alternatives"`
	Interval           *WorkoutExerciseInterval     `json:"interval"`
	Cardio             *WorkoutExerciseCardio       `json:"cardio"`
}

// WorkoutExerciseSet is one row in the per-set prescription ramp for an exercise.
// Inside a Superset, each row describes the prescription for ONE round of the
// exercise; Superset.Rounds controls how many times the ramp plays.
type WorkoutExerciseSet struct {
	ID                string    `json:"id"`
	WorkoutExerciseID string    `json:"workout_exercise_id"`
	SetIndex          int       `json:"set_index"`
	SetType           string    `json:"set_type"`
	RepsLo            *int      `json:"reps_lo"`
	RepsHi            *int      `json:"reps_hi"`
	DurationSec       *int      `json:"duration_sec"`
	Tempo             *string   `json:"tempo"`
	TargetRpeLo       *int      `json:"target_rpe_lo"`
	TargetRpeHi       *int      `json:"target_rpe_hi"`
	TargetRirLo       *int      `json:"target_rir_lo"`
	TargetRirHi       *int      `json:"target_rir_hi"`
	TargetWeight      *float64  `json:"target_weight"`
	TargetWeightUnit  *string   `json:"target_weight_unit"`
	WeightHint        *string   `json:"weight_hint"`
	RestAfterSec      *int      `json:"rest_after_sec"`
	Notes             *string   `json:"notes"`
	CreatedAt         time.Time `json:"created_at"`
	// Loads are a movement slot set's target weights, one per equipment type.
	Loads []WorkoutExerciseSetLoad `json:"loads"`
}

// WorkoutExerciseSetLoad is a movement slot set's target weight for one
// equipment type (adaptive.EquipmentType's vocabulary).
type WorkoutExerciseSetLoad struct {
	EquipmentType    string  `json:"equipment_type"`
	TargetWeight     float64 `json:"target_weight"`
	TargetWeightUnit string  `json:"target_weight_unit"`
}

// WorkoutExerciseSetInput is the write-side shape for a per-set prescription row.
type WorkoutExerciseSetInput struct {
	SetIndex    int     `json:"set_index"`
	SetType     string  `json:"set_type"`
	RepsLo      *int    `json:"reps_lo"`
	RepsHi      *int    `json:"reps_hi"`
	DurationSec *int    `json:"duration_sec"`
	Tempo       *string `json:"tempo"`
	TargetRpeLo *int    `json:"target_rpe_lo"`
	TargetRpeHi *int    `json:"target_rpe_hi"`
	TargetRirLo *int    `json:"target_rir_lo"`
	TargetRirHi *int    `json:"target_rir_hi"`
	// TargetWeight is a numeric load in TargetWeightUnit ("lb" when omitted);
	// WeightHint stays free text for notes like "bodyweight".
	TargetWeight     *float64 `json:"target_weight"`
	TargetWeightUnit *string  `json:"target_weight_unit"`
	WeightHint       *string  `json:"weight_hint"`
	RestAfterSec     *int     `json:"rest_after_sec"`
	Notes            *string  `json:"notes"`
	// Loads are a movement slot set's target weights, one per equipment type.
	Loads []WorkoutExerciseSetLoad `json:"loads"`
}

// WorkoutExerciseAlternative is one substitution movement for a workout exercise.
type WorkoutExerciseAlternative struct {
	WorkoutExerciseID string  `json:"workout_exercise_id"`
	MovementID        string  `json:"movement_id"`
	MovementName      string  `json:"movement_name"`
	SortOrder         int     `json:"sort_order"`
	Notes             *string `json:"notes"`
	// ExerciseID links the alternative to the exercise it is; nil for one
	// saved before links, or whose exercise was deleted.
	ExerciseID *string `json:"exercise_id"`
	// Exercise is the linked exercise, while it exists.
	Exercise *AlternativeExercise `json:"exercise,omitempty"`
}

// AlternativeExercise is a linked alternative's exercise: a slot option's
// equipment, laterality and pose, with its movement's form cues and video.
type AlternativeExercise struct {
	SlotOption
	MovementNotes        *string         `json:"movement_notes"`
	VideoURL             *string         `json:"video_url"`
	MovementInstructions json.RawMessage `json:"movement_instructions"`
}

// WorkoutExerciseAlternativeInput is the write-side shape for an alternative row.
// With ExerciseID set, the movement and name are taken from that exercise.
type WorkoutExerciseAlternativeInput struct {
	MovementID   string  `json:"movement_id"`
	MovementName string  `json:"movement_name"`
	SortOrder    int     `json:"sort_order"`
	Notes        *string `json:"notes"`
	ExerciseID   *string `json:"exercise_id"`
}

// WorkoutExerciseInterval is the interval-block prescription for an interval-type exercise.
type WorkoutExerciseInterval struct {
	ID                string    `json:"id"`
	WorkoutExerciseID string    `json:"workout_exercise_id"`
	WorkDurationSec   int       `json:"work_duration_sec"`
	RestDurationSec   int       `json:"rest_duration_sec"`
	Rounds            int       `json:"rounds"`
	Notes             *string   `json:"notes"`
	CreatedAt         time.Time `json:"created_at"`
}

// WorkoutExerciseIntervalInput is the write-side shape for an interval prescription.
type WorkoutExerciseIntervalInput struct {
	WorkDurationSec int     `json:"work_duration_sec"`
	RestDurationSec int     `json:"rest_duration_sec"`
	Rounds          int     `json:"rounds"`
	Notes           *string `json:"notes"`
}

// WorkoutExerciseCardio is the cardio-of-choice prescription for a cardio-type exercise.
type WorkoutExerciseCardio struct {
	ID                string    `json:"id"`
	WorkoutExerciseID string    `json:"workout_exercise_id"`
	Modality          string    `json:"modality"`
	Notes             *string   `json:"notes"`
	CreatedAt         time.Time `json:"created_at"`
}

// WorkoutExerciseCardioInput is the write-side shape for a cardio prescription.
type WorkoutExerciseCardioInput struct {
	Modality string  `json:"modality"`
	Notes    *string `json:"notes"`
}

// Superset groups two or more WorkoutExercise rows that are performed together
// in rotation.
//
// # Superset contract (Option A)
//
// Rounds is the authoritative set count for every exercise in this group.
// WorkoutExercise.SuggestedSets MUST be nil for grouped exercises; all read
// paths use Rounds instead.
//
// Per-set ramp: each WorkoutExerciseSet row on a member exercise describes
// the prescription for one round. Rounds controls how many times that ramp
// plays through the circuit.
type Superset struct {
	ID                      string    `json:"id"`
	WorkoutID               string    `json:"workout_id"`
	Name                    string    `json:"name"`
	Section                 string    `json:"section"`
	SectionID               *string   `json:"section_id"`
	SortOrder               int       `json:"sort_order"`
	Rounds                  int       `json:"rounds"`
	GroupKind               string    `json:"group_kind"`
	IsOptional              bool      `json:"is_optional"`
	RestBetweenExercisesSec int       `json:"rest_between_exercises_sec"`
	RestAfterRoundSec       int       `json:"rest_after_round_sec"`
	SetupSec                int       `json:"setup_sec"`
	SideOrder               string    `json:"side_order"`
	CreatedAt               time.Time `json:"created_at"`
}

type WorkoutSection struct {
	ID          string    `json:"id"`
	WorkoutID   string    `json:"workout_id"`
	Name        string    `json:"name"`
	SortOrder   int       `json:"sort_order"`
	IsOptional  bool      `json:"is_optional"`
	SessionMode *string   `json:"session_mode"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type WorkoutDetail struct {
	Workout
	Exercises []WorkoutExercise `json:"exercises"`
	Supersets []Superset        `json:"supersets"`
	Sections  []WorkoutSection  `json:"sections"`
}

type WorkoutStore struct {
	pool *pgxpool.Pool
}

type WorkoutDeletePreview struct {
	WorkoutLogs           int `json:"workout_logs"`
	DistinctAffectedUsers int `json:"distinct_affected_users"`
}

func NewWorkoutStore(pool *pgxpool.Pool) *WorkoutStore {
	return &WorkoutStore{pool: pool}
}

func (s *WorkoutStore) DeletePreview(ctx context.Context, id string) (WorkoutDeletePreview, error) {
	return workoutDeletePreview(ctx, s.pool, id)
}

func workoutDeletePreview(ctx context.Context, q queryRower, id string) (WorkoutDeletePreview, error) {
	var preview WorkoutDeletePreview
	err := q.QueryRow(ctx, `
		SELECT count(wl.id), count(DISTINCT wl.created_by)
		FROM workouts w
		LEFT JOIN workout_logs wl ON wl.workout_id = w.id
		WHERE w.id = $1
		GROUP BY w.id`, id).Scan(&preview.WorkoutLogs, &preview.DistinctAffectedUsers)
	return preview, err
}

const workoutCols = `id, name, workout_type, default_session_mode, default_rest_duration, setup_duration,
	notes, sport_id, sport_name, created_by, root_id, version, created_at, updated_at, edit_permission, catalog_status, catalog_note,
	origin, adaptive_enabled, source_root_id, version_author, version_reason, archived_at`

func scanWorkoutWithCount(row interface {
	Scan(...any) error
}, w *Workout) error {
	return row.Scan(
		&w.ID, &w.Name, &w.WorkoutType, &w.DefaultSessionMode, &w.DefaultRestDuration, &w.SetupDuration,
		&w.Notes, &w.SportID, &w.SportName, &w.CreatedBy, &w.RootID, &w.Version,
		&w.CreatedAt, &w.UpdatedAt, &w.EditPermission, &w.CatalogStatus, &w.CatalogNote,
		&w.Origin, &w.AdaptiveEnabled, &w.SourceRootID, &w.VersionAuthor, &w.VersionReason, &w.ArchivedAt, &w.ExerciseCount,
	)
}

func scanWorkout(row interface {
	Scan(...any) error
}, w *Workout) error {
	return row.Scan(
		&w.ID, &w.Name, &w.WorkoutType, &w.DefaultSessionMode, &w.DefaultRestDuration, &w.SetupDuration,
		&w.Notes, &w.SportID, &w.SportName, &w.CreatedBy, &w.RootID, &w.Version,
		&w.CreatedAt, &w.UpdatedAt, &w.EditPermission, &w.CatalogStatus, &w.CatalogNote,
		&w.Origin, &w.AdaptiveEnabled, &w.SourceRootID, &w.VersionAuthor, &w.VersionReason, &w.ArchivedAt,
	)
}

const workoutExerciseCols = `id, workout_id, movement_id, movement_name, exercise_name, exercise_type,
	section, section_id, sort_order, suggested_sets, suggested_reps, resistance_type, weight_type, is_bilateral, laterality,
	suggested_duration, suggested_distance, distance_unit, rest_duration, inter_side_rest_sec, notes, created_at, superset_id, is_optional,
	(SELECT notes FROM movements WHERE id = movement_id) AS movement_notes,
	CASE WHEN media_verified('workout_exercise', id, 'video', convert_to(video_url, 'UTF8')) THEN video_url END,
	(photo IS NOT NULL AND octet_length(photo) > 0 AND media_verified('workout_exercise', id, 'photo', photo)) AS has_photo,
	(SELECT instructions FROM movements WHERE id = movement_id) AS movement_instructions,
	(SELECT x.id FROM exercises x
	  WHERE workout_exercises.slot_kind = 'exercise'
	    AND LOWER(x.name) = LOWER(workout_exercises.exercise_name) AND x.deleted_at IS NULL
	  ORDER BY (x.resistance_type IS NOT DISTINCT FROM workout_exercises.resistance_type
	        AND x.weight_type IS NOT DISTINCT FROM workout_exercises.weight_type) DESC,
	        x.is_custom, x.created_at
	  LIMIT 1) AS catalog_exercise_id,
	slot_kind, default_exercise_id,
	(SELECT name FROM exercises WHERE id = default_exercise_id) AS default_exercise_name,
	family_id, muscle_groups,
	(SELECT CASE WHEN f.id IS NULL OR (NOT f.is_custom AND f.pose_status = 'reviewed')
	             THEN COALESCE(f.pose, (SELECT pose FROM movements WHERE id = workout_exercises.movement_id))
	             ELSE f.pose END
	  FROM (SELECT COALESCE(workout_exercises.family_id, (SELECT x.family_id FROM exercises x
	    WHERE workout_exercises.slot_kind = 'exercise'
	      AND LOWER(x.name) = LOWER(workout_exercises.exercise_name) AND x.deleted_at IS NULL
	      AND (NOT x.is_custom OR x.created_by = (SELECT created_by FROM workouts WHERE id = workout_exercises.workout_id))
	    ORDER BY (x.resistance_type IS NOT DISTINCT FROM workout_exercises.resistance_type
	          AND x.weight_type IS NOT DISTINCT FROM workout_exercises.weight_type) DESC,
	          x.is_custom, x.created_at
	    LIMIT 1)) AS id) r
	  LEFT JOIN exercise_families f ON f.id = r.id) AS pose`

func scanWorkoutExercise(ctx context.Context, row interface {
	Scan(...any) error
}, e *WorkoutExercise) error {
	if err := row.Scan(
		&e.ID, &e.WorkoutID, &e.MovementID, &e.MovementName, &e.ExerciseName, &e.ExerciseType,
		&e.Section, &e.SectionID, &e.SortOrder, &e.SuggestedSets, &e.SuggestedReps,
		&e.ResistanceType, &e.WeightType, &e.IsBilateral, &e.Laterality,
		&e.SuggestedDuration, &e.SuggestedDistance, &e.DistanceUnit,
		&e.RestDuration, &e.InterSideRestSec, &e.Notes, &e.CreatedAt, &e.SupersetID, &e.IsOptional, &e.MovementNotes,
		&e.VideoURL, &e.HasPhoto, &e.MovementInstructions,
		&e.CatalogExerciseID,
		&e.SlotKind, &e.DefaultExerciseID, &e.DefaultExerciseName,
		&e.FamilyID, &e.MuscleGroups, &e.Pose,
	); err != nil {
		return err
	}
	servePose(ctx, e.Pose)
	return nil
}

// GetExercisePhoto returns the raw photo bytes for a workout exercise, to a
// user who may see its workout.
func (s *WorkoutStore) GetExercisePhoto(ctx context.Context, exerciseID, userID string) ([]byte, error) {
	var photo []byte
	err := s.pool.QueryRow(ctx,
		`SELECT we.photo FROM workout_exercises we JOIN workouts w ON w.id=we.workout_id
		 WHERE we.id=$1 AND w.deleted_at IS NULL
		 AND NOT EXISTS (SELECT 1 FROM workout_exercises required JOIN movements m ON m.id=required.movement_id WHERE required.workout_id=w.id AND m.deleted_at IS NOT NULL)
		 AND media_verified('workout_exercise', we.id, 'photo', we.photo) AND NOT EXISTS (SELECT 1 FROM content_access_restrictions car
		 WHERE car.content_type='workout' AND car.root_id=w.root_id AND car.owner_user_id <> $2::uuid)
		 -- Only where the workout itself is visible: GetPublic or GetWithExercises.
		 AND (w.workout_type = 'professional' OR `+workoutVisibleTo("$2")+`)`, exerciseID, userID,
	).Scan(&photo)
	return photo, err
}

func scanSuperset(row interface {
	Scan(...any) error
}, s *Superset) error {
	return row.Scan(&s.ID, &s.WorkoutID, &s.Name, &s.Section, &s.SectionID, &s.SortOrder, &s.Rounds, &s.GroupKind, &s.IsOptional, &s.RestBetweenExercisesSec, &s.RestAfterRoundSec, &s.SetupSec, &s.SideOrder, &s.CreatedAt)
}

func scanWorkoutSection(row interface {
	Scan(...any) error
}, section *WorkoutSection) error {
	return row.Scan(&section.ID, &section.WorkoutID, &section.Name, &section.SortOrder, &section.IsOptional, &section.SessionMode, &section.CreatedAt, &section.UpdatedAt)
}

func resolveWorkoutSection(ctx context.Context, tx pgx.Tx, workoutID, legacyName string, sectionID *string) (string, string, error) {
	var id, canonicalName string
	if sectionID != nil {
		err := tx.QueryRow(ctx, `
			SELECT id, lower(name) FROM workout_sections
			WHERE workout_id=$1 AND id=$2`, workoutID, *sectionID).Scan(&id, &canonicalName)
		return id, canonicalName, missingReference(err)
	}
	if legacyName == "" {
		legacyName = "main"
	}
	err := tx.QueryRow(ctx, `
		SELECT id, lower(name) FROM workout_sections
		WHERE workout_id=$1 AND lower(name)=lower($2)`, workoutID, legacyName).Scan(&id, &canonicalName)
	return id, canonicalName, err
}

func (s *WorkoutStore) fetchSections(ctx context.Context, workoutIDs ...string) ([]WorkoutSection, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, workout_id, name, sort_order, is_optional, session_mode, created_at, updated_at
		FROM workout_sections WHERE workout_id = ANY($1::uuid[])
		ORDER BY sort_order, id`, workoutIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sections := []WorkoutSection{}
	for rows.Next() {
		var section WorkoutSection
		if err := scanWorkoutSection(rows, &section); err != nil {
			return nil, err
		}
		sections = append(sections, section)
	}
	return sections, rows.Err()
}

// fetchSupersets retrieves all supersets for the given workouts.
func (s *WorkoutStore) fetchSupersets(ctx context.Context, workoutIDs ...string) ([]Superset, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, workout_id, name, section, section_id, sort_order, rounds, group_kind, is_optional, rest_between_exercises_sec, rest_after_round_sec, setup_sec, side_order, created_at
		 FROM workout_supersets
		 WHERE workout_id = ANY($1::uuid[])
		 ORDER BY section, sort_order, created_at`,
		workoutIDs,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var supersets []Superset
	for rows.Next() {
		var sup Superset
		if err := scanSuperset(rows, &sup); err != nil {
			return nil, err
		}
		supersets = append(supersets, sup)
	}
	if supersets == nil {
		supersets = []Superset{}
	}
	return supersets, rows.Err()
}
