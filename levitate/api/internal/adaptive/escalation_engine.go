package adaptive

import (
	"context"
	"strings"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/progress"
)

// escalate applies the volume escalation rule to the workout just logged. For
// each muscle group in it, the exercise with the most working sets for that
// group is its primary movement here; when that movement's trend has stalled,
// it gains SetStep working sets: as a new version when apply is set (an
// opted-in workout), otherwise as a suggestion.
func (e *Engine) escalate(ctx context.Context, userID string, current db.WorkoutDetail, apply bool) ([]Adjustment, error) {
	if !e.cfg.Enabled(RuleVolumeEscalation) {
		return nil, nil
	}
	cfg := e.cfg.Escalation
	now := e.now()
	var movementIDs []string
	for _, ex := range current.Exercises {
		if ex.MovementID != nil {
			movementIDs = append(movementIDs, *ex.MovementID)
		}
	}
	if len(movementIDs) == 0 {
		return nil, nil
	}
	groups, err := e.escalations.PrimaryMuscleGroups(ctx, movementIDs)
	if err != nil {
		return nil, err
	}
	groupOf := func(ex db.WorkoutExercise) string {
		if ex.MovementID == nil {
			return ""
		}
		return groups[*ex.MovementID]
	}
	// primary holds each group's exercise by id, not position: after each
	// write current is re-read, and its exercises can come back reordered.
	primary := map[string]string{}
	var order []string
	for _, ex := range current.Exercises {
		g := groupOf(ex)
		if g == "" || workingSets(ex.Sets) == 0 {
			continue
		}
		p, seen := primary[g]
		if !seen {
			order = append(order, g)
		}
		if !seen || workingSets(ex.Sets) > workingSets(current.Exercises[exerciseIndex(current, p)].Sets) {
			primary[g] = ex.ID
		}
	}
	if len(order) == 0 {
		return nil, nil
	}

	movements, err := e.e1rm.ByMovement(ctx, userID, "lb")
	if err != nil {
		return nil, err
	}
	deloadEnd, err := e.deloads.LatestAcceptedDeloadEnd(ctx, userID)
	if err != nil {
		return nil, err
	}
	timesPerWeek, err := e.escalations.QueuedTimesPerWeek(ctx, userID, current.ID)
	if err != nil {
		return nil, err
	}

	var made []Adjustment
	for _, g := range order {
		index := exerciseIndex(current, primary[g])
		if index < 0 {
			continue
		}
		ex := current.Exercises[index]
		trends, first, last := e.trendsFor(movements, ex, now)
		if !cfg.Stalled(trends) {
			continue
		}
		completed, scheduled, err := e.escalations.ScheduleAdherence(ctx, userID, first, last)
		if err != nil {
			return made, err
		}
		weekly, err := e.escalations.WeeklyPrescribedSets(ctx, userID, g)
		if err != nil {
			return made, err
		}
		added := timesPerWeek * cfg.SetStep
		if timesPerWeek == 0 {
			// Not on this week's schedule: count this workout's sets once.
			for _, other := range current.Exercises {
				if groupOf(other) == g {
					weekly += workingSets(other.Sets)
				}
			}
			added = cfg.SetStep
		}
		lastEscalation, err := e.escalations.LastEscalation(ctx, userID, g)
		if err != nil {
			return made, err
		}
		if !cfg.Escalate(EscalationInput{
			Trends: trends, Completed: completed, Scheduled: scheduled,
			WeeklySets: weekly, AddedSets: added,
			DeloadEndsAt: deloadEnd, LastEscalation: lastEscalation, Now: now,
		}) {
			continue
		}

		name, _ := exerciseKey(ex)
		reason := EscalationReason(name, g, weekly, weekly+added, trends[0].SpanDays)
		grown := growWorkingSets(ex.Sets, workingSets(ex.Sets)+cfg.SetStep)
		if !apply {
			group := g
			if err := e.suggest(ctx, userID, current, plannedChange{
				index: index, rule: RuleVolumeEscalation, reason: reason, sets: grown,
				field: db.FieldWorkingSets, from: float64(workingSets(ex.Sets)), to: float64(workingSets(ex.Sets) + cfg.SetStep),
				muscleGroup: &group,
			}); err != nil {
				return made, err
			}
			continue
		}
		w, idMap, err := e.workouts.ApplyAdaptiveAdjustmentMapped(ctx, current.ID, userID, db.AdaptiveAdjustment{
			Reason:       reason,
			ExerciseSets: map[string][]db.WorkoutExerciseSetInput{ex.ID: grown},
			Escalation: &db.VolumeEscalation{
				UserID: userID, MuscleGroup: g, ExerciseName: name,
				WeeklySetsBefore: weekly, WeeklySetsAfter: weekly + added, Reason: reason,
			},
		})
		if err != nil {
			return made, err
		}
		made = append(made, Adjustment{WorkoutID: w.ID, Reason: reason})
		for group, id := range primary {
			primary[group] = idMap[id]
		}
		if current, err = e.workouts.GetWithExercises(ctx, w.ID, userID); err != nil {
			return made, err
		}
	}
	return made, nil
}

// exerciseIndex returns the position of the exercise with id in d, or -1.
func exerciseIndex(d db.WorkoutDetail, id string) int {
	for i, ex := range d.Exercises {
		if ex.ID == id {
			return i
		}
	}
	return -1
}

// trendsFor fits the exercise's e1RM history, one trend per side, and returns
// the first and last observation dates the fits used. History is keyed by the
// logged movement name (see E1RMStore.ByMovement), falling back to the
// exercise's own name.
func (e *Engine) trendsFor(movements []db.MovementE1RM, ex db.WorkoutExercise, now time.Time) (trends []progress.Trend, first, last time.Time) {
	keys := []string{
		"name:" + strings.ToLower(strings.TrimSpace(ex.MovementName)),
		"name:" + strings.ToLower(strings.TrimSpace(ex.ExerciseName)),
	}
	var history *db.MovementE1RM
	for _, key := range keys {
		for i := range movements {
			if movements[i].HistoryKey == key {
				history = &movements[i]
				break
			}
		}
		if history != nil {
			break
		}
	}
	if history == nil {
		return nil, first, last
	}
	bySide := map[string][]progress.Observation{}
	for _, s := range history.Sessions {
		bySide[s.Side] = append(bySide[s.Side], progress.Observation{Date: s.Date, E1RM: s.E1RM})
	}
	for _, side := range []string{db.SideBoth, db.SideLeft, db.SideRight} {
		obs, ok := bySide[side]
		if !ok {
			continue
		}
		t := progress.Analyze(obs, now, e.cfg.Progress)
		trends = append(trends, t)
		if len(t.Band) > 0 {
			if f := t.Band[0].Date; first.IsZero() || f.Before(first) {
				first = f
			}
			if l := t.Band[len(t.Band)-1].Date; l.After(last) {
				last = l
			}
		}
	}
	return trends, first, last
}
