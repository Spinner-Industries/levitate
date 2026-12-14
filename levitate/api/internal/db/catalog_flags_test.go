package db_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestCatalogFlagStore_GetItemCreator_UnknownType(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	store := db.NewCatalogFlagStore(pool)

	creator, err := store.GetItemCreator(ctx, "", "00000000-0000-0000-0000-000000000000")
	if err != nil {
		t.Fatalf("GetItemCreator(empty type): %v", err)
	}
	if creator != "" {
		t.Errorf("GetItemCreator(empty type): got %q, want empty string", creator)
	}
}

func TestCatalogFlagStore_GetItemCreator_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	store := db.NewCatalogFlagStore(pool)

	creator, err := store.GetItemCreator(ctx, "movement", "00000000-0000-0000-0000-000000000000")
	if err != nil {
		t.Fatalf("GetItemCreator(movement, nonexistent): %v", err)
	}
	if creator != "" {
		t.Errorf("GetItemCreator(movement, nonexistent): got %q, want empty string", creator)
	}
}

func TestCatalogFlagStore_GetItemCreator_Movement(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()

	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	var mvID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO movements (name, catalog_status, slug, is_custom, created_by)
		 VALUES ('GetItemCreator Mv GICSTORETEST', 'pending', 'getitemcreator-mv-gicstoretest', true, $1) RETURNING id`,
		userID,
	).Scan(&mvID); err != nil {
		t.Fatalf("insert movement: %v", err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM movements WHERE id=$1`, mvID) })

	store := db.NewCatalogFlagStore(pool)
	creator, err := store.GetItemCreator(ctx, "movement", mvID)
	if err != nil {
		t.Fatalf("GetItemCreator(movement): %v", err)
	}
	if creator != userID {
		t.Errorf("GetItemCreator(movement): got %q, want %q", creator, userID)
	}
}

func TestCatalogFlagStore_GetItemCreator_Movement_NullCreator(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()

	var mvID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO movements (name, catalog_status, slug, is_custom)
		 VALUES ('GetItemCreator NullCreator GICSTORETEST', 'pending', 'getitemcreator-null-gicstoretest', true) RETURNING id`,
	).Scan(&mvID); err != nil {
		t.Fatalf("insert movement: %v", err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM movements WHERE id=$1`, mvID) })

	store := db.NewCatalogFlagStore(pool)
	creator, err := store.GetItemCreator(ctx, "movement", mvID)
	if err != nil {
		t.Fatalf("GetItemCreator(movement, null creator): %v", err)
	}
	if creator != "" {
		t.Errorf("GetItemCreator(movement, null creator): got %q, want empty string", creator)
	}
}

func TestCatalogFlagStore_GetItemCreator_BandType(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()

	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	var btID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO band_types (company, color, resistance_level, is_custom, catalog_status, created_by)
		 VALUES ('GICStoreCo', 'purple', 'medium', true, 'pending', $1) RETURNING id`,
		userID,
	).Scan(&btID); err != nil {
		t.Fatalf("insert band_type: %v", err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM band_types WHERE id=$1`, btID) })

	store := db.NewCatalogFlagStore(pool)
	creator, err := store.GetItemCreator(ctx, "band_type", btID)
	if err != nil {
		t.Fatalf("GetItemCreator(band_type): %v", err)
	}
	if creator != userID {
		t.Errorf("GetItemCreator(band_type): got %q, want %q", creator, userID)
	}
}

func TestCatalogFlagStore_GetItemCreator_MachineType(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()

	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	var mtID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO machine_types (name, is_custom, catalog_status, created_by)
		 VALUES ('GICStoreMachine GICSTORETEST', true, 'pending', $1) RETURNING id`,
		userID,
	).Scan(&mtID); err != nil {
		t.Fatalf("insert machine_type: %v", err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM machine_types WHERE id=$1`, mtID) })

	store := db.NewCatalogFlagStore(pool)
	creator, err := store.GetItemCreator(ctx, "machine_type", mtID)
	if err != nil {
		t.Fatalf("GetItemCreator(machine_type): %v", err)
	}
	if creator != userID {
		t.Errorf("GetItemCreator(machine_type): got %q, want %q", creator, userID)
	}
}

