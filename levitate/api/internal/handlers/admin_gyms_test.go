package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestAdminGyms_RoutesUnauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/admin/gyms", ""}, {"POST", "/admin/gyms", `{"name":"Gym"}`},
		{"PUT", "/admin/gyms/00000000-0000-0000-0000-000000000000", `{"name":"Gym"}`},
		{"PUT", "/admin/gyms/00000000-0000-0000-0000-000000000000/approve", ""},
		{"PUT", "/admin/gyms/00000000-0000-0000-0000-000000000000/reject", `{"note":"no"}`},
		{"POST", "/admin/gyms/00000000-0000-0000-0000-000000000000/merge", `{"into":"00000000-0000-0000-0000-000000000001"}`},
		{"DELETE", "/admin/gyms/00000000-0000-0000-0000-000000000000", ""},
	} {
		r := doRequest(t, tc.method, srv.URL+"/levitate/v1"+tc.path, "", tc.body)
		r.Body.Close()
		if r.StatusCode != http.StatusUnauthorized { t.Errorf("%s %s=%d",tc.method,tc.path,r.StatusCode) }
	}
}

func TestAdminGyms_CreateAndUpdate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_logs", "user_gyms", "gyms", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	r := doRequest(t,"POST",srv.URL+"/levitate/v1/admin/gyms",token,`{"name":"New Gym","city":"Boston"}`)
	defer r.Body.Close()
	var created map[string]any
	_ = json.NewDecoder(r.Body).Decode(&created)
	if r.StatusCode != http.StatusCreated || created["catalog_status"] != "approved" { t.Fatalf("create=%d %#v",r.StatusCode,created) }
	if created["member_count"] != float64(0) || created["workout_log_count"] != float64(0) || created["creator_name"] != "" { t.Fatalf("create counts %#v",created) }
	id := created["id"].(string)
	ctx := context.Background()
	memberID := testutil.User(t, pool)
	if _, err := pool.Exec(ctx, `INSERT INTO user_gyms(user_id,gym_id) VALUES($1,$2)`, memberID, id); err != nil { t.Fatal(err) }
	if _, err := pool.Exec(ctx, `INSERT INTO workout_logs(created_by,gym_id) VALUES($1,$2),($1,$2)`, memberID, id); err != nil { t.Fatal(err) }
	u := doRequest(t,"PUT",srv.URL+"/levitate/v1/admin/gyms/"+id,token,`{"name":"Edited Gym","country":"US"}`)
	defer u.Body.Close()
	var updated map[string]any
	_ = json.NewDecoder(u.Body).Decode(&updated)
	if u.StatusCode != http.StatusOK || updated["name"] != "Edited Gym" { t.Fatalf("update=%d %#v",u.StatusCode,updated) }
	if updated["member_count"] != float64(1) || updated["workout_log_count"] != float64(2) { t.Fatalf("update counts %#v",updated) }
	missing := doRequest(t,"PUT",srv.URL+"/levitate/v1/admin/gyms/00000000-0000-0000-0000-000000000000",token,`{"name":"Nope"}`)
	missing.Body.Close()
	if missing.StatusCode != http.StatusNotFound { t.Fatalf("missing update=%d",missing.StatusCode) }
	bad := doRequest(t,"POST",srv.URL+"/levitate/v1/admin/gyms",token,`{}`)
	bad.Body.Close()
	if bad.StatusCode != http.StatusBadRequest { t.Fatalf("bad create=%d",bad.StatusCode) }
}

func TestAdminGyms_ListExcludesPrivateAndRequiresAdmin(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_gyms", "gyms", "user_profiles", "users")
	regularID := testutil.UserWithProfile(t, pool, "pro")
	regular := testutil.SignedToken(t, regularID, testSecret)
	r := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/gyms", regular, "")
	r.Body.Close()
	if r.StatusCode != http.StatusForbidden { t.Fatalf("non-admin=%d", r.StatusCode) }
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	_, _ = pool.Exec(context.Background(), `INSERT INTO gyms(name,catalog_status,created_by) VALUES('Home','private',$1),('Submitted','pending',$1)`, regularID)
	r = doRequest(t, "GET", srv.URL+"/levitate/v1/admin/gyms", token, "")
	defer r.Body.Close()
	var rows []map[string]any
	_ = json.NewDecoder(r.Body).Decode(&rows)
	if r.StatusCode != http.StatusOK || len(rows) != 1 || rows[0]["name"] != "Submitted" { t.Fatalf("list=%d %#v", r.StatusCode, rows) }
}

