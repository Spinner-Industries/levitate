package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Archive and restore of a personal workout's lineage.

// ErrWorkoutArchived is a schedule, queue entry or recurrence of an archived
// workout; it has to be restored first.
var ErrWorkoutArchived = errors.New("this workout is archived: restore it first")

// ArchivedFilter picks which lineages ListMine returns.
type ArchivedFilter string

const (
	ArchivedExclude ArchivedFilter = ""
	ArchivedOnly    ArchivedFilter = "only"
	ArchivedInclude ArchivedFilter = "include"
)

// Valid is false for a filter that is none of the three.
func (f ArchivedFilter) Valid() bool {
	return f == ArchivedExclude || f == ArchivedOnly || f == ArchivedInclude
}

func (f ArchivedFilter) where() string {
	switch f {
	case ArchivedOnly:
		return ` AND archived_at IS NOT NULL`
	case ArchivedInclude:
		return ``
	}
	return ` AND archived_at IS NULL`
}

// ArchiveBlocker is one plan that still holds a workout being archived: a
// schedule from today on, a This Week entry for this week or a later one, or
// an active recurrence.
type ArchiveBlocker struct {
	Kind string `json:"kind"` // scheduled, queued or recurring
	ID   string `json:"id"`
	// Date is a schedule's day, WeekStart a queue entry's week.
	Date      *string `json:"date,omitempty"`
	WeekStart *string `json:"week_start,omitempty"`
}

// ArchiveBlockedError is Archive's answer for a workout that is still
// planned, listing what holds it.
type ArchiveBlockedError struct {
	Blockers []ArchiveBlocker
}

func (e *ArchiveBlockedError) Error() string {
	return fmt.Sprintf("the workout is still planned (%d schedules, queue entries or recurrences)", len(e.Blockers))
}

// lineageOf is the IDs of every version of root rootID owned by $1.
const lineageOf = `SELECT id FROM workouts WHERE root_id = $2 AND created_by = $1`

