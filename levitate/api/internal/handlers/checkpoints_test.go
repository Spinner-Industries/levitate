package handlers_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ADR 031 Task 13: fixed-load AMRAP checkpoints.

func setupCheckpoints(t *testing.T) (srvURL, token string) {
	t.Helper()
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "amrap_checkpoints", "users")
	return srv.URL, testutil.SignedToken(t, testutil.User(t, pool), testSecret)
}

func scheduleCheckpoint(t *testing.T, srvURL, token, body string) map[string]any {
	t.Helper()
	resp := doRequest(t, "POST", srvURL+"/levitate/v1/checkpoints", token, body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("POST /checkpoints: got %d (%s), want 201", resp.StatusCode, b)
	}
	var c map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&c); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return c
}

const allConditionsMet = `"first_exercise":true,"same_warmup":true,"same_equipment_setting":true,"volume_reduced":true`

func TestCheckpoints_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	for _, tc := range []struct{ method, path string }{
		{"GET", "/checkpoints"},
		{"POST", "/checkpoints"},
		{"POST", "/checkpoints/00000000-0000-0000-0000-000000000000/result"},
		{"DELETE", "/checkpoints/00000000-0000-0000-0000-000000000000"},
	} {
		resp := doRequest(t, tc.method, srv.URL+"/levitate/v1"+tc.path, "", "{}")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without token: got %d, want 401", tc.method, tc.path, resp.StatusCode)
		}
	}
}

func TestCheckpoints_ListOffersEverySlotInitially(t *testing.T) {
	srvURL, token := setupCheckpoints(t)

	var slots []map[string]any
	getJSON(t, srvURL+"/levitate/v1/checkpoints", token, &slots)
	if len(slots) != 3 {
		t.Fatalf("got %v, want 3 slots", slots)
	}
	for i, want := range []string{"lower", "upper_push", "upper_pull"} {
		if slots[i]["slot"] != want || slots[i]["offered"] != true || slots[i]["scheduled"] != nil {
			t.Errorf("slot %d = %v, want offered %s", i, slots[i], want)
		}
	}
}

func TestCheckpoints_ScheduleInvalid(t *testing.T) {
	srvURL, token := setupCheckpoints(t)
	for _, body := range []string{
		`not json`,
		`{"slot":"core","movement_name":"Plank","load":10,"load_unit":"kg","scheduled_for":"2026-10-12T09:00:00Z"}`,
		`{"slot":"lower","movement_name":"Squat","load":-1,"load_unit":"kg","scheduled_for":"2026-10-12T09:00:00Z"}`,
	} {
		resp := doRequest(t, "POST", srvURL+"/levitate/v1/checkpoints", token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("POST %s: got %d, want 400", body, resp.StatusCode)
		}
	}
}

func TestCheckpoints_ScheduleRecordAndRefuseWithinSixWeeks(t *testing.T) {
	srvURL, token := setupCheckpoints(t)
	first := time.Now().UTC().AddDate(0, 0, -10).Format(time.RFC3339)
	c := scheduleCheckpoint(t, srvURL, token, fmt.Sprintf(
		`{"slot":"lower","movement_name":"Squat","load":100,"load_unit":"kg","equipment_setting":"pins 4","warmup":"bar x10","scheduled_for":%q}`, first))

	resp := doRequest(t, "POST", srvURL+"/levitate/v1/checkpoints", token, fmt.Sprintf(
		`{"slot":"lower","movement_name":"Squat","load":100,"load_unit":"kg","scheduled_for":%q}`, first))
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("second scheduled checkpoint in a slot: got %d, want 409", resp.StatusCode)
	}

	resp = doRequest(t, "POST", srvURL+"/levitate/v1/checkpoints/"+c["id"].(string)+"/result", token,
		fmt.Sprintf(`{"reps":12,"performed_at":%q,"local_minute":540,%s}`, first, allConditionsMet))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST result: got %d, want 200", resp.StatusCode)
	}
	var done map[string]any
	json.NewDecoder(resp.Body).Decode(&done)
	if done["status"] != "completed" || done["reps"] != float64(12) || done["comparable"] != true {
		t.Errorf("result = %v, want a comparable 12-rep checkpoint", done)
	}

	var slots []map[string]any
	getJSON(t, srvURL+"/levitate/v1/checkpoints", token, &slots)
	if slots[0]["offered"] != false || slots[0]["next_eligible_at"] == nil || len(slots[0]["history"].([]any)) != 1 {
		t.Errorf("lower slot = %v, want not offered with one result", slots[0])
	}

	resp2 := doRequest(t, "POST", srvURL+"/levitate/v1/checkpoints", token, fmt.Sprintf(
		`{"slot":"lower","scheduled_for":%q}`, time.Now().UTC().AddDate(0, 0, 7).Format(time.RFC3339)))
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusConflict {
		t.Errorf("checkpoint 17 days after the last: got %d, want 409", resp2.StatusCode)
	}
}

