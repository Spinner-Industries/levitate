package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestAdminProgressions_RequireAdmin(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "progressions", "user_profiles", "users")
	regular := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "pro"), testSecret)
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/admin/progressions", ""},
		{"GET", "/admin/progressions/00000000-0000-0000-0000-000000000000", ""},
		{"PATCH", "/admin/progressions/00000000-0000-0000-0000-000000000000", `{"is_marketplace":true}`},
		{"DELETE", "/admin/progressions/00000000-0000-0000-0000-000000000000", ""},
	} {
		r := doRequest(t, tc.method, srv.URL+"/levitate/v1"+tc.path, "", tc.body)
		r.Body.Close()
		if r.StatusCode != http.StatusUnauthorized {
			t.Errorf("anonymous %s %s = %d", tc.method, tc.path, r.StatusCode)
		}
		r = doRequest(t, tc.method, srv.URL+"/levitate/v1"+tc.path, regular, tc.body)
		r.Body.Close()
		if r.StatusCode != http.StatusForbidden {
			t.Errorf("non-admin %s %s = %d", tc.method, tc.path, r.StatusCode)
		}
	}
}

func TestAdminProgressions_ReviewPublishDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "progression_enrollments", "progressions", "workout_exercises", "workouts", "user_profiles", "users")
	ctx := context.Background()
	adminID := testutil.UserWithProfile(t, pool, "admin")
	ownerID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, adminID, testSecret)

	var liveRoot, deletedRoot string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, created_by) VALUES ('Live day', $1) RETURNING root_id`, ownerID).Scan(&liveRoot); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, created_by, deleted_at) VALUES ('Gone day', $1, now()) RETURNING root_id`, ownerID).Scan(&deletedRoot); err != nil {
		t.Fatal(err)
	}
	missingRoot := "11111111-2222-3333-4444-555555555555"
	structure := `{"week2":[{"workoutRootId":"` + missingRoot + `","version":1,"name":"Never existed"}],` +
		`"week1":[{"workoutRootId":"` + liveRoot + `","version":1,"name":"Live day"},{"workoutRootId":"` + deletedRoot + `","version":1,"name":"Gone day"}]}`
	var progID string
	if err := pool.QueryRow(ctx, `INSERT INTO progressions (name, created_by, structure) VALUES ('Owner program', $1, $2) RETURNING id`, ownerID, structure).Scan(&progID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO progression_enrollments (user_id, progression_id) VALUES ($1, $2)`, ownerID, progID); err != nil {
		t.Fatal(err)
	}

	// The list shows another user's private progression with its counts.
	r := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/progressions", token, "")
	var list []map[string]any
	_ = json.NewDecoder(r.Body).Decode(&list)
	r.Body.Close()
	if r.StatusCode != http.StatusOK || len(list) != 1 {
		t.Fatalf("list = %d %#v", r.StatusCode, list)
	}
	row := list[0]
	if row["workout_ref_count"] != float64(3) || row["missing_workout_count"] != float64(2) || row["enrollment_count"] != float64(1) || row["is_marketplace"] != false {
		t.Fatalf("counts = %#v", row)
	}

	// The detail resolves every reference, in week order.
	r = doRequest(t, "GET", srv.URL+"/levitate/v1/admin/progressions/"+progID, token, "")
	var detail struct {
		Weeks []struct {
			Week     int
			Workouts []struct {
				State         string `json:"state"`
				StructureName string `json:"structure_name"`
			}
		}
	}
	_ = json.NewDecoder(r.Body).Decode(&detail)
	r.Body.Close()
	if len(detail.Weeks) != 2 || detail.Weeks[0].Week != 1 || detail.Weeks[1].Week != 2 {
		t.Fatalf("weeks = %#v", detail.Weeks)
	}
	got := []string{detail.Weeks[0].Workouts[0].State, detail.Weeks[0].Workouts[1].State, detail.Weeks[1].Workouts[0].State}
	if got[0] != "live" || got[1] != "deleted" || got[2] != "missing" || detail.Weeks[1].Workouts[0].StructureName != "Never existed" {
		t.Fatalf("states = %v, %#v", got, detail.Weeks)
	}

	// Publishing puts it in the Marketplace; ?marketplace=true then finds it.
	r = doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/progressions/"+progID, token, `{"is_marketplace":true}`)
	r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("publish = %d", r.StatusCode)
	}
	r = doRequest(t, "GET", srv.URL+"/levitate/v1/admin/progressions?marketplace=true", token, "")
	list = nil
	_ = json.NewDecoder(r.Body).Decode(&list)
	r.Body.Close()
	if len(list) != 1 || list[0]["is_marketplace"] != true {
		t.Fatalf("published list = %#v", list)
	}
	bad := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/progressions/"+progID, token, `{}`)
	bad.Body.Close()
	if bad.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty patch = %d", bad.StatusCode)
	}

	// Delete removes it and cascades the enrollment.
	r = doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/progressions/"+progID, token, "")
	r.Body.Close()
	if r.StatusCode != http.StatusNoContent {
		t.Fatalf("delete = %d", r.StatusCode)
	}
	var left int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM progression_enrollments`).Scan(&left)
	if left != 0 {
		t.Fatalf("enrollments left = %d", left)
	}
	r = doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/progressions/"+progID, token, "")
	r.Body.Close()
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("second delete = %d", r.StatusCode)
	}
}