// insertFlagTestExercise inserts an exercise (catalog unless custom) on a fresh
// movement and returns its id. Both rows are removed when the test ends.
func insertFlagTestExercise(t *testing.T, pool *pgxpool.Pool, name string, custom bool) string {
	t.Helper()
	ctx := context.Background()
	var mvID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO movements (name, catalog_status, slug, is_custom)
		 VALUES ($1, 'approved', $2, false) RETURNING id`,
		name+" Movement", strings.ToLower(strings.ReplaceAll(name, " ", "-"))+"-movement",
	).Scan(&mvID); err != nil {
		t.Fatalf("insert movement: %v", err)
	}
	var exID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO exercises (name, movement_id, movement_name, exercise_type, resistance_type, weight_type, is_custom, catalog_status)
		 VALUES ($1, $2, $3, 'set', 'weight', 'dumbbell', $4, 'approved') RETURNING id`,
		name, mvID, name+" Movement", custom,
	).Scan(&exID); err != nil {
		t.Fatalf("insert exercise: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM catalog_flags WHERE item_id=$1`, exID)
		pool.Exec(ctx, `DELETE FROM exercises WHERE id=$1`, exID)
		pool.Exec(ctx, `DELETE FROM movements WHERE id=$1`, mvID)
	})
	return exID
}

func flagTestUser(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	userID := testutil.UserWithProfile(t, pool, "basic")
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, userID) })
	return userID
}

func TestCatalogFlagStore_Flag_Exercise_EachCategory(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	store := db.NewCatalogFlagStore(pool)

	exID := insertFlagTestExercise(t, pool, "Flag Category Ex CFSTORE", false)
	for _, category := range db.ExerciseFlagCategories {
		userID := flagTestUser(t, pool)
		f, isNew, err := store.Flag(ctx, "exercise", exID, userID, &category, "")
		if err != nil {
			t.Fatalf("Flag(%s): %v", category, err)
		}
		if !isNew {
			t.Fatalf("Flag(%s): isNew = false, want true", category)
		}
		if f.Category == nil || *f.Category != category {
			t.Errorf("Flag(%s): category = %v", category, f.Category)
		}
		if f.Reason != "" || f.Status != "open" {
			t.Errorf("Flag(%s): reason %q status %q", category, f.Reason, f.Status)
		}
	}
}

func TestCatalogFlagStore_Flag_BadCategoryRejected(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	store := db.NewCatalogFlagStore(pool)

	exID := insertFlagTestExercise(t, pool, "Flag BadCat Ex CFSTORE", false)
	userID := flagTestUser(t, pool)
	bad := "too_heavy"
	if _, _, err := store.Flag(ctx, "exercise", exID, userID, &bad, ""); err == nil {
		t.Fatal("Flag with unknown category: want check violation, got nil")
	}
}

func TestCatalogFlagStore_Flag_ReflagAfterResolve(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	store := db.NewCatalogFlagStore(pool)

	exID := insertFlagTestExercise(t, pool, "Flag Reflag Ex CFSTORE", false)
	userID := flagTestUser(t, pool)
	category := "wrong_video"

	first, isNew, err := store.Flag(ctx, "exercise", exID, userID, &category, "")
	if err != nil || !isNew {
		t.Fatalf("first Flag: isNew %v err %v", isNew, err)
	}
	if _, isNew, err := store.Flag(ctx, "exercise", exID, userID, &category, ""); err != nil || isNew {
		t.Fatalf("second open Flag: isNew %v err %v, want suppressed", isNew, err)
	}
	if _, err := store.Resolve(ctx, first.ID, "none"); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if _, isNew, err := store.Flag(ctx, "exercise", exID, userID, &category, ""); err != nil || !isNew {
		t.Fatalf("Flag after resolve: isNew %v err %v, want new flag", isNew, err)
	}
}

func TestCatalogFlagStore_IsCatalogExercise(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	store := db.NewCatalogFlagStore(pool)

	catalogID := insertFlagTestExercise(t, pool, "IsCatalog Catalog Ex CFSTORE", false)
	customID := insertFlagTestExercise(t, pool, "IsCatalog Custom Ex CFSTORE", true)

	for _, tc := range []struct {
		id   string
		want bool
	}{
		{catalogID, true},
		{customID, false},
		{"00000000-0000-0000-0000-000000000000", false},
		{"not-a-uuid", false},
	} {
		got, err := store.IsCatalogExercise(ctx, tc.id)
		if err != nil {
			t.Fatalf("IsCatalogExercise(%s): %v", tc.id, err)
		}
		if got != tc.want {
			t.Errorf("IsCatalogExercise(%s) = %v, want %v", tc.id, got, tc.want)
		}
	}
}