func TestCheckpoints_RecordWarnsBeforeRecordingANonComparableResult(t *testing.T) {
	srvURL, token := setupCheckpoints(t)
	c := scheduleCheckpoint(t, srvURL, token, fmt.Sprintf(
		`{"slot":"upper_push","movement_name":"Bench","load":80,"load_unit":"kg","scheduled_for":%q}`, time.Now().UTC().Format(time.RFC3339)))
	url := srvURL + "/levitate/v1/checkpoints/" + c["id"].(string) + "/result"

	resp := doRequest(t, "POST", url, token, `{"reps":8,"local_minute":600,"first_exercise":false,"same_warmup":true,"same_equipment_setting":true,"volume_reduced":true}`)
	var warned map[string]any
	json.NewDecoder(resp.Body).Decode(&warned)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("unmet condition: got %d, want 422", resp.StatusCode)
	}
	if w, _ := warned["warnings"].([]any); len(w) != 1 || w[0] != "not_first_exercise" {
		t.Errorf("warnings = %v, want [not_first_exercise]", warned["warnings"])
	}

	resp = doRequest(t, "POST", url, token, `{"reps":8,"local_minute":600,"first_exercise":false,"same_warmup":true,"same_equipment_setting":true,"volume_reduced":true,"acknowledge_warnings":true}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("acknowledged: got %d, want 200", resp.StatusCode)
	}
	var done map[string]any
	json.NewDecoder(resp.Body).Decode(&done)
	if done["comparable"] != false {
		t.Errorf("acknowledged result = %v, want comparable false", done)
	}
}

func TestCheckpoints_RecordInvalidAndNotFound(t *testing.T) {
	srvURL, token := setupCheckpoints(t)
	c := scheduleCheckpoint(t, srvURL, token, fmt.Sprintf(
		`{"slot":"upper_pull","movement_name":"Row","load":60,"load_unit":"kg","scheduled_for":%q}`, time.Now().UTC().Format(time.RFC3339)))

	for _, tc := range []struct {
		id, body string
		want     int
	}{
		{c["id"].(string), `{"reps":-1,` + allConditionsMet + `}`, http.StatusBadRequest},
		{c["id"].(string), `{"reps":5,"local_minute":1440,` + allConditionsMet + `}`, http.StatusBadRequest},
		{"00000000-0000-0000-0000-000000000000", `{"reps":5,` + allConditionsMet + `}`, http.StatusNotFound},
		{"not-a-uuid", `{"reps":5}`, http.StatusNotFound},
	} {
		resp := doRequest(t, "POST", srvURL+"/levitate/v1/checkpoints/"+tc.id+"/result", token, tc.body)
		resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Errorf("POST result %s %s: got %d, want %d", tc.id, tc.body, resp.StatusCode, tc.want)
		}
	}
}

func TestCheckpoints_Cancel(t *testing.T) {
	srvURL, token := setupCheckpoints(t)
	c := scheduleCheckpoint(t, srvURL, token, fmt.Sprintf(
		`{"slot":"lower","movement_name":"Squat","load":100,"load_unit":"kg","scheduled_for":%q}`, time.Now().UTC().Format(time.RFC3339)))
	url := srvURL + "/levitate/v1/checkpoints/" + c["id"].(string)

	resp := doRequest(t, "DELETE", url, token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE: got %d, want 204", resp.StatusCode)
	}
	resp = doRequest(t, "DELETE", url, token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("DELETE again: got %d, want 404", resp.StatusCode)
	}
}
