// Exercise figures from pose data (ADR 055, 3D since ADR 065): the
// "technical" style — hairline limbs with round caps, hollow joint dots, the
// far-side arm and leg offset and dashed, an outlined head and the load as an
// accent. A v2 pose is a 3D skeleton drawn by projecting it at a yaw; a v1
// pose (the pattern icons) is lifted to v2 first. Shared by the admin pose
// editor and the public exercise page; app/pose-figure.tsx draws what this
// computes.

export const BOX = 160;
export const GROUND = 150;
export const MIDLINE = 80;
/** The v2 joints: the head, then each side's shoulder, elbow, hand, hip, knee, ankle, heel, toe. */
export const JOINTS = [
  "h",
  "rs", "re", "rw", "rp", "rk", "ra", "rhl", "rt",
  "ls", "le", "lw", "lp", "lk", "la", "lhl", "lt",
];
/** The v1 side-view joints (ADR 055), which the editor still edits. */
export const JOINTS_V1 = ["h", "s", "e", "w", "p", "k", "a", "hl", "t"];
export const LOAD_KINDS = ["none", "barbell", "dumbbells", "single"];
export const HEAD_RADIUS = 8;
export const LOAD_RADIUS = 6;
export const DUMBBELL_RADIUS = 4;
/** A barbell runs this far along z either side of its centre. */
export const BAR_HALF_LENGTH = 36;
/** A bench is extruded this far along z either side of the midline. */
export const BENCH_HALF_WIDTH = 12;
export const LOOP_MS = 2400;

export const BENCH_MAX_POINTS = 4;

// The far-side limbs sit a little behind and above the near ones, by less as
// the figure turns to face the viewer.
const FAR_OFFSET = [-3, -2];
// A limb more than this much deeper than its partner is the far one.
const FAR_DEPTH = 4;
// Lines shorter than this on screen (a shoulder line from the side) are not drawn.
const MIN_LINE = 1;
const ARM = ["s", "e", "w"];
const LEG = ["p", "k", "a", "hl", "t"];
// v1 → v2: each side's z is the midline ± this half-width.
const LIFT_HALF_WIDTH = { s: 14, e: 14, w: 14, p: 8, k: 8, a: 8, hl: 8, t: 8 };

/** 0 at frame A, 1 at frame B: a symmetrical eased A → B → A loop. */
export function easeLoop(ms, period = LOOP_MS) {
  const t = (((ms % period) + period) % period) / period;
  const x = t < 0.5 ? t * 2 : 2 - t * 2;
  return x * x * (3 - 2 * x);
}

export function interpolateFrame(a, b, t) {
  const out = {};
  for (const joint of Object.keys(a)) {
    const to = b[joint] ?? a[joint];
    out[joint] = a[joint].map((c, i) => c + (to[i] - c) * t);
  }
  return out;
}

/** ADR 065's fixed v1 → v2 lift; a v2 pose is returned as it is. */
export function liftPose(pose) {
  if (pose.v !== 1) return pose;
  const lifted = {
    v: 2,
    frames: pose.frames.map((frame) => {
      const out = { h: [...frame.h, MIDLINE] };
      for (const [joint, half] of Object.entries(LIFT_HALF_WIDTH)) {
        out[`r${joint}`] = [...frame[joint], MIDLINE + half];
        out[`l${joint}`] = [...frame[joint], MIDLINE - half];
      }
      if (pose.load && frame.load) out.load = [...frame.load, MIDLINE];
      return out;
    }),
    load: pose.load ? "barbell" : "none",
    trace: [...(pose.trace ?? [])],
    yaw: 0,
  };
  if (pose.bench?.length) lifted.bench = pose.bench.map((xy) => [...xy]);
  return lifted;
}

