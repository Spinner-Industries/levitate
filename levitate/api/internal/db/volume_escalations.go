package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Volume escalation (ADR 031 Task 18): the schedule, volume and history the
// rule reads, and the record of each escalation.

// currentWeekStart is the Sunday-anchored week queued_workouts are keyed by
// (see the completed_count update in WorkoutLogStore.Create).
const currentWeekStart = `(CURRENT_DATE - EXTRACT(DOW FROM CURRENT_DATE)::int)::date`

type VolumeEscalation struct {
	ID               string    `json:"id"`
	UserID           string    `json:"user_id"`
	MuscleGroup      string    `json:"muscle_group"`
	WorkoutID        string    `json:"workout_id"`
	ExerciseName     string    `json:"exercise_name"`
	WeeklySetsBefore int       `json:"weekly_sets_before"`
	WeeklySetsAfter  int       `json:"weekly_sets_after"`
	Reason           string    `json:"reason"`
	CreatedAt        time.Time `json:"created_at"`
}

type EscalationStore struct {
	pool *pgxpool.Pool
}

func NewEscalationStore(pool *pgxpool.Pool) *EscalationStore {
	return &EscalationStore{pool: pool}
}

// PrimaryMuscleGroups maps each movement id to the muscle group of its primary
// muscle (the first alphabetically when it has several). Movements without a
// primary muscle are absent.
func (s *EscalationStore) PrimaryMuscleGroups(ctx context.Context, movementIDs []string) (map[string]string, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT mm.movement_id::text, MIN(mu.muscle_group)
		 FROM movement_muscles mm JOIN muscles mu ON mu.id = mm.muscle_id
		 WHERE mm.movement_id = ANY($1::uuid[]) AND mm.is_primary AND mu.muscle_group <> ''
		 GROUP BY mm.movement_id`, movementIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, group string
		if err := rows.Scan(&id, &group); err != nil {
			return nil, err
		}
		out[id] = group
	}
	return out, rows.Err()
}

// ScheduleAdherence sums the user's scheduled sessions (times_per_week) and
// completed scheduled sessions (each capped at its times_per_week) over the
// queued weeks overlapping [from, to].
func (s *EscalationStore) ScheduleAdherence(ctx context.Context, userID string, from, to time.Time) (completed, scheduled int, err error) {
	err = s.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(LEAST(completed_count, times_per_week)), 0)::int, COALESCE(SUM(times_per_week), 0)::int
		 FROM queued_workouts
		 WHERE user_id = $1 AND week_start > $2::date - 7 AND week_start <= $3::date`,
		userID, from, to).Scan(&completed, &scheduled)
	return completed, scheduled, err
}

// WeeklyPrescribedSets counts the working sets this week's queue prescribes
// for muscleGroup: each queued workout's latest version, times its
// times_per_week.
func (s *EscalationStore) WeeklyPrescribedSets(ctx context.Context, userID, muscleGroup string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(q.times_per_week * sets.n), 0)::int
		 FROM queued_workouts q
		 JOIN workouts qw ON qw.id = q.workout_id
		 JOIN LATERAL (
		     SELECT l.id FROM workouts l
		     WHERE l.root_id = qw.root_id AND l.created_by = qw.created_by AND l.deleted_at IS NULL
		     ORDER BY l.version DESC LIMIT 1
		 ) latest ON true
		 JOIN LATERAL (
		     SELECT COUNT(*) AS n
		     FROM workout_exercises we
		     JOIN workout_exercise_sets wes ON wes.workout_exercise_id = we.id AND wes.set_type = 'working'
		     WHERE we.workout_id = latest.id
		       AND EXISTS (SELECT 1 FROM movement_muscles mm JOIN muscles mu ON mu.id = mm.muscle_id
		                   WHERE mm.movement_id = we.movement_id AND mm.is_primary AND mu.muscle_group = $2)
		 ) sets ON true
		 WHERE q.user_id = $1 AND q.week_start = `+currentWeekStart,
		userID, muscleGroup).Scan(&n)
	return n, err
}

// QueuedTimesPerWeek is how often this week's queue schedules workoutID's
// lineage; zero when it is not queued.
func (s *EscalationStore) QueuedTimesPerWeek(ctx context.Context, userID, workoutID string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(q.times_per_week), 0)::int
		 FROM queued_workouts q JOIN workouts qw ON qw.id = q.workout_id
		 WHERE q.user_id = $1 AND q.week_start = `+currentWeekStart+`
		   AND qw.root_id = (SELECT root_id FROM workouts WHERE id = $2)`,
		userID, workoutID).Scan(&n)
	return n, err
}

// LastEscalation returns when muscleGroup was last escalated, or nil.
func (s *EscalationStore) LastEscalation(ctx context.Context, userID, muscleGroup string) (*time.Time, error) {
	var at time.Time
	err := s.pool.QueryRow(ctx,
		`SELECT created_at FROM volume_escalations WHERE user_id = $1 AND muscle_group = $2
		 ORDER BY created_at DESC LIMIT 1`, userID, muscleGroup).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &at, nil
}

func (s *EscalationStore) Record(ctx context.Context, e VolumeEscalation) (VolumeEscalation, error) {
	return recordEscalation(ctx, s.pool, e)
}

func recordEscalation(ctx context.Context, q queryRower, e VolumeEscalation) (VolumeEscalation, error) {
	err := q.QueryRow(ctx,
		`INSERT INTO volume_escalations (user_id, muscle_group, workout_id, exercise_name, weekly_sets_before, weekly_sets_after, reason)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING id, created_at`,
		e.UserID, e.MuscleGroup, e.WorkoutID, e.ExerciseName, e.WeeklySetsBefore, e.WeeklySetsAfter, e.Reason,
	).Scan(&e.ID, &e.CreatedAt)
	return e, err
}

// LatestAcceptedDeloadEnd returns when the user's latest accepted deload ends
// (or ended), or nil when they never accepted one.
func (s *DeloadStore) LatestAcceptedDeloadEnd(ctx context.Context, userID string) (*time.Time, error) {
	var at time.Time
	err := s.pool.QueryRow(ctx,
		`SELECT ends_at FROM deloads WHERE user_id = $1 AND disposition = 'accepted'
		 ORDER BY starts_at DESC LIMIT 1`, userID).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &at, nil
}
