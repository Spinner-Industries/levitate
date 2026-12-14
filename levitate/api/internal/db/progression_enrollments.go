package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ProgressionEnrollment struct {
	ID                string    `json:"id"`
	UserID            string    `json:"user_id"`
	ProgressionID     string    `json:"progression_id"`
	AssignedByUserID  *string   `json:"assigned_by_user_id"`
	StartDate         time.Time `json:"start_date"`
	Status            string    `json:"status"`
	LastScheduledWeek int       `json:"last_scheduled_week"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type ProgressionEnrollmentStore struct {
	pool *pgxpool.Pool
}

func NewProgressionEnrollmentStore(pool *pgxpool.Pool) *ProgressionEnrollmentStore {
	return &ProgressionEnrollmentStore{pool: pool}
}

const enrollmentCols = `id, user_id, progression_id, assigned_by_user_id,
	start_date, status, last_scheduled_week, created_at, updated_at`

func scanEnrollment(row interface{ Scan(...any) error }, e *ProgressionEnrollment) error {
	return row.Scan(
		&e.ID, &e.UserID, &e.ProgressionID, &e.AssignedByUserID,
		&e.StartDate, &e.Status, &e.LastScheduledWeek, &e.CreatedAt, &e.UpdatedAt,
	)
}

func (s *ProgressionEnrollmentStore) List(ctx context.Context, userID string) ([]ProgressionEnrollment, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+enrollmentCols+`
		 FROM progression_enrollments
		 WHERE user_id = $1
		 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ProgressionEnrollment
	for rows.Next() {
		var e ProgressionEnrollment
		if err := scanEnrollment(rows, &e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	if out == nil {
		out = []ProgressionEnrollment{}
	}
	return out, rows.Err()
}

func (s *ProgressionEnrollmentStore) Get(ctx context.Context, id, userID string) (ProgressionEnrollment, error) {
	var e ProgressionEnrollment
	err := scanEnrollment(s.pool.QueryRow(ctx,
		`SELECT `+enrollmentCols+`
		 FROM progression_enrollments
		 WHERE id = $1 AND user_id = $2`,
		id, userID,
	), &e)
	return e, err
}

// Create enrolls the user in a progression. If the user already has an active
// enrollment in it, that one is returned instead and created is false, so a
// second Start does not list the program twice. Only the user's own or a
// marketplace progression can be enrolled in; any other id yields
// pgx.ErrNoRows. A per-user advisory lock serializes concurrent starts, which
// NOT EXISTS alone does not under READ COMMITTED.
func (s *ProgressionEnrollmentStore) Create(ctx context.Context, userID, progressionID, startDate string) (e ProgressionEnrollment, created bool, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return e, false, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('progression_enrollment:' || $1::text))`, userID); err != nil {
		return e, false, err
	}
	err = scanEnrollment(tx.QueryRow(ctx,
		`SELECT `+enrollmentCols+`
		 FROM progression_enrollments
		 WHERE user_id = $1 AND progression_id = $2 AND status = 'active'
		 ORDER BY created_at
		 LIMIT 1`,
		userID, progressionID,
	), &e)
	if err == nil {
		return e, false, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return e, false, err
	}
	err = scanEnrollment(tx.QueryRow(ctx,
		`INSERT INTO progression_enrollments (user_id, progression_id, start_date)
		 SELECT $1, p.id, $3::date FROM progressions p
		 WHERE p.id=$2 AND (p.created_by=$1::uuid OR p.is_marketplace) AND NOT EXISTS (SELECT 1 FROM content_access_restrictions car
		   WHERE car.content_type='progression' AND car.root_id=p.root_id AND car.owner_user_id <> $1::uuid)
		 RETURNING `+enrollmentCols,
		userID, progressionID, startDate,
	), &e)
	if err != nil {
		return e, false, err
	}
	return e, true, tx.Commit(ctx)
}

func (s *ProgressionEnrollmentStore) Update(ctx context.Context, id, userID, status string, lastScheduledWeek int) (ProgressionEnrollment, error) {
	var e ProgressionEnrollment
	err := scanEnrollment(s.pool.QueryRow(ctx,
		`UPDATE progression_enrollments
		 SET status = $1, last_scheduled_week = $2, updated_at = now()
		 WHERE id = $3 AND user_id = $4
		 RETURNING `+enrollmentCols,
		status, lastScheduledWeek, id, userID,
	), &e)
	return e, err
}

func (s *ProgressionEnrollmentStore) Delete(ctx context.Context, id, userID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM progression_enrollments WHERE id = $1 AND user_id = $2`,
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
