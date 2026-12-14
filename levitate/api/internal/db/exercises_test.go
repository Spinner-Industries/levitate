package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func TestExerciseStore_CreateMine_ReturnsCorrectUserID(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM exercises WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewExerciseStore(pool)
	e, err := store.CreateMine(ctx, userID, "My Custom Exercise", nil, "Squat", "set",
		nil, nil, nil, nil, nil, nil, nil, "unilateral", nil, nil, nil, "main", nil)
	if err != nil {
		t.Fatalf("CreateMine: %v", err)
	}
	if e.ID == "" {
		t.Error("CreateMine: expected non-empty ID")
	}
	if e.CreatedBy == nil || *e.CreatedBy != userID {
		t.Errorf("CreateMine: CreatedBy got %v, want %q", e.CreatedBy, userID)
	}
	if e.Name != "My Custom Exercise" {
		t.Errorf("CreateMine: Name got %q, want 'My Custom Exercise'", e.Name)
	}
	if !e.IsCustom {
		t.Error("CreateMine: expected IsCustom=true")
	}
	if e.CatalogStatus != "private" {
		t.Errorf("CreateMine: CatalogStatus got %q, want 'private'", e.CatalogStatus)
	}
}

func TestExerciseStore_CloneToMine_NewIDSameFields(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	// Only its author may clone a private custom exercise (#3384).
	cloneUserID := ownerID
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM exercises WHERE created_by=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, ownerID)
	})

	store := db.NewExerciseStore(pool)
	orig, err := store.CreateMine(ctx, ownerID, "Bench Press Custom", nil, "Bench Press", "set",
		nil, nil, nil, nil, nil, nil, nil, "unilateral", nil, nil, nil, "main", nil)
	if err != nil {
		t.Fatalf("CreateMine: %v", err)
	}

	clone, err := store.CloneToMine(ctx, orig.ID, cloneUserID)
	if err != nil {
		t.Fatalf("CloneToMine: %v", err)
	}
	if clone.ID == orig.ID {
		t.Error("CloneToMine: expected different ID from original")
	}
	if clone.Name != "Copy of Bench Press Custom" {
		t.Errorf("CloneToMine: Name got %q, want 'Copy of Bench Press Custom'", clone.Name)
	}
	if clone.MovementName != orig.MovementName {
		t.Errorf("CloneToMine: MovementName got %q, want %q", clone.MovementName, orig.MovementName)
	}
	if clone.ExerciseType != orig.ExerciseType {
		t.Errorf("CloneToMine: ExerciseType got %q, want %q", clone.ExerciseType, orig.ExerciseType)
	}
	if clone.CreatedBy == nil || *clone.CreatedBy != cloneUserID {
		t.Errorf("CloneToMine: CreatedBy got %v, want %q", clone.CreatedBy, cloneUserID)
	}
	if !clone.IsCustom {
		t.Error("CloneToMine: expected IsCustom=true")
	}
	if clone.CatalogStatus != "private" {
		t.Errorf("CloneToMine: CatalogStatus got %q, want 'private'", clone.CatalogStatus)
	}
}

func TestExerciseStore_SubmitMine_SetsPending(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM exercises WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewExerciseStore(pool)
	e, err := store.CreateMine(ctx, userID, "Submittable Exercise", nil, "Deadlift", "set",
		nil, nil, nil, nil, nil, nil, nil, "unilateral", nil, nil, nil, "main", nil)
	if err != nil {
		t.Fatalf("CreateMine: %v", err)
	}
	if e.CatalogStatus != "private" {
		t.Fatalf("initial CatalogStatus: got %q, want 'private'", e.CatalogStatus)
	}

	submitted, err := store.SubmitMine(ctx, e.ID, userID)
	if err != nil {
		t.Fatalf("SubmitMine: %v", err)
	}
	if submitted.CatalogStatus != "pending" {
		t.Errorf("SubmitMine: CatalogStatus got %q, want 'pending'", submitted.CatalogStatus)
	}
	if submitted.ID != e.ID {
		t.Errorf("SubmitMine: ID changed: got %q, want %q", submitted.ID, e.ID)
	}
}

