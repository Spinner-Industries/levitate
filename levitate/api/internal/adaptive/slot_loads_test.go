package adaptive

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// ADR 039 Task 3: the pure parts of per-equipment progression for slots.

func slotSet(index int, setType string, barbell, dumbbell float64) db.WorkoutExerciseSet {
	return db.WorkoutExerciseSet{SetIndex: index, SetType: setType, Loads: []db.WorkoutExerciseSetLoad{
		{EquipmentType: "barbell", TargetWeight: barbell, TargetWeightUnit: "lb"},
		{EquipmentType: "dumbbell", TargetWeight: dumbbell, TargetWeightUnit: "lb"},
	}}
}

func loadOf(s db.WorkoutExerciseSetInput, equipment string) float64 {
	for _, l := range s.Loads {
		if l.EquipmentType == equipment {
			return l.TargetWeight
		}
	}
	return -1
}

func TestMergeEquipmentLoads_TakesOnlyTheNamedEquipment(t *testing.T) {
	// The workout now: barbell already raised to 140 by an earlier answer.
	base := setInputs([]db.WorkoutExerciseSet{slotSet(0, "warmup", 95, 25), slotSet(1, "working", 140, 50), slotSet(2, "working", 140, 50)})
	// The dumbbell suggestion, made before the barbell raise.
	from := setInputs([]db.WorkoutExerciseSet{slotSet(0, "warmup", 95, 25), slotSet(1, "working", 135, 55), slotSet(2, "working", 135, 55)})

	got := mergeEquipmentLoads(base, from, "dumbbell")
	for i, want := range [][2]float64{{95, 25}, {140, 55}, {140, 55}} {
		if b, d := loadOf(got[i], "barbell"), loadOf(got[i], "dumbbell"); b != want[0] || d != want[1] {
			t.Errorf("set %d = barbell %v dumbbell %v, want %v / %v", i, b, d, want[0], want[1])
		}
	}
	if loadOf(base[1], "dumbbell") != 50 {
		t.Error("merge modified its base")
	}
	empty := mergeEquipmentLoads([]db.WorkoutExerciseSetInput{{SetIndex: 0}}, nil, "barbell")
	if empty[0].Loads == nil {
		t.Error("merged set has nil loads; a write would keep the stored ones instead")
	}
}

func TestOverrideLoadSets(t *testing.T) {
	current := []db.WorkoutExerciseSet{slotSet(0, "warmup", 95, 25), slotSet(1, "working", 135, 45), slotSet(2, "working", 135, 50)}
	got, err := OverrideLoadSets(current, "dumbbell", 60)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range [][2]float64{{95, 25}, {135, 55}, {135, 60}} {
		if b, d := loadOf(got[i], "barbell"), loadOf(got[i], "dumbbell"); b != want[0] || d != want[1] {
			t.Errorf("set %d = barbell %v dumbbell %v, want %v / %v", i, b, d, want[0], want[1])
		}
	}
	for name, tc := range map[string]struct {
		equipment string
		chosen    float64
	}{
		"no load for the equipment": {"kettlebell", 30},
		"zero":                      {"dumbbell", 0},
		"moves a set below zero":    {"dumbbell", 4},
	} {
		if _, err := OverrideLoadSets(current, tc.equipment, tc.chosen); !errors.Is(err, ErrInvalidOverride) {
			t.Errorf("%s: err = %v, want ErrInvalidOverride", name, err)
		}
	}
}

func TestSlotPainCopyOffersHidingTheExercise(t *testing.T) {
	got := DefaultPainConfig().SlotSuggestionCopy("Dumbbell Bench Press")
	for _, want := range []string{"pain during Dumbbell Bench Press in 2 sessions within 14 days", "hide Dumbbell Bench Press", "qualified health professional"} {
		if !strings.Contains(got, want) {
			t.Errorf("copy %q missing %q", got, want)
		}
	}
	for _, banned := range []string{"alternative", "choice", "swap"} {
		if strings.Contains(strings.ToLower(got), banned) {
			t.Errorf("copy %q uses %q, reserved for other features", got, banned)
		}
	}
}

// ADR 041: a slot with no loads, and any body-area slot, makes no load step.
func TestPlanExercise_LoadlessSlotsMakeNoLoadStep(t *testing.T) {
	lo, hi, rir := 8, 8, 2
	working := db.WorkoutExerciseSet{SetIndex: 0, SetType: "working", RepsLo: &lo, RepsHi: &hi, TargetRirLo: &rir, TargetRirHi: &rir}
	for _, kind := range []string{"movement", "body_area"} {
		ex := db.WorkoutExercise{SlotKind: kind, ExerciseName: "Hamstrings", ExerciseType: "set", Sets: []db.WorkoutExerciseSet{working}}
		changes, err := (&Engine{}).planExercise(context.Background(), "user", ex, 2)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if len(changes) != 0 {
			t.Errorf("%s slot without loads planned %d changes, want none", kind, len(changes))
		}
	}
}
