package handlers_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestWeeklyTrainingTargets_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	for _, c := range []struct{ method, path string }{
		{"GET", "/levitate/v1/weekly-training-targets"},
		{"POST", "/levitate/v1/weekly-training-targets"},
		{"PUT", "/levitate/v1/weekly-training-targets/00000000-0000-0000-0000-000000000001"},
		{"DELETE", "/levitate/v1/weekly-training-targets/00000000-0000-0000-0000-000000000001"},
	} {
		resp := doRequest(t, c.method, srv.URL+c.path, "", `{}`)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s (no token): got %d, want 401", c.method, c.path, resp.StatusCode)
		}
	}
}

func TestWeeklyTrainingTargets_CRUD(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "weekly_training_targets", "scheduled_workouts", "queued_workouts", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	base := srv.URL + "/levitate/v1/weekly-training-targets"

	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	otherToken := testutil.SignedToken(t, otherID, testSecret)

	resp := doRequest(t, "POST", base, token, `{"kind":"body_area","body_area":"legs","unit":"sessions","min_per_week":3,"notes":"Legs 3 days a week"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: got %d, want 201", resp.StatusCode)
	}
	var created struct {
		ID   string `json:"id"`
		Kind string `json:"kind"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil || created.Kind != "body_area" {
		t.Fatalf("created = %+v (%v)", created, err)
	}

	for _, c := range []struct {
		name, method, url, token, body string
		want                           int
	}{
		{"unknown body area", "POST", base, token, `{"kind":"body_area","body_area":"arms","unit":"sessions","min_per_week":1}`, http.StatusBadRequest},
		{"min above max", "POST", base, token, `{"kind":"body_area","body_area":"pull","unit":"sets","min_per_week":5,"max_per_week":2}`, http.StatusBadRequest},
		{"duplicate", "POST", base, token, `{"kind":"body_area","body_area":"legs","unit":"sessions","max_per_week":4}`, http.StatusConflict},
		{"unknown family", "POST", base, token, `{"kind":"family","family_id":"00000000-0000-0000-0000-000000000000","unit":"sets","min_per_week":2}`, http.StatusBadRequest},
		{"update", "PUT", base + "/" + created.ID, token, `{"kind":"body_area","body_area":"legs","unit":"sessions","min_per_week":2,"max_per_week":3}`, http.StatusOK},
		{"update another user's", "PUT", base + "/" + created.ID, otherToken, `{"kind":"body_area","body_area":"legs","unit":"sessions","min_per_week":2}`, http.StatusNotFound},
		{"delete another user's", "DELETE", base + "/" + created.ID, otherToken, ``, http.StatusNotFound},
		{"bad id", "DELETE", base + "/nope", token, ``, http.StatusNotFound},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := doRequest(t, c.method, c.url, c.token, c.body)
			r.Body.Close()
			if r.StatusCode != c.want {
				t.Errorf("got %d, want %d", r.StatusCode, c.want)
			}
		})
	}

	list := doRequest(t, "GET", base, token, "")
	defer list.Body.Close()
	var targets []struct {
		MinPerWeek *int `json:"min_per_week"`
		MaxPerWeek *int `json:"max_per_week"`
	}
	if err := json.NewDecoder(list.Body).Decode(&targets); err != nil || len(targets) != 1 || *targets[0].MaxPerWeek != 3 {
		t.Fatalf("list = %+v (%v), want the updated legs target", targets, err)
	}

	plan := doRequest(t, "GET", srv.URL+"/levitate/v1/week-plan?week_start=2026-12-14", token, "")
	defer plan.Body.Close()
	var body struct {
		Targets []struct {
			ID     string `json:"id"`
			Actual int    `json:"actual"`
			Status string `json:"status"`
		} `json:"targets"`
	}
	if err := json.NewDecoder(plan.Body).Decode(&body); err != nil || len(body.Targets) != 1 || body.Targets[0].ID != created.ID ||
		body.Targets[0].Actual != 0 || body.Targets[0].Status != "under" {
		t.Errorf("week plan targets = %+v (%v), want the legs target at 0, under", body.Targets, err)
	}

	del := doRequest(t, "DELETE", base+"/"+created.ID, token, "")
	del.Body.Close()
	if del.StatusCode != http.StatusNoContent {
		t.Errorf("delete: got %d, want 204", del.StatusCode)
	}
}

