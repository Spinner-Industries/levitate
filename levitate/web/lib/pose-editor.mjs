// The admin pose editor (#2255, ADR 055; 3D since #2709, ADR 065): edits a
// v2 pose in place of the JSON — each frame in a side pane (x, y) and a front
// pane (z, y), a joint's counterpart mirrored with it, limb lengths held, the
// load type and traces — and builds the requests that save it, revert it to
// the generated pose, or clear a family's override so it inherits its
// movement's again. validatePose mirrors the API's db.ParsePose so a bad pose
// is caught before it is sent.

import { BENCH_MAX_POINTS, BOX, JOINTS, LOAD_KINDS, liftPose } from "./pose-figure.mjs";
import { basePose } from "./pose-presets.mjs";

const TRACES = ["load", "hip"];
const NUDGE = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
const MAX_YAW = 180;

/** Standing still: the generator's "stand" template, lifted to 3D, tracing the hip. */
export const DEFAULT_POSE = liftPose({
  v: 1,
  frames: [
    { h: [80, 26], s: [80, 39], e: [80, 59], w: [80, 78], p: [80, 77], k: [80, 111], a: [80, 145], hl: [75, 150], t: [92, 150] },
    { h: [80, 26], s: [80, 39], e: [85.2, 58.3], w: [91.7, 76.2], p: [80, 77], k: [80, 111], a: [80, 145], hl: [75, 150], t: [92, 150] },
  ],
  load: false,
  trace: ["hip"],
});

/** The preview's views: the side, front three-quarter and front (ADR 065). */
export const VIEWS = [
  { label: "Side", yaw: 0 },
  { label: "Three-quarter", yaw: 35 },
  { label: "Front", yaw: 90 },
];

const round = (v) => Math.round(v * 10) / 10 + 0;
const clamp = (v) => round(Math.min(BOX, Math.max(0, v)));

// A bench or platform to start from, dragged into place by its ends.
const BENCHES = { bench: [[40, 115], [120, 115]], platform: [[55, 138], [110, 138]] };
const BENCH_POINT = /^bench:(\d+)$/;
const PAIR = /^pair:(.+)$/;

// Each limb's bones, by the joint further from the trunk: its parent is the
// end nearer the trunk, and moving a joint carries every joint after it.
const PARENT = { e: "s", w: "e", k: "p", a: "k", hl: "a", t: "a" };
const FOLLOWERS = { s: ["e", "w"], e: ["w"], w: [], p: ["k", "a", "hl", "t"], k: ["a", "hl", "t"], a: ["hl", "t"], hl: [], t: [] };
const SIDED = ["s", "e", "w", "p", "k", "a", "hl", "t", "load"];
// A pane's [horizontal, vertical, depth] axes: the side pane draws x and y,
// the front pane z and y.
const PANE_AXES = { side: [0, 1, 2], front: [2, 1, 0] };
// Two sides closer than this in the side pane share one handle.
const OVERLAP = 1;

/** "r" or "l" for a sided joint ("rs", "lload"), else null. */
const sideOf = (joint) => (/^[rl]/.test(joint) && SIDED.includes(joint.slice(1)) ? joint[0] : null);
const baseOf = (joint) => (sideOf(joint) ? joint.slice(1) : joint);

/** The same joint on the other side, or null for the head and a barbell. */
export function counterpart(joint) {
  const side = sideOf(joint);
  return side ? `${side === "r" ? "l" : "r"}${joint.slice(1)}` : null;
}

const reflect = ([x, y, z]) => [x, y, BOX - z];
const distance = (a, b) => Math.hypot(...a.map((c, i) => c - b[i]));

/** A v2 copy of a pose to edit (a v1 is lifted), with an absent trace as [] and an empty bench left out. */
function clonePose(pose) {
  pose = liftPose(pose);
  const copy = {
    v: /** @type {2} */ (2),
    frames: pose.frames.map((frame) => structuredClone(frame)),
    load: LOAD_KINDS.includes(pose.load) ? pose.load : "none",
    trace: [...(pose.trace ?? [])],
    yaw: pose.yaw ?? 0,
  };
  if (pose.bench?.length) copy.bench = pose.bench.map((xy) => [...xy]);
  return copy;
}

const isPoint = (xy, n) => Array.isArray(xy) && xy.length === n && xy.every((c) => typeof c === "number");

/** The load points a load type places in every frame. */
export function loadJoints(load) {
  return load === "dumbbells" ? ["rload", "lload"] : load === "barbell" || load === "single" ? ["load"] : [];
}

