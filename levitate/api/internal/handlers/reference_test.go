package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"io"
	"strings"
)

// ─── insert helpers ──────────────────────────────────────────────────────────

func insertResistanceType(t *testing.T, db testutil.DBTX, name, label string) string {
	t.Helper()
	var id string
	err := db.QueryRow(context.Background(),
		`INSERT INTO resistance_types (name, label, sort_order) VALUES ($1, $2, 99) RETURNING id`,
		name, label,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insertResistanceType: %v", err)
	}
	return id
}

func insertWeightType(t *testing.T, db testutil.DBTX, name, label string) string {
	t.Helper()
	var id string
	err := db.QueryRow(context.Background(),
		`INSERT INTO weight_types (name, label, sort_order) VALUES ($1, $2, 99) RETURNING id`,
		name, label,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insertWeightType: %v", err)
	}
	return id
}

func insertPrivateBandType(t *testing.T, db testutil.DBTX, userID string) string {
	t.Helper()
	var id string
	err := db.QueryRow(context.Background(),
		`INSERT INTO band_types (company, color, resistance_level, is_custom, catalog_status, created_by)
		 VALUES ('TestCo', 'blue', 'medium', true, 'private', $1) RETURNING id`,
		userID,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insertPrivateBandType: %v", err)
	}
	return id
}

func insertPrivateMachineType(t *testing.T, db testutil.DBTX, userID string) string {
	t.Helper()
	var id string
	err := db.QueryRow(context.Background(),
		`INSERT INTO machine_types (name, is_custom, catalog_status, created_by)
		 VALUES ('TestMachine', true, 'private', $1) RETURNING id`,
		userID,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insertPrivateMachineType: %v", err)
	}
	return id
}

// ─── GET /resistance-types ───────────────────────────────────────────────────

func TestResistanceTypes_List(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "resistance_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	insertResistanceType(t, pool, "ref_test_machine", "Machine")

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/resistance-types", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /resistance-types: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) < 1 {
		t.Errorf("expected at least 1 resistance type, got %d", len(items))
	}
}

func TestResistanceTypes_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/resistance-types", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /resistance-types (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── POST /admin/resistance-types ────────────────────────────────────────────

func TestResistanceTypes_AdminCreate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "resistance_types", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/resistance-types", token,
		`{"name":"ref_test_cable","label":"Cable","sort_order":1}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/resistance-types: got %d, want 201", resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["name"] != "ref_test_cable" {
		t.Errorf("name: got %v, want ref_test_cable", item["name"])
	}
}

func TestResistanceTypes_AdminCreate_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/resistance-types", token,
		`{"name":"ref_test_cable","label":"Cable","sort_order":1}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST /admin/resistance-types (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestResistanceTypes_AdminCreate_MissingFields(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/resistance-types", token,
		`{"sort_order":1}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /admin/resistance-types (missing fields): got %d, want 400", resp.StatusCode)
	}
}

// ─── PUT /admin/resistance-types/{id} ────────────────────────────────────────

func TestResistanceTypes_AdminUpdate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "resistance_types", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	id := insertResistanceType(t, pool, "ref_old_rt", "Old RT")

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/resistance-types/"+id, token,
		`{"name":"ref_new_rt","label":"New RT","sort_order":2}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/resistance-types/%s: got %d, want 200", id, resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["name"] != "ref_new_rt" {
		t.Errorf("name: got %v, want ref_new_rt", item["name"])
	}
}

func TestResistanceTypes_AdminUpdate_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/resistance-types/00000000-0000-0000-0000-000000000000",
		token, `{"name":"x","label":"X","sort_order":0}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/resistance-types/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

// ─── DELETE /admin/resistance-types/{id} ─────────────────────────────────────

func TestResistanceTypes_AdminDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "resistance_types", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	id := insertResistanceType(t, pool, "ref_del_rt", "Delete RT")

	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/resistance-types/"+id, token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /admin/resistance-types/%s: got %d, want 204", id, resp.StatusCode)
	}
}

func TestResistanceTypes_AdminDelete_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/admin/resistance-types/00000000-0000-0000-0000-000000000000",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("DELETE /admin/resistance-types/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

// ─── GET /weight-types ───────────────────────────────────────────────────────

func TestWeightTypes_List(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "weight_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	insertWeightType(t, pool, "ref_test_barbell", "Barbell")

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/weight-types", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /weight-types: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) < 1 {
		t.Errorf("expected at least 1 weight type, got %d", len(items))
	}
}

func TestWeightTypes_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/weight-types", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /weight-types (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── GET /admin/weight-types ─────────────────────────────────────────────────

func TestWeightTypes_AdminList(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "weight_types", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	insertWeightType(t, pool, "ref_test_dumbbell", "Dumbbell")

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/weight-types", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/weight-types: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) < 1 {
		t.Errorf("expected at least 1 weight type, got %d", len(items))
	}
}

func TestWeightTypes_AdminList_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/weight-types", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET /admin/weight-types (non-admin): got %d, want 403", resp.StatusCode)
	}
}

// ─── POST /admin/weight-types ────────────────────────────────────────────────

func TestWeightTypes_AdminCreate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "weight_types", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/weight-types", token,
		`{"name":"ref_test_kettlebell","label":"Kettlebell","sort_order":3}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/weight-types: got %d, want 201", resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["name"] != "ref_test_kettlebell" {
		t.Errorf("name: got %v, want ref_test_kettlebell", item["name"])
	}
}

