package handlers_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// insertTestMovement inserts a minimal movement for test setup and returns its ID.
func insertTestMovement(t *testing.T, pool testutil.DBTX, name, slug, catalogStatus string) string {
	t.Helper()
	var id string
	err := pool.QueryRow(context.Background(),
		`INSERT INTO movements (name, catalog_status, slug) VALUES ($1, $2, $3) RETURNING id`,
		name, catalogStatus, slug,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insertTestMovement(%q): %v", name, err)
	}
	return id
}

// ─── Public catalog ───────────────────────────────────────────────────────────

func TestMovements_ListPublicCatalog(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	insertTestMovement(t, pool, "Test Squat XQZT", "test-squat-xqzt", "approved")

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/movements/catalog", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /movements/catalog: got %d, want 200", resp.StatusCode)
	}
	var body struct {
		Movements  []map[string]any `json:"movements"`
		Total      int              `json:"total"`
		Page       int              `json:"page"`
		Limit      int              `json:"limit"`
		Categories []string         `json:"categories"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Total < 1 {
		t.Errorf("expected at least 1 movement, got total=%d", body.Total)
	}
	if body.Page != 1 {
		t.Errorf("page: got %d, want 1", body.Page)
	}
}

func TestMovements_DeletedScopes(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movements", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	activeID := insertTestMovement(t, pool, "active movement", "active-movement", "approved")
	deletedID := insertTestMovement(t, pool, "deleted movement", "deleted-movement", "approved")
	if _, err := pool.Exec(context.Background(), `UPDATE movements SET deleted_at=now() WHERE id=$1`, deletedID); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ path, auth string }{
		{"/levitate/v1/movements/catalog", ""},
		{"/levitate/v1/admin/movements", token},
	} {
		resp := doRequest(t, "GET", srv.URL+tc.path, tc.auth, "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: got %d", tc.path, resp.StatusCode)
		}
		var ids []string
		if tc.auth == "" {
			var body struct {
				Movements []struct {
					ID string `json:"id"`
				} `json:"movements"`
			}
			json.NewDecoder(resp.Body).Decode(&body)
			for _, m := range body.Movements {
				ids = append(ids, m.ID)
			}
		} else {
			var body []struct {
				ID string `json:"id"`
			}
			json.NewDecoder(resp.Body).Decode(&body)
			for _, m := range body {
				ids = append(ids, m.ID)
			}
		}
		resp.Body.Close()
		if len(ids) != 1 || ids[0] != activeID {
			t.Fatalf("GET %s returned %v; want only active movement", tc.path, ids)
		}
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements?deleted=only", token, "")
	defer resp.Body.Close()
	var got []struct {
		ID string `json:"id"`
	}
	json.NewDecoder(resp.Body).Decode(&got)
	if resp.StatusCode != http.StatusOK || len(got) != 1 || got[0].ID != deletedID {
		t.Fatalf("deleted-only admin list: status=%d body=%#v", resp.StatusCode, got)
	}
}

func TestMovements_ListPublicCatalog_NoAuthRequired(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	// No token — should still succeed.
	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/movements/catalog", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /movements/catalog (no auth): got %d, want 200", resp.StatusCode)
	}
}

func TestMovements_GetBySlug_Found(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	insertTestMovement(t, pool, "Test Deadlift XQZT", "test-deadlift-xqzt", "approved")

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/movements/test-deadlift-xqzt", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /movements/test-deadlift-xqzt: got %d, want 200", resp.StatusCode)
	}
	var body struct {
		Movement  map[string]any `json:"movement"`
		Sources   []any          `json:"sources"`
		Relations []any          `json:"relations"`
		VoteScore int            `json:"voteScore"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Movement["name"] != "Test Deadlift XQZT" {
		t.Errorf("movement.name: got %v, want Test Deadlift XQZT", body.Movement["name"])
	}
}

func TestMovements_GetBySlug_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/movements/no-such-movement-xyz-9999", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /movements/nonexistent: got %d, want 404", resp.StatusCode)
	}
}

func TestMovements_ListMuscles(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/muscles", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /muscles: got %d, want 200", resp.StatusCode)
	}
	var muscles []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&muscles); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(muscles) == 0 {
		t.Fatal("GET /muscles: got no muscles")
	}
	for _, m := range muscles {
		if region, _ := m["body_region"].(string); region == "" {
			t.Errorf("muscle %v: body_region is %v, want a MuscleMap region", m["name"], m["body_region"])
		}
	}
	for _, m := range muscles {
		if m["name"] == "Vastus Medialis" && m["body_region"] != "innerQuad" {
			t.Errorf("Vastus Medialis body_region: got %v, want innerQuad", m["body_region"])
		}
	}
}

func TestMovements_MuscleBodyRegionCheck(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	for _, region := range []string{"'lats'", "NULL"} {
		_, err := tx.Exec(ctx, `SAVEPOINT region`)
		if err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, `INSERT INTO muscles (name, body_region) VALUES ('Region Check 1470', `+region+`)`)
		if err == nil {
			t.Errorf("insert muscle with body_region %s: got nil error, want a constraint violation", region)
		}
		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT region`); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO muscles (name, body_region) VALUES ('Region Check 1470', 'upperBack')`); err != nil {
		t.Errorf("insert muscle with body_region upperBack: %v", err)
	}
}

func TestMovements_MyCreate_MuscleLinksCarryBodyRegion(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-movements", token,
		`{"name":"My Region Lunge","category":"legs","muscle_links":[{"name":"Vastus Lateralis","is_primary":true},{"name":"Gluteus Maximus","is_primary":false}]}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-movements: got %d, want 201", resp.StatusCode)
	}
	var created map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}

	get := doRequest(t, "GET", srv.URL+"/levitate/v1/my-movements", token, "")
	defer get.Body.Close()
	var mine []map[string]any
	if err := json.NewDecoder(get.Body).Decode(&mine); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(mine) != 1 {
		t.Fatalf("GET /my-movements: got %d movements, want 1", len(mine))
	}

	want := map[string]string{"Vastus Lateralis": "outerQuad", "Gluteus Maximus": "gluteal"}
	for label, m := range map[string]map[string]any{"POST": created, "GET": mine[0]} {
		links, _ := m["muscle_links"].([]any)
		if len(links) != len(want) {
			t.Fatalf("%s muscle_links: got %v, want %d links", label, links, len(want))
		}
		for _, l := range links {
			link := l.(map[string]any)
			if link["body_region"] != want[link["name"].(string)] {
				t.Errorf("%s %v body_region: got %v, want %s", label, link["name"], link["body_region"], want[link["name"].(string)])
			}
		}
	}
}

func TestMovements_MyCreate_UnknownMuscle(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-movements", token,
		`{"name":"My Unknown Muscle Move","category":"legs","muscle_links":[{"name":"No Such Muscle 1470","is_primary":true}]}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /my-movements with unknown muscle: got %d, want 400", resp.StatusCode)
	}
	var count int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM muscles WHERE name = 'No Such Muscle 1470'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("unknown muscle was created")
	}
}

func TestMovements_ListMuscles_NoAuthRequired(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/muscles", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /muscles (no auth): got %d, want 200", resp.StatusCode)
	}
}

