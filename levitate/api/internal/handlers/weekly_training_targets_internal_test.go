package handlers

import (
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

func TestValidateTrainingTarget(t *testing.T) {
	s := func(v string) *string { return &v }
	n := func(v int) *int { return &v }
	movement := "00000000-0000-0000-0000-000000000001"
	tests := []struct {
		name  string
		in    db.WeeklyTrainingTargetInput
		valid bool
	}{
		{"movement sessions 2-3", db.WeeklyTrainingTargetInput{Kind: "movement", MovementID: s(movement), Unit: "sessions", MinPerWeek: n(2), MaxPerWeek: n(3)}, true},
		{"legs 3 days", db.WeeklyTrainingTargetInput{Kind: "body_area", BodyArea: s("legs"), Unit: "sessions", MinPerWeek: n(3)}, true},
		{"muscle group sets at most", db.WeeklyTrainingTargetInput{Kind: "muscle_group", MuscleGroup: s("Lower Legs"), Unit: "sets", MaxPerWeek: n(12)}, true},
		{"min equals max", db.WeeklyTrainingTargetInput{Kind: "family", FamilyID: s(movement), Unit: "sets", MinPerWeek: n(4), MaxPerWeek: n(4)}, true},
		{"unknown body area", db.WeeklyTrainingTargetInput{Kind: "body_area", BodyArea: s("arms"), Unit: "sessions", MinPerWeek: n(1)}, false},
		{"other is not a target area", db.WeeklyTrainingTargetInput{Kind: "body_area", BodyArea: s("other"), Unit: "sessions", MinPerWeek: n(1)}, false},
		{"unknown kind", db.WeeklyTrainingTargetInput{Kind: "exercise", Unit: "sets", MinPerWeek: n(1)}, false},
		{"missing subject", db.WeeklyTrainingTargetInput{Kind: "movement", Unit: "sets", MinPerWeek: n(1)}, false},
		{"a second subject", db.WeeklyTrainingTargetInput{Kind: "movement", MovementID: s(movement), BodyArea: s("legs"), Unit: "sets", MinPerWeek: n(1)}, false},
		{"movement id not an id", db.WeeklyTrainingTargetInput{Kind: "movement", MovementID: s("squat"), Unit: "sets", MinPerWeek: n(1)}, false},
		{"unknown unit", db.WeeklyTrainingTargetInput{Kind: "body_area", BodyArea: s("legs"), Unit: "minutes", MinPerWeek: n(1)}, false},
		{"no bounds", db.WeeklyTrainingTargetInput{Kind: "body_area", BodyArea: s("legs"), Unit: "sessions"}, false},
		{"min above max", db.WeeklyTrainingTargetInput{Kind: "body_area", BodyArea: s("legs"), Unit: "sessions", MinPerWeek: n(4), MaxPerWeek: n(3)}, false},
		{"negative", db.WeeklyTrainingTargetInput{Kind: "body_area", BodyArea: s("legs"), Unit: "sessions", MinPerWeek: n(-1)}, false},
		{"blank muscle group", db.WeeklyTrainingTargetInput{Kind: "muscle_group", MuscleGroup: s("  "), Unit: "sets", MinPerWeek: n(1)}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := validateTrainingTarget(&tt.in)
			if (msg == "") != tt.valid {
				t.Errorf("validateTrainingTarget = %q, want valid=%v", msg, tt.valid)
			}
		})
	}
}