func TestExerciseStore_AdminApprove(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM exercises WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewExerciseStore(pool)
	created, err := store.AdminCreate(ctx, userID, "Admin Approve Exercise XQZT", nil, "Squat", "set",
		nil, nil, nil, nil, nil, nil, nil, "unilateral", nil, nil, nil, "main", nil, "pending", nil)
	if err != nil {
		t.Fatalf("AdminCreate: %v", err)
	}
	if created.CatalogStatus != "pending" {
		t.Fatalf("AdminCreate: expected catalog_status=pending, got %q", created.CatalogStatus)
	}

	approved, err := store.AdminApprove(ctx, created.ID)
	if err != nil {
		t.Fatalf("AdminApprove: %v", err)
	}
	if approved.CatalogStatus != "approved" {
		t.Errorf("AdminApprove: catalog_status got %q, want approved", approved.CatalogStatus)
	}
	if approved.CatalogNote != nil {
		t.Errorf("AdminApprove: catalog_note should be nil after approve, got %v", *approved.CatalogNote)
	}

	// Unknown ID must return pgx.ErrNoRows.
	_, err = store.AdminApprove(ctx, "00000000-0000-0000-0000-000000000000")
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("AdminApprove unknown id: got %v, want pgx.ErrNoRows", err)
	}
}

func TestExerciseStore_AdminReject(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM exercises WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewExerciseStore(pool)
	created, err := store.AdminCreate(ctx, userID, "Admin Reject Exercise XQZT", nil, "Deadlift", "set",
		nil, nil, nil, nil, nil, nil, nil, "unilateral", nil, nil, nil, "main", nil, "pending", nil)
	if err != nil {
		t.Fatalf("AdminCreate: %v", err)
	}

	rejected, err := store.AdminReject(ctx, created.ID, "does not meet standards")
	if err != nil {
		t.Fatalf("AdminReject: %v", err)
	}
	if rejected.CatalogStatus != "rejected" {
		t.Errorf("AdminReject: catalog_status got %q, want rejected", rejected.CatalogStatus)
	}
	if rejected.CatalogNote == nil || *rejected.CatalogNote != "does not meet standards" {
		t.Errorf("AdminReject: catalog_note got %v, want 'does not meet standards'", rejected.CatalogNote)
	}

	// Unknown ID must return pgx.ErrNoRows.
	_, err = store.AdminReject(ctx, "00000000-0000-0000-0000-000000000000", "note")
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("AdminReject unknown id: got %v, want pgx.ErrNoRows", err)
	}
}

func TestExerciseStore_GetByID(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM exercises WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewExerciseStore(pool)
	created, err := store.AdminCreate(ctx, userID, "GetByID Test Exercise", nil, "Squat", "set",
		nil, nil, nil, nil, nil, nil, nil, "unilateral", nil, nil, nil, "main", nil, "pending", nil)
	if err != nil {
		t.Fatalf("AdminCreate: %v", err)
	}

	got, err := store.GetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.ID != created.ID {
		t.Errorf("GetByID: ID got %q, want %q", got.ID, created.ID)
	}
	if got.Name != created.Name {
		t.Errorf("GetByID: Name got %q, want %q", got.Name, created.Name)
	}

	// Unknown ID must return pgx.ErrNoRows.
	_, err = store.GetByID(ctx, "00000000-0000-0000-0000-000000000000")
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("GetByID unknown id: got %v, want pgx.ErrNoRows", err)
	}
}

func TestExerciseStore_AdminPatch(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM exercises WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewExerciseStore(pool)
	created, err := store.AdminCreate(ctx, userID, "AdminPatch Test Exercise", nil, "Squat", "set",
		nil, nil, nil, nil, nil, nil, nil, "unilateral", nil, nil, nil, "main", nil, "pending", nil)
	if err != nil {
		t.Fatalf("AdminCreate: %v", err)
	}

	newStatus := "approved"
	patched, err := store.AdminPatch(ctx, created.ID, nil, nil, nil, nil, nil, nil, &newStatus)
	if err != nil {
		t.Fatalf("AdminPatch: %v", err)
	}
	if patched.CatalogStatus != "approved" {
		t.Errorf("AdminPatch: CatalogStatus got %q, want 'approved'", patched.CatalogStatus)
	}
	if patched.ID != created.ID {
		t.Errorf("AdminPatch: ID changed: got %q, want %q", patched.ID, created.ID)
	}

	// Unknown ID must return pgx.ErrNoRows.
	_, err = store.AdminPatch(ctx, "00000000-0000-0000-0000-000000000000", nil, nil, nil, nil, nil, nil, &newStatus)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("AdminPatch unknown id: got %v, want pgx.ErrNoRows", err)
	}
}