func TestMovements_GetPhoto_Found(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	// 1×1 transparent PNG.
	pngBytes, _ := base64.StdEncoding.DecodeString(
		"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==",
	)
	var id string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO movements (name, catalog_status, slug, photo)
		 VALUES ('Test Photo Move XQZT', 'approved', 'test-photo-move-xqzt', $1) RETURNING id`,
		pngBytes,
	).Scan(&id); err != nil {
		t.Fatalf("insert movement with photo: %v", err)
	}

	reviewer := testutil.UserWithProfile(t, pool, "admin")
	if _, err := pool.Exec(context.Background(), `INSERT INTO media_reviews (entity_type, entity_id, kind, fingerprint, status, reviewed_by)
		SELECT 'movement', id, 'photo', encode(sha256(photo), 'hex'), 'owner_created', $2::uuid FROM movements WHERE id=$1`, id, reviewer); err != nil {
		t.Fatal(err)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/movements/"+id+"/photo", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /movements/%s/photo: got %d, want 200", id, resp.StatusCode)
	}
}

func TestMovements_GetPhoto_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/movements/00000000-0000-0000-0000-000000000000/photo", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /movements/nonexistent/photo: got %d, want 404", resp.StatusCode)
	}
}

// ─── User custom movements ────────────────────────────────────────────────────

func TestMovements_MyList_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-movements", "", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /my-movements (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestMovements_MyList(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/my-movements", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /my-movements: got %d, want 200", resp.StatusCode)
	}
	var movements []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&movements); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(movements) != 0 {
		t.Errorf("expected empty list for new user, got %d movements", len(movements))
	}
}

func TestMovements_MyCreate_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-movements", "", `{"name":"Pullup"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /my-movements (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestMovements_MyCreate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-movements", token,
		`{"name":"My Custom Lunge","category":"legs"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-movements: got %d, want 201", resp.StatusCode)
	}
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if m["name"] != "My Custom Lunge" {
		t.Errorf("name: got %v, want My Custom Lunge", m["name"])
	}
	if m["catalog_status"] != "private" {
		t.Errorf("catalog_status: got %v, want private", m["catalog_status"])
	}
	if m["is_custom"] != true {
		t.Errorf("is_custom: got %v, want true", m["is_custom"])
	}
}

func TestMovements_MyCreate_MissingName(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/my-movements", token,
		`{"category":"strength"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /my-movements missing name: got %d, want 400", resp.StatusCode)
	}
}

func TestMovements_MyUpdate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-movements", token,
		`{"name":"My Press","category":"chest"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create movement: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-movements/"+id, token,
		`{"name":"My Incline Press","category":"chest"}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /my-movements/%s: got %d, want 200", id, r2.StatusCode)
	}
	var updated map[string]any
	json.NewDecoder(r2.Body).Decode(&updated)
	if updated["name"] != "My Incline Press" {
		t.Errorf("name: got %v, want My Incline Press", updated["name"])
	}
}

func TestMovements_MyUpdate_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	user1ID := testutil.User(t, pool)
	token1 := testutil.SignedToken(t, user1ID, testSecret)

	user2ID := testutil.User(t, pool)
	token2 := testutil.SignedToken(t, user2ID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-movements", token1,
		`{"name":"User1 Move","category":""}`)
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-movements/"+id, token2,
		`{"name":"Stolen","category":""}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT other user's movement: got %d, want 404", r2.StatusCode)
	}
}

func TestMovements_MySubmit(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-movements", token,
		`{"name":"My Handstand Push-up","category":"shoulders"}`)
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-movements/"+id+"/submit", token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /my-movements/%s/submit: got %d, want 200", id, r2.StatusCode)
	}
	var m map[string]any
	json.NewDecoder(r2.Body).Decode(&m)
	if m["catalog_status"] != "pending" {
		t.Errorf("catalog_status after submit: got %v, want pending", m["catalog_status"])
	}
}

// Another user's private movement is neither submitted nor shown to them.
func TestMovements_MySubmit_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	ownerToken := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	otherToken := testutil.SignedToken(t, testutil.User(t, pool), testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-movements", ownerToken,
		`{"name":"Private Move","category":""}`)
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-movements/"+id+"/submit", otherToken, "")
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT other user's movement submit: got %d, want 404", r2.StatusCode)
	}
	if status := movementStatus(t, pool, id); status != "private" {
		t.Errorf("catalog_status after another user's submit: got %q, want private", status)
	}
}

func movementStatus(t *testing.T, db testutil.DBTX, id string) string {
	t.Helper()
	var status string
	if err := db.QueryRow(context.Background(), `SELECT catalog_status FROM movements WHERE id = $1`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

func TestMovements_MySubmit_AlreadyPending(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	token := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-movements", token,
		`{"name":"Submitted Twice","category":""}`)
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	for i, want := range []int{http.StatusOK, http.StatusNotFound} {
		resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/my-movements/"+id+"/submit", token, "")
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("submit %d: got %d, want %d", i+1, resp.StatusCode, want)
		}
		if status := movementStatus(t, pool, id); status != "pending" {
			t.Errorf("catalog_status after submit %d: got %q, want pending", i+1, status)
		}
	}
}

func TestMovements_MyDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/my-movements", token,
		`{"name":"Temp Move","category":""}`)
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "DELETE", srv.URL+"/levitate/v1/my-movements/"+id, token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /my-movements/%s: got %d, want 204", id, r2.StatusCode)
	}

	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/my-movements", token, "")
	defer r3.Body.Close()
	var movements []map[string]any
	json.NewDecoder(r3.Body).Decode(&movements)
	if len(movements) != 0 {
		t.Errorf("expected empty list after delete, got %d", len(movements))
	}
}

// ─── Admin ────────────────────────────────────────────────────────────────────

func TestMovements_AdminList_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET /admin/movements (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestMovements_AdminList(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements", token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/movements: got %d, want 200", resp.StatusCode)
	}
	var movements []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&movements); err != nil {
		t.Fatalf("decode: %v", err)
	}
}

func TestMovements_AdminList_DeletedOnlyPreservesCatalogOwnership(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	createMovement := func(name string) string {
		t.Helper()
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
			fmt.Sprintf(`{"name":%q,"category":"strength"}`, name))
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create %q: got %d, want 201", name, resp.StatusCode)
		}
		var movement map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&movement); err != nil {
			t.Fatalf("decode created movement: %v", err)
		}
		return movement["id"].(string)
	}

	catalogID := createMovement("Admin List Catalog XQZT")
	customID := createMovement("Admin List Custom XQZT")
	deleteResp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/movements/"+customID+"/soft-delete", token, "")
	defer deleteResp.Body.Close()
	if deleteResp.StatusCode != http.StatusOK {
		t.Fatalf("soft-delete custom movement: got %d, want 200", deleteResp.StatusCode)
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements?q=Admin+List&deleted=only", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/movements: got %d, want 200", resp.StatusCode)
	}
	var movements []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&movements); err != nil {
		t.Fatalf("decode movements: %v", err)
	}
	found := map[string]bool{}
	for _, movement := range movements {
		id, _ := movement["id"].(string)
		if id == catalogID || id == customID {
			found[id] = true
		}
		if id == customID && movement["is_custom"] != false {
			t.Errorf("soft-deleted catalog movement is_custom = %v, want false", movement["is_custom"])
		}
	}
	if found[catalogID] {
		t.Error("active catalog movement unexpectedly returned in deleted-only list")
	}
	if !found[customID] {
		t.Error("custom movement not found")
	}
}

func TestMovements_AdminList_NameSearchReturnsMoreThanTwentyMatches(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	for i := 0; i < 21; i++ {
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
			fmt.Sprintf(`{"name":"Untruncated Search XQZT %02d","category":"strength"}`, i))
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create movement %d: got %d, want 201", i, resp.StatusCode)
		}
	}

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements?q=Untruncated+Search+XQZT", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/movements search: got %d, want 200", resp.StatusCode)
	}
	var movements []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&movements); err != nil {
		t.Fatalf("decode movements: %v", err)
	}
	if len(movements) != 21 {
		t.Fatalf("search returned %d movements, want 21", len(movements))
	}
}

func TestMovements_AdminList_NameSearch(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	// Create two movements with distinct names.
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Romanian Deadlift XQZT","category":"legs"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create deadlift: got %d", r1.StatusCode)
	}

	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Bench Press XQZT","category":"chest"}`)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusCreated {
		t.Fatalf("create bench press: got %d", r2.StatusCode)
	}

	// Search for "deadlift" — only the first movement should be returned.
	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements?q=deadlift", token, "")
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/movements?q=deadlift: got %d, want 200", r3.StatusCode)
	}
	var filtered []map[string]any
	if err := json.NewDecoder(r3.Body).Decode(&filtered); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, m := range filtered {
		name, _ := m["name"].(string)
		if !strings.Contains(strings.ToLower(name), "deadlift") {
			t.Errorf("unexpected movement in results: %q", name)
		}
	}
	if len(filtered) == 0 {
		t.Error("expected at least one movement matching 'deadlift', got none")
	}

	// Case-insensitive: "DEADLIFT" should return the same result.
	r4 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements?q=DEADLIFT", token, "")
	defer r4.Body.Close()
	if r4.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/movements?q=DEADLIFT: got %d, want 200", r4.StatusCode)
	}
	var filteredUpper []map[string]any
	if err := json.NewDecoder(r4.Body).Decode(&filteredUpper); err != nil {
		t.Fatalf("decode upper: %v", err)
	}
	if len(filteredUpper) != len(filtered) {
		t.Errorf("case-insensitive: got %d results for DEADLIFT, want %d (same as deadlift)", len(filteredUpper), len(filtered))
	}

	// No filter — both movements present.
	r5 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements", token, "")
	defer r5.Body.Close()
	var all []map[string]any
	json.NewDecoder(r5.Body).Decode(&all)
	if len(all) < 2 {
		t.Errorf("expected at least 2 movements with no filter, got %d", len(all))
	}
}