// A target names only a movement or family the caller can see: approved, or
// their own custom one, and not deleted. Anything else is refused as if it
// did not exist, so its name never reaches the caller.
func TestWeeklyTrainingTargets_SubjectMustBeVisible(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "weekly_training_targets", "exercise_families", "movements", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	base := srv.URL + "/levitate/v1/weekly-training-targets"
	ctx := context.Background()

	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)
	insertID := func(query string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, query+` RETURNING id`, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	othersMovement := insertID(`INSERT INTO movements (name, is_custom, catalog_status, created_by) VALUES ('Secret Lift', true, 'private', $1)`, otherID)
	othersFamily := insertID(`INSERT INTO exercise_families (name, is_custom, catalog_status, created_by) VALUES ('Secret Family', true, 'private', $1)`, otherID)
	pendingFamily := insertID(`INSERT INTO exercise_families (name, is_custom, catalog_status) VALUES ('Pending Family', false, 'pending')`)
	deletedFamily := insertID(`INSERT INTO exercise_families (name, is_custom, catalog_status, deleted_at) VALUES ('Deleted Family', false, 'approved', now())`)
	ownFamily := insertID(`INSERT INTO exercise_families (name, is_custom, catalog_status, created_by) VALUES ('My Family', true, 'private', $1)`, userID)
	ownMovement := insertID(`INSERT INTO movements (name, is_custom, catalog_status, created_by) VALUES ('My Lift', true, 'private', $1)`, userID)

	target := func(kind, field, id string) string {
		return `{"kind":"` + kind + `","` + field + `":"` + id + `","unit":"sets","min_per_week":2}`
	}
	for _, c := range []struct {
		name, body string
		want       int
	}{
		{"another user's private movement", target("movement", "movement_id", othersMovement), http.StatusBadRequest},
		{"another user's private family", target("family", "family_id", othersFamily), http.StatusBadRequest},
		{"unapproved family", target("family", "family_id", pendingFamily), http.StatusBadRequest},
		{"deleted family", target("family", "family_id", deletedFamily), http.StatusBadRequest},
		{"own custom family", target("family", "family_id", ownFamily), http.StatusCreated},
		{"own custom movement", target("movement", "movement_id", ownMovement), http.StatusCreated},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := doRequest(t, "POST", base, token, c.body)
			defer r.Body.Close()
			if r.StatusCode != c.want {
				t.Fatalf("got %d, want %d", r.StatusCode, c.want)
			}
			if body, _ := io.ReadAll(r.Body); strings.Contains(string(body), "Secret") {
				t.Errorf("response names the hidden subject: %s", body)
			}
		})
	}

	// Moving an existing target onto a hidden subject is refused the same way.
	list := doRequest(t, "GET", base, token, "")
	defer list.Body.Close()
	var targets []struct {
		ID          string `json:"id"`
		SubjectName string `json:"subject_name"`
	}
	if err := json.NewDecoder(list.Body).Decode(&targets); err != nil || len(targets) != 2 {
		t.Fatalf("list = %+v (%v), want the two own targets", targets, err)
	}
	r := doRequest(t, "PUT", base+"/"+targets[0].ID, token, target("family", "family_id", othersFamily))
	r.Body.Close()
	if r.StatusCode != http.StatusBadRequest {
		t.Errorf("update onto another user's family: got %d, want 400", r.StatusCode)
	}

	// A subject deleted after the target was set no longer gives its name.
	if _, err := pool.Exec(ctx, `UPDATE exercise_families SET deleted_at = now() WHERE id = $1`, ownFamily); err != nil {
		t.Fatal(err)
	}
	list2 := doRequest(t, "GET", base, token, "")
	defer list2.Body.Close()
	if body, _ := io.ReadAll(list2.Body); strings.Contains(string(body), "My Family") {
		t.Errorf("list still names the deleted family: %s", body)
	}
}
