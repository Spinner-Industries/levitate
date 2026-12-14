package adaptive

import (
	"strings"
	"testing"
	"time"
)

// ADR 031 Task 19: pain-triggered exercise substitution.

func TestPainTriggered_Window(t *testing.T) {
	cfg := DefaultPainConfig()
	newest := date(2026, 10, 9).Add(18 * time.Hour)
	if !cfg.Triggered([]time.Time{newest, date(2026, 9, 25).Add(6 * time.Hour)}) {
		t.Error("two reports exactly 14 days apart did not trigger")
	}
	if cfg.Triggered([]time.Time{newest, date(2026, 9, 24).Add(23 * time.Hour)}) {
		t.Error("two reports 15 days apart triggered")
	}
	if cfg.Triggered([]time.Time{newest}) {
		t.Error("one report triggered")
	}
	// Only the newest reports count: an old pair does not fire on a new report.
	if cfg.Triggered([]time.Time{newest, date(2026, 8, 1), date(2026, 7, 30)}) {
		t.Error("an old pair of reports triggered on a new one")
	}
}

func TestPainSuppressed_ThirtyDaysAfterDismissal(t *testing.T) {
	cfg := DefaultPainConfig()
	dismissed := date(2026, 9, 1).Add(10*time.Hour + 30*time.Minute)
	if !cfg.Suppressed(&dismissed, dismissed) {
		t.Error("not suppressed at the dismissal")
	}
	if !cfg.Suppressed(&dismissed, dismissed.Add(30*24*time.Hour-time.Nanosecond)) {
		t.Error("not suppressed just under 30 days later")
	}
	if cfg.Suppressed(&dismissed, dismissed.Add(30*24*time.Hour)) {
		t.Error("still suppressed at exactly 30 days")
	}
	if cfg.Suppressed(nil, dismissed) {
		t.Error("suppressed with no dismissal")
	}
}

func TestPainSuggestionCopy(t *testing.T) {
	cfg := DefaultPainConfig()
	sub := "Goblet Squat"
	for _, copy := range []string{cfg.SuggestionCopy("Back Squat", &sub), cfg.SuggestionCopy("Back Squat", nil)} {
		lower := strings.ToLower(copy)
		if !strings.Contains(copy, "Back Squat") || !strings.Contains(lower, "professional") || !strings.Contains(lower, "persist") {
			t.Errorf("copy %q does not name the exercise and recommend a professional for persistent pain", copy)
		}
		for _, banned := range []string{
			"injur", "strain", "sprain", "tendon", "tendin", "inflam", "diagnos", "symptom", "condition",
			"cause", "because", "means", "sign of", "likely", "ice", "stretch", "rest ", "should", "must", "treat",
		} {
			if strings.Contains(lower, banned) {
				t.Errorf("copy %q offers interpretation or medical guidance (%q)", copy, banned)
			}
		}
	}
	if !strings.Contains(cfg.SuggestionCopy("Back Squat", &sub), "Goblet Squat") {
		t.Error("copy does not name the substitute")
	}
}

func TestPainConfigFromEnv(t *testing.T) {
	env := map[string]string{"ADAPTIVE_PAIN_WINDOW_DAYS": "10", "ADAPTIVE_PAIN_SUPPRESS_DAYS": "45"}
	cfg, err := ConfigFromEnv(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Pain.WindowDays != 10 || cfg.Pain.SuppressDays != 45 || cfg.Pain.Reports != 2 {
		t.Errorf("pain config = %+v, want overrides merged over defaults", cfg.Pain)
	}
	env["ADAPTIVE_PAIN_REPORTS"] = "1"
	if _, err := ConfigFromEnv(func(k string) string { return env[k] }); err == nil {
		t.Error("a single required report was accepted")
	}
}