func TestAdminGyms_ApproveRejectPendingOnly(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_gyms", "gyms", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	submitterID := testutil.UserWithProfile(t, pool, "pro")
	var approveID, rejectID string
	_ = pool.QueryRow(context.Background(), `INSERT INTO gyms(name,catalog_status,created_by) VALUES('Approve','pending',$1) RETURNING id`, submitterID).Scan(&approveID)
	_ = pool.QueryRow(context.Background(), `INSERT INTO gyms(name,catalog_status) VALUES('Reject','pending') RETURNING id`).Scan(&rejectID)
	if _, err := pool.Exec(context.Background(), `INSERT INTO user_gyms(user_id,gym_id) VALUES($1,$2)`, submitterID, approveID); err != nil { t.Fatal(err) }
	a := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/gyms/"+approveID+"/approve", token, "")
	var approved map[string]any
	_ = json.NewDecoder(a.Body).Decode(&approved)
	a.Body.Close()
	if a.StatusCode != http.StatusOK { t.Fatalf("approve=%d", a.StatusCode) }
	if approved["member_count"] != float64(1) || approved["workout_log_count"] != float64(0) || approved["creator_name"] != "Test User" { t.Fatalf("approve counts %#v", approved) }
	a = doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/gyms/"+approveID+"/approve", token, "")
	a.Body.Close()
	if a.StatusCode != http.StatusConflict { t.Fatalf("reapprove=%d", a.StatusCode) }
	r := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/gyms/"+rejectID+"/reject", token, `{"note":"duplicate address"}`)
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK { t.Fatalf("reject=%d", r.StatusCode) }
}

func TestAdminGyms_MergeMovesReferencesAndCombinesNotes(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_logs", "gym_inventory", "user_gyms", "gyms", "user_profiles", "users")
	ctx := context.Background()
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	userID := testutil.User(t, pool)
	var from, into, movedItem, sharedItem string
	_ = pool.QueryRow(ctx, `INSERT INTO gyms(name,catalog_status) VALUES('Duplicate','pending') RETURNING id`).Scan(&from)
	_ = pool.QueryRow(ctx, `INSERT INTO gyms(name,catalog_status) VALUES('Survivor','approved') RETURNING id`).Scan(&into)
	if err := pool.QueryRow(ctx, `INSERT INTO equipment(name,sort_order) VALUES('Merge Moved Item',996) RETURNING id`).Scan(&movedItem); err != nil { t.Fatal(err) }
	if err := pool.QueryRow(ctx, `INSERT INTO equipment(name,sort_order) VALUES('Merge Shared Item',995) RETURNING id`).Scan(&sharedItem); err != nil { t.Fatal(err) }
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM equipment WHERE id IN ($1,$2)`, movedItem, sharedItem) })
	if _, err := pool.Exec(ctx, `INSERT INTO user_gyms(user_id,gym_id,notes) VALUES($1,$2,'survivor note'),($1,$3,'duplicate note')`, userID, into, from); err != nil { t.Fatal(err) }
	if _, err := pool.Exec(ctx, `INSERT INTO workout_logs(created_by,gym_id) VALUES($1,$2)`, userID, from); err != nil { t.Fatal(err) }
	if _, err := pool.Exec(ctx, `INSERT INTO gym_inventory(gym_id,kind,item_id,status,submitted_by,reviewed_by) VALUES
		($1,'equipment',$3,'approved',$5,$5),($1,'equipment',$4,'approved',$5,$5),($2,'equipment',$4,'pending',$5,NULL)`, from, into, movedItem, sharedItem, adminID); err != nil { t.Fatal(err) }
	r := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/gyms/"+from+"/merge", token, `{"into":"`+into+`"}`)
	r.Body.Close()
	if r.StatusCode != http.StatusOK { t.Fatalf("merge=%d", r.StatusCode) }
	var notes string
	if err := pool.QueryRow(ctx, `SELECT notes FROM user_gyms WHERE user_id=$1 AND gym_id=$2`, userID, into).Scan(&notes); err != nil { t.Fatal(err) }
	var logs, duplicate, inventory, approved int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM workout_logs WHERE gym_id=$1`, into).Scan(&logs)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM gyms WHERE id=$1`, from).Scan(&duplicate)
	_ = pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER (WHERE status='approved') FROM gym_inventory WHERE gym_id=$1`, into).Scan(&inventory, &approved)
	if notes != "survivor note\nduplicate note" || logs != 1 || duplicate != 0 || inventory != 2 || approved != 2 {
		t.Errorf("notes=%q logs=%d duplicate=%d inventory=%d approved=%d", notes, logs, duplicate, inventory, approved)
	}
}

func TestAdminGyms_DeleteGuarded(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_gyms", "gyms", "user_profiles", "users")
	ctx := context.Background()
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	userID := testutil.User(t, pool)
	var id string
	_ = pool.QueryRow(ctx, `INSERT INTO gyms(name,catalog_status) VALUES('In Use','approved') RETURNING id`).Scan(&id)
	_, _ = pool.Exec(ctx, `INSERT INTO user_gyms(user_id,gym_id) VALUES($1,$2)`, userID, id)
	r := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/gyms/"+id, token, "")
	r.Body.Close()
	if r.StatusCode != http.StatusConflict { t.Fatalf("guarded delete=%d", r.StatusCode) }
	_, _ = pool.Exec(ctx, `DELETE FROM user_gyms WHERE gym_id=$1`, id)
	r = doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/gyms/"+id, token, "")
	r.Body.Close()
	if r.StatusCode != http.StatusNoContent { t.Fatalf("delete=%d", r.StatusCode) }
}
