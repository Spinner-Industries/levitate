package adaptive

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/jackc/pgx/v5"
)

// The suggestion surface (ADR 031 Task 21). On a workout the engine may not
// write to, load progression and volume escalation become suggestions the user
// accepts, rejects or overrides; every answer to any rule's suggestion is
// recorded so each rule's accept, reject and override rates can be read, and a
// rule that performs badly can be switched off with ADAPTIVE_DISABLED_RULES.

const (
	RuleLoadProgression   = db.RuleLoadProgression
	RuleVolumeEscalation  = db.RuleVolumeEscalation
	RuleDeload            = db.RuleDeload
	RulePainSubstitution  = db.RulePainSubstitution
	RuleScheduleReshaping = db.RuleScheduleReshaping
)

// maxWorkingSets bounds an overridden working-set count.
const maxWorkingSets = 40

var (
	ErrInvalidOverride = errors.New("an override needs a chosen value: a load above zero, or a whole number of working sets from 1 to 40")
	ErrSuggestionStale = errors.New("the workout has changed since this suggestion was made")
)

// parseDisabledRules reads ADAPTIVE_DISABLED_RULES, a comma-separated list of
// rule names.
func parseDisabledRules(v string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, name := range strings.Split(v, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		known := false
		for _, r := range db.Rules {
			known = known || r == name
		}
		if !known {
			return nil, fmt.Errorf("ADAPTIVE_DISABLED_RULES: unknown rule %q", name)
		}
		out[name] = true
	}
	return out, nil
}

// Enabled reports whether a rule may make suggestions or changes.
func (c Config) Enabled(rule string) bool {
	return !c.DisabledRules[rule]
}

// OverrideSets is the prescription for an exercise after the user overrides a
// suggestion with chosen: for a load, every working set moves by the same
// amount so the final one carries chosen; for working sets, the exercise keeps
// or gains working sets until it has chosen.
func OverrideSets(field string, current []db.WorkoutExerciseSet, chosen float64) ([]db.WorkoutExerciseSetInput, error) {
	switch field {
	case db.FieldTargetWeight:
		var final *float64
		for _, s := range current {
			if s.SetType == "working" && s.TargetWeight != nil {
				final = s.TargetWeight
			}
		}
		if chosen <= 0 || final == nil {
			return nil, ErrInvalidOverride
		}
		delta := chosen - *final
		out := make([]db.WorkoutExerciseSetInput, len(current))
		for i, s := range current {
			out[i] = setInput(s)
			if s.SetType == "working" && s.TargetWeight != nil {
				moved := math.Round((*s.TargetWeight+delta)*1000) / 1000
				if moved <= 0 {
					return nil, ErrInvalidOverride
				}
				out[i].TargetWeight = &moved
			}
		}
		return out, nil
	case db.FieldWorkingSets:
		n := int(chosen)
		if float64(n) != chosen || n < 1 || n > maxWorkingSets || workingSets(current) == 0 {
			return nil, ErrInvalidOverride
		}
		if n <= workingSets(current) {
			return keepWorkingSets(current, n), nil
		}
		return growWorkingSets(current, n), nil
	}
	return nil, ErrInvalidOverride
}

// OverrideLoadSets is OverrideSets for one equipment type's loads on a
// movement slot (ADR 039): every working set's load for equipment moves by the
// same amount so the final one carries chosen; nothing else changes.
func OverrideLoadSets(current []db.WorkoutExerciseSet, equipment string, chosen float64) ([]db.WorkoutExerciseSetInput, error) {
	var final *float64
	for _, s := range current {
		if s.SetType != "working" {
			continue
		}
		for _, l := range s.Loads {
			if l.EquipmentType == equipment {
				final = &l.TargetWeight
			}
		}
	}
	if chosen <= 0 || final == nil {
		return nil, ErrInvalidOverride
	}
	delta := chosen - *final
	out := setInputs(current)
	for i, s := range current {
		if s.SetType != "working" {
			continue
		}
		for j := range out[i].Loads {
			l := &out[i].Loads[j]
			if l.EquipmentType != equipment {
				continue
			}
			moved := math.Round((l.TargetWeight+delta)*1000) / 1000
			if moved <= 0 {
				return nil, ErrInvalidOverride
			}
			l.TargetWeight = moved
		}
	}
	return out, nil
}