func TestCatalogFlagStore_ListOpen_ExerciseFilter(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	store := db.NewCatalogFlagStore(pool)

	exID := insertFlagTestExercise(t, pool, "ListOpen Filter Ex CFSTORE", false)
	category := "wrong_name"
	for range 2 {
		if _, _, err := store.Flag(ctx, "exercise", exID, flagTestUser(t, pool), &category, ""); err != nil {
			t.Fatalf("Flag: %v", err)
		}
	}

	all, err := store.ListOpen(ctx, "")
	if err != nil {
		t.Fatalf("ListOpen(\"\"): %v", err)
	}
	for _, f := range all {
		if f.ItemType == "exercise" {
			t.Fatalf("ListOpen(\"\") returned an exercise flag: %+v", f)
		}
	}

	exFlags, err := store.ListOpenForExercise(ctx, exID)
	if err != nil {
		t.Fatalf("ListOpenForExercise: %v", err)
	}
	if len(exFlags) != 2 {
		t.Fatalf("ListOpenForExercise: got %d flags, want 2", len(exFlags))
	}
	d := exFlags[0]
	if d.ItemName != "ListOpen Filter Ex CFSTORE" {
		t.Errorf("item_name = %q", d.ItemName)
	}
	if d.MovementName == nil || *d.MovementName != "ListOpen Filter Ex CFSTORE Movement" {
		t.Errorf("movement_name = %v", d.MovementName)
	}
	if d.ResistanceType == nil || *d.ResistanceType != "weight" || d.WeightType == nil || *d.WeightType != "dumbbell" {
		t.Errorf("resistance_type/weight_type = %v/%v", d.ResistanceType, d.WeightType)
	}
	if d.OpenFlagCount == nil || *d.OpenFlagCount != 2 {
		t.Errorf("open_flag_count = %v, want 2", d.OpenFlagCount)
	}

	typed, err := store.ListOpen(ctx, "exercise")
	if err != nil {
		t.Fatalf("ListOpen(exercise): %v", err)
	}
	found := 0
	for _, f := range typed {
		if f.ItemType != "exercise" {
			t.Errorf("ListOpen(exercise) returned %s flag", f.ItemType)
		}
		if f.ItemID == exID {
			found++
		}
	}
	if found != 2 {
		t.Errorf("ListOpen(exercise): found %d flags for the exercise, want 2", found)
	}
}

func TestCatalogFlagStore_Resolve_RemoveExercise(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	store := db.NewCatalogFlagStore(pool)

	exID := insertFlagTestExercise(t, pool, "Resolve Remove Ex CFSTORE", false)
	category := "duplicate"
	f, _, err := store.Flag(ctx, "exercise", exID, flagTestUser(t, pool), &category, "")
	if err != nil {
		t.Fatalf("Flag: %v", err)
	}
	if _, err := store.Resolve(ctx, f.ID, "remove"); !errors.Is(err, db.ErrRemoveExercise) {
		t.Fatalf("Resolve(remove) on exercise: got %v, want ErrRemoveExercise", err)
	}
	var status string
	var custom bool
	if err := pool.QueryRow(ctx,
		`SELECT f.status, e.is_custom FROM catalog_flags f JOIN exercises e ON e.id = f.item_id WHERE f.id=$1`, f.ID,
	).Scan(&status, &custom); err != nil {
		t.Fatalf("query: %v", err)
	}
	if status != "open" || custom {
		t.Errorf("after rejected remove: status %q is_custom %v, want open / false", status, custom)
	}
}

