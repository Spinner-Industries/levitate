package db_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// ADR 068 Task 1: aliases on catalog exercise families, one exercise per name
// or alias.

func TestAliasKey(t *testing.T) {
	for _, s := range []string{"RDL", "rdl", "R.D.L.", " r-d l "} {
		if got := db.AliasKey(s); got != "rdl" {
			t.Errorf("AliasKey(%q) = %q, want rdl", s, got)
		}
	}
	if got := db.AliasKey("Romanian Deadlift (21s)"); got != "romaniandeadlift21s" {
		t.Errorf("AliasKey = %q, want romaniandeadlift21s", got)
	}
}

func (f *familyFixture) setAliases(t *testing.T, familyID string, aliases ...string) db.ExerciseFamily {
	t.Helper()
	fam, err := f.families.AdminUpdate(f.ctx, familyID, f.adminID, db.ExerciseFamilyUpdate{Aliases: &aliases})
	if err != nil {
		t.Fatalf("set aliases %v: %v", aliases, err)
	}
	return fam
}

func assertAliasConflict(t *testing.T, what string, err error, wantFamilyID string) {
	t.Helper()
	var conflict *db.FamilyAliasConflictError
	if !errors.As(err, &conflict) || conflict.FamilyID != wantFamilyID {
		t.Errorf("%s: err = %v, want an alias conflict naming %s", what, err, wantFamilyID)
	}
}

