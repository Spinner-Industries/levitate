package adaptive

import (
	"fmt"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/progress"
)

// Volume escalation (ADR 031 Task 18): when a muscle group's primary movement
// shows no detectable change over at least four weeks of consistent training,
// add one working set a week to it, up to a weekly ceiling. This is the dose
// ladder from Montero & Lundby, and is framed to the user as an experiment in
// dose, never as a finding about their body.

// EscalationConfig is the server's escalation policy; DefaultEscalationConfig
// holds the ADR's values, and ConfigFromEnv overrides them.
type EscalationConfig struct {
	// The trend must be no_detectable_change from observations spanning at
	// least MinSpanDays.
	MinSpanDays int
	// Completed / scheduled sessions over the same dates, capped at 100%, must
	// be at least AdherencePercent.
	AdherencePercent int
	// SetStep working sets are added per escalation, at most once per
	// IntervalDays per muscle group, never past WeeklySetCeiling prescribed
	// working sets per muscle group per seven days.
	SetStep          int
	IntervalDays     int
	WeeklySetCeiling int
	// No escalation during an accepted deload or for PostDeloadDays after it.
	PostDeloadDays int
}

func DefaultEscalationConfig() EscalationConfig {
	return EscalationConfig{
		MinSpanDays:      28,
		AdherencePercent: 80,
		SetStep:          1,
		IntervalDays:     7,
		WeeklySetCeiling: 20,
		PostDeloadDays:   7,
	}
}

func (c *EscalationConfig) escalationEnv() map[string]*int {
	return map[string]*int{
		"ADAPTIVE_ESCALATION_MIN_SPAN_DAYS":      &c.MinSpanDays,
		"ADAPTIVE_ESCALATION_ADHERENCE_PERCENT":  &c.AdherencePercent,
		"ADAPTIVE_ESCALATION_SET_STEP":           &c.SetStep,
		"ADAPTIVE_ESCALATION_INTERVAL_DAYS":      &c.IntervalDays,
		"ADAPTIVE_ESCALATION_WEEKLY_SET_CEILING": &c.WeeklySetCeiling,
		"ADAPTIVE_ESCALATION_POST_DELOAD_DAYS":   &c.PostDeloadDays,
	}
}

func (c EscalationConfig) validate() error {
	switch {
	case c.MinSpanDays < 0 || c.IntervalDays < 0 || c.PostDeloadDays < 0:
		return fmt.Errorf("escalation windows must not be negative")
	case c.AdherencePercent < 1 || c.AdherencePercent > 100:
		return fmt.Errorf("ADAPTIVE_ESCALATION_ADHERENCE_PERCENT must be between 1 and 100")
	case c.SetStep < 1 || c.WeeklySetCeiling < c.SetStep:
		return fmt.Errorf("escalation set step must be at least 1 and within the weekly ceiling")
	}
	return nil
}

// EscalationInput is everything one escalation decision reads.
type EscalationInput struct {
	// Trends of the primary movement, one per side.
	Trends []progress.Trend
	// Completed and scheduled sessions over the trend's observation dates.
	Completed, Scheduled int
	// WeeklySets is the muscle group's prescribed working sets per seven days;
	// AddedSets is how many escalating would add to that.
	WeeklySets, AddedSets int
	// DeloadEndsAt is the end of the latest accepted deload, if any.
	DeloadEndsAt *time.Time
	// LastEscalation is the muscle group's previous escalation, if any.
	LastEscalation *time.Time
	Now            time.Time
}

// Adherent: completed / scheduled, capped at 100%, reaches AdherencePercent.
func (c EscalationConfig) Adherent(completed, scheduled int) bool {
	return scheduled > 0 && min(completed, scheduled)*100 >= c.AdherencePercent*scheduled
}

// Stalled: every side reads no_detectable_change over at least MinSpanDays.
func (c EscalationConfig) Stalled(trends []progress.Trend) bool {
	if len(trends) == 0 {
		return false
	}
	for _, t := range trends {
		if t.Classification != progress.NoDetectableChange || t.SpanDays < float64(c.MinSpanDays) {
			return false
		}
	}
	return true
}

func days(n int) time.Duration { return time.Duration(n) * 24 * time.Hour }

// Escalate applies every condition of the rule.
func (c EscalationConfig) Escalate(in EscalationInput) bool {
	switch {
	case !c.Stalled(in.Trends), !c.Adherent(in.Completed, in.Scheduled):
		return false
	case in.AddedSets < 1 || in.WeeklySets+in.AddedSets > c.WeeklySetCeiling:
		return false
	case in.DeloadEndsAt != nil && in.Now.Before(in.DeloadEndsAt.Add(days(c.PostDeloadDays))):
		return false
	case in.LastEscalation != nil && in.Now.Before(in.LastEscalation.Add(days(c.IntervalDays))):
		return false
	}
	return true
}

// EscalationReason is the one-sentence explanation shown with an escalation.
// It reports what the engine is trying and why, as a deliberate change in dose
// to be tested, and claims nothing about how the user's body responds.
func EscalationReason(exerciseName, muscleGroup string, fromSets, toSets int, spanDays float64) string {
	added := "one more working set"
	if n := toSets - fromSets; n != 1 {
		added = fmt.Sprintf("%d more working sets", n)
	}
	return fmt.Sprintf("Trying %s of %s a week as an experiment in dose (%s volume %d → %d sets), "+
		"since its trend has held steady over %d weeks of consistent training and a little more volume is the best-supported next step to test.",
		added, exerciseName, muscleGroup, fromSets, toSets, int(spanDays)/7)
}
