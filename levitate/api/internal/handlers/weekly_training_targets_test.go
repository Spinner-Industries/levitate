package handlers_test

import (
	"encoding/json"
	"net/http"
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
