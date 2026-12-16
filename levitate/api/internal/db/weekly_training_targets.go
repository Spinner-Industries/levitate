package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// WeeklyTrainingTarget is a standing weekly dose: sessions or sets per week
// of a movement, an exercise family, a body area or a muscle group, with a
// minimum, a maximum or both. Exactly the reference for its Kind is set.
type WeeklyTrainingTarget struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	Kind        string    `json:"kind"` // movement, family, body_area or muscle_group
	MovementID  *string   `json:"movement_id"`
	FamilyID    *string   `json:"family_id"`
	BodyArea    *string   `json:"body_area"`
	MuscleGroup *string   `json:"muscle_group"`
	Unit        string    `json:"unit"` // sessions or sets
	MinPerWeek  *int      `json:"min_per_week"`
	MaxPerWeek  *int      `json:"max_per_week"`
	Notes       *string   `json:"notes"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	// SubjectName names the subject: the movement's or family's name, or the
	// body area or muscle group itself, so a client can list a target whose
	// subject is not in the week.
	SubjectName string `json:"subject_name"`
}

// WeeklyTrainingTargetInput is what a client sets on a target.
type WeeklyTrainingTargetInput struct {
	Kind        string  `json:"kind"`
	MovementID  *string `json:"movement_id"`
	FamilyID    *string `json:"family_id"`
	BodyArea    *string `json:"body_area"`
	MuscleGroup *string `json:"muscle_group"`
	Unit        string  `json:"unit"`
	MinPerWeek  *int    `json:"min_per_week"`
	MaxPerWeek  *int    `json:"max_per_week"`
	Notes       *string `json:"notes"`
}

var (
	// ErrTargetDuplicate is a second target for the same subject and unit.
	ErrTargetDuplicate = errors.New("there is already a target for that subject and unit")
	// ErrTargetSubjectNotFound is a movement or family that does not exist,
	// is deleted, or is someone else's custom or unapproved one.
	ErrTargetSubjectNotFound = errors.New("the target's movement or family does not exist")
)

type WeeklyTrainingTargetStore struct {
	pool *pgxpool.Pool
}

func NewWeeklyTrainingTargetStore(pool *pgxpool.Pool) *WeeklyTrainingTargetStore {
	return &WeeklyTrainingTargetStore{pool: pool}
}

// A movement or family a user can see: not deleted, and approved or their
// own custom one (the catalog's rule, as visibleFamily). %s is the user.
const (
	targetMovementVisible = `m.deleted_at IS NULL AND (m.catalog_status = 'approved' OR (m.is_custom AND m.created_by = %s))`
	targetFamilyVisible   = `f.deleted_at IS NULL AND ((NOT f.is_custom AND f.catalog_status = 'approved') OR (f.is_custom AND f.created_by = %s))`
)

// The subject's name is read only while its owner can still see it.
var weeklyTrainingTargetCols = `id, user_id, kind, movement_id, family_id, body_area, muscle_group, unit,
	min_per_week, max_per_week, notes, created_at, updated_at,
	COALESCE((SELECT m.name FROM movements m WHERE m.id = weekly_training_targets.movement_id
	            AND ` + fmt.Sprintf(targetMovementVisible, "weekly_training_targets.user_id") + `),
	         (SELECT f.name FROM exercise_families f WHERE f.id = weekly_training_targets.family_id
	            AND ` + fmt.Sprintf(targetFamilyVisible, "weekly_training_targets.user_id") + `),
	         weekly_training_targets.body_area, weekly_training_targets.muscle_group, '')`

// requireVisibleSubject is ErrTargetSubjectNotFound when in names a movement
// or family userID cannot see; a body area or muscle group passes.
func requireVisibleSubject(ctx context.Context, q queryRower, userID string, in WeeklyTrainingTargetInput) error {
	var query string
	var id *string
	switch {
	case in.MovementID != nil:
		query, id = `SELECT EXISTS (SELECT 1 FROM movements m WHERE m.id = $2::uuid AND `+fmt.Sprintf(targetMovementVisible, "$1")+`)`, in.MovementID
	case in.FamilyID != nil:
		query, id = `SELECT EXISTS (SELECT 1 FROM exercise_families f WHERE f.id = $2::uuid AND `+fmt.Sprintf(targetFamilyVisible, "$1")+`)`, in.FamilyID
	default:
		return nil
	}
	var visible bool
	if err := q.QueryRow(ctx, query, userID, *id).Scan(&visible); err != nil {
		return err
	}
	if !visible {
		return ErrTargetSubjectNotFound
	}
	return nil
}

func scanWeeklyTrainingTarget(row interface{ Scan(...any) error }, t *WeeklyTrainingTarget) error {
	return row.Scan(&t.ID, &t.UserID, &t.Kind, &t.MovementID, &t.FamilyID, &t.BodyArea, &t.MuscleGroup, &t.Unit,
		&t.MinPerWeek, &t.MaxPerWeek, &t.Notes, &t.CreatedAt, &t.UpdatedAt, &t.SubjectName)
}

// targetWriteError names the constraint a write broke: a duplicate subject
// and unit, or a movement or family that does not exist.
func targetWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return ErrTargetDuplicate
		case "23503":
			return ErrTargetSubjectNotFound
		}
	}
	return err
}

// listWeeklyTrainingTargets is userID's targets, oldest first.
func listWeeklyTrainingTargets(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, userID string) ([]WeeklyTrainingTarget, error) {
	rows, err := q.Query(ctx,
		`SELECT `+weeklyTrainingTargetCols+` FROM weekly_training_targets WHERE user_id = $1 ORDER BY created_at, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WeeklyTrainingTarget{}
	for rows.Next() {
		var t WeeklyTrainingTarget
		if err := scanWeeklyTrainingTarget(rows, &t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *WeeklyTrainingTargetStore) List(ctx context.Context, userID string) ([]WeeklyTrainingTarget, error) {
	return listWeeklyTrainingTargets(ctx, s.pool, userID)
}

// Create adds a target for userID; the caller has validated in.
func (s *WeeklyTrainingTargetStore) Create(ctx context.Context, userID string, in WeeklyTrainingTargetInput) (WeeklyTrainingTarget, error) {
	var t WeeklyTrainingTarget
	if err := requireVisibleSubject(ctx, s.pool, userID, in); err != nil {
		return t, err
	}
	err := scanWeeklyTrainingTarget(s.pool.QueryRow(ctx,
		`INSERT INTO weekly_training_targets
		   (user_id, kind, movement_id, family_id, body_area, muscle_group, unit, min_per_week, max_per_week, notes)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		 RETURNING `+weeklyTrainingTargetCols,
		userID, in.Kind, in.MovementID, in.FamilyID, in.BodyArea, in.MuscleGroup, in.Unit, in.MinPerWeek, in.MaxPerWeek, in.Notes,
	), &t)
	return t, targetWriteError(err)
}

// Update replaces target id of userID with in; pgx.ErrNoRows when it is not theirs.
func (s *WeeklyTrainingTargetStore) Update(ctx context.Context, id, userID string, in WeeklyTrainingTargetInput) (WeeklyTrainingTarget, error) {
	var t WeeklyTrainingTarget
	if err := requireVisibleSubject(ctx, s.pool, userID, in); err != nil {
		return t, err
	}
	err := scanWeeklyTrainingTarget(s.pool.QueryRow(ctx,
		`UPDATE weekly_training_targets
		 SET kind=$3, movement_id=$4, family_id=$5, body_area=$6, muscle_group=$7, unit=$8,
		     min_per_week=$9, max_per_week=$10, notes=$11, updated_at=now()
		 WHERE id=$1 AND user_id=$2
		 RETURNING `+weeklyTrainingTargetCols,
		id, userID, in.Kind, in.MovementID, in.FamilyID, in.BodyArea, in.MuscleGroup, in.Unit, in.MinPerWeek, in.MaxPerWeek, in.Notes,
	), &t)
	return t, targetWriteError(err)
}

// Delete removes target id of userID; pgx.ErrNoRows when it is not theirs.
func (s *WeeklyTrainingTargetStore) Delete(ctx context.Context, id, userID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM weekly_training_targets WHERE id=$1 AND user_id=$2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
