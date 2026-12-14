package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Badge families (ADR 052). A badge is earned once per tier, and per subject
// for movement badges, whose subject is the history_key.
const (
	BadgeWorkouts         = "workouts"
	BadgeStreakWeeks      = "streak_weeks"
	BadgeTonnageKg        = "tonnage_kg"
	BadgeMovementSessions = "movement_sessions"
)

// Tiers per family, ascending. Tonnage thresholds are in kilograms.
var (
	WorkoutsTiers         = []int{10, 25, 50, 100, 250, 500, 1000}
	StreakWeeksTiers      = []int{2, 4, 8, 12, 26, 52}
	TonnageKgTiers        = []int{10_000, 50_000, 100_000, 250_000, 500_000, 1_000_000}
	MovementSessionsTiers = []int{10, 25, 50, 100}
)

// EarnedBadge is one earned tier. SubjectName is the movement's display name
// for movement badges and empty otherwise.
type EarnedBadge struct {
	BadgeKey     string    `json:"badge_key"`
	Subject      string    `json:"subject"`
	SubjectName  string    `json:"subject_name"`
	Tier         int       `json:"tier"`
	EarnedAt     time.Time `json:"earned_at"`
	WorkoutLogID *string   `json:"-"`
}

type BadgeStore struct {
	pool *pgxpool.Pool
}

func NewBadgeStore(pool *pgxpool.Pool) *BadgeStore {
	return &BadgeStore{pool: pool}
}

// streakWeeksCTEs is the streak_weeks history: consecutive UTC weeks (Monday
// start) with a log, one row per week dated by its first log, by
// gaps-and-islands over distinct weeks.
const streakWeeksCTEs = `
		weeks AS (
		    SELECT DISTINCT ON (date_trunc('week', date AT TIME ZONE 'UTC'))
		           date_trunc('week', date AT TIME ZONE 'UTC') AS week, id, date
		    FROM workout_logs WHERE created_by = $1
		    ORDER BY date_trunc('week', date AT TIME ZONE 'UTC'), date, id
		), islands AS (
		    SELECT *, week - row_number() OVER (ORDER BY week) * interval '1 week' AS run
		    FROM weeks
		), base AS (
		    SELECT '' AS subject, '' AS subject_name,
		           (row_number() OVER (PARTITION BY run ORDER BY week))::float8 AS value, date, id
		    FROM islands
		)`

// Each family's history is a chain of CTEs ending in base(subject,
// subject_name, value, date, id): one row per step of the user's ($1) history
// in that family, carrying the running value that tiers are measured against.
// Crossings and progress are both read from it, so they cannot disagree.
var badgeFamilies = []struct {
	badgeKey string
	tiers    []int
	ctes     string
}{
	// The Nth workout log, ordered by (date, id).
	{BadgeWorkouts, WorkoutsTiers, `
		base AS (
		    SELECT '' AS subject, '' AS subject_name,
		           (row_number() OVER (ORDER BY date, id))::float8 AS value, date, id
		    FROM workout_logs WHERE created_by = $1
		)`},
	{BadgeStreakWeeks, StreakWeeksTiers, streakWeeksCTEs},
	// The running kg tonnage per log, both sides summed.
	{BadgeTonnageKg, TonnageKgTiers, `
		per_log AS (
		    SELECT wl.id, wl.date,
		           SUM(COALESCE(CASE WHEN sl.weight_unit = 'lb' THEN sl.weight * 0.45359237 ELSE sl.weight END * sl.reps, 0)
		             + COALESCE(CASE WHEN sl.weight_unit = 'lb' THEN sl.weight_right * 0.45359237 ELSE sl.weight_right END * sl.reps_right, 0)) AS kg
		    FROM workout_logs wl
		    JOIN set_logs sl ON sl.workout_log_id = wl.id
		    WHERE wl.created_by = $1
		    GROUP BY wl.id, wl.date
		), base AS (
		    SELECT '' AS subject, '' AS subject_name,
		           SUM(kg) OVER (ORDER BY date, id) AS value, date, id
		    FROM per_log
		)`},
	// Distinct logs containing each history_key, named as in that log.
	{BadgeMovementSessions, MovementSessionsTiers, `
		sessions AS (
		    SELECT DISTINCT ON (history_key, wl.id)
		           ` + historyKeySQL + ` AS history_key,
		           ` + movementNameSQL + ` AS movement_name,
		           wl.id, wl.date
		    FROM set_logs sl
		    JOIN workout_logs wl ON wl.id = sl.workout_log_id
		    LEFT JOIN workout_exercises we ON we.id = sl.exercise_id
		    WHERE wl.created_by = $1
		    ORDER BY history_key, wl.id, sl.set_number
		), base AS (
		    SELECT history_key AS subject, movement_name AS subject_name,
		           (row_number() OVER (PARTITION BY history_key ORDER BY date, id))::float8 AS value, date, id
		    FROM sessions WHERE history_key IS NOT NULL
		)`},
}