func TestMovements_AdminGet_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "GET",
		srv.URL+"/levitate/v1/admin/movements/00000000-0000-0000-0000-000000000000",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET /admin/movements/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestMovements_AdminGet(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	id := insertTestMovement(t, pool, "Test Overhead Press XQZT", "test-overhead-press-xqzt", "approved")

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements/"+id, token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/movements/%s: got %d, want 200", id, resp.StatusCode)
	}
	var m map[string]any
	json.NewDecoder(resp.Body).Decode(&m)
	if m["name"] != "Test Overhead Press XQZT" {
		t.Errorf("name: got %v, want Test Overhead Press XQZT", m["name"])
	}
}

func TestMovements_AdminCreate_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Forbidden Move"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST /admin/movements (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestMovements_AdminCreate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Test Cable Row XQZT","category":"back"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/movements: got %d, want 201", resp.StatusCode)
	}
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if m["name"] != "Test Cable Row XQZT" {
		t.Errorf("name: got %v, want Test Cable Row XQZT", m["name"])
	}
	if m["catalog_status"] != "pending" {
		t.Errorf("catalog_status: got %v, want pending", m["catalog_status"])
	}
}

func TestMovements_AdminCreate_WithInstructions(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Test Instruction Move XQZT","category":"legs","catalog_status":"approved","instructions":["cue 1","cue 2"]}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/movements with instructions: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	if err := json.NewDecoder(r1.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	instructions, ok := created["instructions"].([]any)
	if !ok {
		t.Fatalf("instructions: got %T (%v), want []any", created["instructions"], created["instructions"])
	}
	if len(instructions) != 2 {
		t.Fatalf("instructions length: got %d, want 2", len(instructions))
	}
	if instructions[0] != "cue 1" || instructions[1] != "cue 2" {
		t.Errorf("instructions: got %v, want [cue 1 cue 2]", instructions)
	}

	// GET /movements/:slug should also return instructions.
	slug := created["slug"].(string)
	r2 := doRequest(t, "GET", srv.URL+"/levitate/v1/movements/"+slug, "", "")
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("GET /movements/%s: got %d, want 200", slug, r2.StatusCode)
	}
	var page struct {
		Movement map[string]any `json:"movement"`
	}
	if err := json.NewDecoder(r2.Body).Decode(&page); err != nil {
		t.Fatalf("decode page: %v", err)
	}
	slugInstructions, ok := page.Movement["instructions"].([]any)
	if !ok {
		t.Fatalf("movement.instructions via GET: got %T (%v)", page.Movement["instructions"], page.Movement["instructions"])
	}
	if len(slugInstructions) != 2 || slugInstructions[0] != "cue 1" {
		t.Errorf("movement.instructions via GET: got %v, want [cue 1 cue 2]", slugInstructions)
	}
}

func TestMovements_AdminCreate_WithPendingStatusAndCatalogNote(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Auto Suggest Move XQZT","catalog_status":"pending","catalog_note":"auto-suggested: Box Squat (confidence=low)"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/movements with pending: got %d, want 201", resp.StatusCode)
	}
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if m["catalog_status"] != "pending" {
		t.Errorf("catalog_status: got %v, want pending", m["catalog_status"])
	}
	if m["catalog_note"] != "auto-suggested: Box Squat (confidence=low)" {
		t.Errorf("catalog_note: got %v, want auto-suggested note", m["catalog_note"])
	}
}

func TestMovements_AdminUpdate_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/movements/00000000-0000-0000-0000-000000000000",
		token, `{"name":"Updated"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/movements/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestMovements_AdminUpdate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Test Chest Fly XQZT","category":"chest"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create movement for update: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/movements/"+id, token,
		`{"name":"Test Dumbbell Chest Fly XQZT","category":"chest"}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/movements/%s: got %d, want 200", id, r2.StatusCode)
	}
	var updated map[string]any
	json.NewDecoder(r2.Body).Decode(&updated)
	if updated["name"] != "Test Dumbbell Chest Fly XQZT" {
		t.Errorf("name: got %v, want Test Dumbbell Chest Fly XQZT", updated["name"])
	}
}

func TestMovements_AdminUpdate_WithInstructions(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Test Update Instructions XQZT","category":"back"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create movement: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/movements/"+id, token,
		`{"name":"Test Update Instructions XQZT","category":"back","instructions":["step one","step two"]}`)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/movements/%s: got %d, want 200", id, r2.StatusCode)
	}
	var updated map[string]any
	json.NewDecoder(r2.Body).Decode(&updated)
	instructions, ok := updated["instructions"].([]any)
	if !ok {
		t.Fatalf("instructions after update: got %T (%v)", updated["instructions"], updated["instructions"])
	}
	if len(instructions) != 2 || instructions[0] != "step one" {
		t.Errorf("instructions after update: got %v, want [step one step two]", instructions)
	}
}

func TestMovements_AdminUpdate_InstructionsSurvivedWhenOmitted(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	// Create with instructions.
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Test Survive Instructions XQZT","category":"core","instructions":["brace core","exhale"]}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create movement: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	// Update category only — instructions field absent from body.
	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/movements/"+id, token,
		`{"name":"Test Survive Instructions XQZT","category":"abs"}`)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/movements/%s: got %d, want 200", id, r2.StatusCode)
	}
	var updated map[string]any
	json.NewDecoder(r2.Body).Decode(&updated)

	instructions, ok := updated["instructions"].([]any)
	if !ok {
		t.Fatalf("instructions after partial update: got %T (%v), want []any", updated["instructions"], updated["instructions"])
	}
	if len(instructions) != 2 || instructions[0] != "brace core" || instructions[1] != "exhale" {
		t.Errorf("instructions wiped by partial update: got %v, want [brace core exhale]", instructions)
	}
}

