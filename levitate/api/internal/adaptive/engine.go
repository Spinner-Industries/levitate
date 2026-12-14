package adaptive

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// observationLimit bounds the sessions read per exercise; the longest run any
// sane configuration needs is far shorter.
const observationLimit = 30

// Engine runs the adaptive rules. On an opted-in workout it writes each change
// as a new workout version through db.ApplyAdaptiveAdjustment, which enforces
// the opt-in on every write; on any other workout of the user's it records the
// change as a suggestion for the user to answer.
type Engine struct {
	workouts    *db.WorkoutStore
	logs        *db.WorkoutLogStore
	profiles    *db.UserProfileStore
	deloads     *db.DeloadStore
	escalations *db.EscalationStore
	e1rm        *db.E1RMStore
	pain        *db.PainSuggestionStore
	suggestions *db.SuggestionStore
	cfg         Config
	now         func() time.Time
}

func NewEngine(pool *pgxpool.Pool, cfg Config) *Engine {
	return &Engine{
		workouts:    db.NewWorkoutStore(pool),
		logs:        db.NewWorkoutLogStore(pool),
		profiles:    db.NewUserProfileStore(pool),
		deloads:     db.NewDeloadStore(pool),
		escalations: db.NewEscalationStore(pool),
		e1rm:        db.NewE1RMStore(pool),
		pain:        db.NewPainSuggestionStore(pool),
		suggestions: db.NewSuggestionStore(pool),
		cfg:         cfg,
		now:         time.Now,
	}
}

// LatestVersionID returns the newest version of workoutID's lineage owned by
// userID, which is where the engine writes its changes, or pgx.ErrNoRows.
func (e *Engine) LatestVersionID(ctx context.Context, userID, workoutID string) (string, error) {
	return e.workouts.LatestVersionID(ctx, workoutID, userID)
}

// Adjustment is one change the engine made: the new version and its reason.
type Adjustment struct {
	WorkoutID string `json:"workout_id"`
	Reason    string `json:"reason"`
}

// plannedChange is one rule's decision for one exercise: applied as a new
// version on an opted-in workout, otherwise offered as a suggestion.
type plannedChange struct {
	index       int
	rule        string
	reason      string
	sets        []db.WorkoutExerciseSetInput
	field       string
	from, to    float64
	unit        *string
	muscleGroup *string
	// equipment is set when the change steps one equipment type's loads on
	// a movement slot (ADR 039); sets then matter only for those loads.
	equipment *string
}

