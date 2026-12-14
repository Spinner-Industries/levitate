import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

import {
  DEFAULT_POSE,
  VIEWS,
  applyBasePose,
  clientToBox,
  copyFrame,
  copyFromMovement,
  counterpart,
  editablePose,
  handlePoint,
  loadJoints,
  measureLengths,
  mirrorPose,
  moveJoint,
  normalizeYaw,
  nudgeJoint,
  paneHandles,
  panePoint,
  poseInheritRequest,
  poseNoneRequest,
  poseRevertRequest,
  poseSaveRequest,
  setBench,
  setLoad,
  setYaw,
  swapSides,
  toggleTrace,
  turnYaw,
  validatePose,
} from "./pose-editor.mjs";
import { JOINTS, benchParts, liftPose, projectPose } from "./pose-figure.mjs";
import { BASE_POSES, basePose, basePoseGroups } from "./pose-presets.mjs";

// #2255 (ADR 055), 3D since #2709 (ADR 065): the admin pose editor. Dragging
// or nudging a joint in a frame's side or front pane edits the pose JSON,
// saving sends the validated v2 pose as reviewed, and inheriting deletes a
// family's override.

const page = readFileSync(new URL("../app/admin/poses/[kind]/[id]/page.tsx", import.meta.url), "utf8");
const api = readFileSync(new URL("./api.ts", import.meta.url), "utf8");

const movement = { kind: "movement", id: "m-1", name: "Hip Hinge", movement_id: "m-1", pose: DEFAULT_POSE, pose_status: "generated", inherits: false, resolved_pose: DEFAULT_POSE, generated_pose: DEFAULT_POSE };
const family = { kind: "family", id: "f-1", name: "Romanian Deadlift", movement_id: "m-1", pose: null, pose_status: "generated", inherits: true, resolved_pose: DEFAULT_POSE, generated_pose: null };

const dist = (a, b) => Math.hypot(...a.map((c, i) => c - b[i]));
const BONES = [["s", "e"], ["e", "w"], ["p", "k"], ["k", "a"], ["a", "hl"], ["a", "t"]];
const locked = (pose) => ({ lengths: measureLengths(pose) });

/** Every bone in every frame within 0.1 of its held length. */
function assertLengthsHeld(pose, lengths, message) {
  pose.frames.forEach((frame, i) => {
    for (const side of ["r", "l"]) {
      for (const [parent, child] of BONES) {
        const got = dist(frame[side + child], frame[side + parent]);
        assert.ok(Math.abs(got - lengths[i][side + child]) <= 0.1, `${message}: frame ${i} ${side}${parent}–${side}${child} is ${got}, held ${lengths[i][side + child]}`);
      }
    }
  });
}

test("the default pose is a valid v2 standing pose", () => {
  assert.equal(validatePose(DEFAULT_POSE), null);
  assert.equal(DEFAULT_POSE.v, 2);
  assert.equal(DEFAULT_POSE.yaw, 0);
  assert.deepEqual(DEFAULT_POSE.frames[0].rs, [80, 39, 94]);
  assert.deepEqual(DEFAULT_POSE.frames[0].lp, [80, 77, 72]);
});

test("joints pair across the midline; the head and a barbell have no counterpart", () => {
  assert.equal(counterpart("rs"), "ls");
  assert.equal(counterpart("lhl"), "rhl");
  assert.equal(counterpart("rload"), "lload");
  assert.equal(counterpart("h"), null);
  assert.equal(counterpart("load"), null);
  assert.deepEqual(loadJoints("none"), []);
  assert.deepEqual(loadJoints("barbell"), ["load"]);
  assert.deepEqual(loadJoints("single"), ["load"]);
  assert.deepEqual(loadJoints("dumbbells"), ["rload", "lload"]);
});

test("the side pane shows x and y; the front pane z and y, the right side on the left", () => {
  assert.deepEqual(panePoint([90, 70, 104], "side"), [90, 70]);
  assert.deepEqual(panePoint([90, 70, 104], "front"), [56, 70]);
  assert.deepEqual(handlePoint(DEFAULT_POSE, 0, "rw", "front"), [66, 78]);
  assert.deepEqual(handlePoint(DEFAULT_POSE, 0, "lw", "front"), [94, 78]);
  assert.deepEqual(handlePoint(DEFAULT_POSE, 1, "pair:w", "side"), [91.7, 76.2]);
  assert.equal(handlePoint(DEFAULT_POSE, 0, "bench:0"), undefined);
});

