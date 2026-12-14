package adaptive

import (
	"strings"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/progress"
)

// ADR 031 Task 18: volume escalation on a stalled trend.

func stalled() progress.Trend {
	return progress.Trend{Classification: progress.NoDetectableChange, Observations: 8, SpanDays: 49}
}

func escalation() EscalationInput {
	return EscalationInput{
		Trends: []progress.Trend{stalled()}, Completed: 8, Scheduled: 8,
		WeeklySets: 12, AddedSets: 1, Now: date(2026, 10, 9),
	}
}

func TestEscalation_Adherence(t *testing.T) {
	cfg := DefaultEscalationConfig()
	in := escalation()
	in.Completed, in.Scheduled = 7, 8
	if !cfg.Escalate(in) {
		t.Error("7 of 8 completed sessions did not escalate")
	}
	in.Completed = 6
	if cfg.Escalate(in) {
		t.Error("6 of 8 completed sessions escalated")
	}
	in.Completed, in.Scheduled = 0, 0
	if cfg.Escalate(in) {
		t.Error("escalated with nothing scheduled")
	}
	// Completion is capped at 100%, so extra sessions cannot buy adherence.
	if cfg.Adherent(12, 8) != true || cfg.Adherent(9, 12) != false {
		t.Error("adherence is not completed / scheduled capped at 100%")
	}
}

func TestEscalation_Ceiling(t *testing.T) {
	cfg := DefaultEscalationConfig()
	in := escalation()
	in.WeeklySets = 19
	if !cfg.Escalate(in) {
		t.Error("19 weekly sets could not become 20")
	}
	in.WeeklySets = 20
	if cfg.Escalate(in) {
		t.Error("20 weekly sets became 21")
	}
}

func TestEscalation_OnlyNoDetectableChangeOverFourWeeks(t *testing.T) {
	cfg := DefaultEscalationConfig()
	for _, c := range []string{
		progress.ProbablyImproving, progress.ProbablyDeclining,
		progress.ConfirmedImproving, progress.ConfirmedDeclining, progress.NotEnoughData,
	} {
		in := escalation()
		in.Trends = []progress.Trend{{Classification: c, Observations: 8, SpanDays: 49}}
		if cfg.Escalate(in) {
			t.Errorf("%s escalated", c)
		}
	}

	in := escalation()
	in.Trends = []progress.Trend{{Classification: progress.NoDetectableChange, Observations: 8, SpanDays: 27}}
	if cfg.Escalate(in) {
		t.Error("escalated on a trend spanning less than four weeks")
	}
	in.Trends = nil
	if cfg.Escalate(in) {
		t.Error("escalated with no trend")
	}
	// A unilateral movement escalates only when every side has stalled.
	in.Trends = []progress.Trend{stalled(), {Classification: progress.ProbablyImproving, SpanDays: 49}}
	if cfg.Escalate(in) {
		t.Error("escalated while one side is still improving")
	}
}

func TestEscalation_BlockedDuringAndAfterDeload(t *testing.T) {
	cfg := DefaultEscalationConfig()
	in := escalation()
	ends := in.Now.Add(3 * 24 * time.Hour)
	in.DeloadEndsAt = &ends
	if cfg.Escalate(in) {
		t.Error("escalated during a deload")
	}
	ends = in.Now.Add(-6 * 24 * time.Hour)
	if cfg.Escalate(in) {
		t.Error("escalated six days after a deload ended")
	}
	ends = in.Now.Add(-7 * 24 * time.Hour)
	if !cfg.Escalate(in) {
		t.Error("still blocked seven days after a deload ended")
	}
}

func TestEscalation_OncePerWeek(t *testing.T) {
	cfg := DefaultEscalationConfig()
	in := escalation()
	last := in.Now.Add(-6 * 24 * time.Hour)
	in.LastEscalation = &last
	if cfg.Escalate(in) {
		t.Error("escalated twice within seven days")
	}
	last = in.Now.Add(-7 * 24 * time.Hour)
	if !cfg.Escalate(in) {
		t.Error("blocked a week after the previous escalation")
	}
}

func TestEscalationReason_IsAnExperimentInDose(t *testing.T) {
	r := EscalationReason("Bench Press", "chest", 12, 13, 49)
	for _, want := range []string{"Bench Press", "experiment", "12", "13"} {
		if !strings.Contains(r, want) {
			t.Errorf("reason %q lacks %q", r, want)
		}
	}
	lower := strings.ToLower(r)
	for _, banned := range []string{"your body", "you need", "you respond", "responder", "plateau", "discover"} {
		if strings.Contains(lower, banned) {
			t.Errorf("reason %q makes a claim about the user's body (%q)", r, banned)
		}
	}
	if strings.Count(r, ".") != 1 || !strings.HasSuffix(r, ".") {
		t.Errorf("reason %q is not one sentence", r)
	}
}

func TestEscalationConfigFromEnv(t *testing.T) {
	env := map[string]string{"ADAPTIVE_ESCALATION_WEEKLY_SET_CEILING": "18", "ADAPTIVE_ESCALATION_ADHERENCE_PERCENT": "75"}
	cfg, err := ConfigFromEnv(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Escalation.WeeklySetCeiling != 18 || cfg.Escalation.AdherencePercent != 75 || cfg.Escalation.PostDeloadDays != 7 {
		t.Errorf("escalation config = %+v, want overrides merged over defaults", cfg.Escalation)
	}
	env["ADAPTIVE_ESCALATION_SET_STEP"] = "0"
	if _, err := ConfigFromEnv(func(k string) string { return env[k] }); err == nil {
		t.Error("a zero set step was accepted")
	}
}
