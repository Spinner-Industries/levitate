package db

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrInvalidPostCursor rejects a feed cursor the store did not issue.
var ErrInvalidPostCursor = errors.New("invalid cursor")

// CaptionMaxLen caps an activity post's caption, in characters.
const CaptionMaxLen = 500

// ActivityPost shares one workout log with the author's followers (ADR 060).
// Its summary is computed from the log each time it is read.
type ActivityPost struct {
	ID           string  `json:"id"`
	WorkoutLogID string  `json:"workout_log_id"`
	Caption      *string `json:"caption"`
	// Private posts exist only for their share-card link (#2568): no one
	// but the author sees them in the app, and they are in no feed.
	Private   bool        `json:"private"`
	CreatedAt time.Time   `json:"created_at"`
	Author    PostAuthor  `json:"author"`
	Summary   PostSummary `json:"summary"`
	// Reactions and comments by users the viewer can see, and the viewer's
	// own reaction kind (nil for none).
	ReactionCount  int     `json:"reaction_count"`
	CommentCount   int     `json:"comment_count"`
	ViewerReaction *string `json:"viewer_reaction"`
	// TrainedWith is everyone else who saved a log from the same together
	// session (ADR 063) whom the viewer can see; never null.
	TrainedWith []PostAuthor `json:"trained_with"`
}

type PostAuthor struct {
	ID              string     `json:"id"`
	Handle          *string    `json:"handle"`
	DisplayName     *string    `json:"display_name"`
	AvatarUpdatedAt *time.Time `json:"avatar_updated_at"`
}

// PostSummary is the log's session at a glance. Volume is totalled as the
// workout-log list totals it; Records are what the log set (SetByLog);
// MuscleGroups are the primary muscle groups of the movements logged, and
// MuscleRegions those muscles' body regions, which the app's muscle map draws.
type PostSummary struct {
	WorkoutName     string      `json:"workout_name"`
	Date            time.Time   `json:"date"`
	DurationSeconds int         `json:"duration_seconds"`
	SetCount        int         `json:"set_count"`
	VolumeLb        float64     `json:"volume_lb"`
	VolumeKg        float64     `json:"volume_kg"`
	Records         []LogRecord `json:"records"`
	MuscleGroups    []string    `json:"muscle_groups"`
	MuscleRegions   []string    `json:"muscle_regions"`
}

type PostPage struct {
	Posts      []ActivityPost `json:"posts"`
	NextCursor *string        `json:"next_cursor"`
}

// postCursor is the sort key of the last post on a page.
type postCursor struct {
	CreatedAt time.Time `json:"c"`
	ID        string    `json:"i"`
}

// postVisibleToViewer lets the viewer ($1) see a post (ap) by the author
// aliased p: their own, or one that is not private by a visible author whose
// activity is for followers and whom the viewer actively follows.
const postVisibleToViewer = `(p.id = $1 OR (NOT ap.is_private AND ` + visibleToViewer + `
	AND p.activity_visibility = 'followers'
	AND EXISTS (SELECT 1 FROM user_follows vf
	            WHERE vf.follower_id = $1 AND vf.followee_id = p.id AND vf.status = 'active')))`

// countedForViewer keeps a reaction or comment by the profile aliased u when
// it is not suspended and no block stands between it and the viewer ($1).
const countedForViewer = `u.suspended_at IS NULL
	AND NOT EXISTS (
		SELECT 1 FROM user_blocks b
		WHERE (b.blocker_user_id = $1 AND b.blocked_user_id = u.id)
		   OR (b.blocker_user_id = u.id AND b.blocked_user_id = $1))`

const postCols = `ap.id, ap.workout_log_id, ap.caption, ap.is_private, ap.created_at,
	p.id, p.handle, p.display_name, (SELECT a.updated_at FROM user_avatars a WHERE a.user_id = p.id),
	` + postWorkoutName + `,
	wl.date, wl.duration_seconds, v.set_count, v.volume_lb, v.volume_kg,
	COALESCE((SELECT array_agg(DISTINCT mu.muscle_group ORDER BY mu.muscle_group)` + postMusclesFrom + `
	          AND mu.muscle_group <> ''), ARRAY[]::text[]),
	COALESCE((SELECT array_agg(DISTINCT mu.body_region ORDER BY mu.body_region)` + postMusclesFrom + `
	          AND mu.body_region IS NOT NULL), ARRAY[]::text[]),
	(SELECT count(*)::int FROM activity_post_reactions r JOIN user_profiles u ON u.id = r.user_id
	  WHERE r.post_id = ap.id AND ` + countedForViewer + `),
	(SELECT count(*)::int FROM activity_post_comments c JOIN user_profiles u ON u.id = c.user_id
	  WHERE c.post_id = ap.id AND ` + countedForViewer + `),
	(SELECT r.kind FROM activity_post_reactions r WHERE r.post_id = ap.id AND r.user_id = $1)`

