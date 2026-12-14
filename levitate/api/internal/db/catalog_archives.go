package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ArchivePurgeInvariantError struct {
	OffendingCounts map[string]int `json:"offending_counts"`
}

func (e *ArchivePurgeInvariantError) Error() string {
	return "archive purge invariant failed"
}

type CatalogArchiveStore struct {
	pool *pgxpool.Pool
}

func NewCatalogArchiveStore(pool *pgxpool.Pool) *CatalogArchiveStore {
	return &CatalogArchiveStore{pool: pool}
}

// ArchiveRow is one archived catalog row, shaped the same for all three
// entities so the admin archive view can render them from one component. It
// deliberately carries only what identifies the row — enough to recognise the
// content a purge is about to destroy, not the whole snapshot.
type ArchiveRow struct {
	ID                  string    `json:"id"`
	EntityID            string    `json:"entity_id"`
	Name                string    `json:"name"`
	Detail              string    `json:"detail"`
	CatalogStatus       string    `json:"catalog_status"`
	DeletedAt           time.Time `json:"deleted_at"`
	DeletedBy           string    `json:"deleted_by"`
	DeletionOperationID string    `json:"deletion_operation_id"`
}

// List returns archived rows for one entity, newest deletion first. entity is
// the singular form already validated by the caller, so the table name is
// never interpolated from user input.
func (s *CatalogArchiveStore) List(ctx context.Context, entity, search string, limit, offset int) ([]ArchiveRow, error) {
	var query string
	switch entity {
	case "exercise":
		query = `SELECT id,exercise_id,name,exercise_type,catalog_status,deleted_at,deleted_by,deletion_operation_id
			FROM deleted_exercises`
	case "movement":
		query = `SELECT id,movement_id,name,category,catalog_status,deleted_at,deleted_by,deletion_operation_id
			FROM deleted_movements`
	case "workout":
		query = `SELECT id,workout_id,name,workout_type,catalog_status,deleted_at,deleted_by,deletion_operation_id
			FROM deleted_workouts`
	default:
		return nil, pgx.ErrNoRows
	}
	query += ` WHERE ($1::text='' OR name ILIKE '%'||$1::text||'%')
		ORDER BY deleted_at DESC, id
		LIMIT $2 OFFSET $3`

	rows, err := s.pool.Query(ctx, query, search, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	archives := []ArchiveRow{}
	for rows.Next() {
		var row ArchiveRow
		if err := rows.Scan(
			&row.ID, &row.EntityID, &row.Name, &row.Detail,
			&row.CatalogStatus, &row.DeletedAt, &row.DeletedBy, &row.DeletionOperationID,
		); err != nil {
			return nil, err
		}
		archives = append(archives, row)
	}
	return archives, rows.Err()
}

func (s *CatalogArchiveStore) Purge(ctx context.Context, entity, id string) error {
	switch entity {
	case "exercise":
		return purgeArchive(ctx, s.pool, "DELETE FROM deleted_exercises WHERE id=$1", id)
	case "movement":
		return s.purgeMovement(ctx, id)
	case "workout":
		return purgeArchive(ctx, s.pool, "DELETE FROM deleted_workouts WHERE id=$1", id)
	default:
		return pgx.ErrNoRows
	}
}

func purgeArchive(ctx context.Context, q interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, query, id string) error {
	tag, err := q.Exec(ctx, query, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (s *CatalogArchiveStore) purgeMovement(ctx context.Context, id string) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var movementID, movementName, operationID string
	if err := tx.QueryRow(ctx, `
		SELECT movement_id,name,deletion_operation_id
		FROM deleted_movements
		WHERE id=$1
		FOR UPDATE`, id).Scan(&movementID, &movementName, &operationID); err != nil {
		return err
	}

	counts := map[string]int{
		"catalog_deletions":             0,
		"deleted_exercises":             0,
		"exercises":                     0,
		"workout_exercises":             0,
		"workout_exercise_alternatives": 0,
	}
	var auditRows, deletedExercises, exercises, workoutExercises, alternatives int
	if err := tx.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM catalog_deletions WHERE entity_type='movement' AND entity_id=$1 AND deletion_operation_id=$3),
			(SELECT count(*) FROM deleted_exercises WHERE deletion_operation_id=$3 AND movement_name=$2),
			(SELECT count(*) FROM exercises WHERE movement_id=$1 AND movement_name=$2),
			(SELECT count(*) FROM workout_exercises WHERE movement_id=$1 AND movement_name=$2),
			(SELECT count(*) FROM workout_exercise_alternatives WHERE movement_id=$1 AND movement_name=$2)`,
		movementID, movementName, operationID,
	).Scan(
		&auditRows,
		&deletedExercises,
		&exercises,
		&workoutExercises,
		&alternatives,
	); err != nil {
		return err
	}
	counts["deleted_exercises"] = deletedExercises
	counts["exercises"] = exercises
	counts["workout_exercises"] = workoutExercises
	counts["workout_exercise_alternatives"] = alternatives
	if auditRows == 0 {
		counts["catalog_deletions"] = 1
	}
	for _, count := range counts {
		if count > 0 {
			return &ArchivePurgeInvariantError{OffendingCounts: counts}
		}
	}
	if err := purgeArchive(ctx, tx, "DELETE FROM deleted_movements WHERE id=$1", id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
