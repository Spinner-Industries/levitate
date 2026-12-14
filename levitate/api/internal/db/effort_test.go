package db_test

import (
	"errors"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

func intPtr(v int) *int { return &v }

func intVal(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestRPEToRIR(t *testing.T) {
	for rpe, want := range map[int]int{10: 0, 9: 1, 8: 2, 7: 3, 6: 4, 5: 5, 3: 5, 1: 5, 11: 0} {
		if got := db.RPEToRIR(rpe); got != want {
			t.Errorf("RPEToRIR(%d) = %d, want %d", rpe, got, want)
		}
	}
}

func TestRIRToRPE(t *testing.T) {
	// Lossy at the easy end: a clamped "5+" comes back as RPE 5.
	for rir, want := range map[int]int{0: 10, 1: 9, 2: 8, 3: 7, 4: 6, 5: 5} {
		if got := db.RIRToRPE(rir); got != want {
			t.Errorf("RIRToRPE(%d) = %d, want %d", rir, got, want)
		}
	}
}

func TestSetLogInputNormalizeEffort(t *testing.T) {
	cases := []struct {
		name                                         string
		in                                           db.SetLogInput
		wantErr                                      error
		wantRPE, wantRIR, wantRPERight, wantRIRRight any
	}{
		{name: "rpe only", in: db.SetLogInput{RPE: intPtr(8)}, wantRPE: 8, wantRIR: 2},
		{name: "rpe clamps", in: db.SetLogInput{RPE: intPtr(3)}, wantRPE: 3, wantRIR: 5},
		{name: "rir only", in: db.SetLogInput{RIR: intPtr(2)}, wantRPE: 8, wantRIR: 2},
		{name: "rir 5+ is lossy", in: db.SetLogInput{RIR: intPtr(5)}, wantRPE: 5, wantRIR: 5},
		{name: "neither", in: db.SetLogInput{}},
		{name: "matching both", in: db.SetLogInput{RPE: intPtr(4), RIR: intPtr(5)}, wantRPE: 4, wantRIR: 5},
		{
			name:    "unilateral mixed vocabularies",
			in:      db.SetLogInput{RPE: intPtr(8), RIRRight: intPtr(1)},
			wantRPE: 8, wantRIR: 2, wantRPERight: 9, wantRIRRight: 1,
		},
		{
			// Older iOS builds send rpe_right = 0 as an "unset" placeholder.
			name:    "rpe zero placeholder carries no effort",
			in:      db.SetLogInput{RPE: intPtr(8), RPERight: intPtr(0)},
			wantRPE: 8, wantRIR: 2, wantRPERight: 0, wantRIRRight: nil,
		},
		{
			name:         "rir replaces rpe zero placeholder",
			in:           db.SetLogInput{RPERight: intPtr(0), RIRRight: intPtr(1)},
			wantRPERight: 9, wantRIRRight: 1,
		},
		{name: "conflict left", in: db.SetLogInput{RPE: intPtr(8), RIR: intPtr(3)}, wantErr: db.ErrEffortConflict},
		{name: "conflict right", in: db.SetLogInput{RPE: intPtr(8), RIR: intPtr(2), RPERight: intPtr(9), RIRRight: intPtr(2)}, wantErr: db.ErrEffortConflict},
		{name: "rir above range", in: db.SetLogInput{RIR: intPtr(6)}, wantErr: db.ErrRIROutOfRange},
		{name: "rir below range", in: db.SetLogInput{RIRRight: intPtr(-1)}, wantErr: db.ErrRIROutOfRange},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.in
			err := s.NormalizeEffort()
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			if intVal(s.RPE) != tc.wantRPE || intVal(s.RIR) != tc.wantRIR ||
				intVal(s.RPERight) != tc.wantRPERight || intVal(s.RIRRight) != tc.wantRIRRight {
				t.Errorf("got rpe=%v rir=%v rpe_right=%v rir_right=%v, want %v %v %v %v",
					intVal(s.RPE), intVal(s.RIR), intVal(s.RPERight), intVal(s.RIRRight),
					tc.wantRPE, tc.wantRIR, tc.wantRPERight, tc.wantRIRRight)
			}
		})
	}
}