func TestCatalogFlagStore_ResolveAllForExercise(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	store := db.NewCatalogFlagStore(pool)

	exID := insertFlagTestExercise(t, pool, "ResolveAll Target Ex CFSTORE", false)
	otherID := insertFlagTestExercise(t, pool, "ResolveAll Other Ex CFSTORE", false)
	category := "wrong_video"
	for range 3 {
		if _, _, err := store.Flag(ctx, "exercise", exID, flagTestUser(t, pool), &category, ""); err != nil {
			t.Fatalf("Flag: %v", err)
		}
	}
	if _, _, err := store.Flag(ctx, "exercise", otherID, flagTestUser(t, pool), &category, ""); err != nil {
		t.Fatalf("Flag other: %v", err)
	}

	n, err := store.ResolveAllForExercise(ctx, exID)
	if err != nil {
		t.Fatalf("ResolveAllForExercise: %v", err)
	}
	if n != 3 {
		t.Errorf("resolved %d, want 3", n)
	}
	if open, _ := store.ListOpenForExercise(ctx, exID); len(open) != 0 {
		t.Errorf("target exercise still has %d open flags", len(open))
	}
	if open, _ := store.ListOpenForExercise(ctx, otherID); len(open) != 1 {
		t.Errorf("other exercise has %d open flags, want 1", len(open))
	}
}

func openExerciseFlagListed(t *testing.T, store *db.CatalogFlagStore, exerciseID string) bool {
	t.Helper()
	flags, err := store.ListOpen(context.Background(), "exercise")
	if err != nil {
		t.Fatalf("ListOpen(exercise): %v", err)
	}
	for _, f := range flags {
		if f.ItemID == exerciseID {
			return true
		}
	}
	return false
}

// A flag whose exercise is in the trash has no admin page to open (the
// exercise endpoints 404), so it leaves the queue until the exercise is restored.
func TestCatalogFlagStore_ListOpen_HidesTrashedExercise(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	store := db.NewCatalogFlagStore(pool)
	exercises := db.NewExerciseStore(pool)

	exID := insertFlagTestExercise(t, pool, "Trashed Flag Ex CFSTORE", false)
	category := "wrong_name"
	if _, _, err := store.Flag(ctx, "exercise", exID, flagTestUser(t, pool), &category, ""); err != nil {
		t.Fatalf("Flag: %v", err)
	}
	if !openExerciseFlagListed(t, store, exID) {
		t.Fatal("flag on a live exercise is not listed")
	}

	if err := exercises.AdminSoftDelete(ctx, exID); err != nil {
		t.Fatalf("AdminSoftDelete: %v", err)
	}
	if openExerciseFlagListed(t, store, exID) {
		t.Error("flag on a trashed exercise is still listed")
	}
	if open, _ := store.ListOpenForExercise(ctx, exID); len(open) != 0 {
		t.Errorf("trashed exercise lists %d open flags, want 0", len(open))
	}

	if err := exercises.AdminRestore(ctx, exID); err != nil {
		t.Fatalf("AdminRestore: %v", err)
	}
	if !openExerciseFlagListed(t, store, exID) {
		t.Error("flag is not listed again after the exercise was restored")
	}
}

// Permanently deleting an exercise closes its open flags. They used to stay
// open and listed, pointing at a page that could only say "failed to load".
func TestExerciseStore_AdminDelete_ResolvesOpenFlags(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	store := db.NewCatalogFlagStore(pool)
	exercises := db.NewExerciseStore(pool)

	exID := insertFlagTestExercise(t, pool, "Deleted Flag Ex CFSTORE", false)
	adminID := flagTestUser(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM catalog_deletions WHERE entity_id=$1`, exID)
		pool.Exec(ctx, `DELETE FROM deleted_exercises WHERE exercise_id=$1`, exID)
	})
	category := "wrong_name"
	if _, _, err := store.Flag(ctx, "exercise", exID, flagTestUser(t, pool), &category, ""); err != nil {
		t.Fatalf("Flag: %v", err)
	}

	if err := exercises.AdminSoftDelete(ctx, exID); err != nil {
		t.Fatalf("AdminSoftDelete: %v", err)
	}
	preview, err := exercises.DeletePreview(ctx, exID)
	if err != nil {
		t.Fatalf("DeletePreview: %v", err)
	}
	if err := exercises.AdminDelete(ctx, exID, adminID, preview); err != nil {
		t.Fatalf("AdminDelete: %v", err)
	}

	var open int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM catalog_flags WHERE item_type='exercise' AND item_id=$1 AND status='open'`,
		exID,
	).Scan(&open); err != nil {
		t.Fatalf("count open flags: %v", err)
	}
	if open != 0 {
		t.Errorf("%d flags still open after the exercise was deleted, want 0", open)
	}
	if openExerciseFlagListed(t, store, exID) {
		t.Error("flag on a deleted exercise is still listed")
	}
}
