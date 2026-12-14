package db

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestNewTogetherCode(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		code, err := newTogetherCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(code) != TogetherCodeLen {
			t.Fatalf("code %q: want %d characters", code, TogetherCodeLen)
		}
		for _, c := range code {
			if !strings.ContainsRune(togetherCodeAlphabet, c) {
				t.Fatalf("code %q has %q, outside the alphabet", code, c)
			}
		}
		seen[code] = true
	}
	if len(seen) < 190 {
		t.Errorf("%d distinct codes in 200, want nearly all", len(seen))
	}
}

func TestNormalizeTogetherCode(t *testing.T) {
	for in, want := range map[string]string{
		"abc234":    "ABC234",
		" ab-c2 34": "ABC234",
		"ABC234\n":  "ABC234",
		"":          "",
	} {
		if got := NormalizeTogetherCode(in); got != want {
			t.Errorf("NormalizeTogetherCode(%q) = %q, want %q", in, got, want)
		}
	}
}

// ── The clock, without a database ────────────────────────────────────────────

var clockT0 = time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)

func intp(n int) *int { return &n }

func newTestClock(steps ...TogetherStep) *togetherClock {
	return &togetherClock{Status: "lobby", Phase: "work", Steps: steps}
}

func never(int) (bool, error) { return false, nil }

func always(int) (bool, error) { return true, nil }

func endsAt(t *testing.T, c *togetherClock, want time.Time) {
	t.Helper()
	if c.PhaseEndsAt == nil || !c.PhaseEndsAt.Equal(want) {
		t.Fatalf("phase_ends_at %v, want %v", c.PhaseEndsAt, want)
	}
}

func TestTogetherClock_StartOpensStepZero(t *testing.T) {
	c := newTestClock(TogetherStep{Label: "Bench", RestSeconds: 90})
	if err := c.start(clockT0); err != nil {
		t.Fatal(err)
	}
	if c.Status != "active" || c.StepIndex != 0 || c.Phase != "work" || c.PhaseEndsAt != nil || !c.StartedAt.Equal(clockT0) {
		t.Errorf("after start: %+v, want step 0's open work phase", c)
	}
	if err := c.start(clockT0); !errors.Is(err, ErrTogetherState) {
		t.Errorf("starting twice: %v, want ErrTogetherState", err)
	}
	if err := newTestClock().start(clockT0); !errors.Is(err, ErrTogetherState) {
		t.Errorf("starting with no steps: %v, want ErrTogetherState", err)
	}
}

func TestTogetherClock_AllLoggedStartsRestAndRestEndMovesStep(t *testing.T) {
	c := newTestClock(TogetherStep{Label: "Bench", RestSeconds: 90}, TogetherStep{Label: "Row", RestSeconds: 60})
	c.start(clockT0)
	now := clockT0.Add(40 * time.Second)
	if err := c.settle(now, never); err != nil || c.Phase != "work" {
		t.Fatalf("not everyone logged: %s, %v; want work", c.Phase, err)
	}
	c.settle(now, always)
	if c.Phase != "rest" || *c.PhaseTotalSeconds != 90 {
		t.Fatalf("everyone logged: %s total %v, want a 90 s rest", c.Phase, c.PhaseTotalSeconds)
	}
	endsAt(t, c, now.Add(90*time.Second))

	// A read 10 s after the rest ended lands where a timer would have.
	c.settle(now.Add(100*time.Second), never)
	if c.StepIndex != 1 || c.Phase != "work" || c.PhaseEndsAt != nil {
		t.Errorf("after the rest: step %d %s, want step 1's work", c.StepIndex, c.Phase)
	}
}

func TestTogetherClock_TimedStepRunsOnItsOwn(t *testing.T) {
	c := newTestClock(TogetherStep{Label: "Plank", RestSeconds: 30, WorkSeconds: intp(45)}, TogetherStep{Label: "Row", RestSeconds: 60})
	c.start(clockT0)
	endsAt(t, c, clockT0.Add(45*time.Second))
	if *c.PhaseTotalSeconds != 45 {
		t.Errorf("work total %d, want 45", *c.PhaseTotalSeconds)
	}
	c.settle(clockT0.Add(50*time.Second), never)
	if c.Phase != "rest" {
		t.Fatalf("after the work: %s, want rest", c.Phase)
	}
	// The rest runs from the end of the work, not from the read.
	endsAt(t, c, clockT0.Add(75*time.Second))
	// One late read applies both transitions.
	c2 := newTestClock(c.Steps...)
	c2.start(clockT0)
	c2.settle(clockT0.Add(80*time.Second), never)
	if c2.StepIndex != 1 || c2.Phase != "work" {
		t.Errorf("late read: step %d %s, want step 1's work", c2.StepIndex, c2.Phase)
	}
}

