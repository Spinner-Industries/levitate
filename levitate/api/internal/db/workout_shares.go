package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrShareNotConnected is returned by WorkoutShareStore.Create unless the two
// users actively follow each other (ADR 064).
var ErrShareNotConnected = errors.New("workouts can only be sent to people who follow you and whom you follow")

// ShareMessageMaxLen caps a workout share's message, in characters.
const ShareMessageMaxLen = 500

// WorkoutShare is a workout one user sent another (ADR 060). From is the
// sender as the recipient sees them. CanSend is whether the viewer may send
// the workout: it is their own and its origin is neither shared (ADR 064)
// nor together (ADR 063).
type WorkoutShare struct {
	ID            string     `json:"id"`
	WorkoutID     string     `json:"workout_id"`
	WorkoutName   string     `json:"workout_name"`
	ExerciseCount int        `json:"exercise_count"`
	ToUserID      string     `json:"to_user_id"`
	Message       *string    `json:"message"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"created_at"`
	From          PostAuthor `json:"from"`
	CanSend       bool       `json:"can_send"`
}

const shareCols = `s.id, s.workout_id, w.name, (SELECT count(*)::int FROM workout_exercises we WHERE we.workout_id = w.id),
	s.to_user_id, s.message, s.status, s.created_at,
	p.id, p.handle, p.display_name, (SELECT a.updated_at FROM user_avatars a WHERE a.user_id = p.id),
	w.created_by, w.origin`

const shareFrom = ` FROM workout_shares s
	JOIN workouts w ON w.id = s.workout_id
	JOIN user_profiles p ON p.id = s.from_user_id`

func scanShare(row pgx.Row, sh *WorkoutShare, viewerID string) error {
	f := &sh.From
	var createdBy *string
	var origin string
	if err := row.Scan(&sh.ID, &sh.WorkoutID, &sh.WorkoutName, &sh.ExerciseCount,
		&sh.ToUserID, &sh.Message, &sh.Status, &sh.CreatedAt,
		&f.ID, &f.Handle, &f.DisplayName, &f.AvatarUpdatedAt,
		&createdBy, &origin); err != nil {
		return err
	}
	sh.CanSend = createdBy != nil && *createdBy == viewerID && PassOnRefused(origin) == nil
	return nil
}

type WorkoutShareStore struct {
	pool     *pgxpool.Pool
	workouts *WorkoutStore
}

func NewWorkoutShareStore(pool *pgxpool.Pool) *WorkoutShareStore {
	return &WorkoutShareStore{pool: pool, workouts: NewWorkoutStore(pool)}
}

// Create sends workoutID from fromID to toID with message (nil for none). The
// caller has checked fromID may see the workout. Sending the same workout to
// the same person while it is still pending returns that share with created
// false. A recipient who does not exist, is suspended, or is on either side
// of a block with the sender is pgx.ErrNoRows; one who does not actively
// follow the sender and is followed back is ErrShareNotConnected.
func (s *WorkoutShareStore) Create(ctx context.Context, fromID, toID, workoutID string, message *string) (WorkoutShare, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return WorkoutShare{}, false, err
	}
	defer tx.Rollback(ctx)
	var id string
	err = tx.QueryRow(ctx,
		`INSERT INTO workout_shares (workout_id, from_user_id, to_user_id, message)
		 SELECT $3::uuid, $1::uuid, p.id, $4::text
		 FROM user_profiles p
		 WHERE p.id = $2 AND p.id <> $1 AND `+visibleToViewer+`
		   AND EXISTS (SELECT 1 FROM user_follows f
		               WHERE f.status = 'active' AND f.follower_id = $1 AND f.followee_id = p.id)
		   AND EXISTS (SELECT 1 FROM user_follows f
		               WHERE f.status = 'active' AND f.follower_id = p.id AND f.followee_id = $1)
		 ON CONFLICT (workout_id, from_user_id, to_user_id) WHERE status = 'pending' DO NOTHING
		 RETURNING id`,
		fromID, toID, workoutID, message,
	).Scan(&id)
	created := err == nil
	if created {
		if err = EnqueueNotification(ctx, tx, toID, fromID, NotificationWorkoutShare, map[string]string{"share_id": id}); err == nil {
			err = tx.Commit(ctx)
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		err = s.pool.QueryRow(ctx,
			`SELECT id FROM workout_shares
			 WHERE workout_id = $3 AND from_user_id = $1 AND to_user_id = $2 AND status = 'pending'`,
			fromID, toID, workoutID,
		).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			var visible bool
			if verr := s.pool.QueryRow(ctx,
				`SELECT true FROM user_profiles p WHERE p.id = $2 AND p.id <> $1 AND `+visibleToViewer,
				fromID, toID,
			).Scan(&visible); verr == nil {
				err = ErrShareNotConnected
			} else if !errors.Is(verr, pgx.ErrNoRows) {
				err = verr
			}
		}
	}
	if err != nil {
		return WorkoutShare{}, false, err
	}
	var share WorkoutShare
	err = scanShare(s.pool.QueryRow(ctx, `SELECT `+shareCols+shareFrom+` WHERE s.id = $1`, id), &share, fromID)
	return share, created, err
}

