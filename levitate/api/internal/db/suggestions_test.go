package db

import "testing"

// ADR 031 Task 21: per-rule rates from decision counts.

func TestRuleStatsRates(t *testing.T) {
	s := RuleStats{Rule: "deload", Accepted: 6, Rejected: 3, Overridden: 1}
	s.fillRates()
	if s.Total != 10 || s.AcceptRate == nil || *s.AcceptRate != 0.6 || *s.RejectRate != 0.3 || *s.OverrideRate != 0.1 {
		t.Errorf("stats = %+v, want 10 decisions at 60/30/10%%", s)
	}
	empty := RuleStats{Rule: "schedule_reshaping"}
	empty.fillRates()
	if empty.Total != 0 || empty.AcceptRate != nil {
		t.Errorf("no decisions: %+v, want nil rates", empty)
	}
}
