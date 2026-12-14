package handlers_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// ADR 055 / #2251: the admin pose queue and editor endpoints.

type poseEntry struct {
	Kind         string          `json:"kind"`
	ID           string          `json:"id"`
	MovementID   *string         `json:"movement_id"`
	Pose         json.RawMessage `json:"pose"`
	PoseStatus   string          `json:"pose_status"`
	Inherits     bool            `json:"inherits"`
	ResolvedPose json.RawMessage `json:"resolved_pose"`
	MovementPose json.RawMessage `json:"movement_pose"`
}

func (f familySlotFixture) poseQueue(t *testing.T, query string) ([]poseEntry, int) {
	t.Helper()
	resp := doRequest(t, "GET", f.srvURL+"/levitate/v1/admin/poses?"+query, f.adminToken, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/poses?%s: got %d, want 200", query, resp.StatusCode)
	}
	var body struct {
		Poses []poseEntry `json:"poses"`
		Total int         `json:"total"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body.Poses, body.Total
}

func (f familySlotFixture) putPose(t *testing.T, path, body string) (int, poseEntry) {
	t.Helper()
	resp := doRequest(t, "PUT", f.srvURL+"/levitate/v1"+path, f.adminToken, body)
	defer resp.Body.Close()
	var e poseEntry
	if resp.StatusCode == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&e); err != nil {
			t.Fatal(err)
		}
	}
	return resp.StatusCode, e
}

func isNull(raw json.RawMessage) bool { return len(raw) == 0 || string(raw) == "null" }

func TestAdminPoses_QueueAndEditor(t *testing.T) {
	f := setupFamilySlotFixture(t)
	pattern := "pattern=" + f.movementID

	// Before any pose: the movement, then its two catalog families, which
	// wait for a verdict.
	entries, total := f.poseQueue(t, pattern)
	if total != 3 || len(entries) != 3 {
		t.Fatalf("queue = %d entries of %d, want 3: %+v", len(entries), total, entries)
	}
	if e := entries[0]; e.Kind != "movement" || e.ID != f.movementID || e.Inherits || !isNull(e.Pose) || !isNull(e.MovementPose) {
		t.Errorf("first entry = %+v, want the movement with no pose", e)
	}
	if e := entries[1]; e.Kind != "family" || e.ID != f.familyID || e.Inherits || !isNull(e.ResolvedPose) || e.PoseStatus != "generated" {
		t.Errorf("second entry = %+v, want family %s generated, inheriting nothing", e, f.familyID)
	}
	if entries[2].ID != f.otherFamilyID {
		t.Errorf("third entry = %s, want family %s", entries[2].ID, f.otherFamilyID)
	}

	// Saving a movement's pose from the editor marks it reviewed. #3259: its
	// families report their own status and resolve to nothing until each has
	// a verdict, so both still need review.
	status, mv := f.putPose(t, "/admin/movements/"+f.movementID+"/pose", fmt.Sprintf(`{"pose":%s}`, testPoseV2))
	if status != http.StatusOK {
		t.Fatalf("PUT movement pose: got %d, want 200", status)
	}
	if mv.Kind != "movement" || mv.PoseStatus != "reviewed" || isNull(mv.Pose) || mv.Inherits {
		t.Errorf("PUT movement pose = %+v, want a reviewed pose", mv)
	}
	entries, _ = f.poseQueue(t, pattern)
	if e := entries[1]; e.Inherits || !isNull(e.Pose) || !isNull(e.ResolvedPose) || e.PoseStatus != "generated" || isNull(e.MovementPose) {
		t.Errorf("unreviewed family = %+v, want generated, resolving to nothing, with the movement's pose to judge", e)
	}
	entries, total = f.poseQueue(t, pattern+"&status=generated")
	if total != 2 || len(entries) != 2 || entries[0].ID != f.familyID || entries[1].ID != f.otherFamilyID {
		t.Errorf("generated queue = %+v (total %d), want both families", entries, total)
	}
	_, body := f.do(t, "GET", "/exercise-families/"+f.familyID, f.token, "")
	if body["pose"] != nil || body["pose_source"] != nil {
		t.Errorf("unreviewed public family = pose %v source %v, want none", body["pose"], body["pose_source"])
	}

	// "Use the movement's figure": reviewed with no pose of its own, the
	// family inherits and leaves the generated queue.
	resp := doRequest(t, "DELETE", f.srvURL+"/levitate/v1/admin/exercise-families/"+f.otherFamilyID+"/pose", f.adminToken, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE family pose: got %d, want 200", resp.StatusCode)
	}
	var verdict poseEntry
	if err := json.NewDecoder(resp.Body).Decode(&verdict); err != nil {
		t.Fatal(err)
	}
	if !verdict.Inherits || !isNull(verdict.Pose) || isNull(verdict.ResolvedPose) || verdict.PoseStatus != "reviewed" {
		t.Errorf("use the movement's figure = %+v, want it reviewed, inheriting the movement's pose", verdict)
	}
	entries, total = f.poseQueue(t, pattern+"&status=generated")
	if total != 1 || len(entries) != 1 || entries[0].ID != f.familyID {
		t.Errorf("generated queue = %+v (total %d), want only family %s", entries, total, f.familyID)
	}
	_, body = f.do(t, "GET", "/exercise-families/"+f.otherFamilyID, f.token, "")
	if body["pose"] == nil || body["pose_source"] != "movement" {
		t.Errorf("reviewed public family = pose %v source %v, want the movement's", body["pose"], body["pose_source"])
	}

	// A family override, saved as still generated.
	status, fam := f.putPose(t, "/admin/exercise-families/"+f.familyID+"/pose",
		fmt.Sprintf(`{"pose":%s,"status":"generated"}`, testPoseV2Unloaded))
	if status != http.StatusOK {
		t.Fatalf("PUT family pose: got %d, want 200", status)
	}
	if fam.Kind != "family" || fam.Inherits || isNull(fam.Pose) || fam.PoseStatus != "generated" {
		t.Errorf("PUT family pose = %+v, want a generated override", fam)
	}
	entries, total = f.poseQueue(t, pattern+"&status=generated")
	if total != 1 || len(entries) != 1 || entries[0].ID != f.familyID || entries[0].Inherits || isNull(entries[0].ResolvedPose) {
		t.Errorf("generated queue = %+v (total %d), want the overriding family", entries, total)
	}
	_, body = f.do(t, "GET", "/exercise-families/"+f.familyID, f.token, "")
	if body["pose_source"] != "family" {
		t.Errorf("family pose_source = %v, want family", body["pose_source"])
	}

	// Paging.
	entries, total = f.poseQueue(t, pattern+"&limit=1&offset=1")
	if total != 3 || len(entries) != 1 || entries[0].ID != f.familyID {
		t.Errorf("page 2 = %+v (total %d), want family %s of 3", entries, total, f.familyID)
	}
	if entries, total = f.poseQueue(t, pattern+"&offset=10"); total != 3 || len(entries) != 0 {
		t.Errorf("past the end = %d entries, total %d; want 0 of 3", len(entries), total)
	}

	// Clearing the override inherits again: the same verdict.
	resp = doRequest(t, "DELETE", f.srvURL+"/levitate/v1/admin/exercise-families/"+f.familyID+"/pose", f.adminToken, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE family pose: got %d, want 200", resp.StatusCode)
	}
	var cleared poseEntry
	if err := json.NewDecoder(resp.Body).Decode(&cleared); err != nil {
		t.Fatal(err)
	}
	if !cleared.Inherits || !isNull(cleared.Pose) || isNull(cleared.ResolvedPose) || cleared.PoseStatus != "reviewed" {
		t.Errorf("cleared family = %+v, want it inheriting the movement's reviewed pose", cleared)
	}
	_, body = f.do(t, "GET", "/exercise-families/"+f.familyID, f.token, "")
	if body["pose_source"] != "movement" {
		t.Errorf("family pose_source after clear = %v, want movement", body["pose_source"])
	}
}

func TestAdminPoses_Errors(t *testing.T) {
	f := setupFamilySlotFixture(t)
	movementPath := "/admin/movements/" + f.movementID + "/pose"
	familyPath := "/admin/exercise-families/" + f.familyID + "/pose"
	valid := fmt.Sprintf(`{"pose":%s}`, testPoseV2)

	for _, c := range []struct{ method, path, body string }{
		{"GET", "/admin/poses", ""},
		{"PUT", movementPath, valid},
		{"PUT", familyPath, valid},
		{"DELETE", familyPath, ""},
	} {
		if status, _ := f.do(t, c.method, c.path, "", c.body); status != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: got %d, want 401", c.method, c.path, status)
		}
		if status, _ := f.do(t, c.method, c.path, f.token, c.body); status != http.StatusForbidden {
			t.Errorf("%s %s as a user: got %d, want 403", c.method, c.path, status)
		}
	}

	for _, query := range []string{"status=done", "pattern=nope", "limit=0", "limit=500", "offset=-1"} {
		if status, _ := f.do(t, "GET", "/admin/poses?"+query, f.adminToken, ""); status != http.StatusBadRequest {
			t.Errorf("GET /admin/poses?%s: got %d, want 400", query, status)
		}
	}

	missingJoint := strings.Replace(testPoseV2, `"lhl":[76,150,72],`, "", 1)
	for _, c := range []struct{ name, body string }{
		{"not json", `{"pose":`},
		{"no pose", `{"status":"reviewed"}`},
		{"null pose", `{"pose":null}`},
		{"missing joint", fmt.Sprintf(`{"pose":%s}`, missingJoint)},
		{"one frame", `{"pose":{"v":2,"frames":[{}],"load":"none","trace":[],"yaw":0}}`},
		{"a v1 pose", fmt.Sprintf(`{"pose":%s}`, testPose)},
		{"fractional yaw", fmt.Sprintf(`{"pose":%s}`, strings.Replace(testPoseV2, `"yaw":0`, `"yaw":0.5`, 1))},
		{"bad status", fmt.Sprintf(`{"pose":%s,"status":"approved"}`, testPoseV2)},
		{"none with a pose", fmt.Sprintf(`{"pose":%s,"status":"none"}`, testPoseV2)},
	} {
		for _, path := range []string{movementPath, familyPath} {
			if status, _ := f.putPose(t, path, c.body); status != http.StatusBadRequest {
				t.Errorf("PUT %s %s: got %d, want 400", path, c.name, status)
			}
		}
	}
	if status, _ := f.putPose(t, "/admin/movements/nope/pose", valid); status != http.StatusBadRequest {
		t.Errorf("PUT a non-UUID movement: got %d, want 400", status)
	}
	if status, _ := f.putPose(t, "/admin/movements/"+uuid.NewString()+"/pose", valid); status != http.StatusNotFound {
		t.Errorf("PUT an unknown movement: got %d, want 404", status)
	}
	if status, _ := f.putPose(t, "/admin/exercise-families/"+uuid.NewString()+"/pose", valid); status != http.StatusNotFound {
		t.Errorf("PUT an unknown family: got %d, want 404", status)
	}
	if status, _ := f.do(t, "DELETE", "/admin/exercise-families/"+uuid.NewString()+"/pose", f.adminToken, ""); status != http.StatusNotFound {
		t.Errorf("DELETE an unknown family's pose: got %d, want 404", status)
	}
	if status, _ := f.do(t, "DELETE", "/admin/exercise-families/nope/pose", f.adminToken, ""); status != http.StatusBadRequest {
		t.Errorf("DELETE a non-UUID family's pose: got %d, want 400", status)
	}

	// Nothing above was stored.
	entries, _ := f.poseQueue(t, "pattern="+f.movementID)
	for _, e := range entries {
		if !isNull(e.Pose) {
			t.Errorf("%s %s has pose %s after only rejected writes", e.Kind, e.ID, e.Pose)
		}
	}
}

// #2255: the editor loads one entry, and "revert to generated" restores the
// pose last saved as generated after a reviewed save has replaced it.
func TestAdminPoses_GetAndGenerated(t *testing.T) {
	f := setupFamilySlotFixture(t)
	movementPath := "/admin/poses/movement/" + f.movementID

	status, body := f.do(t, "GET", movementPath, f.adminToken, "")
	if status != http.StatusOK {
		t.Fatalf("GET %s: got %d, want 200", movementPath, status)
	}
	if body["kind"] != "movement" || body["id"] != f.movementID || body["pose"] != nil || body["generated_pose"] != nil {
		t.Errorf("GET movement = %v, want the movement with no pose", body)
	}

	if status, _ := f.putPose(t, "/admin/movements/"+f.movementID+"/pose",
		fmt.Sprintf(`{"pose":%s,"status":"generated"}`, testPoseV2Unloaded)); status != http.StatusOK {
		t.Fatalf("PUT generated pose: got %d, want 200", status)
	}
	if status, _ := f.putPose(t, "/admin/movements/"+f.movementID+"/pose",
		fmt.Sprintf(`{"pose":%s}`, testPoseV2)); status != http.StatusOK {
		t.Fatalf("PUT reviewed pose: got %d, want 200", status)
	}
	_, body = f.do(t, "GET", movementPath, f.adminToken, "")
	if body["pose_status"] != "reviewed" {
		t.Errorf("pose_status = %v, want reviewed", body["pose_status"])
	}
	if pose, _ := body["pose"].(map[string]any); pose == nil || pose["load"] != "barbell" {
		t.Errorf("pose = %v, want the reviewed pose (a barbell)", body["pose"])
	}
	if gen, _ := body["generated_pose"].(map[string]any); gen == nil || gen["load"] != "none" {
		t.Errorf("generated_pose = %v, want the pose saved as generated (no load)", body["generated_pose"])
	}

	familyPath := "/admin/poses/family/" + f.familyID
	status, body = f.do(t, "GET", familyPath, f.adminToken, "")
	if status != http.StatusOK || body["kind"] != "family" || body["inherits"] != false || body["movement_id"] != f.movementID ||
		body["pose_status"] != "generated" || body["resolved_pose"] != nil {
		t.Errorf("GET %s = %d %v, want the family under %s awaiting a verdict", familyPath, status, body, f.movementID)
	}
	if mp, _ := body["movement_pose"].(map[string]any); mp == nil || mp["load"] != "barbell" {
		t.Errorf("movement_pose = %v, want the movement's reviewed pose to judge by", body["movement_pose"])
	}

	for _, c := range []struct {
		path  string
		token string
		want  int
	}{
		{movementPath, "", http.StatusUnauthorized},
		{movementPath, f.token, http.StatusForbidden},
		{"/admin/poses/exercise/" + f.movementID, f.adminToken, http.StatusBadRequest},
		{"/admin/poses/movement/nope", f.adminToken, http.StatusBadRequest},
		{"/admin/poses/movement/" + uuid.NewString(), f.adminToken, http.StatusNotFound},
		{"/admin/poses/family/" + f.movementID, f.adminToken, http.StatusNotFound},
	} {
		if status, _ := f.do(t, "GET", c.path, c.token, ""); status != c.want {
			t.Errorf("GET %s: got %d, want %d", c.path, status, c.want)
		}
	}
}

// #3134: "No figure" clears an entry's pose and keeps its generated one; a
// family marked none stops inheriting, and a movement marked none takes its
// inheriting families with it.
func TestAdminPoses_NoFigure(t *testing.T) {
	f := setupFamilySlotFixture(t)
	movementPath := "/admin/movements/" + f.movementID + "/pose"
	familyPath := "/admin/exercise-families/" + f.familyID + "/pose"
	pattern := "pattern=" + f.movementID

	if status, _ := f.putPose(t, movementPath, fmt.Sprintf(`{"pose":%s}`, testPoseV2)); status != http.StatusOK {
		t.Fatalf("PUT movement pose: got %d, want 200", status)
	}
	if status, _ := f.putPose(t, familyPath, fmt.Sprintf(`{"pose":%s,"status":"generated"}`, testPoseV2Unloaded)); status != http.StatusOK {
		t.Fatalf("PUT family pose: got %d, want 200", status)
	}

	status, fam := f.putPose(t, familyPath, `{"status":"none"}`)
	if status != http.StatusOK {
		t.Fatalf("PUT family none: got %d, want 200", status)
	}
	if fam.PoseStatus != "none" || !isNull(fam.Pose) || fam.Inherits || !isNull(fam.ResolvedPose) {
		t.Errorf("family none = %+v, want no pose, not inheriting", fam)
	}
	_, body := f.do(t, "GET", "/admin/poses/family/"+f.familyID, f.adminToken, "")
	if gen, _ := body["generated_pose"].(map[string]any); gen == nil || gen["load"] != "none" {
		t.Errorf("generated_pose = %v, want the pose saved as generated, kept", body["generated_pose"])
	}
	_, body = f.do(t, "GET", "/exercise-families/"+f.familyID, f.token, "")
	if body["pose"] != nil || body["pose_source"] != nil {
		t.Errorf("public family = pose %v source %v, want none, not the movement's", body["pose"], body["pose_source"])
	}
	entries, total := f.poseQueue(t, pattern+"&status=none")
	if total != 1 || len(entries) != 1 || entries[0].ID != f.familyID {
		t.Errorf("none queue = %+v (total %d), want the family", entries, total)
	}

	// Revert to generated brings the figure back.
	revert := fmt.Sprintf(`{"pose":%s,"status":"generated"}`, testPoseV2Unloaded)
	if status, fam = f.putPose(t, familyPath, revert); status != http.StatusOK || fam.PoseStatus != "generated" || isNull(fam.Pose) {
		t.Errorf("revert = %d %+v, want the generated pose back", status, fam)
	}
	_, body = f.do(t, "GET", "/exercise-families/"+f.familyID, f.token, "")
	if body["pose_source"] != "family" {
		t.Errorf("family pose_source after revert = %v, want family", body["pose_source"])
	}

	// A movement marked none: no pose for it or for the family inheriting it.
	if status, _ := f.do(t, "DELETE", "/admin/exercise-families/"+f.otherFamilyID+"/pose", f.adminToken, ""); status != http.StatusOK {
		t.Fatalf("DELETE other family pose: got %d, want 200", status)
	}
	status, mv := f.putPose(t, movementPath, `{"status":"none","pose":null}`)
	if status != http.StatusOK || mv.PoseStatus != "none" || !isNull(mv.Pose) || !isNull(mv.ResolvedPose) {
		t.Fatalf("PUT movement none = %d %+v, want no pose", status, mv)
	}
	entries, _ = f.poseQueue(t, pattern)
	for _, e := range entries {
		if e.ID == f.otherFamilyID && (!e.Inherits || !isNull(e.ResolvedPose) || e.PoseStatus != "reviewed") {
			t.Errorf("inheriting family = %+v, want it reviewed, inheriting the movement's none", e)
		}
		if e.ID == f.familyID && isNull(e.ResolvedPose) {
			t.Errorf("family with its own pose = %+v, want it still shown", e)
		}
	}
	_, body = f.do(t, "GET", "/exercise-families/"+f.otherFamilyID, f.token, "")
	if body["pose"] != nil || body["pose_source"] != nil {
		t.Errorf("inheriting public family = pose %v source %v, want none", body["pose"], body["pose_source"])
	}
}
