package db

import (
	"context"
	"fmt"
	"time"
)

type MediaItem struct {
	EntityType  string     `json:"entity_type"`
	EntityID    string     `json:"entity_id"`
	Name        string     `json:"name"`
	Kind        string     `json:"kind"`
	URL         *string    `json:"url"`
	Fingerprint string     `json:"fingerprint"`
	Status      string     `json:"status"`
	ReviewedBy  *string    `json:"reviewed_by"`
	ReviewedAt  *time.Time `json:"reviewed_at"`
}

func (s *AdminStore) ListMedia(ctx context.Context, limit, offset int) ([]MediaItem, error) {
	rows, err := s.pool.Query(ctx, `SELECT i.entity_type, i.entity_id, i.name, i.kind, i.url, i.fingerprint,
		COALESCE(r.status, 'unverified'), r.reviewed_by, r.reviewed_at
		FROM admin_media_inventory i LEFT JOIN media_reviews r
		ON r.entity_type=i.entity_type AND r.entity_id=i.entity_id AND r.kind=i.kind AND r.fingerprint=i.fingerprint
		ORDER BY i.entity_type, i.entity_id, i.kind LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []MediaItem{}
	for rows.Next() {
		var i MediaItem
		if err := rows.Scan(&i.EntityType, &i.EntityID, &i.Name, &i.Kind, &i.URL, &i.Fingerprint, &i.Status, &i.ReviewedBy, &i.ReviewedAt); err != nil {
			return nil, err
		}
		items = append(items, i)
	}
	return items, rows.Err()
}

func (s *AdminStore) MediaPhoto(ctx context.Context, entity, id, fingerprint string) ([]byte, error) {
	var content []byte
	err := s.pool.QueryRow(ctx, `SELECT content FROM admin_media_inventory
		WHERE entity_type=$1 AND entity_id=$2::uuid AND kind='photo' AND fingerprint=$3`, entity, id, fingerprint).Scan(&content)
	return content, err
}

// mediaColumns maps a media slot onto the table and column that stores it.
// Lookups are by the exact (entity_type, kind) pair, so the identifiers
// interpolated into the UPDATE below are always from this fixed table and never
// from the request.
var mediaColumns = map[[2]string]struct{ table, column string }{
	{"movement", "photo"}:         {"movements", "photo"},
	{"movement", "video"}:         {"movements", "video_url"},
	{"workout_exercise", "photo"}: {"workout_exercises", "photo"},
	{"workout_exercise", "video"}: {"workout_exercises", "video_url"},
	{"machine_type", "image"}:     {"machine_types", "image_url"},
}

// DeleteMedia archives the media and then clears the column that holds it.
// The archive copy is written first and in the same transaction, so the source
// can only be cleared once the original is safely stored — a failure anywhere
// leaves the media untouched.
//
// Like ReviewMedia, the fingerprint must match, so a preview that went stale
// deletes nothing rather than destroying whatever replaced it.
func (s *AdminStore) DeleteMedia(ctx context.Context, entity, id, kind, fingerprint, actor string) (bool, error) {
	target, ok := mediaColumns[[2]string{entity, kind}]
	if !ok {
		return false, nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	archived, err := tx.Exec(ctx, `INSERT INTO deleted_media (entity_type, entity_id, name, kind, url, content, fingerprint, deleted_by)
		SELECT entity_type, entity_id, name, kind, url,
			CASE WHEN url IS NULL THEN content END, fingerprint, $5::uuid FROM admin_media_inventory
		WHERE entity_type=$1 AND entity_id=$2::uuid AND kind=$3 AND fingerprint=$4`, entity, id, kind, fingerprint, actor)
	if err != nil {
		return false, err
	}
	if archived.RowsAffected() != 1 {
		return false, nil
	}

	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s SET %s = NULL WHERE id = $1`, target.table, target.column), id); err != nil {
		return false, err
	}
	// The review verdict described media that no longer exists. Leaving it would
	// let a future upload at this slot inherit a decision it never earned.
	if _, err := tx.Exec(ctx,
		`DELETE FROM media_reviews WHERE entity_type=$1 AND entity_id=$2::uuid AND kind=$3`, entity, id, kind); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// An atomic INSERT ... SELECT refuses decisions for stale previews. A concurrent
// replacement can never inherit approval because normal reads match the hash.
func (s *AdminStore) ReviewMedia(ctx context.Context, entity, id, kind, fingerprint, status, reviewer string) (bool, error) {
	result, err := s.pool.Exec(ctx, `INSERT INTO media_reviews (entity_type, entity_id, kind, fingerprint, status, reviewed_by)
		SELECT entity_type, entity_id, kind, fingerprint, $5, $6::uuid FROM admin_media_inventory
		WHERE entity_type=$1 AND entity_id=$2::uuid AND kind=$3 AND fingerprint=$4
		ON CONFLICT (entity_type, entity_id, kind) DO UPDATE SET fingerprint=EXCLUDED.fingerprint,
		status=EXCLUDED.status, reviewed_by=EXCLUDED.reviewed_by, reviewed_at=now()`, entity, id, kind, fingerprint, status, reviewer)
	return result.RowsAffected() == 1, err
}
