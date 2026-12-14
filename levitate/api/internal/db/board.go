package db

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrInvalidBoardTZ rejects a board time zone Postgres does not name.
var ErrInvalidBoardTZ = errors.New("tz must be an IANA time zone name")

// WeeklyBoard is the friends-only weekly board (ADR 060): the viewer and the
// mutual follows who have joined it, this week from Monday 00:00 in TZ.
// Entries are empty while the viewer has not joined.
type WeeklyBoard struct {
	WeekStart string       `json:"week_start"`
	TZ        string       `json:"tz"`
	OptedIn   bool         `json:"opted_in"`
	Entries   []BoardEntry `json:"entries"`
}

// BoardEntry is one member's week. Sessions and volume are this week's logs,
// volume totalled as the workout-log list totals it; StreakWeeks is the
// streak the streak badge measures (ADR 052), in UTC weeks.
type BoardEntry struct {
	UserID          string     `json:"user_id"`
	Handle          *string    `json:"handle"`
	DisplayName     *string    `json:"display_name"`
	AvatarUpdatedAt *time.Time `json:"avatar_updated_at"`
	Sessions        int        `json:"sessions"`
	VolumeLb        float64    `json:"volume_lb"`
	VolumeKg        float64    `json:"volume_kg"`
	StreakWeeks     int        `json:"streak_weeks"`
}

type BoardStore struct {
	pool *pgxpool.Pool
}

func NewBoardStore(pool *pgxpool.Pool) *BoardStore {
	return &BoardStore{pool: pool}
}

// OptedIn reports whether userID has joined the board; without a profile,
// they have not.
func (s *BoardStore) OptedIn(ctx context.Context, userID string) (bool, error) {
	var optedIn bool
	err := s.pool.QueryRow(ctx, `SELECT board_opt_in FROM user_profiles WHERE id = $1`, userID).Scan(&optedIn)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return optedIn, err
}

// Weekly returns viewerID's board for the week holding now in tz, ranked by
// sessions, then volume, then streak. Members are those who have joined:
// the viewer, and each user who follows the viewer and is followed back,
// both actively, and whom GetPublic would show the viewer. A tz Postgres does
// not name is ErrInvalidBoardTZ.
func (s *BoardStore) Weekly(ctx context.Context, viewerID, tz string) (WeeklyBoard, error) {
	board := WeeklyBoard{TZ: tz, Entries: []BoardEntry{}}
	var start, end time.Time
	err := s.pool.QueryRow(ctx,
		`SELECT w::date::text, w AT TIME ZONE name, (w + interval '1 week') AT TIME ZONE name
		 FROM (SELECT name, date_trunc('week', now() AT TIME ZONE name) AS w FROM pg_timezone_names WHERE name = $1) t`,
		tz,
	).Scan(&board.WeekStart, &start, &end)
	if errors.Is(err, pgx.ErrNoRows) {
		return board, ErrInvalidBoardTZ
	}
	if err != nil {
		return board, err
	}
	if board.OptedIn, err = s.OptedIn(ctx, viewerID); err != nil || !board.OptedIn {
		return board, err
	}

	rows, err := s.pool.Query(ctx,
		`SELECT p.id, p.handle, p.display_name, (SELECT a.updated_at FROM user_avatars a WHERE a.user_id = p.id),
		        w.sessions, w.volume_lb, w.volume_kg
		 FROM user_profiles p
		 CROSS JOIN LATERAL (
		     SELECT COUNT(DISTINCT wl.id)::int AS sessions, `+logVolumeLbSQL+` AS volume_lb, `+logVolumeKgSQL+` AS volume_kg
		     FROM workout_logs wl LEFT JOIN set_logs sl ON sl.workout_log_id = wl.id
		     WHERE wl.created_by = p.id AND wl.date >= $2 AND wl.date < $3
		 ) w
		 WHERE p.board_opt_in
		   AND (p.id = $1 OR (`+visibleToViewer+`
		        AND EXISTS (SELECT 1 FROM user_follows f WHERE f.follower_id = $1 AND f.followee_id = p.id AND f.status = 'active')
		        AND EXISTS (SELECT 1 FROM user_follows f WHERE f.follower_id = p.id AND f.followee_id = $1 AND f.status = 'active')))`,
		viewerID, start, end,
	)
	if err != nil {
		return board, err
	}
	board.Entries, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (BoardEntry, error) {
		var e BoardEntry
		err := row.Scan(&e.UserID, &e.Handle, &e.DisplayName, &e.AvatarUpdatedAt, &e.Sessions, &e.VolumeLb, &e.VolumeKg)
		return e, err
	})
	if err != nil {
		return board, err
	}
	for i := range board.Entries {
		if board.Entries[i].StreakWeeks, err = currentStreakWeeks(ctx, s.pool, board.Entries[i].UserID); err != nil {
			return board, err
		}
	}
	sort.SliceStable(board.Entries, func(i, j int) bool {
		a, b := board.Entries[i], board.Entries[j]
		if a.Sessions != b.Sessions {
			return a.Sessions > b.Sessions
		}
		if a.VolumeKg != b.VolumeKg {
			return a.VolumeKg > b.VolumeKg
		}
		if a.StreakWeeks != b.StreakWeeks {
			return a.StreakWeeks > b.StreakWeeks
		}
		return a.UserID < b.UserID
	})
	return board, nil
}
