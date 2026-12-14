package adaptive

import (
	"fmt"
	"strconv"
	"time"
)

// The deload rule (ADR 031 Task 17): offer a week of fewer working sets when
// training load spikes, a movement keeps missing its targets, or form breaks
// down on the same movement twice in a short window.

// Signals a deload can fire on.
const (
	SignalLoadSpike     = "load_spike"
	SignalTargetMisses  = "target_misses"
	SignalFormBreakdown = "form_breakdown"
)

// DeloadConfig is the server's deload policy; DefaultDeloadConfig holds the
// ADR's values, and ConfigFromEnv overrides them.
type DeloadConfig struct {
	// Load spike: session load over the latest AcuteDays complete days is at
	// least LoadSpikePercent of the mean AcuteDays-long load over the
	// ChronicDays complete days before them, with at least MinEffortSessions
	// sessions carrying session effort in each period.
	LoadSpikePercent  int
	AcuteDays         int
	ChronicDays       int
	MinEffortSessions int
	// Target misses: at least MissCount of a movement's last MissSessions
	// sessions fell below target_reps_lo with final-set RIR below target_rir_lo.
	MissSessions int
	MissCount    int
	// Form breakdown: FormBreakdownCount sessions of one movement recording
	// form_breakdown within FormBreakdownDays.
	FormBreakdownCount int
	FormBreakdownDays  int
	// The response: working sets cut by ReductionPercent (keeping at least one
	// per movement) for DurationDays, offered at most once per MinIntervalDays.
	ReductionPercent int
	DurationDays     int
	MinIntervalDays  int
}

func DefaultDeloadConfig() DeloadConfig {
	return DeloadConfig{
		LoadSpikePercent:   150,
		AcuteDays:          7,
		ChronicDays:        28,
		MinEffortSessions:  2,
		MissSessions:       3,
		MissCount:          2,
		FormBreakdownCount: 2,
		FormBreakdownDays:  14,
		ReductionPercent:   40,
		DurationDays:       7,
		MinIntervalDays:    42,
	}
}

// deloadEnv maps each ADAPTIVE_DELOAD_* variable to its field.
func (c *DeloadConfig) deloadEnv() map[string]*int {
	return map[string]*int{
		"ADAPTIVE_DELOAD_LOAD_SPIKE_PERCENT":   &c.LoadSpikePercent,
		"ADAPTIVE_DELOAD_ACUTE_DAYS":           &c.AcuteDays,
		"ADAPTIVE_DELOAD_CHRONIC_DAYS":         &c.ChronicDays,
		"ADAPTIVE_DELOAD_MIN_EFFORT_SESSIONS":  &c.MinEffortSessions,
		"ADAPTIVE_DELOAD_MISS_SESSIONS":        &c.MissSessions,
		"ADAPTIVE_DELOAD_MISS_COUNT":           &c.MissCount,
		"ADAPTIVE_DELOAD_FORM_BREAKDOWN_COUNT": &c.FormBreakdownCount,
		"ADAPTIVE_DELOAD_FORM_BREAKDOWN_DAYS":  &c.FormBreakdownDays,
		"ADAPTIVE_DELOAD_REDUCTION_PERCENT":    &c.ReductionPercent,
		"ADAPTIVE_DELOAD_DURATION_DAYS":        &c.DurationDays,
		"ADAPTIVE_DELOAD_MIN_INTERVAL_DAYS":    &c.MinIntervalDays,
	}
}

func (c DeloadConfig) validate() error {
	switch {
	case c.LoadSpikePercent <= 100:
		return fmt.Errorf("ADAPTIVE_DELOAD_LOAD_SPIKE_PERCENT must be above 100")
	case c.AcuteDays < 1 || c.ChronicDays < 1 || c.DurationDays < 1 || c.FormBreakdownDays < 0:
		return fmt.Errorf("deload windows must be at least one day")
	case c.MinEffortSessions < 1 || c.MissCount < 1 || c.MissSessions < c.MissCount || c.FormBreakdownCount < 2:
		return fmt.Errorf("deload observation counts must be positive, with miss count within miss sessions and at least two form breakdowns")
	case c.ReductionPercent < 1 || c.ReductionPercent > 99:
		return fmt.Errorf("ADAPTIVE_DELOAD_REDUCTION_PERCENT must be between 1 and 99")
	case c.MinIntervalDays < c.DurationDays:
		return fmt.Errorf("ADAPTIVE_DELOAD_MIN_INTERVAL_DAYS must cover the deload itself")
	}
	return nil
}

// DatedLoad is one session's derived session load (session_rpe × minutes).
type DatedLoad struct {
	Date time.Time
	Load float64
}

// SessionOutcome is a session's final working set of one movement and the
// targets snapshotted on it. Nil fields were not recorded.
type SessionOutcome struct {
	Reps         *int
	RIR          *int
	TargetRepsLo *int
	TargetRirLo  *int
}

// Missed: below target_reps_lo and below target_rir_lo, both recorded.
func (o SessionOutcome) Missed() bool {
	return o.Reps != nil && o.RIR != nil && o.TargetRepsLo != nil && o.TargetRirLo != nil &&
		*o.Reps < *o.TargetRepsLo && *o.RIR < *o.TargetRirLo
}