// suggest records a planned change as a suggestion on a workout the engine
// may not write to.
func (e *Engine) suggest(ctx context.Context, userID string, detail db.WorkoutDetail, ch plannedChange) error {
	ex := detail.Exercises[ch.index]
	name, _ := exerciseKey(ex)
	_, err := e.suggestions.Suggest(ctx, db.EngineSuggestion{
		UserID: userID, Rule: ch.rule, WorkoutID: detail.ID, WorkoutExerciseID: ex.ID, ExerciseName: name,
		MuscleGroup: ch.muscleGroup, Reason: ch.reason, Field: ch.field,
		CurrentValue: ch.from, SuggestedValue: ch.to, Unit: ch.unit, Sets: ch.sets, EquipmentType: ch.equipment,
	})
	return err
}

// DecideSuggestion records the user's answer to one of their suggestions.
// Accepting writes the suggested prescription to their workout and overriding
// writes the chosen one, both as the user's own edit; rejecting changes
// nothing. Every answer is recorded for the rule's rates.
//
// The suggestion is claimed (its answer recorded) before the workout is
// touched, so a retry or a second device cannot apply it twice; if the write
// then fails the claim is released so the answer can be retried.
func (e *Engine) DecideSuggestion(ctx context.Context, userID, id, decision string, chosen *float64) (db.EngineSuggestion, error) {
	if decision != db.DecisionAccept && decision != db.DecisionReject && decision != db.DecisionOverride {
		return db.EngineSuggestion{}, db.ErrInvalidDecision
	}
	sg, err := e.suggestions.Get(ctx, id, userID)
	if err != nil {
		return sg, err
	}
	if sg.Decision != nil {
		return db.EngineSuggestion{}, db.ErrSuggestionDecided
	}
	if sg.SupersededAt != nil {
		return db.EngineSuggestion{}, ErrSuggestionStale
	}
	value := sg.SuggestedValue
	sets := sg.Sets
	var escalation *db.VolumeEscalation
	if decision != db.DecisionReject {
		latestID, err := e.workouts.LatestVersionID(ctx, sg.WorkoutID, userID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && latestID != sg.WorkoutID) {
			return db.EngineSuggestion{}, ErrSuggestionStale
		}
		if err != nil {
			return db.EngineSuggestion{}, err
		}
		if decision == db.DecisionOverride && chosen == nil {
			return db.EngineSuggestion{}, ErrInvalidOverride
		}
		if decision == db.DecisionOverride || sg.EquipmentType != nil {
			detail, err := e.workouts.GetWithExercises(ctx, sg.WorkoutID, userID)
			if err != nil {
				return db.EngineSuggestion{}, err
			}
			var current []db.WorkoutExerciseSet
			found := false
			for _, ex := range detail.Exercises {
				if ex.ID == sg.WorkoutExerciseID {
					current, found = ex.Sets, true
				}
			}
			if !found {
				return db.EngineSuggestion{}, ErrSuggestionStale
			}
			switch {
			case decision == db.DecisionOverride && sg.EquipmentType != nil:
				sets, err = OverrideLoadSets(current, *sg.EquipmentType, *chosen)
			case decision == db.DecisionOverride:
				sets, err = OverrideSets(sg.Field, current, *chosen)
			default:
				// Accepting a slot's suggestion changes only its equipment's
				// loads, on top of whatever else the workout holds now.
				sets = mergeEquipmentLoads(setInputs(current), sg.Sets, *sg.EquipmentType)
			}
			if err != nil {
				return db.EngineSuggestion{}, err
			}
			if decision == db.DecisionOverride {
				value = *chosen
			}
		}
		if sg.Rule == db.RuleVolumeEscalation && sg.MuscleGroup != nil && value > sg.CurrentValue {
			// Space the next escalation of this group as if the engine had
			// made it, recording the group's weekly sets as the engine does.
			weekly, perWeek, err := e.groupWeeklySets(ctx, userID, sg.WorkoutID, *sg.MuscleGroup)
			if err != nil {
				return db.EngineSuggestion{}, err
			}
			escalation = &db.VolumeEscalation{
				UserID: userID, MuscleGroup: *sg.MuscleGroup, WorkoutID: sg.WorkoutID, ExerciseName: sg.ExerciseName,
				WeeklySetsBefore: weekly, WeeklySetsAfter: weekly + perWeek*int(value-sg.CurrentValue), Reason: sg.Reason,
			}
		}
	}
	var chosenValue *float64
	if decision != db.DecisionReject {
		chosenValue = &value
	}
	decided, err := e.suggestions.Decide(ctx, id, userID, decision, chosenValue, e.now())
	if err != nil {
		return decided, err
	}
	if decision != db.DecisionReject {
		if err := e.applySuggestion(ctx, userID, sg, sets); err != nil {
			// The write may have failed because the request was cancelled;
			// release the claim regardless, or the suggestion stays decided
			// with nothing written behind it. Reopen closes it instead if
			// the workout has a newer version by now.
			if rerr := e.suggestions.Reopen(context.WithoutCancel(ctx), id, userID); rerr != nil {
				err = errors.Join(err, rerr)
			}
			return db.EngineSuggestion{}, err
		}
	}
	// The answer stands from here: what follows only records it.
	var escalationErr error
	if escalation != nil {
		_, escalationErr = e.escalations.Record(ctx, *escalation)
	}
	suggested := sg.SuggestedValue
	return decided, errors.Join(escalationErr, e.suggestions.RecordDecision(ctx, db.DecisionRecord{
		UserID: userID, Rule: sg.Rule, Ref: &sg.ID, Decision: decision, Reason: sg.Reason,
		SuggestedValue: &suggested, ChosenValue: chosenValue,
	}))
}