test("overlapping sides share a handle in the side pane; the front pane has every joint", () => {
  const side = paneHandles(DEFAULT_POSE, 0, "side").map(({ handle }) => handle);
  assert.deepEqual(side, ["h", "pair:s", "pair:e", "pair:w", "pair:p", "pair:k", "pair:a", "pair:hl", "pair:t"]);
  const front = paneHandles(DEFAULT_POSE, 0, "front").map(({ handle }) => handle);
  assert.deepEqual(new Set(front), new Set(JOINTS));

  const apart = moveJoint(DEFAULT_POSE, 1, "rw", "side", [100, 80]);
  const handles = paneHandles(apart, 1, "side").map(({ handle }) => handle);
  assert.ok(handles.includes("rw") && handles.includes("lw") && !handles.includes("pair:w"), "sides apart get a handle each");

  const loaded = setBench(setLoad(DEFAULT_POSE, "dumbbells"), "bench");
  assert.deepEqual(paneHandles(loaded, 0, "side").map(({ handle }) => handle).slice(-3), ["pair:load", "bench:0", "bench:1"]);
  assert.equal(paneHandles(loaded, 0, "front").some(({ handle }) => handle.startsWith("bench:")), false, "the bench is placed from the side");
  assert.deepEqual(paneHandles(setLoad(DEFAULT_POSE, "barbell"), 0, "front").at(-1), { handle: "load", point: [80, 78] });
});

test("a free drag sets the pane's two axes, keeps the depth and moves only that joint, clamped", () => {
  const side = moveJoint(DEFAULT_POSE, 1, "rp", "side", [60.04, 99.26]);
  assert.deepEqual(side.frames[1].rp, [60, 99.3, 88]);
  assert.deepEqual(side.frames[1].rk, DEFAULT_POSE.frames[1].rk, "free, the knee stays put");
  assert.deepEqual(side.frames[0].rp, DEFAULT_POSE.frames[0].rp, "frame A is untouched");
  assert.deepEqual(DEFAULT_POSE.frames[1].rp, [80, 77, 88], "the original pose is not mutated");

  const front = moveJoint(DEFAULT_POSE, 1, "rw", "front", [56, 70]);
  assert.deepEqual(front.frames[1].rw, [91.7, 70, 104], "dragging toward screen-left moves the right hand outward");
  assert.deepEqual(moveJoint(DEFAULT_POSE, 0, "rw", "front", [-12, 171]).frames[0].rw, [80, 160, 160], "clamped to the 160 box");
});

test("mirror moves the counterpart reflected across the midline", () => {
  const free = moveJoint(DEFAULT_POSE, 1, "rw", "front", [56, 70], { mirror: true });
  assert.deepEqual(free.frames[1].rw, [91.7, 70, 104]);
  assert.deepEqual(free.frames[1].lw, [91.7, 70, 56]);
  assert.deepEqual(moveJoint(DEFAULT_POSE, 1, "rw", "front", [56, 70]).frames[1].lw, DEFAULT_POSE.frames[1].lw, "off, each side moves alone");
  assert.deepEqual(moveJoint(DEFAULT_POSE, 0, "h", "front", [70, 26], { mirror: true }).frames[0].h, [80, 26, 90], "the head has no counterpart");
});

test("a pair handle moves the side the Left / Right / Both control picks", () => {
  const right = moveJoint(DEFAULT_POSE, 0, "pair:w", "side", [90, 80], { side: "right" });
  assert.deepEqual([right.frames[0].rw, right.frames[0].lw], [[90, 80, 94], [80, 78, 66]]);
  const left = moveJoint(DEFAULT_POSE, 0, "pair:w", "side", [90, 80], { side: "left" });
  assert.deepEqual([left.frames[0].rw, left.frames[0].lw], [[80, 78, 94], [90, 80, 66]]);
  const both = moveJoint(DEFAULT_POSE, 0, "pair:w", "side", [90, 80], { side: "both" });
  assert.deepEqual([both.frames[0].rw, both.frames[0].lw], [[90, 80, 94], [90, 80, 66]]);
});

test("locked, a side-pane drag toward the parent turns the bone out in z, never shortening it", () => {
  const options = locked(DEFAULT_POSE);
  // The right hand hangs 19 below the elbow; pull it halfway up.
  const moved = moveJoint(DEFAULT_POSE, 0, "rw", "side", [80, 69], options);
  const hand = moved.frames[0].rw;
  assert.deepEqual(hand.slice(0, 2), [80, 69]);
  assert.ok(hand[2] > 94 + 16, `level with the elbow, the hand swings away from the midline (z ${hand[2]})`);
  assert.ok(Math.abs(dist(hand, moved.frames[0].re) - 19) <= 0.1);
  const left = moveJoint(DEFAULT_POSE, 0, "lw", "side", [80, 69], options).frames[0].lw;
  assert.ok(left[2] < 66 - 16, "the left hand swings out to its own side");

  // Dragged past the bone's reach, the hand stops at full length, level in z.
  const far = moveJoint(DEFAULT_POSE, 0, "rw", "side", [80, 120], options).frames[0];
  assert.deepEqual(far.rw, [80, 78, 94]);
  // Once off the midline plane the hand stays on its side as it moves.
  const again = moveJoint(moved, 0, "rw", "side", [85, 65], options).frames[0].rw;
  assert.ok(again[2] > 94, "the side it was already on");
});

test("locked, a front-pane drag sets z and y and the length fixes x, forward when level", () => {
  const options = locked(DEFAULT_POSE);
  const moved = moveJoint(DEFAULT_POSE, 0, "rw", "front", [66, 69], options).frames[0];
  assert.equal(moved.rw[2], 94);
  assert.equal(moved.rw[1], 69);
  assert.ok(moved.rw[0] > 80 + 16, `level with the elbow, the hand comes forward (x ${moved.rw[0]})`);
  assert.ok(Math.abs(dist(moved.rw, moved.re) - 19) <= 0.1);
});

