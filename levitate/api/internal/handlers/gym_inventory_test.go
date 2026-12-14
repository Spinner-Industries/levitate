package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

type inventoryFixture struct {
	gym, machine, band, equipment string
}

func setupInventory(t *testing.T, member bool) (*inventoryFixture, string, string) {
	t.Helper()
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "gym_inventory", "user_gyms", "gyms", "equipment", "band_types", "machine_types", "user_profiles", "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	var f inventoryFixture
	ctx := context.Background()
	if err := pool.QueryRow(ctx, `INSERT INTO gyms(name,catalog_status) VALUES('Inventory Gym','approved') RETURNING id`).Scan(&f.gym); err != nil {
		t.Fatal(err)
	}
	if member {
		if _, err := pool.Exec(ctx, `INSERT INTO user_gyms(user_id,gym_id) VALUES($1,$2)`, userID, f.gym); err != nil {
			t.Fatal(err)
		}
	}
	if err := pool.QueryRow(ctx, `INSERT INTO machine_types(name,catalog_status) VALUES('Cable Tower','approved') RETURNING id`).Scan(&f.machine); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO band_types(company,color,resistance_level,catalog_status) VALUES('Rogue','red','heavy','approved') RETURNING id`).Scan(&f.band); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO equipment(name,sort_order) VALUES('Inventory Mat',999) RETURNING id`).Scan(&f.equipment); err != nil {
		t.Fatal(err)
	}
	return &f, userID, testutil.SignedToken(t, userID, testSecret)
}

func TestGymInventory_RoutesUnauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/gyms/00000000-0000-0000-0000-000000000000/inventory", ""},
		{"POST", "/gyms/00000000-0000-0000-0000-000000000000/inventory", `{"kind":"equipment","item_id":"00000000-0000-0000-0000-000000000000"}`},
		{"GET", "/admin/gym-inventory", ""},
		{"PUT", "/admin/gym-inventory/00000000-0000-0000-0000-000000000000/approve", ""},
		{"PUT", "/admin/gym-inventory/00000000-0000-0000-0000-000000000000/reject", ""},
		{"PUT", "/admin/gyms/00000000-0000-0000-0000-000000000000/inventory", `{}`},
	} {
		resp := doRequest(t, tc.method, srv.URL+"/levitate/v1"+tc.path, "", tc.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s: got %d", tc.method, tc.path, resp.StatusCode)
		}
	}
}

func TestGymInventory_SuggestionVisibilityAndIdempotency(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	f, memberID, token := setupInventory(t, true)
	body := `{"kind":"machine_type","item_id":"` + f.machine + `"}`
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/gyms/"+f.gym+"/inventory", token, body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("suggest: got %d", resp.StatusCode)
	}
	resp2 := doRequest(t, "POST", srv.URL+"/levitate/v1/gyms/"+f.gym+"/inventory", token, body)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("idempotent suggest: got %d", resp2.StatusCode)
	}

	memberView := doRequest(t, "GET", srv.URL+"/levitate/v1/gyms/"+f.gym+"/inventory", token, "")
	defer memberView.Body.Close()
	var own struct {
		MachineTypes []map[string]any `json:"machine_types"`
	}
	if err := json.NewDecoder(memberView.Body).Decode(&own); err != nil {
		t.Fatal(err)
	}
	if memberView.StatusCode != http.StatusOK || len(own.MachineTypes) != 1 || own.MachineTypes[0]["status"] != "pending" {
		t.Fatalf("own view=%d %#v", memberView.StatusCode, own)
	}

	otherID := testutil.UserWithProfile(t, pool, "user")
	other := doRequest(t, "GET", srv.URL+"/levitate/v1/gyms/"+f.gym+"/inventory", testutil.SignedToken(t, otherID, testSecret), "")
	defer other.Body.Close()
	var otherView struct {
		MachineTypes []map[string]any `json:"machine_types"`
	}
	if err := json.NewDecoder(other.Body).Decode(&otherView); err != nil {
		t.Fatal(err)
	}
	if other.StatusCode != http.StatusOK || len(otherView.MachineTypes) != 0 {
		t.Fatalf("other view=%d %#v member=%s", other.StatusCode, otherView, memberID)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE gym_inventory SET status='approved' WHERE gym_id=$1 AND kind='machine_type'`, f.gym); err != nil {
		t.Fatal(err)
	}
	approved := doRequest(t, "GET", srv.URL+"/levitate/v1/gyms/"+f.gym+"/inventory", testutil.SignedToken(t, otherID, testSecret), "")
	defer approved.Body.Close()
	otherView.MachineTypes = nil
	if err := json.NewDecoder(approved.Body).Decode(&otherView); err != nil {
		t.Fatal(err)
	}
	if approved.StatusCode != http.StatusOK || len(otherView.MachineTypes) != 1 || otherView.MachineTypes[0]["status"] != "approved" {
		t.Fatalf("approved view=%d %#v", approved.StatusCode, otherView)
	}
}

func TestGymInventory_SuggestValidation(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	f, _, token := setupInventory(t, false)
	base := srv.URL + "/levitate/v1/gyms/" + f.gym + "/inventory"
	for name, body := range map[string]string{
		"unknown kind": `{"kind":"barbell","item_id":"` + f.machine + `"}`,
		"unknown item": `{"kind":"machine_type","item_id":"00000000-0000-0000-0000-000000000000"}`,
	} {
		t.Run(name, func(t *testing.T) {
			resp := doRequest(t, "POST", base, token, body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("got %d", resp.StatusCode)
			}
		})
	}
	resp := doRequest(t, "POST", base, token, `{"kind":"machine_type","item_id":"`+f.machine+`"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("non-member: got %d", resp.StatusCode)
	}
	badGym := doRequest(t, "GET", srv.URL+"/levitate/v1/gyms/not-a-uuid/inventory", token, "")
	badGym.Body.Close()
	if badGym.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad gym: got %d", badGym.StatusCode)
	}
}

