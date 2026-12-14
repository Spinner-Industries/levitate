import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

import {
  BAR_HALF_LENGTH, BOX, GROUND, JOINTS, JOINTS_V1, LOAD_RADIUS, benchParts, easeLoop, figureParts, frameBounds,
  interpolateFrame, liftPose, loadParts, projectPoint, projectPose, squareBounds, traceLine,
} from "./pose-figure.mjs";

// ADR 055 / 065: the "technical" figure drawn from pose data, shared by the
// admin editor (#2255) and the public exercise page (#2257); since #2708 a
// v2 pose drawn at any yaw.

const frameA = { h: [80, 26], s: [80, 39], e: [80, 59], w: [80, 78], p: [80, 77], k: [80, 111], a: [80, 145], hl: [75, 150], t: [92, 150], load: [80, 80] };
const frameB = { ...frameA, p: [60, 99], w: [94, 121], load: [94, 124] };
const pose = { v: 1, frames: [frameA, frameB], load: true, trace: ["load", "hip"] };
const lifted = liftPose(pose);

// The shared v1 → v2 fixture (#2707); the Go and Swift lifts test against it too.
const fixture = JSON.parse(readFileSync(new URL("../../api/internal/db/testdata/lift-fixture.json", import.meta.url), "utf8"));

/** A standing v2 frame, both sides symmetrical: the right side at z = 80 + dz. */
function standing({ armDz = 14, legDz = 8 } = {}) {
  const frame = { h: [80, 26, 80] };
  for (const [side, sign] of [["r", 1], ["l", -1]]) {
    for (const [joint, xy] of Object.entries({ s: [80, 39], e: [80, 59], w: [80, 78] })) frame[side + joint] = [...xy, 80 + sign * armDz];
    for (const [joint, xy] of Object.entries({ p: [80, 77], k: [80, 111], a: [80, 145], hl: [75, 150], t: [92, 150] })) frame[side + joint] = [...xy, 80 + sign * legDz];
  }
  return frame;
}

const close = (actual, expected, message) => {
  assert.equal(actual.length, expected.length, message);
  actual.forEach((value, i) => {
    if (Array.isArray(value)) close(value, expected[i], message);
    else assert.ok(Math.abs(value - expected[i]) <= 0.1, `${message}: ${JSON.stringify(actual)} vs ${JSON.stringify(expected)}`);
  });
};

test("the schema's box, ground and joints", () => {
  assert.equal(BOX, 160);
  assert.equal(GROUND, 150);
  assert.deepEqual(JOINTS_V1, ["h", "s", "e", "w", "p", "k", "a", "hl", "t"]);
  assert.deepEqual(JOINTS, ["h", "rs", "re", "rw", "rp", "rk", "ra", "rhl", "rt", "ls", "le", "lw", "lp", "lk", "la", "lhl", "lt"]);
});

test("the loop eases A → B → A over 2.4 s", () => {
  assert.equal(easeLoop(0), 0);
  assert.equal(easeLoop(1200), 1);
  assert.equal(easeLoop(2400), 0);
  assert.equal(easeLoop(600), 0.5);
  assert.ok(easeLoop(300) < 0.25, "eases in");
  assert.equal(easeLoop(1800), easeLoop(600), "symmetrical");
});

test("interpolating frames moves every joint, load included, in 2D or 3D", () => {
  assert.deepEqual(interpolateFrame(frameA, frameB, 0), frameA);
  assert.deepEqual(interpolateFrame(frameA, frameB, 1), frameB);
  const mid = interpolateFrame(frameA, frameB, 0.5);
  assert.deepEqual(mid.p, [70, 88]);
  assert.deepEqual(mid.load, [87, 102]);
  assert.deepEqual(interpolateFrame(lifted.frames[0], lifted.frames[1], 0.5).lp, [70, 88, 72]);
});

test("the lift and projection match the shared fixture", () => {
  assert.ok(fixture.pairs.length >= 4);
  for (const { name, v1, v2 } of fixture.pairs) {
    assert.deepEqual(liftPose(v1), v2, `${name}: lift(v1)`);
    assert.deepEqual(projectPose(v2), v1, `${name}: project(v2)`);
  }
  assert.equal(liftPose(lifted), lifted, "a v2 pose is not lifted again");
});

