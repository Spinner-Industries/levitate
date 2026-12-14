package db

import "testing"

func TestDescribeAndSummarizeSets(t *testing.T) {
	lo, hi, rirLo, rirHi := 8, 10, 1, 3
	weight, kg := 62.5, "kg"
	working := describeSet("working", &lo, &hi, nil, &rirLo, &rirHi, &weight, &kg, nil)
	if working != "8–10 reps @ 62.5 kg, 1–3 RIR" {
		t.Errorf("describeSet = %q", working)
	}
	warmup := describeSet("warmup", &lo, &lo, nil, nil, nil, nil, nil, nil)
	if warmup != "warm-up 8 reps" {
		t.Errorf("warm-up = %q", warmup)
	}
	whole := 135.0
	if got := describeSet("working", &lo, nil, nil, nil, nil, &whole, nil, nil); got != "8 reps @ 135 lb" {
		t.Errorf("whole-number load = %q", got)
	}
	slot := []WorkoutExerciseSetLoad{
		{EquipmentType: "dumbbell", TargetWeight: 30, TargetWeightUnit: "lb"},
		{EquipmentType: "smith_machine", TargetWeight: 42.5, TargetWeightUnit: "kg"},
	}
	if got := describeSet("working", &lo, &hi, nil, &rirLo, &rirHi, nil, nil, slot); got != "8–10 reps @ dumbbell 30 lb / smith machine 42.5 kg, 1–3 RIR" {
		t.Errorf("slot loads = %q", got)
	}
	if got := summarizeSets([]string{warmup, working, working, working}); got != "1 × warm-up 8 reps; 3 × 8–10 reps @ 62.5 kg, 1–3 RIR" {
		t.Errorf("summarizeSets = %q", got)
	}
	sets, reps := 3, 10
	if got := summarizeSuggested(&sets, &reps); got != "3 × 10 reps" {
		t.Errorf("summarizeSuggested = %q", got)
	}
}

func TestDiffVersionExercises(t *testing.T) {
	before := []versionExercise{
		{key: "squat#0", name: "Squat", summary: "3 × 5 reps"},
		{key: "row#0", name: "Row", summary: "3 × 10 reps"},
		{key: "curl#0", name: "Curl", summary: "2 × 12 reps"},
	}
	after := []versionExercise{
		{key: "squat#0", name: "Squat", summary: "3 × 5 reps @ 225 lb"},
		{key: "row#0", name: "Row", summary: "3 × 10 reps"},
		{key: "dip#0", name: "Dip", summary: "3 × 8 reps"},
	}
	changes := diffVersionExercises(before, after)
	if len(changes) != 3 {
		t.Fatalf("changes = %+v, want 3", changes)
	}
	want := []struct{ name, kind string }{{"Squat", "changed"}, {"Dip", "added"}, {"Curl", "removed"}}
	for i, w := range want {
		if changes[i].ExerciseName != w.name || changes[i].Kind != w.kind {
			t.Errorf("change %d = %s %s, want %s %s", i, changes[i].ExerciseName, changes[i].Kind, w.name, w.kind)
		}
	}
	if *changes[0].Before != "3 × 5 reps" || *changes[0].After != "3 × 5 reps @ 225 lb" {
		t.Errorf("changed before/after = %q → %q", *changes[0].Before, *changes[0].After)
	}
	if changes[1].Before != nil || changes[2].After != nil {
		t.Error("added change has a before, or removed change has an after")
	}
	if got := diffVersionExercises(before, before); len(got) != 0 {
		t.Errorf("identical versions: %+v, want no changes", got)
	}
}