func TestMovements_AdminUpdate_KnowledgeBaseFields(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Knowledge Fields XQZT","category":"strength"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create movement: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	updateBody := `{"name":"Knowledge Fields XQZT","category":"strength","secondary_muscles":["Triceps"],"equipment":["Barbell","Bench"],"common_mistakes":"Flaring elbows","cues":"Drive through the bench","catalog_note":"Reviewed by admin"}`
	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/movements/"+id, token, updateBody)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT knowledge fields: got %d, want 200", r2.StatusCode)
	}
	var updated map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&updated); err != nil {
		t.Fatalf("decode PUT: %v", err)
	}
	if _, ok := updated["equipment"]; ok {
		t.Error("PUT response contains equipment key")
	}

	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements/"+id, token, "")
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("GET updated movement: got %d, want 200", r3.StatusCode)
	}
	var got map[string]any
	if err := json.NewDecoder(r3.Body).Decode(&got); err != nil {
		t.Fatalf("decode GET: %v", err)
	}
	for field, want := range map[string]string{
		"common_mistakes": "Flaring elbows", "cues": "Drive through the bench",
		"catalog_note": "Reviewed by admin",
	} {
		if got[field] != want {
			t.Errorf("%s: got %v, want %q", field, got[field], want)
		}
	}
	for field, want := range map[string][]string{
		"secondary_muscles": {"Triceps"},
	} {
		values, ok := got[field].([]any)
		if !ok || len(values) != len(want) {
			t.Errorf("%s: got %v, want %v", field, got[field], want)
			continue
		}
		for i := range want {
			if values[i] != want[i] {
				t.Errorf("%s[%d]: got %v, want %q", field, i, values[i], want[i])
			}
		}
	}

	// Every newly writable field is omitted; all must survive.
	r4 := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/movements/"+id, token,
		`{"name":"Knowledge Fields Renamed XQZT","category":"strength"}`)
	defer r4.Body.Close()
	if r4.StatusCode != http.StatusOK {
		t.Fatalf("PUT omitting knowledge fields: got %d", r4.StatusCode)
	}
	var preserved map[string]any
	json.NewDecoder(r4.Body).Decode(&preserved)
	for _, field := range []string{"secondary_muscles", "common_mistakes", "cues", "catalog_note"} {
		if fmt.Sprint(preserved[field]) != fmt.Sprint(got[field]) {
			t.Errorf("%s changed when omitted: got %v, want %v", field, preserved[field], got[field])
		}
	}
}

func TestMovements_AdminUpdate_PhotoThreeWay(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token, `{"name":"Photo Three Way XQZT","category":"strength"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create movement: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	encoded := base64.StdEncoding.EncodeToString([]byte("test image bytes"))
	for _, tc := range []struct {
		name  string
		photo string
		want  []byte
	}{
		{"set", `"` + encoded + `"`, []byte("test image bytes")},
		{"null preserves", "null", []byte("test image bytes")},
		{"empty clears", `""`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/movements/"+id, token,
				`{"name":"Photo Three Way XQZT","category":"strength","photo":`+tc.photo+`}`)
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("PUT: got %d", resp.StatusCode)
			}
			var photo []byte
			err := pool.QueryRow(context.Background(), `SELECT photo FROM movements WHERE id=$1`, id).Scan(&photo)
			if err != nil {
				t.Fatalf("read photo: %v", err)
			}
			if !bytes.Equal(photo, tc.want) {
				t.Errorf("photo got %q, want %q", photo, tc.want)
			}
		})
	}
}

func TestMovements_AdminCreate_InvalidCatalogStatus(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Bad Status Move","catalog_status":"published"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /admin/movements with invalid catalog_status: got %d, want 400", resp.StatusCode)
	}
}

func TestMovements_AdminSoftDelete_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/movements/00000000-0000-0000-0000-000000000000/soft-delete",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT /admin/movements/{id}/soft-delete (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestMovements_AdminSoftDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Test Lat Pulldown XQZT","category":"back"}`)
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT",
		srv.URL+"/levitate/v1/admin/movements/"+id+"/soft-delete", token, "")
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/movements/%s/soft-delete: got %d, want 200", id, r2.StatusCode)
	}
	var m map[string]any
	json.NewDecoder(r2.Body).Decode(&m)
	if m["is_custom"] != false {
		t.Errorf("is_custom after soft-delete: got %v, want false", m["is_custom"])
	}
	var deleted bool
	if err := pool.QueryRow(context.Background(), `SELECT deleted_at IS NOT NULL FROM movements WHERE id=$1`, id).Scan(&deleted); err != nil || !deleted {
		t.Errorf("deleted_at after soft-delete: got %v, err=%v", deleted, err)
	}
}

func TestMovements_AdminLifecycleAndReferenceConflict(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "workout_exercise_alternatives", "workout_exercises", "workout_sections", "workouts", "exercises", "movements", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()
	movementID := insertTestMovement(t, pool, "Lifecycle movement", "lifecycle-movement", "approved")
	var exerciseID string
	if err := pool.QueryRow(ctx, `INSERT INTO exercises (name,movement_id,movement_name,catalog_status) VALUES ('reference exercise',$1,'Lifecycle movement','approved') RETURNING id`, movementID).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}
	workoutID := createTestProfessionalWorkout(t, pool, adminID, "reference workout")
	sectionID := testWorkoutSectionID(t, pool, workoutID, "main")
	var workoutExerciseID string
	if err := pool.QueryRow(ctx, `INSERT INTO workout_exercises (workout_id,movement_id,movement_name,exercise_name,exercise_type,section_id) VALUES ($1,$2,'Lifecycle movement','reference','set',$3) RETURNING id`, workoutID, movementID, sectionID).Scan(&workoutExerciseID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO workout_exercise_alternatives (workout_exercise_id,movement_id,movement_name,sort_order) VALUES ($1,$2,'Lifecycle movement',0)`, workoutExerciseID, movementID); err != nil {
		t.Fatal(err)
	}

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/movements/"+movementID+"/soft-delete", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("soft-delete with references: got %d", resp.StatusCode)
	}
	var conflict struct {
		ActiveExercises           int `json:"active_exercises"`
		ActiveWorkoutExercises    int `json:"active_workout_exercises"`
		ActiveWorkoutAlternatives int `json:"active_workout_alternatives"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&conflict); err != nil {
		t.Fatal(err)
	}
	if conflict.ActiveExercises != 1 || conflict.ActiveWorkoutExercises != 1 || conflict.ActiveWorkoutAlternatives != 1 {
		t.Fatalf("conflict counts: %#v", conflict)
	}
	var deleted bool
	if err := pool.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM movements WHERE id=$1`, movementID).Scan(&deleted); err != nil || deleted {
		t.Fatalf("conflict mutated movement: deleted=%v err=%v", deleted, err)
	}

	if _, err := pool.Exec(ctx, `UPDATE exercises SET deleted_at=now() WHERE id=$1`, exerciseID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE workouts SET deleted_at=now() WHERE id=$1`, workoutID); err != nil {
		t.Fatal(err)
	}
	resp2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/movements/"+movementID+"/soft-delete", token, "")
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("soft-delete with deleted dependents: got %d", resp2.StatusCode)
	}
	resp3 := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/movements/"+movementID+"/restore", token, "")
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("restore: got %d", resp3.StatusCode)
	}
	var exerciseDeleted, workoutDeleted bool
	if err := pool.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM exercises WHERE id=$1`, exerciseID).Scan(&exerciseDeleted); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM workouts WHERE id=$1`, workoutID).Scan(&workoutDeleted); err != nil {
		t.Fatal(err)
	}
	if !exerciseDeleted || !workoutDeleted {
		t.Fatalf("movement restore restored dependents: exercise=%v workout=%v", exerciseDeleted, workoutDeleted)
	}
	var isCustom bool
	if err := pool.QueryRow(ctx, `SELECT is_custom FROM movements WHERE id=$1`, movementID).Scan(&isCustom); err != nil || isCustom {
		t.Fatalf("lifecycle changed is_custom: %v err=%v", isCustom, err)
	}
}

