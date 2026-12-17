// Package weekstats counts a week plan the way people plan a week: how many
// times, and how many sets, each exercise, movement, muscle group and body
// area gets, and what looks wrong with the week. It reads only the plan the
// endpoint loaded (db.WeekPlan and its Catalog), so the web page and the
// coach read the same table.
//
// Counting. A workout counts once per day it is scheduled plus once per
// unscheduled session. Sessions are the distinct days a row is trained on,
// plus its unscheduled sessions; Days are those dates. Sets are the weekly
// prescribed sets: an exercise's set rows, else its suggested_sets, else 1. A
// superset member with at most one set row does one set per round, so its
// sets are the group's rounds; with more rows, each row is a round's set.
// Optional exercises, groups and sections count only in
// SessionsWithOptional and SetsWithOptional.
//
// Rows. by_exercise is keyed by the catalog exercise ("exercise:<id>"), or
// the name ("name:<lower name>") when there is none. by_movement is keyed by
// family ("family:<id>") when the exercise or family slot has one, else by
// movement ("movement:<id>"), else by name, so variants of one family add
// up. by_muscle_group counts the movement's primary muscles' groups, or a
// body-area slot's muscle groups; secondary muscles are not counted.
// by_body_area sums its movement rows; a body-area slot has no movement and
// counts only under its muscle groups.
//
// Choice groups. Each member is listed in by_exercise and by_movement with
// Choice set (a separate row from the same exercise done outside a choice
// group). by_muscle_group and by_body_area count the group once, through its
// first member, so an area's sets are the sum of its non-choice movement rows
// plus one member of each choice group.
//
// Areas. cardio for cardio, distance and interval exercises; stretching for
// a movement whose category, or a section whose name, says stretch,
// mobility, flexibility or cool-down; otherwise the area most of the primary
// muscles' body regions fall in (see regionArea); other when none does.
//
// Done outside. Activities (a ride, a day of climbing) are not planned, so
// they are counted apart, in done_outside: each is one session, adding its
// duration when it has one, under its sport and under the area SportArea
// gives it.
package weekstats

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// BodyAreas are the areas the totals bucket by, in the order by_body_area
// lists them, and the ones a body-area target may name. "other", for work
// that fits none, comes last in the totals but is no target.
var BodyAreas = []string{"legs", "ankle", "pull", "push_shoulder", "core_back", "cardio", "stretching"}

var areaOrder = append(slices.Clone(BodyAreas), "other")

// IsBodyArea is whether a names one of BodyAreas.
func IsBodyArea(a string) bool { return slices.Contains(BodyAreas, a) }

// regionArea maps a muscle's body region to its area.
var regionArea = map[string]string{
	"quadriceps": "legs", "innerQuad": "legs", "outerQuad": "legs", "hamstring": "legs",
	"gluteal": "legs", "adductors": "legs", "hipFlexors": "legs", "knees": "legs",
	"calves": "ankle", "tibialis": "ankle", "ankles": "ankle", "feet": "ankle",
	"upperBack": "pull", "rhomboids": "pull", "trapezius": "pull", "upperTrapezius": "pull",
	"lowerTrapezius": "pull", "rearDeltoid": "pull", "biceps": "pull", "forearm": "pull", "hands": "pull",
	"chest": "push_shoulder", "upperChest": "push_shoulder", "lowerChest": "push_shoulder",
	"deltoids": "push_shoulder", "frontDeltoid": "push_shoulder", "triceps": "push_shoulder",
	"rotatorCuff": "push_shoulder", "serratus": "push_shoulder",
	"abs": "core_back", "upperAbs": "core_back", "lowerAbs": "core_back", "obliques": "core_back",
	"lowerBack": "core_back", "neck": "core_back", "head": "core_back",
}

