package adaptive

import (
	"testing"
	"time"
)

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func bench() Prescription {
	return Prescription{MovementKey: "movement:bench", Equipment: "barbell", RepsLo: 6, RepsHi: 8, RirLo: 1, RirHi: 3, Load: 135, Unit: "lb"}
}

func obs(p Prescription, rir int) Observation { return Observation{Prescription: p, FinalRIR: rir} }

func TestBands(t *testing.T) {
	cfg := DefaultConfig()
	asOf := date(2026, 10, 9)
	ptr := func(t time.Time) *time.Time { return &t }
	cases := []struct {
		name    string
		started *time.Time
		want    string
	}{
		{"missing", nil, Beginner},
		{"future", ptr(date(2027, 1, 1)), Beginner},
		{"11 months", ptr(date(2025, 11, 9)), Beginner},
		{"one day short of 12 months", ptr(date(2025, 10, 10)), Beginner},
		{"exactly 12 months", ptr(date(2025, 10, 9)), Intermediate},
		{"35 months", ptr(date(2023, 11, 9)), Intermediate},
		{"36 months", ptr(date(2023, 10, 9)), Experienced},
	}
	for _, tc := range cases {
		if got := cfg.Band(tc.started, asOf); got != tc.want {
			t.Errorf("%s: band = %s, want %s", tc.name, got, tc.want)
		}
	}
	if cfg.RequiredSessions(Beginner) != 3 || cfg.RequiredSessions(Intermediate) != 2 || cfg.RequiredSessions(Experienced) != 2 {
		t.Error("default session counts are not 3 for beginners and 2 otherwise")
	}
}

func TestDecide_BeginnerHeldAfterTwoAndRaisedAfterThree(t *testing.T) {
	p := bench()
	required := DefaultConfig().RequiredSessions(Beginner)
	two := Decide(p, []Observation{obs(p, 4), obs(p, 5)}, required)
	if two.Direction != Hold || two.Streak != 2 || !two.High {
		t.Errorf("two high sessions = %+v, want hold with streak 2", two)
	}
	three := Decide(p, []Observation{obs(p, 4), obs(p, 5), obs(p, 4)}, required)
	if three.Direction != Raise {
		t.Errorf("three high sessions = %+v, want raise", three)
	}
}

func TestDecide_ExperiencedRaisedAfterTwo(t *testing.T) {
	p := bench()
	d := Decide(p, []Observation{obs(p, 4), obs(p, 4)}, DefaultConfig().RequiredSessions(Experienced))
	if d.Direction != Raise {
		t.Errorf("experienced with two high sessions = %+v, want raise", d)
	}
}

func TestDecide_LowHoldsThenReduces(t *testing.T) {
	p := bench()
	required := DefaultConfig().RequiredSessions(Experienced)
	first := Decide(p, []Observation{obs(p, 0)}, required)
	if first.Direction != Hold || first.Streak != 1 || first.High {
		t.Errorf("first low session = %+v, want hold", first)
	}
	second := Decide(p, []Observation{obs(p, 0), obs(p, 0)}, required)
	if second.Direction != Reduce {
		t.Errorf("two low sessions = %+v, want reduce", second)
	}
	load, ok := DefaultConfig().StepLoad(p.Load, p.Unit, p.Equipment, false)
	if !ok || load != 130 {
		t.Errorf("reduced load = %v %v, want exactly one 5 lb increment to 130", load, ok)
	}
}

func TestDecide_InRangeOrPrescriptionChangeResets(t *testing.T) {
	p := bench()
	required := DefaultConfig().RequiredSessions(Experienced)

	if d := Decide(p, []Observation{obs(p, 2), obs(p, 4), obs(p, 4)}, required); d.Direction != Hold || d.Streak != 0 {
		t.Errorf("newest in range = %+v, want reset", d)
	}
	if d := Decide(p, []Observation{obs(p, 4), obs(p, 2), obs(p, 4)}, required); d.Direction != Hold || d.Streak != 1 {
		t.Errorf("in-range session between highs = %+v, want streak 1 hold", d)
	}
	if d := Decide(p, []Observation{obs(p, 0), obs(p, 2), obs(p, 0)}, required); d.Direction != Hold || d.Streak != 1 {
		t.Errorf("in-range session between lows = %+v, want streak 1 hold", d)
	}

	changes := map[string]func(*Prescription){
		"rep range":  func(q *Prescription) { q.RepsHi = 10 },
		"RIR range":  func(q *Prescription) { q.RirHi = 2 },
		"equipment":  func(q *Prescription) { q.Equipment = "dumbbell" },
		"movement":   func(q *Prescription) { q.MovementKey = "movement:incline" },
		"prior load": func(q *Prescription) { q.Load = 130 },
	}
	for name, change := range changes {
		old := p
		change(&old)
		d := Decide(p, []Observation{obs(p, 4), obs(old, 4)}, 3)
		if d.Streak != 1 || d.Direction != Hold {
			t.Errorf("%s change: %+v, want the older session not to count", name, d)
		}
		if d := Decide(p, []Observation{obs(old, 4), obs(old, 4)}, 2); d.Direction != Hold || d.Streak != 0 {
			t.Errorf("%s change: newest session on the old prescription = %+v, want no decision", name, d)
		}
	}
	if d := Decide(p, nil, 2); d.Direction != Hold || d.Streak != 0 {
		t.Errorf("no observations = %+v, want hold", d)
	}
}