// postWorkoutName names a post's log (wl) as the workout-log list does.
const postWorkoutName = `CASE WHEN wl.workout_id IS NULL THEN 'Free Form' ELSE COALESCE(w.name, 'Deleted Workout') END`

// postMusclesFrom joins the primary muscles (mu) of the movements a post's
// log (wl) performed.
const postMusclesFrom = `
	          FROM set_logs sl
	          LEFT JOIN workout_exercises we ON we.id = sl.exercise_id
	          LEFT JOIN exercises ce ON ce.id = sl.chosen_exercise_id
	          JOIN movement_muscles mm ON mm.movement_id = COALESCE(ce.movement_id, we.movement_id) AND mm.is_primary
	          JOIN muscles mu ON mu.id = mm.muscle_id
	          WHERE sl.workout_log_id = wl.id`

const postFrom = ` FROM activity_posts ap
	JOIN user_profiles p ON p.id = ap.user_id
	JOIN workout_logs wl ON wl.id = ap.workout_log_id
	LEFT JOIN workouts w ON w.id = wl.workout_id
	CROSS JOIN LATERAL (
	    SELECT COUNT(sl.id)::int AS set_count, ` + logVolumeLbSQL + ` AS volume_lb, ` + logVolumeKgSQL + ` AS volume_kg
	    FROM set_logs sl WHERE sl.workout_log_id = wl.id
	) v`

func scanPost(row pgx.Row, p *ActivityPost) error {
	a, sm := &p.Author, &p.Summary
	return row.Scan(&p.ID, &p.WorkoutLogID, &p.Caption, &p.Private, &p.CreatedAt,
		&a.ID, &a.Handle, &a.DisplayName, &a.AvatarUpdatedAt,
		&sm.WorkoutName, &sm.Date, &sm.DurationSeconds, &sm.SetCount, &sm.VolumeLb, &sm.VolumeKg, &sm.MuscleGroups, &sm.MuscleRegions,
		&p.ReactionCount, &p.CommentCount, &p.ViewerReaction)
}

type ActivityPostStore struct {
	pool    *pgxpool.Pool
	records *PersonalRecordStore
}

func NewActivityPostStore(pool *pgxpool.Pool) *ActivityPostStore {
	return &ActivityPostStore{pool: pool, records: NewPersonalRecordStore(pool)}
}

// Create posts userID's workout log logID with caption (nil for none),
// private when private is true. Posting a log again returns its existing post
// with created false; posting a private post's log not privately makes it
// public, dated now, with caption if one is given. A log that does not exist
// or is not userID's is pgx.ErrNoRows.
func (s *ActivityPostStore) Create(ctx context.Context, userID, logID string, caption *string, private bool) (ActivityPost, bool, error) {
	var id string
	err := s.pool.QueryRow(ctx,
		`INSERT INTO activity_posts (user_id, workout_log_id, caption, is_private)
		 SELECT $1::uuid, wl.id, $3::text, $4 FROM workout_logs wl WHERE wl.id = $2 AND wl.created_by = $1
		 ON CONFLICT (workout_log_id) DO NOTHING
		 RETURNING id`,
		userID, logID, caption, private,
	).Scan(&id)
	created := err == nil
	if errors.Is(err, pgx.ErrNoRows) {
		err = s.pool.QueryRow(ctx,
			`UPDATE activity_posts
			 SET is_private = is_private AND $4,
			     caption    = CASE WHEN is_private AND NOT $4 THEN COALESCE($3::text, caption) ELSE caption END,
			     created_at = CASE WHEN is_private AND NOT $4 THEN now() ELSE created_at END
			 WHERE workout_log_id = $2 AND user_id = $1
			 RETURNING id`,
			userID, logID, caption, private,
		).Scan(&id)
	}
	if err != nil {
		return ActivityPost{}, false, err
	}
	post, err := s.Get(ctx, userID, id)
	return post, created, err
}