func TestWeightTypes_AdminCreate_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/weight-types", token,
		`{"name":"ref_test_kettlebell","label":"Kettlebell","sort_order":3}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST /admin/weight-types (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestWeightTypes_AdminCreate_MissingFields(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/weight-types", token,
		`{"sort_order":1}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /admin/weight-types (missing fields): got %d, want 400", resp.StatusCode)
	}
}

// ─── PUT /admin/weight-types/{id} ────────────────────────────────────────────

func TestWeightTypes_AdminUpdate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "weight_types", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	id := insertWeightType(t, pool, "ref_old_wt", "Old WT")

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/weight-types/"+id, token,
		`{"name":"ref_new_wt","label":"New WT","sort_order":5}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/weight-types/%s: got %d, want 200", id, resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["name"] != "ref_new_wt" {
		t.Errorf("name: got %v, want ref_new_wt", item["name"])
	}
}

func TestWeightTypes_AdminUpdate_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/weight-types/00000000-0000-0000-0000-000000000000",
		token, `{"name":"x","label":"X","sort_order":0}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/weight-types/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

// ─── DELETE /admin/weight-types/{id} ─────────────────────────────────────────

func TestWeightTypes_AdminDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "weight_types", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	id := insertWeightType(t, pool, "ref_del_wt", "Delete WT")

	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/weight-types/"+id, token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /admin/weight-types/%s: got %d, want 204", id, resp.StatusCode)
	}
}

func TestWeightTypes_AdminDelete_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/admin/weight-types/00000000-0000-0000-0000-000000000000",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("DELETE /admin/weight-types/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

// ─── GET /sports ─────────────────────────────────────────────────────────────

func TestSports_List(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/sports", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /sports: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
}

func TestSports_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/sports", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /sports (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── GET /band-types ─────────────────────────────────────────────────────────

func TestBandTypes_List(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "band_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/band-types", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /band-types: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
}

func TestBandTypes_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/band-types", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /band-types (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── GET /my-band-types ──────────────────────────────────────────────────────

func TestBandTypes_MyList(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "band_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	insertPrivateBandType(t, pool, userID)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-band-types", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /my-band-types: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) != 1 {
		t.Errorf("expected 1 band type, got %d", len(items))
	}
}

func TestBandTypes_MyList_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-band-types", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /my-band-types (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── POST /my-band-types ─────────────────────────────────────────────────────

func TestBandTypes_MyCreate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "band_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-band-types", token,
		`{"company":"MyCo","color":"red","resistance_level":"light"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-band-types: got %d, want 201", resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["company"] != "MyCo" {
		t.Errorf("company: got %v, want MyCo", item["company"])
	}
	if item["catalog_status"] != "private" {
		t.Errorf("catalog_status: got %v, want private", item["catalog_status"])
	}
}

func TestBandTypes_MyCreate_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-band-types", "",
		`{"company":"MyCo","color":"red","resistance_level":"light"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /my-band-types (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── PUT /my-band-types/{id} ─────────────────────────────────────────────────

func TestBandTypes_MyUpdate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "band_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	id := insertPrivateBandType(t, pool, userID)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-band-types/"+id, token,
		`{"company":"UpdatedCo","color":"green","resistance_level":"heavy"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /my-band-types/%s: got %d, want 200", id, resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["company"] != "UpdatedCo" {
		t.Errorf("company: got %v, want UpdatedCo", item["company"])
	}
}

func TestBandTypes_MyUpdate_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/my-band-types/00000000-0000-0000-0000-000000000000", "",
		`{"company":"X","color":"red","resistance_level":"light"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /my-band-types/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── PUT /my-band-types/{id}/submit ──────────────────────────────────────────

func TestBandTypes_MySubmit(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "band_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	id := insertPrivateBandType(t, pool, userID)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-band-types/"+id+"/submit", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /my-band-types/%s/submit: got %d, want 200", id, resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["catalog_status"] != "pending" {
		t.Errorf("catalog_status: got %v, want pending", item["catalog_status"])
	}
}

func TestBandTypes_MySubmit_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/my-band-types/00000000-0000-0000-0000-000000000000/submit", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /my-band-types/{id}/submit (no token): got %d, want 401", resp.StatusCode)
	}
}