// MovementEvidence is one movement's recent history: its sessions newest
// first, and the dates of sessions recording form_breakdown, newest first.
type MovementEvidence struct {
	Name           string
	Sessions       []SessionOutcome
	FormBreakdowns []time.Time
}

// DeloadEvidence is everything the rule reads.
type DeloadEvidence struct {
	Loads     []DatedLoad
	Movements []MovementEvidence
}

// DeloadTrigger is a fired signal and the sentence telling the user why.
type DeloadTrigger struct {
	Signal string
	Reason string
}

// startOfDay is t's UTC calendar day; "complete days" are UTC days before today.
func startOfDay(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// LoadSpike sums session load over the latest AcuteDays complete days and
// compares it with the mean AcuteDays-long load across the ChronicDays before.
func (c DeloadConfig) LoadSpike(loads []DatedLoad, now time.Time) (acute, mean float64, fired bool) {
	acuteStart := startOfDay(now).AddDate(0, 0, -c.AcuteDays)
	acuteEnd := startOfDay(now)
	chronicStart := acuteStart.AddDate(0, 0, -c.ChronicDays)
	var chronic float64
	var acuteN, chronicN int
	for _, l := range loads {
		switch {
		case !l.Date.Before(acuteStart) && l.Date.Before(acuteEnd):
			acute += l.Load
			acuteN++
		case !l.Date.Before(chronicStart) && l.Date.Before(acuteStart):
			chronic += l.Load
			chronicN++
		}
	}
	mean = chronic * float64(c.AcuteDays) / float64(c.ChronicDays)
	if acuteN < c.MinEffortSessions || chronicN < c.MinEffortSessions {
		return acute, mean, false
	}
	return acute, mean, acute*100 >= float64(c.LoadSpikePercent)*mean-1e-9
}

// TargetMisses: at least MissCount misses among the newest MissSessions.
func (c DeloadConfig) TargetMisses(newestFirst []SessionOutcome) bool {
	misses := 0
	for i, o := range newestFirst {
		if i == c.MissSessions {
			break
		}
		if o.Missed() {
			misses++
		}
	}
	return misses >= c.MissCount
}

// FormBreakdowns: the newest FormBreakdownCount records fall within
// FormBreakdownDays calendar days of each other.
func (c DeloadConfig) FormBreakdowns(newestFirst []time.Time) bool {
	if len(newestFirst) < c.FormBreakdownCount {
		return false
	}
	newest := startOfDay(newestFirst[0])
	oldest := startOfDay(newestFirst[c.FormBreakdownCount-1])
	return newest.Sub(oldest) <= time.Duration(c.FormBreakdownDays)*24*time.Hour
}

// Spaced reports whether a deload may be offered at now, given when the
// previous one started (nil when there was none).
func (c DeloadConfig) Spaced(previousStart *time.Time, now time.Time) bool {
	return previousStart == nil || !now.Before(previousStart.Add(c.MinInterval()))
}

// Evaluate returns the first signal that fires, or nil when none does or the
// previous deload started too recently.
func (c DeloadConfig) Evaluate(ev DeloadEvidence, now time.Time, previousStart *time.Time) *DeloadTrigger {
	if !c.Spaced(previousStart, now) {
		return nil
	}
	if acute, mean, fired := c.LoadSpike(ev.Loads, now); fired {
		return &DeloadTrigger{Signal: SignalLoadSpike, Reason: fmt.Sprintf(
			"Your training load over the last %d days (%s) is at least %d%% of your average over the %d days before (%s per %d days).",
			c.AcuteDays, formatSessionLoad(acute), c.LoadSpikePercent, c.ChronicDays, formatSessionLoad(mean), c.AcuteDays)}
	}
	for _, m := range ev.Movements {
		if c.TargetMisses(m.Sessions) {
			return &DeloadTrigger{Signal: SignalTargetMisses, Reason: fmt.Sprintf(
				"In %d of your last %d %s sessions you fell short of the target reps with less in reserve than planned.",
				c.MissCount, c.MissSessions, m.Name)}
		}
	}
	for _, m := range ev.Movements {
		if c.FormBreakdowns(m.FormBreakdowns) {
			return &DeloadTrigger{Signal: SignalFormBreakdown, Reason: fmt.Sprintf(
				"You recorded form breakdown on %s %d times within %d days.",
				m.Name, c.FormBreakdownCount, c.FormBreakdownDays)}
		}
	}
	return nil
}

// MinInterval is the shortest gap between the starts of two deloads.
func (c DeloadConfig) MinInterval() time.Duration {
	return time.Duration(c.MinIntervalDays) * 24 * time.Hour
}

// DeloadWorkingSets is how many of n prescribed working sets a deload keeps:
// n cut by ReductionPercent and rounded down, but never below one.
func (c DeloadConfig) DeloadWorkingSets(n int) int {
	if n <= 0 {
		return n
	}
	return max(1, n*(100-c.ReductionPercent)/100)
}

func formatSessionLoad(v float64) string {
	return strconv.FormatFloat(v, 'f', 0, 64)
}