// Count is how often a row is trained in the week.
type Count struct {
	Sessions             int      `json:"sessions"`
	Days                 []string `json:"days"`
	Sets                 int      `json:"sets"`
	SessionsWithOptional int      `json:"sessions_with_optional"`
	SetsWithOptional     int      `json:"sets_with_optional"`
	// ExerciseIDs are the workout exercises counted in the row, optional
	// ones included, so a client can point at them in the workouts.
	ExerciseIDs []string `json:"exercise_ids"`
}

type ExerciseRow struct {
	Key               string  `json:"key"`
	Name              string  `json:"name"`
	CatalogExerciseID *string `json:"catalog_exercise_id"`
	MovementID        *string `json:"movement_id"`
	Area              string  `json:"area"`
	Choice            bool    `json:"choice"`
	Count
}

type MovementRow struct {
	Key        string  `json:"key"`
	Kind       string  `json:"kind"` // family, movement or exercise
	Name       string  `json:"name"`
	FamilyID   *string `json:"family_id"`
	MovementID *string `json:"movement_id"`
	Area       string  `json:"area"`
	Choice     bool    `json:"choice"`
	Count
}

type MuscleGroupRow struct {
	MuscleGroup string `json:"muscle_group"`
	Count
}

type BodyAreaRow struct {
	Area string `json:"area"`
	// Movements are the by_movement keys counted in the area.
	Movements []string `json:"movements"`
	Count
}

type Totals struct {
	ByExercise    []ExerciseRow    `json:"by_exercise"`
	ByMovement    []MovementRow    `json:"by_movement"`
	ByMuscleGroup []MuscleGroupRow `json:"by_muscle_group"`
	ByBodyArea    []BodyAreaRow    `json:"by_body_area"`
	// DoneOutside counts the week's activities, kept apart so the rows above
	// stay what is planned.
	DoneOutside DoneOutside `json:"done_outside"`
}

// DoneOutside is the week's activities: sessions and time, by sport and by
// body area.
type DoneOutside struct {
	Sessions    int              `json:"sessions"`
	DurationSec int              `json:"duration_sec"`
	BySport     []SportRow       `json:"by_sport"`
	ByBodyArea  []OutsideAreaRow `json:"by_body_area"`
}

type SportRow struct {
	Sport          string  `json:"sport"`
	Sessions       int     `json:"sessions"`
	DurationSec    int     `json:"duration_sec"`
	DistanceMeters float64 `json:"distance_meters"`
}

type OutsideAreaRow struct {
	Area        string `json:"area"`
	Sessions    int    `json:"sessions"`
	DurationSec int    `json:"duration_sec"`
}

// sportArea is the body area a sport's activities count under.
var sportArea = map[string]string{
	"cycling": "cardio", "running": "cardio", "swimming": "cardio", "rowing": "cardio", "triathlon": "cardio",
	"climbing": "pull",
	"yoga":     "stretching", "pilates": "stretching",
}

// SportArea is the body area an activity of sport counts under; other for a
// sport the map does not name.
func SportArea(sport string) string {
	if a, ok := sportArea[sport]; ok {
		return a
	}
	return "other"
}

// doneOutside counts activities by sport (by name) and by area (in
// by_body_area's order).
func doneOutside(activities []db.WeekPlanActivity) DoneOutside {
	d := DoneOutside{BySport: []SportRow{}, ByBodyArea: []OutsideAreaRow{}}
	sports, areas := map[string]*SportRow{}, map[string]*OutsideAreaRow{}
	for _, a := range activities {
		sec := 0
		if a.DurationSeconds != nil {
			sec = *a.DurationSeconds
		}
		d.Sessions++
		d.DurationSec += sec
		sr := sports[a.Sport]
		if sr == nil {
			sr = &SportRow{Sport: a.Sport}
			sports[a.Sport] = sr
		}
		sr.Sessions++
		sr.DurationSec += sec
		if a.DistanceMeters != nil {
			sr.DistanceMeters += *a.DistanceMeters
		}
		area := SportArea(a.Sport)
		ar := areas[area]
		if ar == nil {
			ar = &OutsideAreaRow{Area: area}
			areas[area] = ar
		}
		ar.Sessions++
		ar.DurationSec += sec
	}
	for _, r := range sports {
		d.BySport = append(d.BySport, *r)
	}
	slices.SortFunc(d.BySport, func(a, b SportRow) int { return strings.Compare(a.Sport, b.Sport) })
	for _, area := range areaOrder {
		if r := areas[area]; r != nil {
			d.ByBodyArea = append(d.ByBodyArea, *r)
		}
	}
	return d
}