test("locked, a joint carries the rest of its limb, and a shoulder or hip moves its whole limb", () => {
  const options = locked(DEFAULT_POSE);
  const elbow = moveJoint(DEFAULT_POSE, 1, "re", "side", [95, 45], options).frames[1];
  const before = DEFAULT_POSE.frames[1];
  assert.deepEqual(elbow.rw.map((c, i) => Math.round((c - before.rw[i]) * 10) / 10), elbow.re.map((c, i) => Math.round((c - before.re[i]) * 10) / 10), "the hand moves with the elbow");
  assert.ok(Math.abs(dist(elbow.re, elbow.rs) - 20) <= 0.1);

  const shoulder = moveJoint(DEFAULT_POSE, 0, "rs", "side", [90, 41], options).frames[0];
  assert.deepEqual([shoulder.rs, shoulder.re, shoulder.rw], [[90, 41, 94], [90, 61, 94], [90, 80, 94]]);
  const hip = moveJoint(DEFAULT_POSE, 0, "rp", "front", [72, 75], options).frames[0];
  assert.deepEqual([hip.rp, hip.rt], [[80, 75, 88], [92, 148, 88]]);
  assert.deepEqual(hip.lp, DEFAULT_POSE.frames[0].lp, "the trunk is not locked: the other hip stays");
  const free = moveJoint(DEFAULT_POSE, 0, "rs", "side", [90, 41]).frames[0];
  assert.deepEqual(free.re, DEFAULT_POSE.frames[0].re, "free, the shoulder moves alone");
});

test("locked with mirror, the counterpart takes the reflected direction at its own length", () => {
  // Frame B's right arm is bent forward; give the left forearm a different length first.
  const uneven = moveJoint(DEFAULT_POSE, 1, "lw", "side", [91.7, 80]);
  const options = locked(uneven);
  const moved = moveJoint(uneven, 1, "re", "front", [56, 50], { ...options, mirror: true }).frames[1];
  const right = moved.re.map((c, i) => c - moved.rs[i]);
  const left = moved.le.map((c, i) => c - moved.ls[i]);
  assert.ok(Math.abs(right[0] - left[0]) <= 0.1 && Math.abs(right[1] - left[1]) <= 0.1 && Math.abs(right[2] + left[2]) <= 0.1, "reflected direction");
  assert.ok(Math.abs(dist(moved.lw, moved.le) - options.lengths[1].lw) <= 0.1, "each forearm its own length");
});

test("locked, a move that would leave the box is refused", () => {
  const options = locked(DEFAULT_POSE);
  // Dropping the hip 63 puts the foot below the box.
  assert.equal(moveJoint(DEFAULT_POSE, 0, "rp", "side", [80, 140], options), DEFAULT_POSE);
  // A hand 2 from the box's edge: nudging its shoulder 5 that way would push the hand out.
  const edge = moveJoint(DEFAULT_POSE, 0, "rw", "side", [2, 78]);
  assert.equal(nudgeJoint(edge, 0, "rs", "side", "ArrowLeft", true, locked(edge)), edge, "a nudge that carries a joint out is refused too");
  assert.notEqual(nudgeJoint(edge, 0, "rs", "side", "ArrowLeft", false, locked(edge)), edge, "1 still fits");
  assert.equal(moveJoint(DEFAULT_POSE, 0, "pair:p", "side", [80, 140], { ...options, side: "both" }), DEFAULT_POSE);
  assert.notEqual(moveJoint(DEFAULT_POSE, 0, "rp", "side", [80, 140]), DEFAULT_POSE, "free, it is clamped instead");
});

test("locked, a load at the hands moves with them", () => {
  const pair = setLoad(DEFAULT_POSE, "dumbbells");
  const moved = moveJoint(pair, 1, "re", "side", [95, 45], locked(pair)).frames[1];
  assert.deepEqual(moved.rload, moved.rw);
  assert.deepEqual(moved.lload, pair.frames[1].lload, "the other dumbbell stays with its hand");

  const bar = setLoad(DEFAULT_POSE, "barbell");
  const mirrored = moveJoint(bar, 1, "rw", "side", [95, 70], { ...locked(bar), mirror: true }).frames[1];
  assert.deepEqual(mirrored.load, [mirrored.rw[0], mirrored.rw[1], 80], "with both hands, the bar between them");
  const free = moveJoint(bar, 1, "rw", "side", [95, 70]).frames[1];
  assert.deepEqual(free.load, bar.frames[1].load, "free, the load is its own handle");
});

test("after any sequence of locked drags and nudges every bone keeps its measured length", () => {
  let pose = applyBasePose(setLoad(DEFAULT_POSE, "dumbbells"), "seated");
  const lengths = measureLengths(pose);
  let seed = 7;
  const random = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
  const handles = ["re", "rw", "le", "lw", "rk", "ra", "lk", "la", "rhl", "lt", "rs", "lp"];
  const keys = ["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown"];
  for (let i = 0; i < 300; i++) {
    const frame = i % 2;
    const pane = random() < 0.5 ? "side" : "front";
    const handle = handles[Math.floor(random() * handles.length)];
    const options = { lengths, mirror: random() < 0.5 };
    pose = random() < 0.6
      ? moveJoint(pose, frame, handle, pane, [20 + random() * 120, 20 + random() * 120], options)
      : nudgeJoint(pose, frame, handle, pane, keys[Math.floor(random() * 4)], random() < 0.3, options);
    assert.equal(validatePose(pose), null, `step ${i}`);
  }
  assertLengthsHeld(pose, lengths, "after 300 moves");
});