/** A joint as a point in a pane: [x, y] from the side, [160 − z, y] from the front (the right side on the left). */
export function panePoint(point, pane) {
  return pane === "front" ? [round(BOX - point[2]), point[1]] : [point[0], point[1]];
}

/** A point with the pane's two axes set from a pane position, keeping its depth. */
function fromPane(point, pane, [u, v]) {
  const next = [...point];
  if (pane === "front") next[2] = BOX - u;
  else next[0] = u;
  next[1] = v;
  return next;
}

/**
 * A pane's handles for one frame, as { handle, point }: the head, each sided
 * joint and the load points, then (side pane only) "bench:<i>" for each bench
 * point. In the side pane a left and right joint that overlap share one
 * "pair:<joint>" handle, which moves the side the Left / Right / Both control
 * picks.
 */
export function paneHandles(pose, frameIndex, pane) {
  const frame = pose.frames[frameIndex];
  const handles = [{ handle: "h", point: panePoint(frame.h, pane) }];
  for (const base of SIDED) {
    const [right, left] = [frame[`r${base}`], frame[`l${base}`]];
    if (!right || !left) continue;
    if (pane === "side" && distance(panePoint(right, pane), panePoint(left, pane)) < OVERLAP) {
      handles.push({ handle: `pair:${base}`, point: panePoint(right, pane) });
    } else {
      handles.push({ handle: `r${base}`, point: panePoint(right, pane) }, { handle: `l${base}`, point: panePoint(left, pane) });
    }
  }
  if (frame.load) handles.push({ handle: "load", point: panePoint(frame.load, pane) });
  if (pane === "side") (pose.bench ?? []).forEach((xy, i) => handles.push({ handle: `bench:${i}`, point: xy }));
  return handles;
}

/** Where a handle is in a pane: a frame's joint, a pair's right side, or a bench point (the same in both frames). */
export function handlePoint(pose, frameIndex, handle, pane = "side") {
  const bench = BENCH_POINT.exec(handle);
  if (bench) return pane === "side" ? pose.bench?.[Number(bench[1])] : undefined;
  const pair = PAIR.exec(handle);
  const point = pose.frames[frameIndex][pair ? `r${pair[1]}` : handle];
  return point && panePoint(point, pane);
}

/**
 * Every bone's 3D length, per frame, keyed by the joint further from the
 * trunk ("re" is shoulder–elbow). Measured when a pose is loaded or replaced
 * whole, and held while its joints move.
 */
export function measureLengths(pose) {
  return pose.frames.map((frame) => {
    const lengths = {};
    for (const side of ["r", "l"]) {
      for (const [child, parent] of Object.entries(PARENT)) lengths[side + child] = distance(frame[side + child], frame[side + parent]);
    }
    return lengths;
  });
}

/** The pose the editor starts from: the entry's own, else the one it inherits or could, else standing. */
export function editablePose(entry) {
  return clonePose(entry.pose ?? entry.resolved_pose ?? entry.movement_pose ?? DEFAULT_POSE);
}

/** Why a pose isn't a valid v2 pose, or null. */
export function validatePose(pose) {
  if (!pose || typeof pose !== "object") return "pose must be an object";
  const unknown = Object.keys(pose).find((key) => !["v", "frames", "load", "trace", "bench", "yaw"].includes(key));
  if (unknown) return `unknown field "${unknown}"`;
  if (pose.v !== 2) return "v must be 2";
  if (!Array.isArray(pose.frames) || pose.frames.length !== 2) return "frames must have exactly 2 entries";
  if (!LOAD_KINDS.includes(pose.load)) return `load must be one of ${LOAD_KINDS.join(", ")}`;
  const required = [...JOINTS, ...loadJoints(pose.load)];
  for (const [i, frame] of pose.frames.entries()) {
    const missing = required.find((joint) => !frame?.[joint]);
    if (missing) return `frame ${i} is missing joint "${missing}"`;
    for (const [joint, xyz] of Object.entries(frame)) {
      if (!required.includes(joint)) return `frame ${i} has unknown joint "${joint}" for load "${pose.load}"`;
      if (!isPoint(xyz, 3)) return `frame ${i} joint "${joint}" must be [x, y, z]`;
      if (xyz.some((c) => c < 0 || c > BOX)) return `frame ${i} joint "${joint}" is outside 0–${BOX}`;
    }
  }
  if (pose.bench !== undefined) {
    if (!Array.isArray(pose.bench) || pose.bench.length < 2 || pose.bench.length > BENCH_MAX_POINTS) return `bench must have 2–${BENCH_MAX_POINTS} points`;
    if (!pose.bench.every((xy) => isPoint(xy, 2))) return "bench points must be [x, y]";
    if (pose.bench.flat().some((c) => c < 0 || c > BOX)) return `bench is outside 0–${BOX}`;
  }
  const trace = pose.trace ?? [];
  const bad = trace.find((t) => !TRACES.includes(t));
  if (bad) return `unknown trace "${bad}"`;
  if (new Set(trace).size !== trace.length) return "duplicate trace";
  if (!Number.isInteger(pose.yaw) || Math.abs(pose.yaw) > MAX_YAW) return `yaw must be a whole number from -${MAX_YAW} to ${MAX_YAW}`;
  return null;
}

