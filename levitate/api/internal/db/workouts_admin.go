package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ─── Admin reads/writes ───────────────────────────────────────────────────────

// AdminGet returns a single workout by ID with all exercises, sets, and supersets.
// No ownership or workout_type check — admin may view any workout.
func (s *WorkoutStore) AdminGet(ctx context.Context, id string) (WorkoutDetail, error) {
	var d WorkoutDetail
	err := scanWorkout(s.pool.QueryRow(ctx,
		`SELECT `+workoutCols+` FROM workouts w WHERE id = $1 AND w.deleted_at IS NULL
		 AND NOT EXISTS (SELECT 1 FROM workout_exercises we JOIN movements m ON m.id=we.movement_id WHERE we.workout_id=w.id AND m.deleted_at IS NOT NULL)`,
		id,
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
	if err := s.populateSlotOptions(ctx, d.Exercises, ""); err != nil {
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

func (s *WorkoutStore) AdminSoftDelete(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE workouts SET deleted_at=now() WHERE id=$1 AND deleted_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (s *WorkoutStore) AdminRestore(ctx context.Context, id string) error {
	var blocker string
	err := s.pool.QueryRow(ctx, `
		SELECT m.name
		FROM workout_exercises we
		JOIN movements m ON m.id=we.movement_id
		JOIN workouts w ON w.id=we.workout_id
		WHERE w.id=$1 AND w.deleted_at IS NOT NULL AND m.deleted_at IS NOT NULL
		ORDER BY we.sort_order LIMIT 1`, id).Scan(&blocker)
	if err == nil {
		return &DeletedMovementError{Name: blocker}
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE workouts SET deleted_at=NULL WHERE id=$1 AND deleted_at IS NOT NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (s *WorkoutStore) AdminDelete(ctx context.Context, id, deletedBy string, expected WorkoutDeletePreview) error {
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

func (s *WorkoutStore) adminDeleteOnce(ctx context.Context, id, deletedBy string, expected WorkoutDeletePreview) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var operationID, lockedID string
	if err := tx.QueryRow(ctx, `SELECT gen_random_uuid()`).Scan(&operationID); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `SELECT id FROM workouts WHERE id=$1 AND deleted_at IS NOT NULL FOR UPDATE`, id).Scan(&lockedID); err != nil {
		return err
	}
	actual, err := workoutDeletePreview(ctx, tx, id)
	if err != nil {
		return err
	}
	if actual != expected {
		return &StaleDeletePreviewError{Preview: actual}
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO deleted_workouts (
			workout_id,name,workout_type,default_session_mode,default_rest_duration,setup_duration,
			notes,sport_id,sport_name,created_by,root_id,version,edit_permission,catalog_status,
			catalog_note,created_at,updated_at,soft_deleted_at,deleted_by,deletion_operation_id)
		SELECT id,name,workout_type,default_session_mode,default_rest_duration,setup_duration,
		       notes,sport_id,sport_name,created_by,root_id,version,edit_permission,catalog_status,
		       catalog_note,created_at,updated_at,deleted_at,$2,$3
		FROM workouts WHERE id=$1`, id, deletedBy, operationID)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM workouts WHERE id=$1 AND deleted_at IS NOT NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	counts, err := json.Marshal(actual)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO catalog_deletions (entity_type,entity_id,deleted_by,dependent_row_counts,deletion_operation_id) VALUES ('workout',$1,$2,$3,$4)`, id, deletedBy, string(counts), operationID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// AdminList returns workouts with optional filters and pagination.
// createdBy filters by created_by; createdAfter filters by created_at >= createdAfter.
// limit and offset control pagination; limit defaults to 50 if <= 0.
func (s *WorkoutStore) AdminList(ctx context.Context, catalogStatus, createdBy string, createdAfter *time.Time, deletedOnly bool, limit, offset int) ([]Workout, error) {
	n := 0
	args := []any{}
	var innerConditions []string

	// createdBy and createdAfter filter the inner subquery (any version of the workout).
	if createdBy != "" {
		n++
		innerConditions = append(innerConditions, fmt.Sprintf("created_by = $%d", n))
		args = append(args, createdBy)
	}
	if createdAfter != nil {
		n++
		innerConditions = append(innerConditions, fmt.Sprintf("created_at >= $%d", n))
		args = append(args, *createdAfter)
	}

	innerWhere := ""
	if len(innerConditions) > 0 {
		innerWhere = " WHERE " + strings.Join(innerConditions, " AND ")
	}

	// catalog_status filters the outer query so ROW_NUMBER runs across all versions
	// first and we always return the latest version of each workout.
	outerWhere := "rn = 1 AND active AND movements_active"
	if deletedOnly {
		outerWhere = "rn = 1 AND NOT active"
	}
	if catalogStatus != "" {
		n++
		outerWhere += fmt.Sprintf(" AND catalog_status = $%d", n)
		args = append(args, catalogStatus)
	}

	if limit <= 0 {
		limit = 50
	}
	n++
	args = append(args, limit)
	limitClause := fmt.Sprintf("LIMIT $%d", n)
	n++
	args = append(args, offset)
	offsetClause := fmt.Sprintf("OFFSET $%d", n)

	q := `
	SELECT id, name, workout_type, default_session_mode, default_rest_duration, setup_duration,
	       notes, sport_id, sport_name, created_by, root_id, version, created_at, updated_at,
	       edit_permission, catalog_status, catalog_note, origin, adaptive_enabled, source_root_id, version_author, version_reason, archived_at, exercise_count
	FROM (
	    SELECT id, name, workout_type, default_session_mode, default_rest_duration, setup_duration,
	           notes, sport_id, sport_name, created_by, root_id, version, created_at, updated_at,
	           edit_permission, catalog_status, catalog_note, origin, adaptive_enabled, source_root_id, version_author, version_reason, archived_at,
	           (SELECT COUNT(*) FROM workout_exercises WHERE workout_id = w.id) AS exercise_count,
	           w.deleted_at IS NULL AS active,
	           NOT EXISTS (SELECT 1 FROM workout_exercises we JOIN movements m ON m.id=we.movement_id WHERE we.workout_id=w.id AND m.deleted_at IS NOT NULL) AS movements_active,
	           ` + latestVersionExpr + `
	    FROM workouts w` + innerWhere + `
	) ranked
	WHERE ` + outerWhere + `
	ORDER BY created_at DESC
	` + limitClause + ` ` + offsetClause

	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var workouts []Workout
	for rows.Next() {
		var w Workout
		if err := scanWorkoutWithCount(rows, &w); err != nil {
			return nil, err
		}
		workouts = append(workouts, w)
	}
	return workouts, rows.Err()
}

type AdminWorkoutPatch struct {
	Name, WorkoutType, DefaultSessionMode, EditPermission, CatalogStatus *string
	DefaultRestDuration, SetupDuration                                   *int
	Notes, SportID, CatalogNote                                          *string
	NotesSet, SportIDSet, CatalogNoteSet                                 bool
}

// AdminPatch performs a partial update on a workout. Only supplied fields are changed.
func (s *WorkoutStore) AdminPatch(ctx context.Context, id string, patch AdminWorkoutPatch) (Workout, error) {
	setClauses := []string{}
	args := []any{id}
	n := 1

	add := func(column string, value any) {
		n++
		setClauses = append(setClauses, fmt.Sprintf("%s = $%d", column, n))
		args = append(args, value)
	}
	if patch.Name != nil {
		add("name", *patch.Name)
	}
	if patch.WorkoutType != nil {
		add("workout_type", *patch.WorkoutType)
	}
	if patch.DefaultSessionMode != nil {
		add("default_session_mode", *patch.DefaultSessionMode)
	}
	if patch.DefaultRestDuration != nil {
		add("default_rest_duration", *patch.DefaultRestDuration)
	}
	if patch.SetupDuration != nil {
		add("setup_duration", *patch.SetupDuration)
	}
	if patch.NotesSet || patch.Notes != nil {
		add("notes", patch.Notes)
	}
	if patch.SportIDSet || patch.SportID != nil {
		n++
		setClauses = append(setClauses, fmt.Sprintf("sport_id = $%d, sport_name = (SELECT label FROM sports WHERE id = $%d)", n, n))
		args = append(args, patch.SportID)
	}
	if patch.EditPermission != nil {
		add("edit_permission", *patch.EditPermission)
	}
	if patch.CatalogStatus != nil {
		add("catalog_status", *patch.CatalogStatus)
	}
	if patch.CatalogNoteSet || patch.CatalogNote != nil {
		add("catalog_note", patch.CatalogNote)
	}

	const exerciseCountExpr = `, (SELECT COUNT(*) FROM workout_exercises WHERE workout_id = workouts.id) AS exercise_count`

	if patch.WorkoutType != nil && *patch.WorkoutType == "professional" {
		var origin string
		if err := s.pool.QueryRow(ctx, `SELECT origin FROM workouts WHERE id = $1`, id).Scan(&origin); err != nil {
			return Workout{}, err
		}
		if err := PassOnRefused(origin); err != nil {
			return Workout{}, err
		}
	}

	if len(setClauses) == 0 {
		var w Workout
		err := scanWorkoutWithCount(s.pool.QueryRow(ctx, `SELECT `+workoutCols+exerciseCountExpr+` FROM workouts WHERE id = $1`, id), &w)
		return w, err
	}

	setClauses = append(setClauses, "updated_at = now()")
	q := `UPDATE workouts SET ` + strings.Join(setClauses, ", ") + ` WHERE id = $1 RETURNING ` + workoutCols + exerciseCountExpr

	var w Workout
	err := scanWorkoutWithCount(s.pool.QueryRow(ctx, q, args...), &w)
	return w, err
}

// AdminApprove sets a workout's catalog_status to 'approved' and clears catalog_note.
// Approval is where a professional workout enters the catalog, so it returns
// ErrDuplicateName when another approved workout already holds the name.
func (s *WorkoutStore) AdminApprove(ctx context.Context, id string) (Workout, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Workout{}, err
	}
	defer tx.Rollback(ctx)

	var name, rootID, workoutType string
	if err := tx.QueryRow(ctx,
		`SELECT name, root_id, workout_type FROM workouts WHERE id=$1 FOR UPDATE`, id,
	).Scan(&name, &rootID, &workoutType); err != nil {
		return Workout{}, err
	}
	if workoutType == "professional" {
		dup, err := catalogWorkoutNameTaken(ctx, tx, name, rootID)
		if err != nil {
			return Workout{}, err
		}
		if dup {
			return Workout{}, ErrDuplicateName
		}
	}

	var w Workout
	if err := scanWorkout(tx.QueryRow(ctx,
		`UPDATE workouts
		 SET catalog_status='approved', catalog_note=NULL, updated_at=now()
		 WHERE id=$1
		 RETURNING `+workoutCols,
		id,
	), &w); err != nil {
		return Workout{}, err
	}
	return w, tx.Commit(ctx)
}

// AdminReject sets a workout's catalog_status to 'rejected' with a note.
func (s *WorkoutStore) AdminReject(ctx context.Context, id, note string) (Workout, error) {
	var w Workout
	err := scanWorkout(s.pool.QueryRow(ctx,
		`UPDATE workouts
		 SET catalog_status='rejected', catalog_note=$2, updated_at=now()
		 WHERE id=$1
		 RETURNING `+workoutCols,
		id, note,
	), &w)
	return w, err
}

// AdminUpdate performs an in-place update of notes on a catalog workout.
// Nil values are ignored (COALESCE keeps the existing value).
func (s *WorkoutStore) AdminUpdate(ctx context.Context, id string, notes *string) (Workout, error) {
	return s.AdminPatch(ctx, id, AdminWorkoutPatch{
		Notes: notes, NotesSet: notes != nil,
	})
}