func TestExerciseStore_SubmitMine_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM exercises WHERE created_by=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID)
	})

	store := db.NewExerciseStore(pool)
	e, err := store.CreateMine(ctx, ownerID, "Owner Exercise", nil, "Squat", "set",
		nil, nil, nil, nil, nil, nil, nil, "unilateral", nil, nil, nil, "main", nil)
	if err != nil {
		t.Fatalf("CreateMine: %v", err)
	}

	_, err = store.SubmitMine(ctx, e.ID, otherID)
	if err != pgx.ErrNoRows {
		t.Errorf("SubmitMine wrong user: got %v, want ErrNoRows", err)
	}
}

// band_types has no name column, so exerciseCols composes its label from
// company/color/resistance_level; machine_types composes brand + name, where
// brand is nullable and must not wipe the label.
func TestExerciseStore_ResolvesBandAndMachineLabels(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)

	var bandID, machineID, brandlessMachineID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO band_types (company, color, resistance_level, is_custom)
		 VALUES ('Rogue', 'Green', 'Heavy', true) RETURNING id`).Scan(&bandID); err != nil {
		t.Fatalf("insert band_type: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO machine_types (name, brand, is_custom)
		 VALUES ('Leg Press', 'Hammer Strength', true) RETURNING id`).Scan(&machineID); err != nil {
		t.Fatalf("insert machine_type: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO machine_types (name, brand, is_custom)
		 VALUES ('Chest Press', NULL, true) RETURNING id`).Scan(&brandlessMachineID); err != nil {
		t.Fatalf("insert brandless machine_type: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM exercises WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM band_types WHERE id=$1`, bandID)
		pool.Exec(ctx, `DELETE FROM machine_types WHERE id IN ($1,$2)`, machineID, brandlessMachineID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewExerciseStore(pool)

	banded, err := store.CreateMine(ctx, userID, "Banded Pull Apart", nil, "Row", "set",
		nil, nil, nil, nil, &bandID, nil, nil, "unilateral", nil, nil, nil, "main", nil)
	if err != nil {
		t.Fatalf("CreateMine banded: %v", err)
	}
	if banded.BandTypeName == nil || *banded.BandTypeName != "Rogue Green Heavy" {
		t.Errorf("BandTypeName: got %v, want %q", banded.BandTypeName, "Rogue Green Heavy")
	}
	if banded.MachineTypeName != nil {
		t.Errorf("MachineTypeName: got %v, want nil for an exercise with no machine", banded.MachineTypeName)
	}

	machined, err := store.CreateMine(ctx, userID, "Machine Leg Press", nil, "Squat", "set",
		nil, nil, nil, nil, nil, &machineID, nil, "unilateral", nil, nil, nil, "main", nil)
	if err != nil {
		t.Fatalf("CreateMine machined: %v", err)
	}
	if machined.MachineTypeName == nil || *machined.MachineTypeName != "Hammer Strength Leg Press" {
		t.Errorf("MachineTypeName: got %v, want %q", machined.MachineTypeName, "Hammer Strength Leg Press")
	}

	// A null brand must leave the name intact rather than nulling the label.
	brandless, err := store.CreateMine(ctx, userID, "Machine Chest Press", nil, "Press", "set",
		nil, nil, nil, nil, nil, &brandlessMachineID, nil, "unilateral", nil, nil, nil, "main", nil)
	if err != nil {
		t.Fatalf("CreateMine brandless: %v", err)
	}
	if brandless.MachineTypeName == nil || *brandless.MachineTypeName != "Chest Press" {
		t.Errorf("MachineTypeName brandless: got %v, want %q", brandless.MachineTypeName, "Chest Press")
	}
}
