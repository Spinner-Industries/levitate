package db

import (
	"errors"
	"slices"
)

// Set-level effort is stored in two vocabularies, permanently (ADR 031): legacy
// RPE and reps in reserve (RIR, 0–5 where 5 means "5 or more"). Every write
// that carries either one populates both, so RPE-speaking clients and
// RIR-speaking clients each round-trip their own values exactly.

// MaxRIR is the top of the RIR scale, displayed as "5+".
const MaxRIR = 5

var (
	ErrRIROutOfRange        = errors.New("rir values must be between 0 and 5")
	ErrEffortConflict       = errors.New("rpe and rir values disagree")
	ErrInvalidWeightUnit    = errors.New("target_weight_unit must be lb or kg")
	ErrNegativeWeight       = errors.New("target_weight must not be negative")
	ErrInvalidTermination   = errors.New("termination_reason must be one of hit_target, too_easy, form_breakdown, pain, out_of_time, equipment_unavailable")
	ErrSessionRPEOutOfRange = errors.New("session_rpe must be between 0 and 10")
	ErrInvalidSetType       = errors.New("set_type must be one of warmup, working, amrap, max_unbroken, cooldown")
	ErrInvalidLoad          = errors.New("each load needs an equipment_type, used once per set, and a target_weight above zero")
)

// SetTypes are the accepted values of set_logs.set_type: the prescription's
// set types, plus cooldown for a set logged in a cooldown section.
var SetTypes = []string{"warmup", "working", "amrap", "max_unbroken", "cooldown"}

// TerminationReasons are the accepted values of set_logs.termination_reason.
var TerminationReasons = []string{
	"hit_target", "too_easy", "form_breakdown", "pain", "out_of_time", "equipment_unavailable",
}

// RPEToRIR converts RPE to reps in reserve, clamped to 0–MaxRIR.
func RPEToRIR(rpe int) int {
	return min(max(10-rpe, 0), MaxRIR)
}

// RIRToRPE converts reps in reserve to RPE. It is lossy at the easy end: a
// clamped "5+" (rir = 5) becomes RPE 5, whatever the set's true RPE was.
func RIRToRPE(rir int) int {
	return 10 - rir
}

// reconcileEffort fills whichever of rpe/rir is missing from the other. When
// both are supplied neither takes precedence: they must agree after converting
// RPE to RIR. An RPE of 0 or less carries no effort: the scale starts at 1, and
// older iOS builds send rpe_right = 0 as an "unset" placeholder on every
// unilateral set.
func reconcileEffort(rpe, rir **int) error {
	if *rir != nil && (**rir < 0 || **rir > MaxRIR) {
		return ErrRIROutOfRange
	}
	hasRPE := *rpe != nil && **rpe > 0
	switch {
	case hasRPE && *rir != nil:
		if RPEToRIR(**rpe) != **rir {
			return ErrEffortConflict
		}
	case hasRPE:
		v := RPEToRIR(**rpe)
		*rir = &v
	case *rir != nil:
		v := RIRToRPE(**rir)
		*rpe = &v
	}
	return nil
}

// NormalizeEffort populates both effort vocabularies on a logged set, per side,
// and range-checks the snapshotted RIR target.
func (s *SetLogInput) NormalizeEffort() error {
	for _, target := range []*int{s.TargetRirLo, s.TargetRirHi} {
		if target != nil && (*target < 0 || *target > MaxRIR) {
			return ErrRIROutOfRange
		}
	}
	if err := reconcileEffort(&s.RPE, &s.RIR); err != nil {
		return err
	}
	return reconcileEffort(&s.RPERight, &s.RIRRight)
}

// NormalizeEffort populates both effort vocabularies on a prescription. The
// bounds invert: the hardest RPE (target_rpe_hi) is the fewest reps in reserve
// (target_rir_lo).
func (s *WorkoutExerciseSetInput) NormalizeEffort() error {
	if err := reconcileEffort(&s.TargetRpeHi, &s.TargetRirLo); err != nil {
		return err
	}
	return reconcileEffort(&s.TargetRpeLo, &s.TargetRirHi)
}

// NormalizeTargetWeight validates a prescription's numeric target load and fills
// its unit, which defaults to "lb" like a logged set's weight_unit. A unit with
// no load is dropped so it can't describe nothing.
func (s *WorkoutExerciseSetInput) NormalizeTargetWeight() error {
	if s.TargetWeight == nil {
		s.TargetWeightUnit = nil
		return nil
	}
	if *s.TargetWeight < 0 {
		return ErrNegativeWeight
	}
	if s.TargetWeightUnit == nil || *s.TargetWeightUnit == "" {
		lb := "lb"
		s.TargetWeightUnit = &lb
	}
	if *s.TargetWeightUnit != "lb" && *s.TargetWeightUnit != "kg" {
		return ErrInvalidWeightUnit
	}
	return nil
}

// NormalizeLoads validates a movement slot set's per-equipment loads and fills
// each unit, defaulting to "lb" like TargetWeightUnit.
func (s *WorkoutExerciseSetInput) NormalizeLoads() error {
	seen := map[string]bool{}
	for i := range s.Loads {
		load := &s.Loads[i]
		if load.EquipmentType == "" || seen[load.EquipmentType] || load.TargetWeight <= 0 {
			return ErrInvalidLoad
		}
		seen[load.EquipmentType] = true
		if load.TargetWeightUnit == "" {
			load.TargetWeightUnit = "lb"
		}
		if load.TargetWeightUnit != "lb" && load.TargetWeightUnit != "kg" {
			return ErrInvalidWeightUnit
		}
	}
	return nil
}

// ValidateSetType rejects an unknown set type. An empty string is treated as
// absent, like the rest of the optional set fields.
func (s *SetLogInput) ValidateSetType() error {
	if s.SetType == nil {
		return nil
	}
	if *s.SetType == "" {
		s.SetType = nil
		return nil
	}
	if !slices.Contains(SetTypes, *s.SetType) {
		return ErrInvalidSetType
	}
	return nil
}

// ValidateTerminationReason rejects an unknown termination reason. An empty
// string is treated as absent, like the rest of the optional set fields.
func (s *SetLogInput) ValidateTerminationReason() error {
	if s.TerminationReason == nil {
		return nil
	}
	if *s.TerminationReason == "" {
		s.TerminationReason = nil
		return nil
	}
	if !slices.Contains(TerminationReasons, *s.TerminationReason) {
		return ErrInvalidTermination
	}
	return nil
}

// Session effort is a separate measurement from set-level effort: a 0–10
// rating of the whole session, not closeness to failure, so it has no RIR form.
const MaxSessionRPE = 10

// ValidateSessionRPE range-checks a session effort rating; nil is "not rated".
func ValidateSessionRPE(rpe *int) error {
	if rpe != nil && (*rpe < 0 || *rpe > MaxSessionRPE) {
		return ErrSessionRPEOutOfRange
	}
	return nil
}

// SessionLoad derives a session's load (session_rpe × minutes). It is nil when
// no effort was recorded: an unrated session has unknown load, not zero.
func SessionLoad(sessionRPE *int, durationSeconds int) *float64 {
	if sessionRPE == nil {
		return nil
	}
	load := float64(*sessionRPE) * float64(durationSeconds) / 60
	return &load
}
