package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// QA history seeding (staging only): lets automated QA create the *past* a
// verification check needs — a movement with weeks of sessions for the
// progress chart, queued weeks it mostly skipped for the schedule card — which
// no client can write, because every log is stamped with the time it is saved.
// Everything is relative ("days ago", "weeks ago") and resolved by the
// database, so the dates line up with the same CURRENT_DATE the readers use.

// QAHistory limits keep one call from flooding staging.
const (
	QAHistoryMaxDaysAgo     = 365
	QAHistoryMaxWeeksAgo    = 52
	QAHistoryMaxSessions    = 60
	QAHistoryMaxSetsPerSess = 20
	QAHistoryMaxQueuedWeeks = 12
	QAHistoryMaxBodyweights = 60
)

var ErrQAHistoryWorkout = errors.New("workout_id must be a workout the QA user created")

type QAHistory struct {
	WorkoutID   string                `json:"workout_id"`
	Sessions    []QAHistorySession    `json:"sessions"`
	QueuedWeeks []QAHistoryQueued     `json:"queued_weeks"`
	Bodyweights []QAHistoryBodyweight `json:"bodyweights"`
}

type QAHistorySession struct {
	DaysAgo int           `json:"days_ago"`
	Sets    []SetLogInput `json:"sets"`
}

type QAHistoryQueued struct {
	WeeksAgo     int `json:"weeks_ago"`
	TimesPerWeek int `json:"times_per_week"`
}

type QAHistoryBodyweight struct {
	DaysAgo int     `json:"days_ago"`
	Weight  float64 `json:"weight"`
	Unit    string  `json:"unit"`
}

type QAHistoryResult struct {
	WorkoutLogIDs    []string `json:"workout_log_ids"`
	QueuedWorkoutIDs []string `json:"queued_workout_ids"`
	BodyweightIDs    []string `json:"bodyweight_ids"`
}

// Validate checks shape and limits; ownership is checked in Seed.
func (h *QAHistory) Validate() error {
	if len(h.Sessions) == 0 && len(h.QueuedWeeks) == 0 && len(h.Bodyweights) == 0 {
		return errors.New("nothing to seed: give sessions, queued_weeks or bodyweights")
	}
	if (len(h.Sessions) > 0 || len(h.QueuedWeeks) > 0) && h.WorkoutID == "" {
		return errors.New("sessions and queued_weeks need workout_id")
	}
	switch {
	case len(h.Sessions) > QAHistoryMaxSessions:
		return fmt.Errorf("at most %d sessions", QAHistoryMaxSessions)
	case len(h.QueuedWeeks) > QAHistoryMaxQueuedWeeks:
		return fmt.Errorf("at most %d queued_weeks", QAHistoryMaxQueuedWeeks)
	case len(h.Bodyweights) > QAHistoryMaxBodyweights:
		return fmt.Errorf("at most %d bodyweights", QAHistoryMaxBodyweights)
	}
	for i, s := range h.Sessions {
		if s.DaysAgo < 1 || s.DaysAgo > QAHistoryMaxDaysAgo {
			return fmt.Errorf("sessions[%d].days_ago must be 1–%d", i, QAHistoryMaxDaysAgo)
		}
		if len(s.Sets) == 0 || len(s.Sets) > QAHistoryMaxSetsPerSess {
			return fmt.Errorf("sessions[%d] needs 1–%d sets", i, QAHistoryMaxSetsPerSess)
		}
		for j := range s.Sets {
			set := &h.Sessions[i].Sets[j]
			if set.MovementName == "" {
				return fmt.Errorf("sessions[%d].sets[%d] needs movement_name", i, j)
			}
			if set.ChosenExerciseID != nil {
				return fmt.Errorf("sessions[%d].sets[%d]: chosen_exercise_id is not supported", i, j)
			}
			for _, check := range []func() error{set.NormalizeEffort, set.ValidateSetType, set.ValidateTerminationReason} {
				if err := check(); err != nil {
					return fmt.Errorf("sessions[%d].sets[%d]: %w", i, j, err)
				}
			}
		}
	}
	for i, q := range h.QueuedWeeks {
		if q.WeeksAgo < 1 || q.WeeksAgo > QAHistoryMaxWeeksAgo {
			return fmt.Errorf("queued_weeks[%d].weeks_ago must be 1–%d", i, QAHistoryMaxWeeksAgo)
		}
		if q.TimesPerWeek < 1 || q.TimesPerWeek > 14 {
			return fmt.Errorf("queued_weeks[%d].times_per_week must be 1–14", i)
		}
	}
	for i, b := range h.Bodyweights {
		if b.DaysAgo < 1 || b.DaysAgo > QAHistoryMaxDaysAgo {
			return fmt.Errorf("bodyweights[%d].days_ago must be 1–%d", i, QAHistoryMaxDaysAgo)
		}
		if b.Weight <= 0 || (b.Unit != "lb" && b.Unit != "kg") {
			return fmt.Errorf("bodyweights[%d] needs a positive weight and unit lb or kg", i)
		}
	}
	return nil
}

type QAHistoryStore struct {
	pool *pgxpool.Pool
}

