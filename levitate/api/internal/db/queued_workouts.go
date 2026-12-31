package db

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type QueuedWorkout struct {
	ID             string  `json:"id"`
	UserID         string  `json:"user_id"`
	WorkoutID      *string `json:"workout_id"`
	WorkoutName    string  `json:"workout_name"`
	RepeatWeekly   bool    `json:"repeat_weekly"`
	TimesPerWeek   int     `json:"times_per_week"`
	CompletedCount int     `json:"completed_count"`
	// Weekdays are the days the entry is pinned to, 0 (Sunday) to 6; empty
	// leaves it unpinned. DoneWeekdays and SkippedWeekdays are the
	// pinned days of this week already done or skipped.
	Weekdays        []int     `json:"weekdays"`
	DoneWeekdays    []int     `json:"done_weekdays"`
	SkippedWeekdays []int     `json:"skipped_weekdays"`
	WeekStart       string    `json:"week_start"`
	SortOrder       int       `json:"sort_order"`
	Notes           *string   `json:"notes"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// ErrQueuedWorkoutPinned is AssignToDate's error for an entry pinned to
// weekdays, whose days come from its pins rather than one at a time.
var ErrQueuedWorkoutPinned = errors.New("queued workout is pinned to weekdays")

// ErrWeekdayNotPinned is SkipDay's error for a day the entry is not pinned to.
var ErrWeekdayNotPinned = errors.New("queued workout is not pinned to that weekday")

const queuedWorkoutColumns = `id, user_id, workout_id, workout_name, repeat_weekly, times_per_week,
		       completed_count, weekdays, done_weekdays, skipped_weekdays, week_start, sort_order, notes, created_at, updated_at`

type QueuedWorkoutStore struct {
	pool *pgxpool.Pool
}

func NewQueuedWorkoutStore(pool *pgxpool.Pool) *QueuedWorkoutStore {
	return &QueuedWorkoutStore{pool: pool}
}

func (s *QueuedWorkoutStore) List(ctx context.Context, userID string, weekStart time.Time) ([]QueuedWorkout, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+queuedWorkoutColumns+`
		FROM queued_workouts q
		WHERE user_id = $1 AND week_start = $2::date
		  AND (workout_id IS NULL OR NOT EXISTS (SELECT 1 FROM workouts w JOIN content_access_restrictions car ON car.content_type='workout' AND car.root_id=w.root_id WHERE w.id=q.workout_id AND car.owner_user_id <> $1::uuid))
		ORDER BY sort_order ASC, created_at ASC`,
		userID, weekStart,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []QueuedWorkout{}
	for rows.Next() {
		q, err := scanQueuedWorkoutRows(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// Create adds an entry to weekStart's week. A non-empty weekdays pins it, and
// its times per week is then the number of pinned days.
func (s *QueuedWorkoutStore) Create(ctx context.Context, userID string, workoutID *string, workoutName string, repeatWeekly bool, timesPerWeek int, weekdays []int, weekStart time.Time) (QueuedWorkout, error) {
	if err := requireNotArchived(ctx, s.pool, workoutID); err != nil {
		return QueuedWorkout{}, err
	}
	if weekdays == nil {
		weekdays = []int{}
	}
	if len(weekdays) > 0 {
		timesPerWeek = len(weekdays)
	}
	var id string
	err := s.pool.QueryRow(ctx, `WITH allowed AS (SELECT w.id FROM workouts w WHERE w.id=$2::uuid AND NOT EXISTS
		 (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='workout' AND car.root_id=w.root_id AND car.owner_user_id <> $1::uuid) AND `+workoutVisibleTo("$1")+`)
		INSERT INTO queued_workouts (user_id, workout_id, workout_name, repeat_weekly, times_per_week, week_start, weekdays)
		SELECT $1, CASE WHEN $2::uuid IS NULL THEN NULL ELSE a.id END, $3, $4, $5, $6::date, $7::int[] FROM (SELECT 1) x
		LEFT JOIN allowed a ON true WHERE $2::uuid IS NULL OR a.id IS NOT NULL
		RETURNING id`,
		userID, workoutID, workoutName, repeatWeekly, timesPerWeek, weekStart, weekdays,
	).Scan(&id)
	if err != nil {
		return QueuedWorkout{}, err
	}
	return s.get(ctx, id, userID)
}

// Update saves an entry's settings. A nil weekdays keeps its pinned days (an
// app that does not send them); a non-nil one replaces them, empty unpinning
// it. While pinned, its times per week is the number of pinned days, and a
// day no longer pinned stops counting as done or skipped. The done count is
// capped at the new times per week, so it never reads "3/1 done".
func (s *QueuedWorkoutStore) Update(ctx context.Context, id, userID string, repeatWeekly bool, timesPerWeek, sortOrder int, notes *string, weekdays []int) (QueuedWorkout, error) {
	tag, err := s.pool.Exec(ctx, `
		WITH pins AS (
		    SELECT COALESCE($7::int[], weekdays) AS days FROM queued_workouts WHERE id=$1 AND user_id=$2
		)
		UPDATE queued_workouts q
		SET repeat_weekly=$3,
		    weekdays=pins.days,
		    times_per_week=CASE WHEN cardinality(pins.days) > 0 THEN cardinality(pins.days) ELSE $4 END,
		    completed_count=LEAST(q.completed_count, CASE WHEN cardinality(pins.days) > 0 THEN cardinality(pins.days) ELSE $4 END),
		    done_weekdays=ARRAY(SELECT d FROM unnest(q.done_weekdays) d WHERE d = ANY(pins.days)),
		    skipped_weekdays=ARRAY(SELECT d FROM unnest(q.skipped_weekdays) d WHERE d = ANY(pins.days)),
		    sort_order=$5, notes=$6
		FROM pins
		WHERE q.id=$1 AND q.user_id=$2`,
		id, userID, repeatWeekly, timesPerWeek, sortOrder, notes, weekdays,
	)
	if err != nil {
		return QueuedWorkout{}, err
	}
	if tag.RowsAffected() == 0 {
		return QueuedWorkout{}, pgx.ErrNoRows
	}
	return s.get(ctx, id, userID)
}

// Delete removes a queued workout. When the row is this week's copy of a
// repeating one, it also turns repeat_weekly off on the row it was copied
// from: RegenerateWeek runs hourly and copies every repeating row of the
// previous week that has no copy, so without this the deleted row came back
// within the hour.
func (s *QueuedWorkoutStore) Delete(ctx context.Context, id, userID string) error {
	var deleted int
	err := s.pool.QueryRow(ctx, `
		WITH del AS (
			DELETE FROM queued_workouts WHERE id=$1 AND user_id=$2
			RETURNING repeated_from_id
		), src AS (
			UPDATE queued_workouts SET repeat_weekly=false
			WHERE id IN (SELECT repeated_from_id FROM del) AND user_id=$2
		)
		SELECT count(*) FROM del`,
		id, userID,
	).Scan(&deleted)
	if err != nil {
		return err
	}
	if deleted == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// RegenerateWeek copies repeat_weekly rows from the previous week into weekStart,
// pinned days included; the new week starts with none of them done or skipped.
// A row of an archived workout is not copied. The partial unique index on
// repeated_from_id makes this idempotent.
func (s *QueuedWorkoutStore) RegenerateWeek(ctx context.Context, weekStart time.Time) error {
	prevWeek := weekStart.AddDate(0, 0, -7)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO queued_workouts
		       (user_id, workout_id, workout_name, repeat_weekly, times_per_week, weekdays, week_start, sort_order, repeated_from_id)
		SELECT  user_id, workout_id, workout_name, repeat_weekly, times_per_week, weekdays, $1::date,  sort_order, id
		FROM queued_workouts
		WHERE repeat_weekly = true AND week_start = $2::date
		  AND NOT EXISTS (SELECT 1 FROM workouts w WHERE w.id = queued_workouts.workout_id AND w.archived_at IS NOT NULL)
		ON CONFLICT (repeated_from_id) WHERE repeated_from_id IS NOT NULL DO NOTHING`,
		weekStart, prevWeek,
	)
	return err
}

