package db

import "testing"

func TestSelectSlotExercise(t *testing.T) {
	options := []SlotOption{{ExerciseID: "barbell"}, {ExerciseID: "dumbbell"}, {ExerciseID: "machine"}}
	str := func(v string) *string { return &v }
	cases := []struct {
		name       string
		options    []SlotOption
		lastLogged string
		defaultID  *string
		want       string
	}{
		{"last logged wins", options, "machine", str("dumbbell"), "machine"},
		{"default when never logged", options, "", str("dumbbell"), "dumbbell"},
		{"first option with no default", options, "", nil, "barbell"},
		{"excluded or deleted last choice falls through to default", options, "kettlebell", str("dumbbell"), "dumbbell"},
		{"default no longer an option falls through to first", options, "kettlebell", str("cable"), "barbell"},
		{"no options", nil, "barbell", str("barbell"), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := selectSlotExercise(tc.options, tc.lastLogged, tc.defaultID)
			if (got == nil) != (tc.want == "") || (got != nil && *got != tc.want) {
				t.Errorf("selected = %v, want %q", got, tc.want)
			}
		})
	}
}

func TestEquipmentType(t *testing.T) {
	str := func(v string) *string { return &v }
	cases := []struct {
		rt, wt *string
		want   string
	}{
		{str("weight"), str("dumbbell"), "dumbbell"},
		{str("weight"), nil, ""},
		{str("machine"), str("plate_loaded"), "machine"},
		{str("barbell"), nil, "barbell"},
		{str("cable"), nil, "cable_pulley"},
		{str("bodyweight"), nil, ""},
		{nil, nil, ""},
	}
	for _, tc := range cases {
		if got := EquipmentType(tc.rt, tc.wt); got != tc.want {
			t.Errorf("EquipmentType(%v, %v) = %q, want %q", tc.rt, tc.wt, got, tc.want)
		}
	}
}