test("a point projects at 0°, 35° and 90°", () => {
  // The right hand: forward of the midline and on the right side.
  const hand = [100, 70, 94];
  assert.deepEqual(projectPoint(hand, 0), { x: 100, y: 70, depth: 14 }, "from the side, right is nearer");
  const front = projectPoint(hand, 90);
  close([front.x, front.y, front.depth], [66, 70, 20], "from the front the right hand is on screen-left, forward is nearer");
  const cos = Math.cos((35 * Math.PI) / 180);
  const sin = Math.sin((35 * Math.PI) / 180);
  const quarter = projectPoint(hand, 35);
  close([quarter.x, quarter.y, quarter.depth], [80 + 20 * cos - 14 * sin, 70, 14 * cos + 20 * sin], "three-quarter");
  assert.deepEqual(projectPoint([100, 70], 0), { x: 100, y: 70, depth: 0 }, "a point without z is on the midline");
});

test("from the side the left limbs are far: dashed, offset and drawn first", () => {
  const parts = figureParts(standing(), { yaw: 0 });
  assert.equal(parts.far.length, 2, "far arm and far leg");
  assert.equal(parts.near.length, 3, "torso, near arm and near leg; no shoulder or hip line edge-on");
  assert.deepEqual(parts.far[0][0], [77, 37], "the whole far chain is offset");
  assert.deepEqual(parts.near[1][0], [80, 39]);
  assert.equal(parts.joints.length, 8, "dots on the near limbs only");
  assert.deepEqual(parts.head, { cx: 80, cy: 26, r: 8 });
  assert.deepEqual(parts.neck[1], [80, 34], "the neck stops at the head's outline");
});

test("turned the other way the right limbs are the far ones", () => {
  const parts = figureParts(standing(), { yaw: 180 });
  assert.equal(parts.far.length, 2);
  // At 180 the right shoulder (z 94) projects to 80 - 14·sin(180) ≈ 80 and is deeper.
  close(parts.far[0][0], [80 - 3, 39 - 2], "the right arm, offset by |cos| = 1");
  assert.equal(parts.joints.length, 8);
});

test("the 4-unit threshold: a limb only just deeper is still near", () => {
  // Arms 1.9 and 2.1 either side of the midline: 3.8 and 4.2 apart.
  const within = figureParts(standing({ armDz: 1.9, legDz: 1.9 }), { yaw: 0 });
  assert.equal(within.far.length, 0, "within 4 units both are near");
  assert.equal(within.joints.length, 16);
  const beyond = figureParts(standing({ armDz: 2.1, legDz: 1.9 }), { yaw: 0 });
  assert.equal(beyond.far.length, 1, "past 4 units the deeper arm is far");
  assert.deepEqual(beyond.far[0][0], [77, 37], "the left arm, offset");
  const mirrored = figureParts(standing({ armDz: -2.1, legDz: 1.9 }), { yaw: 0 });
  assert.deepEqual(mirrored.far[0][0], [77, 37], "the right arm when it is the deeper one");
  assert.equal(mirrored.joints.length, 13, "the far arm's three dots go");
});

test("from the front both sides are near, with shoulder and hip lines and no offset", () => {
  const parts = figureParts(standing(), { yaw: 90 });
  assert.equal(parts.far.length, 0);
  assert.equal(parts.near.length, 7, "torso, shoulder line, hip line, two arms, two legs");
  close(parts.near[1], [[66, 39], [94, 39]], "the shoulder line: the right shoulder on screen-left");
  close(parts.near[2], [[72, 77], [88, 77]], "the hip line");
  assert.equal(parts.joints.length, 16);
});

test("at 35° the far offset shrinks by |cos(yaw)|", () => {
  const parts = figureParts(standing(), { yaw: 35 });
  const cos = Math.cos((35 * Math.PI) / 180);
  const shoulder = projectPoint([80, 39, 66], 35);
  close(parts.far[0][0], [shoulder.x - 3 * cos, 39 - 2 * cos], "the left shoulder, offset");
  assert.equal(parts.near.length, 5, "torso, shoulder line, hip line, near arm, near leg");
});