// Another user's private band type is neither submitted nor shown to them.
func TestBandTypes_MySubmit_OtherUsersItem(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "band_types", "user_profiles", "users")

	ownerID := testutil.User(t, pool)
	otherToken := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	id := insertPrivateBandType(t, pool, ownerID)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-band-types/"+id+"/submit", otherToken, "")
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT /my-band-types/%s/submit as another user: got %d, want 404", id, resp.StatusCode)
	}
	if strings.Contains(string(body), id) {
		t.Errorf("the response names the other user's item: %s", body)
	}
	var status string
	if err := pool.QueryRow(context.Background(),
		`SELECT catalog_status FROM band_types WHERE id=$1`, id).Scan(&status); err != nil {
		t.Fatalf("read status: %v", err)
	}
	if status != "private" {
		t.Errorf("catalog_status: got %q, want private", status)
	}
}

// ─── DELETE /my-band-types/{id} ──────────────────────────────────────────────

func TestBandTypes_MyDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "band_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	id := insertPrivateBandType(t, pool, userID)

	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/my-band-types/"+id, token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /my-band-types/%s: got %d, want 204", id, resp.StatusCode)
	}
}

func TestBandTypes_MyDelete_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/my-band-types/00000000-0000-0000-0000-000000000000", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE /my-band-types/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── Admin band-types (forbidden for non-admin) ───────────────────────────────

func TestBandTypes_AdminList_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/band-types", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET /admin/band-types (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestBandTypes_AdminCreate_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/band-types", token,
		`{"company":"X","color":"red","resistance_level":"light"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST /admin/band-types (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestBandTypes_AdminUpdate_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/band-types/00000000-0000-0000-0000-000000000000",
		token, `{"company":"X","color":"red","resistance_level":"light"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/band-types/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestBandTypes_AdminDelete_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/admin/band-types/00000000-0000-0000-0000-000000000000",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("DELETE /admin/band-types/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

// ─── GET /machine-types ──────────────────────────────────────────────────────

func TestMachineTypes_List(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "machine_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/machine-types", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /machine-types: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
}

func TestMachineTypes_List_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/machine-types", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /machine-types (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── GET /my-machine-types ───────────────────────────────────────────────────

func TestMachineTypes_MyList(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "machine_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	insertPrivateMachineType(t, pool, userID)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-machine-types", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /my-machine-types: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(items) != 1 {
		t.Errorf("expected 1 machine type, got %d", len(items))
	}
}

func TestMachineTypes_MyList_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-machine-types", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /my-machine-types (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── POST /my-machine-types ──────────────────────────────────────────────────

func TestMachineTypes_MyCreate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "machine_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-machine-types", token,
		`{"name":"My Treadmill"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-machine-types: got %d, want 201", resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["name"] != "My Treadmill" {
		t.Errorf("name: got %v, want My Treadmill", item["name"])
	}
	if item["catalog_status"] != "private" {
		t.Errorf("catalog_status: got %v, want private", item["catalog_status"])
	}
}

func TestMachineTypes_MyCreate_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-machine-types", "",
		`{"name":"My Treadmill"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /my-machine-types (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── PUT /my-machine-types/{id} ──────────────────────────────────────────────

func TestMachineTypes_MyUpdate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "machine_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	id := insertPrivateMachineType(t, pool, userID)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-machine-types/"+id, token,
		`{"name":"Updated Machine"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /my-machine-types/%s: got %d, want 200", id, resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["name"] != "Updated Machine" {
		t.Errorf("name: got %v, want Updated Machine", item["name"])
	}
}

func TestMachineTypes_MyUpdate_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/my-machine-types/00000000-0000-0000-0000-000000000000", "",
		`{"name":"X"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /my-machine-types/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── PUT /my-machine-types/{id}/submit ───────────────────────────────────────

func TestMachineTypes_MySubmit(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "machine_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	id := insertPrivateMachineType(t, pool, userID)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-machine-types/"+id+"/submit", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /my-machine-types/%s/submit: got %d, want 200", id, resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["catalog_status"] != "pending" {
		t.Errorf("catalog_status: got %v, want pending", item["catalog_status"])
	}
}

func TestMachineTypes_MySubmit_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/my-machine-types/00000000-0000-0000-0000-000000000000/submit", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /my-machine-types/{id}/submit (no token): got %d, want 401", resp.StatusCode)
	}
}

