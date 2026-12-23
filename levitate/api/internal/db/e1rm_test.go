package db_test

import (
	"errors"
	"math"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

func f64(v float64) *float64 { return &v }
func str(v string) *string   { return &v }

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// ADR 031 Task 10: e1RM = weight × (1 + (reps + rir) / 30).
func TestEstimateE1RM_Formula(t *testing.T) {
	for _, tc := range []struct {
		weight    float64
		reps, rir int
		want      float64
	}{
		{100, 5, 2, 100 * (1 + 7.0/30)},
		{100, 10, 0, 100 * (1 + 10.0/30)},
		{60, 1, 0, 62},
		{225, 8, 4, 225 * (1 + 12.0/30)},
	} {
		if got := db.EstimateE1RM(tc.weight, tc.reps, tc.rir); !approx(got, tc.want) {
			t.Errorf("EstimateE1RM(%v, %d, %d) = %v, want %v", tc.weight, tc.reps, tc.rir, got, tc.want)
		}
	}
}

func TestEstimateE1RM_ReadsRIRNotRPE(t *testing.T) {
	// Same reps and load, pushed differently: the corrected estimates agree.
	nearFailure := db.EstimateE1RM(100, 8, 0)
	leftInTank := db.EstimateE1RM(100, 6, 2)
	if !approx(nearFailure, leftInTank) {
		t.Errorf("8 reps @ RIR 0 = %v, 6 reps @ RIR 2 = %v; want equal effective reps to agree", nearFailure, leftInTank)
	}
}

func TestQualifyingE1RM_Boundaries(t *testing.T) {
	for _, tc := range []struct {
		name    string
		weight  *float64
		reps    *int
		rir     *int
		qualify bool
	}{
		{"typical working set", f64(100), intPtr(5), intPtr(2), true},
		{"rir at the 4 limit", f64(100), intPtr(5), intPtr(4), true},
		{"rir 5 (5+) is too far from failure", f64(100), intPtr(5), intPtr(5), false},
		{"rir missing", f64(100), intPtr(5), nil, false},
		{"rir 0", f64(100), intPtr(5), intPtr(0), true},
		{"effective reps exactly 12", f64(100), intPtr(10), intPtr(2), true},
		{"effective reps 13", f64(100), intPtr(11), intPtr(2), false},
		{"effective reps 13 with rir 0", f64(100), intPtr(13), intPtr(0), false},
		{"weight missing", nil, intPtr(5), intPtr(2), false},
		{"weight zero", f64(0), intPtr(5), intPtr(2), false},
		{"weight negative", f64(-20), intPtr(5), intPtr(2), false},
		{"tiny positive weight", f64(0.5), intPtr(5), intPtr(2), true},
		{"reps missing", f64(100), nil, intPtr(2), false},
		{"zero reps", f64(100), intPtr(0), intPtr(2), false},
	} {
		got, ok := db.QualifyingE1RM(tc.weight, tc.reps, tc.rir)
		if ok != tc.qualify {
			t.Errorf("%s: qualifies = %v, want %v", tc.name, ok, tc.qualify)
			continue
		}
		if ok && !approx(got, db.EstimateE1RM(*tc.weight, *tc.reps, *tc.rir)) {
			t.Errorf("%s: e1rm = %v", tc.name, got)
		}
		if !ok && got != 0 {
			t.Errorf("%s: excluded set returned %v, want 0 (excluded, not clamped)", tc.name, got)
		}
	}
}

func TestE1RMSet_SetTypeQualification(t *testing.T) {
	for _, tc := range []struct {
		setType *string
		qualify bool
	}{
		{nil, true}, // no prescription row: the prescription default, working
		{str("working"), true},
		{str("warmup"), false},
		{str("cooldown"), false},
		{str("amrap"), false},
		{str("max_unbroken"), false},
	} {
		set := db.E1RMSet{SetType: tc.setType, Weight: f64(100), Reps: intPtr(5), RIR: intPtr(2)}
		if got := len(set.Estimates()) == 1; got != tc.qualify {
			t.Errorf("set_type %v: qualifies = %v, want %v", tc.setType, got, tc.qualify)
		}
	}
}

func TestE1RMSet_BilateralIsOneEstimate(t *testing.T) {
	set := db.E1RMSet{Weight: f64(100), Reps: intPtr(5), RIR: intPtr(1)}
	got := set.Estimates()
	if len(got) != 1 || got[0].Side != db.SideBoth || !approx(got[0].E1RM, 120) {
		t.Errorf("Estimates() = %+v, want one %q estimate of 120", got, db.SideBoth)
	}
}

func TestE1RMSet_UnilateralIsPerSide(t *testing.T) {
	set := db.E1RMSet{
		Weight: f64(30), Reps: intPtr(8), RIR: intPtr(1),
		WeightRight: f64(30), RepsRight: intPtr(6), RIRRight: intPtr(1),
	}
	got := set.Estimates()
	if len(got) != 2 {
		t.Fatalf("Estimates() = %+v, want left and right", got)
	}
	if got[0].Side != db.SideLeft || !approx(got[0].E1RM, 30*(1+9.0/30)) {
		t.Errorf("left = %+v, want 30 × (1 + 9/30)", got[0])
	}
	if got[1].Side != db.SideRight || !approx(got[1].E1RM, 30*(1+7.0/30)) {
		t.Errorf("right = %+v, want 30 × (1 + 7/30)", got[1])
	}
}

func TestE1RMSet_UnilateralSidesQualifyIndependently(t *testing.T) {
	// The right side has no RIR, so only the left is estimated; the right's
	// load is never borrowed from the left.
	set := db.E1RMSet{
		Weight: f64(30), Reps: intPtr(8), RIR: intPtr(1),
		WeightRight: f64(0), RepsRight: intPtr(8), RIRRight: intPtr(1),
	}
	got := set.Estimates()
	if len(got) != 1 || got[0].Side != db.SideLeft {
		t.Errorf("Estimates() = %+v, want only left", got)
	}

	set = db.E1RMSet{
		Weight: f64(30), Reps: intPtr(8), RIR: nil,
		WeightRight: f64(30), RepsRight: intPtr(8), RIRRight: intPtr(2),
	}
	got = set.Estimates()
	if len(got) != 1 || got[0].Side != db.SideRight {
		t.Errorf("Estimates() = %+v, want only right", got)
	}
}

func TestBestE1RMs_BestPerSideWithQualifyingCount(t *testing.T) {
	sets := []db.E1RMSet{
		{Weight: f64(100), Reps: intPtr(5), RIR: intPtr(2)},                         // 123.33
		{Weight: f64(110), Reps: intPtr(3), RIR: intPtr(1)},                         // 124.67
		{Weight: f64(120), Reps: intPtr(2), RIR: nil},                               // excluded: no RIR
		{SetType: str("warmup"), Weight: f64(200), Reps: intPtr(5), RIR: intPtr(0)}, // excluded: warmup
		{Weight: f64(60), Reps: intPtr(15), RIR: intPtr(0)},                         // excluded: 15 effective reps
	}
	got := db.BestE1RMs(sets)
	if len(got) != 1 {
		t.Fatalf("BestE1RMs = %+v, want one estimate", got)
	}
	if !approx(got[0].E1RM, 110*(1+4.0/30)) || got[0].QualifyingSets != 2 || got[0].Side != db.SideBoth {
		t.Errorf("BestE1RMs = %+v, want e1rm 124.67 from 2 qualifying sets", got[0])
	}
}

func TestBestE1RMs_UnilateralCountsPerSide(t *testing.T) {
	sets := []db.E1RMSet{
		{Weight: f64(30), Reps: intPtr(8), RIR: intPtr(1), WeightRight: f64(30), RepsRight: intPtr(8), RIRRight: intPtr(1)},
		{Weight: f64(32), Reps: intPtr(6), RIR: intPtr(1), WeightRight: f64(32), RepsRight: intPtr(6), RIRRight: nil},
	}
	got := db.BestE1RMs(sets)
	if len(got) != 2 {
		t.Fatalf("BestE1RMs = %+v, want left and right", got)
	}
	if got[0].Side != db.SideLeft || got[0].QualifyingSets != 2 || !approx(got[0].E1RM, 32*(1+7.0/30)) {
		t.Errorf("left = %+v, want best 32 × (1 + 7/30) from 2 sets", got[0])
	}
	if got[1].Side != db.SideRight || got[1].QualifyingSets != 1 || !approx(got[1].E1RM, 30*(1+9.0/30)) {
		t.Errorf("right = %+v, want 30 × (1 + 9/30) from 1 set", got[1])
	}
}

func TestBestE1RMs_NothingQualifies(t *testing.T) {
	got := db.BestE1RMs([]db.E1RMSet{{Weight: f64(100), Reps: intPtr(5)}})
	if got == nil || len(got) != 0 {
		t.Errorf("BestE1RMs = %v, want empty non-nil slice", got)
	}
}

func TestConvertWeight(t *testing.T) {
	if got := db.ConvertWeight(100, "kg", "lb"); !approx(got, 100/0.45359237) {
		t.Errorf("100 kg in lb = %v", got)
	}
	if got := db.ConvertWeight(100, "lb", "kg"); !approx(got, 45.359237) {
		t.Errorf("100 lb in kg = %v", got)
	}
	if got := db.ConvertWeight(100, "kg", "kg"); got != 100 {
		t.Errorf("100 kg in kg = %v", got)
	}
}

func TestSetLogInputValidateSetType(t *testing.T) {
	for _, v := range []*string{nil, str("working"), str("warmup"), str("cooldown"), str("amrap"), str("max_unbroken")} {
		s := db.SetLogInput{SetType: v}
		if err := s.ValidateSetType(); err != nil {
			t.Errorf("set_type %v: err = %v", v, err)
		}
	}
	empty := db.SetLogInput{SetType: str("")}
	if err := empty.ValidateSetType(); err != nil || empty.SetType != nil {
		t.Errorf("empty set_type: err = %v, set_type = %v, want nil, nil", err, empty.SetType)
	}
	bad := db.SetLogInput{SetType: str("dropset")}
	if err := bad.ValidateSetType(); !errors.Is(err, db.ErrInvalidSetType) {
		t.Errorf("unknown set_type: err = %v, want ErrInvalidSetType", err)
	}
}

// #155: a two-dumbbell set logged each side at the same reps is one set at the
// two weights added, so 40 and 40 estimates as 80 does.
func TestE1RMSet_TwoDumbbellsJoinSidesAtSameReps(t *testing.T) {
	total := db.E1RMSet{TwoDumbbells: true, Weight: f64(80), Reps: intPtr(8), RIR: intPtr(1)}.Estimates()
	perSide := db.E1RMSet{TwoDumbbells: true, Weight: f64(40), Reps: intPtr(8), RIR: intPtr(1),
		WeightRight: f64(40), RepsRight: intPtr(8), RIRRight: intPtr(1)}.Estimates()
	if len(total) != 1 || len(perSide) != 1 || perSide[0] != total[0] || total[0].Side != db.SideBoth {
		t.Errorf("40 and 40 = %+v, 80 = %+v; want one equal %q estimate", perSide, total, db.SideBoth)
	}

	uneven := db.E1RMSet{TwoDumbbells: true, Weight: f64(40), Reps: intPtr(8), RIR: intPtr(1),
		WeightRight: f64(45), RepsRight: intPtr(8), RIRRight: intPtr(1)}.Estimates()
	if len(uneven) != 1 || uneven[0].Side != db.SideBoth || !approx(uneven[0].E1RM, 85*(1+9.0/30)) {
		t.Errorf("40 and 45 at the same reps = %+v, want one estimate at 85", uneven)
	}

	// The side nearer failure sets the effort, and one side's RIR is enough.
	effort := db.E1RMSet{TwoDumbbells: true, Weight: f64(40), Reps: intPtr(8), RIR: intPtr(3),
		WeightRight: f64(40), RepsRight: intPtr(8), RIRRight: intPtr(1)}.Estimates()
	if len(effort) != 1 || !approx(effort[0].E1RM, 80*(1+9.0/30)) {
		t.Errorf("RIR 3 and 1 = %+v, want 80 at RIR 1", effort)
	}
	oneRIR := db.E1RMSet{TwoDumbbells: true, Weight: f64(40), Reps: intPtr(8),
		WeightRight: f64(40), RepsRight: intPtr(8), RIRRight: intPtr(2)}.Estimates()
	if len(oneRIR) != 1 || !approx(oneRIR[0].E1RM, 80*(1+10.0/30)) {
		t.Errorf("RIR only on the right = %+v, want 80 at RIR 2", oneRIR)
	}
}

func TestE1RMSet_TwoDumbbellsKeepSidesAtDifferentReps(t *testing.T) {
	got := db.E1RMSet{TwoDumbbells: true, Weight: f64(40), Reps: intPtr(8), RIR: intPtr(1),
		WeightRight: f64(40), RepsRight: intPtr(6), RIRRight: intPtr(1)}.Estimates()
	if len(got) != 2 || got[0].Side != db.SideLeft || got[1].Side != db.SideRight ||
		!approx(got[0].E1RM, 40*(1+9.0/30)) || !approx(got[1].E1RM, 40*(1+7.0/30)) {
		t.Errorf("Estimates() = %+v, want left and right at 40", got)
	}
}

// One dumbbell, or no pose, keeps its per-side estimates.
func TestE1RMSet_NotTwoDumbbellsKeepsSides(t *testing.T) {
	got := db.E1RMSet{Weight: f64(40), Reps: intPtr(8), RIR: intPtr(1),
		WeightRight: f64(40), RepsRight: intPtr(8), RIRRight: intPtr(1)}.Estimates()
	if len(got) != 2 || got[0].Side != db.SideLeft || got[1].Side != db.SideRight || !approx(got[0].E1RM, 40*(1+9.0/30)) {
		t.Errorf("Estimates() = %+v, want left and right at 40", got)
	}
}

func TestE1RMSet_Joined(t *testing.T) {
	set := db.E1RMSet{TwoDumbbells: true, Weight: f64(40), Reps: intPtr(8), WeightRight: f64(45), RepsRight: intPtr(8)}
	got := set.Joined()
	if got.Weight == nil || *got.Weight != 85 || got.WeightRight != nil || got.RepsRight != nil || got.RIRRight != nil {
		t.Errorf("Joined() = %+v, want one set at 85", got)
	}
	// A side without a weight has nothing to add.
	set.WeightRight = nil
	if got := set.Joined(); got.Weight == nil || *got.Weight != 40 || got.RepsRight == nil {
		t.Errorf("Joined() with no right weight = %+v, want the set unchanged", got)
	}
}