/** The v1 an older reader draws: the right side without z, any load as one point. */
export function projectPose(pose) {
  if (pose.v === 1) return pose;
  const loadJoint = pose.load === "dumbbells" ? "rload" : "load";
  const projected = {
    v: 1,
    frames: pose.frames.map((frame) => {
      const out = { h: frame.h.slice(0, 2) };
      for (const joint of [...ARM, ...LEG]) out[joint] = frame[`r${joint}`].slice(0, 2);
      if (pose.load !== "none" && frame[loadJoint]) out.load = frame[loadJoint].slice(0, 2);
      return out;
    }),
    load: pose.load !== "none",
    trace: [...(pose.trace ?? [])],
  };
  if (pose.bench?.length) projected.bench = pose.bench.map((xy) => [...xy]);
  return projected;
}

const radians = (yaw) => (yaw * Math.PI) / 180;

/**
 * A point on screen at a yaw, with its depth (larger is nearer): 0 is the side
 * view, 90 the front. A point without z sits on the midline.
 */
export function projectPoint([x, y, z = MIDLINE], yaw = 0) {
  const cos = Math.cos(radians(yaw));
  const sin = Math.sin(radians(yaw));
  return {
    x: MIDLINE + (x - MIDLINE) * cos - (z - MIDLINE) * sin,
    y,
    depth: (z - MIDLINE) * cos + (x - MIDLINE) * sin,
  };
}

const screen = (point, yaw) => {
  const { x, y } = projectPoint(point, yaw);
  return [x, y];
};
const midpoint = (a, b) => a.map((c, i) => (c + b[i]) / 2);
const length = ([ax, ay], [bx, by]) => Math.hypot(bx - ax, by - ay);

/**
 * The figure's parts for one v2 frame at a yaw: far-style limbs (dashed,
 * drawn first), then the trunk and near-style limbs, the neck, head, joint
 * dots on the near-style limbs, and the load.
 */
export function figureParts(frame, { load = "none", yaw = 0 } = {}) {
  const at = (point) => screen(point, yaw);
  const scale = Math.abs(Math.cos(radians(yaw)));
  const offset = ([x, y]) => [x + FAR_OFFSET[0] * scale, y + FAR_OFFSET[1] * scale];
  const depth = (joints) => joints.reduce((sum, j) => sum + projectPoint(frame[j], yaw).depth, 0) / joints.length;

  const far = [];
  const near = [];
  const joints = [];
  for (const [chain, line] of [[ARM, ARM], [LEG, [...LEG, "a"]]]) {
    const right = chain.map((j) => `r${j}`);
    const left = chain.map((j) => `l${j}`);
    const gap = depth(right) - depth(left);
    const sides = [{ joints: right, far: gap < -FAR_DEPTH }, { joints: left, far: gap > FAR_DEPTH }];
    for (const side of sides) {
      const prefix = side.joints[0][0];
      const points = line.map((j) => at(frame[`${prefix}${j}`]));
      if (side.far) far.push(points.map(offset));
      else {
        near.push(points);
        joints.push(...side.joints.map((j) => at(frame[j])));
      }
    }
  }

  const shoulders = midpoint(at(frame.rs), at(frame.ls));
  const hips = midpoint(at(frame.rp), at(frame.lp));
  const trunk = [[shoulders, hips]];
  for (const [r, l] of [["rs", "ls"], ["rp", "lp"]]) {
    const line = [at(frame[r]), at(frame[l])];
    if (length(...line) > MIN_LINE) trunk.push(line);
  }

  const [hx, hy] = at(frame.h);
  const neckLength = length([hx, hy], shoulders) || 1;
  const edge = [hx + ((shoulders[0] - hx) / neckLength) * HEAD_RADIUS, hy + ((shoulders[1] - hy) / neckLength) * HEAD_RADIUS];
  return {
    far,
    near: [...trunk, ...near],
    neck: [shoulders, edge],
    head: { cx: hx, cy: hy, r: HEAD_RADIUS },
    joints,
    load: loadParts(frame, load, yaw),
  };
}

const ring = ([cx, cy], r, rx = r) => ({ cx, cy, rx, ry: r });

/**
 * A frame's load at a yaw: a barbell is a bar along z with a plate at each end
 * (plates face along z, so they narrow as the figure turns); dumbbells are two
 * small rings; single is one ring. Null for none.
 */
