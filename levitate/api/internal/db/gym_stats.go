package db

import (
	"context"
	"time"
)

// GymStatsMinMembers is how many different contributing members must be behind
// a figure before it is returned, so that no figure says what one person did.
const GymStatsMinMembers = 5

const (
	gymStatsWeeks    = 8
	gymStatsTopItems = 5
)

// The states of a gym stats figure. An insufficient figure carries no value.
const (
	GymStatsOK           = "ok"
	GymStatsInsufficient = "insufficient"
)

// GymStats is what a member may read about their gym: totals only, each
// withheld unless GymStatsMinMembers members are behind it.
type GymStats struct {
	GymID           string           `json:"gym_id"`
	Window          GymStatsWindow   `json:"window"`
	MinimumMembers  int              `json:"minimum_members"`
	Members         GymStatsCount    `json:"members"`
	SessionsPerWeek GymStatsValue    `json:"sessions_per_week"`
	BusiestTimes    GymStatsDayParts `json:"busiest_times"`
	TopExercises    GymStatsItems    `json:"top_exercises"`
	TopMachines     GymStatsItems    `json:"top_machines"`
}

// GymStatsWindow is the completed weeks counted. From is its first day, a
// Monday, and To its last, a Sunday, both "YYYY-MM-DD" in UTC.
type GymStatsWindow struct {
	Weeks int    `json:"weeks"`
	From  string `json:"from"`
	To    string `json:"to"`
}

type GymStatsCount struct {
	State string `json:"state"`
	Count *int   `json:"count,omitempty"`
}

type GymStatsValue struct {
	State string   `json:"state"`
	Value *float64 `json:"value,omitempty"`
}

type GymStatsDayParts struct {
	State    string   `json:"state"`
	DayParts []string `json:"day_parts"`
}

type GymStatsItems struct {
	State string         `json:"state"`
	Items []GymStatsItem `json:"items"`
}

type GymStatsItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func gymStatsState(enough bool) string {
	if enough {
		return GymStatsOK
	}
	return GymStatsInsufficient
}

// contributingMembersSQL selects the user_id of each member counted in the
// totals of the gym whose id is the SQL expression gymID: not opted out and
// not suspended.
func contributingMembersSQL(gymID string) string {
	return `SELECT ug.user_id FROM user_gyms ug
		JOIN user_profiles up ON up.id = ug.user_id
		WHERE ug.gym_id = ` + gymID + ` AND up.include_in_gym_stats AND up.suspended_at IS NULL`
}