func TestAdminGymInventory_ListReviewAndCatalogCount(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	f, userID, userToken := setupInventory(t, true)
	suggest := doRequest(t, "POST", srv.URL+"/levitate/v1/gyms/"+f.gym+"/inventory", userToken, `{"kind":"equipment","item_id":"`+f.equipment+`"}`)
	var created map[string]any
	_ = json.NewDecoder(suggest.Body).Decode(&created)
	suggest.Body.Close()
	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)
	list := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/gym-inventory?status=pending", adminToken, "")
	defer list.Body.Close()
	var rows []map[string]any
	if err := json.NewDecoder(list.Body).Decode(&rows); err != nil {
		t.Fatal(err)
	}
	if list.StatusCode != http.StatusOK || len(rows) != 1 || rows[0]["name"] != "Inventory Mat" || rows[0]["submitted_by_name"] != "Test User" {
		t.Fatalf("list=%d %#v", list.StatusCode, rows)
	}
	id := created["id"].(string)
	approve := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/gym-inventory/"+id+"/approve", adminToken, "")
	approve.Body.Close()
	if approve.StatusCode != http.StatusOK {
		t.Fatalf("approve=%d", approve.StatusCode)
	}
	var status, reviewer string
	if err := pool.QueryRow(context.Background(), `SELECT status,reviewed_by FROM gym_inventory WHERE id=$1`, id).Scan(&status, &reviewer); err != nil {
		t.Fatal(err)
	}
	if status != "approved" || reviewer != adminID {
		t.Fatalf("status=%s reviewer=%s submitter=%s", status, reviewer, userID)
	}

	badStatus := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/gym-inventory?status=nope", adminToken, "")
	badStatus.Body.Close()
	if badStatus.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad status=%d", badStatus.StatusCode)
	}
	missing := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/gym-inventory/00000000-0000-0000-0000-000000000000/reject", adminToken, "")
	missing.Body.Close()
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("missing reject=%d", missing.StatusCode)
	}
	missingApprove := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/gym-inventory/00000000-0000-0000-0000-000000000000/approve", adminToken, "")
	missingApprove.Body.Close()
	if missingApprove.StatusCode != http.StatusNotFound {
		t.Fatalf("missing approve=%d", missingApprove.StatusCode)
	}

	_, _ = pool.Exec(context.Background(), `UPDATE gym_inventory SET status='pending' WHERE id=$1`, id)
	reject := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/gym-inventory/"+id+"/reject", adminToken, "")
	reject.Body.Close()
	if reject.StatusCode != http.StatusOK {
		t.Fatalf("reject=%d", reject.StatusCode)
	}
	_, _ = pool.Exec(context.Background(), `UPDATE gym_inventory SET status='pending' WHERE id=$1`, id)
	catalog := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-submissions", adminToken, "")
	defer catalog.Body.Close()
	var counts struct {
		GymInventory int `json:"gym_inventory"`
	}
	if err := json.NewDecoder(catalog.Body).Decode(&counts); err != nil {
		t.Fatal(err)
	}
	if catalog.StatusCode != http.StatusOK || counts.GymInventory != 1 {
		t.Fatalf("catalog=%d %#v", catalog.StatusCode, counts)
	}
}

func TestAdminGymInventory_ReplaceAtomic(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	f, _, _ := setupInventory(t, true)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	url := srv.URL + "/levitate/v1/admin/gyms/" + f.gym + "/inventory"
	if _, err := pool.Exec(context.Background(), `UPDATE gyms SET catalog_status='pending' WHERE id=$1`, f.gym); err != nil {
		t.Fatal(err)
	}
	good := `{"machine_types":["` + f.machine + `"],"band_types":["` + f.band + `"],"equipment":["` + f.equipment + `"]}`
	resp := doRequest(t, "PUT", url, token, good)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("replace=%d", resp.StatusCode)
	}
	var count int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM gym_inventory WHERE gym_id=$1 AND status='approved'`, f.gym).Scan(&count)
	if count != 3 {
		t.Fatalf("approved count=%d", count)
	}

	bad := `{"machine_types":[],"band_types":["00000000-0000-0000-0000-000000000000"],"equipment":[]}`
	resp = doRequest(t, "PUT", url, token, bad)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid replace=%d", resp.StatusCode)
	}
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM gym_inventory WHERE gym_id=$1 AND status='approved'`, f.gym).Scan(&count)
	if count != 3 {
		t.Fatalf("replace was not atomic, count=%d", count)
	}
}

// A gym with no recorded inventory must return empty arrays, not null: the
// iOS app decodes each kind as a non-optional array.
func TestGymInventory_EmptyKindsAreArrays(t *testing.T) {
	f, _, token := setupInventory(t, true)
	srv := testutil.NewServer(t, testutil.Connect(t), testSecret)
	r := doRequest(t, "GET", srv.URL+"/levitate/v1/gyms/"+f.gym+"/inventory", token, "")
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET inventory = %d", r.StatusCode)
	}
	var body map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"machine_types", "band_types", "equipment"} {
		if string(body[kind]) != "[]" {
			t.Errorf("%s = %s, want []", kind, body[kind])
		}
	}
}