type Warning struct {
	Kind        string   `json:"kind"`
	Message     string   `json:"message"`
	WorkoutIDs  []string `json:"workout_ids"`
	ExerciseIDs []string `json:"exercise_ids"`
	Days        []string `json:"days"`
}

// occurrence is one exercise of one workout in the week.
type occurrence struct {
	entry       *db.WeekPlanEntry
	exercise    db.WorkoutExercise
	sets        int
	optional    bool
	choice      bool
	choiceFirst bool
	section     string
	// Resolved from the catalog.
	catalogID, familyID, movementID *string
	familyName, movementName        string
	groups                          []string
	area                            string
}

// counts is a row's count while it is being added up.
type counts struct {
	days, daysWithOptional map[string]bool
	// An entry's unscheduled sessions, counted once however many of its
	// exercises fall in the row.
	unscheduled, unscheduledWithOptional map[*db.WeekPlanEntry]int
	sets, setsWithOptional               int
	exerciseIDs                          []string
}

func (c *counts) add(o occurrence) {
	if c.days == nil {
		c.days, c.daysWithOptional = map[string]bool{}, map[string]bool{}
		c.unscheduled, c.unscheduledWithOptional = map[*db.WeekPlanEntry]int{}, map[*db.WeekPlanEntry]int{}
	}
	if !slices.Contains(c.exerciseIDs, o.exercise.ID) {
		c.exerciseIDs = append(c.exerciseIDs, o.exercise.ID)
	}
	for _, d := range o.entry.Days {
		c.daysWithOptional[d.Date] = true
		c.setsWithOptional += o.sets
		if !o.optional {
			c.days[d.Date] = true
			c.sets += o.sets
		}
	}
	n := o.entry.UnscheduledCount
	c.unscheduledWithOptional[o.entry] = n
	c.setsWithOptional += o.sets * n
	if !o.optional {
		c.unscheduled[o.entry] = n
		c.sets += o.sets * n
	}
}

func (c *counts) count() Count {
	days := []string{}
	for d := range c.days {
		days = append(days, d)
	}
	slices.Sort(days)
	unscheduled, unscheduledWithOptional := 0, 0
	for _, n := range c.unscheduled {
		unscheduled += n
	}
	for _, n := range c.unscheduledWithOptional {
		unscheduledWithOptional += n
	}
	return Count{
		Sessions:             len(c.days) + unscheduled,
		Days:                 days,
		Sets:                 c.sets,
		SessionsWithOptional: len(c.daysWithOptional) + unscheduledWithOptional,
		SetsWithOptional:     c.setsWithOptional,
		ExerciseIDs:          append([]string{}, c.exerciseIDs...),
	}
}

// Compute counts plan and lists its warnings.
func Compute(plan db.WeekPlan) (Totals, []Warning) {
	occs := occurrences(plan)
	t := totals(occs)
	t.DoneOutside = doneOutside(plan.Activities)
	return t, warnings(plan, occs)
}

