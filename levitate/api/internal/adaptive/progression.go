// Package adaptive holds the adaptive engine's rules (ADR 031 Phase 3). This
// file is the load progression rule (Task 16): raise or reduce a prescribed
// load when the final working set's reps in reserve sit outside the target
// range for enough consecutive qualifying sessions.
package adaptive

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/progress"
)

// Training-age bands.
const (
	Beginner     = "beginner"
	Intermediate = "intermediate"
	Experienced  = "experienced"
)

// Increment is the smallest real load step for one equipment type, per unit.
type Increment struct {
	LB float64
	KG float64
}

// Config is the server's load progression policy; DefaultConfig holds the
// ADR's values, and ConfigFromEnv overrides them.
type Config struct {
	// Training age in whole months: below IntermediateMonths is beginner,
	// from ExperiencedMonths up is experienced.
	IntermediateMonths int
	ExperiencedMonths  int
	// Consecutive qualifying sessions out of range before the load changes.
	BeginnerSessions int
	TrainedSessions  int
	// Increments by equipment type (see EquipmentType). Equipment without an
	// entry is never adjusted.
	Increments map[string]Increment
	// Deload is the deload rule's policy (Task 17).
	Deload DeloadConfig
	// Escalation is the volume escalation rule's policy (Task 18).
	Escalation EscalationConfig
	// Pain is the pain-substitution rule's policy (Task 19).
	Pain PainConfig
	// Schedule is the schedule-reshaping rule's policy (Task 20).
	Schedule ScheduleConfig
	// DisabledRules switches rules off (ADAPTIVE_DISABLED_RULES, Task 21).
	DisabledRules map[string]bool
	// Progress is the trend policy escalation reads (Task 11's PROGRESS_*).
	Progress progress.Config
}

func DefaultConfig() Config {
	return Config{
		IntermediateMonths: 12,
		ExperiencedMonths:  36,
		BeginnerSessions:   3,
		TrainedSessions:    2,
		Increments: map[string]Increment{
			// Two of the smallest common plates, one per side.
			"barbell":       {LB: 5, KG: 2.5},
			"ez_bar":        {LB: 5, KG: 2.5},
			"trap_bar":      {LB: 5, KG: 2.5},
			"smith_machine": {LB: 5, KG: 2.5},
			"landmine":      {LB: 5, KG: 2.5},
			"plate":         {LB: 5, KG: 2.5},
			// The step between neighbouring dumbbells and kettlebells on a rack.
			"dumbbell":   {LB: 5, KG: 2.5},
			"kettlebell": {LB: 5, KG: 4},
			// One plate of a cable or machine weight stack.
			"cable_pulley": {LB: 5, KG: 2.5},
			"machine":      {LB: 10, KG: 5},
		},
		Deload:     DefaultDeloadConfig(),
		Escalation: DefaultEscalationConfig(),
		Pain:       DefaultPainConfig(),
		Schedule:   DefaultScheduleConfig(),
		Progress:   progress.DefaultConfig(),
	}
}

