package db

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type MovementRevision struct {
	ID             string          `json:"id"`
	MovementID     string          `json:"movement_id"`
	Version        int             `json:"version"`
	Description    *string         `json:"description"`
	Instructions   json.RawMessage `json:"instructions"`
	CommonMistakes *string         `json:"common_mistakes"`
	Cues           *string         `json:"cues"`
	ChangeSummary  *string         `json:"change_summary"`
	CreatedBy      *string         `json:"created_by"`
	CreatedAt      time.Time       `json:"created_at"`
	Status         string          `json:"status"`
	ReviewedBy     *string         `json:"reviewed_by"`
	ReviewedAt     *time.Time      `json:"reviewed_at"`
	ReviewNote     *string         `json:"review_note"`
}

const revisionSelect = `
	SELECT id, movement_id, version, description, instructions, common_mistakes, cues,
	       change_summary, created_by, created_at, status, reviewed_by, reviewed_at, review_note
	FROM movement_revisions`

func scanRevision(row interface{ Scan(...any) error }, r *MovementRevision) error {
	return row.Scan(
		&r.ID, &r.MovementID, &r.Version, &r.Description, &r.Instructions,
		&r.CommonMistakes, &r.Cues, &r.ChangeSummary, &r.CreatedBy, &r.CreatedAt,
		&r.Status, &r.ReviewedBy, &r.ReviewedAt, &r.ReviewNote,
	)
}

type MovementRevisionStore struct {
	pool *pgxpool.Pool
}

func NewMovementRevisionStore(pool *pgxpool.Pool) *MovementRevisionStore {
	return &MovementRevisionStore{pool: pool}
}

// ContributorRevision is one approved revision on a contributor's public
// profile page: no review note or reviewer (#3388).
type ContributorRevision struct {
	ID            string    `json:"id"`
	MovementID    string    `json:"movement_id"`
	Version       int       `json:"version"`
	ChangeSummary *string   `json:"change_summary"`
	CreatedAt     time.Time `json:"created_at"`
	Status        string    `json:"status"`
	MovementName  string    `json:"movement_name"`
	MovementSlug  *string   `json:"movement_slug"`
}

// ListApprovedByUser returns the approved revisions a given user submitted to
// the shared catalog, newest first, joined with the movement's name and slug.
func (s *MovementRevisionStore) ListApprovedByUser(ctx context.Context, userID string) ([]ContributorRevision, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT r.id, r.movement_id, r.version, r.change_summary, r.created_at, r.status,
		        m.name, m.slug
		 FROM movement_revisions r
		 JOIN movements m ON m.id = r.movement_id
		 WHERE r.created_by = $1 AND r.status = 'approved'
		   AND NOT m.is_custom AND m.deleted_at IS NULL
		 ORDER BY r.created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ContributorRevision
	for rows.Next() {
		var cr ContributorRevision
		if err := rows.Scan(
			&cr.ID, &cr.MovementID, &cr.Version, &cr.ChangeSummary, &cr.CreatedAt, &cr.Status,
			&cr.MovementName, &cr.MovementSlug,
		); err != nil {
			return nil, err
		}
		out = append(out, cr)
	}
	if out == nil {
		out = []ContributorRevision{}
	}
	return out, rows.Err()
}