func occurrences(plan db.WeekPlan) []occurrence {
	var occs []occurrence
	for i := range plan.Entries {
		e := &plan.Entries[i]
		d := e.Workout
		sections := map[string]db.WorkoutSection{}
		for _, s := range d.Sections {
			sections[s.ID] = s
		}
		groups := map[string]db.Superset{}
		for _, g := range d.Supersets {
			groups[g.ID] = g
		}
		firstMember := map[string]string{}
		members := slices.Clone(d.Exercises)
		slices.SortStableFunc(members, func(a, b db.WorkoutExercise) int { return cmp.Compare(a.SortOrder, b.SortOrder) })
		for _, x := range members {
			if x.SupersetID != nil {
				if _, ok := firstMember[*x.SupersetID]; !ok {
					firstMember[*x.SupersetID] = x.ID
				}
			}
		}
		for _, x := range d.Exercises {
			o := occurrence{entry: e, exercise: x, optional: x.IsOptional, section: x.Section}
			if s, ok := sections[ptr(x.SectionID)]; ok {
				o.section = s.Name
				o.optional = o.optional || s.IsOptional
			}
			o.sets = setCount(x)
			if g, ok := groups[ptr(x.SupersetID)]; ok {
				o.optional = o.optional || g.IsOptional
				if g.GroupKind == "choice" {
					o.choice = true
					o.choiceFirst = firstMember[g.ID] == x.ID
				} else if len(x.Sets) <= 1 {
					o.sets = max(g.Rounds, 1)
				}
			}
			resolve(&o, plan.Catalog)
			occs = append(occs, o)
		}
	}
	return occs
}

func ptr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func setCount(x db.WorkoutExercise) int {
	switch {
	case len(x.Sets) > 0:
		return len(x.Sets)
	case x.SuggestedSets != nil && *x.SuggestedSets > 0:
		return *x.SuggestedSets
	}
	return 1
}

// resolve fills o's catalog exercise, family, movement, muscle groups and
// area.
func resolve(o *occurrence, c db.WeekPlanCatalog) {
	x := o.exercise
	o.catalogID = x.CatalogExerciseID
	cat := c.Exercises[ptr(x.CatalogExerciseID)]
	o.familyID = x.FamilyID
	if o.familyID == nil {
		o.familyID = cat.FamilyID
	}
	family, hasFamily := c.Families[ptr(o.familyID)]
	if !hasFamily {
		o.familyID = nil
	}
	o.familyName = family.Name
	o.movementID = x.MovementID
	if o.movementID == nil && hasFamily {
		o.movementID = family.MovementID
	}
	if o.movementID == nil {
		o.movementID = cat.MovementID
	}
	movement, hasMovement := c.Movements[ptr(o.movementID)]
	o.movementName = x.MovementName
	if hasMovement {
		o.movementName = movement.Name
	}

	var regions []string
	if x.SlotKind == "body_area" {
		o.groups = slices.Clone(x.MuscleGroups)
		for _, g := range x.MuscleGroups {
			regions = append(regions, c.MuscleGroupRegions[g]...)
		}
	} else {
		for _, m := range movement.Primary {
			if m.Group != "" && !slices.Contains(o.groups, m.Group) {
				o.groups = append(o.groups, m.Group)
			}
			regions = append(regions, m.BodyRegion)
		}
	}

	switch {
	case x.ExerciseType == "cardio" || x.ExerciseType == "distance" || x.ExerciseType == "interval":
		o.area = "cardio"
	case isStretching(movement.Category) || isStretching(o.section):
		o.area = "stretching"
	default:
		o.area = mostCommonArea(regions)
	}
}

