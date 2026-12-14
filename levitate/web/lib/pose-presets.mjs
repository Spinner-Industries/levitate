// Base poses for the admin pose editor: a starting position set on both
// frames, so a review only has to draw the movement. Built the way
// levitate/scripts/gen-poses/gen_poses.py builds its templates — from segment
// angles, so every base pose has the same limb lengths as the generated ones.
// The figure faces right throughout: lying back puts the head on the left,
// prone puts it on the right. Each bench pose brings its bench. Built in the
// side view, then lifted to 3D (ADR 065): shoulders, elbows and hands 14 and
// hips, knees and feet 8 either side of the midline, the head on it.

import { BOX, GROUND, HEAD_RADIUS, liftPose } from "./pose-figure.mjs";

// Segment lengths and the foot, as in gen_poses.py.
const THIGH = 34, SHIN = 34, TORSO = 38, NECK = 13, UPPER_ARM = 20, FOREARM = 19;
const HEEL = [-5, 5], TOE = [12, 5];
// How far the bench's pad sits from the line of the body.
const PAD_GAP = 4.5;
// The hip's height on a bench: seated with the feet flat it sits at about 110.
const BENCH_HIP_Y = 110;

const SUPINE_ANGLES = [-15, 0, 15, 30, 45, 60, 75];
const PRONE_ANGLES = [0, 15, 30, 45, 60];

const round = (v) => Math.round(v * 10) / 10 + 0;

/** Degrees clockwise from straight up: 90 points forward, 180 straight down. */
function vec(angle, length) {
  const r = (angle * Math.PI) / 180;
  return [length * Math.sin(r), -length * Math.cos(r)];
}

function rot([x, y], angle) {
  const r = (angle * Math.PI) / 180;
  return [x * Math.cos(r) - y * Math.sin(r), x * Math.sin(r) + y * Math.cos(r)];
}

const add = (a, b) => [a[0] + b[0], a[1] + b[1]];

/**
 * One frame from segment angles. Arms default to lying along the body. With
 * an anchor [joint, x, y] that joint lands on the point; without one the
 * figure is centred in the box, with the hip at hipY or else the feet on the
 * ground. bench is the pad's points relative to the hip.
 * @returns {{ frame: Record<string, [number, number, number]>, bench: [number, number][] | null }}
 */
function figure({ thigh = 180, shin = 180, foot = 0, torso = 0, upper = torso + 180, fore = upper, anchor, hipY, bench = null }) {
  const j = { p: [0, 0] };
  j.k = add(j.p, vec(thigh, THIGH));
  j.a = add(j.k, vec(shin, SHIN));
  j.hl = add(j.a, rot(HEEL, foot));
  j.t = add(j.a, rot(TOE, foot));
  j.s = add(j.p, vec(torso, TORSO));
  j.h = add(j.s, vec(torso, NECK));
  j.e = add(j.s, vec(upper, UPPER_ARM));
  j.w = add(j.e, vec(fore, FOREARM));

  let shift;
  if (anchor) {
    const [joint, x, y] = anchor;
    shift = [x - j[joint][0], y - j[joint][1]];
  } else {
    const xs = Object.entries(j).flatMap(([joint, [x]]) => joint === "h" ? [x - HEAD_RADIUS, x + HEAD_RADIUS] : [x]);
    const centre = (Math.min(...xs) + Math.max(...xs)) / 2;
    const y = hipY ?? GROUND - Math.max(j.hl[1], j.t[1]);
    shift = [BOX / 2 - centre, y];
  }
  const place = (xy) => [round(xy[0] + shift[0]), round(xy[1] + shift[1])];
  const side = Object.fromEntries(Object.entries(j).map(([joint, xy]) => [joint, place(xy)]));
  return { frame: liftPose({ v: 1, frames: [side], load: false, trace: [] }).frames[0], bench: bench && bench.map(place) };
}

// The pad runs under the seat first, so the bench's legs drop from the seat.
const BACK_LENGTH = TORSO + NECK + HEAD_RADIUS;

/** On the back on a bench raised `angle` degrees, feet flat on the floor. */
function supine(angle) {
  const torso = 270 + angle;
  if (angle === 0) return figure({ torso, thigh: 90, bench: [[20, PAD_GAP], [-BACK_LENGTH, PAD_GAP]] });
  const [ux, uy] = vec(torso, 1);
  const behind = [uy * PAD_GAP, -ux * PAD_GAP];
  return figure({ torso, thigh: 90, bench: [[20, PAD_GAP], [behind[0], PAD_GAP], [ux * BACK_LENGTH + behind[0], uy * BACK_LENGTH + behind[1]]] });
}

/** Chest down on a bench: legs along a flat one, back to the floor from an incline. */
function prone(angle) {
  if (angle === 0) {
    return figure({ torso: 90, thigh: 270, shin: 270, foot: 90, upper: 180, hipY: BENCH_HIP_Y, bench: [[-40, PAD_GAP], [TORSO + 6, PAD_GAP]] });
  }
  const [ux, uy] = vec(90 - angle, 1);
  const front = [-uy * PAD_GAP, ux * PAD_GAP];
  // The chest pad stops short of the shoulder, so the arms hang clear of it.
  const pad = TORSO - 4;
  return figure({ torso: 90 - angle, thigh: 240, shin: 240, foot: 30, upper: 180, bench: [[-18, PAD_GAP], [front[0], PAD_GAP], [ux * pad + front[0], uy * pad + front[1]]] });
}

const benchLabel = (angle) => angle === 0 ? "Flat" : angle < 0 ? `Decline ${-angle}°` : `Incline ${angle}°`;

/** @type {{ id: string, label: string, group: string | null, name: string, build: () => ReturnType<typeof figure> }[]} */
export const BASE_POSES = [
  { id: "standing", label: "Standing", group: null, name: "standing", build: () => figure({ anchor: ["a", 80, 145] }) },
  { id: "seated", label: "Seated", group: null, name: "seated on a bench", build: () => figure({ thigh: 90, anchor: ["p", 62, BENCH_HIP_Y], bench: [[-10, PAD_GAP], [22, PAD_GAP]] }) },
  ...SUPINE_ANGLES.map((angle) => ({
    id: `supine:${angle}`, label: benchLabel(angle), group: "Lying on bench", name: `lying on a ${benchLabel(angle).toLowerCase()} bench`, build: () => supine(angle),
  })),
  ...PRONE_ANGLES.map((angle) => ({
    id: `prone:${angle}`, label: benchLabel(angle), group: "Prone on bench", name: `prone on a ${benchLabel(angle).toLowerCase()} bench`, build: () => prone(angle),
  })),
];

/** BASE_POSES as the select's sections: ungrouped poses first, then each group. */
export function basePoseGroups() {
  const groups = [];
  for (const base of BASE_POSES) {
    const last = groups[groups.length - 1];
    if (last && last.group === base.group) last.poses.push(base);
    else groups.push({ group: base.group, poses: [base] });
  }
  return groups;
}

/** A base pose's joints and its bench (null when it has none), or null for an unknown id. */
export function basePose(id) {
  return BASE_POSES.find((base) => base.id === id)?.build() ?? null;
}
