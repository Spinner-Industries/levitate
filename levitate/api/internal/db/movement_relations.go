package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type MovementRelation struct {
	ID               string    `json:"id"`
	ParentMovementID string    `json:"parent_movement_id"`
	ChildMovementID  string    `json:"child_movement_id"`
	Type             string    `json:"type"`
	CreatedBy        string    `json:"created_by"`
	CreatedAt        time.Time `json:"created_at"`
}

type MovementRelationStore struct {
	pool *pgxpool.Pool
}

func NewMovementRelationStore(pool *pgxpool.Pool) *MovementRelationStore {
	return &MovementRelationStore{pool: pool}
}

const relationCols = `id, parent_movement_id, child_movement_id, type, created_by, created_at`

func scanRelation(row interface{ Scan(...any) error }, r *MovementRelation) error {
	return row.Scan(&r.ID, &r.ParentMovementID, &r.ChildMovementID, &r.Type, &r.CreatedBy, &r.CreatedAt)
}

// MovementRelationEnriched extends MovementRelation with the name and slug
// of both the parent and child movements. Used by the public exercise page.
type MovementRelationEnriched struct {
	ID                 string    `json:"id"`
	ParentMovementID   string    `json:"parent_movement_id"`
	ParentMovementName string    `json:"parent_movement_name"`
	ParentMovementSlug *string   `json:"parent_movement_slug"`
	ChildMovementID    string    `json:"child_movement_id"`
	ChildMovementName  string    `json:"child_movement_name"`
	ChildMovementSlug  *string   `json:"child_movement_slug"`
	Type               string    `json:"type"`
	CreatedBy          string    `json:"created_by"`
	CreatedAt          time.Time `json:"created_at"`
}

// ListEnriched returns all relations for a movement joined with movement names
// and slugs, so callers can render linked variations without extra round-trips.
func (s *MovementRelationStore) ListEnriched(ctx context.Context, movementID string) ([]MovementRelationEnriched, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT mr.id,
		       mr.parent_movement_id, pm.name, pm.slug,
		       mr.child_movement_id,  cm.name, cm.slug,
		       mr.type, mr.created_by, mr.created_at
		FROM movement_relations mr
		JOIN movements pm ON pm.id = mr.parent_movement_id
		JOIN movements cm ON cm.id = mr.child_movement_id
		WHERE mr.parent_movement_id = $1 OR mr.child_movement_id = $1
		ORDER BY mr.created_at`,
		movementID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []MovementRelationEnriched
	for rows.Next() {
		var rel MovementRelationEnriched
		if err := rows.Scan(
			&rel.ID,
			&rel.ParentMovementID, &rel.ParentMovementName, &rel.ParentMovementSlug,
			&rel.ChildMovementID, &rel.ChildMovementName, &rel.ChildMovementSlug,
			&rel.Type, &rel.CreatedBy, &rel.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, rel)
	}
	if out == nil {
		out = []MovementRelationEnriched{}
	}
	return out, rows.Err()
}

// List returns all relations where the movement is the parent or the child.
func (s *MovementRelationStore) List(ctx context.Context, movementID string) ([]MovementRelation, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+relationCols+`
		 FROM movement_relations
		 WHERE parent_movement_id=$1 OR child_movement_id=$1
		 ORDER BY created_at`,
		movementID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []MovementRelation
	for rows.Next() {
		var rel MovementRelation
		if err := scanRelation(rows, &rel); err != nil {
			return nil, err
		}
		out = append(out, rel)
	}
	if out == nil {
		out = []MovementRelation{}
	}
	return out, rows.Err()
}

// Create inserts a new relation with the given movement as the parent.
func (s *MovementRelationStore) Create(ctx context.Context, parentMovementID, childMovementID, relType, userID string) (MovementRelation, error) {
	var rel MovementRelation
	err := scanRelation(s.pool.QueryRow(ctx,
		`INSERT INTO movement_relations (parent_movement_id, child_movement_id, type, created_by)
		 VALUES ($1, $2, $3, $4)
		 RETURNING `+relationCols,
		parentMovementID, childMovementID, relType, userID,
	), &rel)
	return rel, err
}

// Delete removes a relation. The requester must be the original creator or an admin.
// Returns ErrForbidden if neither; pgx.ErrNoRows if not found.
func (s *MovementRelationStore) Delete(ctx context.Context, relationID, movementID, requesterID string) error {
	var createdBy string
	err := s.pool.QueryRow(ctx,
		`SELECT created_by FROM movement_relations
		 WHERE id=$1 AND (parent_movement_id=$2 OR child_movement_id=$2)`,
		relationID, movementID,
	).Scan(&createdBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return pgx.ErrNoRows
	}
	if err != nil {
		return err
	}

	if createdBy != requesterID {
		var userType string
		err = s.pool.QueryRow(ctx,
			`SELECT role FROM user_profiles WHERE id=$1`, requesterID,
		).Scan(&userType)
		if err != nil || userType != "admin" {
			return ErrForbidden
		}
	}

	_, err = s.pool.Exec(ctx, `DELETE FROM movement_relations WHERE id=$1`, relationID)
	return err
}
