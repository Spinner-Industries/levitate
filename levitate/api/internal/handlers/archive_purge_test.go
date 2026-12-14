package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func insertArchiveFixture(t *testing.T, db testutil.DBTX, entity, deletedBy string, withAudit bool) (string, string, string) {
	t.Helper()
	ctx := context.Background()
	var archiveID, entityID, operationID string
	var query string
	switch entity {
	case "exercise":
		query = `INSERT INTO deleted_exercises (
			exercise_id,name,movement_name,exercise_type,is_bilateral,is_custom,catalog_status,
			created_at,updated_at,soft_deleted_at,deleted_by,deletion_operation_id
		) VALUES (gen_random_uuid(),'purge exercise','movement','set',false,false,'approved',now(),now(),now(),$1,gen_random_uuid())
		RETURNING id,exercise_id,deletion_operation_id`
	case "movement":
		query = `INSERT INTO deleted_movements (
			movement_id,name,category,icon,is_custom,catalog_status,status,
			created_at,updated_at,soft_deleted_at,deleted_by,deletion_operation_id
		) VALUES (gen_random_uuid(),'purge movement','strength','',false,'approved','draft',now(),now(),now(),$1,gen_random_uuid())
		RETURNING id,movement_id,deletion_operation_id`
	case "workout":
		query = `INSERT INTO deleted_workouts (
			workout_id,name,workout_type,default_session_mode,default_rest_duration,setup_duration,
			root_id,version,edit_permission,catalog_status,created_at,updated_at,soft_deleted_at,
			deleted_by,deletion_operation_id
		) VALUES (gen_random_uuid(),'purge workout','professional','youLead',60,0,
			gen_random_uuid(),1,'full','approved',now(),now(),now(),$1,gen_random_uuid())
		RETURNING id,workout_id,deletion_operation_id`
	default:
		t.Fatalf("unknown archive fixture entity %q", entity)
	}
	if err := db.QueryRow(ctx, query, deletedBy).Scan(&archiveID, &entityID, &operationID); err != nil {
		t.Fatal(err)
	}
	if withAudit {
		if _, err := db.Exec(ctx, `
			INSERT INTO catalog_deletions (entity_type,entity_id,deleted_by,deletion_operation_id)
			VALUES ($1,$2,$3,$4)`, entity, entityID, deletedBy, operationID); err != nil {
			t.Fatal(err)
		}
	}
	return archiveID, entityID, operationID
}

func TestArchivePurge_AllEntitiesPreserveAudit(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_deletions", "deleted_exercises", "deleted_movements", "deleted_workouts", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()

	for _, entity := range []string{"exercise", "movement", "workout"} {
		t.Run(entity, func(t *testing.T) {
			archiveID, entityID, _ := insertArchiveFixture(t, pool, entity, adminID, true)
			var unrelatedExerciseArchiveID string
			if entity == "movement" {
				if err := pool.QueryRow(ctx, `INSERT INTO deleted_exercises (
					exercise_id,name,movement_id,movement_name,exercise_type,is_bilateral,is_custom,catalog_status,
					created_at,updated_at,deleted_by,deletion_operation_id
				) VALUES (gen_random_uuid(),'unrelated same-name snapshot',$1,'purge movement','set',false,false,'approved',now(),now(),$2,gen_random_uuid())
				RETURNING id`, entityID, adminID).Scan(&unrelatedExerciseArchiveID); err != nil {
					t.Fatal(err)
				}
			}
			resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/"+entity+"s/archive/"+archiveID+"/purge", token, "")
			resp.Body.Close()
			if resp.StatusCode != http.StatusNoContent {
				t.Fatalf("purge %s: got %d, want 204", entity, resp.StatusCode)
			}
			var archives, audits int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM deleted_"+entity+"s WHERE id=$1", archiveID).Scan(&archives); err != nil {
				t.Fatal(err)
			}
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM catalog_deletions WHERE entity_type=$1 AND entity_id=$2`, entity, entityID).Scan(&audits); err != nil {
				t.Fatal(err)
			}
			if archives != 0 || audits != 1 {
				t.Errorf("after purge archives=%d audits=%d, want 0 and 1", archives, audits)
			}
			if unrelatedExerciseArchiveID != "" {
				var unrelated int
				if err := pool.QueryRow(ctx, `SELECT count(*) FROM deleted_exercises WHERE id=$1`, unrelatedExerciseArchiveID).Scan(&unrelated); err != nil || unrelated != 1 {
					t.Errorf("purge used name matching: unrelated archive count=%d err=%v", unrelated, err)
				}
			}
		})
	}
}

func TestArchivePurge_AuthNotFoundAndInvalidEntity(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	base := srv.URL + "/levitate/v1/admin/exercises/archive/00000000-0000-0000-0000-000000000000/purge"

	resp := doRequest(t, "DELETE", base, "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("unauthenticated purge: got %d, want 401", resp.StatusCode)
	}
	resp = doRequest(t, "DELETE", base, token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("missing archive: got %d, want 404", resp.StatusCode)
	}
	resp = doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/invalid/archive/00000000-0000-0000-0000-000000000000/purge", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("invalid entity: got %d, want 400", resp.StatusCode)
	}
}

func TestArchivePurge_MovementRejectsMissingAuditAndOffendingSnapshot(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_deletions", "deleted_exercises", "deleted_movements", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()

	archiveID, movementID, operationID := insertArchiveFixture(t, pool, "movement", adminID, false)
	assertConflict := func(wantAudit, wantExercises int) {
		t.Helper()
		resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/movements/archive/"+archiveID+"/purge", token, "")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusConflict {
			t.Fatalf("movement purge: got %d, want 409", resp.StatusCode)
		}
		var body struct {
			Error           string         `json:"error"`
			OffendingCounts map[string]int `json:"offending_counts"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Error != "archive_purge_invariant" || body.OffendingCounts["catalog_deletions"] != wantAudit || body.OffendingCounts["deleted_exercises"] != wantExercises {
			t.Errorf("conflict body = %#v", body)
		}
		for _, table := range []string{"catalog_deletions", "deleted_exercises", "exercises", "workout_exercises", "workout_exercise_alternatives"} {
			if _, ok := body.OffendingCounts[table]; !ok {
				t.Errorf("conflict response omitted %s", table)
			}
		}
		var archives int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM deleted_movements WHERE id=$1`, archiveID).Scan(&archives); err != nil || archives != 1 {
			t.Errorf("movement archive changed after rejection: count=%d err=%v", archives, err)
		}
	}

	assertConflict(1, 0)
	if _, err := pool.Exec(ctx, `INSERT INTO catalog_deletions (entity_type,entity_id,deleted_by,deletion_operation_id) VALUES ('movement',$1,$2,$3)`, movementID, adminID, operationID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO deleted_exercises (
		exercise_id,name,movement_id,movement_name,exercise_type,is_bilateral,is_custom,catalog_status,
		created_at,updated_at,deleted_by,deletion_operation_id
	) VALUES (gen_random_uuid(),'bad snapshot',$1,'purge movement','set',false,false,'approved',now(),now(),$2,$3)`, movementID, adminID, operationID); err != nil {
		t.Fatal(err)
	}
	assertConflict(0, 1)
}
