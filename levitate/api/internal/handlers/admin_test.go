package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ─── test helpers ─────────────────────────────────────────────────────────────

func insertAdminPendingMovement(t *testing.T, db testutil.DBTX, name, slug string) string {
	t.Helper()
	var id string
	err := db.QueryRow(context.Background(),
		`INSERT INTO movements (name, catalog_status, slug, is_custom)
		 VALUES ($1, 'pending', $2, true) RETURNING id`,
		name, slug,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insertAdminPendingMovement(%q): %v", name, err)
	}
	return id
}

func insertAdminPendingMovementWithCreator(t *testing.T, db testutil.DBTX, name, slug, creatorID string) string {
	t.Helper()
	var id string
	err := db.QueryRow(context.Background(),
		`INSERT INTO movements (name, catalog_status, slug, is_custom, created_by)
		 VALUES ($1, 'pending', $2, true, $3) RETURNING id`,
		name, slug, creatorID,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insertAdminPendingMovementWithCreator(%q): %v", name, err)
	}
	return id
}

func insertAdminPendingBandType(t *testing.T, db testutil.DBTX, userID string) string {
	t.Helper()
	var id string
	err := db.QueryRow(context.Background(),
		`INSERT INTO band_types (company, color, resistance_level, is_custom, catalog_status, created_by)
		 VALUES ('AdminTestCo', 'green', 'heavy', true, 'pending', $1) RETURNING id`,
		userID,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insertAdminPendingBandType: %v", err)
	}
	return id
}

func insertAdminPendingMachineType(t *testing.T, db testutil.DBTX, userID string) string {
	t.Helper()
	var id string
	err := db.QueryRow(context.Background(),
		`INSERT INTO machine_types (name, is_custom, catalog_status, created_by)
		 VALUES ('AdminTestMachine', true, 'pending', $1) RETURNING id`,
		userID,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insertAdminPendingMachineType: %v", err)
	}
	return id
}

func insertAdminOpenFlag(t *testing.T, db testutil.DBTX, itemType, itemID, userID string) string {
	t.Helper()
	var id string
	err := db.QueryRow(context.Background(),
		`INSERT INTO catalog_flags (item_type, item_id, flagged_by, reason)
		 VALUES ($1, $2, $3, 'Test flag reason') RETURNING id`,
		itemType, itemID, userID,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insertAdminOpenFlag: %v", err)
	}
	return id
}

func insertAdminPendingExercise(t *testing.T, db testutil.DBTX, name string) string {
	t.Helper()
	var id string
	err := db.QueryRow(context.Background(),
		`INSERT INTO exercises (name, movement_name, exercise_type, catalog_status, is_custom)
		 VALUES ($1, '', 'set', 'pending', true) RETURNING id`,
		name,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insertAdminPendingExercise(%q): %v", name, err)
	}
	return id
}

// ─── ListCatalogSubmissions ───────────────────────────────────────────────────

