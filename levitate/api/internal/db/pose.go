package db

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
)

// Pose is an exercise figure (ADR 055, 3D since ADR 065): two key frames of a
// 17-joint skeleton on a 160×160×160 box, mapping joint to [x, y, z], drawn
// by projecting it at a yaw. Movements and exercise families may carry one;
// reads serve the resolved pose with its source (family, else movement).
//
// The pose columns hold v1 or v2, whichever was last saved: a v1 row is lifted
// to v2 when read, and writes store v2. A pose read for a request serves v2
// only if the request asked for it (WithPoseVersion), else its v1 projection,
// which is what apps from before v2 decode.
type Pose struct {
	V      int                      `json:"v"`
	Frames [2]map[string][3]float64 `json:"frames"`
	// Load is "none", "barbell", "dumbbells" or "single". Barbell and single
	// frames place "load"; dumbbell frames place "rload" and "lload".
	Load  string   `json:"load"`
	Trace []string `json:"trace"`
	// Bench is an optional bench or platform: 2–4 [x, y] points, the same in
	// both frames, extruded across z. Renderers draw a pad along them, with
	// legs to the ground from the ends of the first segment.
	Bench [][2]float64 `json:"bench,omitempty"`
	// Yaw is the default view in whole degrees: 0 the side, 90 the front.
	Yaw int `json:"yaw"`

	servesV1 bool
}

// poseV1 is the ADR 055 side-view pose: nine joints, [x, y] each.
type poseV1 struct {
	V      int                      `json:"v"`
	Frames [2]map[string][2]float64 `json:"frames"`
	Load   bool                     `json:"load"`
	Trace  []string                 `json:"trace"`
	Bench  [][2]float64             `json:"bench,omitempty"`
}

// PoseJoints are the joints every frame carries: head, then for the right
// and left side shoulder, elbow, hand, hip, knee, ankle, heel, toe.
var PoseJoints = []string{"h",
	"rs", "re", "rw", "rp", "rk", "ra", "rhl", "rt",
	"ls", "le", "lw", "lp", "lk", "la", "lhl", "lt"}

// poseLoadJoints are the points each load type places in every frame.
var poseLoadJoints = map[string][]string{
	"none":      nil,
	"barbell":   {"load"},
	"dumbbells": {"rload", "lload"},
	"single":    {"load"},
}

const (
	PoseVersion   = 2
	poseVersionV1 = 1
	poseMaxCoord  = 160
	poseMidline   = 80
	poseBenchMin  = 2
	poseBenchMax  = 4
	poseMaxYaw    = 180
)

var poseTraces = []string{"load", "hip"}

// A v1 joint lifts to both sides at the midline ± its half-width: shoulders,
// elbows and hands at 14, the hip down at 8.
var (
	poseV1Upper = []string{"s", "e", "w"}
	poseV1Lower = []string{"p", "k", "a", "hl", "t"}
)

const (
	poseUpperHalfWidth = 14
	poseLowerHalfWidth = 8
)

// InvalidPoseError reports a pose that does not match the v2 schema.
type InvalidPoseError struct{ Reason string }

func (e *InvalidPoseError) Error() string { return "invalid pose: " + e.Reason }