func TestMovements_AdminDelete_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "DELETE",
		srv.URL+"/levitate/v1/admin/movements/00000000-0000-0000-0000-000000000000",
		token, "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("DELETE /admin/movements/{id} (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestMovements_AdminDelete(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_deletions", "deleted_movements", "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Test Temp Admin Move XQZT","category":""}`)
	defer r1.Body.Close()
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)
	softDelete := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/movements/"+id+"/soft-delete", token, "")
	softDelete.Body.Close()
	if softDelete.StatusCode != http.StatusOK {
		t.Fatalf("soft-delete before permanent delete: got %d", softDelete.StatusCode)
	}

	r2 := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/movements/"+id, token,
		`{"expected_counts":{"exercises":{"total":0,"active":0,"soft_deleted":0,"catalog":0,"user_owned":0},"workout_exercises":{"total":0,"active":0,"soft_deleted":0,"catalog":0,"user_owned":0},"workout_exercise_alternatives":{"total":0,"active":0,"soft_deleted":0,"catalog":0,"user_owned":0}}}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /admin/movements/%s: got %d, want 204", id, r2.StatusCode)
	}
	var archiveOperation, auditOperation string
	if err := pool.QueryRow(context.Background(), `SELECT deletion_operation_id FROM deleted_movements WHERE movement_id=$1`, id).Scan(&archiveOperation); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT deletion_operation_id FROM catalog_deletions WHERE entity_type='movement' AND entity_id=$1`, id).Scan(&auditOperation); err != nil {
		t.Fatal(err)
	}
	if archiveOperation != auditOperation {
		t.Errorf("archive operation %s != audit operation %s", archiveOperation, auditOperation)
	}
}

func TestMovements_AdminDelete_ReassignsEveryReference(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_deletions", "deleted_movements", "workout_exercise_alternatives", "workout_exercises", "workout_sections", "workouts", "exercises", "movements", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()
	sourceID := insertTestMovement(t, pool, "Removed movement", "removed-movement", "approved")
	replacementID := insertTestMovement(t, pool, "Replacement movement", "replacement-movement", "approved")
	if _, err := pool.Exec(ctx, `UPDATE movements SET deleted_at=now() WHERE id=$1`, sourceID); err != nil { t.Fatal(err) }
	if _, err := pool.Exec(ctx, `INSERT INTO exercises (name,movement_id,movement_name,catalog_status) VALUES ('reassign exercise',$1,'Removed movement','approved')`, sourceID); err != nil { t.Fatal(err) }
	workoutID := createTestProfessionalWorkout(t, pool, adminID, "reassign workout")
	sectionID := testWorkoutSectionID(t, pool, workoutID, "main")
	var slotID string
	if err := pool.QueryRow(ctx, `INSERT INTO workout_exercises (workout_id,movement_id,movement_name,exercise_name,section_id) VALUES ($1,$2,'Removed movement','slot',$3) RETURNING id`, workoutID, sourceID, sectionID).Scan(&slotID); err != nil { t.Fatal(err) }
	if _, err := pool.Exec(ctx, `INSERT INTO workout_exercise_alternatives (workout_exercise_id,movement_id,movement_name) VALUES ($1,$2,'Removed movement')`, slotID, sourceID); err != nil { t.Fatal(err) }

	body := `{"expected_counts":{"exercises":{"total":1,"active":1,"soft_deleted":0,"catalog":1,"user_owned":0},"workout_exercises":{"total":1,"active":1,"soft_deleted":0,"catalog":1,"user_owned":0},"workout_exercise_alternatives":{"total":1,"active":1,"soft_deleted":0,"catalog":1,"user_owned":0}},"resolution":{"reassign_to":"`+replacementID+`"}}`
	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/movements/"+sourceID, token, body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent { t.Fatalf("reassign delete: got %d", resp.StatusCode) }
	for _, table := range []string{"exercises", "workout_exercises", "workout_exercise_alternatives"} {
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE movement_id=$1 AND movement_name='Replacement movement'", replacementID).Scan(&count); err != nil || count != 1 {
			t.Errorf("%s replacement rows=%d err=%v", table, count, err)
		}
	}
}

func TestMovements_AdminDelete_CascadeArchivesAndRemovesEntries(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_deletions", "deleted_exercises", "deleted_movements", "set_logs", "workout_logs", "workout_exercise_alternatives", "workout_exercises", "workout_sections", "workouts", "exercises", "movements", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()
	sourceID := insertTestMovement(t, pool, "Cascade removed movement", "cascade-removed", "approved")
	if _, err := pool.Exec(ctx, `UPDATE movements SET deleted_at=now() WHERE id=$1`, sourceID); err != nil { t.Fatal(err) }
	if _, err := pool.Exec(ctx, `INSERT INTO exercises (name,movement_id,movement_name,catalog_status,deleted_at) VALUES ('active cascade exercise',$1,'Cascade removed movement','approved',NULL),('deleted cascade exercise',$1,'Cascade removed movement','approved',now())`, sourceID); err != nil { t.Fatal(err) }
	workoutID := createTestProfessionalWorkout(t, pool, adminID, "cascade workout")
	sectionID := testWorkoutSectionID(t, pool, workoutID, "main")
	var slotID string
	if err := pool.QueryRow(ctx, `INSERT INTO workout_exercises (workout_id,movement_id,movement_name,exercise_name,section_id) VALUES ($1,$2,'Cascade removed movement','slot',$3) RETURNING id`, workoutID, sourceID, sectionID).Scan(&slotID); err != nil { t.Fatal(err) }
	if _, err := pool.Exec(ctx, `INSERT INTO workout_exercise_alternatives (workout_exercise_id,movement_id,movement_name) VALUES ($1,$2,'Cascade removed movement')`, slotID, sourceID); err != nil { t.Fatal(err) }
	var logID string
	if err := pool.QueryRow(ctx, `INSERT INTO workout_logs (workout_id,created_by) VALUES ($1,$2) RETURNING id`, workoutID, adminID).Scan(&logID); err != nil { t.Fatal(err) }
	if _, err := pool.Exec(ctx, `INSERT INTO set_logs (workout_log_id,exercise_id,movement_name,set_number) VALUES ($1,$2,'Cascade removed movement',1)`, logID, slotID); err != nil { t.Fatal(err) }

	body := `{"expected_counts":{"exercises":{"total":2,"active":1,"soft_deleted":1,"catalog":2,"user_owned":0},"workout_exercises":{"total":1,"active":1,"soft_deleted":0,"catalog":1,"user_owned":0},"workout_exercise_alternatives":{"total":1,"active":1,"soft_deleted":0,"catalog":1,"user_owned":0}},"resolution":{"cascade":true}}`
	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/movements/"+sourceID, token, body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent { t.Fatalf("cascade delete: got %d", resp.StatusCode) }
	var exercises, alternatives, slots, workouts, sanitizedArchives, historicalLogs, audits, operations int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM exercises WHERE movement_id=$1`, sourceID).Scan(&exercises)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM workout_exercise_alternatives WHERE movement_id=$1`, sourceID).Scan(&alternatives)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM workout_exercises WHERE id=$1`, slotID).Scan(&slots)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM workouts WHERE id=$1`, workoutID).Scan(&workouts)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM deleted_exercises WHERE movement_id=$1 AND movement_name='[deleted movement]'`, sourceID).Scan(&sanitizedArchives)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM set_logs WHERE movement_name='Cascade removed movement' AND workout_log_id=$1 AND exercise_id IS NULL`, logID).Scan(&historicalLogs)
	_ = pool.QueryRow(ctx, `SELECT count(*), count(DISTINCT deletion_operation_id) FROM catalog_deletions WHERE deletion_operation_id=(SELECT deletion_operation_id FROM deleted_movements WHERE movement_id=$1)`, sourceID).Scan(&audits, &operations)
	if exercises != 0 || alternatives != 0 || slots != 0 || workouts != 1 || sanitizedArchives != 2 || historicalLogs != 1 || audits != 3 || operations != 1 {
		t.Errorf("cascade result exercises=%d alternatives=%d slots=%d workouts=%d archives=%d logs=%d audits=%d operations=%d", exercises, alternatives, slots, workouts, sanitizedArchives, historicalLogs, audits, operations)
	}
}