// applySuggestion writes an accepted or overridden suggestion's sets. Once it
// returns nil they are committed; an error means they were not written.
func (e *Engine) applySuggestion(ctx context.Context, userID string, sg db.EngineSuggestion, sets []db.WorkoutExerciseSetInput) error {
	// SetExerciseSets refuses a superseded version under the row lock, which
	// closes the window between DecideSuggestion's LatestVersionID check and
	// this write.
	_, err := e.workouts.SetExerciseSets(ctx, sg.WorkoutExerciseID, sg.WorkoutID, userID, sets)
	if errors.Is(err, db.ErrStaleWorkoutVersion) {
		return ErrSuggestionStale
	}
	return err
}

// groupWeeklySets is the working sets this week's queue prescribes for group,
// and how many times a week a set added to workoutID counts toward it. As in
// escalate, a workout not on this week's queue counts once, with its own sets.
func (e *Engine) groupWeeklySets(ctx context.Context, userID, workoutID, group string) (weekly, perWeek int, err error) {
	if weekly, err = e.escalations.WeeklyPrescribedSets(ctx, userID, group); err != nil {
		return 0, 0, err
	}
	if perWeek, err = e.escalations.QueuedTimesPerWeek(ctx, userID, workoutID); err != nil || perWeek > 0 {
		return weekly, perWeek, err
	}
	detail, err := e.workouts.GetWithExercises(ctx, workoutID, userID)
	if err != nil {
		return 0, 0, err
	}
	var movementIDs []string
	for _, ex := range detail.Exercises {
		if ex.MovementID != nil {
			movementIDs = append(movementIDs, *ex.MovementID)
		}
	}
	groups, err := e.escalations.PrimaryMuscleGroups(ctx, movementIDs)
	if err != nil {
		return 0, 0, err
	}
	for _, ex := range detail.Exercises {
		if ex.MovementID != nil && groups[*ex.MovementID] == group {
			weekly += workingSets(ex.Sets)
		}
	}
	return weekly, 1, nil
}

// OpenSuggestions returns the open suggestions on a workout version.
func (e *Engine) OpenSuggestions(ctx context.Context, userID, workoutID string) ([]db.EngineSuggestion, error) {
	return e.suggestions.OpenForWorkout(ctx, userID, workoutID)
}

// RecordDecision adds an answer to the evaluation dataset.
func (e *Engine) RecordDecision(ctx context.Context, d db.DecisionRecord) error {
	return e.suggestions.RecordDecision(ctx, d)
}