/** A joint and, when lengths are held, every joint after it on its limb, moved so the joint lands at `at`. */
function carry(frame, joint, at, held) {
  const moved = new Map([[joint, at]]);
  if (!held || !sideOf(joint)) return moved;
  const delta = at.map((c, i) => c - frame[joint][i]);
  for (const follower of FOLLOWERS[baseOf(joint)] ?? []) {
    const id = sideOf(joint) + follower;
    moved.set(id, frame[id].map((c, i) => c + delta[i]));
  }
  return moved;
}

/**
 * Where a joint goes for a pane position. Free, it takes the pane's two axes
 * and keeps its depth. Held, a joint with a parent turns its bone about the
 * parent: the pointer's offset from the parent in the pane, cut to the bone's
 * length, and the depth that keeps the length, on the side of the parent the
 * joint was already on (if level: away from the midline from the side,
 * forward from the front).
 */
function solve(frame, joint, pane, uv, lengths) {
  const target = fromPane(frame[joint], pane, uv);
  const parentBase = PARENT[baseOf(joint)];
  if (!lengths || !sideOf(joint) || !parentBase) return target;
  const parent = frame[sideOf(joint) + parentBase];
  const length = lengths[joint];
  const [a, b, c] = PANE_AXES[pane];
  let da = target[a] - parent[a];
  let db = target[b] - parent[b];
  const offset = Math.hypot(da, db);
  if (offset > length) [da, db] = [(da * length) / offset, (db * length) / offset];
  const depth = Math.sqrt(Math.max(0, length ** 2 - da ** 2 - db ** 2));
  const was = frame[joint][c] - parent[c];
  const away = pane === "front" ? 1 : sideOf(joint) === "r" ? 1 : -1;
  const at = [];
  at[a] = parent[a] + da;
  at[b] = parent[b] + db;
  at[c] = parent[c] + (Math.abs(was) > 1e-9 ? Math.sign(was) : away) * depth;
  return at;
}

/**
 * The counterpart of a moved joint: reflected across the midline, or — with
 * lengths held — its own bone, from its own parent, in the reflected direction.
 */
function mirrorOf(frame, joint, at, lengths) {
  const other = counterpart(joint);
  const parentBase = PARENT[baseOf(joint)];
  if (!lengths || !parentBase) return reflect(at);
  const parent = frame[sideOf(joint) + parentBase];
  const bone = at.map((c, i) => c - parent[i]);
  const size = Math.hypot(...bone) || 1;
  const otherParent = frame[sideOf(other) + parentBase];
  return reflect(bone).map((c, i) => otherParent[i] + (c / size) * lengths[other]);
}

/** @typedef {{ mirror?: boolean, lengths?: Record<string, number>[] | null, side?: string }} MoveOptions */

/**
 * One joint (and its counterpart with mirror) to a pane position; the pose unchanged if held lengths would leave the box.
 * @param {MoveOptions} [options]
 */
