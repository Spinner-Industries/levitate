package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrDuplicateName is returned when a create or update would produce a name
// that already exists within the same space (marketplace or per-user).
var ErrDuplicateName = errors.New("name already exists in this space")

// ErrStaleExercise is returned when an update names the updated_at its form
// was loaded at and the exercise has been written since.
var ErrStaleExercise = errors.New("exercise changed since it was loaded")

type DeletedMovementError struct {
	Name string `json:"movement_name"`
}

func (e *DeletedMovementError) Error() string {
	return "required movement is deleted: " + e.Name
}

// isDuplicateNameErr returns true when err is a Postgres unique-violation (23505)
// on one of the name uniqueness indexes.
func isDuplicateNameErr(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return pgErr.ConstraintName == "exercises_catalog_name_unique" ||
			pgErr.ConstraintName == "exercises_user_name_unique"
	}
	return false
}

type Exercise struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	MovementID        *string   `json:"movement_id"`
	MovementName      string    `json:"movement_name"`
	ExerciseType      string    `json:"exercise_type"`
	SuggestedSets     *int      `json:"suggested_sets"`
	SuggestedReps     *int      `json:"suggested_reps"`
	ResistanceType    *string   `json:"resistance_type"`
	WeightType        *string   `json:"weight_type"`
	BandTypeID        *string   `json:"band_type_id"`
	MachineTypeID     *string   `json:"machine_type_id"`
	EquipmentID       *string   `json:"equipment_id"`
	IsBilateral       bool      `json:"is_bilateral"`
	Laterality        string    `json:"laterality"`
	SuggestedDuration *int      `json:"suggested_duration"`
	SuggestedDistance *float64  `json:"suggested_distance"`
	DistanceUnit      *string   `json:"distance_unit"`
	Notes             *string   `json:"notes"`
	IsCustom          bool      `json:"is_custom"`
	CatalogStatus     string    `json:"catalog_status"`
	CatalogNote       *string   `json:"catalog_note"`
	CreatedBy         *string   `json:"created_by"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
	MovementNotes     *string   `json:"movement_notes"`
	MovementCategory  *string   `json:"movement_category"`
	EquipmentName     *string   `json:"equipment_name"`
	BandTypeName      *string   `json:"band_type_name"`
	MachineTypeName   *string   `json:"machine_type_name"`
	FamilyID          *string   `json:"family_id"`
	FamilyName        *string   `json:"family_name"`
	Pose              *Pose     `json:"pose"`
	PoseSource        *string   `json:"pose_source"`
	Aliases           []string  `json:"aliases"`
}

type ExerciseStore struct {
	pool *pgxpool.Pool
}

type ExerciseDeletePreview struct {
	WorkoutExerciseNameMatches int `json:"workout_exercise_name_matches"`
}

type StaleDeletePreviewError struct {
	Preview any
}

func (e *StaleDeletePreviewError) Error() string {
	return "stale delete preview"
}

func NewExerciseStore(pool *pgxpool.Pool) *ExerciseStore {
	return &ExerciseStore{pool: pool}
}

func (s *ExerciseStore) DeletePreview(ctx context.Context, id string) (ExerciseDeletePreview, error) {
	return exerciseDeletePreview(ctx, s.pool, id)
}

func exerciseDeletePreview(ctx context.Context, q queryRower, id string) (ExerciseDeletePreview, error) {
	var preview ExerciseDeletePreview
	err := q.QueryRow(ctx, `
		SELECT (
			SELECT count(*)
			FROM workout_exercises we
			WHERE lower(we.exercise_name) = lower(e.name)
		)
		FROM exercises e
		WHERE e.id = $1`, id).Scan(&preview.WorkoutExerciseNameMatches)
	return preview, err
}

// exerciseCols resolves the movement, equipment, band and machine foreign keys to
// display labels alongside the raw ids, and the pose through the family, then
// the movement unless the family is custom or 'none', and the
// family's aliases. band_types has no name column, so its label is
// composed the same way the equipment pickers compose it.
const exerciseCols = `id, name, movement_id, movement_name, exercise_type,
	suggested_sets, suggested_reps, resistance_type, weight_type, band_type_id, machine_type_id, equipment_id, is_bilateral, laterality,
	suggested_duration, suggested_distance, distance_unit,
	notes, is_custom, catalog_status, catalog_note, created_by, created_at, updated_at,
	(SELECT notes FROM movements WHERE id = movement_id) AS movement_notes,
	(SELECT category FROM movements WHERE id = movement_id) AS movement_category,
	(SELECT name FROM equipment WHERE id = equipment_id) AS equipment_name,
	(SELECT concat_ws(' ', company, color, resistance_level) FROM band_types WHERE id = band_type_id) AS band_type_name,
	(SELECT concat_ws(' ', brand, name) FROM machine_types WHERE id = machine_type_id) AS machine_type_name,
	family_id, (SELECT name FROM exercise_families WHERE id = family_id) AS family_name,
	COALESCE((SELECT pose FROM exercise_families WHERE id = family_id),
	  (SELECT pose FROM movements WHERE id = movement_id
	     AND (family_id IS NULL OR EXISTS (SELECT 1 FROM exercise_families WHERE id = family_id AND NOT is_custom AND pose_status = 'reviewed')))) AS pose,
	CASE WHEN (SELECT pose FROM exercise_families WHERE id = family_id) IS NOT NULL THEN 'family'
	     WHEN (SELECT pose FROM movements WHERE id = movement_id
	             AND (family_id IS NULL OR EXISTS (SELECT 1 FROM exercise_families WHERE id = family_id AND NOT is_custom AND pose_status = 'reviewed'))) IS NOT NULL THEN 'movement' END AS pose_source,
	ARRAY(SELECT a.alias FROM exercise_family_aliases a WHERE a.family_id = exercises.family_id ORDER BY lower(a.alias), a.alias) AS aliases`

func scanExercise(ctx context.Context, row interface {
	Scan(...any) error
}, e *Exercise) error {
	if err := row.Scan(
		&e.ID, &e.Name, &e.MovementID, &e.MovementName, &e.ExerciseType,
		&e.SuggestedSets, &e.SuggestedReps, &e.ResistanceType, &e.WeightType, &e.BandTypeID, &e.MachineTypeID, &e.EquipmentID, &e.IsBilateral, &e.Laterality,
		&e.SuggestedDuration, &e.SuggestedDistance, &e.DistanceUnit,
		&e.Notes, &e.IsCustom, &e.CatalogStatus, &e.CatalogNote,
		&e.CreatedBy, &e.CreatedAt, &e.UpdatedAt, &e.MovementNotes, &e.MovementCategory, &e.EquipmentName,
		&e.BandTypeName, &e.MachineTypeName, &e.FamilyID, &e.FamilyName,
		&e.Pose, &e.PoseSource, &e.Aliases,
	); err != nil {
		return err
	}
	if e.Aliases == nil {
		e.Aliases = []string{}
	}
	servePose(ctx, e.Pose)
	return nil
}

// ListApproved returns all approved exercises ordered by name.
func (s *ExerciseStore) ListApproved(ctx context.Context) ([]Exercise, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+exerciseCols+`
		 FROM exercises
		 WHERE catalog_status = 'approved' AND deleted_at IS NULL
		   AND (movement_id IS NULL OR EXISTS (SELECT 1 FROM movements m WHERE m.id=movement_id AND m.deleted_at IS NULL))
		 ORDER BY name`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var exercises []Exercise
	for rows.Next() {
		var e Exercise
		if err := scanExercise(ctx, rows, &e); err != nil {
			return nil, err
		}
		exercises = append(exercises, e)
	}
	return exercises, rows.Err()
}

// ListMine returns all custom exercises created by userID, newest first.
func (s *ExerciseStore) ListMine(ctx context.Context, userID string) ([]Exercise, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+exerciseCols+`
		 FROM exercises
		 WHERE is_custom = true AND created_by = $1 AND deleted_at IS NULL
		   AND (movement_id IS NULL OR EXISTS (SELECT 1 FROM movements m WHERE m.id=movement_id AND m.deleted_at IS NULL))
		 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var exercises []Exercise
	for rows.Next() {
		var e Exercise
		if err := scanExercise(ctx, rows, &e); err != nil {
			return nil, err
		}
		exercises = append(exercises, e)
	}
	return exercises, rows.Err()
}

