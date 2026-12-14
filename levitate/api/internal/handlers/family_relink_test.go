package handlers_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ADR 041 Task 1: a family modify suggestion relinks the family through the
// admin family PATCH when approved.

func TestCatalogSuggestions_ApproveFamilyRelink(t *testing.T) {
	f := setupFamilySlotFixture(t)
	testutil.Truncate(t, f.pool, "catalog_suggestions")
	serviceToken := serviceAgentToken(t, f.pool)
	relink := createCatalogSuggestion(t, f.srvURL, serviceToken, fmt.Sprintf(
		`{"entity_type":"family","operation":"modify","entity_id":%q,"payload":{"movement_id":%q},"rationale":"A deadlift is a hinge.","confidence":"judgment"}`,
		f.familyID, f.otherMovementID))
	empty := createCatalogSuggestion(t, f.srvURL, serviceToken, fmt.Sprintf(
		`{"entity_type":"family","operation":"modify","entity_id":%q,"payload":{},"rationale":"nothing","confidence":"judgment"}`,
		f.otherFamilyID))

	approve := func(s map[string]any, token string) (int, map[string]any) {
		return f.do(t, "PUT", "/admin/catalog-suggestions/"+s["id"].(string)+"/approve", token, "")
	}
	if status, _ := approve(relink, ""); status != http.StatusUnauthorized {
		t.Errorf("approve without token: got %d, want 401", status)
	}
	if status, _ := approve(empty, f.adminToken); status != http.StatusBadRequest {
		t.Errorf("approve empty family modify: got %d, want 400", status)
	}
	status, approved := approve(relink, f.adminToken)
	if status != http.StatusOK || approved["status"] != "approved" {
		t.Fatalf("approve family relink: got %d %v, want 200 approved", status, approved)
	}
	var movementID string
	if err := f.pool.QueryRow(context.Background(), `SELECT movement_id FROM exercise_families WHERE id = $1`, f.familyID).Scan(&movementID); err != nil {
		t.Fatal(err)
	}
	if movementID != f.otherMovementID {
		t.Errorf("family movement = %s, want %s", movementID, f.otherMovementID)
	}
	var moved int
	if err := f.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM exercises WHERE family_id = $1 AND movement_id <> $2`, f.familyID, f.otherMovementID).Scan(&moved); err != nil {
		t.Fatal(err)
	}
	if moved != 0 {
		t.Errorf("%d of the family's exercises stayed on the old movement", moved)
	}
}

func TestExerciseFamilies_AdminPatchMergesIntoSameNamedFamily(t *testing.T) {
	f := setupFamilySlotFixture(t)
	// The swing family moves first; a same-named family on the original
	// movement then follows it and merges.
	var swingName string
	if err := f.pool.QueryRow(context.Background(), `SELECT name FROM exercise_families WHERE id = $1`, f.otherFamilyID).Scan(&swingName); err != nil {
		t.Fatal(err)
	}
	if status, _ := f.do(t, "PATCH", "/admin/exercise-families/"+f.otherFamilyID, f.adminToken,
		fmt.Sprintf(`{"movement_id":%q}`, f.otherMovementID)); status != http.StatusOK {
		t.Fatalf("move swing family: got %d", status)
	}
	status, created := f.do(t, "POST", "/admin/exercises", f.adminToken, fmt.Sprintf(
		`{"name":%q,"movement_id":%q,"movement_name":"Hinge","exercise_type":"set","resistance_type":"weight","weight_type":"dumbbell","is_bilateral":true}`,
		swingName, f.movementID))
	if status != http.StatusCreated && status != http.StatusOK {
		t.Fatalf("create second swing: got %d %v", status, created)
	}
	secondFamily, _ := created["family_id"].(string)
	if secondFamily == "" || secondFamily == f.otherFamilyID {
		t.Fatalf("second swing family = %q, want a new family", secondFamily)
	}

	status, merged := f.do(t, "PATCH", "/admin/exercise-families/"+secondFamily, f.adminToken,
		fmt.Sprintf(`{"movement_id":%q}`, f.otherMovementID))
	if status != http.StatusOK {
		t.Fatalf("merging PATCH: got %d %v, want 200", status, merged)
	}
	if merged["id"] != f.otherFamilyID {
		t.Errorf("merging PATCH returned %v, want the survivor %s", merged["id"], f.otherFamilyID)
	}
	if versions, _ := merged["versions"].([]any); len(versions) != 2 {
		t.Errorf("survivor versions = %v, want both swings", merged["versions"])
	}
}
