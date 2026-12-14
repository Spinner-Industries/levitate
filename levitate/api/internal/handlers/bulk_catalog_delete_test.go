package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestBulkCatalogDelete_AuthAndInvalidEntity(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	for _, suffix := range []string{"bulk-delete-preview", "bulk-delete"} {
		method := "POST"
		body := `{"ids":[]}`
		if suffix == "bulk-delete" {
			method = "DELETE"
			body = `[]`
		}
		resp := doRequest(t, method, srv.URL+"/levitate/v1/admin/movements/"+suffix, "", body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s unauthenticated: got %d", suffix, resp.StatusCode)
		}
	}
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/invalid/bulk-delete-preview", token, `{"ids":[]}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("invalid entity: got %d, want 400", resp.StatusCode)
	}
}

func TestBulkCatalogDelete_MovementsUsePerItemResolutions(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_deletions", "deleted_exercises", "deleted_movements", "exercises", "movements", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()
	reassignID := insertTestMovement(t, pool, "bulk reassign", "bulk-reassign", "approved")
	cascadeID := insertTestMovement(t, pool, "bulk cascade", "bulk-cascade", "approved")
	zeroID := insertTestMovement(t, pool, "bulk zero", "bulk-zero", "approved")
	replacementID := insertTestMovement(t, pool, "bulk replacement", "bulk-replacement", "approved")
	if _, err := pool.Exec(ctx, `UPDATE movements SET deleted_at=now() WHERE id IN ($1,$2,$3)`, reassignID, cascadeID, zeroID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO exercises (name,movement_id,movement_name,catalog_status,deleted_at) VALUES
		('bulk reassign exercise',$1,'bulk reassign','approved',now()),
		('bulk cascade exercise',$2,'bulk cascade','approved',now())`, reassignID, cascadeID); err != nil {
		t.Fatal(err)
	}

	previewResponse := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements/bulk-delete-preview", token,
		`{"ids":["`+reassignID+`","`+cascadeID+`","`+zeroID+`"]}`)
	defer previewResponse.Body.Close()
	if previewResponse.StatusCode != http.StatusOK {
		t.Fatalf("preview: got %d", previewResponse.StatusCode)
	}
	var previews map[string]json.RawMessage
	if err := json.NewDecoder(previewResponse.Body).Decode(&previews); err != nil {
		t.Fatal(err)
	}
	items := `[{"id":"` + reassignID + `","expected_counts":` + string(previews[reassignID]) + `,"resolution":{"reassign_to":"` + replacementID + `"}},` +
		`{"id":"` + cascadeID + `","expected_counts":` + string(previews[cascadeID]) + `,"resolution":{"cascade":true}},` +
		`{"id":"` + zeroID + `","expected_counts":` + string(previews[zeroID]) + `}]`
	response := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/movements/bulk-delete", token, items)
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("execute: got %d", response.StatusCode)
	}
	var result struct {
		Deleted  []string                  `json:"deleted"`
		Failures map[string]map[string]any `json:"failures"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if len(result.Deleted) != 3 || len(result.Failures) != 0 {
		t.Fatalf("result = %#v", result)
	}
	var reassigned, cascaded int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM exercises WHERE movement_id=$1 AND movement_name='bulk replacement'`, replacementID).Scan(&reassigned)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM deleted_exercises WHERE movement_id=$1 AND movement_name='[deleted movement]'`, cascadeID).Scan(&cascaded)
	if reassigned != 1 || cascaded != 1 {
		t.Errorf("mixed resolutions reassigned=%d cascaded=%d", reassigned, cascaded)
	}
}

func TestBulkCatalogDelete_RejectsOnlyInvalidItem(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_deletions", "deleted_movements", "exercises", "movements", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()
	referencedID := insertTestMovement(t, pool, "bulk invalid", "bulk-invalid", "approved")
	validID := insertTestMovement(t, pool, "bulk valid", "bulk-valid", "approved")
	_, _ = pool.Exec(ctx, `UPDATE movements SET deleted_at=now() WHERE id IN ($1,$2)`, referencedID, validID)
	_, _ = pool.Exec(ctx, `INSERT INTO exercises (name,movement_id,movement_name,catalog_status) VALUES ('bulk blocker',$1,'bulk invalid','approved')`, referencedID)
	body := `[{"id":"` + referencedID + `","expected_counts":{"exercises":{"total":1,"active":1,"soft_deleted":0,"catalog":1,"user_owned":0},"workout_exercises":{},"workout_exercise_alternatives":{}}},` +
		`{"id":"` + validID + `","expected_counts":{"exercises":{},"workout_exercises":{},"workout_exercise_alternatives":{}}}]`
	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/movements/bulk-delete", token, body)
	defer resp.Body.Close()
	var result struct {
		Deleted  []string                  `json:"deleted"`
		Failures map[string]map[string]any `json:"failures"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if len(result.Deleted) != 1 || result.Deleted[0] != validID || !strings.Contains(result.Failures[referencedID]["error"].(string), "resolution") {
		t.Errorf("partial result = %#v", result)
	}
}

func TestBulkCatalogDelete_ExercisesAndStaleWorkoutPartialSuccess(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_deletions", "deleted_exercises", "deleted_workouts", "workout_logs", "workout_sections", "workouts", "exercises", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()
	var exerciseID string
	if err := pool.QueryRow(ctx, `INSERT INTO exercises (name,movement_name,catalog_status,deleted_at) VALUES ('bulk exercise','','approved',now()) RETURNING id`).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}
	exerciseBody := `[{"id":"` + exerciseID + `","expected_counts":{"workout_exercise_name_matches":0}}]`
	exerciseResponse := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/exercises/bulk-delete", token, exerciseBody)
	defer exerciseResponse.Body.Close()
	var exerciseResult struct {
		Deleted []string `json:"deleted"`
	}
	if err := json.NewDecoder(exerciseResponse.Body).Decode(&exerciseResult); err != nil || len(exerciseResult.Deleted) != 1 {
		t.Fatalf("exercise result=%#v err=%v", exerciseResult, err)
	}

	staleID := createTestWorkout(t, pool, adminID, "stale bulk workout")
	validID := createTestWorkout(t, pool, adminID, "valid bulk workout")
	if _, err := pool.Exec(ctx, `UPDATE workouts SET deleted_at=now() WHERE id IN ($1,$2)`, staleID, validID); err != nil {
		t.Fatal(err)
	}
	previewResponse := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/workouts/bulk-delete-preview", token, `{"ids":["`+staleID+`","`+validID+`"]}`)
	var previews map[string]json.RawMessage
	if err := json.NewDecoder(previewResponse.Body).Decode(&previews); err != nil {
		t.Fatal(err)
	}
	previewResponse.Body.Close()
	if _, err := pool.Exec(ctx, `INSERT INTO workout_logs (workout_id,created_by) VALUES ($1,$2)`, staleID, adminID); err != nil {
		t.Fatal(err)
	}
	items := `[{"id":"` + staleID + `","expected_counts":` + string(previews[staleID]) + `},{"id":"` + validID + `","expected_counts":` + string(previews[validID]) + `}]`
	response := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/workouts/bulk-delete", token, items)
	defer response.Body.Close()
	var result struct {
		Deleted  []string `json:"deleted"`
		Failures map[string]struct {
			Error string `json:"error"`
		} `json:"failures"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if len(result.Deleted) != 1 || result.Deleted[0] != validID || result.Failures[staleID].Error != "stale_delete_preview" {
		t.Errorf("stale partial result=%#v", result)
	}
}