func TestMovements_AdminDelete_CascadesActiveMovementIntoUserOwnedRows(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_deletions", "deleted_exercises", "deleted_movements", "exercise_log_notes", "set_logs", "workout_logs", "workout_exercise_alternatives", "workout_exercises", "workout_supersets", "workout_sections", "workouts", "exercises", "movements", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	userID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()
	sourceID := insertTestMovement(t, pool, "Active cascade movement", "active-cascade", "approved")
	keptID := insertTestMovement(t, pool, "Kept movement", "kept-movement", "approved")
	if _, err := pool.Exec(ctx, `INSERT INTO exercises (name,movement_id,movement_name,catalog_status,is_custom,created_by) VALUES ('my custom exercise',$1,'Active cascade movement','private',true,$2)`, sourceID, userID); err != nil { t.Fatal(err) }
	var workoutID string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name,workout_type,created_by) VALUES ('my workout','personalized',$1) RETURNING id`, userID).Scan(&workoutID); err != nil { t.Fatal(err) }
	sectionID := testWorkoutSectionID(t, pool, workoutID, "main")
	var choiceID, removedSlotID, keptSlotID string
	if err := pool.QueryRow(ctx, `INSERT INTO workout_supersets (workout_id,section_id,group_kind) VALUES ($1,$2,'choice') RETURNING id`, workoutID, sectionID).Scan(&choiceID); err != nil { t.Fatal(err) }
	if err := pool.QueryRow(ctx, `INSERT INTO workout_exercises (workout_id,movement_id,movement_name,exercise_name,section_id,superset_id) VALUES ($1,$2,'Active cascade movement','removed slot',$3,$4) RETURNING id`, workoutID, sourceID, sectionID, choiceID).Scan(&removedSlotID); err != nil { t.Fatal(err) }
	if err := pool.QueryRow(ctx, `INSERT INTO workout_exercises (workout_id,movement_id,movement_name,exercise_name,section_id,superset_id) VALUES ($1,$2,'Kept movement','kept slot',$3,$4) RETURNING id`, workoutID, keptID, sectionID, choiceID).Scan(&keptSlotID); err != nil { t.Fatal(err) }
	var logID string
	if err := pool.QueryRow(ctx, `INSERT INTO workout_logs (workout_id,created_by) VALUES ($1,$2) RETURNING id`, workoutID, userID).Scan(&logID); err != nil { t.Fatal(err) }
	if _, err := pool.Exec(ctx, `INSERT INTO exercise_log_notes (workout_log_id,exercise_id,movement_name,notes) VALUES ($1,$2,'Active cascade movement','felt good')`, logID, removedSlotID); err != nil { t.Fatal(err) }

	body := `{"expected_counts":{"exercises":{"total":1,"active":1,"soft_deleted":0,"catalog":0,"user_owned":1},"workout_exercises":{"total":1,"active":1,"soft_deleted":0,"catalog":0,"user_owned":1},"workout_exercise_alternatives":{"total":0,"active":0,"soft_deleted":0,"catalog":0,"user_owned":0}},"resolution":{"cascade":true}}`
	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/movements/"+sourceID, token, body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent { t.Fatalf("active cascade delete: got %d", resp.StatusCode) }

	var movements, exercises, removedSlots, keptSlots, choiceGroups, notes, archived int
	var keptGroup *string
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM movements WHERE id=$1`, sourceID).Scan(&movements)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM exercises WHERE movement_id=$1`, sourceID).Scan(&exercises)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM workout_exercises WHERE id=$1`, removedSlotID).Scan(&removedSlots)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM workout_exercises WHERE id=$1`, keptSlotID).Scan(&keptSlots)
	_ = pool.QueryRow(ctx, `SELECT superset_id FROM workout_exercises WHERE id=$1`, keptSlotID).Scan(&keptGroup)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM workout_supersets WHERE id=$1`, choiceID).Scan(&choiceGroups)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM exercise_log_notes WHERE workout_log_id=$1 AND exercise_id IS NULL AND notes='felt good'`, logID).Scan(&notes)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM deleted_movements WHERE movement_id=$1 AND soft_deleted_at IS NOT NULL`, sourceID).Scan(&archived)
	if movements != 0 || exercises != 0 || removedSlots != 0 || keptSlots != 1 || keptGroup != nil || choiceGroups != 0 || notes != 1 || archived != 1 {
		t.Errorf("active cascade movements=%d exercises=%d removed=%d kept=%d keptGroup=%v choiceGroups=%d notes=%d archived=%d", movements, exercises, removedSlots, keptSlots, keptGroup, choiceGroups, notes, archived)
	}
}

func TestMovements_AdminDelete_RejectsStaleAndInvalidReplacementAtomically(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_deletions", "deleted_movements", "exercises", "movements", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()
	sourceID := insertTestMovement(t, pool, "atomic source movement", "atomic-source", "approved")
	softReplacementID := insertTestMovement(t, pool, "soft replacement movement", "soft-replacement", "approved")
	if _, err := pool.Exec(ctx, `UPDATE movements SET deleted_at=now() WHERE id IN ($1,$2)`, sourceID, softReplacementID); err != nil { t.Fatal(err) }
	if _, err := pool.Exec(ctx, `INSERT INTO exercises (name,movement_id,movement_name,catalog_status) VALUES ('atomic reference',$1,'atomic source movement','approved')`, sourceID); err != nil { t.Fatal(err) }
	expected := `"exercises":{"total":1,"active":1,"soft_deleted":0,"catalog":1,"user_owned":0},"workout_exercises":{"total":0,"active":0,"soft_deleted":0,"catalog":0,"user_owned":0},"workout_exercise_alternatives":{"total":0,"active":0,"soft_deleted":0,"catalog":0,"user_owned":0}`
	missingResolution := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/movements/"+sourceID, token, `{"expected_counts":{`+expected+`}}`)
	missingResolution.Body.Close()
	if missingResolution.StatusCode != http.StatusConflict { t.Errorf("missing resolution: got %d, want 409", missingResolution.StatusCode) }
	for label, replacementID := range map[string]string{
		"same": sourceID,
		"missing": "00000000-0000-0000-0000-000000000000",
		"soft_deleted": softReplacementID,
	} {
		resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/movements/"+sourceID, token,
			`{"expected_counts":{`+expected+`},"resolution":{"reassign_to":"`+replacementID+`"}}`)
		resp.Body.Close()
		if resp.StatusCode != http.StatusConflict { t.Errorf("%s replacement: got %d, want 409", label, resp.StatusCode) }
	}
	stale := `{"expected_counts":{"exercises":{"total":0,"active":0,"soft_deleted":0,"catalog":0,"user_owned":0},"workout_exercises":{"total":0,"active":0,"soft_deleted":0,"catalog":0,"user_owned":0},"workout_exercise_alternatives":{"total":0,"active":0,"soft_deleted":0,"catalog":0,"user_owned":0}},"resolution":{"cascade":true}}`
	resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/movements/"+sourceID, token, stale)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict { t.Errorf("stale preview: got %d, want 409", resp.StatusCode) }
	var source, reference, archives, audits int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM movements WHERE id=$1`, sourceID).Scan(&source)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM exercises WHERE movement_id=$1 AND movement_name='atomic source movement'`, sourceID).Scan(&reference)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM deleted_movements WHERE movement_id=$1`, sourceID).Scan(&archives)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM catalog_deletions WHERE entity_id=$1`, sourceID).Scan(&audits)
	if source != 1 || reference != 1 || archives != 0 || audits != 0 { t.Errorf("atomic rejection source=%d reference=%d archives=%d audits=%d", source, reference, archives, audits) }
}