func TestStepLoad_RespectsEquipmentGranularity(t *testing.T) {
	cfg := DefaultConfig()
	cases := []struct {
		name, unit, equipment string
		load                  float64
		up                    bool
		want                  float64
	}{
		{"barbell plates up", "lb", "barbell", 135, true, 140},
		{"barbell kg plates up", "kg", "barbell", 60, true, 62.5},
		{"dumbbell rack up", "lb", "dumbbell", 25, true, 30},
		{"off-grid dumbbell snaps to the next real one", "lb", "dumbbell", 22, true, 25},
		{"off-grid dumbbell snaps down", "lb", "dumbbell", 22, false, 20},
		{"kettlebell kg", "kg", "kettlebell", 16, true, 20},
		{"machine stack lb", "lb", "machine", 100, true, 110},
		{"machine stack kg down", "kg", "machine", 45, false, 40},
		{"cable stack", "lb", "cable_pulley", 50, false, 45},
	}
	for _, tc := range cases {
		got, ok := cfg.StepLoad(tc.load, tc.unit, tc.equipment, tc.up)
		if !ok || got != tc.want {
			t.Errorf("%s: %v %v, want %v", tc.name, got, ok, tc.want)
		}
	}
	if _, ok := cfg.StepLoad(5, "lb", "dumbbell", false); ok {
		t.Error("reducing to zero should not be possible")
	}
	if _, ok := cfg.StepLoad(10, "lb", "band", true); ok {
		t.Error("bands have no load step")
	}
	if _, ok := cfg.StepLoad(10, "stone", "barbell", true); ok {
		t.Error("unknown unit should not step")
	}
}

func TestEquipmentType(t *testing.T) {
	s := func(v string) *string { return &v }
	cases := []struct {
		rt, wt *string
		want   string
	}{
		{s("weight"), s("barbell"), "barbell"},
		{s("weight"), s("dumbbell"), "dumbbell"},
		{s("machine"), nil, "machine"},
		{s("dumbbell"), nil, "dumbbell"},
		{s("cable"), nil, "cable_pulley"},
		{s("bodyweight"), nil, ""},
		{s("band"), nil, ""},
		{s("weight"), nil, ""},
		{nil, nil, ""},
	}
	for _, tc := range cases {
		if got := EquipmentType(tc.rt, tc.wt); got != tc.want {
			t.Errorf("EquipmentType(%v, %v) = %q, want %q", tc.rt, tc.wt, got, tc.want)
		}
	}
}

func TestReasonIsOneSentence(t *testing.T) {
	got := Reason("Bench Press", 135, 140, "lb", Decision{Direction: Raise, Streak: 3, Required: 3, High: true}, 1, 3)
	want := "Raised Bench Press from 135 to 140 lb because your last 3 sessions ended with more reps in reserve than the 1–3 target."
	if got != want {
		t.Errorf("raise reason = %q", got)
	}
	got = Reason("Goblet Squat", 22.5, 20, "kg", Decision{Direction: Reduce, Streak: 2, Required: 2}, 2, 2)
	want = "Lowered Goblet Squat from 22.5 to 20 kg because your last 2 sessions ended with fewer reps in reserve than the 2 target."
	if got != want {
		t.Errorf("reduce reason = %q", got)
	}
}

func TestConfigFromEnv(t *testing.T) {
	env := map[string]string{
		"ADAPTIVE_BEGINNER_SESSIONS": "4",
		"ADAPTIVE_INCREMENTS":        "dumbbell:2.5:1, machine:15:7.5",
	}
	cfg, err := ConfigFromEnv(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BeginnerSessions != 4 || cfg.TrainedSessions != 2 {
		t.Errorf("sessions = %d/%d, want 4/2", cfg.BeginnerSessions, cfg.TrainedSessions)
	}
	if cfg.Increments["dumbbell"] != (Increment{LB: 2.5, KG: 1}) || cfg.Increments["machine"] != (Increment{LB: 15, KG: 7.5}) {
		t.Errorf("increments not overridden: %+v", cfg.Increments)
	}
	if cfg.Increments["barbell"] != (Increment{LB: 5, KG: 2.5}) {
		t.Error("unlisted increments lost their defaults")
	}

	for name, bad := range map[string]map[string]string{
		"non-numeric":       {"ADAPTIVE_TRAINED_SESSIONS": "two"},
		"zero sessions":     {"ADAPTIVE_TRAINED_SESSIONS": "0"},
		"inverted bands":    {"ADAPTIVE_EXPERIENCED_MONTHS": "6"},
		"malformed step":    {"ADAPTIVE_INCREMENTS": "dumbbell:5"},
		"non-positive step": {"ADAPTIVE_INCREMENTS": "dumbbell:0:2"},
	} {
		if _, err := ConfigFromEnv(func(k string) string { return bad[k] }); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
