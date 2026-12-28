package db

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type WorkoutLog struct {
	ID                 string    `json:"id"`
	WorkoutID          *string   `json:"workout_id"`
	ScheduledWorkoutID *string   `json:"scheduled_workout_id"`
	GymID              *string   `json:"gym_id"`
	Date               time.Time `json:"date"`
	DurationSeconds    int       `json:"duration_seconds"`
	SessionMode        string    `json:"session_mode"`
	Notes              *string   `json:"notes"`
	SessionRPE         *int      `json:"session_rpe"`
	SessionLoad        *float64  `json:"session_load"`
	CreatedAt          time.Time `json:"created_at"`
	// TogetherSessionID ties the log to a together session.
	TogetherSessionID *string `json:"together_session_id"`
	Readiness
}

type WorkoutLogSummary struct {
	ID              string    `json:"id"`
	WorkoutID       *string   `json:"workout_id"`
	WorkoutName     string    `json:"workout_name"`
	Date            time.Time `json:"date"`
	DurationSeconds int       `json:"duration_seconds"`
	SessionMode     string    `json:"session_mode"`
	Notes           *string   `json:"notes"`
	SessionRPE      *int      `json:"session_rpe"`
	SessionLoad     *float64  `json:"session_load"`
	SetCount        int       `json:"set_count"`
	// Weight × reps over every set, both sides, each set converted from its own
	// unit; sets without a weight or reps (bodyweight, timed) add nothing.
	TotalVolumeLb float64   `json:"total_volume_lb"`
	TotalVolumeKg float64   `json:"total_volume_kg"`
	CreatedAt     time.Time `json:"created_at"`
}

// WorkoutLogFilter narrows ListFiltered. The zero value lists every log.
type WorkoutLogFilter struct {
	// WorkoutRootID keeps the logs of every version of one workout.
	WorkoutRootID string
	// Limit keeps only the newest N; 0 means no limit.
	Limit int
}

type SetLog struct {
	ID                   string   `json:"id"`
	ExerciseID           *string  `json:"exercise_id"`
	HistoryKey           *string  `json:"history_key,omitempty"`
	MovementName         string   `json:"movement_name"`
	SetNumber            int      `json:"set_number"`
	Weight               *float64 `json:"weight"`
	WeightUnit           string   `json:"weight_unit"`
	Reps                 *int     `json:"reps"`
	DurationSeconds      *int     `json:"duration_seconds"`
	Distance             *float64 `json:"distance"`
	DistanceUnit         *string  `json:"distance_unit"`
	BandBrand            *string  `json:"band_brand"`
	BandColor            *string  `json:"band_color"`
	RPE                  *int     `json:"rpe"`
	RIR                  *int     `json:"rir"`
	WeightRight          *float64 `json:"weight_right"`
	RepsRight            *int     `json:"reps_right"`
	DurationSecondsRight *int     `json:"duration_seconds_right"`
	DistanceRight        *float64 `json:"distance_right"`
	RPERight             *int     `json:"rpe_right"`
	RIRRight             *int     `json:"rir_right"`
	// The prescription shown when the set was logged; TargetWeight is in WeightUnit.
	TargetWeight *float64 `json:"target_weight"`
	TargetRepsLo *int     `json:"target_reps_lo"`
	TargetRepsHi *int     `json:"target_reps_hi"`
	TargetRirLo  *int     `json:"target_rir_lo"`
	TargetRirHi  *int     `json:"target_rir_hi"`
	// Why the set ended (see TerminationReasons); nil when not recorded.
	TerminationReason *string `json:"termination_reason"`
	// The exercise performed, and its equipment, when the set belonged to a
	// movement slot; nil otherwise.
	ChosenExerciseID *string `json:"chosen_exercise_id"`
	EquipmentType    *string `json:"equipment_type"`

	// ExerciseName is the name the user picked for this workout ("Air Squat"),
	// as opposed to the underlying movement ("Squat (Back Loaded)"). Set only by
	// the workout-log detail query.
	ExerciseName *string `json:"exercise_name,omitempty"`
	// Laterality is the workout exercise's, so a left- or right-only set can be
	// labelled. Set only by the workout-log detail query; nil for a free-form set.
	Laterality *string `json:"laterality,omitempty"`
}

type ExerciseNoteInput struct {
	ExerciseID   string `json:"exercise_id"`
	MovementName string `json:"movement_name"`
	Notes        string `json:"notes"`
}

type ExerciseNote struct {
	ID           string  `json:"id"`
	ExerciseID   *string `json:"exercise_id"`
	MovementName string  `json:"movement_name"`
	Notes        string  `json:"notes"`
}

type WorkoutLogDetail struct {
	ID              string         `json:"id"`
	WorkoutID       *string        `json:"workout_id"`
	WorkoutName     string         `json:"workout_name"`
	Date            time.Time      `json:"date"`
	DurationSeconds int            `json:"duration_seconds"`
	SessionMode     string         `json:"session_mode"`
	Notes           *string        `json:"notes"`
	SessionRPE      *int           `json:"session_rpe"`
	SessionLoad     *float64       `json:"session_load"`
	Sets            []SetLog       `json:"sets"`
	ExerciseNotes   []ExerciseNote `json:"exercise_notes"`
	CreatedAt       time.Time      `json:"created_at"`
	// The gym the session was logged at; both nil when none was picked.
	GymID   *string `json:"gym_id"`
	GymName *string `json:"gym_name"`
	// The together session the log was saved from, if any.
	TogetherSessionID *string `json:"together_session_id"`
	Readiness
}

