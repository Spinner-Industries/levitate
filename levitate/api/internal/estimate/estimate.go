// Package estimate works out how long a workout takes, in seconds, from its
// prescription alone. It reads nothing and has no state; the week planner and
// coaches quote its numbers, so the rules below are its contract.
//
// Set exercise. Each set is work then rest. Work is the set's duration_sec
// when set; otherwise its reps times the seconds per rep. Reps are the
// midpoint of reps_lo and reps_hi (either alone when only one is set), else
// the exercise's suggested_reps. Seconds per rep is the sum of the set's
// tempo when it parses ("3-1-2-0", "3120", "31X0"; X, explosive, counts as 1;
// three or four parts), else SecondsPerRep. A set with neither duration nor
// reps falls back to the exercise's suggested_duration. Rest is the set's
// rest_after_sec, else the exercise's rest_duration, else the workout's
// default_rest_duration. An exercise with no set rows does suggested_sets
// sets (one when only suggested_reps is given) of that shape.
//
// Unilateral. An exercise whose laterality is "unilateral" does every set on
// both sides: work doubles and inter_side_rest_sec is added per set. A
// one-sided exercise ("left", "right") is done once.
//
// Timer, cardio, distance and interval. With no set rows these take
// suggested_duration once (doubled for unilateral, with no rest after it).
// An interval exercise takes (work + rest) x rounds from its interval
// prescription. An exercise that comes to 0 s, such as a distance with no
// duration, contributes nothing and is listed in Unestimated.
//
// Superset. rounds x (one set of each member + rest_between_exercises x
// (members - 1)) + rest_after_round x (rounds - 1) + setup_sec. A member's set
// for a round is its set row of that index, the last row repeating; set
// rests do not apply inside a group. Choice group: the longest single
// member, timed as a standalone exercise.
//
// Workout. The sum of its exercises and groups in order, plus
// setup_duration, with no rest after the last set of the workout.
//
// Optional. Optional exercises, groups and sections are left out of
// RequiredSec and counted in WithOptionalSec.
package estimate

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// SecondsPerRep is a rep's length when its set has no tempo that parses.
const SecondsPerRep = 3

// Estimate is a workout's length in seconds.
type Estimate struct {
	RequiredSec     int `json:"required_sec"`
	WithOptionalSec int `json:"with_optional_sec"`
	// Unestimated are the IDs of exercises with nothing to time, such as a
	// distance with no duration.
	Unestimated []string `json:"unestimated"`
}

// item is one standalone exercise or group, in workout order.
type item struct {
	section, sortOrder int
	optional           bool
	exercise           *db.WorkoutExercise
	group              *db.Superset
	members            []db.WorkoutExercise
}

// Workout estimates d.
func Workout(d db.WorkoutDetail) Estimate {
	items := order(d)
	est := Estimate{Unestimated: []string{}}
	for _, e := range d.Exercises {
		if work, _ := exerciseTime(d, e); work == 0 {
			est.Unestimated = append(est.Unestimated, e.ID)
		}
	}
	est.RequiredSec = total(d, items, false)
	est.WithOptionalSec = total(d, items, true)
	return est
}

// order lists d's standalone exercises and groups by section, then position.
func order(d db.WorkoutDetail) []item {
	sections := map[string]db.WorkoutSection{}
	for _, s := range d.Sections {
		sections[s.ID] = s
		sections["name:"+strings.ToLower(s.Name)] = s
	}
	section := func(id *string, name string) (int, bool) {
		s, ok := db.WorkoutSection{}, false
		if id != nil {
			s, ok = sections[*id]
		}
		if !ok {
			s, ok = sections["name:"+strings.ToLower(name)]
		}
		if !ok {
			return len(d.Sections), false
		}
		return s.SortOrder, s.IsOptional
	}

	var items []item
	for i := range d.Exercises {
		e := &d.Exercises[i]
		if e.SupersetID != nil && slices.ContainsFunc(d.Supersets, func(g db.Superset) bool { return g.ID == *e.SupersetID }) {
			continue
		}
		sec, opt := section(e.SectionID, e.Section)
		items = append(items, item{section: sec, sortOrder: e.SortOrder, optional: opt || e.IsOptional, exercise: e})
	}
	for i := range d.Supersets {
		g := &d.Supersets[i]
		sec, opt := section(g.SectionID, g.Section)
		it := item{section: sec, sortOrder: g.SortOrder, optional: opt || g.IsOptional, group: g}
		for _, e := range d.Exercises {
			if e.SupersetID != nil && *e.SupersetID == g.ID {
				it.members = append(it.members, e)
			}
		}
		slices.SortStableFunc(it.members, func(a, b db.WorkoutExercise) int { return cmp.Compare(a.SortOrder, b.SortOrder) })
		items = append(items, it)
	}
	slices.SortStableFunc(items, func(a, b item) int {
		return cmp.Or(cmp.Compare(a.section, b.section), cmp.Compare(a.sortOrder, b.sortOrder))
	})
	return items
}