export function loadParts(frame, load, yaw = 0) {
  if (load === "barbell" && frame.load) {
    const [x, y, z] = frame.load;
    const ends = [z - BAR_HALF_LENGTH, z + BAR_HALF_LENGTH].map((end) => screen([x, y, end], yaw));
    const plate = Math.max(LOAD_RADIUS * Math.abs(Math.cos(radians(yaw))), 1);
    return { bar: length(...ends) > MIN_LINE ? ends : null, rings: ends.map((end) => ring(end, LOAD_RADIUS, plate)) };
  }
  if (load === "dumbbells" && frame.rload && frame.lload) {
    return { bar: null, rings: [frame.rload, frame.lload].map((p) => ring(screen(p, yaw), DUMBBELL_RADIUS)) };
  }
  if (load === "single" && frame.load) {
    return { bar: null, rings: [ring(screen(frame.load, yaw), LOAD_RADIUS)] };
  }
  return null;
}

/**
 * A pose's bench or platform at a yaw: its 2–4 point side profile extruded
 * across z, 12 either side of the midline — a pad along each edge, the edges
 * joined, and legs straight down to the ground from the ends of the first
 * segment. From the side the edges coincide, so it is one pad. Null without one.
 */
export function benchParts(bench, yaw = 0) {
  if (!bench || bench.length < 2) return null;
  const profile = (z) => bench.map(([x, y]) => screen([x, y, z], yaw));
  const legs = (pad) => pad.slice(0, 2).filter(([, y]) => y < GROUND - 2).map(([x, y]) => [[x, y], [x, GROUND]]);
  const width = 2 * BENCH_HALF_WIDTH * Math.abs(Math.sin(radians(yaw)));
  if (width <= MIN_LINE) {
    const pad = profile(MIDLINE);
    return { pads: [pad], edges: [], legs: legs(pad) };
  }
  const pads = [profile(MIDLINE - BENCH_HALF_WIDTH), profile(MIDLINE + BENCH_HALF_WIDTH)];
  return { pads, edges: pads[0].map((point, i) => [point, pads[1][i]]), legs: pads.flatMap(legs) };
}

/** The path a traced joint travels from frame A to frame B on screen: the load, or the hips' midpoint. */
export function traceLine(pose, trace, yaw = 0) {
  const [a, b] = pose.frames;
  if (!a || !b) return null;
  let point;
  if (trace === "hip") point = (frame) => frame.rp && frame.lp && midpoint(frame.rp, frame.lp);
  else if (trace === "load" && pose.load !== "none") point = (frame) => frame[pose.load === "dumbbells" ? "rload" : "load"];
  else return null;
  const [from, to] = [point(a), point(b)];
  if (!from || !to) return null;
  return [screen(from, yaw), screen(to, yaw)];
}

/** The box around the projected figure in every given frame, for cropping an icon. */
export function frameBounds(frames, pad = 0, { yaw = 0, load = "none" } = {}) {
  let minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
  const include = ([x, y], r = 0) => {
    minX = Math.min(minX, x - r);
    minY = Math.min(minY, y - r);
    maxX = Math.max(maxX, x + r);
    maxY = Math.max(maxY, y + r);
  };
  for (const frame of frames) {
    for (const [joint, point] of Object.entries(frame)) {
      if (["load", "rload", "lload"].includes(joint)) continue;
      include(screen(point, yaw), joint === "h" ? HEAD_RADIUS : 0);
    }
    for (const { cx, cy, rx, ry } of loadParts(frame, load, yaw)?.rings ?? []) {
      include([cx - rx, cy - ry]);
      include([cx + rx, cy + ry]);
    }
  }
  return { x: minX - pad, y: minY - pad, width: maxX - minX + pad * 2, height: maxY - minY + pad * 2 };
}

/** frameBounds made square about its centre, so an icon fills its box. */
export function squareBounds(frames, pad = 0, options = {}) {
  const b = frameBounds(frames, pad, options);
  const side = Math.max(b.width, b.height);
  return { x: b.x + (b.width - side) / 2, y: b.y + (b.height - side) / 2, width: side, height: side };
}