func (s *QueuedWorkoutStore) get(ctx context.Context, id, userID string) (QueuedWorkout, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT `+queuedWorkoutColumns+`
		FROM queued_workouts
		WHERE id=$1 AND user_id=$2`,
		id, userID,
	)
	return scanQueuedWorkoutRow(row)
}

// AssignToDate moves one session of an entry onto the calendar: it schedules
// the workout on date ("YYYY-MM-DD") and takes one off times_per_week, deleting
// the entry with its last session. Both happen or neither does. Returns
// pgx.ErrNoRows if the entry, or its workout, is not there for userID,
// ErrQueuedWorkoutPinned if it is pinned to weekdays, and ErrWorkoutArchived if
// its workout is archived.
func (s *QueuedWorkoutStore) AssignToDate(ctx context.Context, id, userID, date string) (*ScheduledWorkout, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	workoutID, err := takeQueuedSession(ctx, tx, id, userID)
	if err != nil {
		return nil, err
	}
	sw, err := createScheduledWorkout(ctx, tx, userID, workoutID, date, nil, nil)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return sw, nil
}

// takeQueuedSession takes one session off an entry inside tx, deleting the
// entry with its last one, and returns its workout (nil when it has none).
func takeQueuedSession(ctx context.Context, tx pgx.Tx, id, userID string) (*string, error) {
	var workoutID *string
	var timesPerWeek int
	var pinned bool
	err := tx.QueryRow(ctx,
		`SELECT workout_id, times_per_week, cardinality(weekdays) > 0 FROM queued_workouts WHERE id=$1 AND user_id=$2 FOR UPDATE`,
		id, userID,
	).Scan(&workoutID, &timesPerWeek, &pinned)
	if err != nil {
		return nil, err
	}
	if pinned {
		return nil, ErrQueuedWorkoutPinned
	}
	if timesPerWeek <= 1 {
		_, err = tx.Exec(ctx,
			`DELETE FROM queued_workouts WHERE id=$1 AND user_id=$2`, id, userID)
	} else {
		_, err = tx.Exec(ctx,
			`UPDATE queued_workouts SET times_per_week=times_per_week-1, updated_at=now()
			 WHERE id=$1 AND user_id=$2`, id, userID)
	}
	return workoutID, err
}

// SkipDay skips this week's pinned weekday of an entry, leaving its other
// pinned days as they were. Skipping a day already done or skipped changes
// nothing. Returns pgx.ErrNoRows if the item does not exist, and
// ErrWeekdayNotPinned if it is not pinned to weekday.
func (s *QueuedWorkoutStore) SkipDay(ctx context.Context, id, userID string, weekday int) (QueuedWorkout, error) {
	_, err := s.pool.Exec(ctx, `
		UPDATE queued_workouts
		SET skipped_weekdays = array_append(skipped_weekdays, $3::int), updated_at = now()
		WHERE id=$1 AND user_id=$2
		  AND $3::int = ANY(weekdays)
		  AND $3::int <> ALL(done_weekdays) AND $3::int <> ALL(skipped_weekdays)`,
		id, userID, weekday,
	)
	if err != nil {
		return QueuedWorkout{}, err
	}
	q, err := s.get(ctx, id, userID)
	if err != nil {
		return QueuedWorkout{}, err
	}
	if !slices.Contains(q.Weekdays, weekday) {
		return QueuedWorkout{}, ErrWeekdayNotPinned
	}
	return q, nil
}

func scanQueuedWorkoutRows(rows pgx.Rows) (QueuedWorkout, error) {
	var q QueuedWorkout
	var weekStart time.Time
	if err := rows.Scan(
		&q.ID, &q.UserID, &q.WorkoutID, &q.WorkoutName, &q.RepeatWeekly, &q.TimesPerWeek,
		&q.CompletedCount, &q.Weekdays, &q.DoneWeekdays, &q.SkippedWeekdays, &weekStart, &q.SortOrder, &q.Notes, &q.CreatedAt, &q.UpdatedAt,
	); err != nil {
		return q, err
	}
	q.WeekStart = weekStart.Format("2006-01-02")
	q.nonNilWeekdays()
	return q, nil
}

func scanQueuedWorkoutRow(row pgx.Row) (QueuedWorkout, error) {
	var q QueuedWorkout
	var weekStart time.Time
	if err := row.Scan(
		&q.ID, &q.UserID, &q.WorkoutID, &q.WorkoutName, &q.RepeatWeekly, &q.TimesPerWeek,
		&q.CompletedCount, &q.Weekdays, &q.DoneWeekdays, &q.SkippedWeekdays, &weekStart, &q.SortOrder, &q.Notes, &q.CreatedAt, &q.UpdatedAt,
	); err != nil {
		return q, err
	}
	q.WeekStart = weekStart.Format("2006-01-02")
	q.nonNilWeekdays()
	return q, nil
}

// nonNilWeekdays keeps the day lists `[]` rather than `null` in JSON.
func (q *QueuedWorkout) nonNilWeekdays() {
	for _, days := range []*[]int{&q.Weekdays, &q.DoneWeekdays, &q.SkippedWeekdays} {
		if *days == nil {
			*days = []int{}
		}
	}
}
