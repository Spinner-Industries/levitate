package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ADR 068 Task 1: aliases through the admin family PATCH, on the family and
// exercise reads, and from a family modify suggestion.

func aliasList(v any) []string {
	items, _ := v.([]any)
	out := []string{}
	for _, item := range items {
		s, _ := item.(string)
		out = append(out, s)
	}
	return out
}

func TestExerciseFamilies_AdminPatchAliases(t *testing.T) {
	f := setupFamilySlotFixture(t)
	x := f.familyID[:8]
	path := "/admin/exercise-families/" + f.familyID
	body := fmt.Sprintf(`{"aliases":["Stiff Leg %s","  DL   %s "]}`, x, x)

	if status, _ := f.do(t, "PATCH", path, "", body); status != http.StatusUnauthorized {
		t.Errorf("PATCH without token: got %d, want 401", status)
	}
	if status, _ := f.do(t, "PATCH", path, f.token, body); status != http.StatusForbidden {
		t.Errorf("PATCH as a user: got %d, want 403", status)
	}
	status, fam := f.do(t, "PATCH", path, f.adminToken, body)
	want := []string{"DL " + x, "Stiff Leg " + x}
	if status != http.StatusOK || !slices.Equal(aliasList(fam["aliases"]), want) {
		t.Fatalf("PATCH aliases: got %d %v, want 200 %v", status, fam["aliases"], want)
	}

	// add_aliases keeps the existing ones.
	status, fam = f.do(t, "PATCH", path, f.adminToken, fmt.Sprintf(`{"add_aliases":["d.l. %s","Conventional %s"]}`, x, x))
	want = []string{"Conventional " + x, "DL " + x, "Stiff Leg " + x}
	if status != http.StatusOK || !slices.Equal(aliasList(fam["aliases"]), want) {
		t.Fatalf("PATCH add_aliases: got %d %v, want 200 %v", status, fam["aliases"], want)
	}

	// Every read carries them.
	if status, got := f.do(t, "GET", "/exercise-families/"+f.familyID, f.token, ""); status != http.StatusOK || !slices.Equal(aliasList(got["aliases"]), want) {
		t.Errorf("GET family: got %d %v, want %v", status, got["aliases"], want)
	}
	if status, got := f.do(t, "GET", "/admin/exercises/"+f.barbellID, f.adminToken, ""); status != http.StatusOK || !slices.Equal(aliasList(got["aliases"]), want) {
		t.Errorf("GET admin exercise: got %d %v, want %v", status, got["aliases"], want)
	}
	for _, route := range []struct{ path, token string }{
		{"/exercises", f.token}, {"/exercise-families", f.token}, {"/admin/exercises?limit=500", f.adminToken},
	} {
		resp := doRequest(t, "GET", f.srvURL+"/levitate/v1"+route.path, route.token, "")
		var rows []map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&rows)
		resp.Body.Close()
		found := false
		for _, row := range rows {
			if row["id"] == f.barbellID || row["id"] == f.familyID {
				found = true
				if !slices.Equal(aliasList(row["aliases"]), want) {
					t.Errorf("GET %s aliases = %v, want %v", route.path, row["aliases"], want)
				}
			}
		}
		if resp.StatusCode != http.StatusOK || !found {
			t.Errorf("GET %s: got %d, family row found %v", route.path, resp.StatusCode, found)
		}
	}

	// The 409 names the other family, both ways round.
	status, conflict := f.do(t, "PATCH", "/admin/exercise-families/"+f.otherFamilyID, f.adminToken, fmt.Sprintf(`{"add_aliases":["dl %s"]}`, x))
	if status != http.StatusConflict || conflict["error"] != "alias_conflict" || conflict["family_id"] != f.familyID {
		t.Errorf("alias taken: got %d %v, want 409 naming %s", status, conflict, f.familyID)
	}
	status, conflict = f.do(t, "PATCH", "/admin/exercise-families/"+f.otherFamilyID, f.adminToken, fmt.Sprintf(`{"add_aliases":[%q]}`, strings.ToUpper(f.familyName)))
	if status != http.StatusConflict || conflict["family_id"] != f.familyID {
		t.Errorf("alias equal to a name: got %d %v, want 409 naming %s", status, conflict, f.familyID)
	}
	status, conflict = f.do(t, "PATCH", "/admin/exercise-families/"+f.otherFamilyID, f.adminToken, fmt.Sprintf(`{"name":"D.L. %s"}`, x))
	if status != http.StatusConflict || conflict["error"] != "alias_conflict" || conflict["family_id"] != f.familyID {
		t.Errorf("rename to an alias: got %d %v, want 409 naming %s", status, conflict, f.familyID)
	}
	status, conflict = f.do(t, "POST", "/admin/exercises", f.adminToken, fmt.Sprintf(
		`{"name":"Conventional %s","movement_id":%q,"movement_name":"Hinge","exercise_type":"set","resistance_type":"weight","weight_type":"barbell","is_bilateral":true}`,
		x, f.otherMovementID))
	if status != http.StatusConflict || conflict["family_id"] != f.familyID {
		t.Errorf("create named an alias: got %d %v, want 409 naming %s", status, conflict, f.familyID)
	}

	// Invalid aliases and private families.
	if status, _ := f.do(t, "PATCH", path, f.adminToken, fmt.Sprintf(`{"add_aliases":[%q]}`, strings.Repeat("a", 41))); status != http.StatusBadRequest {
		t.Errorf("41-character alias: got %d, want 400", status)
	}
	if status, _ := f.do(t, "PATCH", path, f.adminToken, fmt.Sprintf(`{"add_aliases":[%q]}`, f.familyName+".")); status != http.StatusBadRequest {
		t.Errorf("alias of its own name: got %d, want 400", status)
	}
	if status, _ := f.do(t, "PATCH", "/admin/exercise-families/"+f.theirFamilyID, f.adminToken, `{"add_aliases":["Mine"]}`); status != http.StatusUnprocessableEntity {
		t.Errorf("alias on a private family: got %d, want 422", status)
	}

	// aliases replaces the set.
	status, fam = f.do(t, "PATCH", path, f.adminToken, `{"aliases":[]}`)
	if status != http.StatusOK || len(aliasList(fam["aliases"])) != 0 {
		t.Errorf("clear aliases: got %d %v, want 200 []", status, fam["aliases"])
	}
}