func isStretching(s string) bool {
	s = strings.ToLower(s)
	for _, w := range []string{"stretch", "mobility", "flexib", "cooldown", "cool-down", "cool down"} {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

func isWarmup(section string) bool {
	s := strings.ToLower(section)
	return strings.Contains(s, "warmup") || strings.Contains(s, "warm-up") || strings.Contains(s, "warm up")
}

// mostCommonArea is the area most regions fall in, the first seen on a tie.
func mostCommonArea(regions []string) string {
	n := map[string]int{}
	best := "other"
	for _, r := range regions {
		a, ok := regionArea[r]
		if !ok {
			continue
		}
		n[a]++
		if best == "other" || n[a] > n[best] {
			best = a
		}
	}
	return best
}

func (o occurrence) exerciseKey() string {
	if o.catalogID != nil {
		return "exercise:" + *o.catalogID
	}
	return "name:" + strings.ToLower(strings.TrimSpace(o.name()))
}

func (o occurrence) name() string {
	if o.exercise.ExerciseName != "" {
		return o.exercise.ExerciseName
	}
	return o.exercise.MovementName
}

func (o occurrence) movementKey() (key, kind, name string) {
	switch {
	case o.familyID != nil:
		return "family:" + *o.familyID, "family", o.familyName
	case o.movementID != nil:
		return "movement:" + *o.movementID, "movement", o.movementName
	}
	return o.exerciseKey(), "exercise", o.name()
}

// countsForChoiceOnce is true for an occurrence counted in muscle groups and
// body areas: anything outside a choice group, and a group's first member.
func (o occurrence) countsForChoiceOnce() bool { return !o.choice || o.choiceFirst }

func totals(occs []occurrence) Totals {
	type exAcc struct {
		row ExerciseRow
		c   counts
	}
	type mvAcc struct {
		row MovementRow
		c   counts
	}
	type areaAcc struct {
		movements []string
		c         counts
	}
	exercises, movements := map[string]*exAcc{}, map[string]*mvAcc{}
	groups, areas := map[string]*counts{}, map[string]*areaAcc{}
	var exOrder, mvOrder []string

	for _, o := range occs {
		bodyAreaSlot := o.exercise.SlotKind == "body_area"
		if !bodyAreaSlot {
			key := o.exerciseKey()
			id := fmt.Sprintf("%s|%v", key, o.choice)
			a, ok := exercises[id]
			if !ok {
				a = &exAcc{row: ExerciseRow{Key: key, Name: o.name(), CatalogExerciseID: o.catalogID, MovementID: o.movementID, Area: o.area, Choice: o.choice}}
				exercises[id] = a
				exOrder = append(exOrder, id)
			}
			a.c.add(o)

			mkey, kind, name := o.movementKey()
			mid := fmt.Sprintf("%s|%v", mkey, o.choice)
			m, ok := movements[mid]
			if !ok {
				m = &mvAcc{row: MovementRow{Key: mkey, Kind: kind, Name: name, FamilyID: o.familyID, MovementID: o.movementID, Area: o.area, Choice: o.choice}}
				movements[mid] = m
				mvOrder = append(mvOrder, mid)
			}
			m.c.add(o)
		}
		if !o.countsForChoiceOnce() {
			continue
		}
		for _, g := range o.groups {
			if groups[g] == nil {
				groups[g] = &counts{}
			}
			groups[g].add(o)
		}
		if !bodyAreaSlot {
			a := areas[o.area]
			if a == nil {
				a = &areaAcc{}
				areas[o.area] = a
			}
			if mkey, _, _ := o.movementKey(); !slices.Contains(a.movements, mkey) {
				a.movements = append(a.movements, mkey)
			}
			a.c.add(o)
		}
	}

	t := Totals{ByExercise: []ExerciseRow{}, ByMovement: []MovementRow{}, ByMuscleGroup: []MuscleGroupRow{}, ByBodyArea: []BodyAreaRow{}}
	for _, id := range exOrder {
		a := exercises[id]
		a.row.Count = a.c.count()
		t.ByExercise = append(t.ByExercise, a.row)
	}
	slices.SortStableFunc(t.ByExercise, func(a, b ExerciseRow) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), boolCompare(a.Choice, b.Choice))
	})
	for _, id := range mvOrder {
		m := movements[id]
		m.row.Count = m.c.count()
		t.ByMovement = append(t.ByMovement, m.row)
	}
	slices.SortStableFunc(t.ByMovement, func(a, b MovementRow) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), boolCompare(a.Choice, b.Choice))
	})
	for g, c := range groups {
		t.ByMuscleGroup = append(t.ByMuscleGroup, MuscleGroupRow{MuscleGroup: g, Count: c.count()})
	}
	slices.SortFunc(t.ByMuscleGroup, func(a, b MuscleGroupRow) int { return strings.Compare(a.MuscleGroup, b.MuscleGroup) })
	for _, area := range areaOrder {
		if a := areas[area]; a != nil {
			t.ByBodyArea = append(t.ByBodyArea, BodyAreaRow{Area: area, Movements: a.movements, Count: a.c.count()})
		}
	}
	return t
}