test("measured lengths are each frame's own 3D bones", () => {
  const lengths = measureLengths(DEFAULT_POSE);
  assert.equal(lengths.length, 2);
  assert.equal(lengths[0].re, 20);
  assert.equal(lengths[0].rw, 19);
  assert.equal(lengths[0].lk, 34);
  assert.ok(Math.abs(lengths[1].rw - Math.hypot(6.5, 17.9)) < 1e-9);
  assert.equal(Object.keys(lengths[0]).length, 12);
});

test("pointer positions map onto the box", () => {
  const rect = { left: 100, top: 50, width: 320, height: 320 };
  assert.deepEqual(clientToBox(260, 210, rect), [80, 80]);
  assert.deepEqual(clientToBox(0, 1000, rect), [0, 160]);
});

test("arrow keys nudge the selected handle in its pane, by 5 with shift", () => {
  assert.deepEqual(nudgeJoint(DEFAULT_POSE, 0, "h", "side", "ArrowLeft", false).frames[0].h, [79, 26, 80]);
  assert.deepEqual(nudgeJoint(DEFAULT_POSE, 0, "h", "side", "ArrowDown", true).frames[0].h, [80, 31, 80]);
  assert.deepEqual(nudgeJoint(DEFAULT_POSE, 0, "rw", "front", "ArrowLeft", true).frames[0].rw, [80, 78, 99], "left in the front pane is outward for the right hand");
  assert.deepEqual(nudgeJoint(DEFAULT_POSE, 0, "pair:t", "side", "ArrowRight", false, { side: "left" }).frames[0].lt, [93, 150, 72]);
  assert.equal(nudgeJoint(DEFAULT_POSE, 0, "h", "side", "Enter", false), null);
  assert.equal(nudgeJoint(DEFAULT_POSE, 0, "load", "front", "ArrowUp", false), null, "the load selected before it was removed");
  assert.equal(nudgeJoint(DEFAULT_POSE, 0, "bench:2", "side", "ArrowUp", false), null, "a bench point selected before the bench went away");
});

test("the load type places its points at the hands; none removes them and the load trace", () => {
  const bar = setLoad(DEFAULT_POSE, "barbell");
  assert.equal(bar.load, "barbell");
  assert.deepEqual(bar.frames[0].load, [80, 78, 80], "between the hands");
  assert.equal(validatePose(bar), null);
  const single = setLoad(bar, "single");
  assert.deepEqual(single.frames[1].load, [91.7, 76.2, 80]);
  const pair = setLoad(toggleTrace(bar, "load"), "dumbbells");
  assert.deepEqual([pair.frames[0].rload, pair.frames[0].lload], [[80, 78, 94], [80, 78, 66]]);
  assert.equal("load" in pair.frames[0], false);
  assert.equal(validatePose(pair), null);
  assert.deepEqual(pair.trace, ["hip", "load"]);
  const none = setLoad(pair, "none");
  assert.deepEqual(Object.keys(none.frames[0]).sort(), [...JOINTS].sort());
  assert.deepEqual(none.trace, ["hip"]);
  assert.equal(validatePose(none), null);
  assert.deepEqual(setLoad(moveJoint(bar, 0, "load", "side", [90, 90]), "barbell").frames[0].load, [90, 90, 80], "the same type keeps its points");
});

test("traces toggle in and out", () => {
  assert.deepEqual(toggleTrace(DEFAULT_POSE, "hip").trace, []);
  assert.deepEqual(toggleTrace({ ...DEFAULT_POSE, trace: [] }, "hip").trace, ["hip"]);
});