func TestMovements_AdminList_CatalogStatusFilter(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	// Default status is pending.
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Pending Move Filter XQZT","category":"legs"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create pending movement: got %d", r1.StatusCode)
	}

	// Explicitly approved movement.
	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Approved Move Filter XQZT","category":"back","catalog_status":"approved"}`)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusCreated {
		t.Fatalf("create approved movement: got %d", r2.StatusCode)
	}

	// Filter by catalog_status=pending — should only return pending movements.
	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements?catalog_status=pending", token, "")
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/movements?catalog_status=pending: got %d, want 200", r3.StatusCode)
	}
	var pendingList []map[string]any
	if err := json.NewDecoder(r3.Body).Decode(&pendingList); err != nil {
		t.Fatalf("decode pending: %v", err)
	}
	if len(pendingList) == 0 {
		t.Error("expected at least one pending movement, got none")
	}
	for _, m := range pendingList {
		if m["catalog_status"] != "pending" {
			t.Errorf("catalog_status_filter=pending: unexpected status %v", m["catalog_status"])
		}
	}

	// Filter by catalog_status=approved — should only return approved movements.
	r4 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements?catalog_status=approved", token, "")
	defer r4.Body.Close()
	if r4.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/movements?catalog_status=approved: got %d, want 200", r4.StatusCode)
	}
	var approvedList []map[string]any
	if err := json.NewDecoder(r4.Body).Decode(&approvedList); err != nil {
		t.Fatalf("decode approved: %v", err)
	}
	if len(approvedList) == 0 {
		t.Error("expected at least one approved movement, got none")
	}
	for _, m := range approvedList {
		if m["catalog_status"] != "approved" {
			t.Errorf("catalog_status_filter=approved: unexpected status %v", m["catalog_status"])
		}
	}
}

func TestMovements_AdminUpdate_OmitsRemovedDifficulty(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Test Difficulty Move XQZT","category":"legs"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create movement: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/movements/"+id, token,
		`{"name":"Test Difficulty Move XQZT","category":"legs"}`)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PUT /admin/movements/%s: got %d, want 200", id, r2.StatusCode)
	}
	var updated map[string]any
	json.NewDecoder(r2.Body).Decode(&updated)
	if _, exists := updated["difficulty"]; exists {
		t.Error("difficulty should not be returned for catalog movements")
	}
}

func TestMovements_AdminList_SourceFilter(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	// Create two admin users: one acts as the trainer bot, one as a regular admin.
	trainerBotID := testutil.UserWithProfile(t, pool, "admin")
	adminID := testutil.UserWithProfile(t, pool, "admin")

	// Server configured so source=trainer-importer resolves to trainerBotID.
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		TrainerBotUserID: trainerBotID,
	})

	trainerToken := testutil.SignedToken(t, trainerBotID, testSecret)
	adminToken := testutil.SignedToken(t, adminID, testSecret)

	// Create one movement as trainer bot and one as regular admin.
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", trainerToken,
		`{"name":"Trainer Bot Movement XQZT","category":"strength"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create trainer bot movement: got %d", r1.StatusCode)
	}
	var trainerMovement map[string]any
	json.NewDecoder(r1.Body).Decode(&trainerMovement)
	trainerMovementID := trainerMovement["id"].(string)

	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", adminToken,
		`{"name":"Regular Admin Movement XQZT","category":"strength"}`)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusCreated {
		t.Fatalf("create admin movement: got %d", r2.StatusCode)
	}
	var adminMovement map[string]any
	json.NewDecoder(r2.Body).Decode(&adminMovement)
	adminMovementID := adminMovement["id"].(string)

	// Query with source=trainer-importer — only trainer bot's movement should appear.
	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements?source=trainer-importer", adminToken, "")
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/movements?source=trainer-importer: got %d, want 200", r3.StatusCode)
	}
	var filtered []map[string]any
	json.NewDecoder(r3.Body).Decode(&filtered)

	foundTrainer, foundAdmin := false, false
	for _, m := range filtered {
		if m["id"] == trainerMovementID {
			foundTrainer = true
		}
		if m["id"] == adminMovementID {
			foundAdmin = true
		}
	}
	if !foundTrainer {
		t.Error("source=trainer-importer: expected trainer bot movement, not found")
	}
	if foundAdmin {
		t.Error("source=trainer-importer: unexpected regular admin movement in results")
	}
}

func TestMovements_AdminList_CreatedAfterFilter(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Created After Movement XQZT","category":"strength"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create movement: got %d", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	movementID := created["id"].(string)

	// created_after in the past — movement should appear.
	past := time.Now().Add(-24 * time.Hour).UTC().Format(time.RFC3339)
	r2 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements?created_after="+past, token, "")
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/movements?created_after=past: got %d, want 200", r2.StatusCode)
	}
	var pastResults []map[string]any
	json.NewDecoder(r2.Body).Decode(&pastResults)
	found := false
	for _, m := range pastResults {
		if m["id"] == movementID {
			found = true
		}
	}
	if !found {
		t.Error("created_after=yesterday: movement not found in results")
	}

	// created_after in the future — movement should not appear.
	future := time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)
	r3 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements?created_after="+future, token, "")
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/movements?created_after=future: got %d, want 200", r3.StatusCode)
	}
	var futureResults []map[string]any
	json.NewDecoder(r3.Body).Decode(&futureResults)
	for _, m := range futureResults {
		if m["id"] == movementID {
			t.Error("created_after=tomorrow: movement should not appear")
		}
	}
}

func TestMovements_AdminList_CreatedAfterInvalidFormat(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements?created_after=not-a-date", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("GET /admin/movements?created_after=bad: got %d, want 400", resp.StatusCode)
	}
}

// ─── AdminPatch (movements) ───────────────────────────────────────────────────

func TestMovements_AdminPatch_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/movements/some-id", "", `{"name":"x"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PATCH /admin/movements/:id (no token): got %d, want 401", resp.StatusCode)
	}
}

func TestMovements_AdminPatch_Forbidden(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	regularID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, regularID, testSecret)

	resp := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/movements/some-id", token, `{"name":"x"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PATCH /admin/movements/:id (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestMovements_AdminPatch(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	// Create a movement to patch.
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Patch Test Move XQZT","category":"back"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/movements: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	// Patch name, category, video_url, and instructions.
	videoURL := "https://example.com/video.mp4"
	r2 := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/movements/"+id, token,
		`{"name":"Patched Name XQZT","category":"chest","video_url":"`+videoURL+`","instructions":["step 1","step 2"]}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /admin/movements/%s: got %d, want 200", id, r2.StatusCode)
	}
	var patched map[string]any
	if err := json.NewDecoder(r2.Body).Decode(&patched); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if patched["name"] != "Patched Name XQZT" {
		t.Errorf("name: got %v, want Patched Name XQZT", patched["name"])
	}
	if patched["category"] != "chest" {
		t.Errorf("category: got %v, want chest", patched["category"])
	}
	if patched["video_url"] != videoURL {
		t.Errorf("video_url: got %v, want %s", patched["video_url"], videoURL)
	}
	instructions, ok := patched["instructions"].([]any)
	if !ok || len(instructions) != 2 || instructions[0] != "step 1" || instructions[1] != "step 2" {
		t.Errorf("instructions: got %v, want [step 1 step 2]", patched["instructions"])
	}
}

func TestMovements_AdminPatch_PartialUpdate(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	// Create movement with video_url and instructions.
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Partial Patch Move XQZT","category":"legs","video_url":"https://original.example.com","instructions":["original cue"]}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/movements: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	// Patch only category — name, video_url, and instructions should be unchanged.
	r2 := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/movements/"+id, token,
		`{"category":"arms"}`)
	defer r2.Body.Close()

	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /admin/movements/%s (partial): got %d, want 200", id, r2.StatusCode)
	}
	var patched map[string]any
	json.NewDecoder(r2.Body).Decode(&patched)

	if patched["name"] != "Partial Patch Move XQZT" {
		t.Errorf("name should be unchanged: got %v", patched["name"])
	}
	if patched["category"] != "arms" {
		t.Errorf("category: got %v, want arms", patched["category"])
	}
	if patched["video_url"] != "https://original.example.com" {
		t.Errorf("video_url should be unchanged: got %v", patched["video_url"])
	}
}

func TestMovements_AdminPatch_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	resp := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/movements/00000000-0000-0000-0000-000000000000", token,
		`{"name":"Ghost"}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PATCH nonexistent movement: got %d, want 404", resp.StatusCode)
	}
}

