package db_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// testPoseJSON returns a valid v2 pose (ADR 065) with optional edits applied
// to its decoded form before re-encoding.
func testPoseJSON(t *testing.T, edit func(p map[string]any)) []byte {
	t.Helper()
	frame := func(dy float64) map[string]any {
		f := map[string]any{"h": []float64{80, 20 + dy, 80}, "load": []float64{84, 80 + dy, 80}}
		for side, dz := range map[string]float64{"r": 1, "l": -1} {
			f[side+"s"] = []float64{80, 40 + dy, 80 + 14*dz}
			f[side+"e"] = []float64{82, 60 + dy, 80 + 16*dz}
			f[side+"w"] = []float64{84, 80 + dy, 80 + 18*dz}
			f[side+"p"] = []float64{78, 90, 80 + 8*dz}
			f[side+"k"] = []float64{80, 120, 80 + 9*dz}
			f[side+"a"] = []float64{80, 145, 80 + 9*dz}
			f[side+"hl"] = []float64{76, 150, 80 + 9*dz}
			f[side+"t"] = []float64{92, 150, 80 + 10*dz}
		}
		return f
	}
	p := map[string]any{
		"v":      2,
		"frames": []any{frame(0), frame(10)},
		"load":   "barbell",
		"trace":  []any{"load", "hip"},
		"yaw":    0,
	}
	if edit != nil {
		edit(p)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func poseFrame(p map[string]any, i int) map[string]any {
	return p["frames"].([]any)[i].(map[string]any)
}

// setLoad changes a test pose's load type and moves its load points to match.
func setLoad(load string) func(p map[string]any) {
	return func(p map[string]any) {
		p["load"] = load
		for i := range 2 {
			f := poseFrame(p, i)
			delete(f, "load")
			switch load {
			case "barbell", "single":
				f["load"] = []float64{84, 80, 80}
			case "dumbbells":
				f["rload"] = []float64{84, 80, 98}
				f["lload"] = []float64{84, 80, 62}
			}
		}
	}
}

func TestParsePose_Valid(t *testing.T) {
	p, err := db.ParsePose(testPoseJSON(t, nil))
	if err != nil {
		t.Fatalf("valid pose rejected: %v", err)
	}
	if p.V != 2 || p.Load != "barbell" || len(p.Trace) != 2 || p.Yaw != 0 ||
		p.Frames[1]["h"] != [3]float64{80, 30, 80} || p.Frames[0]["load"] != [3]float64{84, 80, 80} || p.Frames[0]["lw"] != [3]float64{84, 80, 62} {
		t.Errorf("parsed pose = %+v", p)
	}

	for _, load := range []string{"none", "dumbbells", "single"} {
		p, err := db.ParsePose(testPoseJSON(t, setLoad(load)))
		if err != nil || p.Load != load {
			t.Errorf("%s pose: %+v, %v", load, p, err)
		}
	}
	p, _ = db.ParsePose(testPoseJSON(t, setLoad("dumbbells")))
	if p.Frames[1]["rload"] != [3]float64{84, 80, 98} {
		t.Errorf("dumbbell pose frames = %+v", p.Frames[1])
	}

	// The box's edges and the yaw's ends are allowed.
	for _, yaw := range []float64{-180, 35, 90, 180} {
		p, err := db.ParsePose(testPoseJSON(t, func(p map[string]any) {
			p["yaw"] = yaw
			poseFrame(p, 0)["rt"] = []float64{160, 0, 160}
		}))
		if err != nil || p.Yaw != int(yaw) {
			t.Errorf("yaw %v: %+v, %v", yaw, p, err)
		}
	}

	if p, err = db.ParsePose(testPoseJSON(t, func(p map[string]any) { delete(p, "trace") })); err != nil || p.Trace == nil {
		t.Errorf("pose without trace: %+v, %v; want an empty trace", p, err)
	}

	// A bench or platform is optional: 2–4 [x, y] points, and an empty one is none.
	if p.Bench != nil {
		t.Errorf("pose without a bench parsed one: %+v", p.Bench)
	}
	p, err = db.ParsePose(testPoseJSON(t, func(p map[string]any) {
		p["bench"] = []any{[]float64{40, 115}, []float64{120, 115}, []float64{130, 80}}
	}))
	if err != nil || len(p.Bench) != 3 || p.Bench[2] != [2]float64{130, 80} {
		t.Errorf("pose with a bench: %+v, %v", p, err)
	}
	if out, _ := json.Marshal(p); !json.Valid(out) || !bytes.Contains(out, []byte(`"bench":[[40,115],[120,115],[130,80]]`)) || !bytes.Contains(out, []byte(`"v":2`)) {
		t.Errorf("bench not stored: %s", out)
	}
	p, err = db.ParsePose(testPoseJSON(t, func(p map[string]any) { p["bench"] = []any{} }))
	if err != nil || p.Bench != nil {
		t.Errorf("pose with an empty bench: %+v, %v; want no bench", p, err)
	}
	if out, _ := json.Marshal(p); bytes.Contains(out, []byte("bench")) {
		t.Errorf("a pose without a bench stores one: %s", out)
	}
}

func TestParsePose_Invalid(t *testing.T) {
	v1, err := os.ReadFile("testdata/lift-fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Pairs []struct {
			V1 json.RawMessage `json:"v1"`
		} `json:"pairs"`
	}
	if err := json.Unmarshal(v1, &fixture); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		raw  []byte
	}{
		{"not json", []byte(`{"v":`)},
		{"not an object", []byte(`[1, 2]`)},
		{"a v1 pose", fixture.Pairs[1].V1},
		{"missing v", testPoseJSON(t, func(p map[string]any) { delete(p, "v") })},
		{"v 1", testPoseJSON(t, func(p map[string]any) { p["v"] = 1 })},
		{"one frame", testPoseJSON(t, func(p map[string]any) { p["frames"] = p["frames"].([]any)[:1] })},
		{"three frames", testPoseJSON(t, func(p map[string]any) {
			p["frames"] = append(p["frames"].([]any), poseFrame(p, 0))
		})},
		{"no frames", testPoseJSON(t, func(p map[string]any) { delete(p, "frames") })},
		{"missing joint", testPoseJSON(t, func(p map[string]any) { delete(poseFrame(p, 1), "lhl") })},
		{"a v1 joint", testPoseJSON(t, func(p map[string]any) { poseFrame(p, 0)["s"] = []float64{80, 40, 80} })},
		{"unknown joint", testPoseJSON(t, func(p map[string]any) { poseFrame(p, 0)["tail"] = []float64{1, 1, 1} })},
		{"missing load", testPoseJSON(t, func(p map[string]any) { delete(p, "load") })},
		{"boolean load", testPoseJSON(t, func(p map[string]any) { p["load"] = true })},
		{"unknown load", testPoseJSON(t, func(p map[string]any) { p["load"] = "kettlebell" })},
		{"barbell without its point", testPoseJSON(t, func(p map[string]any) { delete(poseFrame(p, 0), "load") })},
		{"barbell with dumbbell points", testPoseJSON(t, func(p map[string]any) {
			setLoad("dumbbells")(p)
			p["load"] = "barbell"
		})},
		{"none with a load point", testPoseJSON(t, func(p map[string]any) { p["load"] = "none" })},
		{"dumbbells with one point", testPoseJSON(t, func(p map[string]any) {
			setLoad("dumbbells")(p)
			delete(poseFrame(p, 1), "lload")
		})},
		{"dumbbells with a bar", testPoseJSON(t, func(p map[string]any) {
			setLoad("dumbbells")(p)
			poseFrame(p, 0)["load"] = []float64{84, 80, 80}
		})},
		{"single with dumbbell points", testPoseJSON(t, func(p map[string]any) {
			setLoad("dumbbells")(p)
			p["load"] = "single"
		})},
		{"two coordinates", testPoseJSON(t, func(p map[string]any) { poseFrame(p, 0)["h"] = []float64{80, 20} })},
		{"four coordinates", testPoseJSON(t, func(p map[string]any) { poseFrame(p, 0)["h"] = []float64{80, 20, 80, 1} })},
		{"string coordinate", testPoseJSON(t, func(p map[string]any) { poseFrame(p, 0)["h"] = []any{"80", 20, 80} })},
		{"negative coordinate", testPoseJSON(t, func(p map[string]any) { poseFrame(p, 0)["rk"] = []float64{-1, 120, 88} })},
		{"coordinate past 160", testPoseJSON(t, func(p map[string]any) { poseFrame(p, 1)["la"] = []float64{80, 160.5, 72} })},
		{"z past 160", testPoseJSON(t, func(p map[string]any) { poseFrame(p, 1)["rw"] = []float64{84, 90, 161} })},
		{"negative z", testPoseJSON(t, func(p map[string]any) { poseFrame(p, 0)["load"] = []float64{84, 80, -1} })},
		{"missing yaw", testPoseJSON(t, func(p map[string]any) { delete(p, "yaw") })},
		{"yaw past 180", testPoseJSON(t, func(p map[string]any) { p["yaw"] = 181 })},
		{"yaw past -180", testPoseJSON(t, func(p map[string]any) { p["yaw"] = -181 })},
		{"fractional yaw", testPoseJSON(t, func(p map[string]any) { p["yaw"] = 12.5 })},
		{"string yaw", testPoseJSON(t, func(p map[string]any) { p["yaw"] = "90" })},
		{"unknown trace", testPoseJSON(t, func(p map[string]any) { p["trace"] = []any{"knee"} })},
		{"duplicate trace", testPoseJSON(t, func(p map[string]any) { p["trace"] = []any{"hip", "hip"} })},
		{"one bench point", testPoseJSON(t, func(p map[string]any) { p["bench"] = []any{[]float64{40, 115}} })},
		{"five bench points", testPoseJSON(t, func(p map[string]any) {
			p["bench"] = []any{[]float64{1, 1}, []float64{2, 2}, []float64{3, 3}, []float64{4, 4}, []float64{5, 5}}
		})},
		{"bench point with one coordinate", testPoseJSON(t, func(p map[string]any) { p["bench"] = []any{[]float64{40, 115}, []float64{120}} })},
		{"bench point with three coordinates", testPoseJSON(t, func(p map[string]any) {
			p["bench"] = []any{[]float64{40, 115, 80}, []float64{120, 115, 80}}
		})},
		{"bench point past 160", testPoseJSON(t, func(p map[string]any) { p["bench"] = []any{[]float64{40, 115}, []float64{161, 115}} })},
		{"unknown field", testPoseJSON(t, func(p map[string]any) { p["speed"] = 2 })},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := db.ParsePose(tc.raw)
			var invalid *db.InvalidPoseError
			if !errors.As(err, &invalid) {
				t.Errorf("ParsePose(%s) error = %v, want *InvalidPoseError", tc.raw, err)
			}
		})
	}
}

