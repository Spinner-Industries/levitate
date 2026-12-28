package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ScheduledWorkout struct {
	ID           string    `json:"id"`
	UserID       string    `json:"user_id"`
	WorkoutID    *string   `json:"workout_id"`
	WorkoutName  string    `json:"workout_name"`
	EnrollmentID *string   `json:"enrollment_id"`
	WeekNumber   *int      `json:"week_number"`
	DayInWeek    *int      `json:"day_in_week"`
	Date         time.Time `json:"date"`
	// StartTime is the time of day it starts, "HH:MM" in the user's time
	// zone; nil for the day as a whole.
	StartTime    *string   `json:"start_time"`
	Notes        *string   `json:"notes"`
	FlagReason   *string   `json:"flag_reason"`
	FlagNote     *string   `json:"flag_note"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	// AssignedByCoach is true when the underlying workout is owned by someone
	// other than the schedule's user (i.e. assigned by a coach). CoachName is
	// that owner's profile name when assigned, nil otherwise. Populated by List;
	// the mutating methods leave them zero (the actor scheduling their own work).
	AssignedByCoach bool    `json:"assigned_by_coach"`
	CoachName       *string `json:"coach_name"`
	CoachUserID     *string `json:"coach_user_id"`
	RelationshipID  *string `json:"coach_client_relationship_id"`
	// CompletedLogID is the user's workout log recorded against this scheduled
	// workout (the newest, if it was done twice), nil while it is still to do.
	// Completed is the same fact as a bool. Populated by List and the home
	// feed; the mutating methods leave them zero.
	Completed      bool    `json:"completed"`
	CompletedLogID *string `json:"completed_log_id"`
}

type ScheduledWorkoutStore struct {
	pool *pgxpool.Pool
}

func NewScheduledWorkoutStore(pool *pgxpool.Pool) *ScheduledWorkoutStore {
	return &ScheduledWorkoutStore{pool: pool}
}

// scanScheduledWorkout scans a ScheduledWorkout from a pgx row.
func scanScheduledWorkout(row interface{ Scan(...any) error }, sw *ScheduledWorkout) error {
	return row.Scan(
		&sw.ID, &sw.UserID, &sw.WorkoutID, &sw.WorkoutName,
		&sw.EnrollmentID, &sw.WeekNumber, &sw.DayInWeek,
		&sw.Date, &sw.StartTime, &sw.Notes, &sw.FlagReason, &sw.FlagNote,
		&sw.CreatedAt, &sw.UpdatedAt,
	)
}

var scheduledWorkoutSelect = `
	SELECT sw.id, sw.user_id, COALESCE(lw.id, sw.workout_id), COALESCE(lw.name, w.name, ''),
	       sw.enrollment_id, sw.week_number, sw.day_in_week,
	       sw.date, to_char(sw.start_time, 'HH24:MI'), sw.notes, sw.flag_reason, sw.flag_note,
	       sw.created_at, sw.updated_at
	FROM scheduled_workouts sw
	LEFT JOIN workouts w ON w.id = sw.workout_id` + latestOwnVersionJoin("sw.user_id")

// scheduledWorkoutSelectWithCoach adds the derived assigned_by_coach / coach_name
// columns (the underlying workout's owner vs the schedule's user) so the client
// can badge coach-assigned workouts. Scan the result with
// scanScheduledWorkoutWithCoach. Shared by List and the home feed's today query.
var scheduledWorkoutSelectWithCoach = `
	SELECT sw.id, sw.user_id, COALESCE(lw.id, sw.workout_id), COALESCE(lw.name, w.name, ''),
	       sw.enrollment_id, sw.week_number, sw.day_in_week,
	       sw.date, to_char(sw.start_time, 'HH24:MI'), sw.notes, sw.flag_reason, sw.flag_note,
	       sw.created_at, sw.updated_at,
	       (w.created_by IS NOT NULL AND w.created_by <> sw.user_id) AS assigned_by_coach,
	       CASE WHEN w.created_by IS NOT NULL AND w.created_by <> sw.user_id
	            THEN cp.name END AS coach_name,
	       CASE WHEN w.created_by IS NOT NULL AND w.created_by <> sw.user_id
	            THEN w.created_by END AS coach_user_id,
	       ccr.id AS coach_client_relationship_id,
	       (SELECT wl.id FROM workout_logs wl
	         WHERE wl.scheduled_workout_id = sw.id AND wl.created_by = sw.user_id
	         ORDER BY wl.date DESC, wl.created_at DESC LIMIT 1) AS completed_log_id
	FROM scheduled_workouts sw
	LEFT JOIN workouts w       ON w.id = sw.workout_id` + latestOwnVersionJoin("sw.user_id") + `
	LEFT JOIN user_profiles cp ON cp.id = w.created_by
	LEFT JOIN coach_client_relationships ccr
	       ON ccr.coach_user_id = w.created_by AND ccr.client_user_id = sw.user_id
	      AND ccr.status = 'active'`

// List returns all scheduled workouts for the given user, ordered by date
// ascending, with AssignedByCoach / CoachName resolved.
func (s *ScheduledWorkoutStore) List(ctx context.Context, userID string) ([]ScheduledWorkout, error) {
	rows, err := s.pool.Query(ctx,
		 scheduledWorkoutSelectWithCoach+`
		 WHERE sw.user_id = $1
		   AND (w.id IS NULL OR NOT EXISTS (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='workout' AND car.root_id=w.root_id AND car.owner_user_id <> $1::uuid))
		 ORDER BY sw.date ASC, sw.created_at ASC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ScheduledWorkout
	for rows.Next() {
		var sw ScheduledWorkout
		if err := scanScheduledWorkoutWithCoach(rows, &sw); err != nil {
			return nil, err
		}
		out = append(out, sw)
	}
	if out == nil {
		out = []ScheduledWorkout{}
	}
	return out, rows.Err()
}

