package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func grantFeaturesPlus(t *testing.T, pool *pgxpool.Pool, userID string) {
	t.Helper()
	store := db.NewEntitlementStore(pool)
	if err := store.UpsertEntitlement(context.Background(), db.Entitlement{
		UserID: userID, Axis: "features", Tier: "plus", Source: "manual",
	}); err != nil {
		t.Fatalf("grantFeaturesPlus: %v", err)
	}
}

// ─── Flag("movement") ────────────────────────────────────────────────────────

func TestCatalogFlag_Movement_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/movements/00000000-0000-0000-0000-000000000000/flag",
		"", `{"reason":"bad form"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /movements/{id}/flag (no token): got %d, want 401", resp.StatusCode)
	}
}

// Flagging is free-tier for v1, so the entitlement gate that used to reject a
// profile-less user before the handler ran is gone. They are still refused —
// catalog_flags.flagged_by references user_profiles, so there is nothing to
// attribute the flag to — but as a 403 rather than the 500 the bare FK
// violation would produce now that the request reaches the database.
func TestCatalogFlag_Movement_FreeUser_NoProfile(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_flags", "movement_muscles", "movements", "user_entitlements", "user_profiles", "users")

	userID := testutil.User(t, pool) // deliberately no user_profiles row
	token := testutil.SignedToken(t, userID, testSecret)
	mvID := insertAdminPendingMovement(t, pool, "Test NoProfile Flag Movement KQZRWT", "test-noprofile-flag-movement-kqzrwt")

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/movements/"+mvID+"/flag",
		token, `{"reason":"bad form"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST /movements/{id}/flag (no profile): got %d, want 403", resp.StatusCode)
	}
}

func TestCatalogFlag_Movement_FreeUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_flags", "movement_muscles", "movements", "user_entitlements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "free")
	token := testutil.SignedToken(t, userID, testSecret)
	mvID := insertAdminPendingMovement(t, pool, "Test Free Flag Movement CFXQZT", "test-free-flag-movement-cfxqzt")

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/movements/"+mvID+"/flag",
		token, `{"reason":"bad form"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /movements/{id}/flag (free user): got %d, want 201", resp.StatusCode)
	}
}

func TestCatalogFlag_Movement_MissingReason(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_entitlements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)
	grantFeaturesPlus(t, pool, userID)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/movements/00000000-0000-0000-0000-000000000000/flag",
		token, `{"reason":""}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /movements/{id}/flag (missing reason): got %d, want 400", resp.StatusCode)
	}
}

func TestCatalogFlag_Movement(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_flags", "movement_muscles", "movements", "user_entitlements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)
	grantFeaturesPlus(t, pool, userID)

	mvID := insertAdminPendingMovement(t, pool, "Test Flag Movement CFXQZT", "test-flag-movement-cfxqzt")

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/movements/"+mvID+"/flag",
		token, `{"reason":"incorrect muscles"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /movements/%s/flag: got %d, want 201", mvID, resp.StatusCode)
	}
	var f map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&f); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if f["item_type"] != "movement" {
		t.Errorf("item_type: got %v, want movement", f["item_type"])
	}
	if f["status"] != "open" {
		t.Errorf("status: got %v, want open", f["status"])
	}
}

func TestCatalogFlag_Movement_WithCreator_DeductsReputation(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "catalog_flags", "movement_muscles", "movements", "user_entitlements", "user_profiles", "users")

	creatorID := testutil.UserWithProfile(t, pool, "basic")
	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)
	grantFeaturesPlus(t, pool, userID)

	mvID := insertAdminPendingMovementWithCreator(t, pool, "Test Flag Movement Creator CFXQZW", "test-flag-movement-creator-cfxqzw", creatorID)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/movements/"+mvID+"/flag",
		token, `{"reason":"incorrect muscles"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /movements/%s/flag: got %d, want 201", mvID, resp.StatusCode)
	}

	var score int
	err := pool.QueryRow(context.Background(),
		`SELECT score FROM contributor_reputation WHERE user_id = $1`, creatorID,
	).Scan(&score)
	if err != nil {
		t.Fatalf("contributor_reputation query: %v", err)
	}
	if score != -3 {
		t.Errorf("reputation score after flag: got %d, want -3", score)
	}
}

