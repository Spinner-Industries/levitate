package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// These tests share the seeded lookup tables with the rest of the suite, so
// they never truncate them: each inserts uniquely named rows and removes only
// those rows afterwards.

func referenceListAdmin(t *testing.T) (string, string, testutil.DBTX) {
	t.Helper()
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	return srv.URL + "/levitate/v1/admin/reference-lists", testutil.SignedToken(t, adminID, testSecret), pool
}

func insertReferenceRow(t *testing.T, db testutil.DBTX, query string, args ...any) string {
	t.Helper()
	var id string
	if err := db.QueryRow(context.Background(), query, args...).Scan(&id); err != nil {
		t.Fatalf("insert: %v", err)
	}
	return id
}

func cleanupRows(t *testing.T, db testutil.DBTX, table, column string, values ...string) {
	t.Helper()
	t.Cleanup(func() {
		for _, value := range values {
			db.Exec(context.Background(), `DELETE FROM `+table+` WHERE `+column+` = $1`, value) //nolint:errcheck
		}
	})
}

func decodeReferenceItems(t *testing.T, resp *http.Response) map[string]map[string]any {
	t.Helper()
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	byName := map[string]map[string]any{}
	for _, item := range items {
		byName[item["name"].(string)] = item
	}
	return byName
}

func TestReferenceLists_ListEquipmentIncludesInactiveAndUsage(t *testing.T) {
	base, token, db := referenceListAdmin(t)
	cleanupRows(t, db, "exercises", "name", "reflist-test-ring-row")
	cleanupRows(t, db, "equipment", "name", "reflist-test-rings", "reflist-test-retired")
	rings := insertReferenceRow(t, db, `INSERT INTO equipment (name, sort_order) VALUES ('reflist-test-rings', 991) RETURNING id`)
	insertReferenceRow(t, db, `INSERT INTO equipment (name, sort_order, is_active) VALUES ('reflist-test-retired', 992, false) RETURNING id`)
	insertReferenceRow(t, db, `INSERT INTO exercises (name, equipment_id) VALUES ('reflist-test-ring-row', $1) RETURNING id`, rings)

	resp := doRequest(t, "GET", base+"/equipment", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET equipment: got %d, want 200", resp.StatusCode)
	}
	items := decodeReferenceItems(t, resp)
	if got := items["reflist-test-rings"]["usage_count"]; got != float64(1) {
		t.Errorf("rings usage_count = %v, want 1", got)
	}
	retired, ok := items["reflist-test-retired"]
	if !ok {
		t.Fatal("inactive equipment missing from admin list")
	}
	if retired["is_active"] != false {
		t.Errorf("retired is_active = %v, want false", retired["is_active"])
	}
	if _, hasLabel := retired["label"]; hasLabel {
		t.Error("equipment has no label column; label should be omitted")
	}
}