// CreateMine inserts a user-created custom exercise (private, is_custom=true).
func (s *ExerciseStore) CreateMine(ctx context.Context, userID, name string, movementID *string, movementName, exerciseType string,
	suggestedSets, suggestedReps *int, resistanceType, weightType, bandTypeID, machineTypeID, equipmentID *string, laterality string,
	suggestedDuration *int, suggestedDistance *float64, distanceUnit *string,
	section string, notes *string) (Exercise, error) {

	return s.writeExercise(ctx, func(tx pgx.Tx) (string, error) {
		var id string
		err := tx.QueryRow(ctx,
			`INSERT INTO exercises (name, movement_id, movement_name, exercise_type,
			                        suggested_sets, suggested_reps, resistance_type, weight_type, band_type_id, machine_type_id, laterality, is_bilateral,
			                        suggested_duration, suggested_distance, distance_unit,
			                        notes, is_custom, catalog_status, created_by, equipment_id)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,($11::text = 'bilateral'),$12,$13,$14,$15,true,'private',$16,$17)
			 RETURNING id`,
			name, movementID, movementName, exerciseType,
			suggestedSets, suggestedReps, resistanceType, weightType, bandTypeID, machineTypeID, laterality,
			suggestedDuration, suggestedDistance, distanceUnit,
			notes, userID, equipmentID,
		).Scan(&id)
		return id, err
	})
}

