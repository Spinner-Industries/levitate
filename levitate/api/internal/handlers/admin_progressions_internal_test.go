package handlers

import "testing"

func TestParseStructureWeeksOrdersWeeksNumerically(t *testing.T) {
	weeks, byWeek, err := parseStructureWeeks(`{"week10":[{"workoutRootId":"c","name":"C"}],"week2":[{"workoutRootId":"b","name":"B"}],"notes":[],"week1":[{"workoutRootId":"a","name":"A"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(weeks) != 3 || weeks[0] != 1 || weeks[1] != 2 || weeks[2] != 10 {
		t.Fatalf("weeks = %v", weeks)
	}
	if byWeek[2][0].WorkoutRootID != "b" || byWeek[2][0].Name != "B" {
		t.Fatalf("week 2 = %#v", byWeek[2])
	}
}

func TestParseStructureWeeksEmptyAndInvalid(t *testing.T) {
	if weeks, _, err := parseStructureWeeks(`{}`); err != nil || len(weeks) != 0 {
		t.Fatalf("empty: %v %v", weeks, err)
	}
	if _, _, err := parseStructureWeeks(`not json`); err == nil {
		t.Fatal("expected an error for invalid JSON")
	}
}