// ConfigFromEnv reads ADAPTIVE_INTERMEDIATE_MONTHS, ADAPTIVE_EXPERIENCED_MONTHS,
// ADAPTIVE_BEGINNER_SESSIONS and ADAPTIVE_TRAINED_SESSIONS, and
// ADAPTIVE_INCREMENTS as a comma-separated list of equipment:lb:kg entries
// (e.g. "dumbbell:5:2,machine:10:5") merged over the defaults, and the
// ADAPTIVE_DELOAD_*, ADAPTIVE_ESCALATION_*, ADAPTIVE_PAIN_* and
// ADAPTIVE_SCHEDULE_* thresholds (see deloadEnv, escalationEnv, painEnv and
// scheduleEnv), and ADAPTIVE_DISABLED_RULES as a comma-separated list of rule
// names to switch off. Unset values keep their defaults.
func ConfigFromEnv(getenv func(string) string) (Config, error) {
	cfg := DefaultConfig()
	ints := map[string]*int{
		"ADAPTIVE_INTERMEDIATE_MONTHS": &cfg.IntermediateMonths,
		"ADAPTIVE_EXPERIENCED_MONTHS":  &cfg.ExperiencedMonths,
		"ADAPTIVE_BEGINNER_SESSIONS":   &cfg.BeginnerSessions,
		"ADAPTIVE_TRAINED_SESSIONS":    &cfg.TrainedSessions,
	}
	for key, dst := range cfg.Deload.deloadEnv() {
		ints[key] = dst
	}
	for key, dst := range cfg.Escalation.escalationEnv() {
		ints[key] = dst
	}
	for key, dst := range cfg.Pain.painEnv() {
		ints[key] = dst
	}
	for key, dst := range cfg.Schedule.scheduleEnv() {
		ints[key] = dst
	}
	for key, dst := range ints {
		if v := getenv(key); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return DefaultConfig(), fmt.Errorf("%s: %w", key, err)
			}
			*dst = n
		}
	}
	disabled, err := parseDisabledRules(getenv("ADAPTIVE_DISABLED_RULES"))
	if err != nil {
		return DefaultConfig(), err
	}
	cfg.DisabledRules = disabled
	if v := getenv("ADAPTIVE_INCREMENTS"); v != "" {
		for _, entry := range strings.Split(v, ",") {
			parts := strings.Split(strings.TrimSpace(entry), ":")
			if len(parts) != 3 || parts[0] == "" {
				return DefaultConfig(), fmt.Errorf("ADAPTIVE_INCREMENTS: %q is not equipment:lb:kg", entry)
			}
			lb, errLB := strconv.ParseFloat(parts[1], 64)
			kg, errKG := strconv.ParseFloat(parts[2], 64)
			if errLB != nil || errKG != nil || lb <= 0 || kg <= 0 {
				return DefaultConfig(), fmt.Errorf("ADAPTIVE_INCREMENTS: %q needs positive lb and kg steps", entry)
			}
			cfg.Increments[parts[0]] = Increment{LB: lb, KG: kg}
		}
	}
	switch {
	case cfg.IntermediateMonths < 1 || cfg.ExperiencedMonths <= cfg.IntermediateMonths:
		return DefaultConfig(), fmt.Errorf("adaptive bands must satisfy 0 < intermediate < experienced months")
	case cfg.BeginnerSessions < 1 || cfg.TrainedSessions < 1:
		return DefaultConfig(), fmt.Errorf("adaptive session counts must be at least 1")
	}
	if err := cfg.Deload.validate(); err != nil {
		return DefaultConfig(), err
	}
	if err := cfg.Escalation.validate(); err != nil {
		return DefaultConfig(), err
	}
	if err := cfg.Pain.validate(); err != nil {
		return DefaultConfig(), err
	}
	if err := cfg.Schedule.validate(); err != nil {
		return DefaultConfig(), err
	}
	progressCfg, err := progress.ConfigFromEnv(getenv)
	if err != nil {
		return DefaultConfig(), err
	}
	cfg.Progress = progressCfg
	return cfg, nil
}

// TrainingAgeMonths is the whole months elapsed from startedOn to asOf, or -1
// when startedOn is missing or in the future.
func TrainingAgeMonths(startedOn *time.Time, asOf time.Time) int {
	if startedOn == nil || startedOn.After(asOf) {
		return -1
	}
	months := (asOf.Year()-startedOn.Year())*12 + int(asOf.Month()-startedOn.Month())
	if asOf.Day() < startedOn.Day() {
		months--
	}
	return months
}

// Band is the user's training-age band; a missing or future start date is the
// conservative beginner band.
func (c Config) Band(startedOn *time.Time, asOf time.Time) string {
	months := TrainingAgeMonths(startedOn, asOf)
	switch {
	case months >= c.ExperiencedMonths:
		return Experienced
	case months >= c.IntermediateMonths:
		return Intermediate
	}
	return Beginner
}

// RequiredSessions is how many consecutive out-of-range sessions a band needs
// before the load changes.
func (c Config) RequiredSessions(band string) int {
	if band == Beginner {
		return c.BeginnerSessions
	}
	return c.TrainedSessions
}

// EquipmentType reduces an exercise's resistance_type / weight_type to the key
// increments are configured by. It lives in db so movement slot logging and
// authoring share the vocabulary (ADR 039).
func EquipmentType(resistanceType, weightType *string) string {
	return db.EquipmentType(resistanceType, weightType)
}