func TestAdmin_ListCatalogSubmissions_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-submissions", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /admin/catalog-submissions (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestAdmin_ListCatalogSubmissions_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-submissions", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET /admin/catalog-submissions (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestAdmin_ListCatalogSubmissions(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_flags", "movement_muscles", "movements", "band_types", "machine_types", "gyms", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	userID := testutil.User(t, pool)
	insertAdminPendingMovement(t, pool, "Test Catalog Submission XQZT", "test-catalog-submission-xqzt")
	insertAdminPendingBandType(t, pool, userID)
	insertAdminPendingMachineType(t, pool, userID)
	if _, err := pool.Exec(context.Background(), `INSERT INTO gyms(name,catalog_status,created_by) VALUES('Pending Gym','pending',$1)`, userID); err != nil { t.Fatal(err) }

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-submissions", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/catalog-submissions: got %d, want 200", resp.StatusCode)
	}
	var body struct {
		Movements    []map[string]any `json:"movements"`
		BandTypes    []map[string]any `json:"band_types"`
		MachineTypes []map[string]any `json:"machine_types"`
		Gyms         []map[string]any `json:"gyms"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Movements) != 1 {
		t.Errorf("movements: got %d, want 1", len(body.Movements))
	}
	if len(body.BandTypes) != 1 {
		t.Errorf("band_types: got %d, want 1", len(body.BandTypes))
	}
	if len(body.MachineTypes) != 1 {
		t.Errorf("machine_types: got %d, want 1", len(body.MachineTypes))
	}
	if len(body.Gyms) != 1 { t.Errorf("gyms: got %d, want 1",len(body.Gyms)) }
}

// ─── ApproveMovement ─────────────────────────────────────────────────────────

func TestAdmin_ApproveMovement_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/movements/00000000-0000-0000-0000-000000000000/approve",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /admin/movements/{id}/approve (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestAdmin_ApproveMovement_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/movements/00000000-0000-0000-0000-000000000000/approve",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/movements/{id}/approve (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestAdmin_ApproveMovement(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	id := insertAdminPendingMovement(t, pool, "Test Approve Movement XQZT", "test-approve-movement-xqzt")

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/movements/"+id+"/approve",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/movements/%s/approve: got %d, want 200", id, resp.StatusCode)
	}
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if m["catalog_status"] != "approved" {
		t.Errorf("catalog_status: got %v, want approved", m["catalog_status"])
	}
	if m["is_custom"] != false {
		t.Errorf("is_custom: got %v, want false", m["is_custom"])
	}
}

// ─── RejectMovement ──────────────────────────────────────────────────────────

func TestAdmin_RejectMovement_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/movements/00000000-0000-0000-0000-000000000000/reject",
		"", `{"note":"spam"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /admin/movements/{id}/reject (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestAdmin_RejectMovement_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/movements/00000000-0000-0000-0000-000000000000/reject",
		token, `{"note":"spam"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/movements/{id}/reject (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestAdmin_RejectMovement(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	id := insertAdminPendingMovement(t, pool, "Test Reject Movement XQZT", "test-reject-movement-xqzt")

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/movements/"+id+"/reject",
		token, `{"note":"does not meet standards"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/movements/%s/reject: got %d, want 200", id, resp.StatusCode)
	}
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if m["catalog_status"] != "rejected" {
		t.Errorf("catalog_status: got %v, want rejected", m["catalog_status"])
	}
	if m["catalog_note"] != "does not meet standards" {
		t.Errorf("catalog_note: got %v, want 'does not meet standards'", m["catalog_note"])
	}
}

// ─── ApproveBandType ─────────────────────────────────────────────────────────

func TestAdmin_ApproveBandType_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/band-types/00000000-0000-0000-0000-000000000000/approve",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /admin/band-types/{id}/approve (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestAdmin_ApproveBandType_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/band-types/00000000-0000-0000-0000-000000000000/approve",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/band-types/{id}/approve (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestAdmin_ApproveBandType(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "band_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	id := insertAdminPendingBandType(t, pool, userID)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/band-types/"+id+"/approve",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/band-types/%s/approve: got %d, want 200", id, resp.StatusCode)
	}
	var b map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&b); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if b["catalog_status"] != "approved" {
		t.Errorf("catalog_status: got %v, want approved", b["catalog_status"])
	}
	if b["is_custom"] != false {
		t.Errorf("is_custom: got %v, want false", b["is_custom"])
	}
}

// ─── RejectBandType ──────────────────────────────────────────────────────────

func TestAdmin_RejectBandType_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/band-types/00000000-0000-0000-0000-000000000000/reject",
		"", `{"note":"bad"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /admin/band-types/{id}/reject (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestAdmin_RejectBandType_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/band-types/00000000-0000-0000-0000-000000000000/reject",
		token, `{"note":"bad"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/band-types/{id}/reject (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestAdmin_RejectBandType(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "band_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	id := insertAdminPendingBandType(t, pool, userID)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/band-types/"+id+"/reject",
		token, `{"note":"not suitable"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/band-types/%s/reject: got %d, want 200", id, resp.StatusCode)
	}
	var b map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&b); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if b["catalog_status"] != "rejected" {
		t.Errorf("catalog_status: got %v, want rejected", b["catalog_status"])
	}
}

// ─── ApproveMachineType ──────────────────────────────────────────────────────

func TestAdmin_ApproveMachineType_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/machine-types/00000000-0000-0000-0000-000000000000/approve",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /admin/machine-types/{id}/approve (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestAdmin_ApproveMachineType_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/machine-types/00000000-0000-0000-0000-000000000000/approve",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/machine-types/{id}/approve (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestAdmin_ApproveMachineType(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "machine_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	id := insertAdminPendingMachineType(t, pool, userID)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/machine-types/"+id+"/approve",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/machine-types/%s/approve: got %d, want 200", id, resp.StatusCode)
	}
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if m["catalog_status"] != "approved" {
		t.Errorf("catalog_status: got %v, want approved", m["catalog_status"])
	}
	if m["is_custom"] != false {
		t.Errorf("is_custom: got %v, want false", m["is_custom"])
	}
}

// ─── RejectMachineType ───────────────────────────────────────────────────────

func TestAdmin_RejectMachineType_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/machine-types/00000000-0000-0000-0000-000000000000/reject",
		"", `{"note":"bad"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /admin/machine-types/{id}/reject (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestAdmin_RejectMachineType_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/machine-types/00000000-0000-0000-0000-000000000000/reject",
		token, `{"note":"bad"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/machine-types/{id}/reject (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestAdmin_RejectMachineType(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "machine_types", "user_profiles", "users")

	userID := testutil.User(t, pool)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	id := insertAdminPendingMachineType(t, pool, userID)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/machine-types/"+id+"/reject",
		token, `{"note":"not suitable"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/machine-types/%s/reject: got %d, want 200", id, resp.StatusCode)
	}
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if m["catalog_status"] != "rejected" {
		t.Errorf("catalog_status: got %v, want rejected", m["catalog_status"])
	}
}

// ─── ListCatalogFlags ────────────────────────────────────────────────────────

func TestAdmin_ListCatalogFlags_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-flags", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /admin/catalog-flags (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestAdmin_ListCatalogFlags_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-flags", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET /admin/catalog-flags (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestAdmin_ListCatalogFlags_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_flags", "movement_muscles", "movements", "band_types", "machine_types", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-flags", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/catalog-flags: got %d, want 200", resp.StatusCode)
	}
	var flags []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&flags); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(flags) != 0 {
		t.Errorf("expected empty flags list, got %d", len(flags))
	}
}

func TestAdmin_ListCatalogFlags(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_flags", "movement_muscles", "movements", "band_types", "machine_types", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	userID := testutil.UserWithProfile(t, pool, "basic")

	mvID := insertAdminPendingMovement(t, pool, "Test Flag Movement XQZT", "test-flag-movement-xqzt")
	insertAdminOpenFlag(t, pool, "movement", mvID, userID)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-flags", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/catalog-flags: got %d, want 200", resp.StatusCode)
	}
	var flags []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&flags); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(flags) < 1 {
		t.Errorf("expected at least 1 open flag, got %d", len(flags))
	}
	if flags[0]["item_type"] != "movement" {
		t.Errorf("item_type: got %v, want movement", flags[0]["item_type"])
	}
}