// jsonEqual reports whether two JSON documents decode to the same value.
func jsonEqual(t *testing.T, a, b []byte) bool {
	t.Helper()
	var av, bv any
	if err := json.Unmarshal(a, &av); err != nil {
		t.Fatalf("%s: %v", a, err)
	}
	if err := json.Unmarshal(b, &bv); err != nil {
		t.Fatalf("%s: %v", b, err)
	}
	return reflect.DeepEqual(av, bv)
}

// The shared fixture (ADR 065): reading each v1 lifts it to its v2, which is
// a valid v2 pose, and serving that to an app without v2 projects it back to
// the v1. The Swift and JS lifts test against the same file.
func TestPoseLift_Fixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/lift-fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Pairs []struct {
			Name string          `json:"name"`
			V1   json.RawMessage `json:"v1"`
			V2   json.RawMessage `json:"v2"`
		} `json:"pairs"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Pairs) < 4 {
		t.Fatalf("fixture has %d pairs, want at least 4", len(fixture.Pairs))
	}
	v2ctx := db.WithPoseVersion(context.Background(), db.PoseVersion)
	for _, pair := range fixture.Pairs {
		t.Run(pair.Name, func(t *testing.T) {
			var lifted db.Pose
			if err := json.Unmarshal(pair.V1, &lifted); err != nil {
				t.Fatalf("reading v1: %v", err)
			}
			db.ServePose(v2ctx, &lifted)
			out, err := json.Marshal(lifted)
			if err != nil {
				t.Fatal(err)
			}
			if !jsonEqual(t, out, pair.V2) {
				t.Errorf("lift(v1) = %s\nwant %s", out, pair.V2)
			}
			if _, err := db.ParsePose(out); err != nil {
				t.Errorf("lift(v1) is not a valid v2 pose: %v", err)
			}

			db.ServePose(context.Background(), &lifted)
			if out, _ := json.Marshal(lifted); !jsonEqual(t, out, pair.V1) {
				t.Errorf("project(lift(v1)) = %s\nwant %s", out, pair.V1)
			}

			// A stored v2 reads as itself.
			var stored db.Pose
			if err := json.Unmarshal(pair.V2, &stored); err != nil {
				t.Fatalf("reading v2: %v", err)
			}
			if out, _ := json.Marshal(stored); !jsonEqual(t, out, pair.V2) {
				t.Errorf("read v2 = %s\nwant %s", out, pair.V2)
			}
		})
	}
}

// A pose serves v2 only to a request that asked for it; the v1 projection
// keeps the right side, and any load becomes v1's one load point.
func TestPose_ServedVersion(t *testing.T) {
	for _, load := range []string{"none", "barbell", "single", "dumbbells"} {
		p, err := db.ParsePose(testPoseJSON(t, func(p map[string]any) {
			setLoad(load)(p)
			p["yaw"] = 35
			p["bench"] = []any{[]float64{40, 115}, []float64{120, 115}}
		}))
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]any{"h": []any{80.0, 20.0}, "s": []any{80.0, 40.0}, "e": []any{82.0, 60.0}, "w": []any{84.0, 80.0},
			"p": []any{78.0, 90.0}, "k": []any{80.0, 120.0}, "a": []any{80.0, 145.0}, "hl": []any{76.0, 150.0}, "t": []any{92.0, 150.0}}
		if load != "none" {
			want["load"] = []any{84.0, 80.0}
		}
		for _, ctx := range []context.Context{context.Background(), db.WithPoseVersion(context.Background(), 1)} {
			db.ServePose(ctx, p)
			var v1 map[string]any
			out, _ := json.Marshal(p)
			if err := json.Unmarshal(out, &v1); err != nil {
				t.Fatal(err)
			}
			if v1["v"] != 1.0 || v1["load"] != (load != "none") || v1["yaw"] != nil || v1["bench"] == nil ||
				!reflect.DeepEqual(v1["frames"].([]any)[0], want) {
				t.Errorf("%s served as v1 = %s", load, out)
			}
		}
		db.ServePose(db.WithPoseVersion(context.Background(), db.PoseVersion), p)
		if out, _ := json.Marshal(p); !bytes.Contains(out, []byte(`"v":2`)) || !bytes.Contains(out, []byte(`"yaw":35`)) {
			t.Errorf("%s served as v2 = %s", load, out)
		}
	}
	db.ServePose(context.Background(), nil)
}

