package db_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// ADR 041 Task 5: random, stable suggestions for movement slots, read through
// the workout and through Shuffle.

func (f familySlotFixture) movementSlot(t *testing.T, workoutID, movementID string) string {
	t.Helper()
	slot, err := f.store.AddExerciseWithSection(f.ctx, workoutID, f.userID, &movementID, "x", "x", "set", "main", nil,
		nil, nil, nil, nil, "bilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE workout_exercises SET slot_kind = 'movement' WHERE id = $1`, slot.ID); err != nil {
		t.Fatal(err)
	}
	return slot.ID
}

// selectedOn reads the slot's suggestion on each of days consecutive dates.
func (f familySlotFixture) selectedOn(t *testing.T, workoutID string, days int) []string {
	t.Helper()
	var picks []string
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	for day := range days {
		ctx := db.WithLocalDate(context.Background(), start.AddDate(0, 0, day))
		d, err := f.store.GetWithExercises(ctx, workoutID, f.userID)
		if err != nil {
			t.Fatal(err)
		}
		if len(d.Exercises) != 1 || d.Exercises[0].SelectedExerciseID == nil {
			t.Fatalf("day %d: exercises = %+v, want one slot with a suggestion", day, d.Exercises)
		}
		picks = append(picks, *d.Exercises[0].SelectedExerciseID)
	}
	return picks
}