function moveOne(pose, frameIndex, joint, pane, uv, options = {}) {
  const { mirror = false, lengths = null } = options;
  const frame = pose.frames[frameIndex];
  if (!frame?.[joint]) return pose;
  const held = lengths?.[frameIndex] ?? null;
  // Rounded before the limb is carried, so the joints after it keep their
  // bones exactly and only this bone takes the rounding.
  const at = solve(frame, joint, pane, uv, held).map(round);
  const moved = carry(frame, joint, at, held);
  const other = mirror ? counterpart(joint) : null;
  if (other && frame[other]) for (const [id, point] of carry(frame, other, mirrorOf(frame, joint, at, held).map(round), held)) moved.set(id, point);

  // A load at the hands moves with them: a dumbbell with its hand, a bar or
  // single load by the hands' mean.
  if (held) {
    const shift = (hand) => (moved.has(hand) ? moved.get(hand).map((c, i) => c - frame[hand][i]) : [0, 0, 0]);
    for (const side of ["r", "l"]) {
      if (frame[`${side}load`] && moved.has(`${side}w`)) moved.set(`${side}load`, frame[`${side}load`].map((c, i) => c + shift(`${side}w`)[i]));
    }
    if (frame.load && joint !== "load" && (moved.has("rw") || moved.has("lw"))) {
      const [r, l] = [shift("rw"), shift("lw")];
      moved.set("load", frame.load.map((c, i) => c + (r[i] + l[i]) / 2));
    }
    if ([...moved.values()].some((point) => point.some((c) => c < -0.05 || c > BOX + 0.05))) return pose;
  }

  const next = clonePose(pose);
  for (const [id, point] of moved) next.frames[frameIndex][id] = point.map(clamp);
  return next;
}

/**
 * The pose with a handle moved to a pane position: a joint (with mirror, its
 * counterpart too), a "pair:<joint>" (the side `side` picks: "right", "left"
 * or "both"), or a bench point in the side pane, the same in both frames.
 * With `lengths` (measureLengths) the limbs keep their bone lengths; without,
 * the joint moves alone, clamped to the box. A move that would leave the box
 * with lengths held returns the pose unchanged.
 * @param {MoveOptions} [options]
 */
export function moveJoint(pose, frameIndex, handle, pane, uv, options = {}) {
  const { mirror = false, lengths = null, side = "both" } = options;
  const bench = BENCH_POINT.exec(handle);
  if (bench) {
    if (pane !== "side" || !pose.bench?.[Number(bench[1])]) return pose;
    const next = clonePose(pose);
    next.bench[Number(bench[1])] = [clamp(uv[0]), clamp(uv[1])];
    return next;
  }
  const pair = PAIR.exec(handle);
  if (!pair) return moveOne(pose, frameIndex, handle, pane, uv, { mirror, lengths });
  if (side === "right") return moveOne(pose, frameIndex, `r${pair[1]}`, pane, uv, { mirror, lengths });
  if (side === "left") return moveOne(pose, frameIndex, `l${pair[1]}`, pane, uv, { mirror, lengths });
  const right = moveOne(pose, frameIndex, `r${pair[1]}`, pane, uv, { lengths });
  if (right === pose) return pose;
  const both = moveOne(right, frameIndex, `l${pair[1]}`, pane, uv, { lengths });
  return both === right ? pose : both;
}

/**
 * A pointer position over the square editor as box coordinates.
 * @returns {[number, number]}
 */
export function clientToBox(clientX, clientY, rect) {
  return [clamp(((clientX - rect.left) / rect.width) * BOX), clamp(((clientY - rect.top) / rect.height) * BOX)];
}

/**
 * An arrow key moves the handle in its pane by 1, or 5 with shift; any other key, or a handle the pose no longer has, is null.
 * @param {MoveOptions} [options]
 */
export function nudgeJoint(pose, frameIndex, handle, pane, key, big, options = {}) {
  const step = NUDGE[key];
  if (!step) return null;
  // A selection can outlive its handle: the load removed, the bench discarded.
  const at = handlePoint(pose, frameIndex, handle, pane);
  if (!at) return null;
  const by = big ? 5 : 1;
  return moveJoint(pose, frameIndex, handle, pane, [at[0] + step[0] * by, at[1] + step[1] * by], options);
}

/** A frame's load points for a load type, at the hands: a bar or single load between them, a dumbbell in each. */
function placeLoad(frame, load) {
  delete frame.load;
  delete frame.rload;
  delete frame.lload;
  if (load === "dumbbells") {
    frame.rload = [...frame.rw];
    frame.lload = [...frame.lw];
  } else if (load !== "none") {
    frame.load = frame.rw.map((c, i) => round((c + frame.lw[i]) / 2));
  }
}

/** The load type set, its points placed at the hands; with none, the load trace goes too. */
export function setLoad(pose, load) {
  const next = clonePose(pose);
  if (next.load === load) return next;
  next.load = load;
  for (const frame of next.frames) placeLoad(frame, load);
  if (load === "none") next.trace = next.trace.filter((t) => t !== "load");
  return next;
}

export function toggleTrace(pose, trace) {
  const next = clonePose(pose);
  next.trace = next.trace.includes(trace) ? next.trace.filter((t) => t !== trace) : [...next.trace, trace];
  return next;
}

