package db_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// ADR 031 Task 13: fixed-load AMRAP checkpoints.

var cpNow = time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

func completedCheckpoint(slot string, performed time.Time, minute int) db.Checkpoint {
	reps := 10
	return db.Checkpoint{
		Slot: slot, Status: db.CheckpointStatusCompleted, PerformedAt: &performed,
		PerformedLocalMinute: &minute, Reps: &reps, Warnings: []string{},
	}
}

func TestBuildCheckpointSlots_EmptyOffersEverySlot(t *testing.T) {
	slots := db.BuildCheckpointSlots(nil, cpNow)
	if len(slots) != 3 {
		t.Fatalf("got %d slots, want 3", len(slots))
	}
	for i, want := range []string{"lower", "upper_push", "upper_pull"} {
		s := slots[i]
		if s.Slot != want || !s.Offered || s.Scheduled != nil || s.NextEligibleAt != nil || s.History == nil {
			t.Errorf("slot %d = %+v, want offered %s with empty history", i, s, want)
		}
	}
}

func TestBuildCheckpointSlots_NotOfferedWithinSixWeeks(t *testing.T) {
	for _, tc := range []struct {
		daysAgo int
		offered bool
	}{{41, false}, {42, true}, {60, true}} {
		last := completedCheckpoint("lower", cpNow.AddDate(0, 0, -tc.daysAgo), 600)
		s := db.BuildCheckpointSlots([]db.Checkpoint{last}, cpNow)[0]
		if s.Offered != tc.offered {
			t.Errorf("%d days after the last checkpoint: offered = %v, want %v", tc.daysAgo, s.Offered, tc.offered)
		}
		if want := last.PerformedAt.AddDate(0, 0, 42); !s.NextEligibleAt.Equal(want) {
			t.Errorf("next eligible = %v, want %v", s.NextEligibleAt, want)
		}
		if want := last.PerformedAt.AddDate(0, 0, 56); !s.DueAt.Equal(want) {
			t.Errorf("due = %v, want %v", s.DueAt, want)
		}
	}
}

func TestBuildCheckpointSlots_ScheduledIsNotOfferedAndHistoryIsNewestFirst(t *testing.T) {
	older := completedCheckpoint("upper_push", cpNow.AddDate(0, 0, -150), 600)
	newer := completedCheckpoint("upper_push", cpNow.AddDate(0, 0, -90), 600)
	scheduled := db.Checkpoint{ID: "s", Slot: "upper_push", Status: db.CheckpointStatusScheduled, ScheduledFor: cpNow.AddDate(0, 0, 3)}
	s := db.BuildCheckpointSlots([]db.Checkpoint{older, scheduled, newer}, cpNow)[1]
	if s.Offered || s.Scheduled == nil || s.Scheduled.ID != "s" {
		t.Errorf("slot = %+v, want the scheduled checkpoint and no offer", s)
	}
	if len(s.History) != 2 || !s.History[0].PerformedAt.Equal(*newer.PerformedAt) {
		t.Errorf("history = %+v, want newest first", s.History)
	}
}

func TestCheckpointWarnings(t *testing.T) {
	ok := db.CheckpointResult{LocalMinute: 600, FirstExercise: true, SameWarmup: true, SameEquipmentSetting: true, VolumeReduced: true}
	prev := completedCheckpoint("lower", cpNow.AddDate(0, 0, -50), 600)

	if got := db.CheckpointWarnings(ok, &prev, false); len(got) != 0 {
		t.Errorf("all conditions met: got %v, want none", got)
	}
	if got := db.CheckpointWarnings(db.CheckpointResult{LocalMinute: 600}, nil, true); !reflect.DeepEqual(got, []string{
		"not_first_exercise", "insufficient_rest", "different_warmup", "different_equipment_setting", "no_volume_reduction",
	}) {
		t.Errorf("nothing confirmed: got %v", got)
	}
	for _, tc := range []struct {
		minute int
		warn   bool
	}{{720, false}, {721, true}, {480, false}, {479, true}} {
		r := ok
		r.LocalMinute = tc.minute
		got := db.CheckpointWarnings(r, &prev, false)
		if (len(got) == 1 && got[0] == "different_time_of_day") != tc.warn {
			t.Errorf("minute %d vs 600: got %v, want warning %v", tc.minute, got, tc.warn)
		}
	}
	// Clock times wrap at midnight: 23:30 and 00:30 are an hour apart.
	late := completedCheckpoint("lower", cpNow.AddDate(0, 0, -50), 1410)
	r := ok
	r.LocalMinute = 30
	if got := db.CheckpointWarnings(r, &late, false); len(got) != 0 {
		t.Errorf("23:30 then 00:30: got %v, want none", got)
	}
	// No previous checkpoint: nothing to compare the time of day against.
	r.LocalMinute = 0
	if got := db.CheckpointWarnings(r, nil, false); len(got) != 0 {
		t.Errorf("first checkpoint: got %v, want none", got)
	}
}