// ─── ResolveCatalogFlag ──────────────────────────────────────────────────────

func TestAdmin_ResolveCatalogFlag_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/catalog-flags/00000000-0000-0000-0000-000000000000",
		"", `{"action":"none"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /admin/catalog-flags/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestAdmin_ResolveCatalogFlag_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/catalog-flags/00000000-0000-0000-0000-000000000000",
		token, `{"action":"none"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/catalog-flags/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestAdmin_ResolveCatalogFlag_InvalidAction(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/catalog-flags/00000000-0000-0000-0000-000000000000",
		token, `{"action":"invalid"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT /admin/catalog-flags/{id} (invalid action): got %d, want 400", resp.StatusCode)
	}
}

func TestAdmin_ResolveCatalogFlag(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_flags", "movement_muscles", "movements", "band_types", "machine_types", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	userID := testutil.UserWithProfile(t, pool, "basic")

	mvID := insertAdminPendingMovement(t, pool, "Test Resolve Flag Movement XQZT", "test-resolve-flag-movement-xqzt")
	flagID := insertAdminOpenFlag(t, pool, "movement", mvID, userID)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/catalog-flags/"+flagID,
		token, `{"action":"none"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/catalog-flags/%s: got %d, want 200", flagID, resp.StatusCode)
	}
	var f map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&f); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if f["status"] != "resolved" {
		t.Errorf("status: got %v, want resolved", f["status"])
	}
}