type SetLogInput struct {
	ExerciseID           string   `json:"exercise_id"`
	MovementName         string   `json:"movement_name"`
	SetNumber            int      `json:"set_number"`
	Weight               *float64 `json:"weight"`
	WeightUnit           string   `json:"weight_unit"`
	Reps                 *int     `json:"reps"`
	DurationSeconds      *int     `json:"duration_seconds"`
	Distance             *float64 `json:"distance"`
	DistanceUnit         *string  `json:"distance_unit"`
	BandBrand            *string  `json:"band_brand"`
	BandColor            *string  `json:"band_color"`
	RPE                  *int     `json:"rpe"`
	RIR                  *int     `json:"rir"`
	WeightRight          *float64 `json:"weight_right"`
	RepsRight            *int     `json:"reps_right"`
	DurationSecondsRight *int     `json:"duration_seconds_right"`
	DistanceRight        *float64 `json:"distance_right"`
	RPERight             *int     `json:"rpe_right"`
	RIRRight             *int     `json:"rir_right"`
	// The prescription shown when the set was logged; TargetWeight is in WeightUnit.
	TargetWeight *float64 `json:"target_weight"`
	TargetRepsLo *int     `json:"target_reps_lo"`
	TargetRepsHi *int     `json:"target_reps_hi"`
	TargetRirLo  *int     `json:"target_rir_lo"`
	TargetRirHi  *int     `json:"target_rir_hi"`
	// Why the set ended (see TerminationReasons); nil when not recorded.
	TerminationReason *string `json:"termination_reason"`
	// The kind of set it was when logged (see SetTypes); nil when not recorded.
	SetType *string `json:"set_type"`
	// The exercise performed for a movement slot set, validated
	// against the slot's options; EquipmentType is snapshotted from it by the
	// server and never decoded from the client.
	ChosenExerciseID *string `json:"chosen_exercise_id"`
	EquipmentType    *string `json:"-"`
	// The exercise picked, for a set with no workout exercise to name it (one
	// added mid-session and not kept), or the alternative a set was logged as;
	// MovementName stays its history key.
	ExerciseName *string `json:"exercise_name"`
}

type WorkoutLogStore struct {
	pool *pgxpool.Pool
}

// ErrScheduledWorkoutNotOwned is returned when a log names a scheduled
// workout that belongs to someone other than the caller.
var ErrScheduledWorkoutNotOwned = errors.New("scheduled workout is not accessible")

// ErrWorkoutNotAccessible is returned when a log names a workout the caller
// may not see (workoutVisibleTo): the log would show them its name.
var ErrWorkoutNotAccessible = errors.New("workout is not accessible")

func NewWorkoutLogStore(pool *pgxpool.Pool) *WorkoutLogStore {
	return &WorkoutLogStore{pool: pool}
}

func (s *WorkoutLogStore) Create(ctx context.Context, workoutID *string, userID, sessionMode string,
	durationSeconds int, notes *string, sessionRPE *int, readiness Readiness, scheduledWorkoutID *string, gymID *string, sets []SetLogInput,
	exerciseNotes []ExerciseNoteInput,
) (WorkoutLog, error) {
	return s.CreateInSession(ctx, nil, workoutID, userID, sessionMode, durationSeconds, notes, sessionRPE, readiness,
		scheduledWorkoutID, gymID, sets, exerciseNotes)
}

// CreateInSession is Create for a log saved from together session
// togetherSessionID (nil for none, which is Create). Only someone who joined
// the session may name it, or the error is ErrTogetherNotParticipant; saving
// the log marks them finished in it with this log, in the same transaction.
func (s *WorkoutLogStore) CreateInSession(ctx context.Context, togetherSessionID *string, workoutID *string, userID, sessionMode string,
	durationSeconds int, notes *string, sessionRPE *int, readiness Readiness, scheduledWorkoutID *string, gymID *string, sets []SetLogInput,
	exerciseNotes []ExerciseNoteInput,
) (WorkoutLog, error) {
	log, _, err := s.CreateOnce(ctx, nil, togetherSessionID, workoutID, userID, sessionMode, durationSeconds, notes, sessionRPE,
		readiness, scheduledWorkoutID, gymID, sets, exerciseNotes, nil)
	return log, err
}

// CreateOnce is CreateInSession keyed by clientLogID, an id the client
// generated for this save. If userID already saved a log under that id
// — a retry after the first attempt committed but its response was lost — it
// returns that log with created false and stores nothing. A nil clientLogID
// always creates.
func (s *WorkoutLogStore) CreateOnce(ctx context.Context, clientLogID *string, togetherSessionID *string, workoutID *string, userID, sessionMode string,
	durationSeconds int, notes *string, sessionRPE *int, readiness Readiness, scheduledWorkoutID *string, gymID *string, sets []SetLogInput,
	exerciseNotes []ExerciseNoteInput, localWeekday *int,
) (WorkoutLog, bool, error) {
	if clientLogID != nil {
		log, err := s.byClientLogID(ctx, userID, *clientLogID)
		if err == nil {
			return log, false, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return WorkoutLog{}, false, err
		}
	}
	log, err := s.create(ctx, clientLogID, togetherSessionID, workoutID, userID, sessionMode, durationSeconds, notes, sessionRPE,
		readiness, scheduledWorkoutID, gymID, sets, exerciseNotes, localWeekday)
	if errors.Is(err, errClientLogIDTaken) {
		// A concurrent save under the same id committed first.
		log, err = s.byClientLogID(ctx, userID, *clientLogID)
		return log, false, err
	}
	return log, err == nil, err
}