// scanScheduledWorkoutWithCoach scans the List projection, which appends the
// derived assigned_by_coach / coach_name columns to the base column set.
func scanScheduledWorkoutWithCoach(r interface{ Scan(...any) error }, sw *ScheduledWorkout) error {
	if err := r.Scan(
		&sw.ID, &sw.UserID, &sw.WorkoutID, &sw.WorkoutName,
		&sw.EnrollmentID, &sw.WeekNumber, &sw.DayInWeek,
		&sw.Date, &sw.StartTime, &sw.Notes, &sw.FlagReason, &sw.FlagNote,
		&sw.CreatedAt, &sw.UpdatedAt,
		&sw.AssignedByCoach, &sw.CoachName, &sw.CoachUserID, &sw.RelationshipID,
		&sw.CompletedLogID,
	); err != nil {
		return err
	}
	sw.Completed = sw.CompletedLogID != nil
	return nil
}

// ListByEnrollment returns all scheduled workouts for a given enrollment, ordered by week/day.
func (s *ScheduledWorkoutStore) ListByEnrollment(ctx context.Context, enrollmentID, userID string) ([]ScheduledWorkout, error) {
	rows, err := s.pool.Query(ctx,
		 scheduledWorkoutSelect+`
		 WHERE sw.enrollment_id = $1 AND sw.user_id = $2
		   AND (w.id IS NULL OR NOT EXISTS (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='workout' AND car.root_id=w.root_id AND car.owner_user_id <> $2::uuid))
		 ORDER BY sw.week_number ASC NULLS LAST, sw.day_in_week ASC NULLS LAST, sw.date ASC`,
		enrollmentID, userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ScheduledWorkout
	for rows.Next() {
		var sw ScheduledWorkout
		if err := scanScheduledWorkout(rows, &sw); err != nil {
			return nil, err
		}
		out = append(out, sw)
	}
	if out == nil {
		out = []ScheduledWorkout{}
	}
	return out, rows.Err()
}

// Create inserts a new standalone scheduled workout for the given user.
// workoutID may be nil when scheduling a plan session that has no associated workout;
// startTime ("HH:MM") is nil for the day as a whole.
func (s *ScheduledWorkoutStore) Create(ctx context.Context, userID string, workoutID *string, date string, startTime, notes *string) (*ScheduledWorkout, error) {
	return createScheduledWorkout(ctx, s.pool, userID, workoutID, date, startTime, notes)
}

func createScheduledWorkout(ctx context.Context, q queryRower, userID string, workoutID *string, date string, startTime, notes *string) (*ScheduledWorkout, error) {
	if err := requireNotArchived(ctx, q, workoutID); err != nil {
		return nil, err
	}
	var sw ScheduledWorkout
	err := scanScheduledWorkout(q.QueryRow(ctx,
		`WITH allowed AS (SELECT w.id FROM workouts w WHERE w.id=$2::uuid AND NOT EXISTS
		     (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='workout' AND car.root_id=w.root_id AND car.owner_user_id <> $1::uuid) AND `+workoutVisibleTo("$1")+`), inserted AS (
		     INSERT INTO scheduled_workouts (user_id, workout_id, date, notes, start_time)
		     SELECT $1, CASE WHEN $2::uuid IS NULL THEN NULL ELSE a.id END, $3::date, $4, $5::time FROM (SELECT 1) x
		     LEFT JOIN allowed a ON true WHERE $2::uuid IS NULL OR a.id IS NOT NULL
		     RETURNING id, user_id, workout_id, enrollment_id, week_number, day_in_week,
		               date, start_time, notes, flag_reason, flag_note, created_at, updated_at
		 )
		 SELECT i.id, i.user_id, i.workout_id, COALESCE(w.name, ''),
		        i.enrollment_id, i.week_number, i.day_in_week,
		        i.date, to_char(i.start_time, 'HH24:MI'), i.notes, i.flag_reason, i.flag_note, i.created_at, i.updated_at
		 FROM inserted i
		 LEFT JOIN workouts w ON w.id = i.workout_id`,
		userID, workoutID, date, notes, startTime,
	), &sw)
	if err != nil {
		return nil, err
	}
	return &sw, nil
}

// StartTimeChange is an update's start time: unchanged unless Set, and then
// Value ("HH:MM"), nil clearing it.
type StartTimeChange struct {
	Set   bool
	Value *string
}

// Update changes the date, notes, start time and optional flag fields of an existing
// scheduled workout owned by userID. When flagReason or flagNote are nil, existing
// values are preserved via COALESCE. Flag fields are append-only: once set they cannot
// be cleared through this method.
func (s *ScheduledWorkoutStore) Update(ctx context.Context, id, userID, date string, startTime StartTimeChange, notes *string, flagReason *string, flagNote *string) (*ScheduledWorkout, error) {
	var sw ScheduledWorkout
	err := scanScheduledWorkout(s.pool.QueryRow(ctx,
		`WITH updated AS (
		     UPDATE scheduled_workouts
		     SET date=$3::date, notes=$4,
		         start_time=CASE WHEN $7::boolean THEN $8::time ELSE start_time END,
		         flag_reason=COALESCE($5, flag_reason),
		         flag_note=COALESCE($6, flag_note),
		         updated_at=NOW()
		     WHERE id=$1 AND user_id=$2
		     RETURNING id, user_id, workout_id, enrollment_id, week_number, day_in_week,
		               date, start_time, notes, flag_reason, flag_note, created_at, updated_at
		 )
		 SELECT u.id, u.user_id, u.workout_id, COALESCE(w.name, ''),
		        u.enrollment_id, u.week_number, u.day_in_week,
		        u.date, to_char(u.start_time, 'HH24:MI'), u.notes, u.flag_reason, u.flag_note, u.created_at, u.updated_at
		 FROM updated u
		 LEFT JOIN workouts w ON w.id = u.workout_id`,
		id, userID, date, notes, flagReason, flagNote, startTime.Set, startTime.Value,
	), &sw)
	if err != nil {
		return nil, err
	}
	return &sw, nil
}

// Delete removes a scheduled workout owned by userID.
func (s *ScheduledWorkoutStore) Delete(ctx context.Context, id, userID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM scheduled_workouts WHERE id=$1 AND user_id=$2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// WeekAssignment pairs a workout (by rootID+version) with a day slot and calendar date.
type WeekAssignment struct {
	WorkoutRootID string
	Version       int
	DayInWeek     int    // 1-based position within the week
	Date          string // "YYYY-MM-DD"
}

// ScheduleWeek writes one ScheduledWorkout per assignment (all linked to the enrollment)
// and bumps enrollment.last_scheduled_week when weekNumber exceeds the current value.
// Scheduling a week that is already scheduled replaces it: each assignment moves the
// week's existing row for its day_in_week (keeping its id and notes) or inserts one,
// and the week's other rows are deleted. Rows a workout log points at are history and
// are left alone. All writes happen in a single transaction.
// The workout_id is resolved from (root_id, version) within the transaction, and
// only for a workout the user may see or the enrolled progression lists, written
// by its author or in a Marketplace progression; any other root is pgx.ErrNoRows.
func (s *ScheduledWorkoutStore) ScheduleWeek(
	ctx context.Context,
	userID, enrollmentID string,
	weekNumber int,
	assignments []WeekAssignment,
) ([]ScheduledWorkout, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	out := make([]ScheduledWorkout, 0, len(assignments))
	kept := make([]string, 0, len(assignments))
	for i, a := range assignments {
		dayInWeek := a.DayInWeek
		if dayInWeek == 0 {
			dayInWeek = i + 1
		}
		var sw ScheduledWorkout
		err := scanScheduledWorkout(tx.QueryRow(ctx,
			`WITH resolved AS (
			     SELECT w.id FROM workouts w WHERE root_id = $1::uuid AND version = $2
			       AND NOT EXISTS (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='workout' AND car.root_id=w.root_id AND car.owner_user_id <> $3::uuid)
			       AND EXISTS (SELECT 1 FROM progression_enrollments e JOIN progressions p ON p.id=e.progression_id
			                   WHERE e.id=$4::uuid AND e.user_id=$3 AND NOT EXISTS
			                    (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='progression' AND car.root_id=p.root_id AND car.owner_user_id <> $3::uuid))
			       AND (`+workoutVisibleTo("$3")+`
			            OR EXISTS (SELECT 1 FROM progression_enrollments e JOIN progressions p ON p.id=e.progression_id
			                       WHERE e.id=$4::uuid AND (p.created_by = w.created_by OR p.is_marketplace)
			                         AND EXISTS (SELECT 1 FROM `+progressionWorkoutRefs+` m WHERE lower(m[1]) = w.root_id::text))) LIMIT 1
			 ), existing AS (
			     SELECT sw.id FROM scheduled_workouts sw
			     WHERE sw.user_id = $3 AND sw.enrollment_id = $4::uuid
			       AND sw.week_number = $5 AND sw.day_in_week = $6
			       AND sw.id <> ALL($8::uuid[])
			       AND NOT EXISTS (SELECT 1 FROM workout_logs wl WHERE wl.scheduled_workout_id = sw.id AND wl.created_by = sw.user_id)
			     ORDER BY sw.created_at ASC LIMIT 1
			 ), updated AS (
			     UPDATE scheduled_workouts sw
			     SET workout_id = r.id, date = $7::date, updated_at = now()
			     FROM resolved r, existing x
			     WHERE sw.id = x.id
			     RETURNING sw.id, sw.user_id, sw.workout_id, sw.enrollment_id, sw.week_number, sw.day_in_week,
			               sw.date, sw.start_time, sw.notes, sw.flag_reason, sw.flag_note, sw.created_at, sw.updated_at
			 ), inserted AS (
			     INSERT INTO scheduled_workouts
			         (user_id, workout_id, enrollment_id, week_number, day_in_week, date)
			     SELECT $3, r.id, $4::uuid, $5, $6, $7::date
			     FROM resolved r
			     WHERE NOT EXISTS (SELECT 1 FROM existing)
			     RETURNING id, user_id, workout_id, enrollment_id, week_number, day_in_week,
			               date, start_time, notes, flag_reason, flag_note, created_at, updated_at
			 )
			 SELECT i.id, i.user_id, i.workout_id, COALESCE(w.name, ''),
			        i.enrollment_id, i.week_number, i.day_in_week,
			        i.date, to_char(i.start_time, 'HH24:MI'), i.notes, i.flag_reason, i.flag_note, i.created_at, i.updated_at
			 FROM (SELECT * FROM updated UNION ALL SELECT * FROM inserted) i
			 LEFT JOIN workouts w ON w.id = i.workout_id`,
			a.WorkoutRootID, a.Version, userID, enrollmentID, weekNumber, dayInWeek, a.Date, kept,
		), &sw)
		if err != nil {
			return nil, err
		}
		out = append(out, sw)
		kept = append(kept, sw.ID)
	}

	// Drop the week's rows this scheduling did not keep, so a moved workout is
	// not left behind on its old date.
	_, err = tx.Exec(ctx,
		`DELETE FROM scheduled_workouts sw
		 WHERE sw.user_id = $1 AND sw.enrollment_id = $2::uuid AND sw.week_number = $3
		   AND sw.id <> ALL($4::uuid[])
		   AND NOT EXISTS (SELECT 1 FROM workout_logs wl WHERE wl.scheduled_workout_id = sw.id AND wl.created_by = sw.user_id)`,
		userID, enrollmentID, weekNumber, kept,
	)
	if err != nil {
		return nil, err
	}

	// Bump last_scheduled_week if this week is further along.
	_, err = tx.Exec(ctx,
		`UPDATE progression_enrollments
		 SET last_scheduled_week = GREATEST(last_scheduled_week, $1), updated_at = now()
		 WHERE id = $2 AND user_id = $3`,
		weekNumber, enrollmentID, userID,
	)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}
