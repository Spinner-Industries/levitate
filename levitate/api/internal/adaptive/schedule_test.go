package adaptive

import (
	"strings"
	"testing"
	"time"
)

// ADR 031 Task 20: adherence-driven schedule reshaping.

func scheduleInput(completed, scheduled int) ScheduleInput {
	windowStart := date(2026, 9, 6)
	history := windowStart.AddDate(0, 0, -10)
	return ScheduleInput{
		HistoryStart: &history, WindowStart: windowStart, WindowEnd: windowStart.AddDate(0, 0, 28),
		Completed: completed, Scheduled: scheduled, Now: date(2026, 10, 9).Add(9 * time.Hour),
	}
}

func TestSchedule_CompletionThreshold(t *testing.T) {
	cfg := DefaultScheduleConfig()
	if ev := cfg.Evaluate(scheduleInput(74, 100)); !ev.Suggest {
		t.Error("74% did not trigger")
	}
	if ev := cfg.Evaluate(scheduleInput(75, 100)); ev.Suggest {
		t.Error("exactly 75% triggered")
	}
	// Completion is capped at 100%.
	if ev := cfg.Evaluate(scheduleInput(12, 8)); ev.Suggest || *ev.CompletionRate != 1 {
		t.Errorf("12 of 8: suggest=%v rate=%v, want no suggestion at a capped 100%%", ev.Suggest, *ev.CompletionRate)
	}
}

func TestSchedule_MinimumScheduledSessions(t *testing.T) {
	cfg := DefaultScheduleConfig()
	if ev := cfg.Evaluate(scheduleInput(0, 3)); ev.Suggest {
		t.Error("three scheduled sessions triggered")
	}
	if ev := cfg.Evaluate(scheduleInput(0, 4)); !ev.Suggest {
		t.Error("four scheduled sessions with none completed did not trigger")
	}
	if ev := cfg.Evaluate(scheduleInput(0, 0)); ev.Suggest || ev.CompletionRate != nil {
		t.Errorf("nothing scheduled: %+v, want no suggestion and no rate", ev)
	}
}

func TestSchedule_NeedsTwentyEightDaysOfHistory(t *testing.T) {
	cfg := DefaultScheduleConfig()
	in := scheduleInput(1, 8)
	in.HistoryStart = &in.WindowStart
	if ev := cfg.Evaluate(in); !ev.Suggest || !ev.EnoughHistory {
		t.Error("history starting on the window's first day is 28 complete days, but did not trigger")
	}
	late := in.WindowStart.Add(time.Hour)
	in.HistoryStart = &late
	if ev := cfg.Evaluate(in); ev.Suggest || ev.EnoughHistory {
		t.Error("triggered with history starting inside the window")
	}
	in.HistoryStart = nil
	if ev := cfg.Evaluate(in); ev.Suggest {
		t.Error("triggered with no history")
	}
}

func TestSchedule_SuppressedThirtyDaysAfterThePrevious(t *testing.T) {
	cfg := DefaultScheduleConfig()
	in := scheduleInput(1, 8)
	previous := in.Now.Add(-30*24*time.Hour + time.Nanosecond)
	in.Previous = &previous
	ev := cfg.Evaluate(in)
	if ev.Suggest || !ev.Suppressed || ev.NextEligibleAt == nil || !ev.NextEligibleAt.Equal(previous.Add(30*24*time.Hour)) {
		t.Errorf("just under 30 days after the previous: %+v, want suppressed until 30 days after it", ev)
	}
	previous = in.Now.Add(-30 * 24 * time.Hour)
	if ev := cfg.Evaluate(in); !ev.Suggest || ev.Suppressed {
		t.Error("not permitted at exactly 30 days")
	}
}

func TestSchedule_CopyProtectsConsistency(t *testing.T) {
	cfg := DefaultScheduleConfig()
	ev := cfg.Evaluate(scheduleInput(5, 12))
	if ev.Message == nil || ev.SuggestedTimesPerWeek == nil {
		t.Fatalf("no message or frequency on a suggestion: %+v", ev)
	}
	if *ev.SuggestedTimesPerWeek != 2 {
		t.Errorf("suggested %d a week, want the 2 a week actually managed (5 over 4 weeks, rounded up)", *ev.SuggestedTimesPerWeek)
	}
	msg := *ev.Message
	lower := strings.ToLower(msg)
	for _, want := range []string{"consisten", "5 of 12", "2 sessions a week", "shorter"} {
		if !strings.Contains(lower, want) {
			t.Errorf("message %q lacks %q", msg, want)
		}
	}
	for _, banned := range []string{"lower your", "ambition", "fail", "missed", "only", "behind", "goal", "give up", "easier"} {
		if strings.Contains(lower, banned) {
			t.Errorf("message %q frames this as lowering ambition (%q)", msg, banned)
		}
	}
	if ev := cfg.Evaluate(scheduleInput(0, 4)); *ev.SuggestedTimesPerWeek != 1 || !strings.Contains(*ev.Message, "1 session a week") {
		t.Errorf("nothing completed: %d a week, %q; want 1 session a week", *ev.SuggestedTimesPerWeek, *ev.Message)
	}
}

func TestScheduleConfigFromEnv(t *testing.T) {
	env := map[string]string{"ADAPTIVE_SCHEDULE_COMPLETION_PERCENT": "70", "ADAPTIVE_SCHEDULE_WINDOW_DAYS": "35"}
	cfg, err := ConfigFromEnv(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Schedule.CompletionPercent != 70 || cfg.Schedule.WindowDays != 35 || cfg.Schedule.MinScheduled != 4 || cfg.Schedule.SuppressDays != 30 {
		t.Errorf("schedule config = %+v, want overrides merged over defaults", cfg.Schedule)
	}
	env["ADAPTIVE_SCHEDULE_WINDOW_DAYS"] = "30"
	if _, err := ConfigFromEnv(func(k string) string { return env[k] }); err == nil {
		t.Error("a window that is not whole weeks was accepted")
	}
}