// Evaluate records every tier the user's history has crossed, with the date
// and workout that crossed it, and returns the ones newly inserted by this
// call and crossed by logID. Tiers crossed earlier are backfilled silently, so
// a user's first evaluation celebrates nothing it didn't just earn.
func (s *BadgeStore) Evaluate(ctx context.Context, userID, logID string) ([]EarnedBadge, error) {
	var crossed []EarnedBadge
	for _, family := range badgeFamilies {
		// A tier is crossed by the first step whose value reaches it; for a
		// streak, that is the earliest run long enough.
		rows, err := s.pool.Query(ctx,
			`WITH `+family.ctes+`
			 SELECT DISTINCT ON (b.subject, t.tier) b.subject, b.subject_name, t.tier, b.date, b.id::text
			 FROM unnest($2::int[]) AS t(tier)
			 JOIN base b ON b.value >= t.tier
			 ORDER BY b.subject, t.tier, b.date, b.id`,
			userID, family.tiers)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			b := EarnedBadge{BadgeKey: family.badgeKey}
			if err := rows.Scan(&b.Subject, &b.SubjectName, &b.Tier, &b.EarnedAt, &b.WorkoutLogID); err != nil {
				rows.Close()
				return nil, err
			}
			crossed = append(crossed, b)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	earned := []EarnedBadge{}
	if len(crossed) == 0 {
		return earned, nil
	}
	keys, subjects, tiers, dates, logIDs := make([]string, len(crossed)), make([]string, len(crossed)), make([]int, len(crossed)), make([]time.Time, len(crossed)), make([]string, len(crossed))
	names := map[[2]string]string{}
	for i, b := range crossed {
		keys[i], subjects[i], tiers[i], dates[i], logIDs[i] = b.BadgeKey, b.Subject, b.Tier, b.EarnedAt, *b.WorkoutLogID
		names[[2]string{b.BadgeKey, b.Subject}] = b.SubjectName
	}
	rows, err := s.pool.Query(ctx,
		`INSERT INTO user_badges (user_id, badge_key, subject, tier, earned_at, workout_log_id)
		 SELECT $1::uuid, k, s, t, e, l::uuid
		 FROM unnest($2::text[], $3::text[], $4::int[], $5::timestamptz[], $6::text[]) AS c(k, s, t, e, l)
		 ON CONFLICT (user_id, badge_key, subject, tier) DO NOTHING
		 RETURNING badge_key, subject, tier, earned_at, workout_log_id::text`,
		userID, keys, subjects, tiers, dates, logIDs,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var b EarnedBadge
		if err := rows.Scan(&b.BadgeKey, &b.Subject, &b.Tier, &b.EarnedAt, &b.WorkoutLogID); err != nil {
			return nil, err
		}
		if b.WorkoutLogID != nil && *b.WorkoutLogID == logID {
			b.SubjectName = names[[2]string{b.BadgeKey, b.Subject}]
			earned = append(earned, b)
		}
	}
	return earned, rows.Err()
}

// Earned returns every badge tier the user holds, oldest first. A movement
// badge is named as the user last logged that movement, or "" once no set of
// it remains.
func (s *BadgeStore) Earned(ctx context.Context, userID string) ([]EarnedBadge, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT ub.badge_key, ub.subject, COALESCE(n.name, ''), ub.tier, ub.earned_at, ub.workout_log_id::text
		 FROM user_badges ub
		 LEFT JOIN LATERAL (
		     SELECT `+movementNameSQL+` AS name
		     FROM set_logs sl
		     JOIN workout_logs wl ON wl.id = sl.workout_log_id
		     LEFT JOIN workout_exercises we ON we.id = sl.exercise_id
		     WHERE wl.created_by = ub.user_id AND `+historyKeySQL+` = ub.subject
		     ORDER BY wl.date DESC, wl.id DESC, sl.set_number
		     LIMIT 1
		 ) n ON ub.badge_key = '`+BadgeMovementSessions+`'
		 WHERE ub.user_id = $1
		 ORDER BY ub.earned_at, ub.badge_key, ub.subject, ub.tier`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	earned := []EarnedBadge{}
	for rows.Next() {
		var b EarnedBadge
		if err := rows.Scan(&b.BadgeKey, &b.Subject, &b.SubjectName, &b.Tier, &b.EarnedAt, &b.WorkoutLogID); err != nil {
			return nil, err
		}
		earned = append(earned, b)
	}
	return earned, rows.Err()
}

// BadgeProgress is where the user stands in one family, or for movement
// badges one history_key. NextTier is the lowest tier neither earned nor
// already reached by history, and nil once every tier is.
type BadgeProgress struct {
	BadgeKey    string  `json:"badge_key"`
	Subject     string  `json:"subject,omitempty"`
	SubjectName string  `json:"subject_name,omitempty"`
	Current     float64 `json:"current"`
	NextTier    *int    `json:"next_tier"`
	Tiers       []int   `json:"tiers"`
}

// Progress returns one row per family, and one per history_key the user has
// logged for movement badges, read from the same history Evaluate measures.
// Current is the latest running value, except that a streak whose last
// training week is older than last week has lapsed and reads 0.
func (s *BadgeStore) Progress(ctx context.Context, userID string) ([]BadgeProgress, error) {
	earned := map[[2]string]map[int]bool{}
	rows, err := s.pool.Query(ctx, `SELECT badge_key, subject, tier FROM user_badges WHERE user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var key, subject string
		var tier int
		if err := rows.Scan(&key, &subject, &tier); err != nil {
			rows.Close()
			return nil, err
		}
		if earned[[2]string{key, subject}] == nil {
			earned[[2]string{key, subject}] = map[int]bool{}
		}
		earned[[2]string{key, subject}][tier] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	now := time.Now()
	progress := []BadgeProgress{}
	for _, family := range badgeFamilies {
		rows, err := s.pool.Query(ctx,
			`WITH `+family.ctes+`
			 SELECT DISTINCT ON (subject) subject, subject_name, value, date,
			        MAX(value) OVER (PARTITION BY subject)
			 FROM base
			 ORDER BY subject, date DESC, id DESC`,
			userID)
		if err != nil {
			return nil, err
		}
		var found []BadgeProgress
		for rows.Next() {
			p := BadgeProgress{BadgeKey: family.badgeKey}
			var date time.Time
			var best float64
			if err := rows.Scan(&p.Subject, &p.SubjectName, &p.Current, &date, &best); err != nil {
				rows.Close()
				return nil, err
			}
			if family.badgeKey == BadgeStreakWeeks && streakLapsed(date, now) {
				p.Current = 0
			}
			p.NextTier = nextBadgeTier(family.tiers, best, earned[[2]string{family.badgeKey, p.Subject}])
			found = append(found, p)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		if len(found) == 0 && family.badgeKey != BadgeMovementSessions {
			found = []BadgeProgress{{BadgeKey: family.badgeKey, NextTier: nextBadgeTier(family.tiers, 0, earned[[2]string{family.badgeKey, ""}])}}
		}
		for i := range found {
			found[i].Tiers = family.tiers
		}
		progress = append(progress, found...)
	}
	return progress, nil
}

// nextBadgeTier is the lowest tier above best that is not already earned.
func nextBadgeTier(tiers []int, best float64, earned map[int]bool) *int {
	for _, tier := range tiers {
		if float64(tier) > best && !earned[tier] {
			return &tier
		}
	}
	return nil
}

// streakLapsed reports whether a streak whose latest training week holds date
// has lapsed by now: that week is older than last week.
func streakLapsed(date, now time.Time) bool {
	return utcWeekStart(date).Before(utcWeekStart(now).AddDate(0, 0, -7))
}

// currentStreakWeeks is userID's streak_weeks progress as Progress reports
// it: the run of consecutive training weeks ending in their latest, or 0 once
// that has lapsed or they have no logs.
func currentStreakWeeks(ctx context.Context, q queryRower, userID string) (int, error) {
	var value float64
	var date time.Time
	err := q.QueryRow(ctx,
		`WITH `+streakWeeksCTEs+` SELECT value, date FROM base ORDER BY date DESC, id DESC LIMIT 1`,
		userID,
	).Scan(&value, &date)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && streakLapsed(date, time.Now())) {
		return 0, nil
	}
	return int(value), err
}

// utcWeekStart is the Monday 00:00 UTC that starts t's week, as
// date_trunc('week', t AT TIME ZONE 'UTC') computes it.
func utcWeekStart(t time.Time) time.Time {
	t = t.UTC()
	daysSinceMonday := (int(t.Weekday()) + 6) % 7
	return time.Date(t.Year(), t.Month(), t.Day()-daysSinceMonday, 0, 0, 0, 0, time.UTC)
}
