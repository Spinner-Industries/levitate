package handlers

import (
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

func weekPlanTestEntry(id string, days, unscheduled, durationSec int, optionalSec int) db.WeekPlanEntry {
	d := db.WorkoutDetail{Exercises: []db.WorkoutExercise{
		{ID: id + "-a", ExerciseType: "timer", Laterality: "bilateral", SuggestedDuration: &durationSec},
		{ID: id + "-b", ExerciseType: "timer", Laterality: "bilateral", SortOrder: 1, IsOptional: true, SuggestedDuration: &optionalSec},
	}}
	d.ID = id
	e := db.WeekPlanEntry{WorkoutID: id, Workout: d, UnscheduledCount: unscheduled}
	for i := 0; i < days; i++ {
		e.Days = append(e.Days, db.WeekPlanDay{Date: "2026-12-1" + string(rune('4'+i))})
	}
	return e
}

func TestEstimateWeekPlan_TotalsCountEachDay(t *testing.T) {
	plan := db.WeekPlan{WeekStart: "2026-12-14", Orphans: []db.WeekPlanOrphan{}, Entries: []db.WeekPlanEntry{
		weekPlanTestEntry("twice", 2, 0, 600, 60),
		weekPlanTestEntry("queued", 0, 3, 100, 0),
		weekPlanTestEntry("once-and-queued", 1, 1, 50, 10),
	}}

	got := estimateWeekPlan(plan)

	if len(got.Entries) != 3 {
		t.Fatalf("entries = %d, want 3", len(got.Entries))
	}
	if e := got.Entries[0].Estimate; e.RequiredSec != 600 || e.WithOptionalSec != 660 {
		t.Errorf("first entry estimate = %+v, want 600 and 660", e)
	}
	// 600 × 2 + 100 × 3 + 50 × 2.
	if got.Totals.RequiredSec != 1600 {
		t.Errorf("required total = %d, want 1600", got.Totals.RequiredSec)
	}
	// 660 × 2 + 100 × 3 + 60 × 2.
	if got.Totals.WithOptionalSec != 1740 {
		t.Errorf("with optional total = %d, want 1740", got.Totals.WithOptionalSec)
	}
}

func TestEstimateWeekPlan_EmptyWeek(t *testing.T) {
	got := estimateWeekPlan(db.WeekPlan{WeekStart: "2026-12-14", Entries: []db.WeekPlanEntry{}, Orphans: []db.WeekPlanOrphan{}})
	if got.Entries == nil || len(got.Entries) != 0 || got.Totals.RequiredSec != 0 || got.Totals.WithOptionalSec != 0 {
		t.Errorf("empty week = %+v, want no entries and zero totals", got)
	}
	if got.Totals.ByExercise == nil || got.Totals.ByMovement == nil || got.Totals.ByMuscleGroup == nil || got.Totals.ByBodyArea == nil || got.Warnings == nil {
		t.Errorf("empty week totals %+v warnings %v, want empty lists, not null", got.Totals, got.Warnings)
	}
}

func TestEstimateWeekPlan_EmptyWeekHasNoActivities(t *testing.T) {
	got := estimateWeekPlan(db.WeekPlan{WeekStart: "2026-12-14", Entries: []db.WeekPlanEntry{}, Orphans: []db.WeekPlanOrphan{}})
	if got.Activities == nil || len(got.Activities) != 0 {
		t.Errorf("activities = %v, want an empty list, not null", got.Activities)
	}
	if d := got.Totals.DoneOutside; d.Sessions != 0 || d.BySport == nil || d.ByBodyArea == nil {
		t.Errorf("done_outside = %+v, want zero sessions and empty lists", d)
	}
}