func TestWorkoutExerciseSetInputNormalizeEffort(t *testing.T) {
	cases := []struct {
		name                                       string
		in                                         db.WorkoutExerciseSetInput
		wantErr                                    error
		wantRPELo, wantRPEHi, wantRIRLo, wantRIRHi any
	}{
		// The bounds invert: an RPE 7–9 range is RIR 1–3.
		{name: "rpe range inverts", in: db.WorkoutExerciseSetInput{TargetRpeLo: intPtr(7), TargetRpeHi: intPtr(9)},
			wantRPELo: 7, wantRPEHi: 9, wantRIRLo: 1, wantRIRHi: 3},
		{name: "rpe lo only", in: db.WorkoutExerciseSetInput{TargetRpeLo: intPtr(8)},
			wantRPELo: 8, wantRIRHi: 2},
		{name: "rir range inverts", in: db.WorkoutExerciseSetInput{TargetRirLo: intPtr(1), TargetRirHi: intPtr(3)},
			wantRPELo: 7, wantRPEHi: 9, wantRIRLo: 1, wantRIRHi: 3},
		{name: "matching both", in: db.WorkoutExerciseSetInput{TargetRpeLo: intPtr(7), TargetRpeHi: intPtr(9), TargetRirLo: intPtr(1), TargetRirHi: intPtr(3)},
			wantRPELo: 7, wantRPEHi: 9, wantRIRLo: 1, wantRIRHi: 3},
		{name: "un-inverted bounds conflict", in: db.WorkoutExerciseSetInput{TargetRpeLo: intPtr(7), TargetRpeHi: intPtr(9), TargetRirLo: intPtr(3), TargetRirHi: intPtr(1)},
			wantErr: db.ErrEffortConflict},
		{name: "hi bound conflict", in: db.WorkoutExerciseSetInput{TargetRpeLo: intPtr(7), TargetRirHi: intPtr(2)},
			wantErr: db.ErrEffortConflict},
		{name: "rir out of range", in: db.WorkoutExerciseSetInput{TargetRirHi: intPtr(6)},
			wantErr: db.ErrRIROutOfRange},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.in
			err := s.NormalizeEffort()
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			if intVal(s.TargetRpeLo) != tc.wantRPELo || intVal(s.TargetRpeHi) != tc.wantRPEHi ||
				intVal(s.TargetRirLo) != tc.wantRIRLo || intVal(s.TargetRirHi) != tc.wantRIRHi {
				t.Errorf("got rpe %v–%v rir %v–%v, want rpe %v–%v rir %v–%v",
					intVal(s.TargetRpeLo), intVal(s.TargetRpeHi), intVal(s.TargetRirLo), intVal(s.TargetRirHi),
					tc.wantRPELo, tc.wantRPEHi, tc.wantRIRLo, tc.wantRIRHi)
			}
		})
	}
}

func TestSetLogInputNormalizeEffortChecksTargetRIR(t *testing.T) {
	for _, s := range []db.SetLogInput{
		{TargetRirLo: intPtr(6)},
		{TargetRirHi: intPtr(-1)},
	} {
		if err := s.NormalizeEffort(); !errors.Is(err, db.ErrRIROutOfRange) {
			t.Errorf("target rir %v–%v: err = %v, want ErrRIROutOfRange", intVal(s.TargetRirLo), intVal(s.TargetRirHi), err)
		}
	}
	ok := db.SetLogInput{TargetRirLo: intPtr(0), TargetRirHi: intPtr(5)}
	if err := ok.NormalizeEffort(); err != nil {
		t.Errorf("target rir 0–5: err = %v", err)
	}
}

func TestWorkoutExerciseSetInputNormalizeTargetWeight(t *testing.T) {
	weight := func(v float64) *float64 { return &v }
	unit := func(v string) *string { return &v }
	strVal := func(p *string) any {
		if p == nil {
			return nil
		}
		return *p
	}
	cases := []struct {
		name     string
		in       db.WorkoutExerciseSetInput
		wantErr  error
		wantUnit any
	}{
		{name: "defaults to lb", in: db.WorkoutExerciseSetInput{TargetWeight: weight(135)}, wantUnit: "lb"},
		{name: "empty unit defaults to lb", in: db.WorkoutExerciseSetInput{TargetWeight: weight(135), TargetWeightUnit: unit("")}, wantUnit: "lb"},
		{name: "kg kept", in: db.WorkoutExerciseSetInput{TargetWeight: weight(60), TargetWeightUnit: unit("kg")}, wantUnit: "kg"},
		{name: "unit without load dropped", in: db.WorkoutExerciseSetInput{TargetWeightUnit: unit("kg")}, wantUnit: nil},
		{name: "unknown unit", in: db.WorkoutExerciseSetInput{TargetWeight: weight(10), TargetWeightUnit: unit("stone")}, wantErr: db.ErrInvalidWeightUnit},
		{name: "negative load", in: db.WorkoutExerciseSetInput{TargetWeight: weight(-5)}, wantErr: db.ErrNegativeWeight},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.in
			err := s.NormalizeTargetWeight()
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && strVal(s.TargetWeightUnit) != tc.wantUnit {
				t.Errorf("unit = %v, want %v", strVal(s.TargetWeightUnit), tc.wantUnit)
			}
		})
	}
}