// Another user's private machine type is neither submitted nor shown to them.
func TestMachineTypes_MySubmit_OtherUsersItem(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "machine_types", "user_profiles", "users")

	ownerID := testutil.User(t, pool)
	otherToken := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	id := insertPrivateMachineType(t, pool, ownerID)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-machine-types/"+id+"/submit", otherToken, "")
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT /my-machine-types/%s/submit as another user: got %d, want 404", id, resp.StatusCode)
	}
	if strings.Contains(string(body), id) {
		t.Errorf("the response names the other user's item: %s", body)
	}
	var status string
	if err := pool.QueryRow(context.Background(),
		`SELECT catalog_status FROM machine_types WHERE id=$1`, id).Scan(&status); err != nil {
		t.Fatalf("read status: %v", err)
	}
	if status != "private" {
		t.Errorf("catalog_status: got %q, want private", status)
	}
}

// ─── DELETE /my-machine-types/{id} ───────────────────────────────────────────

func TestMachineTypes_MyDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "machine_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	id := insertPrivateMachineType(t, pool, userID)

	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/my-machine-types/"+id, token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /my-machine-types/%s: got %d, want 204", id, resp.StatusCode)
	}
}

func TestMachineTypes_MyDelete_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/my-machine-types/00000000-0000-0000-0000-000000000000", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE /my-machine-types/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── Admin machine-types (forbidden for non-admin) ────────────────────────────

func TestMachineTypes_AdminList_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/machine-types", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET /admin/machine-types (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestMachineTypes_AdminCreate_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/machine-types", token,
		`{"name":"Test Machine"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST /admin/machine-types (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestMachineTypes_AdminUpdate_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/machine-types/00000000-0000-0000-0000-000000000000",
		token, `{"name":"X"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/machine-types/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestMachineTypes_AdminDelete_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/admin/machine-types/00000000-0000-0000-0000-000000000000",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("DELETE /admin/machine-types/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

// ─── band-type validation ─────────────────────────────────────────────────────

func TestBandTypes_MyCreate_MissingFields(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-band-types", token,
		`{"color":"red","resistance_level":"light"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /my-band-types (missing company): got %d, want 400", resp.StatusCode)
	}
}

func TestBandTypes_MyUpdate_MissingFields(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "band_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	id := insertPrivateBandType(t, pool, userID)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-band-types/"+id, token,
		`{"color":"green","resistance_level":"heavy"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT /my-band-types/%s (missing company): got %d, want 400", id, resp.StatusCode)
	}
}

// ─── machine-type validation ──────────────────────────────────────────────────

func TestMachineTypes_MyCreate_MissingName(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-machine-types", token, `{}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /my-machine-types (missing name): got %d, want 400", resp.StatusCode)
	}
}

func TestMachineTypes_MyUpdate_MissingName(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "machine_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	id := insertPrivateMachineType(t, pool, userID)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-machine-types/"+id, token, `{}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT /my-machine-types/%s (missing name): got %d, want 400", id, resp.StatusCode)
	}
}

// ─── GET /admin/machine-types ────────────────────────────────────────────────

func TestMachineTypes_AdminList(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "machine_types", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/machine-types", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/machine-types: got %d, want 200", resp.StatusCode)
	}
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
}

// ─── POST /admin/machine-types ───────────────────────────────────────────────

func TestMachineTypes_AdminCreate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "machine_types", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	body := `{"name":"Rogue Echo Bike","brand":"Rogue","base_weight_kg":32,"image_url":"https://example.com/echo-bike.jpg","machine_category":"cardio","notes":"Air assault bike"}`
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/machine-types", token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/machine-types: got %d, want 201", resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["name"] != "Rogue Echo Bike" {
		t.Errorf("name: got %v, want Rogue Echo Bike", item["name"])
	}
	if item["machine_category"] != "cardio" {
		t.Errorf("machine_category: got %v, want cardio", item["machine_category"])
	}
	if item["image_url"] != "https://example.com/echo-bike.jpg" {
		t.Errorf("image_url: got %v, want raw admin URL", item["image_url"])
	}
}

func TestMachineTypes_AdminCreate_WithStats(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "machine_types", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	body := `{"name":"Rogue Monster Lat Pulldown","brand":"Rogue","machine_category":"cable","weight_stack_kg":91,"min_weight_kg":5,"max_weight_kg":91,"weight_increment_kg":4.5}`
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/machine-types", token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/machine-types (with stats): got %d, want 201", resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["weight_stack_kg"] == nil {
		t.Errorf("weight_stack_kg: expected non-nil")
	}
	if item["machine_category"] != "cable" {
		t.Errorf("machine_category: got %v, want cable", item["machine_category"])
	}
}

func TestMachineTypes_AdminCreate_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/machine-types", "",
		`{"name":"Test Machine"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /admin/machine-types (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestMachineTypes_AdminCreate_MissingName(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/machine-types", token, `{}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /admin/machine-types (missing name): got %d, want 400", resp.StatusCode)
	}
}

// ─── PUT /admin/machine-types/{id} ───────────────────────────────────────────

func TestMachineTypes_AdminUpdate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "machine_types", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	userID := testutil.User(t, pool)
	id := insertPrivateMachineType(t, pool, userID)

	body := `{"name":"Updated Machine","brand":"Life Fitness","machine_category":"selectorized","weight_stack_kg":100,"min_weight_kg":5,"max_weight_kg":100,"weight_increment_kg":5}`
	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/machine-types/"+id, token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/machine-types/%s: got %d, want 200", id, resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["name"] != "Updated Machine" {
		t.Errorf("name: got %v, want Updated Machine", item["name"])
	}
	if item["machine_category"] != "selectorized" {
		t.Errorf("machine_category: got %v, want selectorized", item["machine_category"])
	}
}

