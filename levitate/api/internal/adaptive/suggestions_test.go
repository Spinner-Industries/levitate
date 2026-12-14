package adaptive

import (
	"errors"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// ADR 031 Task 21: the suggestion surface's pure parts.

func TestDisabledRulesFromEnv(t *testing.T) {
	cfg, err := ConfigFromEnv(func(k string) string {
		if k == "ADAPTIVE_DISABLED_RULES" {
			return " deload, load_progression "
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	for rule, want := range map[string]bool{
		RuleDeload: false, RuleLoadProgression: false,
		RuleVolumeEscalation: true, RulePainSubstitution: true, RuleScheduleReshaping: true,
	} {
		if got := cfg.Enabled(rule); got != want {
			t.Errorf("Enabled(%s) = %v, want %v", rule, got, want)
		}
	}
	if !DefaultConfig().Enabled(RuleDeload) {
		t.Error("a rule is disabled by default")
	}
	if _, err := ConfigFromEnv(func(k string) string {
		if k == "ADAPTIVE_DISABLED_RULES" {
			return "deloads"
		}
		return ""
	}); err == nil {
		t.Error("an unknown rule name was accepted")
	}
}

func prescribed(loads ...float64) []db.WorkoutExerciseSet {
	sets := []db.WorkoutExerciseSet{{SetIndex: 0, SetType: "warmup"}}
	for i, l := range loads {
		l := l
		sets = append(sets, db.WorkoutExerciseSet{SetIndex: i + 1, SetType: "working", TargetWeight: &l})
	}
	return sets
}

func TestOverrideSets_TargetWeightShiftsEveryWorkingSet(t *testing.T) {
	sets, err := OverrideSets(db.FieldTargetWeight, prescribed(100, 105), 107.5)
	if err != nil {
		t.Fatal(err)
	}
	if len(sets) != 3 || sets[0].TargetWeight != nil || *sets[1].TargetWeight != 102.5 || *sets[2].TargetWeight != 107.5 {
		t.Errorf("sets = %+v, want every working load moved so the final one is the chosen 107.5", sets)
	}
	if _, err := OverrideSets(db.FieldTargetWeight, prescribed(100), 0); !errors.Is(err, ErrInvalidOverride) {
		t.Errorf("zero load: err = %v, want ErrInvalidOverride", err)
	}
}

func TestOverrideSets_WorkingSetCount(t *testing.T) {
	sets, err := OverrideSets(db.FieldWorkingSets, prescribed(100, 100, 100), 5)
	if err != nil {
		t.Fatal(err)
	}
	if n := countWorking(sets); n != 5 {
		t.Errorf("working sets = %d, want the chosen 5", n)
	}
	sets, _ = OverrideSets(db.FieldWorkingSets, prescribed(100, 100, 100), 2)
	if n := countWorking(sets); n != 2 {
		t.Errorf("working sets = %d, want the chosen 2", n)
	}
	for _, bad := range []float64{0, 2.5, 41} {
		if _, err := OverrideSets(db.FieldWorkingSets, prescribed(100), bad); !errors.Is(err, ErrInvalidOverride) {
			t.Errorf("chosen %v: err = %v, want ErrInvalidOverride", bad, err)
		}
	}
}

func countWorking(sets []db.WorkoutExerciseSetInput) int {
	n := 0
	for _, s := range sets {
		if s.SetType == "working" {
			n++
		}
	}
	return n
}
