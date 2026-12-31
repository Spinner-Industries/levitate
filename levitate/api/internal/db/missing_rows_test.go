package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

const missingID = "00000000-0000-0000-0000-000000000000"

func wantNoRows(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("%s: err = %v, want pgx.ErrNoRows", what, err)
	}
}

func rowExists(t *testing.T, pool *pgxpool.Pool, table, id string) bool {
	t.Helper()
	var exists bool
	if err := pool.QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM `+table+` WHERE id = $1)`, id).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	return exists
}

func TestBandTypeStore_MyDelete_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "band_types", "users")
	ctx := context.Background()
	ownerID, otherID := testutil.User(t, pool), testutil.User(t, pool)
	store := db.NewBandTypeStore(pool)
	band, err := store.MyCreate(ctx, ownerID, "Rogue", "green", "heavy", nil)
	if err != nil {
		t.Fatal(err)
	}

	wantNoRows(t, "missing band type", store.MyDelete(ctx, missingID, ownerID))
	wantNoRows(t, "another user's band type", store.MyDelete(ctx, band.ID, otherID))
	if !rowExists(t, pool, "band_types", band.ID) {
		t.Fatal("another user's delete removed the band type")
	}
	if err := store.MyDelete(ctx, band.ID, ownerID); err != nil {
		t.Errorf("own band type: %v", err)
	}
}

func TestGymStore_Delete_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_gyms", "gyms", "users")
	ctx := context.Background()
	ownerID, otherID := testutil.User(t, pool), testutil.User(t, pool)
	store := db.NewGymStore(pool)
	gym, err := store.Create(ctx, ownerID, "Iron Den", nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	wantNoRows(t, "missing gym", store.Delete(ctx, missingID, ownerID))
	wantNoRows(t, "another user's gym", store.Delete(ctx, gym.ID, otherID))
	if !rowExists(t, pool, "gyms", gym.ID) {
		t.Fatal("another user's delete removed the gym")
	}

	// A gym the caller created but is no longer a member of is still theirs
	// to delete.
	if _, err := pool.Exec(ctx, `DELETE FROM user_gyms WHERE gym_id = $1`, gym.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, gym.ID, ownerID); err != nil {
		t.Errorf("own gym without a membership: %v", err)
	}
	if rowExists(t, pool, "gyms", gym.ID) {
		t.Error("own gym without a membership was not deleted")
	}
}

func TestReferenceTypeStores_Delete_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	wantNoRows(t, "missing resistance type", db.NewResistanceTypeStore(pool).Delete(ctx, missingID))
	wantNoRows(t, "missing weight type", db.NewWeightTypeStore(pool).Delete(ctx, missingID))
}

func TestMovementStore_SubmitMine_NotFound(t *testing.T) {
	tx := testutil.WithTx(t, testutil.Connect(t))
	ctx := context.Background()
	ownerID, otherID := testutil.User(t, tx), testutil.User(t, tx)
	store := db.NewMovementStore(tx)
	var id string
	if err := tx.QueryRow(ctx,
		`INSERT INTO movements (name, is_custom, catalog_status, created_by) VALUES ('Private Press', true, 'private', $1) RETURNING id`, ownerID,
	).Scan(&id); err != nil {
		t.Fatal(err)
	}

	_, err := store.SubmitMine(ctx, missingID, ownerID)
	wantNoRows(t, "missing movement", err)
	m, err := store.SubmitMine(ctx, id, otherID)
	wantNoRows(t, "another user's movement", err)
	if m.ID != "" {
		t.Errorf("another user's private movement was returned: %+v", m)
	}
}

func TestEquipmentTypeStores_MySubmit_OnlyOnce(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "band_types", "machine_types", "users")
	ctx := context.Background()
	ownerID, otherID := testutil.User(t, pool), testutil.User(t, pool)

	bands := db.NewBandTypeStore(pool)
	band, err := bands.MyCreate(ctx, ownerID, "Rogue", "green", "heavy", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = bands.MySubmit(ctx, band.ID, otherID)
	wantNoRows(t, "another user's band type", err)
	if band, err = bands.MySubmit(ctx, band.ID, ownerID); err != nil || band.CatalogStatus != "pending" {
		t.Fatalf("own band type: %+v, err %v", band, err)
	}
	_, err = bands.MySubmit(ctx, band.ID, ownerID)
	wantNoRows(t, "band type already pending", err)

	machines := db.NewMachineTypeStore(pool)
	machine, err := machines.MyCreate(ctx, ownerID, "Leg Press", nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = machines.MySubmit(ctx, machine.ID, otherID)
	wantNoRows(t, "another user's machine type", err)
	if machine, err = machines.MySubmit(ctx, machine.ID, ownerID); err != nil || machine.CatalogStatus != "pending" {
		t.Fatalf("own machine type: %+v, err %v", machine, err)
	}
	_, err = machines.MySubmit(ctx, machine.ID, ownerID)
	wantNoRows(t, "machine type already pending", err)
}

func TestExerciseStore_UpdateMine_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID, otherID := testutil.User(t, pool), testutil.User(t, pool)
	var trashedID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO movements (name, deleted_at) VALUES ('Trashed Hinge', now()) RETURNING id`).Scan(&trashedID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM exercises WHERE created_by=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM movements WHERE id=$1`, trashedID)
		pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1::uuid[])`, []string{ownerID, otherID})
	})
	store := db.NewExerciseStore(pool)
	e, err := store.CreateMine(ctx, ownerID, "Not Found Row", nil, "Row", "set",
		nil, nil, nil, nil, nil, nil, nil, "unilateral", nil, nil, nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	update := func(id, userID string, movementID, bandTypeID, machineTypeID, equipmentID *string) error {
		_, err := store.UpdateMine(ctx, id, userID, "Renamed Row", movementID, "Row", "set",
			nil, nil, nil, nil, bandTypeID, machineTypeID, equipmentID, nil, nil, nil, nil, nil, "", nil)
		return err
	}
	missing, malformed := missingID, "not-a-uuid"

	wantNoRows(t, "missing exercise", update(missingID, ownerID, nil, nil, nil, nil))
	wantNoRows(t, "another user's exercise", update(e.ID, otherID, nil, nil, nil, nil))
	wantNoRows(t, "missing movement", update(e.ID, ownerID, &missing, nil, nil, nil))
	wantNoRows(t, "malformed movement", update(e.ID, ownerID, &malformed, nil, nil, nil))
	wantNoRows(t, "movement in the trash", update(e.ID, ownerID, &trashedID, nil, nil, nil))
	wantNoRows(t, "missing band type", update(e.ID, ownerID, nil, &missing, nil, nil))
	wantNoRows(t, "missing machine type", update(e.ID, ownerID, nil, nil, &missing, nil))
	wantNoRows(t, "missing equipment", update(e.ID, ownerID, nil, nil, nil, &missing))

	stored, err := store.GetByID(ctx, e.ID)
	if err != nil || stored.Name != "Not Found Row" {
		t.Errorf("after the refused updates: name %q, err %v", stored.Name, err)
	}
	if err := update(e.ID, ownerID, nil, nil, nil, nil); err != nil {
		t.Errorf("own exercise: %v", err)
	}
}