func TestMachineTypes_AdminUpdate_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/machine-types/00000000-0000-0000-0000-000000000000",
		"", `{"name":"X"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /admin/machine-types/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── DELETE /admin/machine-types/{id} ────────────────────────────────────────

func TestMachineTypes_AdminDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "machine_types", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	userID := testutil.User(t, pool)
	id := insertPrivateMachineType(t, pool, userID)

	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/machine-types/"+id, token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /admin/machine-types/%s: got %d, want 204", id, resp.StatusCode)
	}
}

func TestMachineTypes_AdminDelete_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/admin/machine-types/00000000-0000-0000-0000-000000000000", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE /admin/machine-types/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

// ─── machine-type stats fields (user create/update) ──────────────────────────

func TestMachineTypes_MyCreate_WithStats(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "machine_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	body := `{"name":"My Cable Machine","machine_category":"cable","weight_stack_kg":80,"min_weight_kg":5,"max_weight_kg":80,"weight_increment_kg":2.5}`
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-machine-types", token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-machine-types (with stats): got %d, want 201", resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["machine_category"] != "cable" {
		t.Errorf("machine_category: got %v, want cable", item["machine_category"])
	}
	if item["weight_stack_kg"] == nil {
		t.Errorf("weight_stack_kg: expected non-nil")
	}
}

func TestMachineTypes_MyUpdate_WithStats(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "machine_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	id := insertPrivateMachineType(t, pool, userID)

	body := `{"name":"Updated Cable Machine","machine_category":"selectorized","weight_stack_kg":120,"min_weight_kg":10,"max_weight_kg":120,"weight_increment_kg":5}`
	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-machine-types/"+id, token, body)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /my-machine-types/%s (with stats): got %d, want 200", id, resp.StatusCode)
	}
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if item["machine_category"] != "selectorized" {
		t.Errorf("machine_category: got %v, want selectorized", item["machine_category"])
	}
}

// ─── unknown ids ─────────────────────────────────────────────────────────────

func TestReferenceTypes_UnknownID_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "band_types", "user_profiles", "users")

	token := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret)
	othersBand := insertPrivateBandType(t, pool, testutil.User(t, pool))
	const unknown = "00000000-0000-0000-0000-000000000000"

	for _, tc := range []struct{ method, path, body string }{
		{"PUT", "/admin/band-types/" + unknown + "/soft-delete", ""},
		{"PUT", "/admin/machine-types/" + unknown + "/soft-delete", ""},
		{"DELETE", "/my-band-types/" + unknown, ""},
		{"DELETE", "/my-band-types/" + othersBand, ""},
		{"PUT", "/admin/resistance-types/" + unknown, `{"name":"x","label":"X"}`},
		{"DELETE", "/admin/resistance-types/" + unknown, ""},
		{"PUT", "/admin/weight-types/" + unknown, `{"name":"x","label":"X"}`},
		{"DELETE", "/admin/weight-types/" + unknown, ""},
	} {
		resp := doRequest(t, tc.method, srv.URL+"/levitate/v1"+tc.path, token, tc.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s %s: got %d, want 404", tc.method, tc.path, resp.StatusCode)
		}
	}
}