// writeExercise runs write, which inserts or updates one exercise and returns
// its id, then puts that exercise in its family in the same transaction and
// returns it as stored.
func (s *ExerciseStore) writeExercise(ctx context.Context, write func(tx pgx.Tx) (string, error)) (Exercise, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Exercise{}, err
	}
	defer tx.Rollback(ctx)
	id, err := write(tx)
	if isDuplicateNameErr(err) {
		return Exercise{}, ErrDuplicateName
	}
	if err != nil {
		return Exercise{}, err
	}
	if err := assignExerciseFamily(ctx, tx, id); err != nil {
		return Exercise{}, err
	}
	var e Exercise
	if err := scanExercise(ctx, tx.QueryRow(ctx, `SELECT `+exerciseCols+` FROM exercises WHERE id = $1`, id), &e); err != nil {
		return Exercise{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Exercise{}, err
	}
	return e, nil
}

// resolveExerciseLaterality locks exercise id and resolves the laterality an
// update stores against its current value.
func resolveExerciseLaterality(ctx context.Context, tx pgx.Tx, id string, laterality *string, isBilateral *bool) (string, error) {
	var current string
	if err := tx.QueryRow(ctx, `SELECT laterality FROM exercises WHERE id = $1 FOR UPDATE`, id).Scan(&current); err != nil {
		return "", err
	}
	return ResolveLaterality(laterality, isBilateral, current), nil
}

// UpdateMine updates a user's own custom exercise.
// Returns pgx.ErrNoRows if it is not owned by userID or already approved, or
// if the movement or equipment it names is missing.
func (s *ExerciseStore) UpdateMine(ctx context.Context, id, userID, name string, movementID *string, movementName, exerciseType string,
	suggestedSets, suggestedReps *int, resistanceType, weightType, bandTypeID, machineTypeID, equipmentID *string, laterality *string, isBilateral *bool,
	suggestedDuration *int, suggestedDistance *float64, distanceUnit *string,
	section string, notes *string) (Exercise, error) {

	e, err := s.writeExercise(ctx, func(tx pgx.Tx) (string, error) {
		resolved, err := resolveExerciseLaterality(ctx, tx, id, laterality, isBilateral)
		if err != nil {
			return "", err
		}
		var updatedID string
		err = tx.QueryRow(ctx,
			`UPDATE exercises
			 SET name=$1, movement_id=$2, movement_name=$3, exercise_type=$4,
			     suggested_sets=$5, suggested_reps=$6, resistance_type=$7, weight_type=$8, band_type_id=$9, machine_type_id=$10, laterality=$11, is_bilateral=($11::text = 'bilateral'),
			     suggested_duration=$12, suggested_distance=$13, distance_unit=$14,
			     notes=$15, equipment_id=$18, updated_at=now()
			 WHERE id=$16 AND created_by=$17 AND is_custom=true AND catalog_status != 'approved'
			 RETURNING id`,
			name, movementID, movementName, exerciseType,
			suggestedSets, suggestedReps, resistanceType, weightType, bandTypeID, machineTypeID, resolved,
			suggestedDuration, suggestedDistance, distanceUnit,
			notes, id, userID, equipmentID,
		).Scan(&updatedID)
		return updatedID, err
	})
	if errors.Is(err, ErrExerciseMovementInTrash) {
		return Exercise{}, pgx.ErrNoRows
	}
	return e, missingReference(err)
}