func TestCatalogSuggestions_ApproveFamilyAddAliases(t *testing.T) {
	f := setupFamilySlotFixture(t)
	testutil.Truncate(t, f.pool, "catalog_suggestions")
	x := f.familyID[:8]
	if status, _ := f.do(t, "PATCH", "/admin/exercise-families/"+f.familyID, f.adminToken,
		fmt.Sprintf(`{"aliases":["DL %s"]}`, x)); status != http.StatusOK {
		t.Fatalf("seed alias: got %d", status)
	}
	suggestion := createCatalogSuggestion(t, f.srvURL, serviceAgentToken(t, f.pool), fmt.Sprintf(
		`{"entity_type":"family","operation":"modify","entity_id":%q,"payload":{"add_aliases":["Conventional %s"]},"rationale":"Other names.","confidence":"judgment"}`,
		f.familyID, x))

	status, approved := f.do(t, "PUT", "/admin/catalog-suggestions/"+suggestion["id"].(string)+"/approve", f.adminToken, "")
	if status != http.StatusOK || approved["status"] != "approved" {
		t.Fatalf("approve add_aliases: got %d %v, want 200 approved", status, approved)
	}
	var aliases []string
	if err := f.pool.QueryRow(context.Background(),
		`SELECT array_agg(alias ORDER BY alias) FROM exercise_family_aliases WHERE family_id = $1`, f.familyID).Scan(&aliases); err != nil {
		t.Fatal(err)
	}
	if want := []string{"Conventional " + x, "DL " + x}; !slices.Equal(aliases, want) {
		t.Errorf("aliases after approval = %v, want %v", aliases, want)
	}
}