// StepLoad moves load to the neighbouring value on the equipment's step grid:
// the smallest available value above it (up) or the largest below it (down).
// It reports false when the equipment has no configured step, the unit is
// unknown, or a reduction would reach zero.
func (c Config) StepLoad(load float64, unit, equipment string, up bool) (float64, bool) {
	inc, ok := c.Increments[equipment]
	if !ok {
		return 0, false
	}
	var step float64
	switch unit {
	case "lb":
		step = inc.LB
	case "kg":
		step = inc.KG
	default:
		return 0, false
	}
	const eps = 1e-9
	var next float64
	if up {
		next = (math.Floor(load/step+eps) + 1) * step
	} else {
		next = (math.Ceil(load/step-eps) - 1) * step
	}
	if next <= 0 {
		return 0, false
	}
	return math.Round(next*1000) / 1000, true
}

// Prescription is what a qualifying session must share with the current one:
// movement, equipment type, target rep range and target RIR range. Load is the
// prescribed load in Unit; a session logged at a different prescribed load
// belongs to an earlier step, so a load change also starts a new sequence.
type Prescription struct {
	MovementKey string
	Equipment   string
	RepsLo      int
	RepsHi      int
	RirLo       int
	RirHi       int
	Load        float64
	Unit        string
}

func (p Prescription) sameAs(q Prescription) bool {
	return p.MovementKey == q.MovementKey && p.Equipment == q.Equipment &&
		p.RepsLo == q.RepsLo && p.RepsHi == q.RepsHi && p.RirLo == q.RirLo && p.RirHi == q.RirHi &&
		p.Unit == q.Unit && math.Abs(p.Load-q.Load) < loadTolerance
}

// loadTolerance absorbs lb/kg conversion and client rounding of a snapshotted
// target load; real steps are never this small.
const loadTolerance = 0.25

// Observation is one qualifying session: its final working set's RIR and the
// prescription it was logged against.
type Observation struct {
	Prescription
	FinalRIR int
}

// Directions of a decision.
const (
	Hold   = 0
	Raise  = 1
	Reduce = -1
)

// Decision is the rule's verdict for one exercise.
type Decision struct {
	// Direction is Raise or Reduce only when Streak reached Required.
	Direction int
	// Streak counts consecutive sessions on the same side of the range, newest
	// first; zero when the newest session was in range or does not match.
	Streak   int
	Required int
	// High is true when the streak is above target_rir_hi, false when below lo.
	High bool
}

// Decide applies the rule to newest-first observations. Only the unbroken run
// of sessions that match current counts; an in-range session or a changed
// prescription ends the run.
func Decide(current Prescription, newestFirst []Observation, required int) Decision {
	d := Decision{Direction: Hold, Required: required}
	if len(newestFirst) == 0 || !newestFirst[0].sameAs(current) {
		return d
	}
	side := func(o Observation) int {
		switch {
		case o.FinalRIR > o.RirHi:
			return 1
		case o.FinalRIR < o.RirLo:
			return -1
		}
		return 0
	}
	first := side(newestFirst[0])
	if first == 0 {
		return d
	}
	d.High = first == 1
	for _, o := range newestFirst {
		if !o.sameAs(current) || side(o) != first {
			break
		}
		d.Streak++
	}
	if d.Streak >= required {
		d.Direction = first
	}
	return d
}

// Reason is the one-sentence explanation shown with an adjustment.
func Reason(exerciseName string, from, to float64, unit string, d Decision, rirLo, rirHi int) string {
	sessions := "session"
	if d.Streak != 1 {
		sessions = fmt.Sprintf("%d sessions", d.Streak)
	}
	verb, comparison := "Raised", "more"
	if !d.High {
		verb, comparison = "Lowered", "fewer"
	}
	target := fmt.Sprintf("%d–%d", rirLo, rirHi)
	if rirLo == rirHi {
		target = strconv.Itoa(rirLo)
	}
	return fmt.Sprintf("%s %s from %s to %s %s because your last %s ended with %s reps in reserve than the %s target.",
		verb, exerciseName, formatLoad(from), formatLoad(to), unit, sessions, comparison, target)
}

func formatLoad(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}
