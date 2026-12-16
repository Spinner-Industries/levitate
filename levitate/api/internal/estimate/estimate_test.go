package estimate

import (
	"slices"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

func ip(v int) *int         { return &v }
func sp(v string) *string   { return &v }
func fp(v float64) *float64 { return &v }

// reps returns n working sets of lo–hi reps with rest after each.
func reps(n, lo, hi int, rest *int) []db.WorkoutExerciseSet {
	var sets []db.WorkoutExerciseSet
	for i := 0; i < n; i++ {
		sets = append(sets, db.WorkoutExerciseSet{SetIndex: i, RepsLo: ip(lo), RepsHi: ip(hi), RestAfterSec: rest})
	}
	return sets
}

func workout(rest int, exercises []db.WorkoutExercise, supersets ...db.Superset) db.WorkoutDetail {
	d := db.WorkoutDetail{Exercises: exercises, Supersets: supersets}
	d.DefaultRestDuration = rest
	d.Sections = []db.WorkoutSection{{ID: "main", Name: "Main", SortOrder: 0}, {ID: "extra", Name: "Extra", SortOrder: 1, IsOptional: true}}
	for i := range d.Exercises {
		if d.Exercises[i].SectionID == nil {
			d.Exercises[i].SectionID = sp("main")
		}
		if d.Exercises[i].ExerciseType == "" {
			d.Exercises[i].ExerciseType = "set"
		}
		if d.Exercises[i].Laterality == "" {
			d.Exercises[i].Laterality = "bilateral"
		}
	}
	for i := range d.Supersets {
		if d.Supersets[i].SectionID == nil {
			d.Supersets[i].SectionID = sp("main")
		}
	}
	return d
}

func TestWorkout(t *testing.T) {
	tests := []struct {
		name         string
		detail       db.WorkoutDetail
		required     int
		withOptional int
		unestimated  []string
	}{
		{
			name:   "empty workout is its setup",
			detail: func() db.WorkoutDetail { d := workout(60, nil); d.SetupDuration = 120; return d }(),
			// No exercises: only the setup.
			required: 120, withOptional: 120,
		},
		{
			name: "reps midpoint at 3 s a rep, rest from the workout default, none after the last set",
			detail: workout(60, []db.WorkoutExercise{
				{ID: "a", Sets: reps(3, 8, 12, nil)},
			}),
			// 3 sets × 10 reps × 3 s = 90, rest 60 × 2.
			required: 210, withOptional: 210,
		},
		{
			name: "set rest wins over the exercise's, which wins over the workout's",
			detail: workout(60, []db.WorkoutExercise{
				{ID: "a", RestDuration: ip(90), Sets: []db.WorkoutExerciseSet{
					{RepsLo: ip(10), RepsHi: ip(10), RestAfterSec: ip(30)},
					{RepsLo: ip(10), RepsHi: ip(10)},
				}},
				{ID: "b", SortOrder: 1, Sets: []db.WorkoutExerciseSet{{RepsLo: ip(5), RepsHi: ip(5)}}},
			}),
			// a: 30 + 30 rest, 30 + 90 rest; b: 15, no rest after.
			required: 195, withOptional: 195,
		},
		{
			name: "duration_sec and a parsed tempo replace the per-rep constant",
			detail: workout(0, []db.WorkoutExercise{
				{ID: "a", Sets: []db.WorkoutExerciseSet{
					{DurationSec: ip(45), RepsLo: ip(10), RepsHi: ip(10)},
					{RepsLo: ip(6), RepsHi: ip(6), Tempo: sp("3-1-X-0")},
					{RepsLo: ip(6), RepsHi: ip(6), Tempo: sp("slow")},
				}},
			}),
			// 45 + 6 × (3+1+1+0) + 6 × 3.
			required: 93, withOptional: 93,
		},
		{
			name: "suggested sets and reps when the exercise has no set rows",
			detail: workout(30, []db.WorkoutExercise{
				{ID: "a", SuggestedSets: ip(2), SuggestedReps: ip(10)},
			}),
			required: 90, withOptional: 90,
		},
		{
			name: "unilateral timed hold doubles work and adds the side switch",
			detail: workout(60, []db.WorkoutExercise{
				{ID: "a", Laterality: "unilateral", InterSideRestSec: ip(10), Sets: []db.WorkoutExerciseSet{
					{DurationSec: ip(30)}, {DurationSec: ip(30)},
				}},
			}),
			// Each set 30 × 2 + 10; one rest between.
			required: 200, withOptional: 200,
		},
		{
			name: "one-sided exercise is not doubled",
			detail: workout(0, []db.WorkoutExercise{
				{ID: "a", Laterality: "left", Sets: []db.WorkoutExerciseSet{{DurationSec: ip(30)}}},
			}),
			required: 30, withOptional: 30,
		},
		{
			name: "timer and cardio use suggested_duration",
			detail: workout(60, []db.WorkoutExercise{
				{ID: "a", ExerciseType: "timer", SuggestedDuration: ip(300)},
				{ID: "b", ExerciseType: "cardio", SortOrder: 1, SuggestedDuration: ip(1200)},
			}),
			required: 1500, withOptional: 1500,
		},
		{
			name: "interval is work plus rest times rounds",
			detail: workout(60, []db.WorkoutExercise{
				{ID: "a", ExerciseType: "interval", Interval: &db.WorkoutExerciseInterval{WorkDurationSec: 20, RestDurationSec: 10, Rounds: 8}},
			}),
			required: 240, withOptional: 240,
		},
		{
			name: "distance with no duration is unestimated",
			detail: workout(60, []db.WorkoutExercise{
				{ID: "run", ExerciseType: "distance", SuggestedDistance: fp(5)},
				{ID: "row", ExerciseType: "distance", SortOrder: 1, SuggestedDistance: fp(2), SuggestedDuration: ip(600)},
			}),
			required: 600, withOptional: 600, unestimated: []string{"run"},
		},
		{
			name: "superset with rounds",
			detail: workout(60, []db.WorkoutExercise{
				{ID: "a", SupersetID: sp("g"), Sets: []db.WorkoutExerciseSet{{RepsLo: ip(10), RepsHi: ip(10), RestAfterSec: ip(999)}}},
				{ID: "b", SupersetID: sp("g"), SortOrder: 1, Sets: []db.WorkoutExerciseSet{{DurationSec: ip(40)}}},
			}, db.Superset{ID: "g", GroupKind: "superset", Rounds: 3, RestBetweenExercisesSec: 15, RestAfterRoundSec: 90, SetupSec: 20}),
			// 3 × (30 + 40 + 15) + 90 × 2 + 20; set rests do not apply inside a group.
			required: 455, withOptional: 455,
		},
		{
			name: "superset round uses that round's set row, the last row repeating",
			detail: workout(0, []db.WorkoutExercise{
				{ID: "a", SupersetID: sp("g"), Sets: []db.WorkoutExerciseSet{{DurationSec: ip(10)}, {DurationSec: ip(20)}}},
			}, db.Superset{ID: "g", GroupKind: "superset", Rounds: 3}),
			required: 50, withOptional: 50,
		},
		{
			name: "choice group is its longest member",
			detail: workout(60, []db.WorkoutExercise{
				{ID: "a", SupersetID: sp("c"), Sets: reps(3, 10, 10, nil)},
				{ID: "b", SupersetID: sp("c"), SortOrder: 1, Sets: reps(2, 10, 10, nil)},
			}, db.Superset{ID: "c", GroupKind: "choice", Rounds: 1}),
			// a: 3 × 30 + 2 × 60.
			required: 210, withOptional: 210,
		},
		{
			name: "optional exercise, group and section only count with optional",
			detail: workout(60, []db.WorkoutExercise{
				{ID: "a", Sets: reps(1, 10, 10, nil)},
				{ID: "opt", SortOrder: 1, IsOptional: true, Sets: reps(1, 10, 10, nil)},
				{ID: "g1", SortOrder: 2, SupersetID: sp("g"), Sets: []db.WorkoutExerciseSet{{DurationSec: ip(20)}}},
				{ID: "x", SectionID: sp("extra"), Sets: reps(1, 10, 10, nil)},
			}, db.Superset{ID: "g", GroupKind: "superset", Rounds: 1, SortOrder: 2, IsOptional: true}),
			// Required: a alone, no rest after it. With optional: a 30 + 60,
			// opt 30 + 60, group 20, x 30 (last, no rest).
			required: 30, withOptional: 230,
		},
		{
			name: "optional member of a superset is left out of its rounds",
			detail: workout(0, []db.WorkoutExercise{
				{ID: "a", SupersetID: sp("g"), Sets: []db.WorkoutExerciseSet{{DurationSec: ip(30)}}},
				{ID: "b", SupersetID: sp("g"), SortOrder: 1, IsOptional: true, Sets: []db.WorkoutExerciseSet{{DurationSec: ip(30)}}},
			}, db.Superset{ID: "g", GroupKind: "superset", Rounds: 2, RestBetweenExercisesSec: 10}),
			// Required: 2 × 30. With optional: 2 × (30 + 30 + 10).
			required: 60, withOptional: 140,
		},
		{
			name: "workout setup is added",
			detail: func() db.WorkoutDetail {
				d := workout(0, []db.WorkoutExercise{{ID: "a", Sets: []db.WorkoutExerciseSet{{DurationSec: ip(60)}}}})
				d.SetupDuration = 300
				return d
			}(),
			required: 360, withOptional: 360,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Workout(tt.detail)
			if got.RequiredSec != tt.required || got.WithOptionalSec != tt.withOptional {
				t.Errorf("required %d with optional %d, want %d and %d", got.RequiredSec, got.WithOptionalSec, tt.required, tt.withOptional)
			}
			want := tt.unestimated
			if want == nil {
				want = []string{}
			}
			if got.Unestimated == nil || !slices.Equal(got.Unestimated, want) {
				t.Errorf("unestimated %v, want %v", got.Unestimated, want)
			}
		})
	}
}

func TestTempoSeconds(t *testing.T) {
	tests := []struct {
		tempo string
		want  int
		ok    bool
	}{
		{"3-1-2-0", 6, true},
		{"3010", 4, true},
		{"31X1", 6, true},
		{"2/0/2", 4, true},
		{"10-0-10-0", 20, true},
		{"0000", 0, false},
		{"slow", 0, false},
		{"", 0, false},
	}
	for _, tt := range tests {
		got, ok := tempoSeconds(tt.tempo)
		if got != tt.want || ok != tt.ok {
			t.Errorf("tempoSeconds(%q) = %d, %v; want %d, %v", tt.tempo, got, ok, tt.want, tt.ok)
		}
	}
}