// ParsePose decodes and validates a v2 pose. Anything outside the schema —
// a v1 pose, unknown fields or joints, a frame count other than two, a
// missing joint, a load point that does not match load, a coordinate outside
// 0–160, an unknown trace, a bench that is not 2–4 points, a yaw that is not
// a whole number from −180 to 180 — is an *InvalidPoseError. An empty bench
// is no bench.
func ParsePose(raw []byte) (*Pose, error) {
	// Decoded loosely first: a Go array would silently drop a third frame or
	// coordinate, and zero-fill a missing one.
	var in struct {
		V      *int                   `json:"v"`
		Frames []map[string][]float64 `json:"frames"`
		Load   *string                `json:"load"`
		Trace  []string               `json:"trace"`
		Bench  [][]float64            `json:"bench"`
		Yaw    *float64               `json:"yaw"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return nil, &InvalidPoseError{Reason: err.Error()}
	}
	if dec.More() {
		return nil, &InvalidPoseError{Reason: "trailing data"}
	}
	if in.V == nil || *in.V != PoseVersion {
		return nil, &InvalidPoseError{Reason: fmt.Sprintf("v must be %d", PoseVersion)}
	}
	if len(in.Frames) != 2 {
		return nil, &InvalidPoseError{Reason: "frames must have exactly 2 entries"}
	}
	if in.Load == nil {
		return nil, &InvalidPoseError{Reason: "load is required"}
	}
	loadJoints, ok := poseLoadJoints[*in.Load]
	if !ok {
		return nil, &InvalidPoseError{Reason: fmt.Sprintf("unknown load %q", *in.Load)}
	}
	if in.Yaw == nil || *in.Yaw != math.Trunc(*in.Yaw) || math.Abs(*in.Yaw) > poseMaxYaw {
		return nil, &InvalidPoseError{Reason: fmt.Sprintf("yaw must be a whole number from -%d to %d", poseMaxYaw, poseMaxYaw)}
	}
	joints := append(slices.Clone(PoseJoints), loadJoints...)
	p := &Pose{V: PoseVersion, Load: *in.Load, Trace: []string{}, Yaw: int(*in.Yaw)}
	for i, frame := range in.Frames {
		for _, j := range joints {
			if _, ok := frame[j]; !ok {
				return nil, &InvalidPoseError{Reason: fmt.Sprintf("frame %d is missing joint %q", i, j)}
			}
		}
		p.Frames[i] = make(map[string][3]float64, len(frame))
		for j, xyz := range frame {
			if !slices.Contains(joints, j) {
				return nil, &InvalidPoseError{Reason: fmt.Sprintf("frame %d has unknown joint %q for load %q", i, j, p.Load)}
			}
			if len(xyz) != 3 {
				return nil, &InvalidPoseError{Reason: fmt.Sprintf("frame %d joint %q must be [x, y, z]", i, j)}
			}
			for _, c := range xyz {
				if c < 0 || c > poseMaxCoord {
					return nil, &InvalidPoseError{Reason: fmt.Sprintf("frame %d joint %q is outside 0–%d", i, j, poseMaxCoord)}
				}
			}
			p.Frames[i][j] = [3]float64{xyz[0], xyz[1], xyz[2]}
		}
	}
	if n := len(in.Bench); n != 0 && (n < poseBenchMin || n > poseBenchMax) {
		return nil, &InvalidPoseError{Reason: fmt.Sprintf("bench must have %d–%d points", poseBenchMin, poseBenchMax)}
	}
	for i, xy := range in.Bench {
		if len(xy) != 2 {
			return nil, &InvalidPoseError{Reason: fmt.Sprintf("bench point %d must be [x, y]", i)}
		}
		for _, c := range xy {
			if c < 0 || c > poseMaxCoord {
				return nil, &InvalidPoseError{Reason: fmt.Sprintf("bench point %d is outside 0–%d", i, poseMaxCoord)}
			}
		}
		p.Bench = append(p.Bench, [2]float64{xy[0], xy[1]})
	}
	for _, tr := range in.Trace {
		if !slices.Contains(poseTraces, tr) {
			return nil, &InvalidPoseError{Reason: fmt.Sprintf("unknown trace %q", tr)}
		}
		if slices.Contains(p.Trace, tr) {
			return nil, &InvalidPoseError{Reason: fmt.Sprintf("duplicate trace %q", tr)}
		}
		p.Trace = append(p.Trace, tr)
	}
	return p, nil
}

// poseJSON is Pose without its methods, for encoding and decoding v2.
type poseJSON Pose

// UnmarshalJSON reads a stored pose: v2 as it is, v1 lifted to v2. It checks
// the version and shape only; ParsePose validates what is written.
func (p *Pose) UnmarshalJSON(raw []byte) error {
	var head struct {
		V int `json:"v"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return err
	}
	switch head.V {
	case poseVersionV1:
		var v1 poseV1
		if err := json.Unmarshal(raw, &v1); err != nil {
			return err
		}
		*p = liftPose(v1)
	case PoseVersion:
		var v2 poseJSON
		if err := json.Unmarshal(raw, &v2); err != nil {
			return err
		}
		*p = Pose(v2)
		if p.Trace == nil {
			p.Trace = []string{}
		}
	default:
		return fmt.Errorf("pose version %d", head.V)
	}
	return nil
}

