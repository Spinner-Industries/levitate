package adaptive

import (
	"fmt"
	"time"
)

// Pain-triggered exercise substitution (ADR 031 Task 19): when pain is reported
// on the same movement in two sessions within a short window, suggest a
// substitute from the same movement pattern. Always a suggestion, never a
// change to any workout, and the copy offers no interpretation of the pain.

// PainConfig is the server's policy; DefaultPainConfig holds the ADR's values,
// and ConfigFromEnv overrides them.
type PainConfig struct {
	// Reports sessions of one movement recording pain within WindowDays
	// calendar days of each other, both ends counted.
	WindowDays int
	Reports    int
	// SuppressDays after a dismissal, no new suggestion for that movement.
	SuppressDays int
}

func DefaultPainConfig() PainConfig {
	return PainConfig{WindowDays: 14, Reports: 2, SuppressDays: 30}
}

func (c *PainConfig) painEnv() map[string]*int {
	return map[string]*int{
		"ADAPTIVE_PAIN_WINDOW_DAYS":   &c.WindowDays,
		"ADAPTIVE_PAIN_REPORTS":       &c.Reports,
		"ADAPTIVE_PAIN_SUPPRESS_DAYS": &c.SuppressDays,
	}
}

func (c PainConfig) validate() error {
	switch {
	case c.WindowDays < 0 || c.SuppressDays < 0:
		return fmt.Errorf("pain windows must not be negative")
	case c.Reports < 2:
		return fmt.Errorf("ADAPTIVE_PAIN_REPORTS must be at least 2")
	}
	return nil
}

// Triggered: the newest Reports sessions with pain, newest first, fall within
// WindowDays calendar days.
func (c PainConfig) Triggered(newestFirst []time.Time) bool {
	if len(newestFirst) < c.Reports {
		return false
	}
	newest := startOfDay(newestFirst[0])
	oldest := startOfDay(newestFirst[c.Reports-1])
	return newest.Sub(oldest) <= days(c.WindowDays)
}

// Suppressed: less than SuppressDays since the movement's last dismissal.
func (c PainConfig) Suppressed(dismissedAt *time.Time, now time.Time) bool {
	return dismissedAt != nil && now.Before(dismissedAt.Add(days(c.SuppressDays)))
}

// SuggestionCopy is what the user reads. It states what was reported and what
// they may do, and recommends a professional for persistent pain; it never
// interprets the pain or advises on it.
func (c PainConfig) SuggestionCopy(exerciseName string, substitute *string) string {
	swap := "a different exercise"
	if substitute != nil {
		swap = *substitute + ", a similar movement"
	}
	return fmt.Sprintf("You reported pain during %s in %d sessions within %d days. If you'd like, you could swap it for %s. "+
		"If the pain persists, consider talking to a qualified health professional.",
		exerciseName, c.Reports, c.WindowDays, swap)
}

// SlotSuggestionCopy is the copy when the pain was reported on a slot whose
// exercise the trainee picks (ADRs 039-041), so it offers picking another and
// hiding the painful one rather than replacing the movement.
func (c PainConfig) SlotSuggestionCopy(exerciseName string) string {
	return fmt.Sprintf("You reported pain during %s in %d sessions within %d days. If you'd like, you could pick a different exercise for this slot, "+
		"or hide %s from its list. If the pain persists, consider talking to a qualified health professional.",
		exerciseName, c.Reports, c.WindowDays, exerciseName)
}