test("each load kind: a barbell with a plate at each end, two dumbbells, one ring", () => {
  const frame = { ...standing(), load: [94, 80, 80], rload: [94, 80, 98], lload: [94, 80, 62] };
  assert.equal(loadParts(frame, "none"), null);
  assert.equal(figureParts(frame, { load: "none" }).load, null);

  const side = loadParts(frame, "barbell", 0);
  assert.equal(side.bar, null, "end-on the bar is a point");
  assert.deepEqual(side.rings, [{ cx: 94, cy: 80, rx: 6, ry: 6 }, { cx: 94, cy: 80, rx: 6, ry: 6 }], "the plates coincide: v1's ring");
  const front = loadParts(frame, "barbell", 90);
  close(front.bar, [[80 + BAR_HALF_LENGTH, 80], [80 - BAR_HALF_LENGTH, 80]], "the bar across the screen");
  assert.equal(front.rings.length, 2);
  close([front.rings[0].cx, front.rings[1].cx], [116, 44], "a plate at each end");
  assert.equal(front.rings[0].ry, LOAD_RADIUS);
  assert.ok(front.rings[0].rx < 1.01, "plates edge-on from the front");

  const pair = loadParts(frame, "dumbbells", 90);
  assert.equal(pair.bar, null);
  close(pair.rings.map(({ cx, cy }) => [cx, cy]), [[62, 80], [98, 80]], "the right dumbbell on screen-left");
  assert.ok(pair.rings.every(({ rx, ry }) => rx === ry && rx < LOAD_RADIUS), "small rings");

  const single = loadParts(frame, "single", 90);
  assert.deepEqual(single.rings.length, 1);
  close([single.rings[0].cx, single.rings[0].cy], [80, 80], "on the bar's centre");
  assert.equal(loadParts({ ...frame, load: undefined }, "single"), null, "a frame missing its point draws no load");
});

test("a bench is one pad from the side and extruded across z when turned", () => {
  const bench = [[40, 115], [120, 115], [130, 80]];
  assert.equal(benchParts(undefined), null);
  assert.equal(benchParts([[40, 115]]), null);
  assert.deepEqual(benchParts(bench, 0), { pads: [bench], edges: [], legs: [[[40, 115], [40, GROUND]], [[120, 115], [120, GROUND]]] });

  const turned = benchParts(bench, 35);
  const sin = Math.sin((35 * Math.PI) / 180);
  assert.equal(turned.pads.length, 2, "an edge each side of the midline");
  close(turned.pads[0][0], [projectPoint([40, 115, 68], 35).x, 115], "the left edge");
  close([turned.pads[1][0][0] - turned.pads[0][0][0]], [-24 * sin], "12 either side");
  assert.equal(turned.edges.length, 3, "each profile point joined across");
  assert.equal(turned.legs.length, 4, "legs at both edges");

  const front = benchParts(bench, 90);
  close(front.edges[0], [[92, 115], [68, 115]], "from the front the bench is 24 wide");
});

test("traces follow the load (the right dumbbell for a pair) and the hips' midpoint", () => {
  assert.deepEqual(traceLine(lifted, "hip"), [[80, 77], [60, 99]]);
  assert.deepEqual(traceLine(lifted, "load"), [[80, 80], [94, 124]]);
  assert.equal(traceLine({ ...lifted, load: "none" }, "load"), null);
  assert.equal(traceLine(lifted, "knee"), null);
  const frame = (x) => ({ ...standing(), rp: [x, 77, 88], lp: [x, 77, 72], rload: [x, 80, 98], lload: [x, 80, 62] });
  const pair = { v: 2, frames: [frame(80), frame(100)], load: "dumbbells", trace: ["load", "hip"], yaw: 0 };
  close(traceLine(pair, "load", 90), [[62, 80], [62, 80]], "forward motion is depth from the front");
  close(traceLine(pair, "hip", 90), [[80, 77], [80, 77]]);
  close(traceLine(pair, "hip", 0), [[80, 77], [100, 77]]);
});