// MarshalJSON writes v2, or the v1 projection for a request that did not ask
// for v2.
func (p Pose) MarshalJSON() ([]byte, error) {
	if p.servesV1 {
		return json.Marshal(projectPose(p))
	}
	return json.Marshal(poseJSON(p))
}

// liftPose is ADR 065's fixed v1 → v2 lift: x and y copy to both sides, z
// is the midline ± the half-width, the head and the bar on the midline. A
// load becomes a barbell.
func liftPose(v1 poseV1) Pose {
	p := Pose{V: PoseVersion, Load: "none", Trace: slices.Clone(v1.Trace), Bench: slices.Clone(v1.Bench)}
	if p.Trace == nil {
		p.Trace = []string{}
	}
	if v1.Load {
		p.Load = "barbell"
	}
	at := func(xy [2]float64, z float64) [3]float64 { return [3]float64{xy[0], xy[1], z} }
	for i, frame := range v1.Frames {
		p.Frames[i] = make(map[string][3]float64, len(PoseJoints)+1)
		sides := func(joints []string, halfWidth float64) {
			for _, j := range joints {
				if xy, ok := frame[j]; ok {
					p.Frames[i]["r"+j] = at(xy, poseMidline+halfWidth)
					p.Frames[i]["l"+j] = at(xy, poseMidline-halfWidth)
				}
			}
		}
		sides(poseV1Upper, poseUpperHalfWidth)
		sides(poseV1Lower, poseLowerHalfWidth)
		if xy, ok := frame["h"]; ok {
			p.Frames[i]["h"] = at(xy, poseMidline)
		}
		if xy, ok := frame["load"]; ok && v1.Load {
			p.Frames[i]["load"] = at(xy, poseMidline)
		}
	}
	return p
}

// projectPose is the v1 a pre-v2 app draws: the right side without z, any
// load as v1's one load point (the right dumbbell for a pair).
func projectPose(p Pose) poseV1 {
	v1 := poseV1{V: poseVersionV1, Load: p.Load != "none", Trace: slices.Clone(p.Trace), Bench: slices.Clone(p.Bench)}
	if v1.Trace == nil {
		v1.Trace = []string{}
	}
	loadJoint := "load"
	if p.Load == "dumbbells" {
		loadJoint = "rload"
	}
	xy := func(xyz [3]float64) [2]float64 { return [2]float64{xyz[0], xyz[1]} }
	for i, frame := range p.Frames {
		v1.Frames[i] = make(map[string][2]float64, len(poseV1Upper)+len(poseV1Lower)+2)
		for _, j := range append(slices.Clone(poseV1Upper), poseV1Lower...) {
			if xyz, ok := frame["r"+j]; ok {
				v1.Frames[i][j] = xy(xyz)
			}
		}
		if xyz, ok := frame["h"]; ok {
			v1.Frames[i]["h"] = xy(xyz)
		}
		if xyz, ok := frame[loadJoint]; ok && v1.Load {
			v1.Frames[i]["load"] = xy(xyz)
		}
	}
	return v1
}

type poseVersionKey struct{}

// WithPoseVersion records the pose version a request asked for. Poses read
// under a context without version 2 serve their v1 projection.
func WithPoseVersion(ctx context.Context, version int) context.Context {
	return context.WithValue(ctx, poseVersionKey{}, version)
}

// RequestedPoseVersion is the pose version recorded by WithPoseVersion, or
// 1 if none was.
func RequestedPoseVersion(ctx context.Context) int {
	if version, ok := ctx.Value(poseVersionKey{}).(int); ok {
		return version
	}
	return poseVersionV1
}

// servePose sets how a pose read for ctx's request is written: v2 if the
// request asked for it, else the v1 projection.
func servePose(ctx context.Context, p *Pose) {
	if p != nil {
		p.servesV1 = RequestedPoseVersion(ctx) != PoseVersion
	}
}
