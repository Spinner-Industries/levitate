package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// ADR 055: movement and family payloads carry the resolved pose.

const testPose = `{"v":1,"load":true,"trace":["load","hip"],"frames":[
	{"h":[80,20],"s":[80,40],"e":[82,60],"w":[84,80],"p":[78,90],"k":[80,120],"a":[80,145],"hl":[76,150],"t":[92,150],"load":[84,80]},
	{"h":[80,30],"s":[80,50],"e":[82,70],"w":[84,90],"p":[78,90],"k":[80,120],"a":[80,145],"hl":[76,150],"t":[92,150],"load":[84,90]}]}`

// testPoseV2 is testPose lifted to v2 (ADR 065), and testPoseV2Unloaded the
// same figure with no load.
const testPoseV2 = `{"v":2,"load":"barbell","trace":["load","hip"],"yaw":0,"frames":[
	{"h":[80,20,80],"rs":[80,40,94],"re":[82,60,94],"rw":[84,80,94],"rp":[78,90,88],"rk":[80,120,88],"ra":[80,145,88],"rhl":[76,150,88],"rt":[92,150,88],"ls":[80,40,66],"le":[82,60,66],"lw":[84,80,66],"lp":[78,90,72],"lk":[80,120,72],"la":[80,145,72],"lhl":[76,150,72],"lt":[92,150,72],"load":[84,80,80]},
	{"h":[80,30,80],"rs":[80,50,94],"re":[82,70,94],"rw":[84,90,94],"rp":[78,90,88],"rk":[80,120,88],"ra":[80,145,88],"rhl":[76,150,88],"rt":[92,150,88],"ls":[80,50,66],"le":[82,70,66],"lw":[84,90,66],"lp":[78,90,72],"lk":[80,120,72],"la":[80,145,72],"lhl":[76,150,72],"lt":[92,150,72],"load":[84,90,80]}]}`

var testPoseV2Unloaded = strings.NewReplacer(`"load":"barbell"`, `"load":"none"`, `,"load":[84,80,80]`, "", `,"load":[84,90,80]`, "").Replace(testPoseV2)

func TestExerciseFamilies_GetCarriesPose(t *testing.T) {
	f := setupFamilySlotFixture(t)
	if _, err := f.pool.Exec(context.Background(), `UPDATE movements SET pose = $2 WHERE id = $1`, f.movementID, testPose); err != nil {
		t.Fatal(err)
	}

	if status, _ := f.do(t, "GET", "/exercise-families/"+f.familyID, "", ""); status != http.StatusUnauthorized {
		t.Errorf("no token: got %d, want 401", status)
	}
	if status, _ := f.do(t, "GET", "/exercise-families/nope", f.token, ""); status != http.StatusBadRequest {
		t.Errorf("bad id: got %d, want 400", status)
	}
	if status, _ := f.do(t, "GET", "/exercise-families/"+uuid.NewString(), f.token, ""); status != http.StatusNotFound {
		t.Errorf("unknown id: got %d, want 404", status)
	}
	if status, _ := f.do(t, "GET", "/exercise-families/"+f.theirFamilyID, f.token, ""); status != http.StatusNotFound {
		t.Errorf("another user's private family: got %d, want 404", status)
	}

	// #3259: a family without a verdict serves no pose, though its movement
	// has one; reviewed, it serves the movement's.
	status, body := f.do(t, "GET", "/exercise-families/"+f.familyID, f.token, "")
	if status != http.StatusOK {
		t.Fatalf("GET: got %d, want 200", status)
	}
	if body["pose"] != nil || body["pose_source"] != nil {
		t.Errorf("unreviewed family: pose = %v pose_source = %v, want null", body["pose"], body["pose_source"])
	}
	if _, err := f.pool.Exec(context.Background(), `UPDATE exercise_families SET pose_status = 'reviewed' WHERE id = $1`, f.familyID); err != nil {
		t.Fatal(err)
	}
	_, body = f.do(t, "GET", "/exercise-families/"+f.familyID, f.token, "")
	if body["id"] != f.familyID || body["pose_source"] != "movement" {
		t.Errorf("family id = %v pose_source = %v, want %s from the movement", body["id"], body["pose_source"], f.familyID)
	}
	pose, _ := body["pose"].(map[string]any)
	if frames, _ := pose["frames"].([]any); pose["v"] != float64(1) || len(frames) != 2 {
		t.Errorf("pose = %v, want the movement's v1 pose", body["pose"])
	}

	if _, err := f.pool.Exec(context.Background(), `UPDATE movements SET pose = NULL WHERE id = $1`, f.movementID); err != nil {
		t.Fatal(err)
	}
	if _, body := f.do(t, "GET", "/exercise-families/"+f.familyID, f.token, ""); body["pose"] != nil || body["pose_source"] != nil {
		t.Errorf("without poses: pose = %v pose_source = %v, want null", body["pose"], body["pose_source"])
	}
}

