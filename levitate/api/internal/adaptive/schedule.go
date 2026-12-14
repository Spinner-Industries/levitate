package adaptive

import (
	"fmt"
	"time"
)

// Adherence-driven schedule reshaping (ADR 031 Task 20): when the user
// completes too few of their scheduled sessions, suggest fewer or shorter
// sessions. Frequency is a scheduling and adherence knob, not a growth knob, so
// the copy is about protecting consistency. It reads only queued_workouts and
// workout_logs; the client holds when it last showed the suggestion.

// ScheduleConfig is the server's policy; DefaultScheduleConfig holds the ADR's
// values, and ConfigFromEnv overrides them.
type ScheduleConfig struct {
	// WindowDays of complete queued weeks are observed; a whole number of weeks.
	WindowDays int
	// Suggest below CompletionPercent, given at least MinScheduled sessions.
	CompletionPercent int
	MinScheduled      int
	// SuppressDays after the previous suggestion, no new one.
	SuppressDays int
}

func DefaultScheduleConfig() ScheduleConfig {
	return ScheduleConfig{WindowDays: 28, CompletionPercent: 75, MinScheduled: 4, SuppressDays: 30}
}

func (c *ScheduleConfig) scheduleEnv() map[string]*int {
	return map[string]*int{
		"ADAPTIVE_SCHEDULE_WINDOW_DAYS":        &c.WindowDays,
		"ADAPTIVE_SCHEDULE_COMPLETION_PERCENT": &c.CompletionPercent,
		"ADAPTIVE_SCHEDULE_MIN_SCHEDULED":      &c.MinScheduled,
		"ADAPTIVE_SCHEDULE_SUPPRESS_DAYS":      &c.SuppressDays,
	}
}

func (c ScheduleConfig) validate() error {
	switch {
	case c.WindowDays < 7 || c.WindowDays%7 != 0:
		return fmt.Errorf("ADAPTIVE_SCHEDULE_WINDOW_DAYS must be a whole number of weeks")
	case c.CompletionPercent < 1 || c.CompletionPercent > 100:
		return fmt.Errorf("ADAPTIVE_SCHEDULE_COMPLETION_PERCENT must be between 1 and 100")
	case c.MinScheduled < 1 || c.SuppressDays < 0:
		return fmt.Errorf("schedule minimum must be positive and suppression not negative")
	}
	return nil
}

// Weeks is the window in queued weeks.
func (c ScheduleConfig) Weeks() int { return c.WindowDays / 7 }

// ScheduleInput is everything one evaluation reads.
type ScheduleInput struct {
	// HistoryStart is the user's first logged or queued day, nil when none.
	HistoryStart *time.Time
	// [WindowStart, WindowEnd) is the observed run of complete weeks.
	WindowStart, WindowEnd time.Time
	Completed, Scheduled   int
	// Previous is when the client last showed a suggestion, if ever.
	Previous *time.Time
	Now      time.Time
}

// ScheduleEvaluation is the verdict and the figures behind it.
type ScheduleEvaluation struct {
	WindowStart time.Time `json:"window_start"`
	WindowEnd   time.Time `json:"window_end"`
	Scheduled   int       `json:"scheduled"`
	Completed   int       `json:"completed"`
	// CompletionRate is completed / scheduled capped at 1; nil when nothing
	// was scheduled.
	CompletionRate *float64 `json:"completion_rate"`
	EnoughHistory  bool     `json:"enough_history"`
	Suppressed     bool     `json:"suppressed"`
	// NextEligibleAt is when a suppressed suggestion may next be made.
	NextEligibleAt *time.Time `json:"next_eligible_at"`
	Suggest        bool       `json:"suggest"`
	// Set only when Suggest is.
	SuggestedTimesPerWeek *int    `json:"suggested_times_per_week"`
	Message               *string `json:"message"`
}

func (c ScheduleConfig) Evaluate(in ScheduleInput) ScheduleEvaluation {
	completed := min(in.Completed, in.Scheduled)
	ev := ScheduleEvaluation{
		WindowStart: in.WindowStart, WindowEnd: in.WindowEnd, Scheduled: in.Scheduled, Completed: completed,
		EnoughHistory: in.HistoryStart != nil && !in.HistoryStart.After(in.WindowStart),
	}
	if in.Scheduled > 0 {
		rate := float64(completed) / float64(in.Scheduled)
		ev.CompletionRate = &rate
	}
	if in.Previous != nil {
		next := in.Previous.Add(days(c.SuppressDays))
		if in.Now.Before(next) {
			ev.Suppressed, ev.NextEligibleAt = true, &next
		}
	}
	low := in.Scheduled >= c.MinScheduled && completed*100 < c.CompletionPercent*in.Scheduled
	if !ev.EnoughHistory || ev.Suppressed || !low {
		return ev
	}
	perWeek := max(1, (completed+c.Weeks()-1)/c.Weeks())
	sessions := "sessions"
	if perWeek == 1 {
		sessions = "session"
	}
	msg := fmt.Sprintf("You completed %d of %d scheduled sessions over the last %d weeks. To protect your consistency, "+
		"consider planning %d %s a week, or shorter sessions, so the plan fits the weeks you actually have. "+
		"Training regularly is what drives progress, and you can add sessions back any time.",
		completed, in.Scheduled, c.Weeks(), perWeek, sessions)
	ev.Suggest, ev.SuggestedTimesPerWeek, ev.Message = true, &perWeek, &msg
	return ev
}
