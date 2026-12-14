package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func TestWorkoutStore_Create_ReturnsCorrectUserID(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewWorkoutStore(pool)
	w, err := store.Create(ctx, userID, "My Workout", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if w.ID == "" {
		t.Error("Create: expected non-empty ID")
	}
	if w.CreatedBy == nil || *w.CreatedBy != userID {
		t.Errorf("Create: CreatedBy got %v, want %q", w.CreatedBy, userID)
	}
	if w.Name != "My Workout" {
		t.Errorf("Create: Name got %q, want 'My Workout'", w.Name)
	}
	if w.WorkoutType != "personalized" {
		t.Errorf("Create: WorkoutType got %q, want 'personalized'", w.WorkoutType)
	}
	if w.Version != 1 {
		t.Errorf("Create: Version got %d, want 1", w.Version)
	}
}

func TestWorkoutStore_Update_OnlyUpdatesOwnWorkout(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID)
	})

	store := db.NewWorkoutStore(pool)
	w, err := store.Create(ctx, ownerID, "Original Name", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Owner can update their own workout — new version is returned.
	updated, err := store.Update(ctx, w.ID, ownerID, "Updated Name", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Update own workout: %v", err)
	}
	if updated.Name != "Updated Name" {
		t.Errorf("Update: Name got %q, want 'Updated Name'", updated.Name)
	}
	if updated.Version != 2 {
		t.Errorf("Update: Version got %d, want 2", updated.Version)
	}
	if updated.RootID != w.RootID {
		t.Errorf("Update: RootID changed, got %q, want %q", updated.RootID, w.RootID)
	}

	// Non-owner cannot update the workout.
	_, err = store.Update(ctx, w.ID, otherID, "Hijacked", "youLead", "full", 60, 0, nil, nil)
	if err != pgx.ErrNoRows {
		t.Errorf("Update wrong user: got %v, want ErrNoRows", err)
	}

	// Original version is untouched.
	orig, err := store.GetWithExercises(ctx, w.ID, ownerID)
	if err != nil {
		t.Fatalf("GetWithExercises: %v", err)
	}
	if orig.Name != "Original Name" {
		t.Errorf("original workout name changed: got %q, want 'Original Name'", orig.Name)
	}
}

func TestWorkoutStore_Update_DoesNotRestoreSoftDeletedWorkout(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, ownerID)
	})

	store := db.NewWorkoutStore(pool)
	w, err := store.Create(ctx, ownerID, "Moderated Workout", "professional", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := store.AdminSoftDelete(ctx, w.ID); err != nil {
		t.Fatalf("AdminSoftDelete: %v", err)
	}

	_, err = store.Update(ctx, w.ID, ownerID, "Restored by Owner", "youLead", "full", 60, 0, nil, nil)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("Update soft-deleted workout: got %v, want ErrNoRows", err)
	}
}