test("validation mirrors the API's v2 schema", () => {
  const without = (frame, joint) => Object.fromEntries(Object.entries(frame).filter(([j]) => j !== joint));
  assert.match(validatePose(null), /object/);
  assert.match(validatePose({ ...DEFAULT_POSE, extra: 1 }), /unknown field "extra"/);
  assert.match(validatePose(projectPose(DEFAULT_POSE)), /v must be 2/);
  assert.match(validatePose({ ...DEFAULT_POSE, frames: [DEFAULT_POSE.frames[0]] }), /exactly 2/);
  assert.match(validatePose({ ...DEFAULT_POSE, load: true }), /load must be one of/);
  assert.match(validatePose({ ...DEFAULT_POSE, load: "barbell" }), /missing joint "load"/);
  assert.match(validatePose({ ...setLoad(DEFAULT_POSE, "barbell"), load: "dumbbells" }), /missing joint "rload"/);
  assert.match(validatePose({ ...setLoad(DEFAULT_POSE, "barbell"), load: "none" }), /unknown joint "load"/);
  assert.match(validatePose({ ...DEFAULT_POSE, frames: [without(DEFAULT_POSE.frames[0], "lhl"), DEFAULT_POSE.frames[1]] }), /missing joint "lhl"/);
  assert.match(validatePose({ ...DEFAULT_POSE, frames: [{ ...DEFAULT_POSE.frames[0], s: [80, 39, 80] }, DEFAULT_POSE.frames[1]] }), /unknown joint "s"/);
  assert.match(validatePose({ ...DEFAULT_POSE, frames: [{ ...DEFAULT_POSE.frames[0], h: [80, 26] }, DEFAULT_POSE.frames[1]] }), /must be \[x, y, z\]/);
  assert.match(validatePose({ ...DEFAULT_POSE, frames: [{ ...DEFAULT_POSE.frames[0], rw: [80, 78, 161] }, DEFAULT_POSE.frames[1]] }), /outside 0–160/);
  assert.match(validatePose({ ...DEFAULT_POSE, trace: ["knee"] }), /unknown trace/);
  assert.match(validatePose({ ...DEFAULT_POSE, trace: ["hip", "hip"] }), /duplicate trace/);
  assert.match(validatePose({ ...DEFAULT_POSE, yaw: 12.5 }), /yaw must be a whole number/);
  assert.match(validatePose({ ...DEFAULT_POSE, yaw: 181 }), /yaw must be a whole number/);
  assert.match(validatePose({ ...DEFAULT_POSE, yaw: undefined }), /yaw must be a whole number/);
  assert.equal(validatePose({ ...DEFAULT_POSE, yaw: -180 }), null);
});

test("validation mirrors the API's bench rules", () => {
  assert.match(validatePose({ ...DEFAULT_POSE, bench: [[40, 115]] }), /bench must have 2–4 points/);
  assert.match(validatePose({ ...DEFAULT_POSE, bench: [[1, 1], [2, 2], [3, 3], [4, 4], [5, 5]] }), /bench must have 2–4 points/);
  assert.match(validatePose({ ...DEFAULT_POSE, bench: [[40, 115], [120]] }), /bench points must be \[x, y\]/);
  assert.match(validatePose({ ...DEFAULT_POSE, bench: [[40, 115], [161, 115]] }), /bench is outside 0–160/);
});

test("save sends the validated v2 pose, reviewed, to the entry's endpoint", () => {
  const edited = moveJoint(editablePose(family), 1, "rp", "side", [58, 100]);
  const request = poseSaveRequest(family, edited);
  assert.deepEqual(request, {
    url: "/session-api/admin/exercise-families/f-1/pose",
    method: "PUT",
    body: { pose: edited, status: "reviewed" },
  });
  assert.equal(request.body.pose.v, 2);
  assert.equal(poseSaveRequest(movement, DEFAULT_POSE).url, "/session-api/admin/movements/m-1/pose");
  const invalid = structuredClone(DEFAULT_POSE);
  delete invalid.frames[0].h;
  assert.throws(() => poseSaveRequest(movement, invalid), /missing joint "h"/);
});

test("inherit deletes a family's override; a movement has none", () => {
  assert.deepEqual(poseInheritRequest({ ...family, pose: DEFAULT_POSE, inherits: false }), {
    url: "/session-api/admin/exercise-families/f-1/pose",
    method: "DELETE",
  });
  assert.throws(() => poseInheritRequest(movement), /family/);
});

test("no figure sends status none and no pose, for a movement or a family (#3134)", () => {
  assert.deepEqual(poseNoneRequest(family), {
    url: "/session-api/admin/exercise-families/f-1/pose",
    method: "PUT",
    body: { status: "none" },
  });
  assert.equal(poseNoneRequest(movement).url, "/session-api/admin/movements/m-1/pose");
});

test("revert restores the generated pose as generated", () => {
  assert.deepEqual(poseRevertRequest(movement), {
    url: "/session-api/admin/movements/m-1/pose",
    method: "PUT",
    body: { pose: DEFAULT_POSE, status: "generated" },
  });
  assert.deepEqual(poseRevertRequest({ ...movement, generated_pose: projectPose(DEFAULT_POSE) }).body.pose, DEFAULT_POSE, "a v1 is lifted");
  assert.throws(() => poseRevertRequest(family), /no generated pose/);
});

test("editing starts from the entry's own pose, else what it inherits, else standing", () => {
  assert.deepEqual(editablePose(family), DEFAULT_POSE);
  assert.notEqual(editablePose(family), DEFAULT_POSE, "a copy, not the entry's object");
  assert.deepEqual(editablePose({ ...family, resolved_pose: null }), DEFAULT_POSE);
  assert.deepEqual(editablePose({ ...family, pose: { ...DEFAULT_POSE, trace: undefined } }).trace, []);
  assert.deepEqual(editablePose({ ...family, resolved_pose: projectPose(DEFAULT_POSE) }), DEFAULT_POSE, "a v1 pose is lifted");
  assert.equal(editablePose({ ...family, pose: { ...DEFAULT_POSE, yaw: 35 } }).yaw, 35);
  const movementPose = { ...DEFAULT_POSE, yaw: 90 };
  assert.equal(editablePose({ ...family, inherits: false, resolved_pose: null, movement_pose: movementPose }).yaw, 90, "an unreviewed family starts from its movement's (#3259)");
});