// SubmitMine sets catalog_status to 'pending' for an exercise owned by userID.
// Only valid when current status is 'private' or 'rejected'.
func (s *ExerciseStore) SubmitMine(ctx context.Context, id, userID string) (Exercise, error) {
	var e Exercise
	err := scanExercise(ctx, s.pool.QueryRow(ctx,
		`UPDATE exercises
		 SET catalog_status='pending', updated_at=now()
		 WHERE id=$1 AND created_by=$2 AND is_custom=true
		   AND catalog_status IN ('private','rejected')
		 RETURNING `+exerciseCols,
		id, userID,
	), &e)
	return e, err
}

// CloneToMine copies an exercise toUserID can see (approved catalog or their
// own custom one) into their personal library. The new exercise has
// is_custom=true, catalog_status='private', and name "Copy of <original>".
// pgx.ErrNoRows means the source is not visible.
func (s *ExerciseStore) CloneToMine(ctx context.Context, fromID, toUserID string) (Exercise, error) {
	var src Exercise
	if err := scanExercise(ctx, s.pool.QueryRow(ctx,
		`SELECT `+exerciseCols+` FROM exercises WHERE id = $1 AND deleted_at IS NULL
		 AND (catalog_status = 'approved' OR (is_custom AND created_by = $2::uuid))
		 AND (movement_id IS NULL OR EXISTS (SELECT 1 FROM movements m WHERE m.id=movement_id AND m.deleted_at IS NULL))`, fromID, toUserID,
	), &src); err != nil {
		return Exercise{}, err
	}

	cloneName := "Copy of " + src.Name

	return s.writeExercise(ctx, func(tx pgx.Tx) (string, error) {
		var id string
		err := tx.QueryRow(ctx,
			`INSERT INTO exercises (name, movement_id, movement_name, exercise_type,
			                        suggested_sets, suggested_reps, resistance_type, weight_type, band_type_id, machine_type_id, laterality, is_bilateral,
			                        suggested_duration, suggested_distance, distance_unit,
			                        notes, is_custom, catalog_status, created_by, equipment_id)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,($11::text = 'bilateral'),$12,$13,$14,$15,true,'private',$16,$17)
			 RETURNING id`,
			cloneName, src.MovementID, src.MovementName, src.ExerciseType,
			src.SuggestedSets, src.SuggestedReps, src.ResistanceType, src.WeightType, src.BandTypeID, src.MachineTypeID, src.Laterality,
			src.SuggestedDuration, src.SuggestedDistance, src.DistanceUnit,
			src.Notes, toUserID, src.EquipmentID,
		).Scan(&id)
		return id, err
	})
}

// GetByID returns a single exercise by ID. Used by admin handlers.
func (s *ExerciseStore) GetByID(ctx context.Context, id string) (Exercise, error) {
	var e Exercise
	err := scanExercise(ctx, s.pool.QueryRow(ctx,
		`SELECT `+exerciseCols+` FROM exercises WHERE id = $1 AND deleted_at IS NULL
		 AND (movement_id IS NULL OR EXISTS (SELECT 1 FROM movements m WHERE m.id=movement_id AND m.deleted_at IS NULL))`, id,
	), &e)
	return e, err
}

// ─── Admin writes ─────────────────────────────────────────────────────────────