func TestWorkoutStore_AddExerciseAndReorder(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewWorkoutStore(pool)
	w, err := store.Create(ctx, userID, "Reorder Workout", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	addEx := func(name string) string {
		t.Helper()
		e, err := store.AddExercise(ctx, w.ID, userID, nil, name, name, "set", "main",
			nil, nil, nil, nil, "unilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil)
		if err != nil {
			t.Fatalf("AddExercise %q: %v", name, err)
		}
		return e.ID
	}

	idA := addEx("Exercise A")
	idB := addEx("Exercise B")
	idC := addEx("Exercise C")

	// Reorder to C, A, B.
	reordered, err := store.ReorderExercises(ctx, w.ID, userID, []string{idC, idA, idB})
	if err != nil {
		t.Fatalf("ReorderExercises: %v", err)
	}
	if len(reordered) != 3 {
		t.Fatalf("ReorderExercises: got %d exercises, want 3", len(reordered))
	}

	want := []string{"Exercise C", "Exercise A", "Exercise B"}
	for i, wantName := range want {
		if reordered[i].ExerciseName != wantName {
			t.Errorf("reordered[%d]: got %q, want %q", i, reordered[i].ExerciseName, wantName)
		}
	}
}

func TestWorkoutStore_CreateAndDeleteSuperset(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewWorkoutStore(pool)
	w, err := store.Create(ctx, userID, "Superset Workout", "personalized", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	exA, err := store.AddExercise(ctx, w.ID, userID, nil, "Move A", "Exercise A", "set", "main",
		nil, nil, nil, nil, "unilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("AddExercise A: %v", err)
	}
	exB, err := store.AddExercise(ctx, w.ID, userID, nil, "Move B", "Exercise B", "set", "main",
		nil, nil, nil, nil, "unilateral", nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("AddExercise B: %v", err)
	}

	sup, err := store.CreateSuperset(ctx, w.ID, userID, "Push Pair", "main", 1, false, 0, 0)
	if err != nil {
		t.Fatalf("CreateSuperset: %v", err)
	}
	if sup.ID == "" {
		t.Fatal("CreateSuperset: expected non-empty ID")
	}
	if sup.Name != "Push Pair" {
		t.Errorf("CreateSuperset: Name got %q, want 'Push Pair'", sup.Name)
	}
	if sup.GroupKind != "superset" {
		t.Errorf("CreateSuperset: GroupKind got %q, want 'superset'", sup.GroupKind)
	}
	if exA.IsOptional || exB.IsOptional {
		t.Error("AddExercise: default IsOptional got true, want false")
	}

	// Assign both exercises to the superset.
	for _, ex := range []struct {
		id, name string
	}{{exA.ID, "Exercise A"}, {exB.ID, "Exercise B"}} {
		if _, err := store.UpdateExercise(ctx, ex.id, w.ID, userID,
			nil, ex.name, ex.name, "set", "main",
			nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, &sup.ID,
			false, nil, nil); err != nil {
			t.Fatalf("UpdateExercise %q: %v", ex.name, err)
		}
	}

	// Both exercises should now carry the superset ID.
	detail, err := store.GetWithExercises(ctx, w.ID, userID)
	if err != nil {
		t.Fatalf("GetWithExercises: %v", err)
	}
	if len(detail.Supersets) != 1 || detail.Supersets[0].GroupKind != "superset" {
		t.Errorf("GetWithExercises: supersets got %+v, want one with group_kind superset", detail.Supersets)
	}
	for _, ex := range detail.Exercises {
		if ex.SupersetID == nil {
			t.Errorf("exercise %q: expected superset_id to be set", ex.ExerciseName)
		} else if *ex.SupersetID != sup.ID {
			t.Errorf("exercise %q: superset_id got %q, want %q", ex.ExerciseName, *ex.SupersetID, sup.ID)
		}
	}

	// After deletion, exercises should have superset_id cleared.
	if err := store.DeleteSuperset(ctx, sup.ID, w.ID, userID); err != nil {
		t.Fatalf("DeleteSuperset: %v", err)
	}

	detail, err = store.GetWithExercises(ctx, w.ID, userID)
	if err != nil {
		t.Fatalf("GetWithExercises after delete: %v", err)
	}
	for _, ex := range detail.Exercises {
		if ex.SupersetID != nil {
			t.Errorf("exercise %q: superset_id not cleared after DeleteSuperset, got %q",
				ex.ExerciseName, *ex.SupersetID)
		}
	}
}

func TestWorkoutStore_AdminList(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewWorkoutStore(pool)
	w, err := store.Create(ctx, userID, "Admin List Workout XQZT", "professional", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	workouts, err := store.AdminList(ctx, "pending", "", nil, false, 0, 0)
	if err != nil {
		t.Fatalf("AdminList: %v", err)
	}
	found := false
	for _, wk := range workouts {
		if wk.ID == w.ID {
			found = true
		}
	}
	if !found {
		t.Error("AdminList: created workout not found in pending list")
	}
}

func TestWorkoutStore_AdminApprove(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewWorkoutStore(pool)
	created, err := store.Create(ctx, userID, "Admin Approve Workout XQZT", "professional", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.CatalogStatus != "pending" {
		t.Fatalf("Create: expected catalog_status=pending, got %q", created.CatalogStatus)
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

func TestWorkoutStore_AdminReject(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewWorkoutStore(pool)
	created, err := store.Create(ctx, userID, "Admin Reject Workout XQZT", "professional", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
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

func TestWorkoutStore_AdminUpdate(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewWorkoutStore(pool)
	created, err := store.Create(ctx, userID, "Admin Update Workout XQZT", "professional", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	notes := "Full-body conditioning workout."
	updated, err := store.AdminUpdate(ctx, created.ID, &notes)
	if err != nil {
		t.Fatalf("AdminUpdate: %v", err)
	}
	if updated.Notes == nil || *updated.Notes != notes {
		t.Errorf("AdminUpdate: notes got %v, want %q", updated.Notes, notes)
	}
	if updated.CatalogStatus != "pending" {
		t.Errorf("AdminUpdate: catalog_status got %q, want pending (must not change status)", updated.CatalogStatus)
	}
}

func TestWorkoutStore_AdminGet(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewWorkoutStore(pool)
	created, err := store.Create(ctx, userID, "AdminGet Test Workout", "professional", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := store.AdminGet(ctx, created.ID)
	if err != nil {
		t.Fatalf("AdminGet: %v", err)
	}
	if got.ID != created.ID {
		t.Errorf("AdminGet: ID got %q, want %q", got.ID, created.ID)
	}
	if got.Name != created.Name {
		t.Errorf("AdminGet: Name got %q, want %q", got.Name, created.Name)
	}
	if got.Exercises == nil {
		t.Error("AdminGet: Exercises should be non-nil (empty slice) for a new workout")
	}

	// Unknown ID must return pgx.ErrNoRows.
	_, err = store.AdminGet(ctx, "00000000-0000-0000-0000-000000000000")
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("AdminGet unknown id: got %v, want pgx.ErrNoRows", err)
	}
}

func TestWorkoutStore_AdminPatch(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewWorkoutStore(pool)
	created, err := store.Create(ctx, userID, "AdminPatch Test Workout", "professional", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	newName := "AdminPatch Test Workout Updated"
	newStatus := "approved"
	workoutType := "personalized"
	sessionMode := "appLeads"
	restDuration := 75
	setupDuration := 20
	editPermission := "reorder"
	notes := "updated notes"
	catalogNote := "review note"
	patched, err := store.AdminPatch(ctx, created.ID, db.AdminWorkoutPatch{
		CatalogStatus: &newStatus, Name: &newName, WorkoutType: &workoutType,
		DefaultSessionMode: &sessionMode, DefaultRestDuration: &restDuration,
		SetupDuration: &setupDuration, EditPermission: &editPermission,
		Notes: &notes, CatalogNote: &catalogNote,
	})
	if err != nil {
		t.Fatalf("AdminPatch: %v", err)
	}
	if patched.Name != newName {
		t.Errorf("AdminPatch: Name got %q, want %q", patched.Name, newName)
	}
	if patched.CatalogStatus != "approved" {
		t.Errorf("AdminPatch: CatalogStatus got %q, want 'approved'", patched.CatalogStatus)
	}
	if patched.WorkoutType != workoutType || patched.DefaultSessionMode != sessionMode ||
		patched.DefaultRestDuration != restDuration || patched.SetupDuration != setupDuration ||
		patched.EditPermission != editPermission {
		t.Errorf("AdminPatch scalar fields not updated: %+v", patched)
	}
	if patched.Notes == nil || *patched.Notes != notes || patched.CatalogNote == nil || *patched.CatalogNote != catalogNote {
		t.Errorf("AdminPatch nullable fields not updated: %+v", patched)
	}
	if patched.ID != created.ID {
		t.Errorf("AdminPatch: ID changed: got %q, want %q", patched.ID, created.ID)
	}

	// Unknown ID must return pgx.ErrNoRows.
	// Omitted fields retain their values, while explicitly nullable fields can be cleared.
	cleared, err := store.AdminPatch(ctx, created.ID, db.AdminWorkoutPatch{
		NotesSet: true, CatalogNoteSet: true,
	})
	if err != nil {
		t.Fatalf("AdminPatch clear nullable fields: %v", err)
	}
	if cleared.Name != newName || cleared.DefaultRestDuration != restDuration {
		t.Errorf("AdminPatch changed omitted fields: %+v", cleared)
	}
	if cleared.Notes != nil || cleared.CatalogNote != nil {
		t.Errorf("AdminPatch did not clear nullable fields: %+v", cleared)
	}

	_, err = store.AdminPatch(ctx, "00000000-0000-0000-0000-000000000000", db.AdminWorkoutPatch{CatalogStatus: &newStatus})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("AdminPatch unknown id: got %v, want pgx.ErrNoRows", err)
	}
}

// A professional workout claims its name only once it is in the catalog
// (#3238): pending, rejected and private ones must not block anyone else.
func TestWorkoutStore_ProfessionalNameUniqueness_CountsOnlyApproved(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	firstID := testutil.User(t, pool)
	secondID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by IN ($1,$2)`, firstID, secondID)
		pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2)`, firstID, secondID)
	})

	store := db.NewWorkoutStore(pool)
	const name = "Catalog Name Claim QZRW"
	pending, err := store.Create(ctx, firstID, name, "professional", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create first: %v", err)
	}
	for _, status := range []string{"pending", "rejected", "private"} {
		if _, err := pool.Exec(ctx, `UPDATE workouts SET catalog_status=$1 WHERE id=$2`, status, pending.ID); err != nil {
			t.Fatal(err)
		}
		w, err := store.Create(ctx, secondID, name, "professional", "youLead", "full", 60, 0, nil, nil)
		if err != nil {
			t.Fatalf("Create beside a %s workout of the same name: %v", status, err)
		}
		if _, err := pool.Exec(ctx, `DELETE FROM workouts WHERE id=$1`, w.ID); err != nil {
			t.Fatal(err)
		}
	}

	// Renaming onto a name held only by a pending workout is allowed too.
	other, err := store.Create(ctx, secondID, "Catalog Name Other QZRW", "professional", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create other: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE workouts SET catalog_status='pending' WHERE id=$1`, pending.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(ctx, other.ID, secondID, name, "youLead", "full", 60, 0, nil, nil); err != nil {
		t.Fatalf("Update onto a pending workout's name: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM workouts WHERE root_id=$1`, other.RootID); err != nil {
		t.Fatal(err)
	}

	// Once approved, the name is the catalog's.
	if _, err := store.AdminApprove(ctx, pending.ID); err != nil {
		t.Fatalf("AdminApprove: %v", err)
	}
	if _, err := store.Create(ctx, secondID, name, "professional", "youLead", "full", 60, 0, nil, nil); !errors.Is(err, db.ErrDuplicateName) {
		t.Fatalf("Create beside an approved workout of the same name: got %v, want ErrDuplicateName", err)
	}
}

// Two pending workouts may share a name, so approval is where the catalog's
// names stay unique (#3238).
func TestWorkoutStore_AdminApprove_RefusesNameAlreadyInCatalog(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	firstID := testutil.User(t, pool)
	secondID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by IN ($1,$2)`, firstID, secondID)
		pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2)`, firstID, secondID)
	})

	store := db.NewWorkoutStore(pool)
	const name = "Approve Name Claim QZRW"
	first, err := store.Create(ctx, firstID, name, "professional", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create first: %v", err)
	}
	second, err := store.Create(ctx, secondID, name, "professional", "youLead", "full", 60, 0, nil, nil)
	if err != nil {
		t.Fatalf("Create second: %v", err)
	}

	if _, err := store.AdminApprove(ctx, first.ID); err != nil {
		t.Fatalf("AdminApprove first: %v", err)
	}
	if _, err := store.AdminApprove(ctx, second.ID); !errors.Is(err, db.ErrDuplicateName) {
		t.Fatalf("AdminApprove second: got %v, want ErrDuplicateName", err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT catalog_status FROM workouts WHERE id=$1`, second.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "pending" {
		t.Errorf("refused approval changed catalog_status to %q, want pending", status)
	}

	// Re-approving the workout that holds the name does not collide with itself.
	if _, err := store.AdminApprove(ctx, first.ID); err != nil {
		t.Errorf("AdminApprove first again: %v", err)
	}
}
