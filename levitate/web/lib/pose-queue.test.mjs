import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

import { POSES_HREF, groupByPattern, isPoseDone, patternOptions, poseEditorHref, poseFlag, poseQueueQuery, poseStatusLabel } from "./pose-queue.mjs";
import { squareBounds } from "./pose-figure.mjs";

// #2256 (ADR 055): the pose review queue, grouped by movement pattern.

const page = readFileSync(new URL("../app/admin/poses/page.tsx", import.meta.url), "utf8");
const nav = readFileSync(new URL("../app/admin/admin-nav.tsx", import.meta.url), "utf8");
const editor = readFileSync(new URL("../app/admin/poses/[kind]/[id]/page.tsx", import.meta.url), "utf8");
const api = readFileSync(new URL("./api.ts", import.meta.url), "utf8");

const hinge = { kind: "movement", id: "m-1", name: "Hip Hinge", movement_id: "m-1", movement_name: "Hip Hinge", inherits: false };
const rdl = { kind: "family", id: "f-1", name: "Romanian Deadlift", movement_id: "m-1", movement_name: "Hip Hinge", pose: { v: 2 }, inherits: false };
const goodMorning = { kind: "family", id: "f-2", name: "Good Morning", movement_id: "m-1", movement_name: "Hip Hinge", inherits: true };
const squatFamily = { kind: "family", id: "f-3", name: "Back Squat", movement_id: "m-2", movement_name: "Squat", inherits: true };
const orphan = { kind: "family", id: "f-4", name: "Odd One", movement_id: null, movement_name: null, inherits: false };

test("entries group by pattern in the API's order, movement first", () => {
  const groups = groupByPattern([hinge, rdl, goodMorning, squatFamily, orphan]);
  assert.deepEqual(groups.map((g) => g.name), ["Hip Hinge", "Squat", "No movement"]);
  assert.deepEqual(groups[0].entries.map((e) => e.id), ["m-1", "f-1", "f-2"]);
  assert.deepEqual(groups[1].entries.map((e) => e.id), ["f-3"], "a pattern whose movement is reviewed still groups its families");
  assert.equal(groups[2].id, null);
});

test("pattern options are each movement once, by name", () => {
  assert.deepEqual(patternOptions([squatFamily, hinge, rdl, orphan]), [
    { id: "m-1", name: "Hip Hinge" },
    { id: "m-2", name: "Squat" },
  ]);
});

test("each row says whether it is a pattern, inherits, overrides or has no pose", () => {
  assert.equal(poseFlag(hinge), "pattern");
  assert.equal(poseFlag(rdl), "overrides");
  assert.equal(poseFlag(goodMorning), "inherits");
  assert.equal(poseFlag(orphan), "no pose", "a family with no pose of its own that does not inherit (#3259)");
});

test("no figure is done, labelled No figure; generated is waiting (#3134)", () => {
  assert.equal(poseStatusLabel("none"), "No figure");
  assert.equal(poseStatusLabel("reviewed"), "Reviewed");
  assert.equal(poseStatusLabel("generated"), "Needs review");
  assert.equal(isPoseDone({ pose_status: "none" }), true);
  assert.equal(isPoseDone({ pose_status: "reviewed" }), true);
  assert.equal(isPoseDone({ pose_status: "generated" }), false);
  assert.equal(poseQueueQuery({ status: "none", offset: 0 }), "status=none&limit=200&offset=0");
  assert.match(page, /<option value="none">No figure<\/option>/);
  assert.match(page, /poseStatusLabel\(entry\.pose_status\)/);
  assert.match(editor, /poseNoneRequest\(entry\)/);
  assert.match(editor, />No figure</);
});

test("generated is offered as Needs review, keeping the query value (#3259)", () => {
  assert.match(page, /<option value="generated">Needs review<\/option>/);
  assert.equal(poseQueueQuery({ status: "generated", offset: 0 }), "status=generated&limit=200&offset=0");
});

test("rows link to the editor", () => {
  assert.equal(poseEditorHref(rdl), "/admin/poses/family/f-1");
  assert.equal(poseEditorHref(hinge), "/admin/poses/movement/m-1");
});

test("the queue query pages by status and pattern; all statuses send none", () => {
  assert.equal(poseQueueQuery({ status: "generated", offset: 0 }), "status=generated&limit=200&offset=0");
  assert.equal(poseQueueQuery({ status: "all", pattern: "m-1", offset: 200 }), "pattern=m-1&limit=200&offset=200");
});

test("an icon crops to a square around the figure", () => {
  const frame = { h: [80, 26], s: [80, 39], e: [80, 59], w: [80, 78], p: [80, 77], k: [80, 111], a: [80, 145], hl: [75, 150], t: [92, 150] };
  const b = squareBounds([frame], 2);
  assert.equal(b.width, b.height);
  assert.equal(b.height, 150 - 18 + 4, "the taller side, padded");
  assert.equal(b.x + b.width / 2, (72 + 92) / 2, "centred on the figure");
});

test("the queue page, nav badge and editor are wired together", () => {
  assert.equal(POSES_HREF, "/admin/poses");
  assert.match(page, /groupByPattern\(/);
  assert.match(page, /poseEditorHref\(/);
  assert.match(page, /<PoseIcon /);
  assert.match(nav, /POSES_HREF/);
  assert.match(nav, /generatedPoseCount|status: "generated"/);
  assert.match(editor, /href=\{POSES_HREF\}|href="\/admin\/poses"/);
  assert.match(api, /listAdminPoses/);
});
