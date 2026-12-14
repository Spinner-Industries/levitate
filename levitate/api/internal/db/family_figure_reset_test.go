package db_test

import (
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// #3261: renaming or moving a catalog family whose figure had a verdict puts
// it back in the figure pass's queue — generated, with its figure reviews
// cleared — unless it has a pose of its own; an edit that changes neither
// leaves it alone.
func TestExerciseFamilyStore_RenameOrRelinkResetsFigureVerdict(t *testing.T) {
	f := newFamilyFixture(t)
	family := func(name string) string {
		t.Helper()
		return *f.catalog(t, name+" "+f.suffix, &f.movementID, "barbell").FamilyID
	}
	verdict := func(id, status string, ownPose bool) {
		t.Helper()
		pose := []byte(nil)
		if ownPose {
			pose = testPoseJSON(t, nil)
		}
		if _, err := f.pool.Exec(f.ctx, `UPDATE exercise_families SET pose = $2, pose_status = $3 WHERE id = $1`, id, pose, status); err != nil {
			t.Fatal(err)
		}
		if _, err := f.pool.Exec(f.ctx,
			`INSERT INTO catalog_reviews (entity_type, entity_id, model, outcome) VALUES ('family_figure', $1, 'm', 'fits'), ('family', $1, 'm', 'no_change')`, id); err != nil {
			t.Fatal(err)
		}
	}
	check := func(what, id, wantStatus string, wantFigureReviews int) {
		t.Helper()
		var status string
		var figureReviews, aliasReviews int
		if err := f.pool.QueryRow(f.ctx, `
			SELECT pose_status,
			       (SELECT count(*) FROM catalog_reviews WHERE entity_type = 'family_figure' AND entity_id = f.id),
			       (SELECT count(*) FROM catalog_reviews WHERE entity_type = 'family' AND entity_id = f.id)
			FROM exercise_families f WHERE id = $1`, id).Scan(&status, &figureReviews, &aliasReviews); err != nil {
			t.Fatal(err)
		}
		if status != wantStatus || figureReviews != wantFigureReviews || aliasReviews != 1 {
			t.Errorf("%s: status %s, %d figure reviews, %d alias reviews; want %s, %d, 1",
				what, status, figureReviews, aliasReviews, wantStatus, wantFigureReviews)
		}
	}

	renamed := family("Figure Rename")
	verdict(renamed, "reviewed", false)
	name := "Figure Renamed " + f.suffix
	if _, err := f.families.AdminUpdate(f.ctx, renamed, f.adminID, db.ExerciseFamilyUpdate{Name: &name}); err != nil {
		t.Fatalf("rename: %v", err)
	}
	check("renamed inheriting family", renamed, "generated", 0)

	moved := family("Figure Move")
	verdict(moved, "none", false)
	if _, err := f.families.AdminUpdate(f.ctx, moved, f.adminID, db.ExerciseFamilyUpdate{MovementID: &f.movement2}); err != nil {
		t.Fatalf("relink: %v", err)
	}
	check("moved no-figure family", moved, "generated", 0)

	own := family("Figure Own")
	verdict(own, "reviewed", true)
	ownName := "Figure Own Renamed " + f.suffix
	if _, err := f.families.AdminUpdate(f.ctx, own, f.adminID, db.ExerciseFamilyUpdate{Name: &ownName}); err != nil {
		t.Fatalf("rename own: %v", err)
	}
	check("renamed family with its own pose", own, "reviewed", 0)

	kept := family("Figure Kept")
	verdict(kept, "reviewed", false)
	notes := "Brace."
	if _, err := f.families.AdminUpdate(f.ctx, kept, f.adminID, db.ExerciseFamilyUpdate{Notes: &notes}); err != nil {
		t.Fatalf("notes: %v", err)
	}
	check("family whose notes changed", kept, "reviewed", 1)
}

// A movement deleted with its families reassigned to another moves them too:
// a reviewed family with no pose of its own was judged against the deleted
// movement's figure, so it returns to generated with its figure reviews
// cleared, and its exercises show no figure until it is judged again.
func TestMovementStore_DeleteReassignResetsMovedFamilyFigure(t *testing.T) {
	f := newFamilyFixture(t)
	movements := db.NewMovementStore(f.pool)
	barbell := f.catalog(t, "Figure Reassign "+f.suffix, &f.movementID, "barbell")
	familyID := *barbell.FamilyID
	if _, err := f.pool.Exec(f.ctx, `UPDATE movements SET pose = $2 WHERE id = ANY($1)`,
		[]string{f.movementID, f.movement2}, testPoseJSON(t, nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE exercise_families SET pose = NULL, pose_status = 'reviewed' WHERE id = $1`, familyID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx,
		`INSERT INTO catalog_reviews (entity_type, entity_id, model, outcome) VALUES ('family_figure', $1, 'm', 'fits')`, familyID); err != nil {
		t.Fatal(err)
	}

	preview, err := movements.DeletePreview(f.ctx, f.movementID)
	if err != nil {
		t.Fatal(err)
	}
	if err := movements.Delete(f.ctx, f.movementID, f.adminID, preview, &db.MovementDeleteResolution{ReassignTo: &f.movement2}); err != nil {
		t.Fatalf("Delete with reassign: %v", err)
	}

	var movementID, status string
	var figureReviews int
	if err := f.pool.QueryRow(f.ctx, `
		SELECT movement_id, pose_status,
		       (SELECT count(*) FROM catalog_reviews WHERE entity_type = 'family_figure' AND entity_id = f.id)
		FROM exercise_families f WHERE id = $1`, familyID).Scan(&movementID, &status, &figureReviews); err != nil {
		t.Fatal(err)
	}
	if movementID != f.movement2 || status != "generated" || figureReviews != 0 {
		t.Errorf("moved family: movement %s, status %s, %d figure reviews; want %s, generated, 0",
			movementID, status, figureReviews, f.movement2)
	}
	ex, err := f.exercises.GetByID(f.ctx, barbell.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ex.Pose != nil || ex.PoseSource != nil {
		t.Errorf("moved family's exercise pose = %+v source %v, want none", ex.Pose, ex.PoseSource)
	}
}
