package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ReactionFistBump is the one reaction kind (ADR 060).
const ReactionFistBump = "fist_bump"

// CommentMaxLen caps a comment's body, in characters.
const CommentMaxLen = 500

// PostComment is a comment on an activity post. CanDelete says whether the
// viewer may delete it: their own comment, or any comment on their post.
type PostComment struct {
	ID        string     `json:"id"`
	PostID    string     `json:"post_id"`
	Body      string     `json:"body"`
	CreatedAt time.Time  `json:"created_at"`
	Author    PostAuthor `json:"author"`
	CanDelete bool       `json:"can_delete"`
}

const commentCols = `c.id, c.post_id, c.body, c.created_at,
	u.id, u.handle, u.display_name, (SELECT a.updated_at FROM user_avatars a WHERE a.user_id = u.id)`

func scanComment(row pgx.Row, c *PostComment) error {
	a := &c.Author
	return row.Scan(&c.ID, &c.PostID, &c.Body, &c.CreatedAt,
		&a.ID, &a.Handle, &a.DisplayName, &a.AvatarUpdatedAt, &c.CanDelete)
}

// visible returns pgx.ErrNoRows unless viewerID may see the post.
func (s *ActivityPostStore) visible(ctx context.Context, viewerID, postID string) error {
	var ok bool
	return s.pool.QueryRow(ctx,
		`SELECT true FROM activity_posts ap JOIN user_profiles p ON p.id = ap.user_id
		 WHERE ap.id = $2 AND `+postVisibleToViewer,
		viewerID, postID,
	).Scan(&ok)
}

// React gives userID's reaction of kind to a post they can see, and returns
// the post as they now see it. A user has one reaction per post: reacting
// again keeps the first, with created false. A post they cannot see is
// pgx.ErrNoRows.
func (s *ActivityPostStore) React(ctx context.Context, userID, postID, kind string) (ActivityPost, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ActivityPost{}, false, err
	}
	defer tx.Rollback(ctx)
	var id string
	err = tx.QueryRow(ctx,
		`INSERT INTO activity_post_reactions (post_id, user_id, kind)
		 SELECT ap.id, $1::uuid, $3::text
		 FROM activity_posts ap JOIN user_profiles p ON p.id = ap.user_id
		 WHERE ap.id = $2 AND `+postVisibleToViewer+`
		 ON CONFLICT (post_id, user_id) DO NOTHING
		 RETURNING post_id`,
		userID, postID, kind,
	).Scan(&id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return ActivityPost{}, false, err
	}
	if err == nil {
		if nerr := s.notifyPostOwner(ctx, tx, userID, postID, NotificationFistBump, map[string]string{"post_id": postID}); nerr != nil {
			return ActivityPost{}, false, nerr
		}
		if cerr := tx.Commit(ctx); cerr != nil {
			return ActivityPost{}, false, cerr
		}
	}
	post, getErr := s.Get(ctx, userID, postID)
	return post, err == nil, getErr
}

// Unreact removes userID's reaction to a post they can see; having none is
// not an error. A post they cannot see is pgx.ErrNoRows.
func (s *ActivityPostStore) Unreact(ctx context.Context, userID, postID string) error {
	if err := s.visible(ctx, userID, postID); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx,
		`DELETE FROM activity_post_reactions WHERE post_id = $2 AND user_id = $1`,
		userID, postID,
	)
	return err
}

// Comments lists a post's comments oldest first as viewerID sees them,
// leaving out suspended commenters and anyone on either side of a block with
// the viewer. A post they cannot see is pgx.ErrNoRows.
func (s *ActivityPostStore) Comments(ctx context.Context, viewerID, postID string) ([]PostComment, error) {
	if err := s.visible(ctx, viewerID, postID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+commentCols+`, c.user_id = $1 OR ap.user_id = $1
		 FROM activity_post_comments c
		 JOIN activity_posts ap ON ap.id = c.post_id
		 JOIN user_profiles u ON u.id = c.user_id
		 WHERE c.post_id = $2 AND `+countedForViewer+`
		 ORDER BY c.created_at, c.id`,
		viewerID, postID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	comments := []PostComment{}
	for rows.Next() {
		var c PostComment
		if err := scanComment(rows, &c); err != nil {
			return nil, err
		}
		comments = append(comments, c)
	}
	return comments, rows.Err()
}

// AddComment adds userID's comment to a post they can see; body must
// already be trimmed and checked. A post they cannot see is pgx.ErrNoRows.
func (s *ActivityPostStore) AddComment(ctx context.Context, userID, postID, body string) (PostComment, error) {
	var c PostComment
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return c, err
	}
	defer tx.Rollback(ctx)
	if err := scanComment(tx.QueryRow(ctx,
		`WITH c AS (
		     INSERT INTO activity_post_comments (post_id, user_id, body)
		     SELECT ap.id, $1::uuid, $3::text
		     FROM activity_posts ap JOIN user_profiles p ON p.id = ap.user_id
		     WHERE ap.id = $2 AND `+postVisibleToViewer+`
		     RETURNING *)
		 SELECT `+commentCols+`, true
		 FROM c JOIN user_profiles u ON u.id = c.user_id`,
		userID, postID, body,
	), &c); err != nil {
		return PostComment{}, err
	}
	if err := s.notifyPostOwner(ctx, tx, userID, postID, NotificationComment,
		map[string]string{"post_id": postID, "comment_id": c.ID}); err != nil {
		return PostComment{}, err
	}
	return c, tx.Commit(ctx)
}

// notifyPostOwner enqueues a notification of kind from actorID to the owner
// of postID, in tx.
func (s *ActivityPostStore) notifyPostOwner(ctx context.Context, tx pgx.Tx, actorID, postID, kind string, data map[string]string) error {
	var ownerID string
	if err := tx.QueryRow(ctx, `SELECT user_id FROM activity_posts WHERE id = $1`, postID).Scan(&ownerID); err != nil {
		return err
	}
	return EnqueueNotification(ctx, tx, ownerID, actorID, kind, data)
}

// DeleteComment deletes a comment userID wrote or one on userID's post, or
// returns pgx.ErrNoRows when there is no such comment.
func (s *ActivityPostStore) DeleteComment(ctx context.Context, userID, commentID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM activity_post_comments c USING activity_posts ap
		 WHERE c.id = $2 AND ap.id = c.post_id AND (c.user_id = $1 OR ap.user_id = $1)`,
		userID, commentID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