func TestMovements_GetByIDCarriesPose(t *testing.T) {
	f := setupFamilySlotFixture(t)
	if _, err := f.pool.Exec(context.Background(), `UPDATE movements SET pose = $2 WHERE id = $1`, f.movementID, testPose); err != nil {
		t.Fatal(err)
	}

	status, body := f.do(t, "GET", "/movements/"+f.movementID, "", "")
	if status != http.StatusOK {
		t.Fatalf("GET: got %d, want 200", status)
	}
	movement, _ := body["movement"].(map[string]any)
	pose, _ := movement["pose"].(map[string]any)
	if movement["id"] != f.movementID || movement["pose_source"] != "movement" || pose["load"] != true {
		t.Errorf("movement = %v, want its own pose", movement)
	}

	if status, _ := f.do(t, "GET", "/movements/"+uuid.NewString(), "", ""); status != http.StatusNotFound {
		t.Errorf("unknown id: got %d, want 404", status)
	}
}

// getWithPoseVersion GETs path with X-Pose-Version set to version, if any.
func (f familySlotFixture) getWithPoseVersion(t *testing.T, path, token, version string) (http.Header, any) {
	t.Helper()
	req, _ := http.NewRequest("GET", f.srvURL+"/levitate/v1"+path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if version != "" {
		req.Header.Set("X-Pose-Version", version)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: got %d, want 200", path, resp.StatusCode)
	}
	var body any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return resp.Header, body
}

// ADR 065: every payload with a pose serves v2 to a request with
// X-Pose-Version: 2 and the v1 projection to any other, whichever version
// the row holds; a v1 row is lifted. The admin pose endpoints always serve v2.
func TestPoses_ServedByVersionHeader(t *testing.T) {
	f := setupFamilySlotFixture(t)
	ctx := context.Background()
	familyPose := strings.Replace(testPoseV2Unloaded, `"yaw":0`, `"yaw":90`, 1)
	if _, err := f.pool.Exec(ctx, `UPDATE movements SET pose = $2, generated_pose = $2 WHERE id = $1`, f.movementID, testPose); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE exercise_families SET pose = $2 WHERE id = $1`, f.familyID, familyPose); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE exercise_families SET pose_status = 'reviewed' WHERE id = $1`, f.otherFamilyID); err != nil {
		t.Fatal(err)
	}
	familySlot := f.createSlot(t, f.workoutID, f.token)
	status, mv := f.postExercise(t, f.workoutID, f.token,
		fmt.Sprintf(`{"movement_id":%q,"movement_name":"x","exercise_name":"x","slot_kind":"movement"}`, f.movementID))
	if status != http.StatusCreated {
		t.Fatalf("movement slot: got %d, want 201", status)
	}
	movementSlot := mv["id"].(string)

	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	type served struct {
		what string
		pose any
		of   string // "movement" (a v1 row) or "family" (a v2 row)
	}
	for _, version := range []string{"", "1", "2"} {
		var poses []served
		header, body := f.getWithPoseVersion(t, "/movements/"+f.movementID, "", version)
		poses = append(poses, served{"movement", obj(obj(body)["movement"])["pose"], "movement"})
		headers := []http.Header{header}

		header, body = f.getWithPoseVersion(t, "/exercise-families/"+f.familyID, f.token, version)
		poses = append(poses, served{"family", obj(body)["pose"], "family"})
		headers = append(headers, header)

		header, body = f.getWithPoseVersion(t, "/exercises", f.token, version)
		headers = append(headers, header)
		found := false
		for _, e := range body.([]any) {
			if obj(e)["id"] == f.barbellID {
				poses = append(poses, served{"exercise", obj(e)["pose"], "family"})
				found = true
			}
		}
		if !found {
			t.Fatalf("exercise %s not listed", f.barbellID)
		}

		header, body = f.getWithPoseVersion(t, "/my-workouts/"+f.workoutID, f.token, version)
		headers = append(headers, header)
		for _, raw := range obj(body)["exercises"].([]any) {
			e := obj(raw)
			switch e["id"] {
			case familySlot:
				poses = append(poses, served{"family slot", e["pose"], "family"})
				for _, o := range e["options"].([]any) {
					poses = append(poses, served{"family slot option", obj(o)["pose"], "family"})
				}
			case movementSlot:
				poses = append(poses, served{"movement slot", e["pose"], "movement"})
				for _, o := range e["options"].([]any) {
					if obj(o)["exercise_id"] == f.barbellID {
						poses = append(poses, served{"movement slot option", obj(o)["pose"], "family"})
						poses = append(poses, served{"movement slot option's movement", obj(o)["movement_pose"], "movement"})
					}
				}
			}
		}
		if len(poses) < 8 {
			t.Fatalf("version %q: found %d poses, want every payload's", version, len(poses))
		}

		for _, h := range headers {
			if !strings.Contains(strings.Join(h.Values("Vary"), ","), "X-Pose-Version") {
				t.Errorf("version %q: Vary = %v, want X-Pose-Version", version, h.Values("Vary"))
			}
		}
		for _, p := range poses {
			pose := obj(p.pose)
			frame := obj(pose["frames"].([]any)[0])
			if version == "2" {
				switch {
				case pose["v"] != 2.0:
					t.Errorf("v2 request: %s pose v = %v, want 2", p.what, pose["v"])
				case p.of == "movement" && (pose["load"] != "barbell" || pose["yaw"] != 0.0 ||
					fmt.Sprint(frame["rs"]) != "[80 40 94]" || fmt.Sprint(frame["ls"]) != "[80 40 66]"):
					t.Errorf("v2 request: %s pose = %v, want the movement's v1 lifted", p.what, pose)
				case p.of == "family" && (pose["load"] != "none" || pose["yaw"] != 90.0):
					t.Errorf("v2 request: %s pose = %v, want the family's v2", p.what, pose)
				}
				continue
			}
			switch {
			case pose["v"] != 1.0 || pose["yaw"] != nil || frame["rs"] != nil:
				t.Errorf("request with X-Pose-Version %q: %s pose = %v, want v1", version, p.what, pose)
			case p.of == "movement" && (pose["load"] != true || fmt.Sprint(frame["s"]) != "[80 40]" || fmt.Sprint(frame["load"]) != "[84 80]"):
				t.Errorf("request with X-Pose-Version %q: %s pose = %v, want the movement's v1 as stored", version, p.what, pose)
			case p.of == "family" && (pose["load"] != false || fmt.Sprint(frame["s"]) != "[80 40]"):
				t.Errorf("request with X-Pose-Version %q: %s pose = %v, want the family's v2 projected", version, p.what, pose)
			}
		}

		// The editor always gets v2, lifted from a v1 row.
		_, body = f.getWithPoseVersion(t, "/admin/poses/movement/"+f.movementID, f.adminToken, version)
		for _, field := range []string{"pose", "resolved_pose", "generated_pose"} {
			if pose := obj(obj(body)[field]); pose["v"] != 2.0 || pose["load"] != "barbell" {
				t.Errorf("version %q: admin movement %s = %v, want the v1 row lifted", version, field, obj(body)[field])
			}
		}
		_, body = f.getWithPoseVersion(t, "/admin/poses/family/"+f.familyID, f.adminToken, version)
		if pose := obj(obj(body)["movement_pose"]); pose["v"] != 2.0 || pose["load"] != "barbell" {
			t.Errorf("version %q: admin family movement_pose = %v, want the movement's v1 row lifted", version, obj(body)["movement_pose"])
		}
		_, body = f.getWithPoseVersion(t, "/admin/poses?pattern="+f.movementID, f.adminToken, version)
		for _, e := range obj(body)["poses"].([]any) {
			if pose := obj(obj(e)["resolved_pose"]); pose["v"] != 2.0 {
				t.Errorf("version %q: admin queue %s resolved_pose = %v, want v2", version, obj(e)["id"], pose)
			}
		}
	}

	// A save stores v2: an older app then reads its projection.
	if status, _ := f.putPose(t, "/admin/movements/"+f.movementID+"/pose", fmt.Sprintf(`{"pose":%s}`, testPoseV2)); status != http.StatusOK {
		t.Fatalf("PUT movement pose: got %d, want 200", status)
	}
	var stored int
	if err := f.pool.QueryRow(ctx, `SELECT (pose->>'v')::int FROM movements WHERE id = $1`, f.movementID).Scan(&stored); err != nil || stored != 2 {
		t.Errorf("stored pose v = %d (%v), want 2", stored, err)
	}
	_, body := f.getWithPoseVersion(t, "/movements/"+f.movementID, "", "")
	if pose := obj(obj(obj(body)["movement"])["pose"]); pose["v"] != 1.0 || pose["load"] != true {
		t.Errorf("after a v2 save, older app's pose = %v, want v1", pose)
	}
}