// ─── ApproveExercise ─────────────────────────────────────────────────────────

func TestAdmin_ApproveExercise_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000/approve",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /admin/exercises/{id}/approve (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestAdmin_ApproveExercise_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000/approve",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/exercises/{id}/approve (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestAdmin_ApproveExercise(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	// Insert an approved movement to link to the exercise (ApproveExercise requires movement_id).
	var movementID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO movements (name, catalog_status, slug, is_custom)
		 VALUES ('Approve Exercise Test Move XQZT', 'approved', 'approve-exercise-test-move-xqzt', false)
		 RETURNING id`,
	).Scan(&movementID); err != nil {
		t.Fatalf("insert movement: %v", err)
	}

	var id string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO exercises (name, movement_name, exercise_type, catalog_status, is_custom, movement_id)
		 VALUES ('Test Approve Exercise XQZT', '', 'set', 'pending', true, $1) RETURNING id`,
		movementID,
	).Scan(&id); err != nil {
		t.Fatalf("insert exercise: %v", err)
	}

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/exercises/"+id+"/approve",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/exercises/%s/approve: got %d, want 200", id, resp.StatusCode)
	}
	var e map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&e); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if e["catalog_status"] != "approved" {
		t.Errorf("catalog_status: got %v, want approved", e["catalog_status"])
	}
	if e["is_custom"] != false {
		t.Errorf("is_custom: got %v, want false", e["is_custom"])
	}
}

// ─── RejectExercise ──────────────────────────────────────────────────────────