func TestTogetherClock_LastStepFinishes(t *testing.T) {
	c := newTestClock(TogetherStep{Label: "Bench", RestSeconds: 0})
	c.start(clockT0)
	c.settle(clockT0.Add(time.Second), always)
	if c.Status != "finished" || c.EndedAt == nil || c.PhaseEndsAt != nil {
		t.Errorf("after the last step: %+v, want finished", c)
	}
	if err := c.advance(clockT0); !errors.Is(err, ErrTogetherState) {
		t.Errorf("advancing a finished session: %v, want ErrTogetherState", err)
	}
}

func TestTogetherClock_AdvanceAndSkip(t *testing.T) {
	c := newTestClock(TogetherStep{Label: "A", RestSeconds: 60}, TogetherStep{Label: "B", RestSeconds: 60}, TogetherStep{Label: "C", RestSeconds: 60})
	c.start(clockT0)
	c.advance(clockT0.Add(10 * time.Second))
	if c.Phase != "rest" {
		t.Fatalf("advance in work: %s, want rest", c.Phase)
	}
	endsAt(t, c, clockT0.Add(70*time.Second))
	c.advance(clockT0.Add(20 * time.Second))
	if c.StepIndex != 1 || c.Phase != "work" {
		t.Fatalf("advance in rest: step %d %s, want step 1's work", c.StepIndex, c.Phase)
	}
	c.skipStep(clockT0.Add(30 * time.Second))
	if c.StepIndex != 2 || c.Phase != "work" {
		t.Errorf("skip: step %d %s, want step 2's work", c.StepIndex, c.Phase)
	}
}

func TestTogetherClock_PauseAndResumeKeepTheRemainingTime(t *testing.T) {
	c := newTestClock(TogetherStep{Label: "A", RestSeconds: 60}, TogetherStep{Label: "B", RestSeconds: 60})
	c.start(clockT0)
	c.advance(clockT0)
	c.pause(clockT0.Add(20 * time.Second))
	if c.PausedAt == nil || c.PhaseEndsAt != nil || *c.PausedRemainingSeconds != 40 {
		t.Fatalf("paused: %+v, want 40 s left and no end", c)
	}
	// Time passing while paused changes nothing.
	c.settle(clockT0.Add(10*time.Minute), always)
	if c.Phase != "rest" || c.StepIndex != 0 {
		t.Fatalf("paused for ten minutes: step %d %s, want step 0's rest", c.StepIndex, c.Phase)
	}
	resumed := clockT0.Add(10 * time.Minute)
	c.resume(resumed)
	if c.PausedAt != nil || c.PausedRemainingSeconds != nil {
		t.Errorf("resumed: %+v, want no pause", c)
	}
	endsAt(t, c, resumed.Add(40*time.Second))
	// Pausing and resuming twice is harmless.
	c.resume(resumed)
	endsAt(t, c, resumed.Add(40*time.Second))
}

func TestTogetherClock_AdjustRest(t *testing.T) {
	c := newTestClock(TogetherStep{Label: "A", RestSeconds: 60}, TogetherStep{Label: "B", RestSeconds: 60})
	c.start(clockT0)
	if err := c.adjustRest(clockT0, 15); !errors.Is(err, ErrTogetherState) {
		t.Errorf("adjusting work: %v, want ErrTogetherState", err)
	}
	c.advance(clockT0)
	c.adjustRest(clockT0, 15)
	endsAt(t, c, clockT0.Add(75*time.Second))
	if *c.PhaseTotalSeconds != 75 {
		t.Errorf("total %d, want 75", *c.PhaseTotalSeconds)
	}
	c.adjustRest(clockT0, -15)
	c.adjustRest(clockT0, -15)
	endsAt(t, c, clockT0.Add(45*time.Second))
	// Never before now: a rest moved past its end ends now.
	at := clockT0.Add(40 * time.Second)
	c.adjustRest(at, -15)
	endsAt(t, c, at)
	c.settle(at, never)
	if c.StepIndex != 1 {
		t.Errorf("rest moved to now: step %d, want 1", c.StepIndex)
	}
	// While paused, the time left moves.
	c.advance(at)
	c.pause(at)
	c.adjustRest(at, 15)
	if *c.PausedRemainingSeconds != 75 {
		t.Errorf("paused adjust: %d left, want 75", *c.PausedRemainingSeconds)
	}
}

func TestTogetherClock_SnapshotSeesChanges(t *testing.T) {
	c := newTestClock(TogetherStep{Label: "A", RestSeconds: 60})
	before := c.snapshot()
	if c.snapshot() != before {
		t.Fatal("snapshot is not stable")
	}
	c.start(clockT0)
	if c.snapshot() == before {
		t.Error("snapshot missed a start")
	}
}
