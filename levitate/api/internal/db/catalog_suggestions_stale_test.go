package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// #3260: trashing or deleting a movement, exercise or family rejects the
// pending suggestions that target it, and approving one that still names a
// trashed or missing row is refused before anything is written.

type staleFixture struct {
	t       *testing.T
	ctx     context.Context
	pool    *pgxpool.Pool
	adminID string
	suffix  string
}

func newStaleFixture(t *testing.T) staleFixture {
	t.Helper()
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "catalog_suggestions")
	return staleFixture{t: t, ctx: context.Background(), pool: pool,
		adminID: testutil.UserWithProfile(t, pool, "admin"), suffix: uuid.NewString()[:8]}
}

func (f staleFixture) movement(name string) string {
	f.t.Helper()
	var id string
	if err := f.pool.QueryRow(f.ctx, `INSERT INTO movements (name) VALUES ($1) RETURNING id`, name+" "+f.suffix).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() {
		f.pool.Exec(f.ctx, `DELETE FROM exercises WHERE movement_id = $1`, id)
		f.pool.Exec(f.ctx, `DELETE FROM exercise_families WHERE movement_id = $1`, id)
		f.pool.Exec(f.ctx, `DELETE FROM movements WHERE id = $1`, id)
	})
	return id
}

func (f staleFixture) exercise(name, movementID string) string {
	f.t.Helper()
	var id string
	if err := f.pool.QueryRow(f.ctx,
		`INSERT INTO exercises (name, movement_id, movement_name, catalog_status) VALUES ($1, $2, 'x', 'approved') RETURNING id`,
		name+" "+f.suffix, movementID).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f staleFixture) suggestion(entityType, operation string, entityID *string, payload, status string) string {
	f.t.Helper()
	var id string
	if err := f.pool.QueryRow(f.ctx,
		`INSERT INTO catalog_suggestions (entity_type, operation, entity_id, payload, rationale, status)
		 VALUES ($1, $2, $3, $4, 'stale test', $5) RETURNING id`,
		entityType, operation, entityID, payload, status).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f staleFixture) expect(id, status, note string) {
	f.t.Helper()
	var gotStatus string
	var gotNote *string
	if err := f.pool.QueryRow(f.ctx, `SELECT status, review_note FROM catalog_suggestions WHERE id = $1`, id).Scan(&gotStatus, &gotNote); err != nil {
		f.t.Fatal(err)
	}
	if gotStatus != status || (note != "" && (gotNote == nil || *gotNote != note)) {
		f.t.Errorf("suggestion %s = %s %v, want %s %q", id, gotStatus, gotNote, status, note)
	}
}

func TestCatalogSuggestions_RejectedWhenMovementTrashed(t *testing.T) {
	f := newStaleFixture(t)
	movements := db.NewMovementStore(f.pool)
	lunge := f.movement("Lunge (Forward)")
	squat := f.movement("Squat")
	exerciseID := f.exercise("Split Squat", squat)

	relink := f.suggestion("exercise", "modify", &exerciseID, `{"movement_id":"`+lunge+`"}`, "pending")
	modify := f.suggestion("movement", "modify", &lunge, `{"notes":"x"}`, "pending")
	unrelated := f.suggestion("exercise", "modify", &exerciseID, `{"is_bilateral":true}`, "pending")
	decided := f.suggestion("movement", "modify", &lunge, `{"notes":"y"}`, "approved")

	if _, err := movements.SoftDelete(f.ctx, lunge); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}
	note := `Movement "Lunge (Forward) ` + f.suffix + `" was moved to the trash`
	f.expect(relink, "rejected", note)
	f.expect(modify, "rejected", note)
	f.expect(unrelated, "pending", "")
	f.expect(decided, "approved", "")

	// Restoring the movement does not bring them back.
	if _, err := movements.Restore(f.ctx, lunge); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	f.expect(relink, "rejected", note)
	f.expect(modify, "rejected", note)
}