func TestAdmin_RejectExercise_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000/reject",
		"", `{"catalog_note":"spam"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /admin/exercises/{id}/reject (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestAdmin_RejectExercise_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000/reject",
		token, `{"catalog_note":"spam"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/exercises/{id}/reject (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestAdmin_RejectExercise(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "exercises", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	id := insertAdminPendingExercise(t, pool, "Test Reject Exercise XQZT")

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/exercises/"+id+"/reject",
		token, `{"catalog_note":"does not meet standards"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/exercises/%s/reject: got %d, want 200", id, resp.StatusCode)
	}
	var e map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&e); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if e["catalog_status"] != "rejected" {
		t.Errorf("catalog_status: got %v, want rejected", e["catalog_status"])
	}
	if e["catalog_note"] != "does not meet standards" {
		t.Errorf("catalog_note: got %v, want 'does not meet standards'", e["catalog_note"])
	}
}

func TestAdmin_ApproveExercise_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000/approve",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT /admin/exercises/nonexistent/approve: got %d, want 404", resp.StatusCode)
	}
}

func TestAdmin_RejectExercise_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000/reject",
		token, `{"catalog_note":"spam"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT /admin/exercises/nonexistent/reject: got %d, want 404", resp.StatusCode)
	}
}

// ─── ApproveWorkout ──────────────────────────────────────────────────────────

func insertAdminPendingWorkout(t *testing.T, db testutil.DBTX, userID, name string) string {
	t.Helper()
	var id string
	err := db.QueryRow(context.Background(),
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission, catalog_status)
		 VALUES ($1, 'professional', $2, 'full', 'pending') RETURNING id`,
		name, userID,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insertAdminPendingWorkout(%q): %v", name, err)
	}
	return id
}

func TestAdmin_ApproveWorkout_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/workouts/00000000-0000-0000-0000-000000000000/approve",
		"", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /admin/workouts/{id}/approve (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestAdmin_ApproveWorkout_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/workouts/00000000-0000-0000-0000-000000000000/approve",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/workouts/{id}/approve (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestAdmin_ApproveWorkout(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	id := insertAdminPendingWorkout(t, pool, adminID, "Test Approve Workout XQZT")

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/workouts/"+id+"/approve",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/workouts/%s/approve: got %d, want 200", id, resp.StatusCode)
	}
	var w map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&w); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if w["catalog_status"] != "approved" {
		t.Errorf("catalog_status: got %v, want approved", w["catalog_status"])
	}
}

func TestAdmin_ApproveWorkout_DuplicateCatalogName(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	firstID := insertAdminPendingWorkout(t, pool, adminID, "Duplicate Approve Workout XQZT")
	secondID := insertAdminPendingWorkout(t, pool, adminID, "duplicate approve workout xqzt")

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/workouts/"+firstID+"/approve", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("approve first: got %d, want 200", resp.StatusCode)
	}
	resp = doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/workouts/"+secondID+"/approve", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("approve second with the same name: got %d, want 409", resp.StatusCode)
	}
}

// ─── RejectWorkout ───────────────────────────────────────────────────────────

func TestAdmin_RejectWorkout_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/workouts/00000000-0000-0000-0000-000000000000/reject",
		"", `{"catalog_note":"spam"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /admin/workouts/{id}/reject (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestAdmin_RejectWorkout_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/workouts/00000000-0000-0000-0000-000000000000/reject",
		token, `{"catalog_note":"spam"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/workouts/{id}/reject (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestAdmin_RejectWorkout(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	id := insertAdminPendingWorkout(t, pool, adminID, "Test Reject Workout XQZT")

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/workouts/"+id+"/reject",
		token, `{"catalog_note":"does not meet standards"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/workouts/%s/reject: got %d, want 200", id, resp.StatusCode)
	}
	var w map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&w); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if w["catalog_status"] != "rejected" {
		t.Errorf("catalog_status: got %v, want rejected", w["catalog_status"])
	}
	if w["catalog_note"] != "does not meet standards" {
		t.Errorf("catalog_note: got %v, want 'does not meet standards'", w["catalog_note"])
	}
}

func TestAdmin_ApproveWorkout_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/workouts/00000000-0000-0000-0000-000000000000/approve",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT /admin/workouts/nonexistent/approve: got %d, want 404", resp.StatusCode)
	}
}

func TestAdmin_RejectWorkout_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/workouts/00000000-0000-0000-0000-000000000000/reject",
		token, `{"catalog_note":"spam"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT /admin/workouts/nonexistent/reject: got %d, want 404", resp.StatusCode)
	}
}

// ─── AdminUpdate Workout ─────────────────────────────────────────────────────

func TestAdmin_AdminUpdateWorkout_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/workouts/00000000-0000-0000-0000-000000000000",
		"", `{"notes":"test"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /admin/workouts/{id} (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestAdmin_AdminUpdateWorkout_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/workouts/00000000-0000-0000-0000-000000000000",
		token, `{"notes":"test"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/workouts/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestAdmin_AdminUpdateWorkout(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workout_exercises", "workout_supersets", "workouts", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	id := insertAdminPendingWorkout(t, pool, adminID, "Test AdminUpdate Workout XQZT")

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/workouts/"+id,
		token, `{"notes":"Full-body circuit targeting major muscle groups."}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/workouts/%s: got %d, want 200", id, resp.StatusCode)
	}
	var w map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&w); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if w["notes"] != "Full-body circuit targeting major muscle groups." {
		t.Errorf("notes: got %v, want 'Full-body circuit targeting major muscle groups.'", w["notes"])
	}
	if _, exists := w["difficulty"]; exists {
		t.Error("difficulty should not be returned for catalog workouts")
	}
	if w["catalog_status"] != "pending" {
		t.Errorf("catalog_status: got %v, want pending (AdminUpdate must not change status)", w["catalog_status"])
	}
}