func NewQAHistoryStore(pool *pgxpool.Pool) *QAHistoryStore {
	return &QAHistoryStore{pool: pool}
}

// Seed writes h for userID in one transaction. Sessions are logged against the
// workout at noon, days_ago days back; queued weeks start on the Sunday
// weeks_ago weeks before this one, so the last four are exactly the window
// ScheduleAdherence reads. Unlike WorkoutLogStore.Create it never touches this
// week's queued_workouts.
func (s *QAHistoryStore) Seed(ctx context.Context, userID string, h QAHistory) (QAHistoryResult, error) {
	res := QAHistoryResult{WorkoutLogIDs: []string{}, QueuedWorkoutIDs: []string{}, BodyweightIDs: []string{}}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	var workoutName string
	if h.WorkoutID != "" {
		err := tx.QueryRow(ctx,
			`SELECT name FROM workouts WHERE id = $1::uuid AND created_by = $2`, h.WorkoutID, userID,
		).Scan(&workoutName)
		if err != nil {
			return res, ErrQAHistoryWorkout
		}
	}

	for _, sess := range h.Sessions {
		var logID string
		if err := tx.QueryRow(ctx,
			`INSERT INTO workout_logs (workout_id, created_by, duration_seconds, session_mode, date, created_at)
			 VALUES ($1::uuid, $2, 1800, 'youLead',
			         (CURRENT_DATE - $3::int)::timestamp + interval '12 hours',
			         (CURRENT_DATE - $3::int)::timestamp + interval '12 hours')
			 RETURNING id`,
			h.WorkoutID, userID, sess.DaysAgo,
		).Scan(&logID); err != nil {
			return res, err
		}
		for i, set := range sess.Sets {
			unit := set.WeightUnit
			if unit == "" {
				unit = "lb"
			}
			number := set.SetNumber
			if number == 0 {
				number = i + 1
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO set_logs
				 (workout_log_id, movement_name, set_number, weight, weight_unit, reps, duration_seconds,
				  rpe, rir, weight_right, reps_right, rir_right, termination_reason, set_type)
				 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
				logID, set.MovementName, number, set.Weight, unit, set.Reps, set.DurationSeconds,
				set.RPE, set.RIR, set.WeightRight, set.RepsRight, set.RIRRight, set.TerminationReason, set.SetType,
			); err != nil {
				return res, err
			}
		}
		res.WorkoutLogIDs = append(res.WorkoutLogIDs, logID)
	}

	for _, q := range h.QueuedWeeks {
		var id string
		if err := tx.QueryRow(ctx,
			`INSERT INTO queued_workouts (user_id, workout_id, workout_name, repeat_weekly, times_per_week, week_start)
			 VALUES ($1, $2::uuid, $3, false, $4,
			         (CURRENT_DATE - EXTRACT(DOW FROM CURRENT_DATE)::int)::date - 7 * $5::int)
			 RETURNING id`,
			userID, h.WorkoutID, workoutName, q.TimesPerWeek, q.WeeksAgo,
		).Scan(&id); err != nil {
			return res, err
		}
		res.QueuedWorkoutIDs = append(res.QueuedWorkoutIDs, id)
	}

	for _, b := range h.Bodyweights {
		var id string
		if err := tx.QueryRow(ctx,
			`INSERT INTO bodyweight_entries (user_id, measured_at, weight, unit)
			 VALUES ($1, (CURRENT_DATE - $2::int)::timestamp + interval '8 hours', $3, $4)
			 RETURNING id`,
			userID, b.DaysAgo, b.Weight, b.Unit,
		).Scan(&id); err != nil {
			return res, err
		}
		res.BodyweightIDs = append(res.BodyweightIDs, id)
	}
	return res, tx.Commit(ctx)
}

// QAOffersReset counts what ResetOffers cleared.
type QAOffersReset struct {
	Deloads         int64 `json:"deloads"`
	PainSuggestions int64 `json:"pain_suggestions"`
}

// ResetOffers clears a QA user's adaptive offers so a check can trigger a fresh
// one. The engine offers a deload at most once per minIntervalDays, counted
// from the last one's start whatever its answer, so dismissing is not enough:
// every deload that started inside that window is moved back by it. An open
// offer then reads expired, and an accepted one ended, so its sets are put back
// on the next logged session. Pain substitution suggestions only ever show, and
// a dismissal suppresses the next one for its movement, so they are deleted.
func (s *QAHistoryStore) ResetOffers(ctx context.Context, userID string, minIntervalDays int) (QAOffersReset, error) {
	var res QAOffersReset
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	tag, err := tx.Exec(ctx,
		`UPDATE deloads SET starts_at = starts_at - make_interval(days => $2::int),
		                    ends_at = ends_at - make_interval(days => $2::int)
		 WHERE user_id = $1 AND starts_at > now() - make_interval(days => $2::int)`,
		userID, minIntervalDays)
	if err != nil {
		return res, err
	}
	res.Deloads = tag.RowsAffected()
	tag, err = tx.Exec(ctx, `DELETE FROM pain_substitution_suggestions WHERE user_id = $1`, userID)
	if err != nil {
		return res, err
	}
	res.PainSuggestions = tag.RowsAffected()
	return res, tx.Commit(ctx)
}