// Delete removes userID's own post, or returns pgx.ErrNoRows when userID has
// no post with that id.
func (s *ActivityPostStore) Delete(ctx context.Context, userID, postID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM activity_posts WHERE id = $2 AND user_id = $1`,
		userID, postID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// Get returns a post as viewerID sees it, or pgx.ErrNoRows when it does not
// exist or viewerID may not see it.
func (s *ActivityPostStore) Get(ctx context.Context, viewerID, postID string) (ActivityPost, error) {
	var post ActivityPost
	if err := scanPost(s.pool.QueryRow(ctx,
		`SELECT `+postCols+postFrom+`
		 WHERE ap.id = $2 AND `+postVisibleToViewer,
		viewerID, postID,
	), &post); err != nil {
		return ActivityPost{}, err
	}
	posts := []ActivityPost{post}
	if err := s.addRecords(ctx, posts); err != nil {
		return ActivityPost{}, err
	}
	if err := s.addTrainedWith(ctx, viewerID, posts); err != nil {
		return ActivityPost{}, err
	}
	return posts[0], nil
}

// Feed pages through the posts viewerID sees from themself and everyone they
// actively follow, newest first.
func (s *ActivityPostStore) Feed(ctx context.Context, viewerID, cursor string, limit int) (PostPage, error) {
	return s.page(ctx,
		`(ap.user_id = $2::uuid OR ap.user_id IN (
		     SELECT f.followee_id FROM user_follows f WHERE f.follower_id = $2::uuid AND f.status = 'active'))`,
		viewerID, viewerID, cursor, limit)
}

// ByUser pages through userID's posts that viewerID sees, newest first. A
// user who does not exist, is suspended, or is on either side of a block
// with viewerID is pgx.ErrNoRows; one whose posts the viewer may not see is
// an empty page.
func (s *ActivityPostStore) ByUser(ctx context.Context, viewerID, userID, cursor string, limit int) (PostPage, error) {
	var exists bool
	if err := s.pool.QueryRow(ctx,
		`SELECT true FROM user_profiles p WHERE p.id = $2 AND (p.id = $1 OR `+visibleToViewer+`)`,
		viewerID, userID,
	).Scan(&exists); err != nil {
		return PostPage{}, err
	}
	return s.page(ctx, `ap.user_id = $2`, viewerID, userID, cursor, limit)
}

// page lists the posts matching where that the viewer ($1) sees, after
// cursor, limit at a time. where must use arg ($2), or Postgres cannot type it.
func (s *ActivityPostStore) page(ctx context.Context, where, viewerID, arg, cursor string, limit int) (PostPage, error) {
	var afterAt *time.Time
	var afterID *string
	if cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil {
			return PostPage{}, ErrInvalidPostCursor
		}
		var after postCursor
		if err := json.Unmarshal(raw, &after); err != nil || after.CreatedAt.IsZero() || uuid.Validate(after.ID) != nil {
			return PostPage{}, ErrInvalidPostCursor
		}
		afterAt, afterID = &after.CreatedAt, &after.ID
	}

	rows, err := s.pool.Query(ctx,
		`SELECT `+postCols+postFrom+`
		 WHERE `+where+` AND NOT ap.is_private AND `+postVisibleToViewer+`
		   AND ($3::timestamptz IS NULL OR (ap.created_at, ap.id) < ($3::timestamptz, $4::uuid))
		 ORDER BY ap.created_at DESC, ap.id DESC
		 LIMIT $5`,
		viewerID, arg, afterAt, afterID, limit+1,
	)
	if err != nil {
		return PostPage{}, err
	}
	defer rows.Close()
	page := PostPage{Posts: []ActivityPost{}}
	for rows.Next() {
		var post ActivityPost
		if err := scanPost(rows, &post); err != nil {
			return PostPage{}, err
		}
		page.Posts = append(page.Posts, post)
	}
	if err := rows.Err(); err != nil {
		return PostPage{}, err
	}
	rows.Close()

	if len(page.Posts) > limit {
		page.Posts = page.Posts[:limit]
		last := page.Posts[limit-1]
		raw, _ := json.Marshal(postCursor{CreatedAt: last.CreatedAt, ID: last.ID})
		next := base64.RawURLEncoding.EncodeToString(raw)
		page.NextCursor = &next
	}
	if err := s.addRecords(ctx, page.Posts); err != nil {
		return PostPage{}, err
	}
	if err := s.addTrainedWith(ctx, viewerID, page.Posts); err != nil {
		return PostPage{}, err
	}
	return page, nil
}

// addRecords fills in each post's summary records.
func (s *ActivityPostStore) addRecords(ctx context.Context, posts []ActivityPost) error {
	for i := range posts {
		records, err := s.records.SetByLog(ctx, posts[i].Author.ID, posts[i].WorkoutLogID)
		if err != nil {
			return err
		}
		posts[i].Summary.Records = records
	}
	return nil
}

// trainedWithSQL lists, per post in $2, the other people who saved a log
// from the same together session as the post's log, earliest first, leaving
// out anyone suspended or on either side of a block with $1.
const trainedWithSQL = `SELECT ap.id, p.id, p.handle, p.display_name,
	        (SELECT a.updated_at FROM user_avatars a WHERE a.user_id = p.id)
	 FROM activity_posts ap
	 JOIN workout_logs wl ON wl.id = ap.workout_log_id
	 JOIN workout_logs ol ON ol.together_session_id = wl.together_session_id AND ol.created_by <> wl.created_by
	 JOIN user_profiles p ON p.id = ol.created_by
	 WHERE ap.id = ANY($2::uuid[]) AND ` + visibleToViewer + `
	 GROUP BY ap.id, p.id
	 ORDER BY ap.id, min(ol.created_at), p.id`

// addTrainedWith fills in each post's trained_with as viewerID sees it.
func (s *ActivityPostStore) addTrainedWith(ctx context.Context, viewerID string, posts []ActivityPost) error {
	ids := make([]string, len(posts))
	index := make(map[string]int, len(posts))
	for i := range posts {
		posts[i].TrainedWith = []PostAuthor{}
		ids[i] = posts[i].ID
		index[posts[i].ID] = i
	}
	if len(posts) == 0 {
		return nil
	}
	rows, err := s.pool.Query(ctx, trainedWithSQL, viewerID, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var postID string
		var a PostAuthor
		if err := rows.Scan(&postID, &a.ID, &a.Handle, &a.DisplayName, &a.AvatarUpdatedAt); err != nil {
			return err
		}
		posts[index[postID]].TrainedWith = append(posts[index[postID]].TrainedWith, a)
	}
	return rows.Err()
}

// PublicPost is what anyone may see of a post whose author has public cards
// on: the share-card page (/w/<id>) renders it.
type PublicPost struct {
	ID              string    `json:"id"`
	Handle          *string   `json:"handle"`
	DisplayName     *string   `json:"display_name"`
	WorkoutName     string    `json:"workout_name"`
	Date            time.Time `json:"date"`
	DurationSeconds int       `json:"duration_seconds"`
	VolumeLb        float64   `json:"volume_lb"`
	VolumeKg        float64   `json:"volume_kg"`
	// TrainedWith is the display names of the others who saved a log from
	// the same together session, as the author sees them; people without a
	// display name or without public_cards on are left out. Never null.
	TrainedWith []string `json:"trained_with"`
}

// Public returns a post's public summary, or pgx.ErrNoRows when it does not
// exist, its author is suspended, or its author's public_cards is off.
func (s *ActivityPostStore) Public(ctx context.Context, postID string) (PublicPost, error) {
	var pp PublicPost
	var authorID string
	err := s.pool.QueryRow(ctx,
		`SELECT ap.id, p.handle, p.display_name,
		        `+postWorkoutName+`,
		        wl.date, wl.duration_seconds, v.volume_lb, v.volume_kg, p.id`+postFrom+`
		 WHERE ap.id = $1 AND p.public_cards AND p.suspended_at IS NULL`,
		postID,
	).Scan(&pp.ID, &pp.Handle, &pp.DisplayName, &pp.WorkoutName, &pp.Date, &pp.DurationSeconds, &pp.VolumeLb, &pp.VolumeKg, &authorID)
	if err != nil {
		return PublicPost{}, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT t.display_name FROM (`+trainedWithSQL+`) t(post_id, id, handle, display_name, avatar_updated_at)
		 WHERE t.display_name IS NOT NULL AND t.display_name <> ''
		   AND EXISTS (SELECT 1 FROM user_profiles tp
		               WHERE tp.id = t.id AND tp.public_cards AND tp.suspended_at IS NULL)`,
		authorID, []string{pp.ID},
	)
	if err != nil {
		return PublicPost{}, err
	}
	pp.TrainedWith, err = pgx.CollectRows(rows, pgx.RowTo[string])
	if pp.TrainedWith == nil {
		pp.TrainedWith = []string{}
	}
	return pp, err
}