func TestCatalogFlag_Movement_DuplicateFlagIgnored(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "catalog_flags", "movement_muscles", "movements", "user_entitlements", "user_profiles", "users")

	creatorID := testutil.UserWithProfile(t, pool, "basic")
	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)
	grantFeaturesPlus(t, pool, userID)

	mvID := insertAdminPendingMovementWithCreator(t, pool, "Test Dup Flag Movement CFXQZX", "test-dup-flag-movement-cfxqzx", creatorID)

	resp1 := doRequest(t, "POST",
		srv.URL+"/levitate/v1/movements/"+mvID+"/flag",
		token, `{"reason":"incorrect muscles"}`)
	resp1.Body.Close()
	if resp1.StatusCode != http.StatusCreated {
		t.Fatalf("first flag: got %d, want 201", resp1.StatusCode)
	}

	resp2 := doRequest(t, "POST",
		srv.URL+"/levitate/v1/movements/"+mvID+"/flag",
		token, `{"reason":"incorrect muscles"}`)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate flag: got %d, want 409", resp2.StatusCode)
	}

	var score int
	err := pool.QueryRow(context.Background(),
		`SELECT score FROM contributor_reputation WHERE user_id = $1`, creatorID,
	).Scan(&score)
	if err != nil {
		t.Fatalf("contributor_reputation query: %v", err)
	}
	if score != -3 {
		t.Errorf("reputation score after duplicate flag: got %d, want -3 (penalty must not stack)", score)
	}
}

func TestCatalogFlag_Movement_SelfFlag_NoReputationDeducted(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "catalog_flags", "movement_muscles", "movements", "user_entitlements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)
	grantFeaturesPlus(t, pool, userID)

	mvID := insertAdminPendingMovementWithCreator(t, pool, "Test Self Flag Movement CFXQZY", "test-self-flag-movement-cfxqzy", userID)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/movements/"+mvID+"/flag",
		token, `{"reason":"incorrect muscles"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /movements/%s/flag (self-flag): got %d, want 201", mvID, resp.StatusCode)
	}

	var score int
	err := pool.QueryRow(context.Background(),
		`SELECT score FROM contributor_reputation WHERE user_id = $1`, userID,
	).Scan(&score)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("expected no contributor_reputation row for self-flag: got score %d, err %v", score, err)
	}
}

// ─── Flag("band_type") ───────────────────────────────────────────────────────

func TestCatalogFlag_BandType_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/band-types/00000000-0000-0000-0000-000000000000/flag",
		"", `{"reason":"wrong resistance"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /band-types/{id}/flag (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestCatalogFlag_BandType_FreeUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_flags", "band_types", "user_entitlements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "free")
	token := testutil.SignedToken(t, userID, testSecret)
	btID := insertAdminPendingBandType(t, pool, userID)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/band-types/"+btID+"/flag",
		token, `{"reason":"wrong resistance"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /band-types/{id}/flag (free user): got %d, want 201", resp.StatusCode)
	}
}

func TestCatalogFlag_BandType(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "catalog_flags", "band_types", "user_entitlements", "user_profiles", "users")

	creatorID := testutil.UserWithProfile(t, pool, "basic")
	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)
	grantFeaturesPlus(t, pool, userID)

	btID := insertAdminPendingBandType(t, pool, creatorID)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/band-types/"+btID+"/flag",
		token, `{"reason":"wrong resistance"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /band-types/%s/flag: got %d, want 201", btID, resp.StatusCode)
	}
	var f map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&f); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if f["item_type"] != "band_type" {
		t.Errorf("item_type: got %v, want band_type", f["item_type"])
	}
	if f["status"] != "open" {
		t.Errorf("status: got %v, want open", f["status"])
	}

	var score int
	err := pool.QueryRow(context.Background(),
		`SELECT score FROM contributor_reputation WHERE user_id = $1`, creatorID,
	).Scan(&score)
	if err != nil {
		t.Fatalf("contributor_reputation query: %v", err)
	}
	if score != -3 {
		t.Errorf("reputation score after flag: got %d, want -3", score)
	}
}

func TestCatalogFlag_BandType_DuplicateFlagIgnored(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "catalog_flags", "band_types", "user_entitlements", "user_profiles", "users")

	creatorID := testutil.UserWithProfile(t, pool, "basic")
	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)
	grantFeaturesPlus(t, pool, userID)

	btID := insertAdminPendingBandType(t, pool, creatorID)

	resp1 := doRequest(t, "POST",
		srv.URL+"/levitate/v1/band-types/"+btID+"/flag",
		token, `{"reason":"wrong resistance"}`)
	resp1.Body.Close()
	if resp1.StatusCode != http.StatusCreated {
		t.Fatalf("first flag: got %d, want 201", resp1.StatusCode)
	}

	resp2 := doRequest(t, "POST",
		srv.URL+"/levitate/v1/band-types/"+btID+"/flag",
		token, `{"reason":"wrong resistance"}`)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate flag: got %d, want 409", resp2.StatusCode)
	}

	var score int
	err := pool.QueryRow(context.Background(),
		`SELECT score FROM contributor_reputation WHERE user_id = $1`, creatorID,
	).Scan(&score)
	if err != nil {
		t.Fatalf("contributor_reputation query: %v", err)
	}
	if score != -3 {
		t.Errorf("reputation score after duplicate flag: got %d, want -3 (penalty must not stack)", score)
	}
}