// total sums items, with or without the optional ones, dropping the rest
// after the last set.
func total(d db.WorkoutDetail, items []item, withOptional bool) int {
	sum, lastRest := d.SetupDuration, 0
	for _, it := range items {
		if it.optional && !withOptional {
			continue
		}
		var sec, rest int
		switch {
		case it.exercise != nil:
			sec, rest = exerciseTime(d, *it.exercise)
		case it.group.GroupKind == "choice":
			for _, m := range it.members {
				if s, r := exerciseTime(d, m); s > sec {
					sec, rest = s, r
				}
			}
		default:
			sec = supersetTime(*it.group, it.members, withOptional)
		}
		if sec == 0 {
			continue
		}
		sum += sec
		lastRest = rest
	}
	return sum - lastRest
}

// exerciseTime is e done on its own, including the rest after its last set,
// which it also returns.
func exerciseTime(d db.WorkoutDetail, e db.WorkoutExercise) (sec, lastRest int) {
	if e.ExerciseType == "interval" && e.Interval != nil {
		return (e.Interval.WorkDurationSec + e.Interval.RestDurationSec) * e.Interval.Rounds, 0
	}
	sets := setsOf(e)
	if len(sets) == 0 {
		if e.SuggestedDuration == nil {
			return 0, 0
		}
		return sides(e, *e.SuggestedDuration), 0
	}
	work := 0
	for _, s := range sets {
		w := setWork(e, s)
		work += w
		lastRest = d.DefaultRestDuration
		if s.RestAfterSec != nil {
			lastRest = *s.RestAfterSec
		} else if e.RestDuration != nil {
			lastRest = *e.RestDuration
		}
		sec += w + lastRest
	}
	if work == 0 {
		return 0, 0
	}
	return sec, lastRest
}

// supersetTime is one superset group's rounds.
func supersetTime(g db.Superset, members []db.WorkoutExercise, withOptional bool) int {
	var done []db.WorkoutExercise
	for _, m := range members {
		if withOptional || !m.IsOptional {
			done = append(done, m)
		}
	}
	if len(done) == 0 {
		return 0
	}
	rounds := max(g.Rounds, 1)
	sec := 0
	for r := 0; r < rounds; r++ {
		for _, m := range done {
			sec += memberRound(m, r)
		}
		sec += g.RestBetweenExercisesSec * (len(done) - 1)
	}
	return sec + g.RestAfterRoundSec*(rounds-1) + g.SetupSec
}

// memberRound is one round of a group member: its set row for round r.
func memberRound(e db.WorkoutExercise, r int) int {
	if e.ExerciseType == "interval" && e.Interval != nil {
		return (e.Interval.WorkDurationSec + e.Interval.RestDurationSec) * e.Interval.Rounds
	}
	if len(e.Sets) > 0 {
		return setWork(e, e.Sets[min(r, len(e.Sets)-1)])
	}
	if sets := setsOf(e); len(sets) > 0 {
		return setWork(e, sets[0])
	}
	if e.SuggestedDuration != nil {
		return sides(e, *e.SuggestedDuration)
	}
	return 0
}

// setsOf is e's set rows, or the sets its suggested_sets and suggested_reps
// describe when it has none.
func setsOf(e db.WorkoutExercise) []db.WorkoutExerciseSet {
	if len(e.Sets) > 0 {
		return e.Sets
	}
	n := 0
	if e.SuggestedSets != nil {
		n = *e.SuggestedSets
	} else if e.SuggestedReps != nil {
		n = 1
	}
	return make([]db.WorkoutExerciseSet, max(n, 0))
}

// setWork is one set's work, both sides for a unilateral exercise.
func setWork(e db.WorkoutExercise, s db.WorkoutExerciseSet) int {
	if s.DurationSec != nil {
		return sides(e, *s.DurationSec)
	}
	var reps float64
	switch {
	case s.RepsLo != nil && s.RepsHi != nil:
		reps = float64(*s.RepsLo+*s.RepsHi) / 2
	case s.RepsLo != nil:
		reps = float64(*s.RepsLo)
	case s.RepsHi != nil:
		reps = float64(*s.RepsHi)
	case e.SuggestedReps != nil:
		reps = float64(*e.SuggestedReps)
	case e.SuggestedDuration != nil:
		return sides(e, *e.SuggestedDuration)
	}
	perRep := SecondsPerRep
	if s.Tempo != nil {
		if t, ok := tempoSeconds(*s.Tempo); ok {
			perRep = t
		}
	}
	return sides(e, int(reps*float64(perRep)+0.5))
}

// sides doubles a unilateral exercise's work and adds the switch between
// sides.
func sides(e db.WorkoutExercise, work int) int {
	if e.Laterality != "unilateral" || work == 0 {
		return work
	}
	sec := work * 2
	if e.InterSideRestSec != nil {
		sec += *e.InterSideRestSec
	}
	return sec
}

// tempoSeconds is one rep's length from a tempo of three or four parts,
// separated ("3-1-2-0", "2/0/2") or single digits ("3120"); X counts as 1.
// ok is false for anything else, or a tempo that sums to 0.
func tempoSeconds(tempo string) (int, bool) {
	tempo = strings.ToUpper(strings.TrimSpace(tempo))
	var parts []string
	if strings.ContainsAny(tempo, "-/:. ") {
		parts = strings.FieldsFunc(tempo, func(r rune) bool { return strings.ContainsRune("-/:. ", r) })
	} else {
		parts = strings.Split(tempo, "")
	}
	if len(parts) < 3 || len(parts) > 4 {
		return 0, false
	}
	sum := 0
	for _, p := range parts {
		if p == "X" {
			sum++
			continue
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return 0, false
		}
		sum += n
	}
	return sum, sum > 0
}
