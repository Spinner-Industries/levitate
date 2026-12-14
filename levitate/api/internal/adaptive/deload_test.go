package adaptive

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// ADR 031 Task 17: the deload signals, spacing and set reduction.

// weeklyLoads spreads each week's total over two sessions, oldest week first,
// ending with the latest seven complete days before today.
func weeklyLoads(today time.Time, weeks ...float64) []DatedLoad {
	var out []DatedLoad
	for i, total := range weeks {
		weekStart := today.AddDate(0, 0, -7*(len(weeks)-i))
		out = append(out,
			DatedLoad{Date: weekStart.Add(10 * time.Hour), Load: total / 2},
			DatedLoad{Date: weekStart.AddDate(0, 0, 3).Add(18 * time.Hour), Load: total / 2},
		)
	}
	return out
}

func TestLoadSpike_Threshold(t *testing.T) {
	cfg := DefaultDeloadConfig()
	now := date(2026, 10, 9).Add(15 * time.Hour)
	today := date(2026, 10, 9)

	acute, mean, fired := cfg.LoadSpike(weeklyLoads(today, 200, 200, 200, 200, 300), now)
	if !fired || acute != 300 || mean != 200 {
		t.Errorf("300 after [200 200 200 200]: fired=%v acute=%v mean=%v, want fired at 300 vs 200", fired, acute, mean)
	}
	if _, _, fired := cfg.LoadSpike(weeklyLoads(today, 200, 200, 200, 200, 299), now); fired {
		t.Error("299 after [200 200 200 200] fired, want no trigger")
	}
}

func TestLoadSpike_IgnoresTodayAndOlderHistory(t *testing.T) {
	cfg := DefaultDeloadConfig()
	now := date(2026, 10, 9).Add(15 * time.Hour)
	loads := weeklyLoads(date(2026, 10, 9), 900, 200, 200, 200, 200, 200)
	// Today is not a complete day; a session logged now must not count.
	loads = append(loads, DatedLoad{Date: now, Load: 500})
	if _, _, fired := cfg.LoadSpike(loads, now); fired {
		t.Error("today's session or a week older than 35 days counted toward the load spike")
	}
}

func TestLoadSpike_NeedsTwoEffortSessionsInEachPeriod(t *testing.T) {
	cfg := DefaultDeloadConfig()
	now := date(2026, 10, 9).Add(15 * time.Hour)
	today := date(2026, 10, 9)

	oneAcute := weeklyLoads(today, 200, 200, 200, 200, 0)[:8]
	oneAcute = append(oneAcute, DatedLoad{Date: today.AddDate(0, 0, -2), Load: 1000})
	if _, _, fired := cfg.LoadSpike(oneAcute, now); fired {
		t.Error("fired with one effort session in the latest seven days")
	}

	oneChronic := []DatedLoad{
		{Date: today.AddDate(0, 0, -20), Load: 100},
		{Date: today.AddDate(0, 0, -3), Load: 500},
		{Date: today.AddDate(0, 0, -2), Load: 500},
	}
	if _, _, fired := cfg.LoadSpike(oneChronic, now); fired {
		t.Error("fired with one effort session in the preceding 28 days")
	}
}

func miss() SessionOutcome {
	return SessionOutcome{Reps: ip(5), RIR: ip(0), TargetRepsLo: ip(6), TargetRirLo: ip(1)}
}

func hit() SessionOutcome {
	return SessionOutcome{Reps: ip(7), RIR: ip(2), TargetRepsLo: ip(6), TargetRirLo: ip(1)}
}

func ip(v int) *int { return &v }

