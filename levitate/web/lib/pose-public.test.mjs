import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

// #2257 (ADR 055): the public exercise page shows the static figure (frame B,
// fitted) beside the name, as server-rendered SVG with no client JS.

const read = (path) => readFileSync(new URL(path, import.meta.url), "utf8");
const page = read("../app/exercises/[slug]/page.tsx");
const figure = read("../app/pose-figure.tsx");
const api = read("./api.ts");

test("the shared figure module is server-renderable", () => {
  assert.doesNotMatch(figure, /"use client"/);
  assert.doesNotMatch(figure, /\buse(State|Effect|Ref)\b/);
  assert.match(figure, /export function PoseIcon\(/);
});

test("the exercise page draws the movement's pose beside its name, server-side", () => {
  assert.doesNotMatch(page, /"use client"/);
  assert.match(page, /import \{ PoseIcon \} from "@\/app\/pose-figure";/);
  assert.match(page, /movement\.pose && <PoseIcon pose=\{movement\.pose\}/);
  assert.ok(page.indexOf("<PoseIcon") < page.indexOf("<h1"), "the figure comes before the name");
});

test("the movement payload carries the resolved pose", () => {
  const movementType = api.slice(api.indexOf("export type GoMovement = {"), api.indexOf("};", api.indexOf("export type GoMovement = {")));
  assert.match(movementType, /pose\?: GoPose \| null;/);
  assert.match(movementType, /pose_source\?: "movement" \| null;/);
});

// #2708 (ADR 065): the web reads v2 poses and draws them at any yaw.

const proxy = read("../app/session-api/[...path]/route.ts");
const client = read("../app/pose-figure-client.tsx");

test("GoPose is the v2 shape", () => {
  const poseType = api.slice(api.indexOf("export type GoPose = {"), api.indexOf("};", api.indexOf("export type GoPose = {")));
  assert.match(poseType, /v: 2;/);
  assert.match(poseType, /frames: Record<string, \[number, number, number\]>\[\];/);
  assert.match(poseType, /load: PoseLoad;/);
  assert.match(poseType, /yaw: number;/);
  assert.match(api, /export type PoseLoad = "none" \| "barbell" \| "dumbbells" \| "single";/);
});

test("every API call asks for v2 poses", () => {
  assert.match(api, /export const POSE_VERSION_HEADER = \{ "X-Pose-Version": "2" \};/);
  for (const helper of ["get", "post"]) {
    const start = api.indexOf(`async function ${helper}`);
    const body = api.slice(start, api.indexOf("\n}\n", start));
    assert.match(body, /\.\.\.POSE_VERSION_HEADER/, `${helper} sends the header`);
  }
  assert.match(proxy, /new Headers\(\{ Authorization: `Bearer \$\{token\}`, \.\.\.POSE_VERSION_HEADER \}\)/, "the session proxy sends it upstream");
});

test("the figures take a yaw, defaulting to the pose's own, and lift a v1 pose", () => {
  for (const name of ["PoseFigureLines", "PoseIcon"]) {
    const start = figure.indexOf(`export function ${name}(`);
    assert.match(figure.slice(start, figure.indexOf("\n", start)), /yaw\?: number/, `${name} takes a yaw`);
  }
  assert.match(figure, /const view = yaw \?\? figure\.yaw \?\? 0;/);
  assert.match(figure, /liftPose\(pose\)/);
  assert.match(figure, /squareBounds\(\[figure\.frames\[1\]\], 3, \{ yaw: view, load: figure\.load \}\)/, "the icon is frame B at the yaw, cropped");
  assert.match(client, /export function PoseFigure\(\{ pose, yaw,/);
  assert.match(client, /<PoseFigureLines pose=\{pose\} t=\{t\} yaw=\{yaw\} \/>/);
});
