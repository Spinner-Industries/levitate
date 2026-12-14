import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

import { EQUIPMENT_NAMES, ICON_GROUPS, iconLabel, parseIcon, patternPose, pickerGroups } from "./movement-icon.mjs";

// #2265: the curated icon picker for movements and progressions.

const editor = readFileSync(new URL("../app/admin/review/[revisionId]/page.tsx", import.meta.url), "utf8");

test("equipment and pattern values parse", () => {
  assert.deepEqual(parseIcon("equipment:barbell"), { kind: "equipment", name: "barbell" });
  assert.deepEqual(parseIcon("pattern:hinge"), { kind: "pattern", name: "hinge" });
  assert.ok(patternPose("hinge").frames.length === 2);
});

test("the picker offers the full published pattern set", () => {
  // #3375: the ~50 generic pattern templates are public, not a stub.
  const patterns = ICON_GROUPS.find((g) => g.title === "Patterns").values;
  assert.ok(patterns.length >= 50, String(patterns.length));
  for (const value of patterns) {
    const pose = patternPose(value.slice("pattern:".length));
    assert.equal(pose.frames.length, 2, value);
    assert.equal(pose.load, false, value);
  }
});

test("an old SF Symbol name stays a symbol", () => {
  assert.deepEqual(parseIcon("figure.strengthtraining.traditional"), { kind: "symbol", name: "figure.strengthtraining.traditional" });
});

test("unknown names fall back to a symbol, as they rendered before", () => {
  assert.deepEqual(parseIcon("pattern:nope"), { kind: "symbol", name: "pattern:nope" });
  assert.deepEqual(parseIcon("equipment:anvil"), { kind: "symbol", name: "equipment:anvil" });
  assert.deepEqual(parseIcon(null), { kind: "symbol", name: "" });
});

test("every equipment SVG is served and every offered value round-trips", () => {
  assert.equal(EQUIPMENT_NAMES.length, 9);
  for (const name of EQUIPMENT_NAMES) {
    readFileSync(new URL(`../public/equipment/${name}.svg`, import.meta.url), "utf8");
  }
  for (const group of ICON_GROUPS) {
    for (const value of group.values) assert.notEqual(parseIcon(value).kind === "symbol", value.includes(":"), value);
  }
});

test("a saved value the list doesn't offer is shown first", () => {
  assert.equal(pickerGroups("figure.run")[0].title, "Equipment");
  assert.deepEqual(pickerGroups("figure.archery")[0], { title: "Current", values: ["figure.archery"] });
  assert.equal(pickerGroups("")[0].title, "Equipment");
});

test("labels", () => {
  assert.equal(iconLabel("pattern:horizontal_push"), "Horizontal Push pattern");
  assert.equal(iconLabel("equipment:ez_bar"), "Ez Bar");
});

test("the movement editor uses the picker, not a free-text field", () => {
  assert.match(editor, /<IconPicker/);
  assert.doesNotMatch(editor, /onChange=\{\(e\) => setIcon\(e\.target\.value\)\}/);
});