// ─── Flag("machine_type") ────────────────────────────────────────────────────

func TestCatalogFlag_MachineType_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/machine-types/00000000-0000-0000-0000-000000000000/flag",
		"", `{"reason":"wrong name"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /machine-types/{id}/flag (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestCatalogFlag_MachineType_FreeUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_flags", "machine_types", "user_entitlements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "free")
	token := testutil.SignedToken(t, userID, testSecret)
	mtID := insertAdminPendingMachineType(t, pool, userID)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/machine-types/"+mtID+"/flag",
		token, `{"reason":"wrong name"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /machine-types/{id}/flag (free user): got %d, want 201", resp.StatusCode)
	}
}

func TestCatalogFlag_MachineType(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "catalog_flags", "machine_types", "user_entitlements", "user_profiles", "users")

	creatorID := testutil.UserWithProfile(t, pool, "basic")
	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)
	grantFeaturesPlus(t, pool, userID)

	mtID := insertAdminPendingMachineType(t, pool, creatorID)

	resp := doRequest(t, "POST",
		srv.URL+"/levitate/v1/machine-types/"+mtID+"/flag",
		token, `{"reason":"wrong name"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /machine-types/%s/flag: got %d, want 201", mtID, resp.StatusCode)
	}
	var f map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&f); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if f["item_type"] != "machine_type" {
		t.Errorf("item_type: got %v, want machine_type", f["item_type"])
	}
	if f["status"] != "open" {
		t.Errorf("status: got %v, want open", f["status"])
	}

	var score int
	err := pool.QueryRow(context.Background(),
		`SELECT score FROM contributor_reputation WHERE user_id = $1`, creatorID,
	).Scan(&score)
	if err != nil {
		t.Fatalf("contributor_reputation query: %v", err)
	}
	if score != -3 {
		t.Errorf("reputation score after flag: got %d, want -3", score)
	}
}

func TestCatalogFlag_MachineType_DuplicateFlagIgnored(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "catalog_flags", "machine_types", "user_entitlements", "user_profiles", "users")

	creatorID := testutil.UserWithProfile(t, pool, "basic")
	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)
	grantFeaturesPlus(t, pool, userID)

	mtID := insertAdminPendingMachineType(t, pool, creatorID)

	resp1 := doRequest(t, "POST",
		srv.URL+"/levitate/v1/machine-types/"+mtID+"/flag",
		token, `{"reason":"wrong name"}`)
	resp1.Body.Close()
	if resp1.StatusCode != http.StatusCreated {
		t.Fatalf("first flag: got %d, want 201", resp1.StatusCode)
	}

	resp2 := doRequest(t, "POST",
		srv.URL+"/levitate/v1/machine-types/"+mtID+"/flag",
		token, `{"reason":"wrong name"}`)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate flag: got %d, want 409", resp2.StatusCode)
	}

	var score int
	err := pool.QueryRow(context.Background(),
		`SELECT score FROM contributor_reputation WHERE user_id = $1`, creatorID,
	).Scan(&score)
	if err != nil {
		t.Fatalf("contributor_reputation query: %v", err)
	}
	if score != -3 {
		t.Errorf("reputation score after duplicate flag: got %d, want -3 (penalty must not stack)", score)
	}
}

// ─── Flag("exercise") ────────────────────────────────────────────────────────

// insertCatalogFlagExercise inserts an approved exercise on its own movement.
// custom=false makes it a catalog exercise, the only kind that can be flagged.
func insertCatalogFlagExercise(t *testing.T, pool *pgxpool.Pool, name, slug, creatorID string, custom bool) string {
	t.Helper()
	ctx := context.Background()
	var mvID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO movements (name, catalog_status, slug, is_custom)
		 VALUES ($1, 'approved', $2, false) RETURNING id`,
		name+" Movement", slug,
	).Scan(&mvID); err != nil {
		t.Fatalf("insert movement: %v", err)
	}
	var creator *string
	if creatorID != "" {
		creator = &creatorID
	}
	var id string
	if err := pool.QueryRow(ctx,
		`INSERT INTO exercises (name, movement_id, movement_name, exercise_type, resistance_type, weight_type, is_custom, catalog_status, created_by)
		 VALUES ($1, $2, $3, 'set', 'weight', 'dumbbell', $4, 'approved', $5) RETURNING id`,
		name, mvID, name+" Movement", custom, creator,
	).Scan(&id); err != nil {
		t.Fatalf("insert exercise: %v", err)
	}
	return id
}

func flagExercise(t *testing.T, srvURL, token, exID, body string) int {
	t.Helper()
	resp := doRequest(t, "POST", srvURL+"/levitate/v1/exercises/"+exID+"/flag", token, body)
	resp.Body.Close()
	return resp.StatusCode
}