test("copy from movement takes the movement's pose and keeps the family's load", () => {
  const loaded = toggleTrace(setLoad(DEFAULT_POSE, "dumbbells"), "load");
  const moved = setYaw(moveJoint(DEFAULT_POSE, 1, "rp", "side", [60, 99]), 35);
  const copied = copyFromMovement(loaded, moved);
  assert.deepEqual(copied.frames[1].rp, [60, 99, 88]);
  assert.equal(copied.load, "dumbbells");
  assert.deepEqual(copied.frames[1].rload, copied.frames[1].rw);
  assert.deepEqual(copied.trace, ["hip", "load"]);
  assert.equal(copied.yaw, 35, "and its default view");
  assert.equal(validatePose(copied), null);
  assert.deepEqual(copyFromMovement(DEFAULT_POSE, moved), moved);
});

test("the default view is a whole angle from −180 to 180, turned by dragging the preview", () => {
  assert.deepEqual(VIEWS.map(({ yaw }) => yaw), [0, 35, 90]);
  assert.equal(normalizeYaw(35.4), 35);
  assert.equal(normalizeYaw(190), -170);
  assert.equal(normalizeYaw(-200), 160);
  assert.equal(normalizeYaw(-180), -180);
  assert.equal(turnYaw(0, 50, 100), 90, "half the width is a quarter turn");
  assert.equal(turnYaw(170, 40, 100), -118);
  assert.equal(turnYaw(35, 0, 0), 35, "a zero-width box still gives an angle");
  const turned = setYaw(DEFAULT_POSE, 90.2);
  assert.equal(turned.yaw, 90);
  assert.equal(DEFAULT_POSE.yaw, 0, "the original pose is not mutated");
  assert.equal(validatePose(turned), null);
});

// Copying a frame, flipping, swapping sides and the base-pose library: start
// both frames from one position and only draw the movement.

test("copying a frame makes the other frame the same, load included", () => {
  const loaded = setLoad(DEFAULT_POSE, "barbell");
  const toB = copyFrame(loaded, 0);
  assert.deepEqual(toB.frames[1], loaded.frames[0]);
  assert.notEqual(toB.frames[1], toB.frames[0], "a copy, so the frames still edit apart");
  assert.notEqual(toB.frames[1].rw, toB.frames[0].rw);
  const toA = copyFrame(loaded, 1);
  assert.deepEqual(toA.frames[0], loaded.frames[1]);
  assert.deepEqual(loaded.frames[0].rw, [80, 78, 94], "the original pose is not mutated");
  assert.equal(validatePose(toA), null);
});

test("flipping mirrors every joint front to back, and twice is the original", () => {
  const loaded = setLoad(DEFAULT_POSE, "barbell");
  const flipped = mirrorPose(loaded);
  assert.deepEqual(flipped.frames[0].rt, [68, 150, 88], "z is kept");
  assert.deepEqual(flipped.frames[1].load, [68.3, 76.2, 80]);
  assert.equal(validatePose(flipped), null);
  assert.deepEqual(mirrorPose(flipped), loaded);
});

test("swapping left and right gives each side the other's position, reflected", () => {
  // A left-arm row: only the left hand raised and out.
  const row = moveJoint(setLoad(DEFAULT_POSE, "dumbbells"), 1, "lw", "front", [110, 60]);
  const swapped = swapSides(row);
  assert.deepEqual(swapped.frames[1].rw, [91.7, 60, 110]);
  assert.deepEqual(swapped.frames[1].lw, [91.7, 76.2, 66]);
  assert.deepEqual(swapped.frames[1].rload, [91.7, 76.2, 94], "the dumbbells swap too");
  assert.deepEqual(swapped.frames[0], row.frames[0], "a symmetrical frame is unchanged");
  assert.equal(validatePose(swapped), null);
  assert.deepEqual(swapSides(swapped), row);
});

test("every base pose is a valid 3D figure with the generator's limb lengths", () => {
  assert.deepEqual(new Set(BASE_POSES.map((base) => base.id)).size, BASE_POSES.length);
  const mid = (a, b) => a.map((c, i) => (c + b[i]) / 2);
  for (const base of BASE_POSES) {
    const pose = applyBasePose(DEFAULT_POSE, base.id);
    assert.equal(validatePose(pose), null, base.id);
    assert.deepEqual(pose.frames[0], pose.frames[1], `${base.id}: both frames the same`);
    assert.notEqual(pose.frames[0], pose.frames[1]);
    const frame = pose.frames[0];
    for (const side of ["r", "l"]) {
      for (const [from, to, want] of [["p", "k", 34], ["k", "a", 34], ["s", "e", 20], ["e", "w", 19]]) {
        const got = dist(frame[side + from], frame[side + to]);
        assert.ok(Math.abs(got - want) < 0.2, `${base.id}: ${side}${from}–${side}${to} is ${got}`);
      }
    }
    const shoulders = mid(frame.rs, frame.ls);
    assert.ok(Math.abs(dist(shoulders, mid(frame.rp, frame.lp)) - 38) < 0.2, `${base.id}: torso`);
    assert.ok(Math.abs(dist(frame.h, shoulders) - 13) < 0.2, `${base.id}: neck`);
    assert.deepEqual([frame.rs[2], frame.ls[2], frame.rp[2], frame.lp[2], frame.h[2]], [94, 66, 88, 72, 80], `${base.id}: shoulders 14 and hips 8 from the midline`);
    for (const [joint, [, y]] of Object.entries(frame)) assert.ok(y <= 150.05, `${base.id}: ${joint} is below the ground`);
    assert.equal("bench" in pose, base.id !== "standing", `${base.id}: every base pose but standing brings a bench`);
  }
});

