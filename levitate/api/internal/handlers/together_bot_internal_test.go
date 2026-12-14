package handlers

import (
	"context"
	"testing"
)

func TestPlausibleSet(t *testing.T) {
	set := plausibleSet(4, "Bench Press · Set 2")
	if *set.ExerciseName != "Bench Press" || set.StepIndex != 4 || *set.WeightUnit != "lb" ||
		*set.Weight <= 0 || *set.Reps < 8 || set.Skipped {
		t.Errorf("plausibleSet: %+v", set)
	}
	if set := plausibleSet(0, "Plank"); *set.ExerciseName != "Plank" {
		t.Errorf("a label without a set number: %q", *set.ExerciseName)
	}
	if set := plausibleSet(0, " · Set 1"); *set.ExerciseName != " · Set 1" {
		t.Errorf("a label with no name: %q", *set.ExerciseName)
	}
}

func TestStartTogetherBot_UnsetStartsNothing(t *testing.T) {
	if bot := StartTogetherBot(context.Background(), nil, nil, nil, ""); bot != nil {
		t.Fatalf("with no user: %+v, want no bot", bot)
	}
}