func TestCatalogFlag_Exercise_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	if got := flagExercise(t, srv.URL, "", "00000000-0000-0000-0000-000000000000", `{"category":"wrong_video"}`); got != http.StatusUnauthorized {
		t.Fatalf("POST /exercises/{id}/flag (no token): got %d, want 401", got)
	}
}

func TestCatalogFlag_Exercise_NoProfile(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_flags", "exercises", "movement_muscles", "movements", "user_entitlements", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	exID := insertCatalogFlagExercise(t, pool, "Flag NoProfile Ex EXFLAGQZ", "flag-noprofile-ex-exflagqz", "", false)

	if got := flagExercise(t, srv.URL, token, exID, `{"category":"wrong_video"}`); got != http.StatusForbidden {
		t.Fatalf("POST /exercises/{id}/flag (no profile): got %d, want 403", got)
	}
}

func TestCatalogFlag_Exercise_EachCategory(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "catalog_flags", "exercises", "movement_muscles", "movements", "user_entitlements", "user_profiles", "users")

	exID := insertCatalogFlagExercise(t, pool, "Flag Category Ex EXFLAGQZ", "flag-category-ex-exflagqz", "", false)
	for _, category := range db.ExerciseFlagCategories {
		userID := testutil.UserWithProfile(t, pool, "free")
		token := testutil.SignedToken(t, userID, testSecret)
		body := `{"category":"` + category + `"}`
		if category == "other" {
			body = `{"category":"other","reason":"demo shows a different lift"}`
		}

		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/exercises/"+exID+"/flag", token, body)
		if resp.StatusCode != http.StatusCreated {
			resp.Body.Close()
			t.Fatalf("flag %s: got %d, want 201", category, resp.StatusCode)
		}
		var f map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&f); err != nil {
			t.Fatalf("decode: %v", err)
		}
		resp.Body.Close()
		if f["item_type"] != "exercise" || f["category"] != category || f["status"] != "open" {
			t.Errorf("flag %s: got %v", category, f)
		}
	}
}

func TestCatalogFlag_Exercise_InvalidBody(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_flags", "exercises", "movement_muscles", "movements", "user_entitlements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)
	exID := insertCatalogFlagExercise(t, pool, "Flag Invalid Ex EXFLAGQZ", "flag-invalid-ex-exflagqz", "", false)

	for name, body := range map[string]string{
		"other without reason": `{"category":"other"}`,
		"bad category":         `{"category":"too_heavy","reason":"x"}`,
		"missing category":     `{"reason":"wrong video"}`,
	} {
		if got := flagExercise(t, srv.URL, token, exID, body); got != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", name, got)
		}
	}
}

func TestCatalogFlag_Exercise_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_flags", "exercises", "movement_muscles", "movements", "user_entitlements", "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)
	customID := insertCatalogFlagExercise(t, pool, "Flag Custom Ex EXFLAGQZ", "flag-custom-ex-exflagqz", userID, true)

	for name, id := range map[string]string{
		"custom exercise": customID,
		"unknown id":      "00000000-0000-0000-0000-000000000000",
	} {
		if got := flagExercise(t, srv.URL, token, id, `{"category":"wrong_video"}`); got != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404", name, got)
		}
	}
}

func TestCatalogFlag_Exercise_DuplicateThenReflagAfterResolve(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "contributor_reputation", "catalog_flags", "exercises", "movement_muscles", "movements", "user_entitlements", "user_profiles", "users")

	creatorID := testutil.UserWithProfile(t, pool, "basic")
	userID := testutil.UserWithProfile(t, pool, "basic")
	token := testutil.SignedToken(t, userID, testSecret)
	exID := insertCatalogFlagExercise(t, pool, "Flag Dup Ex EXFLAGQZ", "flag-dup-ex-exflagqz", creatorID, false)

	if got := flagExercise(t, srv.URL, token, exID, `{"category":"wrong_video"}`); got != http.StatusCreated {
		t.Fatalf("first flag: got %d, want 201", got)
	}
	if got := flagExercise(t, srv.URL, token, exID, `{"category":"wrong_name"}`); got != http.StatusConflict {
		t.Fatalf("second open flag: got %d, want 409", got)
	}

	var score int
	if err := pool.QueryRow(context.Background(),
		`SELECT score FROM contributor_reputation WHERE user_id = $1`, creatorID,
	).Scan(&score); err != nil {
		t.Fatalf("contributor_reputation query: %v", err)
	}
	if score != -3 {
		t.Errorf("reputation score after flag: got %d, want -3", score)
	}

	if _, err := pool.Exec(context.Background(),
		`UPDATE catalog_flags SET status='resolved' WHERE item_id=$1`, exID); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if got := flagExercise(t, srv.URL, token, exID, `{"category":"wrong_video"}`); got != http.StatusCreated {
		t.Fatalf("flag after resolve: got %d, want 201", got)
	}
}