func TestCatalogSuggestions_RejectedWhenExerciseTrashedAndDeleted(t *testing.T) {
	f := newStaleFixture(t)
	exercises := db.NewExerciseStore(f.pool)
	exerciseID := f.exercise("Goblet Squat", f.movement("Squat"))

	trashed := f.suggestion("exercise", "modify", &exerciseID, `{"is_bilateral":true}`, "pending")
	if err := exercises.AdminSoftDelete(f.ctx, exerciseID); err != nil {
		t.Fatalf("AdminSoftDelete: %v", err)
	}
	f.expect(trashed, "rejected", `Exercise "Goblet Squat `+f.suffix+`" was moved to the trash`)

	// One filed while it sat in the trash goes when it is deleted for good.
	late := f.suggestion("exercise", "approve", &exerciseID, `{}`, "pending")
	preview, err := exercises.DeletePreview(f.ctx, exerciseID)
	if err != nil {
		t.Fatal(err)
	}
	if err := exercises.AdminDelete(f.ctx, exerciseID, f.adminID, preview); err != nil {
		t.Fatalf("AdminDelete: %v", err)
	}
	f.expect(late, "rejected", `Exercise "Goblet Squat `+f.suffix+`" was deleted`)
}

func TestCatalogSuggestions_RejectedWhenMovementDeletedWithItsFamilies(t *testing.T) {
	f := newStaleFixture(t)
	movements := db.NewMovementStore(f.pool)
	hinge := f.movement("Hinge")
	var familyID string
	if err := f.pool.QueryRow(f.ctx,
		`INSERT INTO exercise_families (name, movement_id, is_custom, catalog_status) VALUES ($1, $2, false, 'approved') RETURNING id`,
		"Empty Hinge "+f.suffix, hinge).Scan(&familyID); err != nil {
		t.Fatal(err)
	}
	family := f.suggestion("family", "modify", &familyID, `{"notes":"x"}`, "pending")
	intoFamily := f.suggestion("exercise", "add", nil, `{"name":"New","family_id":"`+familyID+`"}`, "pending")
	movement := f.suggestion("movement", "modify", &hinge, `{"notes":"x"}`, "pending")

	preview, err := movements.DeletePreview(f.ctx, hinge)
	if err != nil {
		t.Fatal(err)
	}
	if err := movements.Delete(f.ctx, hinge, f.adminID, preview, nil); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	familyNote := `Family "Empty Hinge ` + f.suffix + `" was retired when movement "Hinge ` + f.suffix + `" was deleted`
	f.expect(family, "rejected", familyNote)
	f.expect(intoFamily, "rejected", familyNote)
	f.expect(movement, "rejected", `Movement "Hinge `+f.suffix+`" was deleted`)
}

func TestCatalogSuggestions_ApproveRefusesTrashedReference(t *testing.T) {
	f := newStaleFixture(t)
	store := db.NewCatalogSuggestionStore(f.pool)
	movements := db.NewMovementStore(f.pool)
	lunge := f.movement("Lunge (Forward)")
	exerciseID := f.exercise("Split Squat", f.movement("Squat"))
	if _, err := movements.SoftDelete(f.ctx, lunge); err != nil {
		t.Fatal(err)
	}
	gone := uuid.NewString()

	dispatched := 0
	dispatch := func(db.CatalogSuggestion) error { dispatched++; return nil }
	for _, c := range []struct {
		name, entityType, operation string
		entityID                    *string
		payload, message            string
	}{
		{"relink onto a trashed movement", "exercise", "modify", &exerciseID, `{"movement_id":"` + lunge + `"}`,
			`Movement "Lunge (Forward) ` + f.suffix + `" is in the trash`},
		{"modify a trashed movement", "movement", "modify", &lunge, `{"notes":"x"}`,
			`Movement "Lunge (Forward) ` + f.suffix + `" is in the trash`},
		{"modify a missing exercise", "exercise", "modify", &gone, `{"is_bilateral":true}`,
			"exercise " + gone + " no longer exists"},
		{"add into a missing family", "exercise", "add", nil, `{"name":"x","family_id":"` + gone + `"}`,
			"family " + gone + " no longer exists"},
	} {
		id := f.suggestion(c.entityType, c.operation, c.entityID, c.payload, "pending")
		_, err := store.Approve(f.ctx, id, f.adminID, nil, dispatch)
		var stale *db.StaleCatalogSuggestionError
		if !errors.As(err, &stale) || stale.Message != c.message {
			t.Errorf("%s: Approve err = %v, want %q", c.name, err, c.message)
		}
		f.expect(id, "pending", "")
	}
	if dispatched != 0 {
		t.Errorf("dispatched %d stale suggestions, want none", dispatched)
	}

	// Deleting a row already in the trash is what the suggestion asked for.
	del := f.suggestion("movement", "delete", &lunge, `{}`, "pending")
	if _, err := store.Approve(f.ctx, del, f.adminID, nil, dispatch); err != nil || dispatched != 1 {
		t.Errorf("approve delete of a trashed movement: err %v, dispatched %d; want it dispatched", err, dispatched)
	}
}