/** Both frames the same: the other frame becomes a copy of frame `from`. */
export function copyFrame(pose, from) {
  const next = clonePose(pose);
  next.frames[1 - from] = structuredClone(next.frames[from]);
  return next;
}

/** The pose facing the other way: every joint and the bench mirrored front to back (x → 160 − x). */
export function mirrorPose(pose) {
  const next = clonePose(pose);
  for (const frame of next.frames) {
    for (const xyz of Object.values(frame)) xyz[0] = clamp(BOX - xyz[0]);
  }
  for (const xy of next.bench ?? []) xy[0] = clamp(BOX - xy[0]);
  return next;
}

/** Left and right swapped: each side takes the other's position, reflected across the midline. */
export function swapSides(pose) {
  const next = clonePose(pose);
  next.frames = next.frames.map((frame) => Object.fromEntries(
    Object.entries(frame).map(([joint, xyz]) => [counterpart(joint) ?? joint, reflect(xyz).map(clamp)]),
  ));
  return next;
}

/** The pose with a flat "bench" or a low "platform" to drag into place, or with null, without either. */
export function setBench(pose, kind) {
  const next = clonePose(pose);
  if (kind === null) delete next.bench;
  else next.bench = BENCHES[kind].map((xy) => [...xy]);
  return next;
}

/** A yaw as a whole number of degrees from −180 to 180. */
export function normalizeYaw(yaw) {
  return ((((Math.round(yaw) + MAX_YAW) % 360) + 360) % 360) - MAX_YAW;
}

/** The preview's angle after a horizontal drag of dx over a box `width` wide: the width is half a turn. */
export function turnYaw(yaw, dx, width) {
  return normalizeYaw(yaw + (dx / (width || 1)) * MAX_YAW);
}

/** The pose with `yaw` as its default view. */
export function setYaw(pose, yaw) {
  const next = clonePose(pose);
  next.yaw = normalizeYaw(yaw);
  return next;
}

/**
 * Both frames set to a base pose (lib/pose-presets.mjs) with its bench,
 * keeping the load — moved to the hands — and the traces. Null for an
 * unknown base pose.
 */
export function applyBasePose(pose, id) {
  const base = basePose(id);
  if (!base) return null;
  const next = clonePose(pose);
  next.frames = [base.frame, structuredClone(base.frame)];
  for (const frame of next.frames) placeLoad(frame, next.load);
  if (base.bench) next.bench = base.bench;
  else delete next.bench;
  return next;
}

/** A family's figure from its movement's pattern, keeping the family's load. */
export function copyFromMovement(current, movementPose) {
  const next = setLoad(clonePose(movementPose), current.load ?? "none");
  if (current.load !== "none" && current.trace?.includes("load") && !next.trace.includes("load")) next.trace.push("load");
  return next;
}

function posePath(entry) {
  return entry.kind === "family"
    ? `/session-api/admin/exercise-families/${entry.id}/pose`
    : `/session-api/admin/movements/${entry.id}/pose`;
}

/** @typedef {{ url: string, method: "PUT" | "DELETE", body?: unknown }} PoseRequest */

/**
 * Saving from the editor marks the pose reviewed. Throws for an invalid pose.
 * @returns {PoseRequest}
 */
export function poseSaveRequest(entry, pose) {
  const reason = validatePose(pose);
  if (reason) throw new Error(`Invalid pose: ${reason}`);
  return { url: posePath(entry), method: "PUT", body: { pose, status: "reviewed" } };
}

/**
 * Puts back the pose last saved as generated, as generated.
 * @returns {PoseRequest}
 */
export function poseRevertRequest(entry) {
  if (!entry.generated_pose) throw new Error("This entry has no generated pose to revert to.");
  return { url: posePath(entry), method: "PUT", body: { pose: liftPose(entry.generated_pose), status: "generated" } };
}

/**
 * Marks the entry as having no honest figure (#3134): the API clears its pose,
 * keeps the generated one, and a family stops inheriting its movement's.
 * @returns {PoseRequest}
 */
export function poseNoneRequest(entry) {
  return { url: posePath(entry), method: "PUT", body: { status: "none" } };
}

/**
 * "Use the movement's figure" (#3259): clears any pose of the family's own
 * and marks it reviewed, so it inherits its movement's pose.
 * @returns {PoseRequest}
 */
export function poseInheritRequest(entry) {
  if (entry.kind !== "family") throw new Error("Only a family can inherit its movement's pose.");
  return { url: posePath(entry), method: "DELETE" };
}