// AdminList returns exercises with optional catalog_status, created_by, and created_after filters.
// limit and offset control pagination; a limit of 0 uses the default of 50.
func (s *ExerciseStore) AdminList(ctx context.Context, catalogStatus, createdBy string, createdAfter *time.Time, deletedOnly bool, limit, offset int) ([]Exercise, error) {
	conditions := []string{"deleted_at IS NULL", "(movement_id IS NULL OR EXISTS (SELECT 1 FROM movements m WHERE m.id=movement_id AND m.deleted_at IS NULL))"}
	if deletedOnly {
		conditions = []string{"deleted_at IS NOT NULL"}
	}
	args := []any{}
	n := 1

	if catalogStatus != "" {
		conditions = append(conditions, fmt.Sprintf("catalog_status = $%d", n))
		args = append(args, catalogStatus)
		n++
	}
	if createdBy != "" {
		conditions = append(conditions, fmt.Sprintf("created_by = $%d", n))
		args = append(args, createdBy)
		n++
	}
	if createdAfter != nil {
		conditions = append(conditions, fmt.Sprintf("created_at >= $%d", n))
		args = append(args, *createdAfter)
		n++
	}

	if limit <= 0 {
		limit = 50
	}

	query := `SELECT ` + exerciseCols + ` FROM exercises`
	if len(conditions) > 0 {
		query += ` WHERE ` + strings.Join(conditions, " AND ")
	}
	query += fmt.Sprintf(` ORDER BY name LIMIT $%d OFFSET $%d`, n, n+1)
	args = append(args, limit, offset)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var exercises []Exercise
	for rows.Next() {
		var e Exercise
		if err := scanExercise(ctx, rows, &e); err != nil {
			return nil, err
		}
		exercises = append(exercises, e)
	}
	return exercises, rows.Err()
}

// AdminCreate inserts a new exercise with the given catalogStatus.
func (s *ExerciseStore) AdminCreate(ctx context.Context, createdBy, name string, movementID *string, movementName, exerciseType string,
	suggestedSets, suggestedReps *int, resistanceType, weightType, bandTypeID, machineTypeID, equipmentID *string, laterality string,
	suggestedDuration *int, suggestedDistance *float64, distanceUnit *string,
	section string, notes *string, catalogStatus string, difficulty *string) (Exercise, error) {

	return s.writeExercise(ctx, func(tx pgx.Tx) (string, error) {
		var id string
		err := tx.QueryRow(ctx,
			`INSERT INTO exercises (name, movement_id, movement_name, exercise_type,
			                        suggested_sets, suggested_reps, resistance_type, weight_type, band_type_id, machine_type_id, laterality, is_bilateral,
			                        suggested_duration, suggested_distance, distance_unit,
			                        notes, is_custom, catalog_status, created_by, equipment_id)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,($11::text = 'bilateral'),$12,$13,$14,$15,false,$16,$17,$18)
			 RETURNING id`,
			name, movementID, movementName, exerciseType,
			suggestedSets, suggestedReps, resistanceType, weightType, bandTypeID, machineTypeID, laterality,
			suggestedDuration, suggestedDistance, distanceUnit,
			notes, catalogStatus, createdBy, equipmentID,
		).Scan(&id)
		return id, err
	})
}

// AdminUpdate modifies any existing exercise regardless of ownership.
// If catalogStatus is nil, the existing catalog_status is preserved.
func (s *ExerciseStore) AdminUpdate(ctx context.Context, id, name string, movementID *string, movementName, exerciseType string,
	suggestedSets, suggestedReps *int, resistanceType, weightType, bandTypeID, machineTypeID, equipmentID *string, laterality *string, isBilateral *bool,
	suggestedDuration *int, suggestedDistance *float64, distanceUnit *string,
	section string, notes *string, catalogStatus *string, difficulty *string, expectedUpdatedAt *time.Time) (Exercise, error) {

	return s.writeExercise(ctx, func(tx pgx.Tx) (string, error) {
		resolved, err := resolveExerciseLaterality(ctx, tx, id, laterality, isBilateral)
		if err != nil {
			return "", err
		}
		if expectedUpdatedAt != nil {
			var current time.Time
			if err := tx.QueryRow(ctx, `SELECT updated_at FROM exercises WHERE id = $1`, id).Scan(&current); err != nil {
				return "", err
			}
			if !current.Equal(*expectedUpdatedAt) {
				return "", ErrStaleExercise
			}
		}
		var updatedID string
		err = tx.QueryRow(ctx,
			`UPDATE exercises
			 SET name=$1, movement_id=$2, movement_name=$3, exercise_type=$4,
			     suggested_sets=$5, suggested_reps=$6, resistance_type=$7, weight_type=$8, band_type_id=$9, machine_type_id=$10, laterality=$11, is_bilateral=($11::text = 'bilateral'),
			     suggested_duration=$12, suggested_distance=$13, distance_unit=$14,
			     notes=$15, catalog_status=COALESCE($17, catalog_status), equipment_id=$18, updated_at=now()
			 WHERE id=$16
			 RETURNING id`,
			name, movementID, movementName, exerciseType,
			suggestedSets, suggestedReps, resistanceType, weightType, bandTypeID, machineTypeID, resolved,
			suggestedDuration, suggestedDistance, distanceUnit,
			notes, id, catalogStatus, equipmentID,
		).Scan(&updatedID)
		return updatedID, err
	})
}

