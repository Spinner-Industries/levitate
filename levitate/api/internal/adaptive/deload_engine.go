package adaptive

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/jackc/pgx/v5"
)

// AfterSessionLogged puts back the sets of any deload that has ended, then
// offers a deload if a signal fires on the session just logged. It returns the
// new offer, or nil when none was made.
func (e *Engine) AfterSessionLogged(ctx context.Context, userID, workoutLogID string) (*db.Deload, error) {
	if err := e.RestoreEndedDeloads(ctx, userID); err != nil {
		return nil, err
	}
	if !e.cfg.Enabled(RuleDeload) {
		return nil, nil
	}
	cfg := e.cfg.Deload
	now := e.now()
	var previousStart *time.Time
	latest, err := e.deloads.Latest(ctx, userID, now)
	switch {
	case err == nil:
		previousStart = &latest.StartsAt
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, err
	}
	if !cfg.Spaced(previousStart, now) {
		return nil, nil
	}

	ev, err := e.deloadEvidence(ctx, userID, workoutLogID, now)
	if err != nil {
		return nil, err
	}
	trig := cfg.Evaluate(ev, now, previousStart)
	if trig == nil {
		return nil, nil
	}
	d, err := e.deloads.Offer(ctx, userID, trig.Signal, trig.Reason, cfg.ReductionPercent,
		now, now.Add(time.Duration(cfg.DurationDays)*24*time.Hour), cfg.MinInterval())
	if errors.Is(err, db.ErrDeloadTooSoon) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// deloadEvidence reads the session loads the load-spike signal covers, and the
// history of every movement in the session just logged. A movement's form
// breakdowns count only when that session recorded one, so old evidence never
// fires on a later, clean session.
func (e *Engine) deloadEvidence(ctx context.Context, userID, workoutLogID string, now time.Time) (DeloadEvidence, error) {
	cfg := e.cfg.Deload
	today := startOfDay(now)
	loads, err := e.logs.SessionLoads(ctx, userID, today.AddDate(0, 0, -(cfg.AcuteDays+cfg.ChronicDays)), today)
	if err != nil {
		return DeloadEvidence{}, err
	}
	var ev DeloadEvidence
	for _, l := range loads {
		ev.Loads = append(ev.Loads, DatedLoad{Date: l.Date, Load: l.Load})
	}

	sessions, err := e.logs.DeloadSessions(ctx, userID, workoutLogID, cfg.MissSessions)
	if err != nil {
		return DeloadEvidence{}, err
	}
	byKey := map[string]int{}
	breakdownNow := map[string]bool{}
	for _, s := range sessions {
		i, ok := byKey[s.MovementKey]
		if !ok {
			i = len(ev.Movements)
			byKey[s.MovementKey] = i
			ev.Movements = append(ev.Movements, MovementEvidence{Name: s.Name})
		}
		m := &ev.Movements[i]
		if s.WorkoutLogID == workoutLogID {
			m.Name = s.Name
			breakdownNow[s.MovementKey] = s.FormBreakdown
		}
		if s.Rank != nil {
			m.Sessions = append(m.Sessions, SessionOutcome{
				Reps: s.Reps, RIR: s.RIR, TargetRepsLo: s.TargetRepsLo, TargetRirLo: s.TargetRirLo,
			})
		}
		if s.FormBreakdown {
			m.FormBreakdowns = append(m.FormBreakdowns, s.Date)
		}
	}
	for key, i := range byKey {
		if !breakdownNow[key] {
			ev.Movements[i].FormBreakdowns = nil
		}
	}
	return ev, nil
}

// Deloads returns the user's deloads, newest first, after putting back the
// sets of any that have ended.
func (e *Engine) Deloads(ctx context.Context, userID string) ([]db.Deload, error) {
	if err := e.RestoreEndedDeloads(ctx, userID); err != nil {
		return nil, err
	}
	return e.deloads.List(ctx, userID, e.now())
}

// DecideDeload records the user's answer to an offer. Accepting cuts the
// working sets of every workout the engine may write to. The decision stands
// even if its telemetry row or a cut fails: every cut is still attempted, and
// the failures are returned joined alongside the decision.
func (e *Engine) DecideDeload(ctx context.Context, userID, deloadID string, accept bool) (db.Deload, error) {
	disposition := db.DeloadDismissed
	if accept {
		disposition = db.DeloadAccepted
	}
	d, err := e.deloads.Decide(ctx, deloadID, userID, disposition, e.now())
	if err != nil {
		return d, err
	}
	decision := db.DecisionReject
	if accept {
		decision = db.DecisionAccept
	}
	var errs []error
	if err := e.suggestions.RecordDecision(ctx, db.DecisionRecord{
		UserID: userID, Rule: RuleDeload, Ref: &d.ID, Decision: decision, Reason: d.Reason,
	}); err != nil {
		errs = append(errs, fmt.Errorf("recording telemetry: %w", err))
	}
	if !accept {
		return d, errors.Join(errs...)
	}
	ids, err := e.workouts.LatestAdaptiveWorkoutIDs(ctx, userID)
	if err != nil {
		return d, errors.Join(append(errs, err)...)
	}
	for _, id := range ids {
		if err := e.cutWorkout(ctx, userID, id, d); err != nil {
			errs = append(errs, fmt.Errorf("cutting workout %s: %w", id, err))
		}
	}
	return d, errors.Join(errs...)
}

// cutWorkout writes a version of workoutID keeping DeloadWorkingSets of each
// exercise's working sets, and records it for restoring in the same
// transaction, so a cut is never left without the row that puts it back.
func (e *Engine) cutWorkout(ctx context.Context, userID, workoutID string, d db.Deload) error {
	detail, err := e.workouts.GetWithExercises(ctx, workoutID, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	cfg := e.cfg.Deload
	cfg.ReductionPercent = d.ReductionPercent
	sets := map[string][]db.WorkoutExerciseSetInput{}
	for _, ex := range detail.Exercises {
		n := workingSets(ex.Sets)
		if keep := cfg.DeloadWorkingSets(n); keep < n {
			sets[ex.ID] = keepWorkingSets(ex.Sets, keep)
		}
	}
	if len(sets) == 0 {
		return nil
	}
	_, err = e.workouts.ApplyAdaptiveAdjustment(ctx, workoutID, userID, db.AdaptiveAdjustment{
		Reason: fmt.Sprintf("Cut working sets by %d%% for the deload you accepted, until %s.",
			d.ReductionPercent, d.EndsAt.UTC().Format("Jan 2")),
		ExerciseSets: sets,
		DeloadID:     &d.ID,
	})
	if errors.Is(err, db.ErrAdaptiveWriteNotAllowed) || errors.Is(err, db.ErrStaleWorkoutVersion) {
		return nil
	}
	return err
}

// RestoreEndedDeloads puts back the working sets an ended deload cut, as a
// new version of each workout. Later changes (a load the progression rule
// raised during the deload, say) are kept: each restored set copies the
// exercise's current last working set.
//
// A workout the engine may not write to now (the user turned adaptive off
// during the deload) stays pending rather than being written anyway: the
// opt-in is the one gate on every engine write, and it is restored the next
// time this runs after the user opts back in. A restore that fails is logged
// and left pending, so one bad workout neither blocks the others nor fails
// the caller.
func (e *Engine) RestoreEndedDeloads(ctx context.Context, userID string) error {
	now := e.now()
	pending, err := e.deloads.PendingRestores(ctx, userID, now)
	if err != nil {
		return err
	}
	for _, p := range pending {
		done, err := e.restoreWorkout(ctx, userID, p)
		if err != nil {
			log.Printf("adaptive: restoring deload %s workout %s: %v", p.DeloadID, p.WorkoutID, err)
			continue
		}
		if !done {
			continue
		}
		if err := e.deloads.MarkRestored(ctx, p.DeloadID, p.WorkoutID, now); err != nil {
			log.Printf("adaptive: marking deload %s workout %s restored: %v", p.DeloadID, p.WorkoutID, err)
		}
	}
	return nil
}

// restoreWorkout grows each exercise of the latest version back to the working
// sets it had in the version before the cut, p.WorkoutID. Exercises are matched
// by identity (exerciseOccurrenceKeys), never by position, so exercises that
// come back in a different order, or that were added or removed during the
// deload, do not hide the ones that were cut. done is false when the row
// should stay pending and be tried again later.
func (e *Engine) restoreWorkout(ctx context.Context, userID string, p db.DeloadWorkout) (done bool, err error) {
	before, err := e.workouts.GetWithExercises(ctx, p.WorkoutID, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	latestID, err := e.workouts.LatestVersionID(ctx, p.WorkoutID, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	latest, err := e.workouts.GetWithExercises(ctx, latestID, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	wanted := map[string]int{}
	for i, key := range exerciseOccurrenceKeys(before.Exercises) {
		wanted[key] = workingSets(before.Exercises[i].Sets)
	}
	sets := map[string][]db.WorkoutExerciseSetInput{}
	for i, key := range exerciseOccurrenceKeys(latest.Exercises) {
		ex := latest.Exercises[i]
		want, ok := wanted[key]
		if !ok {
			continue
		}
		if have := workingSets(ex.Sets); have > 0 && have < want {
			sets[ex.ID] = growWorkingSets(ex.Sets, want)
		}
	}
	if len(sets) == 0 {
		return true, nil
	}
	_, err = e.workouts.ApplyAdaptiveAdjustment(ctx, latestID, userID, db.AdaptiveAdjustment{
		Reason:       fmt.Sprintf("Restored the working sets cut for the deload that ended %s.", p.EndsAt.UTC().Format("Jan 2")),
		ExerciseSets: sets,
	})
	if errors.Is(err, db.ErrAdaptiveWriteNotAllowed) || errors.Is(err, db.ErrStaleWorkoutVersion) {
		// Not opted in right now, or another version landed since latestID
		// was read: keep the row pending and try again on a later run.
		return false, nil
	}
	return err == nil, err
}

// exerciseOccurrenceKeys keys each exercise by its exerciseKey and how many
// exercises with that key come before it ("movement:…#1" is the second), as
// ListVersions does, so the same exercise matches across versions whatever
// position it is listed in.
func exerciseOccurrenceKeys(exercises []db.WorkoutExercise) []string {
	keys := make([]string, len(exercises))
	seen := map[string]int{}
	for i, ex := range exercises {
		_, key := exerciseKey(ex)
		keys[i] = fmt.Sprintf("%s#%d", key, seen[key])
		seen[key]++
	}
	return keys
}

func workingSets(sets []db.WorkoutExerciseSet) int {
	n := 0
	for _, s := range sets {
		if s.SetType == "working" {
			n++
		}
	}
	return n
}

// keepWorkingSets drops every working set after the first keep, leaving the
// other set types in place.
func keepWorkingSets(sets []db.WorkoutExerciseSet, keep int) []db.WorkoutExerciseSetInput {
	var out []db.WorkoutExerciseSetInput
	kept := 0
	for _, s := range sets {
		if s.SetType == "working" {
			if kept == keep {
				continue
			}
			kept++
		}
		in := setInput(s)
		in.SetIndex = len(out)
		out = append(out, in)
	}
	return out
}

// growWorkingSets adds copies of the last working set right after it until
// there are want working sets.
func growWorkingSets(sets []db.WorkoutExerciseSet, want int) []db.WorkoutExerciseSetInput {
	last := -1
	for i, s := range sets {
		if s.SetType == "working" {
			last = i
		}
	}
	var out []db.WorkoutExerciseSetInput
	for i, s := range sets {
		out = append(out, setInput(s))
		if i == last {
			for n := workingSets(sets); n < want; n++ {
				out = append(out, setInput(s))
			}
		}
	}
	for i := range out {
		out[i].SetIndex = i
	}
	return out
}