test("the base poses are standing, seated, and lying or prone at each bench angle", () => {
  const frameOf = (id) => basePose(id)?.frame ?? null;
  assert.deepEqual(frameOf("standing"), DEFAULT_POSE.frames[0]);
  assert.equal(frameOf("kneeling"), null);
  assert.equal(applyBasePose(DEFAULT_POSE, "kneeling"), null);

  const seated = frameOf("seated");
  assert.deepEqual(seated.rp, [62, 110, 88]);
  assert.equal(seated.rk[1], seated.rp[1], "thighs level");
  assert.ok(seated.rs[1] < seated.rp[1] && seated.rs[0] === seated.rp[0], "torso upright");

  const flat = frameOf("supine:0");
  assert.equal(flat.rs[1], flat.rp[1], "flat: shoulders level with the hips");
  assert.ok(flat.h[0] < flat.rp[0], "lying back, the head is on the left");
  assert.equal(flat.rhl[1], 150, "feet on the floor");
  // Raising the bench raises the shoulders; a decline drops them below the hips.
  const heights = [-15, 0, 15, 30, 45, 60, 75].map((angle) => frameOf(`supine:${angle}`).rs[1]);
  assert.deepEqual(heights, [...heights].sort((a, b) => b - a));
  assert.ok(heights[0] > flat.rp[1]);

  const prone = frameOf("prone:0");
  assert.equal(prone.rs[1], prone.rp[1]);
  assert.equal(prone.rp[1], flat.rp[1] - 1, "the same bench, within a point");
  assert.ok(prone.h[0] > prone.rp[0], "prone, the head is on the right");
  assert.ok(prone.rw[1] > prone.rs[1] && prone.rw[0] === prone.rs[0], "arms hang straight down");
  const incline = frameOf("prone:45");
  assert.ok(incline.rs[1] < incline.rp[1]);
  assert.equal(incline.rt[1], 150, "toes on the floor");

  assert.deepEqual(basePoseGroups().map(({ group, poses }) => [group, poses.length]), [[null, 2], ["Lying on bench", 7], ["Prone on bench", 5]]);
});

test("a base pose keeps the load at the hands and the traces", () => {
  const loaded = toggleTrace(setLoad(DEFAULT_POSE, "dumbbells"), "load");
  const pose = applyBasePose(loaded, "supine:30");
  assert.equal(pose.load, "dumbbells");
  assert.deepEqual(pose.frames[0].rload, pose.frames[0].rw);
  assert.deepEqual(pose.frames[1].lload, pose.frames[1].lw);
  assert.deepEqual(pose.trace, ["hip", "load"]);
  assert.equal(validatePose(pose), null);
  assert.deepEqual(Object.keys(applyBasePose(DEFAULT_POSE, "supine:30").frames[0]).sort(), [...JOINTS].sort());
});

// The bench or platform: part of the pose, the same in both frames.

test("a bench pose's pad sits just under the body, seat first", () => {
  const flat = basePose("supine:0");
  assert.deepEqual(flat.bench, [[106.5, 115.5], [27.5, 115.5]]);
  const incline = basePose("supine:45");
  assert.equal(incline.bench.length, 3);
  assert.equal(incline.bench[0][1], incline.bench[1][1], "the seat is level");
  assert.ok(incline.bench[2][1] < incline.frame.h[1] + 12 && incline.bench[2][0] < incline.frame.rs[0], "the back reaches the head");
  assert.ok(basePose("supine:-15").bench[2][1] > 115.5, "a decline's back drops below the seat");
  const prone = basePose("prone:30");
  assert.ok(prone.bench[2][0] < prone.frame.rs[0] && prone.bench[2][1] > prone.frame.rs[1], "the chest pad stops under the shoulder");
  assert.deepEqual(basePose("seated").bench, [[52, 114.5], [84, 114.5]]);
  assert.equal(basePose("standing").bench, null);
});

test("a bench draws its pad and two legs from the ends of its first segment", () => {
  assert.equal(benchParts(undefined), null);
  assert.equal(benchParts([[40, 115]]), null);
  assert.deepEqual(benchParts([[40, 115], [120, 115], [130, 80]]), {
    pads: [[[40, 115], [120, 115], [130, 80]]],
    edges: [],
    legs: [[[40, 115], [40, 150]], [[120, 115], [120, 150]]],
  });
  assert.deepEqual(benchParts([[40, 149], [120, 149]]).legs, [], "a pad on the ground has no legs");
});

