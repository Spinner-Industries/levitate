package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrFollowListsPrivate is returned by the list methods when the profile
// requires follow approval and the viewer is neither its owner nor an active
// follower.
var ErrFollowListsPrivate = errors.New("follow lists are private")

const (
	FollowStatusPending = "pending"
	FollowStatusActive  = "active"
)

type Follow struct {
	ID         string     `json:"id"`
	FollowerID string     `json:"follower_id"`
	FolloweeID string     `json:"followee_id"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"created_at"`
	AcceptedAt *time.Time `json:"accepted_at"`
}

// FollowRequest is an incoming pending follow with the requester's profile.
type FollowRequest struct {
	ID        string        `json:"id"`
	CreatedAt time.Time     `json:"created_at"`
	User      PublicProfile `json:"user"`
}

const followCols = `id, follower_id, followee_id, status, created_at, accepted_at`

func scanFollow(row pgx.Row, f *Follow) error {
	return row.Scan(&f.ID, &f.FollowerID, &f.FolloweeID, &f.Status, &f.CreatedAt, &f.AcceptedAt)
}

type UserFollowStore struct {
	pool *pgxpool.Pool
}

func NewUserFollowStore(pool *pgxpool.Pool) *UserFollowStore {
	return &UserFollowStore{pool: pool}
}

// Follow makes followerID follow followeeID: pending when the followee has
// follow_approval on, active otherwise. Following again returns the existing
// row with created false. A followee that does not exist, is suspended, or is
// on either side of a block with the follower is pgx.ErrNoRows.
func (s *UserFollowStore) Follow(ctx context.Context, followerID, followeeID string) (Follow, bool, error) {
	var f Follow
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return f, false, err
	}
	defer tx.Rollback(ctx)
	err = scanFollow(tx.QueryRow(ctx,
		`INSERT INTO user_follows (follower_id, followee_id, status, accepted_at)
		 SELECT $1::uuid, p.id,
		        CASE WHEN p.follow_approval THEN 'pending' ELSE 'active' END,
		        CASE WHEN p.follow_approval THEN NULL ELSE now() END
		 FROM user_profiles p
		 WHERE p.id = $2 AND `+visibleToViewer+`
		 ON CONFLICT (follower_id, followee_id) DO NOTHING
		 RETURNING `+followCols,
		followerID, followeeID,
	), &f)
	if err == nil {
		kind := NotificationNewFollower
		if f.Status == FollowStatusPending {
			kind = NotificationFollowRequest
		}
		if err := EnqueueNotification(ctx, tx, f.FolloweeID, f.FollowerID, kind, map[string]string{"follow_id": f.ID}); err != nil {
			return Follow{}, false, err
		}
		if err := tx.Commit(ctx); err != nil {
			return Follow{}, false, err
		}
		return f, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return f, false, err
	}
	err = scanFollow(s.pool.QueryRow(ctx,
		`SELECT `+followCols+` FROM user_follows WHERE follower_id = $1 AND followee_id = $2`,
		followerID, followeeID,
	), &f)
	return f, false, err
}

// Unfollow removes followerID's follow or pending request of followeeID;
// removing none is not an error.
func (s *UserFollowStore) Unfollow(ctx context.Context, followerID, followeeID string) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM user_follows WHERE follower_id = $1 AND followee_id = $2`,
		followerID, followeeID,
	)
	return err
}

// Accept activates a pending request addressed to followeeID, or returns
// pgx.ErrNoRows when there is no such pending request.
func (s *UserFollowStore) Accept(ctx context.Context, followeeID, requestID string) (Follow, error) {
	var f Follow
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return f, err
	}
	defer tx.Rollback(ctx)
	if err := scanFollow(tx.QueryRow(ctx,
		`UPDATE user_follows SET status = 'active', accepted_at = now()
		 WHERE id = $2 AND followee_id = $1 AND status = 'pending'
		 RETURNING `+followCols,
		followeeID, requestID,
	), &f); err != nil {
		return Follow{}, err
	}
	if err := EnqueueNotification(ctx, tx, f.FollowerID, f.FolloweeID, NotificationFollowAccepted, map[string]string{"follow_id": f.ID}); err != nil {
		return Follow{}, err
	}
	return f, tx.Commit(ctx)
}

// Decline deletes a pending request addressed to followeeID, or returns
// pgx.ErrNoRows when there is no such pending request.
func (s *UserFollowStore) Decline(ctx context.Context, followeeID, requestID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM user_follows WHERE id = $2 AND followee_id = $1 AND status = 'pending'`,
		followeeID, requestID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// IncomingRequests lists the pending requests addressed to userID, newest
