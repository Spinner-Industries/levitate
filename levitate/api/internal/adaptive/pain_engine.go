package adaptive

import (
	"context"
	"errors"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/jackc/pgx/v5"
)

// AfterPainReported suggests a substitute for each movement in the session
// just logged whose pain reports trigger the rule, unless the user dismissed
// a suggestion for it recently or one is already open. It never changes a
// workout, opted in or not.
func (e *Engine) AfterPainReported(ctx context.Context, userID, workoutLogID string) ([]db.PainSuggestion, error) {
	if !e.cfg.Enabled(RulePainSubstitution) {
		return nil, nil
	}
	cfg := e.cfg.Pain
	now := e.now()
	reports, err := e.pain.PainReports(ctx, userID, workoutLogID)
	if err != nil {
		return nil, err
	}
	var made []db.PainSuggestion
	for _, r := range reports {
		if !cfg.Triggered(r.Dates) {
			continue
		}
		dismissed, err := e.pain.LastDismissal(ctx, userID, r.MovementKey)
		if err != nil {
			return made, err
		}
		if cfg.Suppressed(dismissed, now) {
			continue
		}
		s := db.PainSuggestion{UserID: userID, MovementKey: r.MovementKey, ExerciseName: r.ExerciseName}
		if r.InSlot {
			s.Message = cfg.SlotSuggestionCopy(r.ExerciseName)
		} else {
			id, name, err := e.pain.Substitute(ctx, r.MovementID, r.MovementName)
			switch {
			case err == nil:
				s.SubstituteMovementID, s.SubstituteName = &id, &name
			case !errors.Is(err, pgx.ErrNoRows):
				return made, err
			}
			s.Message = cfg.SuggestionCopy(r.ExerciseName, s.SubstituteName)
		}
		created, err := e.pain.Create(ctx, s)
		if errors.Is(err, db.ErrPainSuggestionOpen) {
			continue
		}
		if err != nil {
			return made, err
		}
		made = append(made, created)
	}
	return made, nil
}