func TestReferenceLists_CreateSportDefaultsAndDuplicate(t *testing.T) {
	base, token, db := referenceListAdmin(t)
	cleanupRows(t, db, "sports", "name", "reflist-test-sport")

	resp := doRequest(t, "POST", base+"/sports", token, `{"name":"reflist-test-sport"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST sports: got %d, want 201", resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["label"] != "reflist-test-sport" || item["is_active"] != true || item["sort_order"] == nil {
		t.Errorf("defaults not applied: %v", item)
	}

	dup := doRequest(t, "POST", base+"/sports", token, `{"name":"reflist-test-sport"}`)
	defer dup.Body.Close()
	if dup.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate POST: got %d, want 409", dup.StatusCode)
	}
}

func TestReferenceLists_DeleteRefusesEntryInUse(t *testing.T) {
	base, token, db := referenceListAdmin(t)
	cleanupRows(t, db, "exercises", "name", "reflist-test-box-jump")
	cleanupRows(t, db, "equipment", "name", "reflist-test-box", "reflist-test-unused")
	box := insertReferenceRow(t, db, `INSERT INTO equipment (name) VALUES ('reflist-test-box') RETURNING id`)
	unused := insertReferenceRow(t, db, `INSERT INTO equipment (name) VALUES ('reflist-test-unused') RETURNING id`)
	insertReferenceRow(t, db, `INSERT INTO exercises (name, equipment_id) VALUES ('reflist-test-box-jump', $1) RETURNING id`, box)

	inUse := doRequest(t, "DELETE", base+"/equipment/"+box, token, "")
	defer inUse.Body.Close()
	if inUse.StatusCode != http.StatusConflict {
		t.Fatalf("DELETE in-use equipment: got %d, want 409", inUse.StatusCode)
	}

	free := doRequest(t, "DELETE", base+"/equipment/"+unused, token, "")
	defer free.Body.Close()
	if free.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE unused equipment: got %d, want 204", free.StatusCode)
	}
}

func TestReferenceLists_RenameRefusedWhenReferencedByName(t *testing.T) {
	base, token, db := referenceListAdmin(t)
	cleanupRows(t, db, "exercises", "name", "reflist-test-sled-push")
	cleanupRows(t, db, "resistance_types", "name", "reflist-test-sled", "reflist-test-sled-renamed")
	id := insertReferenceRow(t, db, `INSERT INTO resistance_types (name, label) VALUES ('reflist-test-sled', 'Sled') RETURNING id`)
	insertReferenceRow(t, db, `INSERT INTO exercises (name, resistance_type) VALUES ('reflist-test-sled-push', 'reflist-test-sled') RETURNING id`)

	rename := doRequest(t, "PUT", base+"/resistance-types/"+id, token, `{"name":"reflist-test-sled-renamed"}`)
	defer rename.Body.Close()
	if rename.StatusCode != http.StatusConflict {
		t.Fatalf("rename in-use resistance type: got %d, want 409", rename.StatusCode)
	}

	relabel := doRequest(t, "PUT", base+"/resistance-types/"+id, token, `{"name":"reflist-test-sled","label":"Prowler sled","is_active":false}`)
	defer relabel.Body.Close()
	if relabel.StatusCode != http.StatusOK {
		t.Fatalf("relabel in-use resistance type: got %d, want 200", relabel.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(relabel.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["label"] != "Prowler sled" || item["is_active"] != false {
		t.Errorf("relabel not applied: %v", item)
	}
}

func TestReferenceLists_MuscleRenameAllowed(t *testing.T) {
	base, token, db := referenceListAdmin(t)
	cleanupRows(t, db, "muscles", "name", "reflist-test-muscle", "reflist-test-muscle-renamed")
	id := insertReferenceRow(t, db, `INSERT INTO muscles (name, body_region) VALUES ('reflist-test-muscle', 'neck') RETURNING id`)

	resp := doRequest(t, "PUT", base+"/muscles/"+id, token, `{"name":"reflist-test-muscle-renamed"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rename muscle: got %d, want 200", resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["name"] != "reflist-test-muscle-renamed" || item["body_region"] != "neck" {
		t.Errorf("rename: got name %v, body_region %v", item["name"], item["body_region"])
	}
	if _, hasSort := item["sort_order"]; hasSort {
		t.Error("muscles have no sort_order column; it should be omitted")
	}
}

func TestReferenceLists_MuscleBodyRegion(t *testing.T) {
	base, token, db := referenceListAdmin(t)
	cleanupRows(t, db, "muscles", "name", "reflist-test-region-muscle", "reflist-test-no-region")

	// A muscle needs a valid MuscleMap region on create.
	for _, body := range []string{
		`{"name":"reflist-test-no-region"}`,
		`{"name":"reflist-test-no-region","body_region":"lats"}`,
	} {
		resp := doRequest(t, "POST", base+"/muscles", token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("POST %s: got %d, want 400", body, resp.StatusCode)
		}
	}

	created := doRequest(t, "POST", base+"/muscles", token, `{"name":"reflist-test-region-muscle","body_region":"upperBack"}`)
	defer created.Body.Close()
	if created.StatusCode != http.StatusCreated {
		t.Fatalf("POST muscle with region: got %d, want 201", created.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(created.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["body_region"] != "upperBack" {
		t.Fatalf("created body_region = %v, want upperBack", item["body_region"])
	}
	id := item["id"].(string)

	bad := doRequest(t, "PUT", base+"/muscles/"+id, token, `{"name":"reflist-test-region-muscle","body_region":"wings"}`)
	bad.Body.Close()
	if bad.StatusCode != http.StatusBadRequest {
		t.Errorf("PUT unknown body_region: got %d, want 400", bad.StatusCode)
	}

	updated := doRequest(t, "PUT", base+"/muscles/"+id, token, `{"name":"reflist-test-region-muscle","body_region":"rhomboids"}`)
	defer updated.Body.Close()
	if updated.StatusCode != http.StatusOK {
		t.Fatalf("PUT body_region: got %d, want 200", updated.StatusCode)
	}
	if err := json.NewDecoder(updated.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["body_region"] != "rhomboids" {
		t.Errorf("updated body_region = %v, want rhomboids", item["body_region"])
	}

	list := doRequest(t, "GET", base+"/muscles", token, "")
	defer list.Body.Close()
	if got := decodeReferenceItems(t, list)["reflist-test-region-muscle"]; got == nil || got["body_region"] != "rhomboids" {
		t.Errorf("listed muscle = %v, want body_region rhomboids", got)
	}

	equipment := doRequest(t, "GET", base+"/equipment", token, "")
	defer equipment.Body.Close()
	for name, row := range decodeReferenceItems(t, equipment) {
		if _, has := row["body_region"]; has {
			t.Errorf("equipment %q carries body_region; only muscles have one", name)
		}
	}
}

func TestReferenceLists_UnknownListAndMissingRow(t *testing.T) {
	base, token, _ := referenceListAdmin(t)

	unknown := doRequest(t, "GET", base+"/gyms", token, "")
	defer unknown.Body.Close()
	if unknown.StatusCode != http.StatusNotFound {
		t.Fatalf("GET unknown list: got %d, want 404", unknown.StatusCode)
	}

	missing := doRequest(t, "PUT", base+"/equipment/not-a-uuid", token, `{"name":"x"}`)
	defer missing.Body.Close()
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT malformed id: got %d, want 404", missing.StatusCode)
	}
}

func TestReferenceLists_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")
	token := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "pro"), testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/reference-lists/equipment", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET as non-admin: got %d, want 403", resp.StatusCode)
	}
}
