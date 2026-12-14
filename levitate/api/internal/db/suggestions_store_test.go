package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/jackc/pgx/v5"
)

// ADR 031 Task 21: engine suggestions and decision telemetry.

func TestSuggestionStore_SuggestKeepsOneOpenPerExercise(t *testing.T) {
	f := newEscalationFixture(t)
	ctx := context.Background()
	store := db.NewSuggestionStore(f.pool)
	w := f.workout(3)
	detail, err := db.NewWorkoutStore(f.pool).GetWithExercises(ctx, w, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	ex := detail.Exercises[0]
	lb := "lb"
	sg := db.EngineSuggestion{UserID: f.userID, Rule: db.RuleLoadProgression, WorkoutID: w, WorkoutExerciseID: ex.ID,
		ExerciseName: "Bench Press", Reason: "Raised Bench Press from 100 to 105 lb.", Field: db.FieldTargetWeight,
		CurrentValue: 100, SuggestedValue: 105, Unit: &lb,
		Sets: []db.WorkoutExerciseSetInput{{SetIndex: 0, SetType: "working", TargetWeight: f64(105)}}}

	first, err := store.Suggest(ctx, sg)
	if err != nil {
		t.Fatal(err)
	}
	sg.SuggestedValue, sg.Reason = 110, "Raised Bench Press from 100 to 110 lb."
	second, err := store.Suggest(ctx, sg)
	if err != nil || second.ID != first.ID || second.SuggestedValue != 110 || len(second.Sets) != 1 || *second.Sets[0].TargetWeight != 105 {
		t.Fatalf("refresh = %+v (%v), want the same open suggestion with the new values", second, err)
	}
	if open, err := store.OpenForWorkout(ctx, f.userID, w); err != nil || len(open) != 1 {
		t.Errorf("open = %+v (%v), want one", open, err)
	}

	sg.Reason = ""
	if _, err := store.Suggest(ctx, sg); !errors.Is(err, db.ErrSuggestionReasonless) {
		t.Errorf("reasonless suggestion: err = %v, want ErrSuggestionReasonless", err)
	}

	if _, err := store.Get(ctx, first.ID, "00000000-0000-0000-0000-000000000000"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("another user's Get: err = %v, want ErrNoRows", err)
	}
	decided, err := store.Decide(ctx, first.ID, f.userID, db.DecisionReject, nil, time.Now())
	if err != nil || decided.Decision == nil || *decided.Decision != "reject" || decided.DecidedAt == nil {
		t.Fatalf("decide: %+v (%v)", decided, err)
	}
	if _, err := store.Decide(ctx, first.ID, f.userID, db.DecisionAccept, nil, time.Now()); !errors.Is(err, db.ErrSuggestionDecided) {
		t.Errorf("deciding twice: err = %v, want ErrSuggestionDecided", err)
	}
	if open, _ := store.OpenForWorkout(ctx, f.userID, w); len(open) != 0 {
		t.Errorf("open after deciding = %+v, want none", open)
	}
}

func TestSuggestionStore_DecisionStats(t *testing.T) {
	f := newEscalationFixture(t)
	ctx := context.Background()
	store := db.NewSuggestionStore(f.pool)
	since := time.Now().Add(-time.Minute)
	before, err := store.DecisionStats(ctx, since)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"accept", "accept", "reject", "override"} {
		if err := store.RecordDecision(ctx, db.DecisionRecord{UserID: f.userID, Rule: db.RuleDeload, Decision: d, Reason: "r"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.RecordDecision(ctx, db.DecisionRecord{UserID: f.userID, Rule: db.RuleDeload, Decision: "maybe", Reason: "r"}); !errors.Is(err, db.ErrInvalidDecision) {
		t.Errorf("invalid decision: err = %v", err)
	}
	if err := store.RecordDecision(ctx, db.DecisionRecord{UserID: f.userID, Rule: db.RuleDeload, Decision: "accept"}); !errors.Is(err, db.ErrSuggestionReasonless) {
		t.Errorf("no reason: err = %v", err)
	}
	if err := store.RecordDecision(ctx, db.DecisionRecord{UserID: f.userID, Rule: "vibes", Decision: "accept", Reason: "r"}); err == nil {
		t.Error("unknown rule accepted")
	}

	after, err := store.DecisionStats(ctx, since)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(db.Rules) {
		t.Fatalf("stats for %d rules, want every rule", len(after))
	}
	for i, s := range after {
		if s.Rule != db.RuleDeload {
			continue
		}
		b := before[i]
		if s.Accepted-b.Accepted != 2 || s.Rejected-b.Rejected != 1 || s.Overridden-b.Overridden != 1 || s.AcceptRate == nil {
			t.Errorf("deload stats %+v (before %+v), want +2 accept, +1 reject, +1 override", s, b)
		}
	}
}

func TestPainSuggestionStore_AcceptDoesNotSuppress(t *testing.T) {
	pool, _, userID := deloadUser(t)
	ctx := context.Background()
	store := db.NewPainSuggestionStore(pool)
	s := db.PainSuggestion{UserID: userID, MovementKey: "name:row", ExerciseName: "Row", Message: "m"}
	created, err := store.Create(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := store.Accept(ctx, created.ID, userID, time.Now())
	if err != nil || accepted.AcceptedAt == nil {
		t.Fatalf("accept: %+v (%v)", accepted, err)
	}
	if _, err := store.Dismiss(ctx, created.ID, userID, time.Now()); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("dismissing an accepted suggestion: err = %v, want ErrNoRows", err)
	}
	if last, _ := store.LastDismissal(ctx, userID, s.MovementKey); last != nil {
		t.Errorf("an acceptance counted as a dismissal: %v", last)
	}
	if _, err := store.Create(ctx, s); err != nil {
		t.Errorf("a new suggestion after acceptance: %v", err)
	}
}

// openSuggestion opens a load suggestion on the first exercise of workoutID.
func openSuggestion(t *testing.T, f *escalationFixture, workoutID string) db.EngineSuggestion {
	t.Helper()
	detail, err := db.NewWorkoutStore(f.pool).GetWithExercises(f.ctx, workoutID, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	sg, err := db.NewSuggestionStore(f.pool).Suggest(f.ctx, db.EngineSuggestion{UserID: f.userID, Rule: db.RuleLoadProgression,
		WorkoutID: workoutID, WorkoutExerciseID: detail.Exercises[0].ID, ExerciseName: "Bench Press",
		Reason: "Raised Bench Press from 100 to 105 lb.", Field: db.FieldTargetWeight, CurrentValue: 100, SuggestedValue: 105,
		Sets: []db.WorkoutExerciseSetInput{{SetIndex: 0, SetType: "working", TargetWeight: f64(105)}}})
	if err != nil {
		t.Fatal(err)
	}
	return sg
}

// #1660: every write of a new version closes the open suggestions on the
// versions before it, and leaves answered ones as they were.
func TestSuggestionStore_NewVersionSupersedesOpenSuggestions(t *testing.T) {
	f := newEscalationFixture(t)
	store := db.NewSuggestionStore(f.pool)
	workouts := db.NewWorkoutStore(f.pool)

	newVersion := map[string]func(id string) (string, error){
		"user edit": func(id string) (string, error) {
			w, err := workouts.Update(f.ctx, id, f.userID, "Push "+id[:8], "youLead", "full", 90, 0, nil, nil)
			return w.ID, err
		},
		"engine adjustment": func(id string) (string, error) {
			detail, err := workouts.GetWithExercises(f.ctx, id, f.userID)
			if err != nil {
				return "", err
			}
			w, err := workouts.ApplyAdaptiveAdjustment(f.ctx, id, f.userID, db.AdaptiveAdjustment{Reason: "r",
				ExerciseSets: map[string][]db.WorkoutExerciseSetInput{detail.Exercises[0].ID: {{SetIndex: 0, SetType: "working", RepsLo: intPtr(8)}}}})
			return w.ID, err
		},
		"revert": func(id string) (string, error) {
			w, err := workouts.Revert(f.ctx, id, f.userID, 1)
			return w.ID, err
		},
	}
	for name, write := range newVersion {
		t.Run(name, func(t *testing.T) {
			w := f.workout(3)
			if name == "revert" {
				// Revert needs an earlier version to go back to.
				v2, err := workouts.Update(f.ctx, w, f.userID, "Push "+w[:8], "youLead", "full", 60, 0, nil, nil)
				if err != nil {
					t.Fatal(err)
				}
				w = v2.ID
			}
			answered := openSuggestion(t, f, w)
			if _, err := store.Decide(f.ctx, answered.ID, f.userID, db.DecisionReject, nil, time.Now()); err != nil {
				t.Fatal(err)
			}
			open := openSuggestion(t, f, w)

			latest, err := write(w)
			if err != nil {
				t.Fatal(err)
			}
			got, err := store.Get(f.ctx, open.ID, f.userID)
			if err != nil || got.Decision != nil || got.SupersededAt == nil {
				t.Errorf("open suggestion after a new version = %+v (%v), want superseded without a decision", got, err)
			}
			if got, _ := store.Get(f.ctx, answered.ID, f.userID); got.SupersededAt != nil || got.Decision == nil {
				t.Errorf("answered suggestion = %+v, want its answer kept and not superseded", got)
			}
			for _, id := range []string{w, latest} {
				if open, err := store.OpenForWorkout(f.ctx, f.userID, id); err != nil || len(open) != 0 {
					t.Errorf("open on %s = %+v (%v), want none", id, open, err)
				}
			}
			if _, err := store.Decide(f.ctx, open.ID, f.userID, db.DecisionAccept, nil, time.Now()); !errors.Is(err, db.ErrSuggestionDecided) {
				t.Errorf("deciding a superseded suggestion: err = %v, want ErrSuggestionDecided", err)
			}
		})
	}
}

// #1660: releasing a claim reopens the suggestion on the latest version, and
// closes it as superseded if a newer version was written while it was claimed.
func TestSuggestionStore_Reopen(t *testing.T) {
	f := newEscalationFixture(t)
	store := db.NewSuggestionStore(f.pool)
	w := f.workout(3)

	sg := openSuggestion(t, f, w)
	if _, err := store.Decide(f.ctx, sg.ID, f.userID, db.DecisionAccept, f64(105), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := store.Reopen(f.ctx, sg.ID, f.userID); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Get(f.ctx, sg.ID, f.userID); err != nil || got.Decision != nil || got.ChosenValue != nil || got.DecidedAt != nil || got.SupersededAt != nil {
		t.Errorf("reopened = %+v (%v), want open again", got, err)
	}
	if open, _ := store.OpenForWorkout(f.ctx, f.userID, w); len(open) != 1 {
		t.Errorf("open after reopening = %+v, want the suggestion", open)
	}

	if _, err := store.Decide(f.ctx, sg.ID, f.userID, db.DecisionAccept, f64(105), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.NewWorkoutStore(f.pool).Update(f.ctx, w, f.userID, "Push "+w[:8], "youLead", "full", 60, 0, nil, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Get(f.ctx, sg.ID, f.userID); got.Decision == nil || got.SupersededAt != nil {
		t.Fatalf("claimed suggestion after a new version = %+v, want still claimed", got)
	}
	if err := store.Reopen(f.ctx, sg.ID, f.userID); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Get(f.ctx, sg.ID, f.userID); err != nil || got.Decision != nil || got.SupersededAt == nil {
		t.Errorf("released after a new version = %+v (%v), want superseded without a decision", got, err)
	}
}