// Inbox lists the shares pending for userID, newest first, leaving out
// deleted workouts and senders who are suspended or on either side of a
// block with userID.
func (s *WorkoutShareStore) Inbox(ctx context.Context, userID string) ([]WorkoutShare, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+shareCols+shareFrom+`
		 WHERE s.to_user_id = $1 AND s.status = 'pending' AND w.deleted_at IS NULL AND `+visibleToViewer+`
		 ORDER BY s.created_at DESC, s.id DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	shares := []WorkoutShare{}
	for rows.Next() {
		var share WorkoutShare
		if err := scanShare(rows, &share, userID); err != nil {
			return nil, err
		}
		shares = append(shares, share)
	}
	return shares, rows.Err()
}

// Accept copies the workout of a share pending for userID into their
// routines, as Clone does but keeping the workout's name when it is free,
// and marks the share accepted in the same transaction, so a share is copied
// at most once. A share that is not pending for userID, from a sender hidden
// from them, or whose workout is gone is pgx.ErrNoRows; a name userID already
// uses twice over is ErrDuplicateName and leaves the share pending.
func (s *WorkoutShareStore) Accept(ctx context.Context, userID, shareID string) (WorkoutDetail, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return WorkoutDetail{}, err
	}
	defer tx.Rollback(ctx)

	var workoutID string
	if err := tx.QueryRow(ctx,
		`UPDATE workout_shares s SET status = 'accepted', responded_at = now()
		 FROM user_profiles p
		 WHERE s.id = $2 AND s.to_user_id = $1 AND s.status = 'pending'
		   AND p.id = s.from_user_id AND `+visibleToViewer+`
		 RETURNING s.workout_id`,
		userID, shareID,
	).Scan(&workoutID); err != nil {
		return WorkoutDetail{}, err
	}
	w, _, err := s.workouts.cloneInTx(ctx, tx, workoutID, userID, false, true, OriginShared)
	if err != nil {
		return WorkoutDetail{}, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE workout_shares SET accepted_workout_id = $2 WHERE id = $1`,
		shareID, w.ID,
	); err != nil {
		return WorkoutDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return WorkoutDetail{}, err
	}
	return s.workouts.GetWithExercises(ctx, w.ID, userID)
}

// Dismiss marks a share pending for userID dismissed, or returns
// pgx.ErrNoRows when userID has no such pending share.
func (s *WorkoutShareStore) Dismiss(ctx context.Context, userID, shareID string) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE workout_shares SET status = 'dismissed', responded_at = now()
		 WHERE id = $2 AND to_user_id = $1 AND status = 'pending'`,
		userID, shareID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