func TestMovements_AdminPatch_WithNotes(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Notes Patch Move XQZT","category":"back"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/movements: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	r2 := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/movements/"+id, token,
		`{"notes":"Updated description for the movement."}`)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /admin/movements/%s with notes: got %d, want 200", id, r2.StatusCode)
	}
	var patched map[string]any
	json.NewDecoder(r2.Body).Decode(&patched)
	if patched["notes"] != "Updated description for the movement." {
		t.Errorf("notes: got %v, want 'Updated description for the movement.'", patched["notes"])
	}
}

func TestMovements_List_ExcludesRejected(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	adminToken := testutil.SignedToken(t, adminID, testSecret)

	// Create an approved movement.
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", adminToken,
		`{"name":"Approved Movement XQZT","category":"strength","catalog_status":"approved"}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("create approved movement: got %d", r1.StatusCode)
	}
	var approvedMov map[string]any
	json.NewDecoder(r1.Body).Decode(&approvedMov)
	approvedID := approvedMov["id"].(string)

	// Create a pending movement and reject it.
	r2 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", adminToken,
		`{"name":"Rejected Movement XQZT","category":"strength","catalog_status":"pending"}`)
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusCreated {
		t.Fatalf("create pending movement: got %d", r2.StatusCode)
	}
	var pendingMov map[string]any
	json.NewDecoder(r2.Body).Decode(&pendingMov)
	rejectedID := pendingMov["id"].(string)

	r3 := doRequest(t, "PUT", srv.URL+"/levitate/v1/admin/movements/"+rejectedID+"/reject", adminToken,
		`{"note":"test rejection"}`)
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("reject movement: got %d", r3.StatusCode)
	}

	userID := testutil.User(t, pool)
	userToken := testutil.SignedToken(t, userID, testSecret)

	// User-facing GET /movements must exclude the rejected movement.
	r4 := doRequest(t, "GET", srv.URL+"/levitate/v1/movements", userToken, "")
	defer r4.Body.Close()
	if r4.StatusCode != http.StatusOK {
		t.Fatalf("GET /movements: got %d, want 200", r4.StatusCode)
	}
	var userList []map[string]any
	json.NewDecoder(r4.Body).Decode(&userList)
	for _, m := range userList {
		if m["id"] == rejectedID {
			t.Errorf("GET /movements returned rejected movement — should be excluded")
		}
	}
	foundApproved := false
	for _, m := range userList {
		if m["id"] == approvedID {
			foundApproved = true
		}
	}
	if !foundApproved {
		t.Errorf("GET /movements did not return approved movement %s", approvedID)
	}

	// Public GET /movements/catalog must also exclude the rejected movement.
	r5 := doRequest(t, "GET", srv.URL+"/levitate/v1/movements/catalog", "", "")
	defer r5.Body.Close()
	if r5.StatusCode != http.StatusOK {
		t.Fatalf("GET /movements/catalog: got %d, want 200", r5.StatusCode)
	}
	var catalogResp struct {
		Movements []map[string]any `json:"movements"`
	}
	json.NewDecoder(r5.Body).Decode(&catalogResp)
	for _, m := range catalogResp.Movements {
		if m["id"] == rejectedID {
			t.Errorf("GET /movements/catalog returned rejected movement — should be excluded")
		}
	}

	// Admin list must include the rejected movement.
	r6 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements", adminToken, "")
	defer r6.Body.Close()
	if r6.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/movements: got %d, want 200", r6.StatusCode)
	}
	var adminList []map[string]any
	json.NewDecoder(r6.Body).Decode(&adminList)
	foundRejected := false
	for _, m := range adminList {
		if m["id"] == rejectedID {
			foundRejected = true
		}
	}
	if !foundRejected {
		t.Errorf("GET /admin/movements did not return rejected movement %s", rejectedID)
	}
}

func TestMovements_AdminPatch_MuscleLinks(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "movement_muscles", "movements", "user_profiles", "users")

	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	if _, err := pool.Exec(context.Background(),
		`INSERT INTO muscles (name, body_region) VALUES ('Patch Calves 1641', 'calves'), ('Patch Quads 1641', 'quadriceps'), ('Patch Glutes 1641', 'gluteal') ON CONFLICT (name) DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	r1 := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/movements", token,
		`{"name":"Muscle Patch Move XQZT","category":"legs","muscle_links":[{"name":"Patch Calves 1641","is_primary":true}]}`)
	defer r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/movements: got %d, want 201", r1.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(r1.Body).Decode(&created)
	id := created["id"].(string)

	patchLinks := func(body string) (int, map[string]any) {
		t.Helper()
		resp := doRequest(t, "PATCH", srv.URL+"/levitate/v1/admin/movements/"+id, token, body)
		defer resp.Body.Close()
		var out map[string]any
		json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	links := func(m map[string]any) []any {
		l, _ := m["muscle_links"].([]any)
		return l
	}

	// Replace: the old link goes, the new ones arrive with their roles.
	status, patched := patchLinks(`{"muscle_links":[{"name":"Patch Glutes 1641","is_primary":false},{"name":"Patch Quads 1641","is_primary":true}]}`)
	if status != http.StatusOK {
		t.Fatalf("PATCH muscle_links: got %d, want 200", status)
	}
	got := links(patched)
	if len(got) != 2 {
		t.Fatalf("muscle_links after replace: got %v, want 2 links", got)
	}
	first, second := got[0].(map[string]any), got[1].(map[string]any)
	if first["name"] != "Patch Quads 1641" || first["is_primary"] != true || first["body_region"] != "quadriceps" ||
		second["name"] != "Patch Glutes 1641" || second["is_primary"] != false || second["body_region"] != "gluteal" {
		t.Errorf("muscle_links after replace: got %v", got)
	}

	// Omitting muscle_links leaves them untouched.
	status, patched = patchLinks(`{"category":"glutes"}`)
	if status != http.StatusOK {
		t.Fatalf("PATCH without muscle_links: got %d, want 200", status)
	}
	if len(links(patched)) != 2 {
		t.Errorf("muscle_links after patch without field: got %v, want 2 links", links(patched))
	}

	// Unknown muscle, missing name, duplicate, and a non-boolean role are 400
	// and change nothing.
	for _, body := range []string{
		`{"muscle_links":[{"name":"No Such Muscle 1641","is_primary":true}]}`,
		`{"muscle_links":[{"muscle_id":"00000000-0000-0000-0000-000000000000","role":"primary"}]}`,
		`{"muscle_links":[{"name":"Patch Quads 1641","is_primary":true},{"name":"Patch Quads 1641","is_primary":false}]}`,
		`{"muscle_links":[{"name":"Patch Quads 1641","is_primary":"primary"}]}`,
	} {
		if status, _ := patchLinks(body); status != http.StatusBadRequest {
			t.Errorf("PATCH %s: got %d, want 400", body, status)
		}
	}
	r2 := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/movements/"+id, token, "")
	defer r2.Body.Close()
	var after map[string]any
	json.NewDecoder(r2.Body).Decode(&after)
	if len(links(after)) != 2 {
		t.Errorf("muscle_links after rejected patches: got %v, want 2 links", links(after))
	}

	// An empty array clears the links.
	status, patched = patchLinks(`{"muscle_links":[]}`)
	if status != http.StatusOK {
		t.Fatalf("PATCH empty muscle_links: got %d, want 200", status)
	}
	if len(links(patched)) != 0 {
		t.Errorf("muscle_links after clear: got %v, want none", links(patched))
	}
}