test("a bench or platform is added, dragged and nudged by its points in the side pane, and removed", () => {
  const benched = setBench(DEFAULT_POSE, "bench");
  assert.deepEqual(benched.bench, [[40, 115], [120, 115]]);
  assert.equal("bench" in DEFAULT_POSE, false, "the original pose is not mutated");
  assert.equal(validatePose(benched), null);
  assert.deepEqual(setBench(benched, "platform").bench, [[55, 138], [110, 138]]);

  const moved = moveJoint(benched, 1, "bench:1", "side", [130.04, 200]);
  assert.deepEqual(moved.bench, [[40, 115], [130, 160]]);
  assert.deepEqual(moved.frames, benched.frames, "the figure does not move");
  assert.deepEqual(handlePoint(moved, 0, "bench:1"), [130, 160]);
  assert.equal(moveJoint(benched, 1, "bench:1", "front", [130, 100]), benched, "not from the front");
  assert.deepEqual(nudgeJoint(benched, 0, "bench:0", "side", "ArrowUp", true).bench[0], [40, 110]);
  assert.deepEqual(mirrorPose(benched).bench, [[120, 115], [40, 115]]);
  assert.deepEqual(swapSides(benched).bench, benched.bench);
  assert.deepEqual(copyFrame(benched, 0).bench, benched.bench);

  const removed = setBench(benched, null);
  assert.equal("bench" in removed, false);
  assert.deepEqual(removed, DEFAULT_POSE);
});

test("a base pose replaces the bench, and standing removes it", () => {
  const lying = applyBasePose(setBench(DEFAULT_POSE, "platform"), "supine:0");
  assert.deepEqual(lying.bench, [[106.5, 115.5], [27.5, 115.5]]);
  assert.equal("bench" in applyBasePose(lying, "standing"), false);
  assert.deepEqual(editablePose({ ...family, resolved_pose: lying }).bench, lying.bench, "an inherited bench is edited too");
  assert.equal("bench" in editablePose({ ...family, resolved_pose: { ...DEFAULT_POSE, bench: [] } }), false);
  assert.deepEqual(copyFromMovement(DEFAULT_POSE, lying).bench, lying.bench);
  assert.deepEqual(poseSaveRequest(movement, lying).body.pose.bench, lying.bench);
  assert.deepEqual(copyFromMovement(DEFAULT_POSE, liftPose(projectPose(lying))), lying, "a v1 movement pose is lifted");
});

// The page.

test("the editor page wires drag, save, revert, inherit and copy to the API", () => {
  assert.match(page, /moveJoint\(/);
  assert.match(page, /nudgeJoint\(/);
  assert.match(page, /poseSaveRequest\(/);
  assert.match(page, /poseRevertRequest\(/);
  assert.match(page, /poseInheritRequest\(/);
  assert.match(page, /Use the movement&apos;s figure/);
  assert.match(page, /<PoseIcon pose=\{entry\.movement_pose\}/);
  assert.match(page, /copyFromMovement\(/);
  assert.match(page, /onPointerMove/);
  assert.match(page, /onKeyDown/);
  assert.match(api, /\/session-api\/admin\/poses\/\$\{kind\}\/\$\{id\}/);
});

test("each frame has a side and a front pane, with mirror, lock and the side control", () => {
  assert.match(page, /pane="side"/);
  assert.match(page, /pane="front"/);
  assert.match(page, /paneHandles\(pose, frame, pane\)/);
  assert.match(page, /Mirror left and right/);
  assert.match(page, /const \[mirror, setMirror\] = useState\(true\)/);
  assert.match(page, /const \[lock, setLock\] = useState\(true\)/);
  assert.match(page, /Lock limb lengths/);
  assert.match(page, /measureLengths\(/);
  for (const side of ["Left", "Right", "Both"]) assert.match(page, new RegExp(`"${side}"`));
});

test("the page offers the load type, the views, the default view and swap", () => {
  assert.match(page, /\(LOAD_KINDS as PoseLoad\[\]\)\.map/);
  assert.match(page, /setLoad\(pose, event\.target\.value/);
  assert.match(page, /VIEWS\.map/);
  assert.match(page, /turnYaw\(/);
  assert.match(page, /Use as default view/);
  assert.match(page, /setYaw\(pose, view\)/);
  assert.match(page, /swapSides\(pose\)/);
  assert.match(page, /Swap left and right/);
});

test("the editor page offers copy-frame, the base poses, flip and the bench", () => {
  assert.match(page, /copyFrame\(pose, frame\)/);
  assert.match(page, /Copy to \{FRAME_NAMES\[1 - frame\]\}/);
  assert.match(page, /applyBasePose\(/);
  assert.match(page, /basePoseGroups\(\)/);
  assert.match(page, /mirrorPose\(/);
  assert.match(page, /setBench\(pose, "bench"\)/);
  assert.match(page, /setBench\(pose, "platform"\)/);
  assert.match(page, /setBench\(pose, null\)/);
  const figure = readFileSync(new URL("../app/pose-figure.tsx", import.meta.url), "utf8");
  assert.match(figure, /benchParts\(figure\.bench, view\)/);
  assert.match(figure, /bench=\{false\}/, "an icon is the figure alone");
});
