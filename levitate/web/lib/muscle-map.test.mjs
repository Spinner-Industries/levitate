import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { FRONT, BACK } from "./muscle-map/paths.mjs";
import { BODY_REGIONS, diagramLabel, partShade, regionShades, shownParts } from "./muscle-map/index.mjs";

// #2261: the public exercise page's static muscle diagram — front and back
// outlines keyed by body_region, primary regions solid, secondary tinted.

const read = (path) => readFileSync(new URL(path, import.meta.url), "utf8");

// The Romanian deadlift as the catalog links it.
const rdl = [
  { name: "Biceps Femoris", is_primary: true, body_region: "hamstring" },
  { name: "Gluteus Maximus", is_primary: true, body_region: "gluteal" },
  { name: "Erector Spinae", is_primary: false, body_region: "lowerBack" },
  { name: "Latissimus Dorsi", is_primary: false, body_region: "upperBack" },
];

test("every outline region is one of the 36 body regions, plus the head's hair", () => {
  assert.equal(BODY_REGIONS.length, 36);
  for (const side of [FRONT, BACK]) {
    for (const part of side.parts) {
      assert.ok(part.region === "hair" || BODY_REGIONS.includes(part.region), part.region);
      assert.ok(part.paths.length > 0, part.region);
      for (const d of part.paths) assert.match(d, /^M[\d.\s,\-a-zA-Z]+$/);
    }
  }
});

test("the outlines cover the regions the RDL works, on the back", () => {
  const back = new Set(BACK.parts.map((p) => p.region));
  for (const region of ["hamstring", "gluteal", "lowerBack", "upperBack"]) assert.ok(back.has(region), region);
});

test("primary regions are solid and secondary ones tinted", () => {
  const shades = regionShades(rdl);
  assert.equal(partShade("hamstring", shades), "primary");
  assert.equal(partShade("gluteal", shades), "primary");
  assert.equal(partShade("upperBack", shades), "secondary");
  assert.equal(partShade("lowerBack", shades), "secondary");
  assert.equal(partShade("chest", shades), "body");
  assert.equal(partShade("head", shades), "head");
  assert.equal(partShade("hair", shades), "hair");
});

test("a region primary for one muscle and secondary for another is primary", () => {
  const shades = regionShades([
    { name: "Semitendinosus", is_primary: false, body_region: "hamstring" },
    { name: "Biceps Femoris", is_primary: true, body_region: "hamstring" },
  ]);
  assert.equal(partShade("hamstring", shades), "primary");
});

test("a sub-region with no link of its own takes its parent's shade", () => {
  const shades = regionShades([{ name: "Rectus Femoris", is_primary: true, body_region: "quadriceps" }]);
  assert.equal(partShade("innerQuad", shades), "primary");
  assert.equal(partShade("outerQuad", shades), "primary");
  // A sub-region's own link wins over the parent's.
  const own = regionShades([
    { name: "Rectus Femoris", is_primary: true, body_region: "quadriceps" },
    { name: "Vastus Medialis", is_primary: false, body_region: "innerQuad" },
  ]);
  assert.equal(partShade("innerQuad", own), "secondary");
});

test("links without a known region shade nothing", () => {
  const shades = regionShades([
    { name: "Mystery", is_primary: true, body_region: "" },
    { name: "Wings", is_primary: true, body_region: "wings" },
  ]);
  assert.deepEqual(shades, {});
});

test("the diagram is shown only when a drawn region is shaded", () => {
  assert.ok(shownParts(rdl));
  assert.equal(shownParts([]), false);
  // The back outline has no rotator cuff shape, so it alone draws nothing.
  assert.equal(shownParts([{ name: "Infraspinatus", is_primary: true, body_region: "rotatorCuff" }]), false);
});

test("the diagram's label names the muscles", () => {
  assert.equal(
    diagramLabel(rdl),
    "Muscle diagram. Primary: Biceps Femoris, Gluteus Maximus. Secondary: Erector Spinae, Latissimus Dorsi",
  );
});

test("the exercise page draws the diagram server-side next to the muscle list", () => {
  const page = read("../app/exercises/[slug]/page.tsx");
  const map = read("../app/muscle-map.tsx");
  assert.doesNotMatch(map, /"use client"/);
  assert.doesNotMatch(map, /\buse(State|Effect|Ref)\b/);
  assert.match(page, /import \{ MuscleDiagram \} from "@\/app\/muscle-map"/);
  assert.match(page, /<MuscleDiagram links=\{movement\.muscle_links\}/);
});