test("frame bounds crop to the projected figure with padding", () => {
  const b = frameBounds([lifted.frames[0]], 4);
  assert.equal(b.x, 80 - 8 - 4, "the head is the leftmost point");
  assert.equal(b.y, 26 - 8 - 4, "the head's outline is inside");
  assert.equal(b.y + b.height, 150 + 4);
  const front = frameBounds([standing()], 0, { yaw: 90 });
  assert.ok(Math.abs(front.x - 66) < 1e-9 && Math.abs(front.width - 28) < 1e-9, "from the front the shoulders are the widest");
  const barbell = frameBounds([{ ...standing(), load: [94, 80, 80] }], 0, { yaw: 90, load: "barbell" });
  assert.ok(Math.abs(barbell.x - (80 - BAR_HALF_LENGTH - 1)) < 1e-9, "the bar's plates are inside");
  const square = squareBounds([standing()], 0, { yaw: 90 });
  assert.equal(square.width, square.height);
});

// --- v1 equivalence -------------------------------------------------------

// The v1 renderer as it was before ADR 065, kept as the reference a lifted
// pose drawn at yaw 0 must match.
function v1FigureParts(frame, { load = false } = {}) {
  const offset = ([x, y]) => [x - 3, y - 2];
  const arm = [frame.s, frame.e, frame.w];
  const leg = [frame.p, frame.k, frame.a, frame.hl, frame.t, frame.a];
  const [hx, hy] = frame.h;
  const [sx, sy] = frame.s;
  const length = Math.hypot(sx - hx, sy - hy) || 1;
  const edge = [hx + ((sx - hx) / length) * 8, hy + ((sy - hy) / length) * 8];
  return {
    far: [arm.map(offset), leg.map(offset)],
    near: [[frame.s, frame.p], arm, leg],
    neck: [frame.s, edge],
    head: { cx: hx, cy: hy, r: 8 },
    joints: ["s", "e", "w", "p", "k", "a", "hl", "t"].map((j) => frame[j]),
    load: load && frame.load ? { cx: frame.load[0], cy: frame.load[1] } : null,
  };
}

function v1BenchParts(bench) {
  if (!bench || bench.length < 2) return null;
  return { pad: bench, legs: bench.slice(0, 2).filter(([, y]) => y < GROUND - 2).map(([x, y]) => [[x, y], [x, GROUND]]) };
}

test("a lifted v1 pose drawn at yaw 0 is the v1 figure", () => {
  for (const { name, v1 } of fixture.pairs) {
    const v2 = liftPose(v1);
    for (const t of [0, 0.5, 1]) {
      const was = v1FigureParts(interpolateFrame(v1.frames[0], v1.frames[1], t), { load: v1.load });
      const now = figureParts(interpolateFrame(v2.frames[0], v2.frames[1], t), { load: v2.load, yaw: 0 });
      const at = `${name} at t=${t}`;
      close(now.far, was.far, `${at}: far limbs`);
      close(now.near, was.near, `${at}: torso and near limbs`);
      close(now.neck, was.neck, `${at}: neck`);
      assert.deepEqual(now.head, was.head, `${at}: head`);
      close(now.joints, was.joints, `${at}: joint dots`);
      if (!was.load) assert.equal(now.load, null, `${at}: no load`);
      else {
        assert.equal(now.load.bar, null, `${at}: no bar from the side`);
        for (const ring of now.load.rings) close([ring.cx, ring.cy, ring.rx, ring.ry], [was.load.cx, was.load.cy, LOAD_RADIUS, LOAD_RADIUS], `${at}: load ring`);
      }
    }
    const wasBench = v1BenchParts(v1.bench);
    const nowBench = benchParts(v2.bench, 0);
    if (!wasBench) assert.equal(nowBench, null, `${name}: no bench`);
    else {
      assert.equal(nowBench.pads.length, 1, `${name}: one pad`);
      close(nowBench.pads[0], wasBench.pad, `${name}: bench pad`);
      close(nowBench.legs, wasBench.legs, `${name}: bench legs`);
    }
    for (const trace of v1.trace) {
      const [a, b] = v1.frames;
      const joint = trace === "hip" ? "p" : "load";
      close(traceLine(v2, trace, 0), [a[joint], b[joint]], `${name}: ${trace} trace`);
    }
  }
});
