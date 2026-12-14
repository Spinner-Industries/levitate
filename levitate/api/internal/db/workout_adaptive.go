package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// ADR 031 Task 14: workout origin and the adaptive opt-in flag.

var (
	ErrInvalidWorkoutOrigin = errors.New("origin must be user, ai, marketplace, coach, shared or together")
	// ErrAdaptiveConfirmationRequired is returned when opting a marketplace or
	// coach workout in without confirming that the user's copy will diverge.
	ErrAdaptiveConfirmationRequired = errors.New("opting in a trainer's workout requires confirming that your copy will diverge from the trainer's program")
	// ErrAdaptiveListing is returned when the owner of a marketplace listing
	// tries to opt the listing itself in; the engine never writes to a listing.
	ErrAdaptiveListing = errors.New("a marketplace listing cannot be adaptive")
	// ErrAdaptiveWriteNotAllowed is returned to the engine for a workout the
	// user has not opted in. Callers fall back to a suggestion.
	ErrAdaptiveWriteNotAllowed = errors.New("workout is not opted in to adaptive changes")
)

// OriginShared is the origin of a copy made by accepting a workout share
// (ADR 064): it cannot be sent on or published.
const OriginShared = "shared"

// ErrSharedWorkout refuses sending on or publishing a workout whose origin is
// shared.
var ErrSharedWorkout = errors.New("a workout someone sent you cannot be sent on or published")

// OriginTogether is the origin of a session copy: the copy of the host's
// workout made when someone joins a together session (ADR 063). Like a
// shared copy it cannot be sent on or published.
const OriginTogether = "together"

// ErrTogetherWorkout refuses sending on or publishing a session copy.
var ErrTogetherWorkout = errors.New("a workout from a together session cannot be sent on or published")

// PassOnRefused is why a workout of origin cannot be sent on or published,
// or nil when it can.
func PassOnRefused(origin string) error {
	switch origin {
	case OriginShared:
		return ErrSharedWorkout
	case OriginTogether:
		return ErrTogetherWorkout
	}
	return nil
}

func ValidWorkoutOrigin(origin string) bool {
	switch origin {
	case "user", "ai", "marketplace", "coach", OriginShared, OriginTogether:
		return true
	}
	return false
}

// OriginForWorkoutType is the origin of a workout created without one:
// catalog listings are marketplace, everything else the user's own.
func OriginForWorkoutType(workoutType string) string {
	if workoutType == "professional" {
		return "marketplace"
	}
	return "user"
}

func defaultAdaptiveEnabled(origin, workoutType string) bool {
	return origin == "ai" && workoutType != "professional"
}

// SetAdaptive turns the engine's write access to a workout on or off for userID.
//
// On the user's own workout it updates every version of the lineage. Opting in
// a copy whose origin is marketplace or coach requires confirmDivergence.
//
// On a marketplace or coach-assigned workout the user can see but does not own,
// opting in (which also requires confirmDivergence) enables the user's existing
// copy of that lineage, or clones a new one; the trainer's workout is never
// written. created reports whether a copy was made.
func (s *WorkoutStore) SetAdaptive(ctx context.Context, workoutID, userID string, enabled, confirmDivergence bool) (detail WorkoutDetail, created bool, err error) {
	target, err := s.GetWithExercises(ctx, workoutID, userID)
	if err != nil {
		return WorkoutDetail{}, false, err
	}

	if target.CreatedBy != nil && *target.CreatedBy == userID {
		if target.WorkoutType == "professional" {
			return WorkoutDetail{}, false, ErrAdaptiveListing
		}
		if enabled && (target.Origin == "marketplace" || target.Origin == "coach") && !confirmDivergence {
			return WorkoutDetail{}, false, ErrAdaptiveConfirmationRequired
		}
		if err := s.setLineageAdaptive(ctx, target.RootID, userID, enabled); err != nil {
			return WorkoutDetail{}, false, err
		}
		detail, err := s.GetWithExercises(ctx, workoutID, userID)
		return detail, false, err
	}

	if target.WorkoutType != "professional" {
		return WorkoutDetail{}, false, pgx.ErrNoRows
	}
	if enabled && !confirmDivergence {
		return WorkoutDetail{}, false, ErrAdaptiveConfirmationRequired
	}

	var copyID, copyRootID string
	err = s.pool.QueryRow(ctx,
		`SELECT id, root_id FROM workouts
		 WHERE created_by = $1 AND source_root_id = $2 AND deleted_at IS NULL
		 ORDER BY created_at DESC, version DESC LIMIT 1`,
		userID, target.RootID,
	).Scan(&copyID, &copyRootID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if !enabled {
			return target, false, nil
		}
		detail, err := s.clone(ctx, workoutID, userID, true)
		return detail, err == nil, err
	case err != nil:
		return WorkoutDetail{}, false, err
	}
	if err := s.setLineageAdaptive(ctx, copyRootID, userID, enabled); err != nil {
		return WorkoutDetail{}, false, err
	}
	detail, err = s.GetWithExercises(ctx, copyID, userID)
	return detail, false, err
}

func (s *WorkoutStore) setLineageAdaptive(ctx context.Context, rootID, userID string, enabled bool) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE workouts SET adaptive_enabled = $3
		 WHERE root_id = $1 AND created_by = $2 AND workout_type = 'personalized'`,
		rootID, userID, enabled,
	)
	return err
}

// RequireAdaptiveWrite locks workoutID inside tx and returns it only if the
// adaptive engine may write a new version of it for userID: the user owns it,
// it is not a marketplace listing, and adaptive_enabled is set. Every engine
// write path must open its transaction with this call; anything else is a
// suggestion. Returns pgx.ErrNoRows when the workout is not the user's, and
// ErrAdaptiveWriteNotAllowed when it is not opted in.
func RequireAdaptiveWrite(ctx context.Context, tx pgx.Tx, workoutID, userID string) (Workout, error) {
	var w Workout
	if err := scanWorkout(tx.QueryRow(ctx,
		`SELECT `+workoutCols+` FROM workouts
		 WHERE id = $1 AND created_by = $2 AND deleted_at IS NULL
		 FOR UPDATE`,
		workoutID, userID,
	), &w); err != nil {
		return Workout{}, err
	}
	if !w.AdaptiveEnabled || w.WorkoutType == "professional" {
		return Workout{}, ErrAdaptiveWriteNotAllowed
	}
	return w, nil
}