// The workout writes that take ids in their body: one naming a row that does
// not exist reads the same as a missing workout.
func TestWorkoutStore_Writes_NotFound(t *testing.T) {
	pool, ctx, store, userID, workoutID := archiveFixture(t)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID) })

	add := func(workoutID, userID string, movementID, sectionID, supersetID *string) (string, error) {
		e, err := store.AddExerciseWithSlot(ctx, workoutID, userID, movementID, "Row", "Row", "set", "main", sectionID,
			nil, nil, nil, nil, "bilateral", nil, nil, nil, nil, nil, nil, supersetID, false, nil, nil, db.SlotInput{}, nil)
		return e.ID, err
	}
	first, err := add(workoutID, userID, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := add(workoutID, userID, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	update := func(exerciseID, workoutID, userID string, movementID, sectionID, supersetID *string) error {
		_, err := store.UpdateExerciseWithSlot(ctx, exerciseID, workoutID, userID, movementID, "Row", "Row", "set", "main", sectionID,
			nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, supersetID, false, false, nil, nil, db.SlotInput{}, nil)
		return err
	}
	updateWorkout := func(id, userID string, sportID *string) error {
		_, err := store.Update(ctx, id, userID, "Old Push", "youLead", "full", 60, 0, nil, sportID)
		return err
	}
	alternatives := func(exerciseID, workoutID, userID, movementID string) error {
		_, err := store.SetExerciseAlternatives(ctx, exerciseID, workoutID, userID,
			[]db.WorkoutExerciseAlternativeInput{{MovementID: movementID, MovementName: "Pull Up"}})
		return err
	}
	reorder := func(workoutID, userID string, ids ...string) error {
		_, err := store.ReorderExercises(ctx, workoutID, userID, ids)
		return err
	}
	group := func(workoutID, userID string, sectionID *string, ids ...string) error {
		_, err := store.CreateSupersetWithExercisesSectionAndKind(ctx, workoutID, userID, "Pair", "main", sectionID, "superset", 3, false, 0, 0, 0, "", ids)
		return err
	}
	missing, malformed := missingID, "not-a-uuid"

	for _, bad := range []*string{&missing, &malformed} {
		_, err := add(workoutID, userID, bad, nil, nil)
		wantNoRows(t, "AddExercise, movement "+*bad, err)
		_, err = add(workoutID, userID, nil, bad, nil)
		wantNoRows(t, "AddExercise, section "+*bad, err)
		_, err = add(workoutID, userID, nil, nil, bad)
		wantNoRows(t, "AddExercise, superset "+*bad, err)
		wantNoRows(t, "UpdateExercise, movement "+*bad, update(first, workoutID, userID, bad, nil, nil))
		wantNoRows(t, "UpdateExercise, section "+*bad, update(first, workoutID, userID, nil, bad, nil))
		wantNoRows(t, "UpdateExercise, superset "+*bad, update(first, workoutID, userID, nil, nil, bad))
		wantNoRows(t, "Update, sport "+*bad, updateWorkout(workoutID, userID, bad))
		wantNoRows(t, "CreateSupersetWithExercises, section "+*bad, group(workoutID, userID, bad, first, second))
		wantNoRows(t, "CreateSupersetWithExercises, exercise "+*bad, group(workoutID, userID, nil, first, *bad))
	}
	wantNoRows(t, "SetExerciseAlternatives, missing movement", alternatives(first, workoutID, userID, missingID))
	wantNoRows(t, "ReorderExercises, malformed exercise", reorder(workoutID, userID, first, malformed))

	for _, tc := range []struct{ name, workoutID, userID string }{
		{"missing workout", missingID, userID},
		{"another user's workout", workoutID, otherID},
	} {
		_, err := add(tc.workoutID, tc.userID, nil, nil, nil)
		wantNoRows(t, "AddExercise, "+tc.name, err)
		wantNoRows(t, "UpdateExercise, "+tc.name, update(first, tc.workoutID, tc.userID, nil, nil, nil))
		wantNoRows(t, "Update, "+tc.name, updateWorkout(tc.workoutID, tc.userID, nil))
		wantNoRows(t, "SetExerciseAlternatives, "+tc.name, alternatives(first, tc.workoutID, tc.userID, missingID))
		wantNoRows(t, "ReorderExercises, "+tc.name, reorder(tc.workoutID, tc.userID, first, second))
		wantNoRows(t, "CreateSupersetWithExercises, "+tc.name, group(tc.workoutID, tc.userID, nil, first, second))
	}

	// An id of an exercise that is not in the workout is skipped, not refused.
	if err := reorder(workoutID, userID, second, first, missingID); err != nil {
		t.Errorf("ReorderExercises: %v", err)
	}
	if err := group(workoutID, userID, nil, first, second); err != nil {
		t.Errorf("CreateSupersetWithExercises: %v", err)
	}
}