// List returns the revisions of a movement that userID may see, newest first:
// approved revisions and their own, and none at all for a custom movement
// someone else owns.
func (s *MovementRevisionStore) List(ctx context.Context, movementID, userID string) ([]MovementRevision, error) {
	rows, err := s.pool.Query(ctx,
		revisionSelect+` WHERE movement_id = $1
		   AND (status = 'approved' OR created_by = $2)
		   AND EXISTS (SELECT 1 FROM movements m
		               WHERE m.id = movement_revisions.movement_id AND m.deleted_at IS NULL
		                 AND (NOT m.is_custom OR m.created_by = $2))
		 ORDER BY version DESC`,
		movementID, userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []MovementRevision
	for rows.Next() {
		var r MovementRevision
		if err := scanRevision(rows, &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if out == nil {
		out = []MovementRevision{}
	}
	return out, rows.Err()
}

func (s *MovementRevisionStore) fetchRevisionByID(ctx context.Context, id string) (MovementRevision, error) {
	var r MovementRevision
	err := scanRevision(s.pool.QueryRow(ctx,
		revisionSelect+` WHERE id = $1`, id,
	), &r)
	return r, err
}

// Create inserts a new pending revision, auto-incrementing version.
func (s *MovementRevisionStore) Create(ctx context.Context, movementID, userID string,
	description *string, instructions json.RawMessage, commonMistakes, cues, changeSummary *string,
) (MovementRevision, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return MovementRevision{}, err
	}
	defer tx.Rollback(ctx)

	var nextVersion int
	if err = tx.QueryRow(ctx,
		`SELECT COALESCE(MAX(version), 0) + 1 FROM movement_revisions WHERE movement_id = $1`,
		movementID,
	).Scan(&nextVersion); err != nil {
		return MovementRevision{}, err
	}

	// The movement's content as it stands now is the revision's base: Approve
	// applies only what the submitter changed from it. No live catalog
	// movement, no row: a custom movement's content is its owner's.
	var id string
	if err = tx.QueryRow(ctx,
		`INSERT INTO movement_revisions
		     (movement_id, version, description, instructions, common_mistakes, cues, change_summary, created_by,
		      base_captured, base_notes, base_instructions, base_common_mistakes, base_cues)
		 SELECT m.id, $2::int, $3::text, $4::jsonb, $5::text, $6::text, $7::text, $8::uuid,
		        true, m.notes, m.instructions, m.common_mistakes, m.cues
		 FROM movements m
		 WHERE m.id = $1 AND m.is_custom = false AND m.deleted_at IS NULL
		 RETURNING id`,
		movementID, nextVersion, description, instructions, commonMistakes, cues, changeSummary, userID,
	).Scan(&id); err != nil {
		return MovementRevision{}, err
	}

	if err = tx.Commit(ctx); err != nil {
		return MovementRevision{}, err
	}
	return s.fetchRevisionByID(ctx, id)
}

// revisionContent is the part of a movement a revision edits.
// Notes is the movement column a revision's description maps to.
type revisionContent struct {
	Notes          *string
	Instructions   json.RawMessage
	CommonMistakes *string
	Cues           *string
}

// revisionFields names revisionContent's fields as the revision JSON does, in
// the order normalized returns them.
var revisionFields = [4]string{"description", "instructions", "common_mistakes", "cues"}

func (c revisionContent) normalized() [4]string {
	text := func(s *string) string {
		if s == nil {
			return ""
		}
		return strings.TrimSpace(*s)
	}
	return [4]string{text(c.Notes), normalizedInstructions(c.Instructions), text(c.CommonMistakes), text(c.Cues)}
}

// normalizedInstructions treats a missing, null and empty instruction list
// alike, and compares lists by value rather than by spelling.
func normalizedInstructions(raw json.RawMessage) string {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return strings.TrimSpace(string(raw))
	}
	if v == nil || reflect.DeepEqual(v, []any{}) {
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// mergeRevision works out what approving proposed does to current, given base,
// the movement's content when the revision was submitted (nil for a revision
// from before bases were recorded, which overwrites every field). A field the
// submitter left at its base value keeps the current value, so a revision that
// repeats fields it did not edit cannot revert someone else's approved change.
// changed lists the fields approval writes; conflicts lists those the
// submitter changed that were also changed by someone else since.
func mergeRevision(base *revisionContent, proposed, current revisionContent) (merged revisionContent, changed, conflicts []string) {
	merged = current
	p, c := proposed.normalized(), current.normalized()
	var b [4]string
	if base != nil {
		b = base.normalized()
	}
	for i, name := range revisionFields {
		if p[i] == c[i] {
			continue
		}
		if base != nil && p[i] == b[i] {
			continue
		}
		if base != nil && c[i] != b[i] {
			conflicts = append(conflicts, name)
			continue
		}
		changed = append(changed, name)
		switch i {
		case 0:
			merged.Notes = proposed.Notes
		case 1:
			merged.Instructions = proposed.Instructions
		case 2:
			merged.CommonMistakes = proposed.CommonMistakes
		case 3:
			merged.Cues = proposed.Cues
		}
	}
	return merged, changed, conflicts
}

// RevisionConflictError refuses an approval that would overwrite fields
// changed on the movement since the revision was submitted.
type RevisionConflictError struct{ Fields []string }

func (e *RevisionConflictError) Error() string {
	return "revision conflicts with changes made since it was submitted: " + strings.Join(e.Fields, ", ")
}

// Approve sets the revision to approved, applies the fields it changed onto the
// movement, and increments the submitter's contributor_reputation.accepted_edits
// (+10 score). If a field it changed was also changed on the movement since it
// was submitted, it returns *RevisionConflictError and changes nothing.
func (s *MovementRevisionStore) Approve(ctx context.Context, movementID, revID, reviewerID string) (MovementRevision, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return MovementRevision{}, err
	}
	defer tx.Rollback(ctx)

	// Lock the movement so two approvals for it merge one after the other.
	// Only live catalog movements take revisions: a user's custom movement or a
	// soft-deleted one is pgx.ErrNoRows, as if it did not exist.
	var current revisionContent
	if err = tx.QueryRow(ctx,
		`SELECT notes, instructions, common_mistakes, cues FROM movements
		 WHERE id = $1 AND is_custom = false AND deleted_at IS NULL FOR UPDATE`,
		movementID,
	).Scan(&current.Notes, &current.Instructions, &current.CommonMistakes, &current.Cues); err != nil {
		return MovementRevision{}, err // pgx.ErrNoRows if the movement does not exist
	}

	var rev MovementRevision
	var baseCaptured bool
	var base revisionContent
	err = tx.QueryRow(ctx,
		`UPDATE movement_revisions
		 SET status = 'approved', reviewed_by = $1, reviewed_at = now()
		 WHERE id = $2 AND movement_id = $3 AND status = 'pending'
		 RETURNING id, movement_id, version, description, instructions, common_mistakes, cues,
		           change_summary, created_by, created_at, status, reviewed_by, reviewed_at, review_note,
		           base_captured, base_notes, base_instructions, base_common_mistakes, base_cues`,
		reviewerID, revID, movementID,
	).Scan(
		&rev.ID, &rev.MovementID, &rev.Version, &rev.Description, &rev.Instructions,
		&rev.CommonMistakes, &rev.Cues, &rev.ChangeSummary, &rev.CreatedBy, &rev.CreatedAt,
		&rev.Status, &rev.ReviewedBy, &rev.ReviewedAt, &rev.ReviewNote,
		&baseCaptured, &base.Notes, &base.Instructions, &base.CommonMistakes, &base.Cues,
	)
	if err != nil {
		return MovementRevision{}, err // pgx.ErrNoRows if not found / not pending
	}

	var basePtr *revisionContent
	if baseCaptured {
		basePtr = &base
	}
	merged, _, conflicts := mergeRevision(basePtr, revisionContent{
		Notes: rev.Description, Instructions: rev.Instructions, CommonMistakes: rev.CommonMistakes, Cues: rev.Cues,
	}, current)
	if len(conflicts) > 0 {
		return MovementRevision{}, &RevisionConflictError{Fields: conflicts}
	}

	if _, err = tx.Exec(ctx,
		`UPDATE movements
		 SET notes = $1, instructions = $2, common_mistakes = $3, cues = $4,
		     current_revision_id = $5, updated_at = now()
		 WHERE id = $6 AND is_custom = false AND deleted_at IS NULL`,
		merged.Notes, merged.Instructions, merged.CommonMistakes, merged.Cues, rev.ID, movementID,
	); err != nil {
		return MovementRevision{}, err
	}

	if rev.CreatedBy != nil {
		if _, err = tx.Exec(ctx,
			`INSERT INTO contributor_reputation (user_id, score, accepted_edits)
			 VALUES ($1, 10, 1)
			 ON CONFLICT (user_id) DO UPDATE
			 SET score          = contributor_reputation.score          + 10,
			     accepted_edits = contributor_reputation.accepted_edits + 1`,
			*rev.CreatedBy,
		); err != nil {
			return MovementRevision{}, err
		}
	}

	if err = tx.Commit(ctx); err != nil {
		return MovementRevision{}, err
	}
	return rev, nil
}

// PendingRevisionDetail is an enriched view of a movement_revision row,
// joined with the movement and submitter profile for the admin review queue.
type PendingRevisionDetail struct {
	// Revision fields
	ID             string          `json:"id"`
	MovementID     string          `json:"movement_id"`
	Version        int             `json:"version"`
	Description    *string         `json:"description"`
	Instructions   json.RawMessage `json:"instructions"`
	CommonMistakes *string         `json:"common_mistakes"`
	Cues           *string         `json:"cues"`
	ChangeSummary  *string         `json:"change_summary"`
	CreatedBy      *string         `json:"created_by"`
	CreatedAt      time.Time       `json:"created_at"`
	Status         string          `json:"status"`
	// Movement info
	MovementName string  `json:"movement_name"`
	MovementSlug *string `json:"movement_slug"`
	// Current movement values (for side-by-side diff)
	CurrentNotes          *string         `json:"current_notes"`
	CurrentInstructions   json.RawMessage `json:"current_instructions"`
	CurrentCommonMistakes *string         `json:"current_common_mistakes"`
	CurrentCues           *string         `json:"current_cues"`
	// Submitter
	SubmitterName *string `json:"submitter_name"`
	// What approving a pending revision would do (null once it is reviewed):
	// the fields it writes, and the fields it changed that were changed on the
	// movement since it was submitted, which make Approve refuse it.
	ChangedFields  []string `json:"changed_fields"`
	ConflictFields []string `json:"conflict_fields"`
}

const pendingRevisionDetailQuery = `
	SELECT
		mr.id, mr.movement_id, mr.version,
		mr.description, mr.instructions, mr.common_mistakes, mr.cues,
		mr.change_summary, mr.created_by, mr.created_at, mr.status,
		m.name, m.slug,
		m.notes, m.instructions, m.common_mistakes, m.cues,
		up.name,
		mr.base_captured, mr.base_notes, mr.base_instructions, mr.base_common_mistakes, mr.base_cues
	FROM movement_revisions mr
	JOIN movements m ON m.id = mr.movement_id
	LEFT JOIN user_profiles up ON up.id = mr.created_by`

func scanPendingDetail(row interface{ Scan(...any) error }, d *PendingRevisionDetail) error {
	var baseCaptured bool
	var base revisionContent
	if err := row.Scan(
		&d.ID, &d.MovementID, &d.Version,
		&d.Description, &d.Instructions, &d.CommonMistakes, &d.Cues,
		&d.ChangeSummary, &d.CreatedBy, &d.CreatedAt, &d.Status,
		&d.MovementName, &d.MovementSlug,
		&d.CurrentNotes, &d.CurrentInstructions, &d.CurrentCommonMistakes, &d.CurrentCues,
		&d.SubmitterName,
		&baseCaptured, &base.Notes, &base.Instructions, &base.CommonMistakes, &base.Cues,
	); err != nil {
		return err
	}
	if d.Status != "pending" {
		return nil
	}
	var basePtr *revisionContent
	if baseCaptured {
		basePtr = &base
	}
	_, changed, conflicts := mergeRevision(basePtr,
		revisionContent{Notes: d.Description, Instructions: d.Instructions, CommonMistakes: d.CommonMistakes, Cues: d.Cues},
		revisionContent{Notes: d.CurrentNotes, Instructions: d.CurrentInstructions, CommonMistakes: d.CurrentCommonMistakes, Cues: d.CurrentCues},
	)
	d.ChangedFields = append([]string{}, changed...)
	d.ConflictFields = append([]string{}, conflicts...)
	return nil
}

// ListPending returns all pending revisions across all movements,
// enriched with movement name/slug and submitter name, newest first.
func (s *MovementRevisionStore) ListPending(ctx context.Context) ([]PendingRevisionDetail, error) {
	rows, err := s.pool.Query(ctx,
		pendingRevisionDetailQuery+` WHERE mr.status = 'pending' ORDER BY mr.created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []PendingRevisionDetail
	for rows.Next() {
		var d PendingRevisionDetail
		if err := scanPendingDetail(rows, &d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	if out == nil {
		out = []PendingRevisionDetail{}
	}
	return out, rows.Err()
}

// GetDetail returns a single revision enriched with movement and submitter info.
// Works for any status (pending, approved, rejected).
func (s *MovementRevisionStore) GetDetail(ctx context.Context, revID string) (PendingRevisionDetail, error) {
	var d PendingRevisionDetail
	err := scanPendingDetail(s.pool.QueryRow(ctx,
		pendingRevisionDetailQuery+` WHERE mr.id = $1`, revID,
	), &d)
	return d, err
}

// ApprovedRevision is an approved revision enriched with the submitter's
// display name, used by the public history endpoints.
type ApprovedRevision struct {
	ID             string          `json:"id"`
	MovementID     string          `json:"movement_id"`
	Version        int             `json:"version"`
	Description    *string         `json:"description"`
	Instructions   json.RawMessage `json:"instructions"`
	CommonMistakes *string         `json:"common_mistakes"`
	Cues           *string         `json:"cues"`
	ChangeSummary  *string         `json:"change_summary"`
	CreatedAt      time.Time       `json:"created_at"`
	ApprovedAt     time.Time       `json:"approved_at"`
	SubmitterName  *string         `json:"submitter_name"`
}

const approvedRevisionQuery = `
	SELECT mr.id, mr.movement_id, mr.version, mr.description, mr.instructions,
	       mr.common_mistakes, mr.cues, mr.change_summary, mr.created_at,
	       COALESCE(mr.reviewed_at, mr.created_at), up.name
	FROM movement_revisions mr
	LEFT JOIN user_profiles up ON up.id = mr.created_by`

func scanApprovedRevision(row interface{ Scan(...any) error }, r *ApprovedRevision) error {
	return row.Scan(
		&r.ID, &r.MovementID, &r.Version, &r.Description, &r.Instructions,
		&r.CommonMistakes, &r.Cues, &r.ChangeSummary, &r.CreatedAt, &r.ApprovedAt, &r.SubmitterName,
	)
}

// ListApproved returns all approved revisions for a movement, newest first,
// enriched with the submitter's display name. Used by the public history page.
func (s *MovementRevisionStore) ListApproved(ctx context.Context, movementID string) ([]ApprovedRevision, error) {
	rows, err := s.pool.Query(ctx,
		approvedRevisionQuery+` WHERE mr.movement_id = $1 AND mr.status = 'approved' ORDER BY mr.version DESC`,
		movementID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ApprovedRevision
	for rows.Next() {
		var r ApprovedRevision
		if err := scanApprovedRevision(rows, &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if out == nil {
		out = []ApprovedRevision{}
	}
	return out, rows.Err()
}

// GetRevision returns a single approved revision of the movement by ID,
// enriched with the submitter's display name. Used by the public revision
// snapshot page; a revision belonging to another movement is pgx.ErrNoRows.
func (s *MovementRevisionStore) GetRevision(ctx context.Context, movementID, revID string) (ApprovedRevision, error) {
	var r ApprovedRevision
	err := scanApprovedRevision(s.pool.QueryRow(ctx,
		approvedRevisionQuery+` WHERE mr.id = $1 AND mr.movement_id = $2 AND mr.status = 'approved'`, revID, movementID,
	), &r)
	return r, err
}

// Reject sets the revision to rejected with a review note and increments
// the submitter's contributor_reputation.rejected_edits (-5 score).
func (s *MovementRevisionStore) Reject(ctx context.Context, movementID, revID, reviewerID, reviewNote string) (MovementRevision, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return MovementRevision{}, err
	}
	defer tx.Rollback(ctx)

	var rev MovementRevision
	err = scanRevision(tx.QueryRow(ctx,
		`UPDATE movement_revisions
		 SET status = 'rejected', reviewed_by = $1, reviewed_at = now(), review_note = $2
		 WHERE id = $3 AND movement_id = $4 AND status = 'pending'
		 RETURNING id, movement_id, version, description, instructions, common_mistakes, cues,
		           change_summary, created_by, created_at, status, reviewed_by, reviewed_at, review_note`,
		reviewerID, reviewNote, revID, movementID,
	), &rev)
	if err != nil {
		return MovementRevision{}, err // pgx.ErrNoRows if not found / not pending
	}

	if rev.CreatedBy != nil {
		if _, err = tx.Exec(ctx,
			`INSERT INTO contributor_reputation (user_id, score, rejected_edits)
			 VALUES ($1, -5, 1)
			 ON CONFLICT (user_id) DO UPDATE
			 SET score          = contributor_reputation.score          - 5,
			     rejected_edits = contributor_reputation.rejected_edits + 1`,
			*rev.CreatedBy,
		); err != nil {
			return MovementRevision{}, err
		}
	}

	if err = tx.Commit(ctx); err != nil {
		return MovementRevision{}, err
	}
	return rev, nil
}
