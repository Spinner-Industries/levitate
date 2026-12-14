package db

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UserBlockStore struct {
	pool *pgxpool.Pool
}

func NewUserBlockStore(pool *pgxpool.Pool) *UserBlockStore {
	return &UserBlockStore{pool: pool}
}

func (s *UserBlockStore) Block(ctx context.Context, blockerUserID, blockedUserID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx,
		`INSERT INTO user_blocks (blocker_user_id, blocked_user_id)
		 VALUES ($1, $2)
		 ON CONFLICT (blocker_user_id, blocked_user_id) DO NOTHING`,
		blockerUserID, blockedUserID,
	)
	if err != nil {
		return err
	}

	// One block is a person's own choice, not a report; the admins hear of
	// an account once more than one person has blocked it (#3403).
	if tag.RowsAffected() == 1 {
		var blockCount int
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM user_blocks WHERE blocked_user_id = $1`, blockedUserID,
		).Scan(&blockCount); err != nil {
			return err
		}
		if blockCount > 1 {
			if err := EnqueueAdminNotification(ctx, tx, blockerUserID, NotificationUserBlocked, map[string]string{
				"blocked_user_id": blockedUserID,
				"block_count":     strconv.Itoa(blockCount),
			}); err != nil {
				return err
			}
		}
	}

	if _, err := tx.Exec(ctx,
		`UPDATE coach_client_relationships
		 SET status = 'removed', updated_at = now()
		 WHERE (coach_user_id = $1 AND client_user_id = $2)
		    OR (coach_user_id = $2 AND client_user_id = $1)`,
		blockerUserID, blockedUserID,
	); err != nil {
		return err
	}

	// A block severs follows and follow requests both ways (ADR 060).
	if _, err := tx.Exec(ctx,
		`DELETE FROM user_follows
		 WHERE (follower_id = $1 AND followee_id = $2)
		    OR (follower_id = $2 AND followee_id = $1)`,
		blockerUserID, blockedUserID,
	); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

type UserBlock struct {
	BlockerUserID string    `json:"blocker_user_id"`
	CreatedAt     time.Time `json:"created_at"`
}

// BlockedAccount is an account and the blocks against it, newest first.
type BlockedAccount struct {
	UserID     string      `json:"user_id"`
	BlockCount int         `json:"block_count"`
	Blocks     []UserBlock `json:"blocks"`
}

// ListBlockedForReview lists the accounts the admin queue shows blocks for:
// those blocked by more than one person, and those with an open report. The
// most recently blocked come first.
func (s *UserBlockStore) ListBlockedForReview(ctx context.Context) ([]BlockedAccount, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT b.blocked_user_id, count(*),
		        json_agg(json_build_object('blocker_user_id', b.blocker_user_id, 'created_at', b.created_at)
		                 ORDER BY b.created_at DESC)
		 FROM user_blocks b
		 GROUP BY b.blocked_user_id
		 HAVING count(*) > 1
		     OR EXISTS (SELECT 1 FROM user_reports r
		                WHERE r.reported_user_id = b.blocked_user_id AND r.status = 'open')
		 ORDER BY max(b.created_at) DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	accounts := []BlockedAccount{}
	for rows.Next() {
		var a BlockedAccount
		if err := rows.Scan(&a.UserID, &a.BlockCount, &a.Blocks); err != nil {
			return nil, err
		}
		accounts = append(accounts, a)
	}
	return accounts, rows.Err()
}

// BlockedUser is one of the caller's blocks with the blocked user's profile.
type BlockedUser struct {
	CreatedAt time.Time     `json:"created_at"`
	User      PublicProfile `json:"user"`
}

// List returns the profiles blockerUserID has blocked, newest block first.
// Suspended profiles are left out, as they are everywhere else.
func (s *UserBlockStore) List(ctx context.Context, blockerUserID string) ([]BlockedUser, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT b.created_at, `+publicProfileCols+`
		 FROM user_blocks b
		 JOIN user_profiles p ON p.id = b.blocked_user_id
		 WHERE b.blocker_user_id = $1 AND p.suspended_at IS NULL
		 ORDER BY b.created_at DESC, b.id`,
		blockerUserID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	blocks := []BlockedUser{}
	for rows.Next() {
		var b BlockedUser
		p := &b.User
		if err := rows.Scan(&b.CreatedAt, &p.ID, &p.Handle, &p.DisplayName, &p.Bio, &p.FollowApproval,
			&p.AvatarUpdatedAt, &p.FollowerCount, &p.FollowingCount, &p.FollowStatus); err != nil {
			return nil, err
		}
		blocks = append(blocks, b)
	}
	return blocks, rows.Err()
}

// Unblock removes blockerUserID's block of blockedUserID, or returns
// pgx.ErrNoRows when there is none. The follows the block severed stay gone.
func (s *UserBlockStore) Unblock(ctx context.Context, blockerUserID, blockedUserID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM user_blocks WHERE blocker_user_id = $1 AND blocked_user_id = $2`,
		blockerUserID, blockedUserID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
