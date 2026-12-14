package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrCapacityReached is returned when a coach's active client count is at its tier limit.
var ErrCapacityReached = errors.New("coaching capacity reached")

var ErrUserBlocked = errors.New("user block exists")

var ErrUserSuspended = errors.New("user is suspended")

// ErrRelationshipExists is returned when an invite or request targets a pair
// that already has a live (pending or active) relationship.
var ErrRelationshipExists = errors.New("relationship already exists")

// serializableMaxRetries bounds how many times a serializable capacity-check
// transaction is retried after a 40001 (serialization_failure) conflict.
const serializableMaxRetries = 3

// isSerializationFailure reports whether err is a PostgreSQL serialization failure
// (SQLSTATE 40001), which is a transient conflict the caller should retry — not a
// signal that capacity was actually reached.
func isSerializationFailure(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40001"
}

type CoachClientRelationship struct {
	ID           string     `json:"id"`
	CoachUserID  string     `json:"coach_user_id"`
	ClientUserID string     `json:"client_user_id"`
	InitiatedBy  *string    `json:"initiated_by"`
	Status       string     `json:"status"`
	InvitedAt    time.Time  `json:"invited_at"`
	AcceptedAt   *time.Time `json:"accepted_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	ExpiresAt    *time.Time `json:"expires_at"`
	CoachName    string     `json:"coach_name"`
	CoachEmail   string     `json:"coach_email"`
	ClientName   string     `json:"client_name"`
	ClientEmail  string     `json:"client_email"`
}

type CoachClientRelationshipStore struct {
	pool *pgxpool.Pool
}

func NewCoachClientRelationshipStore(pool *pgxpool.Pool) *CoachClientRelationshipStore {
	return &CoachClientRelationshipStore{pool: pool}
}

const ccrCols = `ccr.id, ccr.coach_user_id, ccr.client_user_id, ccr.initiated_by, ccr.status,
	ccr.invited_at, ccr.accepted_at, ccr.updated_at,
	(ccr.invited_at + INTERVAL '30 days')::TIMESTAMPTZ AS expires_at,
	COALESCE(cp.name, ''), COALESCE(cp.email, ''),
	COALESCE(cl.name, ''), COALESCE(cl.email, '')`

const ccrJoin = `FROM coach_client_relationships ccr
	LEFT JOIN user_profiles cp ON cp.id = ccr.coach_user_id
	LEFT JOIN user_profiles cl ON cl.id = ccr.client_user_id`

// ccrEnrichedReturning returns every CCR column the API exposes, joined
// with the coach/client user_profiles. Designed to be selected directly
// from a WITH ... INSERT/UPDATE ... RETURNING * CTE — Postgres
// data-modifying CTEs share a snapshot, so a separate SELECT against
// coach_client_relationships in the same statement would not see the
// freshly-written row.
const ccrEnrichedReturning = `cte.id, cte.coach_user_id, cte.client_user_id, cte.initiated_by, cte.status,
	cte.invited_at, cte.accepted_at, cte.updated_at,
	(cte.invited_at + INTERVAL '30 days')::TIMESTAMPTZ AS expires_at,
	COALESCE(cp.name, ''), COALESCE(cp.email, ''),
	COALESCE(cl.name, ''), COALESCE(cl.email, '')
FROM cte
LEFT JOIN user_profiles cp ON cp.id = cte.coach_user_id
LEFT JOIN user_profiles cl ON cl.id = cte.client_user_id`

// ccrInsert creates a pending relationship. The (coach, client) pair is
// UNIQUE, so a pair whose last relationship ended — declined, removed, or a
// pending invite that expired — reuses that row as a fresh invite rather than
// conflicting with it. A live row is left alone and no row is returned.
const ccrInsert = `WITH cte AS (
     INSERT INTO coach_client_relationships (coach_user_id, client_user_id, initiated_by)
     VALUES ($1, $2, $3)
     ON CONFLICT (coach_user_id, client_user_id) DO UPDATE
     SET status       = 'pending',
         initiated_by = EXCLUDED.initiated_by,
         invited_at   = now(),
         accepted_at  = NULL,
         updated_at   = now()
     WHERE coach_client_relationships.status IN ('declined', 'removed')
        OR (coach_client_relationships.status = 'pending'
            AND coach_client_relationships.invited_at + INTERVAL '30 days' < NOW())
     RETURNING *
 )
 SELECT ` + ccrEnrichedReturning

func scanCCR(row interface{ Scan(...any) error }, r *CoachClientRelationship) error {
	return row.Scan(
		&r.ID, &r.CoachUserID, &r.ClientUserID, &r.InitiatedBy, &r.Status,
		&r.InvitedAt, &r.AcceptedAt, &r.UpdatedAt, &r.ExpiresAt,
		&r.CoachName, &r.CoachEmail, &r.ClientName, &r.ClientEmail,
	)
}

// List returns all relationships where userID is coach or client, newest first.
// Expired pending invites (expires_at < NOW()) are excluded.
func (s *CoachClientRelationshipStore) List(ctx context.Context, userID string) ([]CoachClientRelationship, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+ccrCols+` `+ccrJoin+`
		 WHERE (ccr.coach_user_id = $1 OR ccr.client_user_id = $1)
		   AND NOT (ccr.status = 'pending' AND ccr.invited_at + INTERVAL '30 days' < NOW())
		 ORDER BY ccr.invited_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CoachClientRelationship
	for rows.Next() {
		var r CoachClientRelationship
		if err := scanCCR(rows, &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if out == nil {
		out = []CoachClientRelationship{}
	}
	return out, rows.Err()
}

// Update changes the status of a relationship.  The caller must be either the
// coach or the client.  Sets accepted_at when status transitions to "active".
// Only a pending relationship can be accepted or declined; anything else is
// pgx.ErrNoRows.
func (s *CoachClientRelationshipStore) Update(ctx context.Context, id, userID, status string) (CoachClientRelationship, error) {
	var r CoachClientRelationship
	err := scanCCR(s.pool.QueryRow(ctx,
		`WITH cte AS (
		     UPDATE coach_client_relationships
		     SET status      = $1,
		         accepted_at = CASE WHEN $1 = 'active' THEN now() ELSE accepted_at END,
		         updated_at  = now()
		     WHERE id = $2 AND (
		       ($1 = 'removed' AND (coach_user_id = $3 OR client_user_id = $3))
		       OR ($1 <> 'removed' AND status = 'pending' AND CASE
		         WHEN initiated_by IS NULL OR initiated_by = coach_user_id THEN client_user_id = $3
		         ELSE coach_user_id = $3
		       END)
		     )
		     RETURNING *
		 )
		 SELECT `+ccrEnrichedReturning,
		status, id, userID,
	), &r)
	return r, err
}

// ArchiveTerminalRelationships deletes declined and removed rows older than 90 days.
// Returns the number of rows deleted.
func (s *CoachClientRelationshipStore) ArchiveTerminalRelationships(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM coach_client_relationships
		 WHERE status IN ('declined', 'removed')
		   AND updated_at < NOW() - INTERVAL '90 days'`,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// CreateClientRequestWithCapacityCheck inserts a client's pending request to a
// coach only when the coach's current active count is below cap. The count check
// and insert run inside a single serializable transaction to prevent TOCTOU races
// on concurrent requests.
func (s *CoachClientRelationshipStore) CreateClientRequestWithCapacityCheck(ctx context.Context, coachUserID, clientUserID string, cap int) (CoachClientRelationship, error) {
	return s.createWithCapacityCheck(ctx, coachUserID, clientUserID, clientUserID, cap)
}

func (s *CoachClientRelationshipStore) createWithCapacityCheck(ctx context.Context, coachUserID, clientUserID, initiatedBy string, cap int) (CoachClientRelationship, error) {
	for attempt := 0; ; attempt++ {
		r, err := s.createWithCapacityCheckOnce(ctx, coachUserID, clientUserID, initiatedBy, cap)
		if err != nil && isSerializationFailure(err) && attempt < serializableMaxRetries {
			continue // transient conflict — retry, do not report as capacity reached
		}
		return r, err
	}
}

func (s *CoachClientRelationshipStore) createWithCapacityCheckOnce(ctx context.Context, coachUserID, clientUserID, initiatedBy string, cap int) (CoachClientRelationship, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return CoachClientRelationship{}, err
	}
	defer tx.Rollback(ctx)

	suspended, err := hasSuspendedUser(ctx, tx, coachUserID, clientUserID)
	if err != nil {
		return CoachClientRelationship{}, err
	}
	if suspended {
		return CoachClientRelationship{}, ErrUserSuspended
	}

	blocked, err := hasUserBlock(ctx, tx, coachUserID, clientUserID)
	if err != nil {
		return CoachClientRelationship{}, err
	}
	if blocked {
		return CoachClientRelationship{}, ErrUserBlocked
	}

	var count int
	if err := tx.QueryRow(ctx,
		`SELECT COUNT(*) FROM coach_client_relationships WHERE coach_user_id = $1 AND status = 'active'`,
		coachUserID,
	).Scan(&count); err != nil {
		return CoachClientRelationship{}, err
	}
	if count >= cap {
		return CoachClientRelationship{}, ErrCapacityReached
	}

	var r CoachClientRelationship
	if err := scanCCR(tx.QueryRow(ctx, ccrInsert, coachUserID, clientUserID, initiatedBy), &r); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CoachClientRelationship{}, ErrRelationshipExists
		}
		return CoachClientRelationship{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return CoachClientRelationship{}, err
	}
	return r, nil
}

type queryRower interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func hasUserBlock(ctx context.Context, q queryRower, firstUserID, secondUserID string) (bool, error) {
	var blocked bool
	err := q.QueryRow(ctx,
		`SELECT EXISTS(
		     SELECT 1 FROM user_blocks
		     WHERE (blocker_user_id = $1 AND blocked_user_id = $2)
		        OR (blocker_user_id = $2 AND blocked_user_id = $1)
		 )`,
		firstUserID, secondUserID,
	).Scan(&blocked)
	return blocked, err
}

func hasSuspendedUser(ctx context.Context, q queryRower, firstUserID, secondUserID string) (bool, error) {
	var suspended bool
	err := q.QueryRow(ctx,
		`SELECT EXISTS(
		     SELECT 1 FROM user_profiles
		     WHERE id IN ($1, $2) AND suspended_at IS NOT NULL
		 )`,
		firstUserID, secondUserID,
	).Scan(&suspended)
	return suspended, err
}

// UpdateWithCapacityCheck changes the relationship status to "active" only when the
// coach's current active count is below cap. The count check and update run inside a
// single serializable transaction to prevent TOCTOU races on concurrent accepts.
// Only the client accepts, and only a coach's invite: a coach accepting a
// client's request is the paid app's (ADR 069).
func (s *CoachClientRelationshipStore) UpdateWithCapacityCheck(ctx context.Context, id, coachUserID, userID, status string, cap int) (CoachClientRelationship, error) {
	for attempt := 0; ; attempt++ {
		r, err := s.updateWithCapacityCheckOnce(ctx, id, coachUserID, userID, status, cap)
		if err != nil && isSerializationFailure(err) && attempt < serializableMaxRetries {
			continue // transient conflict — retry, do not report as capacity reached
		}
		return r, err
	}
}

func (s *CoachClientRelationshipStore) updateWithCapacityCheckOnce(ctx context.Context, id, coachUserID, userID, status string, cap int) (CoachClientRelationship, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return CoachClientRelationship{}, err
	}
	defer tx.Rollback(ctx)

	var suspended bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS(
		     SELECT 1
		     FROM coach_client_relationships ccr
		     JOIN user_profiles p ON p.id IN (ccr.coach_user_id, ccr.client_user_id)
		     WHERE ccr.id=$1 AND p.suspended_at IS NOT NULL
		 )`, id,
	).Scan(&suspended); err != nil {
		return CoachClientRelationship{}, err
	}
	if suspended {
		return CoachClientRelationship{}, ErrUserSuspended
	}
	blocked, err := hasUserBlock(ctx, tx, coachUserID, userID)
	if err != nil {
		return CoachClientRelationship{}, err
	}
	if blocked {
		return CoachClientRelationship{}, ErrUserBlocked
	}

	var count int
	if err := tx.QueryRow(ctx,
		`SELECT COUNT(*) FROM coach_client_relationships WHERE coach_user_id = $1 AND status = 'active'`,
		coachUserID,
	).Scan(&count); err != nil {
		return CoachClientRelationship{}, err
	}
	if count >= cap {
		return CoachClientRelationship{}, ErrCapacityReached
	}

	var r CoachClientRelationship
	if err := scanCCR(tx.QueryRow(ctx,
		`WITH cte AS (
		     UPDATE coach_client_relationships
		     SET status      = $1,
		         accepted_at = CASE WHEN $1 = 'active' THEN now() ELSE accepted_at END,
		         updated_at  = now()
		     WHERE id = $2 AND status = 'pending' AND client_user_id = $3
		       AND (initiated_by IS NULL OR initiated_by = coach_user_id)
		     RETURNING *
		 )
		 SELECT `+ccrEnrichedReturning,
		status, id, userID,
	), &r); err != nil {
		return CoachClientRelationship{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return CoachClientRelationship{}, err
	}
	return r, nil
}

// GetByID returns a single relationship by its ID.
func (s *CoachClientRelationshipStore) GetByID(ctx context.Context, id string) (*CoachClientRelationship, error) {
	var r CoachClientRelationship
	err := scanCCR(s.pool.QueryRow(ctx,
		`SELECT `+ccrCols+` `+ccrJoin+`
		 WHERE ccr.id = $1`,
		id,
	), &r)
	if isInvalidUUID(err) {
		return nil, pgx.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}