// AdminSoftDelete moves an exercise to the trash and rejects the pending
// suggestions that target it; restoring it does not bring them back.
func (s *ExerciseStore) AdminSoftDelete(ctx context.Context, id string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var name string
	if err := tx.QueryRow(ctx,
		`UPDATE exercises SET deleted_at=now() WHERE id=$1 AND deleted_at IS NULL RETURNING name`, id,
	).Scan(&name); err != nil {
		return err
	}
	if err := rejectCatalogSuggestionsFor(ctx, tx, id, nil, fmt.Sprintf("Exercise %q was moved to the trash", name)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *ExerciseStore) AdminRestore(ctx context.Context, id string) error {
	var blocker string
	err := s.pool.QueryRow(ctx, `
		SELECT m.name
		FROM exercises e
		JOIN movements m ON m.id=e.movement_id
		WHERE e.id=$1 AND e.deleted_at IS NOT NULL AND m.deleted_at IS NOT NULL`, id).Scan(&blocker)
	if err == nil {
		return &DeletedMovementError{Name: blocker}
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE exercises SET deleted_at=NULL WHERE id=$1 AND deleted_at IS NOT NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// AdminDelete archives and permanently deletes an already-soft-deleted exercise.
func (s *ExerciseStore) AdminDelete(ctx context.Context, id, deletedBy string, expected ExerciseDeletePreview) error {
	err := s.adminDeleteOnce(ctx, id, deletedBy, expected)
	if !isSerializationFailure(err) {
		return err
	}
	preview, previewErr := s.DeletePreview(ctx, id)
	if previewErr != nil {
		return err
	}
	return &StaleDeletePreviewError{Preview: preview}
}

func (s *ExerciseStore) adminDeleteOnce(ctx context.Context, id, deletedBy string, expected ExerciseDeletePreview) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var operationID string
	if err := tx.QueryRow(ctx, `SELECT gen_random_uuid()`).Scan(&operationID); err != nil {
		return err
	}

	var lockedID string
	if err := tx.QueryRow(ctx, `
		SELECT id FROM exercises
		WHERE id=$1 AND deleted_at IS NOT NULL
		FOR UPDATE`, id).Scan(&lockedID); err != nil {
		return err
	}

	actual, err := exerciseDeletePreview(ctx, tx, id)
	if err != nil {
		return err
	}
	if actual != expected {
		return &StaleDeletePreviewError{Preview: actual}
	}
	if err := archiveAndDeleteExercise(ctx, tx, id, deletedBy, operationID, actual, false); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func archiveAndDeleteExercise(ctx context.Context, tx pgx.Tx, id, deletedBy, operationID string, actual ExerciseDeletePreview, sanitizeMovement bool) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO deleted_exercises (
			exercise_id, name, movement_id, movement_name, exercise_type,
			suggested_sets, suggested_reps, resistance_type, weight_type,
			band_type_id, machine_type_id, equipment_id, is_bilateral,
			suggested_duration, suggested_distance, distance_unit, notes,
			is_custom, catalog_status, catalog_note, created_by, created_at,
			updated_at, soft_deleted_at, deleted_by, deletion_operation_id
		)
		SELECT id, name, movement_id, CASE WHEN $4::boolean THEN '[deleted movement]' ELSE movement_name END, exercise_type,
		       suggested_sets, suggested_reps, resistance_type, weight_type,
		       band_type_id, machine_type_id, equipment_id, is_bilateral,
		       suggested_duration, suggested_distance, distance_unit, notes,
		       is_custom, catalog_status, catalog_note, created_by, created_at,
		       updated_at, deleted_at, $2, $3
		FROM exercises WHERE id=$1`, id, deletedBy, operationID, sanitizeMovement)
	if err != nil {
		return err
	}

	deleteQuery := `DELETE FROM exercises WHERE id=$1 AND deleted_at IS NOT NULL RETURNING name`
	if sanitizeMovement {
		deleteQuery = `DELETE FROM exercises WHERE id=$1 RETURNING name`
	}
	var name string
	if err := tx.QueryRow(ctx, deleteQuery, id).Scan(&name); err != nil {
		return err
	}
	if err := rejectCatalogSuggestionsFor(ctx, tx, id, &deletedBy, fmt.Sprintf("Exercise %q was deleted", name)); err != nil {
		return err
	}

	// Nothing is left to act on, so the exercise's open flags are done.
	if _, err := tx.Exec(ctx, `
		UPDATE catalog_flags SET status='resolved', updated_at=NOW()
		WHERE item_type='exercise' AND item_id=$1 AND status='open'`, id); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO catalog_deletions (
			entity_type, entity_id, deleted_by, dependent_row_counts, deletion_operation_id
		) VALUES (
			'exercise', $1, $2,
			jsonb_build_object('workout_exercise_name_matches', $3::int), $4
		)`, id, deletedBy, actual.WorkoutExerciseNameMatches, operationID); err != nil {
		return err
	}

	return nil
}

// AdminApprove promotes an exercise to the approved catalog.
// The exercise moves to the catalog family of its name and movement.
func (s *ExerciseStore) AdminApprove(ctx context.Context, id string) (Exercise, error) {
	return s.writeExercise(ctx, func(tx pgx.Tx) (string, error) {
		var updatedID string
		err := tx.QueryRow(ctx,
			`UPDATE exercises
			 SET catalog_status='approved', is_custom=false, catalog_note=NULL, updated_at=now()
			 WHERE id=$1
			 RETURNING id`,
			id,
		).Scan(&updatedID)
		return updatedID, err
	})
}

// AdminReject rejects a pending exercise with a note.
func (s *ExerciseStore) AdminReject(ctx context.Context, id, note string) (Exercise, error) {
	var e Exercise
	err := scanExercise(ctx, s.pool.QueryRow(ctx,
		`UPDATE exercises
		 SET catalog_status='rejected', catalog_note=$2, updated_at=now()
		 WHERE id=$1
		 RETURNING `+exerciseCols,
		id, note,
	), &e)
	return e, err
}

// AdminPatch performs a partial update on an exercise. Only non-nil fields are changed.
func (s *ExerciseStore) AdminPatch(ctx context.Context, id string, laterality *string, isBilateral *bool, movementID, movementName, exerciseType, section, catalogStatus *string) (Exercise, error) {
	setClauses := []string{}
	args := []any{id}
	n := 1

	patchLaterality := laterality != nil || isBilateral != nil
	if patchLaterality {
		n++
		setClauses = append(setClauses, fmt.Sprintf("laterality = $%d, is_bilateral = ($%d::text = 'bilateral')", n, n))
		args = append(args, "")
	}
	if movementID != nil {
		n++
		setClauses = append(setClauses, fmt.Sprintf("movement_id = $%d", n))
		args = append(args, *movementID)
	}
	if movementName != nil {
		n++
		setClauses = append(setClauses, fmt.Sprintf("movement_name = $%d", n))
		args = append(args, *movementName)
	}
	if exerciseType != nil {
		n++
		setClauses = append(setClauses, fmt.Sprintf("exercise_type = $%d", n))
		args = append(args, *exerciseType)
	}
	if catalogStatus != nil {
		n++
		setClauses = append(setClauses, fmt.Sprintf("catalog_status = $%d", n))
		args = append(args, *catalogStatus)
	}

	if len(setClauses) == 0 {
		return s.GetByID(ctx, id)
	}

	setClauses = append(setClauses, "updated_at = now()")
	q := `UPDATE exercises SET ` + strings.Join(setClauses, ", ") + ` WHERE id = $1 RETURNING id`

	return s.writeExercise(ctx, func(tx pgx.Tx) (string, error) {
		if patchLaterality {
			resolved, err := resolveExerciseLaterality(ctx, tx, id, laterality, isBilateral)
			if err != nil {
				return "", err
			}
			args[1] = resolved
		}
		var updatedID string
		err := tx.QueryRow(ctx, q, args...).Scan(&updatedID)
		return updatedID, err
	})
}

// ─── User custom exercise methods ─────────────────────────────────────────────

// DeleteMine removes a user's own custom exercise.
// Approved exercises cannot be deleted this way.
func (s *ExerciseStore) DeleteMine(ctx context.Context, id, userID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var name string
	if err := tx.QueryRow(ctx,
		`DELETE FROM exercises
		 WHERE id=$1 AND created_by=$2 AND is_custom=true AND catalog_status != 'approved'
		 RETURNING name`,
		id, userID,
	).Scan(&name); err != nil {
		return err
	}
	if err := rejectCatalogSuggestionsFor(ctx, tx, id, nil, fmt.Sprintf("Exercise %q was deleted", name)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ExerciseVariantInput is the equipment of a new equipment version.
type ExerciseVariantInput struct {
	ResistanceType *string
	WeightType     *string
	BandTypeID     *string
	MachineTypeID  *string
	EquipmentID    *string
	Laterality     *string
	IsBilateral    *bool
}

// ExerciseVariantExistsError reports that the source's family already has a
// version with that equipment, visible to the caller.
type ExerciseVariantExistsError struct {
	ExerciseID string `json:"exercise_id"`
}

func (e *ExerciseVariantExistsError) Error() string {
	return "this exercise already has a version with that equipment"
}

// CreateVariant adds an equipment version of sourceID, an exercise userID can
// see, to its family: the source's name, movement, exercise type and suggested
// sets and reps with in's equipment. It is approved catalog when userID is an
// admin, else private to them. pgx.ErrNoRows means the source is not visible.
func (s *ExerciseStore) CreateVariant(ctx context.Context, sourceID, userID string, in ExerciseVariantInput) (Exercise, error) {
	var src Exercise
	if err := scanExercise(ctx, s.pool.QueryRow(ctx,
		`SELECT `+exerciseCols+` FROM exercises
		 WHERE id = $1 AND deleted_at IS NULL
		   AND (catalog_status = 'approved' OR (is_custom AND created_by = $2::uuid))
		   AND (movement_id IS NULL OR EXISTS (SELECT 1 FROM movements m WHERE m.id=movement_id AND m.deleted_at IS NULL))`,
		sourceID, userID,
	), &src); err != nil {
		return Exercise{}, err
	}
	var isAdmin bool
	if err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM user_profiles WHERE id = $1 AND role = 'admin')`, userID,
	).Scan(&isAdmin); err != nil {
		return Exercise{}, err
	}

	// An existing version with this equipment: one in the family the caller
	// can see, or one in the space the new row would go to.
	var existingID string
	err := s.pool.QueryRow(ctx, `
		SELECT id FROM exercises
		WHERE deleted_at IS NULL
		  AND COALESCE(resistance_type, '') = COALESCE($3, '') AND COALESCE(weight_type, '') = COALESCE($4, '')
		  AND ((family_id = $1 AND (catalog_status = 'approved' OR (is_custom AND created_by = $2::uuid)))
		       OR (LOWER(name) = LOWER($5) AND CASE WHEN $6 THEN NOT is_custom ELSE is_custom AND created_by = $2::uuid END))
		ORDER BY family_id IS NOT DISTINCT FROM $1 DESC, is_custom, created_at
		LIMIT 1`,
		src.FamilyID, userID, in.ResistanceType, in.WeightType, src.Name, isAdmin,
	).Scan(&existingID)
	if err == nil {
		return Exercise{}, &ExerciseVariantExistsError{ExerciseID: existingID}
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Exercise{}, err
	}

	laterality := ResolveLaterality(in.Laterality, in.IsBilateral, src.Laterality)
	status := "private"
	if isAdmin {
		status = "approved"
	}
	return s.writeExercise(ctx, func(tx pgx.Tx) (string, error) {
		var id string
		err := tx.QueryRow(ctx,
			`INSERT INTO exercises (name, movement_id, movement_name, exercise_type, suggested_sets, suggested_reps,
			                        resistance_type, weight_type, band_type_id, machine_type_id, equipment_id, laterality, is_bilateral,
			                        is_custom, catalog_status, created_by)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,($12::text = 'bilateral'),$13,$14,$15)
			 RETURNING id`,
			src.Name, src.MovementID, src.MovementName, src.ExerciseType, src.SuggestedSets, src.SuggestedReps,
			in.ResistanceType, in.WeightType, in.BandTypeID, in.MachineTypeID, in.EquipmentID, laterality,
			!isAdmin, status, userID,
		).Scan(&id)
		return id, err
	})
}