func TestExerciseFamilyStore_Aliases(t *testing.T) {
	f := newFamilyFixture(t)
	x := f.suffix
	rdl := f.catalog(t, "Family Romanian Deadlift "+x, &f.movementID, "barbell")
	rdlID := *rdl.FamilyID
	swing := f.catalog(t, "Family Swing "+x, &f.movementID, "kettlebell")
	swingID := *swing.FamilyID

	// Trimmed, single-spaced, sorted; a repeated key is kept once.
	fam := f.setAliases(t, rdlID, "  Stiff   Leg "+x+" ", "RDL "+x, "R.D.L. "+x)
	if want := []string{"RDL " + x, "Stiff Leg " + x}; !slices.Equal(fam.Aliases, want) {
		t.Errorf("aliases = %v, want %v", fam.Aliases, want)
	}
	got, err := f.families.Get(f.ctx, rdlID, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Aliases, fam.Aliases) {
		t.Errorf("Get aliases = %v, want %v", got.Aliases, fam.Aliases)
	}
	ex, err := f.exercises.GetByID(f.ctx, rdl.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ex.Aliases, fam.Aliases) {
		t.Errorf("exercise aliases = %v, want the family's %v", ex.Aliases, fam.Aliases)
	}
	if ex, err := f.exercises.GetByID(f.ctx, swing.ID); err != nil || ex.Aliases == nil || len(ex.Aliases) != 0 {
		t.Errorf("exercise without aliases = %v (%v), want []", ex.Aliases, err)
	}

	// add_aliases keeps what is there; a key it already has is no change.
	fam, err = f.families.AdminUpdate(f.ctx, rdlID, f.adminID, db.ExerciseFamilyUpdate{
		AddAliases: []string{"r.d.l. " + x, "Romanian " + x},
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"RDL " + x, "Romanian " + x, "Stiff Leg " + x}; !slices.Equal(fam.Aliases, want) {
		t.Errorf("after add_aliases = %v, want %v", fam.Aliases, want)
	}

	// Rule 2 and 3: length, content, and the family's own name.
	for _, bad := range []string{" ", "...", strings.Repeat("a", 41), "family romanian-deadlift " + x} {
		_, err := f.families.AdminUpdate(f.ctx, rdlID, f.adminID, db.ExerciseFamilyUpdate{AddAliases: []string{bad}})
		var invalid *db.InvalidAliasError
		if !errors.As(err, &invalid) {
			t.Errorf("alias %q: err = %v, want InvalidAliasError", bad, err)
		}
	}
	if _, err := f.families.AdminUpdate(f.ctx, rdlID, f.adminID, db.ExerciseFamilyUpdate{AddAliases: []string{strings.Repeat("a", 40-len(x)) + x}}); err != nil {
		t.Errorf("40-character alias: %v", err)
	}

	// Rule 1: only catalog families.
	private := f.mine(t, f.userID, "Family Private Hinge "+x, &f.movementID, "barbell")
	if _, err := f.families.AdminUpdate(f.ctx, *private.FamilyID, f.adminID, db.ExerciseFamilyUpdate{AddAliases: []string{"PH " + x}}); !errors.Is(err, db.ErrAliasNotCatalog) {
		t.Errorf("private family alias err = %v, want ErrAliasNotCatalog", err)
	}

	// Rule 4: another family's alias or name, whatever the punctuation.
	_, err = f.families.AdminUpdate(f.ctx, swingID, f.adminID, db.ExerciseFamilyUpdate{AddAliases: []string{"rdl " + x}})
	assertAliasConflict(t, "another family's alias", err, rdlID)
	_, err = f.families.AdminUpdate(f.ctx, swingID, f.adminID, db.ExerciseFamilyUpdate{AddAliases: []string{"FAMILY ROMANIAN-DEADLIFT " + x}})
	assertAliasConflict(t, "another family's name", err, rdlID)
	if fam, _ := f.families.Get(f.ctx, swingID, f.userID); len(fam.Aliases) != 0 {
		t.Errorf("refused aliases were written: %v", fam.Aliases)
	}

	// Rule 5: a catalog family named like another family's alias, by
	// rename, create or approval.
	_, err = f.families.AdminUpdate(f.ctx, swingID, f.adminID, db.ExerciseFamilyUpdate{Name: str("R.D.L. " + x)})
	assertAliasConflict(t, "rename to an alias", err, rdlID)
	_, err = f.exercises.AdminCreate(f.ctx, f.adminID, "Stiff-Leg "+x, &f.movement2, "Hinge", "set",
		nil, nil, str("weight"), str("barbell"), nil, nil, nil, "bilateral", nil, nil, nil, "", nil, "approved", nil)
	assertAliasConflict(t, "create named an alias", err, rdlID)
	submitted := f.mine(t, f.userID, "Romanian "+x, &f.movement2, "barbell")
	if _, err := f.exercises.SubmitMine(f.ctx, submitted.ID, f.userID); err != nil {
		t.Fatal(err)
	}
	_, err = f.exercises.AdminApprove(f.ctx, submitted.ID)
	assertAliasConflict(t, "approve named an alias", err, rdlID)

	// Renamed to one of its own aliases, the alias becomes the name.
	fam, err = f.families.AdminUpdate(f.ctx, rdlID, f.adminID, db.ExerciseFamilyUpdate{Name: str("Romanian " + x)})
	if err != nil {
		t.Fatalf("rename to own alias: %v", err)
	}
	if slices.Contains(fam.Aliases, "Romanian "+x) {
		t.Errorf("aliases after renaming to one = %v, want it dropped", fam.Aliases)
	}

	// Replacing with none clears them.
	if fam := f.setAliases(t, rdlID); len(fam.Aliases) != 0 {
		t.Errorf("aliases after clearing = %v, want none", fam.Aliases)
	}
}

func TestExerciseFamilyStore_AliasesSurviveMergeAndSoftDelete(t *testing.T) {
	f := newFamilyFixture(t)
	x := f.suffix
	name := "Family Good Morning " + x
	survivor := *f.catalog(t, name, &f.movement2, "barbell").FamilyID
	merged := *f.catalog(t, name, &f.movementID, "dumbbell").FamilyID
	f.setAliases(t, survivor, "GM "+x)
	f.setAliases(t, merged, "Hinge Bow "+x)

	fam, err := f.families.AdminUpdate(f.ctx, merged, f.adminID, db.ExerciseFamilyUpdate{MovementID: &f.movement2})
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if fam.ID != survivor {
		t.Fatalf("merge returned %s, want the survivor %s", fam.ID, survivor)
	}
	if want := []string{"GM " + x, "Hinge Bow " + x}; !slices.Equal(fam.Aliases, want) {
		t.Errorf("survivor aliases = %v, want %v", fam.Aliases, want)
	}

	// A soft-deleted family keeps its aliases, and their keys stay taken.
	gone := *f.catalog(t, "Family Gone "+x, &f.movementID, "barbell").FamilyID
	f.setAliases(t, gone, "Old Name "+x)
	if _, err := f.pool.Exec(f.ctx, `UPDATE exercise_families SET deleted_at = now() WHERE id = $1`, gone); err != nil {
		t.Fatal(err)
	}
	var kept int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM exercise_family_aliases WHERE family_id = $1`, gone).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if kept != 1 {
		t.Errorf("soft-deleted family has %d aliases, want 1", kept)
	}
	_, err = f.families.AdminUpdate(f.ctx, survivor, f.adminID, db.ExerciseFamilyUpdate{AddAliases: []string{"old name " + x}})
	assertAliasConflict(t, "a soft-deleted family's alias", err, gone)
}