// byClientLogID is userID's log saved under clientLogID, or pgx.ErrNoRows.
func (s *WorkoutLogStore) byClientLogID(ctx context.Context, userID, clientLogID string) (WorkoutLog, error) {
	var log WorkoutLog
	err := s.pool.QueryRow(ctx,
		`SELECT id, workout_id, scheduled_workout_id, gym_id, date, duration_seconds, session_mode, notes, session_rpe,
		        readiness_sleep, readiness_soreness, readiness_energy, created_at, together_session_id
		 FROM workout_logs WHERE created_by = $1 AND client_log_id = $2`,
		userID, clientLogID,
	).Scan(&log.ID, &log.WorkoutID, &log.ScheduledWorkoutID, &log.GymID, &log.Date, &log.DurationSeconds,
		&log.SessionMode, &log.Notes, &log.SessionRPE, &log.Sleep, &log.Soreness, &log.Energy, &log.CreatedAt, &log.TogetherSessionID)
	if err != nil {
		return WorkoutLog{}, err
	}
	log.SessionLoad = SessionLoad(log.SessionRPE, log.DurationSeconds)
	return log, nil
}

// errClientLogIDTaken is create's error when another log already holds its
// clientLogID.
var errClientLogIDTaken = errors.New("client log id already saved")

// create inserts the log; with a clientLogID already taken it is
// errClientLogIDTaken and stores nothing.
func (s *WorkoutLogStore) create(ctx context.Context, clientLogID *string, togetherSessionID *string, workoutID *string, userID, sessionMode string,
	durationSeconds int, notes *string, sessionRPE *int, readiness Readiness, scheduledWorkoutID *string, gymID *string, sets []SetLogInput,
	exerciseNotes []ExerciseNoteInput, localWeekday *int,
) (WorkoutLog, error) {
	if err := ValidateSessionRPE(sessionRPE); err != nil {
		return WorkoutLog{}, err
	}
	if err := readiness.Validate(); err != nil {
		return WorkoutLog{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return WorkoutLog{}, err
	}
	defer tx.Rollback(ctx)
	if gymID != nil && *gymID != "" {
		var allowed bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM gyms WHERE id=$1 AND (catalog_status='approved' OR created_by=$2))`, *gymID, userID).Scan(&allowed); err != nil {
			return WorkoutLog{}, err
		}
		if !allowed {
			return WorkoutLog{}, ErrGymNotAccessible
		}
	}
	if workoutID != nil && *workoutID != "" {
		var visible bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM workouts w WHERE w.id=$1 AND NOT EXISTS
			 (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='workout' AND car.root_id=w.root_id AND car.owner_user_id <> $2::uuid)
			 AND `+workoutVisibleTo("$2")+`)`, *workoutID, userID).Scan(&visible); err != nil {
			return WorkoutLog{}, err
		}
		if !visible {
			return WorkoutLog{}, ErrWorkoutNotAccessible
		}
	}
	if scheduledWorkoutID != nil && *scheduledWorkoutID != "" {
		var owned bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM scheduled_workouts WHERE id=$1 AND user_id=$2)`, *scheduledWorkoutID, userID).Scan(&owned); err != nil {
			return WorkoutLog{}, err
		}
		if !owned {
			return WorkoutLog{}, ErrScheduledWorkoutNotOwned
		}
	}
	if togetherSessionID != nil {
		if err := lockTogetherParticipant(ctx, tx, *togetherSessionID, userID); err != nil {
			return WorkoutLog{}, err
		}
	}

	var log WorkoutLog
	err = tx.QueryRow(ctx,
		`INSERT INTO workout_logs (workout_id, created_by, duration_seconds, session_mode, notes, scheduled_workout_id, gym_id, session_rpe,
		                           readiness_sleep, readiness_soreness, readiness_energy, together_session_id, client_log_id)
		 VALUES (NULLIF($1,'')::uuid, $2, $3, $4, $5, NULLIF($6,'')::uuid, NULLIF($7,'')::uuid, $8, $9, $10, $11, $12, $13)
		 ON CONFLICT (created_by, client_log_id) WHERE client_log_id IS NOT NULL DO NOTHING
		 RETURNING id, workout_id, scheduled_workout_id, gym_id, date, duration_seconds, session_mode, notes, session_rpe,
		           readiness_sleep, readiness_soreness, readiness_energy, created_at, together_session_id`,
		workoutID, userID, durationSeconds, sessionMode, notes, scheduledWorkoutID, gymID, sessionRPE,
		readiness.Sleep, readiness.Soreness, readiness.Energy, togetherSessionID, clientLogID,
	).Scan(&log.ID, &log.WorkoutID, &log.ScheduledWorkoutID, &log.GymID, &log.Date, &log.DurationSeconds,
		&log.SessionMode, &log.Notes, &log.SessionRPE, &log.Sleep, &log.Soreness, &log.Energy, &log.CreatedAt, &log.TogetherSessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return WorkoutLog{}, errClientLogIDTaken
	}
	if err != nil {
		return WorkoutLog{}, err
	}
	log.SessionLoad = SessionLoad(log.SessionRPE, log.DurationSeconds)

	sets = slices.Clone(sets)
	if err := resolveSlotChoices(ctx, tx, userID, sets); err != nil {
		return WorkoutLog{}, err
	}
	for _, s := range sets {
		if err := s.NormalizeEffort(); err != nil {
			return WorkoutLog{}, err
		}
		if err := s.ValidateSetType(); err != nil {
			return WorkoutLog{}, err
		}
		if err := s.ValidateTerminationReason(); err != nil {
			return WorkoutLog{}, err
		}
		if log.WorkoutID == nil {
			// A free-form session has no prescription to snapshot.
			s.TargetWeight, s.TargetRepsLo, s.TargetRepsHi, s.TargetRirLo, s.TargetRirHi = nil, nil, nil, nil, nil
		}
		weightUnit := s.WeightUnit
		if weightUnit == "" {
			weightUnit = "lb"
		}
		_, err = tx.Exec(ctx,
			`INSERT INTO set_logs
			 (workout_log_id, exercise_id, movement_name, set_number,
			  weight, weight_unit, reps, duration_seconds, distance, distance_unit,
			  band_brand, band_color, rpe,
			  weight_right, reps_right, duration_seconds_right, distance_right, rpe_right,
			  rir, rir_right,
			  target_weight, target_reps_lo, target_reps_hi, target_rir_lo, target_rir_hi,
			  termination_reason, set_type, chosen_exercise_id, equipment_type, exercise_name)
			 VALUES ($1, NULLIF($2,'')::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20,
			         $21, $22, $23, $24, $25, $26, $27, $28, $29, NULLIF(BTRIM($30), ''))`,
			log.ID, s.ExerciseID, s.MovementName, s.SetNumber,
			s.Weight, weightUnit, s.Reps, s.DurationSeconds, s.Distance, s.DistanceUnit,
			s.BandBrand, s.BandColor, s.RPE,
			s.WeightRight, s.RepsRight, s.DurationSecondsRight, s.DistanceRight, s.RPERight,
			s.RIR, s.RIRRight,
			s.TargetWeight, s.TargetRepsLo, s.TargetRepsHi, s.TargetRirLo, s.TargetRirHi,
			s.TerminationReason, s.SetType, s.ChosenExerciseID, s.EquipmentType, s.ExerciseName,
		)
		if err != nil {
			return WorkoutLog{}, err
		}
	}

	for _, n := range exerciseNotes {
		if n.Notes == "" {
			continue
		}
		_, err = tx.Exec(ctx,
			`INSERT INTO exercise_log_notes (workout_log_id, exercise_id, movement_name, notes)
			 VALUES ($1, NULLIF($2,'')::uuid, $3, $4)`,
			log.ID, n.ExerciseID, n.MovementName, n.Notes,
		)
		if err != nil {
			return WorkoutLog{}, err
		}
	}

	// Auto-increment completed_count for any matching queued workout this week.
	// A workout pinned to weekdays also settles one pinned day: the
	// device's weekday when it is pinned and open, else the week's first open
	// pinned day, so one done off its day still counts once.
	if workoutID != nil && *workoutID != "" {
		_, err = tx.Exec(ctx, `
			UPDATE queued_workouts
			SET completed_count = LEAST(completed_count + 1, times_per_week),
			    done_weekdays = array_remove(array_append(done_weekdays, (
			        SELECT d FROM unnest(weekdays) d
			        WHERE d <> ALL(done_weekdays) AND d <> ALL(skipped_weekdays)
			        ORDER BY COALESCE(d = $3::int, false) DESC, d
			        LIMIT 1)), NULL),
			    updated_at = now()
			WHERE user_id = $1
			  AND week_start = (CURRENT_DATE - EXTRACT(DOW FROM CURRENT_DATE)::int)::date
			  AND workout_id IS NOT NULL
			  AND workout_id IN (
			      SELECT id FROM workouts
			      WHERE root_id = (SELECT root_id FROM workouts WHERE id = $2::uuid)
			  )
			  AND completed_count < times_per_week`,
			userID, *workoutID, localWeekday,
		)
		if err != nil {
			return WorkoutLog{}, err
		}
	}

	if togetherSessionID != nil {
		if err := finishTogetherWithLog(ctx, tx, *togetherSessionID, userID, log.ID, time.Now()); err != nil {
			return WorkoutLog{}, err
		}
	}

	if err = tx.Commit(ctx); err != nil {
		return WorkoutLog{}, err
	}
	return log, nil
}

func (s *WorkoutLogStore) List(ctx context.Context, userID string) ([]WorkoutLogSummary, error) {
	return s.ListFiltered(ctx, userID, WorkoutLogFilter{})
}

// logVolumeLbSQL and logVolumeKgSQL total a log's volume over its set_logs
// sl in each unit: weight × reps over every set, both sides, each set
// converted from its own unit, to one decimal place.
const (
	logVolumeLbSQL = `ROUND(COALESCE(SUM(
		            COALESCE(CASE WHEN sl.weight_unit = 'kg' THEN sl.weight / 0.45359237 ELSE sl.weight END * sl.reps, 0)
		          + COALESCE(CASE WHEN sl.weight_unit = 'kg' THEN sl.weight_right / 0.45359237 ELSE sl.weight_right END * sl.reps_right, 0)
		        ), 0)::numeric, 1)::float8`
	logVolumeKgSQL = `ROUND(COALESCE(SUM(
		            COALESCE(CASE WHEN sl.weight_unit = 'lb' THEN sl.weight * 0.45359237 ELSE sl.weight END * sl.reps, 0)
		          + COALESCE(CASE WHEN sl.weight_unit = 'lb' THEN sl.weight_right * 0.45359237 ELSE sl.weight_right END * sl.reps_right, 0)
		        ), 0)::numeric, 1)::float8`
)

// ListFiltered is the user's logs, newest first, narrowed by filter.
func (s *WorkoutLogStore) ListFiltered(ctx context.Context, userID string, filter WorkoutLogFilter) ([]WorkoutLogSummary, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT wl.id, wl.workout_id,
		        CASE WHEN wl.workout_id IS NULL THEN 'Free Form' ELSE COALESCE(w.name, 'Deleted Workout') END,
		        wl.date, wl.duration_seconds, wl.session_mode, wl.notes, wl.session_rpe, wl.created_at,
		        COUNT(sl.id)::int, `+logVolumeLbSQL+`, `+logVolumeKgSQL+`
		 FROM workout_logs wl
		 LEFT JOIN workouts w ON w.id = wl.workout_id
		 LEFT JOIN set_logs sl ON sl.workout_log_id = wl.id
		 WHERE wl.created_by = $1
		   AND ($2::text = '' OR w.root_id::text = $2::text)
		 GROUP BY wl.id, w.name
		 ORDER BY wl.date DESC
		 LIMIT NULLIF($3::int, 0)`,
		userID, filter.WorkoutRootID, filter.Limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []WorkoutLogSummary
	for rows.Next() {
		var r WorkoutLogSummary
		if err := rows.Scan(&r.ID, &r.WorkoutID, &r.WorkoutName, &r.Date,
			&r.DurationSeconds, &r.SessionMode, &r.Notes, &r.SessionRPE, &r.CreatedAt, &r.SetCount,
			&r.TotalVolumeLb, &r.TotalVolumeKg); err != nil {
			return nil, err
		}
		r.SessionLoad = SessionLoad(r.SessionRPE, r.DurationSeconds)
		results = append(results, r)
	}
	if results == nil {
		results = []WorkoutLogSummary{}
	}
	return results, nil
}

