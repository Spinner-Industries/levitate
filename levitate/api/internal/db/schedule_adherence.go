package db

import (
	"context"
	"time"
)

// ScheduleAdherence is planned-versus-actual over the last complete queued
// weeks (ADR 031 Task 20), read from queued_workouts and workout_logs alone.
type ScheduleAdherence struct {
	// [WindowStart, WindowStart + weeks) is the observed run of whole weeks.
	WindowStart time.Time
	Scheduled   int
	Completed   int
	// HistoryStart is the user's first logged or queued day, nil when none.
	HistoryStart *time.Time
}

// ScheduleAdherence sums, over the `weeks` complete Sunday-anchored weeks
// before the current one, the sessions scheduled (times_per_week) and the
// scheduled sessions completed: per week and workout lineage, the logs of that
// lineage that week, capped at what was scheduled. A queued row with no
// workout counts its own completed_count.
func (s *QueuedWorkoutStore) ScheduleAdherence(ctx context.Context, userID string, weeks int) (ScheduleAdherence, error) {
	var a ScheduleAdherence
	err := s.pool.QueryRow(ctx,
		`WITH win AS (
		     SELECT (CURRENT_DATE - EXTRACT(DOW FROM CURRENT_DATE)::int)::date - 7 * $2 AS start,
		            (CURRENT_DATE - EXTRACT(DOW FROM CURRENT_DATE)::int)::date AS stop
		 ),
		 q AS (
		     SELECT q.week_start, q.times_per_week, q.completed_count, w.root_id
		     FROM queued_workouts q
		     LEFT JOIN workouts w ON w.id = q.workout_id
		     CROSS JOIN win
		     WHERE q.user_id = $1 AND q.week_start >= win.start AND q.week_start < win.stop
		 ),
		 lineages AS (
		     SELECT week_start, root_id, SUM(times_per_week) AS times
		     FROM q WHERE root_id IS NOT NULL GROUP BY week_start, root_id
		 ),
		 done AS (
		     SELECT LEAST(l.times, (
		         SELECT COUNT(*) FROM workout_logs wl JOIN workouts lw ON lw.id = wl.workout_id
		         WHERE wl.created_by = $1 AND lw.root_id = l.root_id
		           AND wl.date::date >= l.week_start AND wl.date::date < l.week_start + 7
		     )) AS completed
		     FROM lineages l
		 )
		 SELECT (SELECT start FROM win),
		        COALESCE((SELECT SUM(times_per_week) FROM q), 0)::int,
		        (COALESCE((SELECT SUM(completed) FROM done), 0)
		         + COALESCE((SELECT SUM(LEAST(completed_count, times_per_week)) FROM q WHERE root_id IS NULL), 0))::int,
		        LEAST((SELECT MIN(date)::date FROM workout_logs WHERE created_by = $1),
		              (SELECT MIN(week_start) FROM queued_workouts WHERE user_id = $1))`,
		userID, weeks,
	).Scan(&a.WindowStart, &a.Scheduled, &a.Completed, &a.HistoryStart)
	return a, err
}
