package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ADR 031 Task 19: pain reports, substitutes and suggestion state.

func painSet(movement, reason string) db.SetLogInput {
	s := db.SetLogInput{MovementName: movement, SetNumber: 1, Weight: f64(100), WeightUnit: "lb", Reps: intPtr(5), RIR: intPtr(2)}
	if reason != "" {
		s.TerminationReason = &reason
	}
	return s
}

func TestPainSuggestionStore_PainReports(t *testing.T) {
	pool, _, userID := deloadUser(t)
	ctx := context.Background()
	store := db.NewPainSuggestionStore(pool)
	now := time.Now()
	logSession(t, pool, userID, now.Add(-14*24*time.Hour), nil, 600, []db.SetLogInput{painSet("Back Squat", "pain"), painSet("Bench Press", "pain")})
	logSession(t, pool, userID, now.Add(-7*24*time.Hour), nil, 600, []db.SetLogInput{painSet("Back Squat", "")})
	current := logSession(t, pool, userID, now, nil, 600, []db.SetLogInput{
		painSet("Back Squat", "pain"),
		{MovementName: "Back Squat", SetNumber: 2, Weight: f64(100), WeightUnit: "lb", Reps: intPtr(3), RIR: intPtr(0), TerminationReason: sp("pain")},
		painSet("Row", ""),
	})

	reports, err := store.PainReports(ctx, userID, current)
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) != 1 || reports[0].MovementKey != "name:back squat" || reports[0].MovementName != "Back Squat" {
		t.Fatalf("reports = %+v, want Back Squat only (Bench Press has no pain today, Row none at all)", reports)
	}
	if got := reports[0].Dates; len(got) != 2 || !got[0].After(got[1]) {
		t.Errorf("dates = %v, want two sessions (two pain sets today count once), newest first", got)
	}
}

func TestPainSuggestionStore_CreateDismissAndLastDismissal(t *testing.T) {
	pool, _, userID := deloadUser(t)
	ctx := context.Background()
	store := db.NewPainSuggestionStore(pool)
	s := db.PainSuggestion{UserID: userID, MovementKey: "name:back squat", ExerciseName: "Back Squat", Message: "m"}

	if last, err := store.LastDismissal(ctx, userID, s.MovementKey); err != nil || last != nil {
		t.Fatalf("before any: %v, %v", last, err)
	}
	created, err := store.Create(ctx, s)
	if err != nil || created.ID == "" || created.DismissedAt != nil {
		t.Fatalf("create: %+v, %v", created, err)
	}
	if _, err := store.Create(ctx, s); !errors.Is(err, db.ErrPainSuggestionOpen) {
		t.Errorf("second open suggestion for the movement: err = %v, want ErrPainSuggestionOpen", err)
	}
	if open, err := store.Open(ctx, userID); err != nil || len(open) != 1 {
		t.Errorf("open = %+v, %v; want one", open, err)
	}

	other := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, other) })
	if _, err := store.Dismiss(ctx, created.ID, other, time.Now()); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("another user's dismissal: err = %v, want ErrNoRows", err)
	}
	at := time.Now().Truncate(time.Microsecond)
	dismissed, err := store.Dismiss(ctx, created.ID, userID, at)
	if err != nil || dismissed.DismissedAt == nil {
		t.Fatalf("dismiss: %+v, %v", dismissed, err)
	}
	if _, err := store.Dismiss(ctx, created.ID, userID, at); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("dismissing twice: err = %v, want ErrNoRows", err)
	}
	last, err := store.LastDismissal(ctx, userID, s.MovementKey)
	if err != nil || last == nil || !last.Equal(at) {
		t.Errorf("last dismissal = %v (%v), want %v", last, err, at)
	}
	if open, _ := store.Open(ctx, userID); len(open) != 0 {
		t.Errorf("open after dismissal = %+v, want none", open)
	}
	if _, err := store.Create(ctx, s); err != nil {
		t.Errorf("a new suggestion after the dismissal: %v", err)
	}
}

func TestPainSuggestionStore_Substitute(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	store := db.NewPainSuggestionStore(pool)
	suffix := uuid.NewString()[:8]
	category := "Pattern " + suffix
	insert := func(name, cat string) string {
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO movements (name, category) VALUES ($1, $2) RETURNING id`, name+" "+suffix, cat).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	squat := insert("Squat", category)
	insert("Alpha Squat", category)
	variation := insert("Zeta Squat", category)
	insert("Curl", "Other "+suffix)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM movements WHERE name LIKE '%' || $1`, suffix) })
	if _, err := pool.Exec(ctx, `INSERT INTO movement_relations (parent_movement_id, child_movement_id, type) VALUES ($1, $2, 'variation')`,
		squat, variation); err != nil {
		t.Fatal(err)
	}

	id, name, err := store.Substitute(ctx, &squat, "")
	if err != nil || id != variation {
		t.Errorf("substitute = %s %s (%v), want the recorded variation over the alphabetically first", name, id, err)
	}
	if id, _, err := store.Substitute(ctx, nil, "squat "+suffix); err != nil || id != variation {
		t.Errorf("by name: %s (%v), want the variation", id, err)
	}
	if _, _, err := store.Substitute(ctx, nil, "Unknown "+suffix); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("unknown movement: err = %v, want ErrNoRows", err)
	}
}
