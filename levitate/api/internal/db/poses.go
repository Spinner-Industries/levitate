package db

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Pose statuses (ADR 055): a pose starts generated and becomes reviewed when
// an admin saves it from the editor. None (#3134) means no honest figure: no
// pose is served, and a family with it does not inherit its movement's.
const (
	PoseStatusGenerated = "generated"
	PoseStatusReviewed  = "reviewed"
	PoseStatusNone      = "none"
)

// PoseEntry is one row of the admin pose queue: a movement or an exercise
// family with its own pose and the one it resolves to. A catalog family with
// no pose of its own inherits its movement's only once reviewed, the verdict
// that the movement's figure fits (#3259); until then it resolves to none.
// A family always reports its own status, and a custom family never inherits.
type PoseEntry struct {
	Kind         string  `json:"kind"`
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	MovementID   *string `json:"movement_id"`
	MovementName *string `json:"movement_name"`
	Pose         *Pose   `json:"pose"`
	PoseStatus   string  `json:"pose_status"`
	Inherits     bool    `json:"inherits"`
	ResolvedPose *Pose   `json:"resolved_pose"`
	// GeneratedPose is the pose last saved as generated, kept after a
	// reviewed save replaces it so the editor can revert.
	GeneratedPose *Pose `json:"generated_pose"`
	// MovementPose is a family's movement's pose, for judging whether it
	// fits the family; nil on a movement.
	MovementPose *Pose `json:"movement_pose"`
}

type PoseStore struct {
	pool *pgxpool.Pool
}

func NewPoseStore(pool *pgxpool.Pool) *PoseStore {
	return &PoseStore{pool: pool}
}

// poseEntries is every non-deleted movement and family as a PoseEntry, with
// is_custom for the queue's catalog filter.
const poseEntries = `WITH entries AS (
	SELECT 'movement' AS kind, m.id, m.name, m.id AS movement_id, m.name AS movement_name,
	       m.pose, m.pose_status, false AS inherits, m.pose AS resolved_pose, m.generated_pose, m.is_custom,
	       NULL::jsonb AS movement_pose
	FROM movements m WHERE m.deleted_at IS NULL
	UNION ALL
	SELECT 'family', f.id, f.name, f.movement_id, mv.name,
	       f.pose, f.pose_status,
	       inherits, COALESCE(f.pose, CASE WHEN inherits THEN mv.pose END), f.generated_pose, f.is_custom,
	       mv.pose
	FROM exercise_families f LEFT JOIN movements mv ON mv.id = f.movement_id AND mv.deleted_at IS NULL,
	     LATERAL (SELECT f.pose IS NULL AND f.pose_status = 'reviewed' AND NOT f.is_custom AS inherits) i
	WHERE f.deleted_at IS NULL)
`

const poseEntryCols = `kind, id, name, movement_id, movement_name, pose, pose_status, inherits, resolved_pose, generated_pose, movement_pose`

const poseQueueFilter = ` WHERE is_custom = false
	AND ($1::text IS NULL OR pose_status = $1)
	AND ($2::uuid IS NULL OR movement_id = $2)`

func scanPoseEntry(row interface{ Scan(...any) error }, e *PoseEntry) error {
	return row.Scan(&e.Kind, &e.ID, &e.Name, &e.MovementID, &e.MovementName,
		&e.Pose, &e.PoseStatus, &e.Inherits, &e.ResolvedPose, &e.GeneratedPose, &e.MovementPose)
}

// List is the review queue: catalog movements and families, optionally only
// one status and one pattern (a movement and its families), each pattern's
// movement first and then its families by name. total counts every match.
func (s *PoseStore) List(ctx context.Context, status, patternID *string, limit, offset int) ([]PoseEntry, int, error) {
	var total int
	if err := s.pool.QueryRow(ctx,
		poseEntries+`SELECT count(*) FROM entries`+poseQueueFilter, status, patternID,
	).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx,
		poseEntries+`SELECT `+poseEntryCols+` FROM entries`+poseQueueFilter+`
		 ORDER BY movement_name NULLS LAST, movement_id, kind DESC, name, id
		 LIMIT $3 OFFSET $4`,
		status, patternID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	entries := []PoseEntry{}
	for rows.Next() {
		var e PoseEntry
		if err := scanPoseEntry(rows, &e); err != nil {
			return nil, 0, err
		}
		entries = append(entries, e)
	}
	return entries, total, rows.Err()
}

// Get is one movement ("movement") or family ("family") as a PoseEntry. A
// missing or deleted one is pgx.ErrNoRows.
func (s *PoseStore) Get(ctx context.Context, kind, id string) (PoseEntry, error) {
	var e PoseEntry
	err := scanPoseEntry(s.pool.QueryRow(ctx,
		poseEntries+`SELECT `+poseEntryCols+` FROM entries WHERE kind = $1 AND id = $2`, kind, id,
	), &e)
	return e, err
}

// SetMovementPose stores a validated pose on a movement with status; saved as
// generated, it is also the generated pose. Status none takes a nil pose and
// keeps the generated one. A missing or deleted movement is pgx.ErrNoRows.
func (s *PoseStore) SetMovementPose(ctx context.Context, id string, pose *Pose, status string) (PoseEntry, error) {
	return s.set(ctx, "movement", `UPDATE movements SET pose = $2, pose_status = $3,
		generated_pose = CASE WHEN $3 = 'generated' THEN $2::jsonb ELSE generated_pose END
		WHERE id = $1 AND deleted_at IS NULL RETURNING id`, id, pose, status)
}

// SetFamilyPose stores a validated pose on a family, overriding its
// movement's; status none stops it inheriting at all. A missing or deleted
// family is pgx.ErrNoRows.
func (s *PoseStore) SetFamilyPose(ctx context.Context, id string, pose *Pose, status string) (PoseEntry, error) {
	return s.set(ctx, "family", `UPDATE exercise_families SET pose = $2, pose_status = $3, updated_at = now(),
		generated_pose = CASE WHEN $3 = 'generated' THEN $2::jsonb ELSE generated_pose END
		WHERE id = $1 AND deleted_at IS NULL RETURNING id`, id, pose, status)
}

// ClearFamilyPose is the verdict "the movement's figure fits" (#3259): it
// removes any pose of the family's own and marks it reviewed, so it inherits
// its movement's pose. A missing or deleted family is pgx.ErrNoRows.
func (s *PoseStore) ClearFamilyPose(ctx context.Context, id string) (PoseEntry, error) {
	var updated string
	if err := s.pool.QueryRow(ctx,
		`UPDATE exercise_families SET pose = NULL, pose_status = 'reviewed', updated_at = now()
		 WHERE id = $1 AND deleted_at IS NULL RETURNING id`, id,
	).Scan(&updated); err != nil {
		return PoseEntry{}, err
	}
	return s.Get(ctx, "family", id)
}

func (s *PoseStore) set(ctx context.Context, kind, update, id string, pose *Pose, status string) (PoseEntry, error) {
	var raw *string
	if pose != nil {
		b, err := json.Marshal(pose)
		if err != nil {
			return PoseEntry{}, err
		}
		js := string(b)
		raw = &js
	}
	var updated string
	if err := s.pool.QueryRow(ctx, update, id, raw, status).Scan(&updated); err != nil {
		return PoseEntry{}, err
	}
	return s.Get(ctx, kind, id)
}