// first, leaving out suspended requesters.
func (s *UserFollowStore) IncomingRequests(ctx context.Context, userID string) ([]FollowRequest, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT f.id, f.created_at, `+publicProfileCols+`
		 FROM user_follows f
		 JOIN user_profiles p ON p.id = f.follower_id
		 WHERE f.followee_id = $1 AND f.status = 'pending' AND `+visibleToViewer+`
		 ORDER BY f.created_at DESC, f.id`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	requests := []FollowRequest{}
	for rows.Next() {
		var req FollowRequest
		p := &req.User
		if err := rows.Scan(&req.ID, &req.CreatedAt, &p.ID, &p.Handle, &p.DisplayName, &p.Bio, &p.FollowApproval,
			&p.AvatarUpdatedAt, &p.FollowerCount, &p.FollowingCount, &p.FollowStatus); err != nil {
			return nil, err
		}
		requests = append(requests, req)
	}
	return requests, rows.Err()
}

// Followers pages through the profiles actively following userID, most
// recently accepted first, as viewerID sees them, with the total.
func (s *UserFollowStore) Followers(ctx context.Context, viewerID, userID string, limit, offset int) ([]PublicProfile, int, error) {
	return s.list(ctx, viewerID, userID, "followee_id", "follower_id", limit, offset)
}

// Following pages through the profiles userID actively follows, most
// recently accepted first, as viewerID sees them, with the total.
func (s *UserFollowStore) Following(ctx context.Context, viewerID, userID string, limit, offset int) ([]PublicProfile, int, error) {
	return s.list(ctx, viewerID, userID, "follower_id", "followee_id", limit, offset)
}

// list pages through the profiles on the other side (listed) of userID's
// active follows (owner column). userID's own profile must be visible to the
// viewer (else pgx.ErrNoRows), and its lists open to them (else
// ErrFollowListsPrivate). Listed profiles the viewer could not see are left
// out of both the page and the total.
func (s *UserFollowStore) list(ctx context.Context, viewerID, userID, owner, listed string, limit, offset int) ([]PublicProfile, int, error) {
	var open bool
	if err := s.pool.QueryRow(ctx,
		`SELECT p.id = $1 OR NOT p.follow_approval
		     OR EXISTS (SELECT 1 FROM user_follows f
		                WHERE f.follower_id = $1 AND f.followee_id = p.id AND f.status = 'active')
		 FROM user_profiles p
		 WHERE p.id = $2 AND `+visibleToViewer,
		viewerID, userID,
	).Scan(&open); err != nil {
		return nil, 0, err
	}
	if !open {
		return nil, 0, ErrFollowListsPrivate
	}

	from := ` FROM user_follows f
		 JOIN user_profiles p ON p.id = f.` + listed + `
		 WHERE f.` + owner + ` = $2 AND f.status = 'active' AND ` + visibleToViewer

	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*)`+from, viewerID, userID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+publicProfileCols+from+`
		 ORDER BY f.accepted_at DESC, p.id
		 LIMIT $3 OFFSET $4`,
		viewerID, userID, limit, offset,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	profiles := []PublicProfile{}
	for rows.Next() {
		var p PublicProfile
		if err := scanPublicProfile(rows, &p); err != nil {
			return nil, 0, err
		}
		profiles = append(profiles, p)
	}
	return profiles, total, rows.Err()
}