func TestAdmin_AdminUpdateWorkout_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/workouts/00000000-0000-0000-0000-000000000000",
		token, `{"notes":"irrelevant"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT /admin/workouts/nonexistent: got %d, want 404", resp.StatusCode)
	}
}

func TestAdmin_ResolveCatalogFlag_Remove(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_flags", "movement_muscles", "movements", "band_types", "machine_types", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	userID := testutil.UserWithProfile(t, pool, "basic")

	mvID := insertAdminPendingMovement(t, pool, "Test Remove Flag Movement XQZT", "test-remove-flag-movement-xqzt")
	flagID := insertAdminOpenFlag(t, pool, "movement", mvID, userID)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/catalog-flags/"+flagID,
		token, `{"action":"remove"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/catalog-flags/%s (action=remove): got %d, want 200", flagID, resp.StatusCode)
	}
	var f map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&f); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if f["status"] != "resolved" {
		t.Errorf("status: got %v, want resolved", f["status"])
	}
}

// ─── Exercise catalog flags ──────────────────────────────────────────────────

func insertAdminExerciseFlag(t *testing.T, db testutil.DBTX, exerciseID, userID, category string) string {
	t.Helper()
	var id string
	if err := db.QueryRow(context.Background(),
		`INSERT INTO catalog_flags (item_type, item_id, flagged_by, category)
		 VALUES ('exercise', $1, $2, $3) RETURNING id`,
		exerciseID, userID, category,
	).Scan(&id); err != nil {
		t.Fatalf("insertAdminExerciseFlag: %v", err)
	}
	return id
}

func decodeAdminFlags(t *testing.T, resp *http.Response) []map[string]any {
	t.Helper()
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s %s: got %d, want 200", resp.Request.Method, resp.Request.URL.Path, resp.StatusCode)
	}
	var flags []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&flags); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return flags
}

func TestAdmin_ListCatalogFlags_ExerciseFilter(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_flags", "exercises", "movement_muscles", "movements", "band_types", "machine_types", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	user1 := testutil.UserWithProfile(t, pool, "basic")
	user2 := testutil.UserWithProfile(t, pool, "basic")

	mvID := insertAdminPendingMovement(t, pool, "Test Filter Flag Movement XQZT", "test-filter-flag-movement-xqzt")
	insertAdminOpenFlag(t, pool, "movement", mvID, user1)
	exID := insertCatalogFlagExercise(t, pool, "Admin Filter Ex EXFLAGQZ", "admin-filter-ex-exflagqz", "", false)
	insertAdminExerciseFlag(t, pool, exID, user1, "wrong_video")
	insertAdminExerciseFlag(t, pool, exID, user2, "wrong_muscles")

	flags := decodeAdminFlags(t, doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-flags", token, ""))
	if len(flags) != 1 || flags[0]["item_type"] != "movement" {
		t.Fatalf("default list: got %v, want only the movement flag", flags)
	}
	if _, ok := flags[0]["category"]; ok {
		t.Errorf("movement flag carries category: %v", flags[0])
	}

	flags = decodeAdminFlags(t, doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-flags?item_type=exercise", token, ""))
	if len(flags) != 2 {
		t.Fatalf("?item_type=exercise: got %d flags, want 2", len(flags))
	}
	categories := map[any]bool{}
	for _, f := range flags {
		categories[f["category"]] = true
		if f["item_type"] != "exercise" || f["item_name"] != "Admin Filter Ex EXFLAGQZ" ||
			f["movement_name"] != "Admin Filter Ex EXFLAGQZ Movement" ||
			f["resistance_type"] != "weight" || f["weight_type"] != "dumbbell" ||
			f["open_flag_count"] != float64(2) {
			t.Errorf("exercise flag row: %v", f)
		}
	}
	if !categories["wrong_video"] || !categories["wrong_muscles"] {
		t.Errorf("categories: got %v", categories)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-flags?item_type=workout", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("?item_type=workout: got %d, want 400", resp.StatusCode)
	}
}

func TestAdmin_ResolveCatalogFlag_Exercise(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_flags", "exercises", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	userID := testutil.UserWithProfile(t, pool, "basic")
	exID := insertCatalogFlagExercise(t, pool, "Admin Resolve Ex EXFLAGQZ", "admin-resolve-ex-exflagqz", "", false)
	flagID := insertAdminExerciseFlag(t, pool, exID, userID, "wrong_video")

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/catalog-flags/"+flagID, token, `{"action":"remove"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("remove on exercise flag: got %d, want 400", resp.StatusCode)
	}
	var isCustom bool
	if err := pool.QueryRow(context.Background(), `SELECT is_custom FROM exercises WHERE id=$1`, exID).Scan(&isCustom); err != nil {
		t.Fatalf("query: %v", err)
	}
	if isCustom {
		t.Error("remove flipped is_custom on a catalog exercise")
	}

	resp = doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/catalog-flags/"+flagID, token, `{"action":"edit"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("edit on exercise flag: got %d, want 200", resp.StatusCode)
	}
	var f map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&f); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if f["status"] != "resolved" {
		t.Errorf("status: got %v, want resolved", f["status"])
	}
}