// gymStatsSQL applies the threshold ($5) itself, so a figure below it never
// leaves the database: it comes back NULL or empty.
//
// Day-parts are read in the gym's solar time, its longitude in whole hours.
// Gyms have no time zone, and an offset taken from the caller would let them
// move the band edges and rebuild an hourly view from repeated requests.
var gymStatsSQL = `WITH gym AS (
    SELECT g.id, round(g.longitude / 15)::int AS utc_offset
    FROM gyms g
    JOIN user_gyms ug ON ug.gym_id = g.id
    WHERE g.id = $1 AND ug.user_id = $2
), contributors AS (
    ` + contributingMembersSQL("$1") + `
), sessions AS (
    SELECT wl.id, wl.created_by, wl.date
    FROM workout_logs wl
    JOIN contributors c ON c.user_id = wl.created_by
    WHERE wl.gym_id = $1 AND wl.date >= $3 AND wl.date < $4
), day_parts AS (
    SELECT p.day_part, count(*) AS sessions
    FROM sessions s
    JOIN gym ON gym.utc_offset IS NOT NULL
    CROSS JOIN LATERAL (
        SELECT EXTRACT(HOUR FROM s.date AT TIME ZONE 'UTC' + make_interval(hours => gym.utc_offset)) AS hour
    ) h
    CROSS JOIN LATERAL (
        SELECT CASE WHEN h.hour BETWEEN 4 AND 11 THEN 'morning'
                    WHEN h.hour BETWEEN 12 AND 16 THEN 'afternoon'
                    ELSE 'evening' END AS day_part
    ) p
    GROUP BY p.day_part
    HAVING count(DISTINCT s.created_by) >= $5
), logged AS (
    SELECT DISTINCT s.id AS session_id, s.created_by, sl.exercise_id, sl.chosen_exercise_id
    FROM sessions s
    JOIN set_logs sl ON sl.workout_log_id = s.id
), named AS MATERIALIZED (
    -- Matching a name is the slow step, so it is done once for each workout
    -- exercise a member logged rather than for every set.
    SELECT wl.exercise_id, wl.created_by, ` + exerciseByNameSQL("id") + ` AS catalog_exercise_id
    FROM (SELECT DISTINCT exercise_id, created_by FROM logged WHERE chosen_exercise_id IS NULL) wl
    JOIN workout_exercises we ON we.id = wl.exercise_id
), logged_exercises AS (
    -- A set counts as the exercise it resolves to, and only when that is an
    -- approved catalog exercise: personal exercise names are free text.
    SELECT l.session_id, l.created_by, ex.id, ex.name, ex.machine_type_id
    FROM logged l
    LEFT JOIN named n ON n.exercise_id = l.exercise_id AND n.created_by = l.created_by
    JOIN exercises ex ON ex.id = COALESCE(l.chosen_exercise_id, n.catalog_exercise_id)
    WHERE NOT ex.is_custom AND ex.catalog_status = 'approved' AND ex.deleted_at IS NULL
), top_exercises AS (
    SELECT id, name, count(DISTINCT created_by) AS members, count(DISTINCT session_id) AS sessions
    FROM logged_exercises
    GROUP BY id, name
    HAVING count(DISTINCT created_by) >= $5
    ORDER BY members DESC, sessions DESC, name, id
    LIMIT $6
), top_machines AS (
    SELECT m.id, ` + inventoryNameSQL("m", "machine_type") + ` AS name,
           count(DISTINCT le.created_by) AS members, count(DISTINCT le.session_id) AS sessions
    FROM logged_exercises le
    JOIN gym_inventory gi ON gi.gym_id = $1 AND gi.kind = 'machine_type' AND gi.status = 'approved'
         AND gi.item_id = le.machine_type_id
    JOIN machine_types m ON m.id = gi.item_id
    GROUP BY m.id
    HAVING count(DISTINCT le.created_by) >= $5
    ORDER BY members DESC, sessions DESC, name, id
    LIMIT $6
)
SELECT gym.id,
       (SELECT count(*)::int FROM contributors HAVING count(*) >= $5),
       (SELECT round(count(*) / $7::numeric, 1)::float8 FROM sessions HAVING count(DISTINCT created_by) >= $5),
       ARRAY(SELECT day_part FROM day_parts
             ORDER BY sessions DESC, array_position(ARRAY['morning', 'afternoon', 'evening'], day_part)),
       COALESCE((SELECT json_agg(json_build_object('id', id, 'name', name) ORDER BY members DESC, sessions DESC, name, id)
                 FROM top_exercises), '[]'),
       COALESCE((SELECT json_agg(json_build_object('id', id, 'name', name) ORDER BY members DESC, sessions DESC, name, id)
                 FROM top_machines), '[]')
FROM gym`

// Stats returns the totals of a gym over the 8 weeks completed before now, or
// pgx.ErrNoRows when userID is not a member of it or it does not exist.
func (s *GymStore) Stats(ctx context.Context, gymID, userID string, now time.Time) (*GymStats, error) {
	now = now.UTC()
	to := time.Date(now.Year(), now.Month(), now.Day()-(int(now.Weekday())+6)%7, 0, 0, 0, 0, time.UTC)
	from := to.AddDate(0, 0, -7*gymStatsWeeks)
	stats := GymStats{
		Window: GymStatsWindow{
			Weeks: gymStatsWeeks,
			From:  from.Format(time.DateOnly),
			To:    to.AddDate(0, 0, -1).Format(time.DateOnly),
		},
		MinimumMembers: GymStatsMinMembers,
	}
	if err := s.pool.QueryRow(ctx, gymStatsSQL,
		gymID, userID, from, to, GymStatsMinMembers, gymStatsTopItems, gymStatsWeeks,
	).Scan(&stats.GymID, &stats.Members.Count, &stats.SessionsPerWeek.Value, &stats.BusiestTimes.DayParts,
		&stats.TopExercises.Items, &stats.TopMachines.Items); err != nil {
		return nil, err
	}
	stats.Members.State = gymStatsState(stats.Members.Count != nil)
	stats.SessionsPerWeek.State = gymStatsState(stats.SessionsPerWeek.Value != nil)
	stats.BusiestTimes.State = gymStatsState(len(stats.BusiestTimes.DayParts) > 0)
	stats.TopExercises.State = gymStatsState(len(stats.TopExercises.Items) > 0)
	stats.TopMachines.State = gymStatsState(len(stats.TopMachines.Items) > 0)
	return &stats, nil
}