// WorkoutHistorySummary is a single session for a specific workout, enriched with
// the workout version number and the exercise names that were in the workout at that time.
type WorkoutHistorySummary struct {
	ID              string    `json:"id"`
	WorkoutID       string    `json:"workout_id"`
	WorkoutName     string    `json:"workout_name"`
	WorkoutVersion  int       `json:"workout_version"`
	ExerciseNames   []string  `json:"exercise_names"`
	Date            time.Time `json:"date"`
	DurationSeconds int       `json:"duration_seconds"`
	SessionMode     string    `json:"session_mode"`
	Notes           *string   `json:"notes"`
	SessionRPE      *int      `json:"session_rpe"`
	SessionLoad     *float64  `json:"session_load"`
	SetCount        int       `json:"set_count"`
	CreatedAt       time.Time `json:"created_at"`
}

// ListForWorkout returns all workout logs for every version of the workout identified
// by workoutID (any version's UUID), scoped to the authenticated user.
// Each row includes the workout version number and the exercises logged in that session.
func (s *WorkoutLogStore) ListForWorkout(ctx context.Context, workoutID, userID string) ([]WorkoutHistorySummary, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT wl.id, wl.workout_id, COALESCE(w.name, ''), w.version,
		        wl.date, wl.duration_seconds, wl.session_mode, wl.notes, wl.session_rpe, wl.created_at,
		        (SELECT COUNT(*)::int FROM set_logs WHERE workout_log_id = wl.id),
		        COALESCE((
		            SELECT ARRAY_AGG(performed.display_name ORDER BY performed.section_order, performed.sort_order, performed.logged_at, performed.display_name)
		            FROM (
		                SELECT DISTINCT ON (COALESCE(sl.exercise_id::text, 'free:' || BTRIM(sl.movement_name)))
		                    COALESCE(
		                        NULLIF(BTRIM(sl.movement_name), ''),
		                        NULLIF(BTRIM(we.exercise_name), ''),
		                        NULLIF(BTRIM(we.movement_name), ''),
		                        'Unknown Exercise'
		                    ) AS display_name,
		                    COALESCE(ws.sort_order, CASE we.section WHEN 'warmup' THEN 0 WHEN 'main' THEN 1 WHEN 'cooldown' THEN 2 ELSE 3 END) AS section_order,
		                    COALESCE(we.sort_order, 0) AS sort_order,
		                    sl.created_at AS logged_at
		                FROM set_logs sl
		                LEFT JOIN workout_exercises we
		                    ON we.id = sl.exercise_id AND we.workout_id = wl.workout_id
		                LEFT JOIN workout_sections ws
		                    ON ws.id = we.section_id AND ws.workout_id = we.workout_id
		                WHERE sl.workout_log_id = wl.id
		                ORDER BY COALESCE(sl.exercise_id::text, 'free:' || BTRIM(sl.movement_name)), sl.created_at, sl.id
		            ) performed
		        ), ARRAY[]::text[])
		 FROM workout_logs wl
		 JOIN workouts w ON w.id = wl.workout_id
		 WHERE w.root_id = (SELECT root_id FROM workouts WHERE id = $1)
		   AND wl.created_by = $2
		 ORDER BY wl.date DESC`,
		workoutID, userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []WorkoutHistorySummary
	for rows.Next() {
		var r WorkoutHistorySummary
		if err := rows.Scan(
			&r.ID, &r.WorkoutID, &r.WorkoutName, &r.WorkoutVersion,
			&r.Date, &r.DurationSeconds, &r.SessionMode, &r.Notes, &r.SessionRPE, &r.CreatedAt,
			&r.SetCount, &r.ExerciseNames,
		); err != nil {
			return nil, err
		}
		r.SessionLoad = SessionLoad(r.SessionRPE, r.DurationSeconds)
		results = append(results, r)
	}
	if results == nil {
		results = []WorkoutHistorySummary{}
	}
	return results, rows.Err()
}

// historyKeySQL keys a set log (aliased sl, its workout exercise we) by stable
// movement identity, so history spans every workout the user has logged it in.
// movementNameSQL is the matching display name. Every per-movement history
// query shares the pair so they agree on what counts as the same movement.
const historyKeySQL = `COALESCE(
		    'name:' || NULLIF(LOWER(BTRIM(sl.movement_name)), ''),
		    'movement:' || we.movement_id::text,
		    'name:' || NULLIF(LOWER(BTRIM(we.exercise_name)), ''),
		    'name:' || NULLIF(LOWER(BTRIM(we.movement_name)), ''),
		    'exercise:' || sl.exercise_id::text
		)`

const movementNameSQL = `COALESCE(
		    NULLIF(BTRIM(sl.movement_name), ''),
		    NULLIF(BTRIM(we.exercise_name), ''),
		    NULLIF(BTRIM(we.movement_name), ''),
		    sl.exercise_id::text
		)`

// singleDumbbellNames and legByLegNames start a word of an exercise's name, as
// dumbbellNameSQL writes it. The app keeps the same lists (`DumbbellTotal`);
// TestDumbbellNames_MatchTheApp compares them.
//
// A dumbbell exercise uses two dumbbells unless its name has one of
// singleDumbbellNames, or its pose's load is `single`.
var singleDumbbellNames = []string{
	"single arm", "one arm", "single dumbbell", "one dumbbell", "goblet", "suitcase", "waiter",
	"concentration curl", "wrist curl", "pronation", "supination", "side lying", "side bend",
	"windmill", "chainsaw row", "bird dog", "overhead tricep", "overhead extension", "pullover",
	"pull over", "sumo", "hip thrust", "single leg glute bridge", "pull up", "pullup", "chin up",
	"chinup", "dip", "russian twist", "turkish get up",
}

// legByLegNames are lifts whose two logged sides are two legs, each its own
// set, rather than the two dumbbells of one set. They never join.
var legByLegNames = []string{
	"lunge", "split squat", "step up", "single leg", "one leg", "kickstand",
}

// dumbbellNameSQL is r.name lowercased with a space before every word and
// nothing else between them, so "Single-Arm Row" is " single arm row".
const dumbbellNameSQL = `(' ' || LTRIM(REGEXP_REPLACE(LOWER(r.name), '[^a-z0-9]+', ' ', 'g')))`

// exerciseByNameSQL is column of the exercise that a workout exercise (aliased
// we, logged in wl) names: a catalog exercise or one of the logger's own, the
// one with the same equipment first. NULL for a slot, or when none matches.
func exerciseByNameSQL(column string) string {
	return `(SELECT x.` + column + ` FROM exercises x
		          WHERE we.slot_kind = 'exercise'
		            AND LOWER(x.name) = LOWER(we.exercise_name) AND x.deleted_at IS NULL
		            AND (NOT x.is_custom OR x.created_by = wl.created_by)
		          ORDER BY (x.resistance_type IS NOT DISTINCT FROM we.resistance_type
		                AND x.weight_type IS NOT DISTINCT FROM we.weight_type) DESC,
		                x.is_custom, x.created_at
		          LIMIT 1)`
}

// twoDumbbellsSQL is whether a set log (aliased sl, its workout exercise we,
// its workout log wl) was done with a dumbbell in each hand, so its two sides
// are one set (E1RMSet.Joined). It reads the exercise the set chose, else its
// workout exercise, with the pose resolved as the workout's is (family, else
// movement). False for a set with neither.
var twoDumbbellsSQL = `COALESCE((SELECT r.weight_type = 'dumbbell'
		         AND ` + dumbbellNameSQL + ` !~ ' (` + strings.Join(slices.Concat(singleDumbbellNames, legByLegNames), "|") + `)'
		         AND (CASE WHEN f.id IS NULL OR (NOT f.is_custom AND f.pose_status = 'reviewed')
		              THEN COALESCE(f.pose, mv.pose) ELSE f.pose END) ->> 'load' IS DISTINCT FROM 'single'
		  FROM (SELECT x.name, x.weight_type, x.family_id, x.movement_id FROM exercises x WHERE x.id = sl.chosen_exercise_id
		        UNION ALL
		        SELECT we.exercise_name, we.weight_type, COALESCE(we.family_id, ` + exerciseByNameSQL("family_id") + `), we.movement_id
		        WHERE sl.chosen_exercise_id IS NULL AND we.id IS NOT NULL) r
		  LEFT JOIN exercise_families f ON f.id = r.family_id
		  LEFT JOIN movements mv ON mv.id = r.movement_id
		  LIMIT 1), false)`

// LatestSetsPerExercise returns the most recent logged sets for every movement
// the user has ever performed, keyed by stable movement identity when available.
//
// History deliberately spans all of the user's workouts. It used to be
// confined to the current workout's lineage via `w.root_id`, which meant an
// exercise newly added to a workout showed no previous weights even when the
// user had done that exact movement days earlier somewhere else. Dropping the
// `workouts` join also lets free-form sessions — whose logs have a NULL
// workout_id, and were excluded by that inner join — count as history.
func (s *WorkoutLogStore) LatestSetsPerExercise(ctx context.Context, userID string) ([]SetLog, error) {
	rows, err := s.pool.Query(ctx,
		`WITH resolved_logs AS (
		    SELECT sl.*,
		           `+historyKeySQL+` AS history_key,
		           `+movementNameSQL+` AS resolved_movement_name,
		           wl.date AS workout_date
		    FROM set_logs sl
		    JOIN workout_logs wl ON wl.id = sl.workout_log_id
		    LEFT JOIN workout_exercises we ON we.id = sl.exercise_id
		    WHERE wl.created_by = $1
		), latest_session_per_movement AS (
		    SELECT DISTINCT ON (history_key) history_key, workout_log_id
		    FROM resolved_logs
		    WHERE history_key IS NOT NULL
		    ORDER BY history_key, workout_date DESC
		)
		SELECT sl.id, sl.exercise_id::text, sl.history_key, sl.resolved_movement_name, sl.set_number,
		       sl.weight, sl.weight_unit, sl.reps, sl.duration_seconds,
		       sl.distance, sl.distance_unit, sl.band_brand, sl.band_color, sl.rpe,
		       sl.weight_right, sl.reps_right, sl.duration_seconds_right, sl.distance_right, sl.rpe_right,
		       sl.rir, sl.rir_right,
		       sl.target_weight, sl.target_reps_lo, sl.target_reps_hi, sl.target_rir_lo, sl.target_rir_hi, sl.termination_reason,
		       sl.chosen_exercise_id::text, sl.equipment_type
		FROM resolved_logs sl
		JOIN latest_session_per_movement lm
		    ON lm.workout_log_id = sl.workout_log_id
		    AND lm.history_key = sl.history_key
		ORDER BY sl.history_key, sl.set_number`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []SetLog
	for rows.Next() {
		var sl SetLog
		if err := rows.Scan(&sl.ID, &sl.ExerciseID, &sl.HistoryKey, &sl.MovementName, &sl.SetNumber,
			&sl.Weight, &sl.WeightUnit, &sl.Reps, &sl.DurationSeconds,
			&sl.Distance, &sl.DistanceUnit, &sl.BandBrand, &sl.BandColor, &sl.RPE,
			&sl.WeightRight, &sl.RepsRight, &sl.DurationSecondsRight, &sl.DistanceRight, &sl.RPERight,
			&sl.RIR, &sl.RIRRight,
			&sl.TargetWeight, &sl.TargetRepsLo, &sl.TargetRepsHi, &sl.TargetRirLo, &sl.TargetRirHi, &sl.TerminationReason,
			&sl.ChosenExerciseID, &sl.EquipmentType); err != nil {
			return nil, err
		}
		results = append(results, sl)
	}
	if results == nil {
		results = []SetLog{}
	}
	return results, rows.Err()
}

func (s *WorkoutLogStore) BestSetsPerExercise(ctx context.Context, userID string) ([]SetLog, error) {
	rows, err := s.pool.Query(ctx,
		`WITH resolved_logs AS (
		    SELECT sl.*,
		           `+historyKeySQL+` AS history_key,
		           `+movementNameSQL+` AS resolved_movement_name,
		           CASE WHEN sl.weight_unit = 'lb' THEN sl.weight * 0.45359237 ELSE sl.weight END AS weight_kg,
		           CASE WHEN sl.weight_unit = 'lb' THEN sl.weight_right * 0.45359237 ELSE sl.weight_right END AS weight_right_kg
		    FROM set_logs sl
		    JOIN workout_logs wl ON wl.id = sl.workout_log_id
		    LEFT JOIN workout_exercises we ON we.id = sl.exercise_id
		    WHERE wl.created_by = $1
		      AND sl.weight IS NOT NULL
		), best_set_per_movement AS (
		    SELECT DISTINCT ON (history_key) *
		    FROM resolved_logs
		    WHERE history_key IS NOT NULL
		    ORDER BY history_key, GREATEST(weight_kg, weight_right_kg) DESC, created_at DESC, id
		)
		SELECT sl.id, sl.exercise_id::text, sl.history_key, sl.resolved_movement_name, sl.set_number,
		       sl.weight, sl.weight_unit, sl.reps, sl.duration_seconds,
		       sl.distance, sl.distance_unit, sl.band_brand, sl.band_color, sl.rpe,
		       sl.weight_right, sl.reps_right, sl.duration_seconds_right, sl.distance_right, sl.rpe_right,
		       sl.rir, sl.rir_right,
		       sl.target_weight, sl.target_reps_lo, sl.target_reps_hi, sl.target_rir_lo, sl.target_rir_hi, sl.termination_reason,
		       sl.chosen_exercise_id::text, sl.equipment_type
		FROM best_set_per_movement sl
		ORDER BY sl.history_key`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []SetLog
	for rows.Next() {
		var sl SetLog
		if err := rows.Scan(&sl.ID, &sl.ExerciseID, &sl.HistoryKey, &sl.MovementName, &sl.SetNumber,
			&sl.Weight, &sl.WeightUnit, &sl.Reps, &sl.DurationSeconds,
			&sl.Distance, &sl.DistanceUnit, &sl.BandBrand, &sl.BandColor, &sl.RPE,
			&sl.WeightRight, &sl.RepsRight, &sl.DurationSecondsRight, &sl.DistanceRight, &sl.RPERight,
			&sl.RIR, &sl.RIRRight,
			&sl.TargetWeight, &sl.TargetRepsLo, &sl.TargetRepsHi, &sl.TargetRirLo, &sl.TargetRirHi, &sl.TerminationReason,
			&sl.ChosenExerciseID, &sl.EquipmentType); err != nil {
			return nil, err
		}
		results = append(results, sl)
	}
	if results == nil {
		results = []SetLog{}
	}
	return results, rows.Err()
}

func (s *WorkoutLogStore) GetDetail(ctx context.Context, id, userID string) (WorkoutLogDetail, error) {
	var d WorkoutLogDetail
	err := s.pool.QueryRow(ctx,
		`SELECT wl.id, wl.workout_id,
		        CASE WHEN wl.workout_id IS NULL THEN 'Free Form' ELSE COALESCE(w.name, 'Deleted Workout') END,
		        wl.date, wl.duration_seconds, wl.session_mode, wl.notes, wl.session_rpe,
		        wl.readiness_sleep, wl.readiness_soreness, wl.readiness_energy, wl.created_at,
		        wl.gym_id::text, g.name, wl.together_session_id::text
		 FROM workout_logs wl
		 LEFT JOIN workouts w ON w.id = wl.workout_id
		 LEFT JOIN gyms g ON g.id = wl.gym_id
		 WHERE wl.id = $1 AND wl.created_by = $2`,
		id, userID,
	).Scan(&d.ID, &d.WorkoutID, &d.WorkoutName, &d.Date,
		&d.DurationSeconds, &d.SessionMode, &d.Notes, &d.SessionRPE,
		&d.Sleep, &d.Soreness, &d.Energy, &d.CreatedAt,
		&d.GymID, &d.GymName, &d.TogetherSessionID)
	if err != nil {
		return WorkoutLogDetail{}, err
	}
	d.SessionLoad = SessionLoad(d.SessionRPE, d.DurationSeconds)

	rows, err := s.pool.Query(ctx,
		`SELECT sl.id, sl.exercise_id::text,
		        COALESCE(NULLIF(BTRIM(sl.movement_name), ''), NULLIF(BTRIM(we.exercise_name), ''),
		                 NULLIF(BTRIM(we.movement_name), ''), 'Unknown Exercise'),
		        sl.set_number, sl.weight, sl.weight_unit, sl.reps, sl.duration_seconds, sl.distance, sl.distance_unit,
		        sl.band_brand, sl.band_color, sl.rpe,
		        sl.weight_right, sl.reps_right, sl.duration_seconds_right, sl.distance_right, sl.rpe_right,
		        sl.rir, sl.rir_right,
		        sl.target_weight, sl.target_reps_lo, sl.target_reps_hi, sl.target_rir_lo, sl.target_rir_hi, sl.termination_reason,
		        sl.chosen_exercise_id::text, sl.equipment_type,
		        -- A slot is titled after its movement or family; the set's own
		        -- name is the exercise picked for it.
		        -- A set logged as one of the exercise's alternatives is named
		        -- after it.
		        -- A set that carries its own name (an alternative it was
		        -- logged as, or an exercise with no workout exercise) keeps it.
		        CASE WHEN we.slot_kind IN ('movement', 'family', 'body_area') THEN NULLIF(BTRIM(sl.movement_name), '')
		             WHEN EXISTS (SELECT 1 FROM workout_exercise_alternatives wea
		                          WHERE wea.workout_exercise_id = we.id
		                            AND LOWER(BTRIM(wea.movement_name)) = LOWER(BTRIM(sl.movement_name))) THEN BTRIM(sl.movement_name)
		             ELSE COALESCE(sl.exercise_name, NULLIF(BTRIM(we.exercise_name), '')) END,
		        we.laterality
		 FROM set_logs sl
		 LEFT JOIN workout_exercises we ON we.id = sl.exercise_id
		 LEFT JOIN workout_sections ws ON ws.id = we.section_id AND ws.workout_id = we.workout_id
		 WHERE sl.workout_log_id = $1
		 ORDER BY COALESCE(ws.sort_order, CASE we.section WHEN 'warmup' THEN 0 WHEN 'main' THEN 1 WHEN 'cooldown' THEN 2 ELSE 3 END),
		          we.sort_order,
		          -- Sets with no workout exercise (added mid-session, or free
		          -- form) keep the order they were logged in.
		          CASE WHEN we.id IS NULL THEN sl.set_number END,
		          COALESCE(NULLIF(BTRIM(sl.movement_name), ''), NULLIF(BTRIM(we.exercise_name), ''),
		                   NULLIF(BTRIM(we.movement_name), ''), 'Unknown Exercise'),
		          sl.set_number, sl.created_at`,
		id,
	)
	if err != nil {
		return WorkoutLogDetail{}, err
	}
	defer rows.Close()

	d.Sets = []SetLog{}
	for rows.Next() {
		var sl SetLog
		if err := rows.Scan(&sl.ID, &sl.ExerciseID, &sl.MovementName, &sl.SetNumber,
			&sl.Weight, &sl.WeightUnit, &sl.Reps, &sl.DurationSeconds,
			&sl.Distance, &sl.DistanceUnit, &sl.BandBrand, &sl.BandColor, &sl.RPE,
			&sl.WeightRight, &sl.RepsRight, &sl.DurationSecondsRight, &sl.DistanceRight, &sl.RPERight,
			&sl.RIR, &sl.RIRRight,
			&sl.TargetWeight, &sl.TargetRepsLo, &sl.TargetRepsHi, &sl.TargetRirLo, &sl.TargetRirHi, &sl.TerminationReason,
			&sl.ChosenExerciseID, &sl.EquipmentType,
			&sl.ExerciseName, &sl.Laterality); err != nil {
			return WorkoutLogDetail{}, err
		}
		d.Sets = append(d.Sets, sl)
	}

	noteRows, err := s.pool.Query(ctx,
		`SELECT eln.id, eln.exercise_id::text,
		        COALESCE(NULLIF(BTRIM(eln.movement_name), ''), NULLIF(BTRIM(we.exercise_name), ''),
		                 NULLIF(BTRIM(we.movement_name), ''), 'Unknown Exercise'),
		        eln.notes
		 FROM exercise_log_notes eln
		 LEFT JOIN workout_exercises we ON we.id = eln.exercise_id
		 LEFT JOIN workout_sections ws ON ws.id = we.section_id AND ws.workout_id = we.workout_id
		 WHERE eln.workout_log_id = $1
		 ORDER BY COALESCE(ws.sort_order, CASE we.section WHEN 'warmup' THEN 0 WHEN 'main' THEN 1 WHEN 'cooldown' THEN 2 ELSE 3 END),
		          we.sort_order, eln.created_at`,
		id,
	)
	if err != nil {
		return WorkoutLogDetail{}, err
	}
	defer noteRows.Close()

	d.ExerciseNotes = []ExerciseNote{}
	for noteRows.Next() {
		var n ExerciseNote
		if err := noteRows.Scan(&n.ID, &n.ExerciseID, &n.MovementName, &n.Notes); err != nil {
			return WorkoutLogDetail{}, err
		}
		d.ExerciseNotes = append(d.ExerciseNotes, n)
	}
	return d, noteRows.Err()
}