func TestAdmin_ListExerciseFlags_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000/flags", "", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /admin/exercises/{id}/flags (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestAdmin_ListExerciseFlags(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_flags", "exercises", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	userID := testutil.UserWithProfile(t, pool, "basic")
	exID := insertCatalogFlagExercise(t, pool, "Admin List Ex EXFLAGQZ", "admin-list-ex-exflagqz", "", false)
	otherID := insertCatalogFlagExercise(t, pool, "Admin List Other Ex EXFLAGQZ", "admin-list-other-ex-exflagqz", "", false)
	insertAdminExerciseFlag(t, pool, exID, userID, "wrong_equipment")
	insertAdminExerciseFlag(t, pool, otherID, userID, "wrong_video")

	flags := decodeAdminFlags(t, doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises/"+exID+"/flags", token, ""))
	if len(flags) != 1 || flags[0]["item_id"] != exID || flags[0]["category"] != "wrong_equipment" {
		t.Fatalf("GET /admin/exercises/{id}/flags: got %v", flags)
	}
}

func TestAdmin_ResolveExerciseFlags_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000/flags/resolve", "", `{"action":"none"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /admin/exercises/{id}/flags/resolve (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestAdmin_ResolveExerciseFlags_InvalidAction(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/exercises/00000000-0000-0000-0000-000000000000/flags/resolve", token, `{"action":"remove"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bulk resolve with remove: got %d, want 400", resp.StatusCode)
	}
}

func TestAdmin_ResolveExerciseFlags(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_flags", "exercises", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	user1 := testutil.UserWithProfile(t, pool, "basic")
	user2 := testutil.UserWithProfile(t, pool, "basic")
	exID := insertCatalogFlagExercise(t, pool, "Admin Bulk Ex EXFLAGQZ", "admin-bulk-ex-exflagqz", "", false)
	otherID := insertCatalogFlagExercise(t, pool, "Admin Bulk Other Ex EXFLAGQZ", "admin-bulk-other-ex-exflagqz", "", false)
	insertAdminExerciseFlag(t, pool, exID, user1, "wrong_video")
	insertAdminExerciseFlag(t, pool, exID, user2, "wrong_video")
	otherFlag := insertAdminExerciseFlag(t, pool, otherID, user1, "wrong_video")

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/exercises/"+exID+"/flags/resolve", token, `{"action":"edit"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bulk resolve: got %d, want 200", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["resolved"] != float64(2) {
		t.Errorf("resolved: got %v, want 2", body["resolved"])
	}

	var open int
	if err := pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM catalog_flags WHERE item_id=$1 AND status='open'`, exID).Scan(&open); err != nil {
		t.Fatalf("query: %v", err)
	}
	if open != 0 {
		t.Errorf("target exercise: %d open flags remain, want 0", open)
	}
	var status string
	if err := pool.QueryRow(context.Background(),
		`SELECT status FROM catalog_flags WHERE id=$1`, otherFlag).Scan(&status); err != nil {
		t.Fatalf("query: %v", err)
	}
	if status != "open" {
		t.Errorf("other exercise's flag: status %q, want open", status)
	}
}
