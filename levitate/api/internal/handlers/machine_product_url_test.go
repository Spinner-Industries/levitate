package handlers_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func machineProductURLAdmin(t *testing.T) (string, string, string) {
	t.Helper()
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "machine_types", "user_profiles", "users")
	adminToken := testutil.SignedToken(t, testutil.UserWithProfile(t, pool, "admin"), testSecret)
	userToken := testutil.SignedToken(t, testutil.User(t, pool), testSecret)
	return srv.URL + "/levitate/v1", adminToken, userToken
}

func decodeMachine(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	var item map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return item
}

func TestMachineProductURL_AdminCreateUpdateAndClear(t *testing.T) {
	base, admin, _ := machineProductURLAdmin(t)
	const link = "https://www.lifefitness.com/en-us/catalog/strength-training/selectorized/insignia-series-row"

	created := doRequest(t, "POST", base+"/admin/machine-types", admin, `{"name":"Row","brand":"Life Fitness","product_url":"  `+link+`  "}`)
	defer created.Body.Close()
	if created.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/machine-types: got %d, want 201", created.StatusCode)
	}
	item := decodeMachine(t, created)
	if item["product_url"] != link {
		t.Fatalf("product_url = %v, want trimmed %s", item["product_url"], link)
	}
	id := item["id"].(string)

	// A client that predates the field (no product_url key) must not wipe it.
	kept := doRequest(t, "PUT", base+"/admin/machine-types/"+id, admin, `{"name":"Seated Row","brand":"Life Fitness"}`)
	defer kept.Body.Close()
	if got := decodeMachine(t, kept)["product_url"]; got != link {
		t.Errorf("update without product_url: got %v, want the link kept", got)
	}

	cleared := doRequest(t, "PUT", base+"/admin/machine-types/"+id, admin, `{"name":"Seated Row","product_url":""}`)
	defer cleared.Body.Close()
	if got := decodeMachine(t, cleared)["product_url"]; got != nil {
		t.Errorf("update with empty product_url: got %v, want null", got)
	}
}

func TestMachineProductURL_RejectsNonHTTPS(t *testing.T) {
	base, admin, _ := machineProductURLAdmin(t)
	for _, bad := range []string{"http://example.com/machine", "javascript:alert(1)", "example.com/machine", "https://"} {
		resp := doRequest(t, "POST", base+"/admin/machine-types", admin, `{"name":"Bad link","product_url":"`+bad+`"}`)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("product_url %q: got %d, want 400", bad, resp.StatusCode)
		}
	}
}

func TestMachineProductURL_UserSubmissionsCannotSetIt(t *testing.T) {
	base, _, user := machineProductURLAdmin(t)
	resp := doRequest(t, "POST", base+"/my-machine-types", user, `{"name":"My Rower","product_url":"https://example.com/rower"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /my-machine-types: got %d, want 201", resp.StatusCode)
	}
	if got := decodeMachine(t, resp)["product_url"]; got != nil {
		t.Errorf("user-created machine product_url = %v, want null (admin-only field)", got)
	}
}

func TestMachineProductURL_InPublicCatalog(t *testing.T) {
	base, admin, user := machineProductURLAdmin(t)
	const link = "https://www.roguefitness.com/rogue-echo-bike"
	created := doRequest(t, "POST", base+"/admin/machine-types", admin, `{"name":"Echo Bike","brand":"Rogue","product_url":"`+link+`"}`)
	created.Body.Close()

	resp := doRequest(t, "GET", base+"/machine-types", user, "")
	defer resp.Body.Close()
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, item := range items {
		if item["name"] == "Echo Bike" {
			if item["product_url"] != link {
				t.Errorf("public product_url = %v, want %s", item["product_url"], link)
			}
			return
		}
	}
	t.Fatal("Echo Bike missing from GET /machine-types")
}