// AfterWorkoutLogged applies the load progression rule to every exercise of
// the workout just logged, if the user owns it and has it opted in, then the
// volume escalation rule. Each change is its own version with its own reason.
func (e *Engine) AfterWorkoutLogged(ctx context.Context, userID, workoutID string) ([]Adjustment, error) {
	latestID, err := e.workouts.LatestVersionID(ctx, workoutID, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	detail, err := e.workouts.GetWithExercises(ctx, latestID, userID)
	if err != nil {
		return nil, err
	}

	var startedOn *time.Time
	profile, err := e.profiles.Get(ctx, userID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if profile.ResistanceTrainingStartedOn != nil {
		if t, err := time.Parse("2006-01-02", *profile.ResistanceTrainingStartedOn); err == nil {
			startedOn = &t
		}
	}
	required := e.cfg.RequiredSessions(e.cfg.Band(startedOn, e.now()))

	var changes []plannedChange
	for i, ex := range detail.Exercises {
		if !e.cfg.Enabled(RuleLoadProgression) {
			break
		}
		planned, err := e.planExercise(ctx, userID, ex, required)
		if err != nil {
			return nil, err
		}
		for _, change := range planned {
			change.index = i
			changes = append(changes, change)
		}
	}

	if !detail.AdaptiveEnabled {
		// Not opted in: every decision is a suggestion the user answers.
		for _, ch := range changes {
			if err := e.suggest(ctx, userID, detail, ch); err != nil {
				return nil, err
			}
		}
		_, err := e.escalate(ctx, userID, detail, false)
		return nil, err
	}

	// Each change is its own version. Changes were planned against detail, so
	// follow each exercise into the latest version by id: a re-read version's
	// exercises can come back in a different order.
	var made []Adjustment
	current := detail
	ids := map[string]string{}
	for _, ex := range detail.Exercises {
		ids[ex.ID] = ex.ID
	}
	// A slot can change on several equipment types in one run; each version
	// builds on the previous one's loads for that exercise.
	latest := map[int][]db.WorkoutExerciseSetInput{}
	for _, ch := range changes {
		sets := ch.sets
		if ch.equipment != nil {
			base, ok := latest[ch.index]
			if !ok {
				base = setInputs(detail.Exercises[ch.index].Sets)
			}
			sets = mergeEquipmentLoads(base, ch.sets, *ch.equipment)
		}
		latest[ch.index] = sets
		w, idMap, err := e.workouts.ApplyAdaptiveAdjustmentMapped(ctx, current.ID, userID, db.AdaptiveAdjustment{
			Reason:       ch.reason,
			ExerciseSets: map[string][]db.WorkoutExerciseSetInput{ids[detail.Exercises[ch.index].ID]: sets},
		})
		if err != nil {
			return made, err
		}
		made = append(made, Adjustment{WorkoutID: w.ID, Reason: ch.reason})
		for orig, id := range ids {
			ids[orig] = idMap[id]
		}
		current.ID = w.ID
	}
	if len(made) > 0 {
		if current, err = e.workouts.GetWithExercises(ctx, current.ID, userID); err != nil {
			return made, err
		}
	}
	escalated, err := e.escalate(ctx, userID, current, true)
	return append(made, escalated...), err
}

// planExercise decides one exercise. It returns nothing unless the exercise
// has a complete working-set prescription with a load on steppable equipment
// and the rule calls for a change. A movement or family slot is decided once per
// equipment type its final working set carries a load for, so one without
// loads, and any body-area slot (ADR 041), makes no load step.
func (e *Engine) planExercise(ctx context.Context, userID string, ex db.WorkoutExercise, required int) ([]plannedChange, error) {
	var final *db.WorkoutExerciseSet
	for i := range ex.Sets {
		if ex.Sets[i].SetType == "working" {
			final = &ex.Sets[i]
		}
	}
	if final == nil {
		return nil, nil
	}
	if ex.SlotKind == "movement" || ex.SlotKind == "family" || ex.SlotKind == "body_area" {
		return e.planSlot(ctx, userID, ex, *final, required)
	}
	equipment := EquipmentType(ex.ResistanceType, ex.WeightType)
	if equipment == "" || final.TargetWeight == nil {
		return nil, nil
	}
	unit := "lb"
	if final.TargetWeightUnit != nil {
		unit = *final.TargetWeightUnit
	}
	current, d, newLoad, ok, err := e.decideLoad(ctx, userID, ex, *final, equipment, *final.TargetWeight, unit, required)
	if err != nil || !ok {
		return nil, err
	}

	sets := make([]db.WorkoutExerciseSetInput, len(ex.Sets))
	for i, s := range ex.Sets {
		sets[i] = setInput(s)
		if s.SetType == "working" && s.TargetWeight != nil {
			if stepped, ok := e.cfg.StepLoad(*s.TargetWeight, unit, equipment, d.Direction == Raise); ok {
				sets[i].TargetWeight = &stepped
			}
		}
	}
	name, _ := exerciseKey(ex)
	return []plannedChange{{
		rule:   RuleLoadProgression,
		reason: Reason(name, current.Load, newLoad, unit, d, current.RirLo, current.RirHi),
		sets:   sets,
		field:  db.FieldTargetWeight,
		from:   current.Load, to: newLoad, unit: &unit,
	}}, nil
}

// planSlot decides each equipment type of a movement or family slot independently: the
// final working set's load for it is the prescription, only sessions logged
// on it count, and a change steps only its loads.
func (e *Engine) planSlot(ctx context.Context, userID string, ex db.WorkoutExercise, final db.WorkoutExerciseSet, required int) ([]plannedChange, error) {
	name, _ := exerciseKey(ex)
	var changes []plannedChange
	for _, load := range final.Loads {
		equipment, unit := load.EquipmentType, load.TargetWeightUnit
		current, d, newLoad, ok, err := e.decideLoad(ctx, userID, ex, final, equipment, load.TargetWeight, unit, required)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		sets := make([]db.WorkoutExerciseSetInput, len(ex.Sets))
		for i, s := range ex.Sets {
			sets[i] = setInput(s)
			if s.SetType != "working" {
				continue
			}
			for j := range sets[i].Loads {
				l := &sets[i].Loads[j]
				if l.EquipmentType != equipment {
					continue
				}
				if stepped, ok := e.cfg.StepLoad(l.TargetWeight, l.TargetWeightUnit, equipment, d.Direction == Raise); ok {
					l.TargetWeight = stepped
				}
			}
		}
		changes = append(changes, plannedChange{
			rule:   RuleLoadProgression,
			reason: Reason(fmt.Sprintf("%s (%s)", name, equipmentLabel(equipment)), current.Load, newLoad, unit, d, current.RirLo, current.RirHi),
			sets:   sets,
			field:  db.FieldTargetWeight,
			from:   current.Load, to: newLoad, unit: &unit,
			equipment: &equipment,
		})
	}
	return changes, nil
}

// decideLoad runs the load progression rule for ex on one equipment type,
// whose final working set (final) prescribes load in unit. ok is false when
// the prescription is incomplete, the rule holds, or the load cannot step.
func (e *Engine) decideLoad(ctx context.Context, userID string, ex db.WorkoutExercise, final db.WorkoutExerciseSet,
	equipment string, load float64, unit string, required int,
) (current Prescription, d Decision, newLoad float64, ok bool, err error) {
	if equipment == "" || final.TargetRirLo == nil || final.TargetRirHi == nil {
		return current, d, 0, false, nil
	}
	repsLo, repsHi, ok := repRange(final.RepsLo, final.RepsHi)
	if !ok {
		return current, d, 0, false, nil
	}
	name, movementKey := exerciseKey(ex)
	current = Prescription{
		MovementKey: movementKey, Equipment: equipment,
		RepsLo: repsLo, RepsHi: repsHi, RirLo: *final.TargetRirLo, RirHi: *final.TargetRirHi,
		Load: load, Unit: unit,
	}

	sessions, err := e.logs.FinalWorkingSets(ctx, userID, ex.MovementID, name, equipment, observationLimit)
	if err != nil {
		return current, d, 0, false, err
	}
	var observations []Observation
	for _, s := range sessions {
		if s.RIR == nil {
			// Not a qualifying session, but not a different prescription either.
			continue
		}
		observations = append(observations, observationFrom(s, movementKey, unit))
	}

	d = Decide(current, observations, required)
	if d.Direction == Hold {
		return current, d, 0, false, nil
	}
	newLoad, ok = e.cfg.StepLoad(current.Load, unit, equipment, d.Direction == Raise)
	return current, d, newLoad, ok, nil
}

// equipmentLabel is an equipment type as a reader sees it: "cable pulley".
func equipmentLabel(equipment string) string {
	return strings.ReplaceAll(equipment, "_", " ")
}

// setInputs turns stored sets back into write inputs.
func setInputs(sets []db.WorkoutExerciseSet) []db.WorkoutExerciseSetInput {
	out := make([]db.WorkoutExerciseSetInput, len(sets))
	for i, s := range sets {
		out[i] = setInput(s)
	}
	return out
}

// mergeEquipmentLoads is base with one equipment type's loads taken from
// from, matched by set index; every other load and field stays as in base.
// Each result set carries an explicit (possibly empty) load list, so a write
// never falls back to keeping stored loads.
func mergeEquipmentLoads(base, from []db.WorkoutExerciseSetInput, equipment string) []db.WorkoutExerciseSetInput {
	chosen := map[int]db.WorkoutExerciseSetLoad{}
	for _, s := range from {
		for _, l := range s.Loads {
			if l.EquipmentType == equipment {
				chosen[s.SetIndex] = l
			}
		}
	}
	out := make([]db.WorkoutExerciseSetInput, len(base))
	for i, s := range base {
		out[i] = s
		out[i].Loads = []db.WorkoutExerciseSetLoad{}
		for _, l := range s.Loads {
			if l.EquipmentType != equipment {
				out[i].Loads = append(out[i].Loads, l)
			}
		}
		if l, ok := chosen[s.SetIndex]; ok {
			out[i].Loads = append(out[i].Loads, l)
		}
	}
	return out
}

// exerciseKey is the exercise's display name and the key that matches it to
// its sessions: the movement id when there is one, otherwise the name.
func exerciseKey(ex db.WorkoutExercise) (name, key string) {
	name = strings.TrimSpace(ex.ExerciseName)
	if name == "" {
		name = ex.MovementName
	}
	if ex.MovementID != nil {
		return name, "movement:" + *ex.MovementID
	}
	return name, "name:" + strings.ToLower(name)
}

func repRange(lo, hi *int) (int, int, bool) {
	switch {
	case lo != nil && hi != nil:
		return *lo, *hi, true
	case lo != nil:
		return *lo, *lo, true
	case hi != nil:
		return *hi, *hi, true
	}
	return 0, 0, false
}

// observationFrom maps a logged session onto the rule's terms. A session with
// no snapshotted prescription gets a zero one, which matches nothing and so
// ends a run like any other changed prescription.
func observationFrom(s db.FinalWorkingSet, movementKey, unit string) Observation {
	o := Observation{FinalRIR: *s.RIR}
	o.MovementKey = movementKey
	o.Equipment = s.Equipment
	o.Unit = unit
	if s.TargetRirLo == nil || s.TargetRirHi == nil || s.TargetWeight == nil {
		o.Equipment = ""
		return o
	}
	repsLo, repsHi, ok := repRange(s.TargetRepsLo, s.TargetRepsHi)
	if !ok {
		o.Equipment = ""
		return o
	}
	o.RepsLo, o.RepsHi = repsLo, repsHi
	o.RirLo, o.RirHi = *s.TargetRirLo, *s.TargetRirHi
	o.Load = db.ConvertWeight(*s.TargetWeight, s.WeightUnit, unit)
	return o
}

func setInput(s db.WorkoutExerciseSet) db.WorkoutExerciseSetInput {
	in := db.WorkoutExerciseSetInput{
		SetIndex: s.SetIndex, SetType: s.SetType, RepsLo: s.RepsLo, RepsHi: s.RepsHi,
		DurationSec: s.DurationSec, Tempo: s.Tempo,
		TargetRirLo: s.TargetRirLo, TargetRirHi: s.TargetRirHi,
		TargetWeight: s.TargetWeight, TargetWeightUnit: s.TargetWeightUnit, WeightHint: s.WeightHint,
		RestAfterSec: s.RestAfterSec, Notes: s.Notes,
		Loads: slices.Clone(s.Loads),
	}
	// Both effort vocabularies must agree when both are given; RIR alone is
	// enough and the RPE bounds are derived from it on write.
	if s.TargetRirLo == nil && s.TargetRirHi == nil {
		in.TargetRpeLo, in.TargetRpeHi = s.TargetRpeLo, s.TargetRpeHi
	}
	return in
}