func TestWorkoutExerciseSetInputNormalizeLoads(t *testing.T) {
	load := func(equipment string, weight float64, unit string) db.WorkoutExerciseSetLoad {
		return db.WorkoutExerciseSetLoad{EquipmentType: equipment, TargetWeight: weight, TargetWeightUnit: unit}
	}
	cases := []struct {
		name      string
		loads     []db.WorkoutExerciseSetLoad
		wantErr   error
		wantUnits []string
	}{
		{name: "none", loads: nil},
		{name: "unit defaults to lb", loads: []db.WorkoutExerciseSetLoad{load("barbell", 135, ""), load("dumbbell", 25, "kg")}, wantUnits: []string{"lb", "kg"}},
		{name: "missing equipment", loads: []db.WorkoutExerciseSetLoad{load("", 135, "lb")}, wantErr: db.ErrInvalidLoad},
		{name: "duplicate equipment", loads: []db.WorkoutExerciseSetLoad{load("barbell", 135, "lb"), load("barbell", 95, "lb")}, wantErr: db.ErrInvalidLoad},
		{name: "zero weight", loads: []db.WorkoutExerciseSetLoad{load("barbell", 0, "lb")}, wantErr: db.ErrInvalidLoad},
		{name: "unknown unit", loads: []db.WorkoutExerciseSetLoad{load("barbell", 135, "stone")}, wantErr: db.ErrInvalidWeightUnit},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := db.WorkoutExerciseSetInput{Loads: tc.loads}
			err := s.NormalizeLoads()
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			for i, want := range tc.wantUnits {
				if got := s.Loads[i].TargetWeightUnit; got != want {
					t.Errorf("load %d unit = %q, want %q", i, got, want)
				}
			}
		})
	}
}

func TestSetLogInputValidateTerminationReason(t *testing.T) {
	reason := func(v string) *string { return &v }
	for _, r := range db.TerminationReasons {
		s := db.SetLogInput{TerminationReason: reason(r)}
		if err := s.ValidateTerminationReason(); err != nil {
			t.Errorf("%s: err = %v", r, err)
		}
	}
	for _, s := range []db.SetLogInput{{}, {TerminationReason: reason("")}} {
		if err := s.ValidateTerminationReason(); err != nil || s.TerminationReason != nil {
			t.Errorf("absent reason: err = %v, reason = %v", err, s.TerminationReason)
		}
	}
	bad := db.SetLogInput{TerminationReason: reason("tired")}
	if err := bad.ValidateTerminationReason(); !errors.Is(err, db.ErrInvalidTermination) {
		t.Errorf("unknown reason: err = %v, want ErrInvalidTermination", err)
	}
}

func TestValidateSessionRPE(t *testing.T) {
	for _, v := range []*int{nil, intPtr(0), intPtr(5), intPtr(10)} {
		if err := db.ValidateSessionRPE(v); err != nil {
			t.Errorf("session_rpe %v: err = %v", intVal(v), err)
		}
	}
	for _, v := range []int{-1, 11} {
		if err := db.ValidateSessionRPE(intPtr(v)); !errors.Is(err, db.ErrSessionRPEOutOfRange) {
			t.Errorf("session_rpe %d: err = %v, want ErrSessionRPEOutOfRange", v, err)
		}
	}
}

func TestSessionLoad(t *testing.T) {
	if got := db.SessionLoad(nil, 3600); got != nil {
		t.Errorf("no effort: load = %v, want nil", *got)
	}
	for _, tc := range []struct {
		rpe, seconds int
		want         float64
	}{
		{7, 3600, 420},
		{7, 2730, 318.5},
		{0, 3600, 0},
		{8, 0, 0},
	} {
		got := db.SessionLoad(intPtr(tc.rpe), tc.seconds)
		if got == nil || *got != tc.want {
			t.Errorf("SessionLoad(%d, %d) = %v, want %v", tc.rpe, tc.seconds, got, tc.want)
		}
	}
}