func TestSlotSuggestion_StableDailyAvoidsLastFamilyAndYieldsToDefault(t *testing.T) {
	ff := newFamilyFixture(t)
	f := familySlotFixture{familyFixture: ff, store: db.NewWorkoutStore(ff.pool)}
	t.Cleanup(func() { f.pool.Exec(f.ctx, `DELETE FROM workout_logs WHERE created_by = $1`, f.userID) })
	rdl := []string{
		f.catalog(t, "Sugg RDL "+f.suffix, &f.movementID, "barbell").ID,
		f.catalog(t, "Sugg RDL "+f.suffix, &f.movementID, "dumbbell").ID,
	}
	f.catalog(t, "Sugg Good Morning "+f.suffix, &f.movementID, "barbell")
	f.catalog(t, "Sugg Thrust "+f.suffix, &f.movementID, "barbell")

	w, err := f.store.CreateWithOrigin(f.ctx, f.userID, "Suggest workout "+f.suffix, "personalized", "youLead", "full", "ai", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	slotID := f.movementSlot(t, w.ID, f.movementID)

	picks := f.selectedOn(t, w.ID, 30)
	if again := f.selectedOn(t, w.ID, 30); !slices.Equal(picks, again) {
		t.Errorf("the same dates suggested %v, then %v", picks, again)
	}
	distinct := map[string]bool{}
	for _, p := range picks {
		distinct[p] = true
	}
	if len(distinct) < 2 {
		t.Errorf("30 days all suggested %v", distinct)
	}
	if !slices.ContainsFunc(picks, func(p string) bool { return slices.Contains(rdl, p) }) {
		t.Fatalf("the RDL was never suggested in 30 days: %v", picks)
	}

	// Doing the RDL in this slot keeps it out of the next suggestions, even
	// after the workout is edited into a new version.
	var logID string
	if err := f.pool.QueryRow(f.ctx, `INSERT INTO workout_logs (workout_id, created_by) VALUES ($1, $2) RETURNING id`, w.ID, f.userID).Scan(&logID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx,
		`INSERT INTO set_logs (workout_log_id, exercise_id, movement_name, set_number, chosen_exercise_id) VALUES ($1, $2, 'RDL', 1, $3)`,
		logID, slotID, rdl[1]); err != nil {
		t.Fatal(err)
	}
	v2, err := f.store.Update(f.ctx, w.ID, f.userID, w.Name, "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for day, p := range f.selectedOn(t, v2.ID, 30) {
		if slices.Contains(rdl, p) {
			t.Fatalf("day %d after doing the RDL: suggested %s from its family", day, p)
		}
	}

	// The author's default wins, even over last time's family.
	d, err := f.store.GetWithExercises(f.ctx, v2.ID, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	v2Slot := d.Exercises[0].ID
	if _, err := f.pool.Exec(f.ctx, `UPDATE workout_exercises SET default_exercise_id = $2 WHERE id = $1`, v2Slot, rdl[0]); err != nil {
		t.Fatal(err)
	}
	for day, p := range f.selectedOn(t, v2.ID, 5) {
		if p != rdl[0] {
			t.Errorf("day %d with a default: suggested %s, want %s", day, p, rdl[0])
		}
	}

	// Shuffle skips the ids it is sent, and is not a slot it can't suggest for.
	next, err := f.store.SuggestSlotExercise(f.ctx, v2Slot, f.userID, []string{rdl[0]})
	if err != nil {
		t.Fatal(err)
	}
	if next == nil || slices.Contains(rdl, *next) {
		t.Errorf("shuffle past the default suggested %v, want another family", next)
	}
	again, err := f.store.SuggestSlotExercise(f.ctx, v2Slot, f.userID, []string{rdl[0]})
	if err != nil || again == nil || *again != *next {
		t.Errorf("same exclude list: %v then %v (%v)", next, again, err)
	}
}

func TestSlotSuggestion_RespectsGymInventory(t *testing.T) {
	ff := newFamilyFixture(t)
	f := familySlotFixture{familyFixture: ff, store: db.NewWorkoutStore(ff.pool)}
	machines := make([]string, 2)
	for i := range machines {
		if err := f.pool.QueryRow(f.ctx, `INSERT INTO machine_types (name) VALUES ($1) RETURNING id`, "Sugg Machine "+f.suffix).Scan(&machines[i]); err != nil {
			t.Fatal(err)
		}
	}
	var gymID, otherGymID string
	for _, id := range []*string{&gymID, &otherGymID} {
		if err := f.pool.QueryRow(f.ctx, `INSERT INTO gyms (name, catalog_status) VALUES ($1, 'approved') RETURNING id`, "Sugg Gym "+f.suffix).Scan(id); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		f.pool.Exec(f.ctx, `DELETE FROM gyms WHERE id = ANY($1::uuid[])`, []string{gymID, otherGymID})
		f.pool.Exec(f.ctx, `DELETE FROM exercises WHERE machine_type_id = ANY($1::uuid[])`, machines)
		f.pool.Exec(f.ctx, `DELETE FROM machine_types WHERE id = ANY($1::uuid[])`, machines)
	})
	var exerciseIDs [2]string
	for i, machine := range machines {
		if err := f.pool.QueryRow(f.ctx, `
			INSERT INTO exercises (name, movement_id, movement_name, exercise_type, resistance_type, machine_type_id, catalog_status)
			VALUES ($1, $2, 'x', 'set', 'machine', $3, 'approved') RETURNING id`,
			"Sugg Leg Curl "+machine[:8], f.movementID, machine).Scan(&exerciseIDs[i]); err != nil {
			t.Fatal(err)
		}
	}
	// The trainee's gym has the first machine; the second is only rejected
	// there, pending from someone else, or approved at a gym they don't use.
	for _, row := range []struct {
		gym, machine, status string
		by                   *string
	}{
		{gymID, machines[0], "approved", nil},
		{gymID, machines[1], "rejected", &f.userID},
		{otherGymID, machines[1], "approved", nil},
	} {
		if _, err := f.pool.Exec(f.ctx, `INSERT INTO gym_inventory (gym_id, kind, item_id, status, submitted_by) VALUES ($1, 'machine_type', $2, $3, $4)`,
			row.gym, row.machine, row.status, row.by); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO user_gyms (user_id, gym_id) VALUES ($1, $2)`, f.userID, gymID); err != nil {
		t.Fatal(err)
	}

	w, err := f.store.CreateWithOrigin(f.ctx, f.userID, "Inventory workout "+f.suffix, "personalized", "youLead", "full", "ai", 60, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.movementSlot(t, w.ID, f.movementID)
	for day, p := range f.selectedOn(t, w.ID, 30) {
		if p != exerciseIDs[0] {
			t.Fatalf("day %d suggested %s, want only the machine the trainee's gym has", day, p)
		}
	}

	// The trainee's own pending submission counts.
	if _, err := f.pool.Exec(f.ctx, `UPDATE gym_inventory SET status = 'pending' WHERE gym_id = $1 AND item_id = $2`, gymID, machines[1]); err != nil {
		t.Fatal(err)
	}
	if picks := f.selectedOn(t, w.ID, 30); !slices.Contains(picks, exerciseIDs[1]) {
		t.Errorf("own pending machine never suggested: %v", picks)
	}
}