func TestTargetMisses(t *testing.T) {
	cfg := DefaultDeloadConfig()
	cases := []struct {
		name     string
		sessions []SessionOutcome
		want     bool
	}{
		{"two of the last three", []SessionOutcome{miss(), hit(), miss()}, true},
		{"two newest", []SessionOutcome{miss(), miss()}, true},
		{"one of the last three", []SessionOutcome{miss(), hit(), hit()}, false},
		{"second miss is the fourth session back", []SessionOutcome{miss(), hit(), hit(), miss()}, false},
		{"short of reps but RIR on target", []SessionOutcome{miss(), {Reps: ip(5), RIR: ip(1), TargetRepsLo: ip(6), TargetRirLo: ip(1)}}, false},
		{"RIR low but reps on target", []SessionOutcome{miss(), {Reps: ip(6), RIR: ip(0), TargetRepsLo: ip(6), TargetRirLo: ip(1)}}, false},
		{"no snapshotted target", []SessionOutcome{miss(), {Reps: ip(5), RIR: ip(0)}}, false},
	}
	for _, tc := range cases {
		if got := cfg.TargetMisses(tc.sessions); got != tc.want {
			t.Errorf("%s: fired = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestFormBreakdowns(t *testing.T) {
	cfg := DefaultDeloadConfig()
	newest := date(2026, 10, 9).Add(19 * time.Hour)
	if !cfg.FormBreakdowns([]time.Time{newest, date(2026, 9, 25).Add(7 * time.Hour)}) {
		t.Error("two records 14 days apart did not trigger")
	}
	if cfg.FormBreakdowns([]time.Time{newest, date(2026, 9, 24).Add(20 * time.Hour)}) {
		t.Error("two records 15 days apart triggered")
	}
	if cfg.FormBreakdowns([]time.Time{newest}) {
		t.Error("a single record triggered")
	}
}

func TestEvaluate_SignalsAndSpacing(t *testing.T) {
	cfg := DefaultDeloadConfig()
	now := date(2026, 10, 9).Add(15 * time.Hour)
	spike := DeloadEvidence{Loads: weeklyLoads(date(2026, 10, 9), 200, 200, 200, 200, 300)}

	trig := cfg.Evaluate(spike, now, nil)
	if trig == nil || trig.Signal != SignalLoadSpike {
		t.Fatalf("load spike: got %+v, want %s", trig, SignalLoadSpike)
	}
	if !strings.Contains(trig.Reason, "training load") || !strings.Contains(trig.Reason, "300") || !strings.Contains(trig.Reason, "200") {
		t.Errorf("load spike reason %q does not say which signal fired", trig.Reason)
	}

	misses := DeloadEvidence{Movements: []MovementEvidence{{Name: "Bench Press", Sessions: []SessionOutcome{miss(), hit(), miss()}}}}
	trig = cfg.Evaluate(misses, now, nil)
	if trig == nil || trig.Signal != SignalTargetMisses || !strings.Contains(trig.Reason, "Bench Press") {
		t.Fatalf("target misses: got %+v", trig)
	}

	form := DeloadEvidence{Movements: []MovementEvidence{{Name: "Back Squat", FormBreakdowns: []time.Time{now, now.AddDate(0, 0, -14)}}}}
	trig = cfg.Evaluate(form, now, nil)
	if trig == nil || trig.Signal != SignalFormBreakdown || !strings.Contains(trig.Reason, "form") || !strings.Contains(trig.Reason, "Back Squat") {
		t.Fatalf("form breakdown: got %+v", trig)
	}

	if trig := cfg.Evaluate(DeloadEvidence{Loads: weeklyLoads(date(2026, 10, 9), 300)}, now, nil); trig != nil {
		t.Errorf("too few load observations: got %+v, want no trigger", trig)
	}

	// 42 days from the previous start, accepted or dismissed alike.
	previous := now.AddDate(0, 0, -41)
	if trig := cfg.Evaluate(spike, now, &previous); trig != nil {
		t.Errorf("41 days after the previous deload: got %+v, want no trigger", trig)
	}
	previous = now.AddDate(0, 0, -42)
	if trig := cfg.Evaluate(spike, now, &previous); trig == nil {
		t.Error("42 days after the previous deload: no trigger, want one")
	}
}

func TestDeloadWorkingSets(t *testing.T) {
	cfg := DefaultDeloadConfig()
	for n, want := range map[int]int{0: 0, 1: 1, 2: 1, 3: 1, 4: 2, 5: 3, 6: 3, 10: 6} {
		if got := cfg.DeloadWorkingSets(n); got != want {
			t.Errorf("DeloadWorkingSets(%d) = %d, want %d", n, got, want)
		}
	}
}

func TestDeloadConfigFromEnv(t *testing.T) {
	env := map[string]string{
		"ADAPTIVE_DELOAD_LOAD_SPIKE_PERCENT": "160",
		"ADAPTIVE_DELOAD_MIN_INTERVAL_DAYS":  "35",
	}
	cfg, err := ConfigFromEnv(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Deload.LoadSpikePercent != 160 || cfg.Deload.MinIntervalDays != 35 || cfg.Deload.ReductionPercent != 40 {
		t.Errorf("deload config = %+v, want overrides merged over defaults", cfg.Deload)
	}
	env["ADAPTIVE_DELOAD_REDUCTION_PERCENT"] = "100"
	if _, err := ConfigFromEnv(func(k string) string { return env[k] }); err == nil {
		t.Error("a 100% reduction was accepted")
	}
}

func setTypes(sets []db.WorkoutExerciseSetInput) string {
	var parts []string
	for i, s := range sets {
		if s.SetIndex != i {
			return fmt.Sprintf("set %d has index %d", i, s.SetIndex)
		}
		parts = append(parts, s.SetType)
	}
	return strings.Join(parts, ",")
}

func TestKeepAndGrowWorkingSets(t *testing.T) {
	load := 100.0
	sets := []db.WorkoutExerciseSet{{SetType: "warmup"}}
	for i := 0; i < 5; i++ {
		sets = append(sets, db.WorkoutExerciseSet{SetType: "working", TargetWeight: &load})
	}
	sets = append(sets, db.WorkoutExerciseSet{SetType: "amrap"})
	for i := range sets {
		sets[i].SetIndex = i
	}

	cut := keepWorkingSets(sets, DefaultDeloadConfig().DeloadWorkingSets(workingSets(sets)))
	if got := setTypes(cut); got != "warmup,working,working,working,amrap" {
		t.Fatalf("cut 5 working sets: got %s, want 3 working sets kept around the others", got)
	}

	var reduced []db.WorkoutExerciseSet
	for _, in := range cut {
		reduced = append(reduced, db.WorkoutExerciseSet{SetIndex: in.SetIndex, SetType: in.SetType, TargetWeight: in.TargetWeight})
	}
	raised := 105.0
	reduced[3].TargetWeight = &raised
	restored := growWorkingSets(reduced, 5)
	if got := setTypes(restored); got != "warmup,working,working,working,working,working,amrap" {
		t.Fatalf("restore to 5: got %s", got)
	}
	if *restored[5].TargetWeight != 105 {
		t.Errorf("restored set load = %v, want the current last working set's 105", *restored[5].TargetWeight)
	}
}

// ADR 039: a movement slot's per-equipment loads survive a deload cut and a
// volume escalation; an added set carries the last working set's loads.
func TestKeepAndGrowWorkingSetsKeepSlotLoads(t *testing.T) {
	loads := func(barbell, dumbbell float64) []db.WorkoutExerciseSetLoad {
		return []db.WorkoutExerciseSetLoad{
			{EquipmentType: "barbell", TargetWeight: barbell, TargetWeightUnit: "lb"},
			{EquipmentType: "dumbbell", TargetWeight: dumbbell, TargetWeightUnit: "lb"},
		}
	}
	sets := []db.WorkoutExerciseSet{
		{SetIndex: 0, SetType: "warmup", Loads: loads(45, 15)},
		{SetIndex: 1, SetType: "working", Loads: loads(135, 50)},
		{SetIndex: 2, SetType: "working", Loads: loads(135, 50)},
		{SetIndex: 3, SetType: "working", Loads: loads(145, 55)},
	}

	cut := keepWorkingSets(sets, 2)
	if len(cut) != 3 {
		t.Fatalf("cut = %d sets, want 3", len(cut))
	}
	for i, in := range cut {
		if len(in.Loads) != 2 || in.Loads[0] != sets[i].Loads[0] || in.Loads[1] != sets[i].Loads[1] {
			t.Errorf("deload set %d loads = %+v, want %+v", i, in.Loads, sets[i].Loads)
		}
	}

	grown := growWorkingSets(sets, 5)
	if got := setTypes(grown); got != "warmup,working,working,working,working,working" {
		t.Fatalf("grow to 5: got %s", got)
	}
	for _, i := range []int{4, 5} {
		if len(grown[i].Loads) != 2 || grown[i].Loads[0].TargetWeight != 145 || grown[i].Loads[1].TargetWeight != 55 {
			t.Errorf("added set %d loads = %+v, want the last working set's 145/55", i, grown[i].Loads)
		}
	}
	grown[4].Loads[0].TargetWeight = 999
	if sets[3].Loads[0].TargetWeight != 145 || grown[5].Loads[0].TargetWeight != 145 {
		t.Error("an added set's loads alias the source set's; editing one moved another")
	}
}

func TestExerciseOccurrenceKeys(t *testing.T) {
	squat := "squat-id"
	exs := []db.WorkoutExercise{
		{ExerciseName: "Back Squat", MovementID: &squat},
		{ExerciseName: "Lunge"},
		{ExerciseName: "Pause Squat", MovementID: &squat},
	}
	got := strings.Join(exerciseOccurrenceKeys(exs), ",")
	if want := "movement:squat-id#0,name:lunge#0,movement:squat-id#1"; got != want {
		t.Errorf("keys = %s, want %s", got, want)
	}
}