// archiveBlockers is what still plans userID's lineage rootID: schedules
// from today on that have not been logged, This Week entries for this
// (Sunday-anchored) week or later, and active recurrences. Past schedules
// and logs never block.
func archiveBlockers(ctx context.Context, tx pgx.Tx, userID, rootID string) ([]ArchiveBlocker, error) {
	rows, err := tx.Query(ctx, `
		SELECT 'scheduled', sw.id::text, to_char(sw.date, 'YYYY-MM-DD'), NULL, 0, sw.date
		FROM scheduled_workouts sw
		WHERE sw.user_id = $1 AND sw.workout_id IN (`+lineageOf+`) AND sw.date >= CURRENT_DATE
		  AND NOT EXISTS (SELECT 1 FROM workout_logs wl WHERE wl.scheduled_workout_id = sw.id)
		UNION ALL
		SELECT 'queued', q.id::text, NULL, to_char(q.week_start, 'YYYY-MM-DD'), 1, q.week_start
		FROM queued_workouts q
		WHERE q.user_id = $1 AND q.workout_id IN (`+lineageOf+`)
		  AND q.week_start >= CURRENT_DATE - EXTRACT(DOW FROM CURRENT_DATE)::int
		UNION ALL
		SELECT 'recurring', rw.id::text, NULL, NULL, 2, NULL
		FROM recurring_workouts rw
		WHERE rw.user_id = $1 AND rw.workout_id IN (`+lineageOf+`) AND rw.archived_at IS NULL
		ORDER BY 5, 6, 2`, userID, rootID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ArchiveBlocker
	for rows.Next() {
		var b ArchiveBlocker
		var kindOrder int
		var day *time.Time
		if err := rows.Scan(&b.Kind, &b.ID, &b.Date, &b.WeekStart, &kindOrder, &day); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// lockOwnLineage locks the caller's personal workout id and returns its
// lineage's root, pgx.ErrNoRows when it is not theirs.
func lockOwnLineage(ctx context.Context, tx pgx.Tx, id, userID string) (string, error) {
	var rootID string
	err := tx.QueryRow(ctx,
		`SELECT root_id FROM workouts
		 WHERE id = $1 AND created_by = $2 AND deleted_at IS NULL AND workout_type <> 'professional'
		 FOR UPDATE`, id, userID,
	).Scan(&rootID)
	return rootID, err
}

// latestOfLineage reads the newest version of userID's lineage rootID.
func latestOfLineage(ctx context.Context, tx pgx.Tx, userID, rootID string) (Workout, error) {
	var w Workout
	err := scanWorkout(tx.QueryRow(ctx,
		`SELECT `+workoutCols+` FROM workouts w
		 WHERE root_id = $2 AND created_by = $1 AND deleted_at IS NULL
		 ORDER BY version DESC LIMIT 1`, userID, rootID), &w)
	return w, err
}

// Archive archives every version of userID's personal workout id. A workout
// still planned is an *ArchiveBlockedError listing what holds it, unless
// unschedule is set: then those schedules and queue entries are deleted and
// the recurrences archived in the same transaction. Archiving an archived
// workout keeps its first archived_at.
func (s *WorkoutStore) Archive(ctx context.Context, id, userID string, unschedule bool) (Workout, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Workout{}, err
	}
	defer tx.Rollback(ctx)
	rootID, err := lockOwnLineage(ctx, tx, id, userID)
	if err != nil {
		return Workout{}, err
	}
	blockers, err := archiveBlockers(ctx, tx, userID, rootID)
	if err != nil {
		return Workout{}, err
	}
	if len(blockers) > 0 && !unschedule {
		return Workout{}, &ArchiveBlockedError{Blockers: blockers}
	}
	for _, b := range blockers {
		var q string
		switch b.Kind {
		case "scheduled":
			q = `DELETE FROM scheduled_workouts WHERE id = $1`
		case "queued":
			q = `DELETE FROM queued_workouts WHERE id = $1`
		default:
			q = `UPDATE recurring_workouts SET archived_at = now() WHERE id = $1`
		}
		if _, err := tx.Exec(ctx, q, b.ID); err != nil {
			return Workout{}, err
		}
	}
	// Earlier weeks' entries are not blockers, but RegenerateWeek copies any
	// that still repeat into the coming week; stop them repeating.
	if _, err := tx.Exec(ctx,
		`UPDATE queued_workouts SET repeat_weekly = false, updated_at = now()
		 WHERE user_id = $1 AND repeat_weekly AND workout_id IN (`+lineageOf+`)`,
		userID, rootID); err != nil {
		return Workout{}, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE workouts SET archived_at = now() WHERE root_id = $2 AND created_by = $1 AND archived_at IS NULL`,
		userID, rootID); err != nil {
		return Workout{}, err
	}
	w, err := latestOfLineage(ctx, tx, userID, rootID)
	if err != nil {
		return Workout{}, err
	}
	return w, tx.Commit(ctx)
}

// Unarchive restores every version of userID's personal workout id.
func (s *WorkoutStore) Unarchive(ctx context.Context, id, userID string) (Workout, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Workout{}, err
	}
	defer tx.Rollback(ctx)
	rootID, err := lockOwnLineage(ctx, tx, id, userID)
	if err != nil {
		return Workout{}, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE workouts SET archived_at = NULL WHERE root_id = $2 AND created_by = $1`, userID, rootID); err != nil {
		return Workout{}, err
	}
	w, err := latestOfLineage(ctx, tx, userID, rootID)
	if err != nil {
		return Workout{}, err
	}
	return w, tx.Commit(ctx)
}

// requireNotArchived is ErrWorkoutArchived when workoutID is archived; a nil
// or unknown workout passes, for the caller's own check to answer.
func requireNotArchived(ctx context.Context, q queryRower, workoutID *string) error {
	if workoutID == nil {
		return nil
	}
	var archived bool
	err := q.QueryRow(ctx, `SELECT archived_at IS NOT NULL FROM workouts WHERE id = $1::uuid`, *workoutID).Scan(&archived)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if archived {
		return ErrWorkoutArchived
	}
	return nil
}