func boolCompare(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// consecutive is true when b is the day after a ("YYYY-MM-DD").
func consecutive(a, b string) bool {
	ta, err1 := time.Parse("2006-01-02", a)
	tb, err2 := time.Parse("2006-01-02", b)
	return err1 == nil && err2 == nil && tb.Sub(ta) == 24*time.Hour
}

func warnings(plan db.WeekPlan, occs []occurrence) []Warning {
	out := []Warning{}

	// same_workout_consecutive_days
	for _, e := range plan.Entries {
		days := []string{}
		for _, d := range e.Days {
			if !slices.Contains(days, d.Date) {
				days = append(days, d.Date)
			}
		}
		slices.Sort(days)
		for i := 0; i+1 < len(days); i++ {
			if consecutive(days[i], days[i+1]) {
				out = append(out, Warning{
					Kind:        "same_workout_consecutive_days",
					Message:     fmt.Sprintf("%s is on %s and %s", e.Workout.Name, days[i], days[i+1]),
					WorkoutIDs:  []string{e.WorkoutID},
					ExerciseIDs: []string{},
					Days:        []string{days[i], days[i+1]},
				})
			}
		}
	}

	// muscle_group_consecutive_days: required strength work only.
	type trained struct{ workouts, exercises []string }
	byDay := map[string]map[string]*trained{}
	for _, o := range occs {
		if o.optional || o.area == "cardio" || o.area == "stretching" || isWarmup(o.section) || !o.countsForChoiceOnce() {
			continue
		}
		for _, d := range o.entry.Days {
			for _, g := range o.groups {
				if byDay[d.Date] == nil {
					byDay[d.Date] = map[string]*trained{}
				}
				tr := byDay[d.Date][g]
				if tr == nil {
					tr = &trained{}
					byDay[d.Date][g] = tr
				}
				if !slices.Contains(tr.workouts, o.entry.WorkoutID) {
					tr.workouts = append(tr.workouts, o.entry.WorkoutID)
				}
				if !slices.Contains(tr.exercises, o.exercise.ID) {
					tr.exercises = append(tr.exercises, o.exercise.ID)
				}
			}
		}
	}
	var days []string
	for d := range byDay {
		days = append(days, d)
	}
	slices.Sort(days)
	for i := 0; i+1 < len(days); i++ {
		a, b := days[i], days[i+1]
		if !consecutive(a, b) {
			continue
		}
		var shared []string
		for g := range byDay[a] {
			if byDay[b][g] != nil {
				shared = append(shared, g)
			}
		}
		slices.Sort(shared)
		for _, g := range shared {
			first, second := byDay[a][g], byDay[b][g]
			w := Warning{
				Kind:        "muscle_group_consecutive_days",
				Message:     fmt.Sprintf("%s trained on %s and %s", g, a, b),
				WorkoutIDs:  slices.Clone(first.workouts),
				ExerciseIDs: slices.Clone(first.exercises),
				Days:        []string{a, b},
			}
			for _, id := range second.workouts {
				if !slices.Contains(w.WorkoutIDs, id) {
					w.WorkoutIDs = append(w.WorkoutIDs, id)
				}
			}
			for _, id := range second.exercises {
				if !slices.Contains(w.ExerciseIDs, id) {
					w.ExerciseIDs = append(w.ExerciseIDs, id)
				}
			}
			out = append(out, w)
		}
	}

	// duplicate_exercise_in_workout: outside choice groups.
	for i := range plan.Entries {
		e := &plan.Entries[i]
		byKey := map[string][]string{}
		var keys []string
		for _, o := range occs {
			if o.entry != e || o.choice || o.exercise.SlotKind == "body_area" {
				continue
			}
			k := o.exerciseKey()
			if byKey[k] == nil {
				keys = append(keys, k)
			}
			byKey[k] = append(byKey[k], o.exercise.ID)
		}
		for _, k := range keys {
			if len(byKey[k]) < 2 {
				continue
			}
			days := []string{}
			for _, d := range e.Days {
				days = append(days, d.Date)
			}
			name := ""
			for _, o := range occs {
				if o.entry == e && o.exercise.ID == byKey[k][0] {
					name = o.name()
				}
			}
			out = append(out, Warning{
				Kind:        "duplicate_exercise_in_workout",
				Message:     fmt.Sprintf("%s is in %s %d times", name, e.Workout.Name, len(byKey[k])),
				WorkoutIDs:  []string{e.WorkoutID},
				ExerciseIDs: byKey[k],
				Days:        days,
			})
		}
	}

	// orphan_schedule
	for _, o := range plan.Orphans {
		if o.Date == nil {
			continue
		}
		name := o.WorkoutName
		if name == "" {
			name = "A workout"
		}
		out = append(out, Warning{
			Kind:        "orphan_schedule",
			Message:     fmt.Sprintf("%s scheduled on %s no longer exists", name, *o.Date),
			WorkoutIDs:  []string{},
			ExerciseIDs: []string{},
			Days:        []string{*o.Date},
		})
	}
	return out
}

// TargetResult is a weekly training target with the week's value: Actual
// from required work, which alone decides Status (under, met or over), and
// ActualWithOptional counting optional work too. A body-area target also
// reports DoneOutside, the week's activities in its area, which neither
// changes Actual nor decides Status; it is null for other targets.
type TargetResult struct {
	db.WeeklyTrainingTarget
	Actual             int    `json:"actual"`
	ActualWithOptional int    `json:"actual_with_optional"`
	Status             string `json:"status"`
	DoneOutside        *int   `json:"done_outside"`
}

// EvaluateTargets measures each target against plan, counted as the totals
// are: a movement or family target over every exercise of it (so a
// family's variants add up), a muscle-group target as its by_muscle_group
// row, a body-area target as its by_body_area row (sessions are the distinct
// days the area is trained on). A choice group counts once.
func EvaluateTargets(plan db.WeekPlan, targets []db.WeeklyTrainingTarget) []TargetResult {
	occs := occurrences(plan)
	out := []TargetResult{}
	for _, t := range targets {
		var c counts
		for _, o := range occs {
			if o.countsForChoiceOnce() && targetMatches(t, o) {
				c.add(o)
			}
		}
		count := c.count()
		r := TargetResult{WeeklyTrainingTarget: t, Actual: count.Sessions, ActualWithOptional: count.SessionsWithOptional}
		if t.Unit == "sets" {
			r.Actual, r.ActualWithOptional = count.Sets, count.SetsWithOptional
		}
		r.Status = targetStatus(r.Actual, t.MinPerWeek, t.MaxPerWeek)
		if t.Kind == "body_area" && t.BodyArea != nil {
			n := 0
			for _, a := range plan.Activities {
				if SportArea(a.Sport) == *t.BodyArea {
					n++
				}
			}
			r.DoneOutside = &n
		}
		out = append(out, r)
	}
	return out
}

func targetMatches(t db.WeeklyTrainingTarget, o occurrence) bool {
	same := func(a, b *string) bool { return a != nil && b != nil && *a == *b }
	switch t.Kind {
	case "movement":
		return same(o.movementID, t.MovementID)
	case "family":
		return same(o.familyID, t.FamilyID)
	case "body_area":
		return o.exercise.SlotKind != "body_area" && same(&o.area, t.BodyArea)
	case "muscle_group":
		return t.MuscleGroup != nil && slices.Contains(o.groups, *t.MuscleGroup)
	}
	return false
}

// targetStatus is under below min, over above max, met otherwise.
func targetStatus(actual int, min, max *int) string {
	switch {
	case min != nil && actual < *min:
		return "under"
	case max != nil && actual > *max:
		return "over"
	}
	return "met"
}
