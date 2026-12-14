// The muscle diagram's shading (#2261): each outline region drawn as primary
// (solid), secondary (tinted) or plain body, from a movement's muscle_links.
// Mirrors the iOS MuscleMapView; app/muscle-map.tsx draws what this computes.

import { FRONT, BACK } from "./paths.mjs";

/** The API's body_region names: MuscleMap's muscle case names. */
export const BODY_REGIONS = [
  "abs", "adductors", "ankles", "biceps", "calves", "chest", "deltoids", "feet", "forearm", "frontDeltoid",
  "gluteal", "hamstring", "hands", "head", "hipFlexors", "innerQuad", "knees", "lowerAbs", "lowerBack",
  "lowerChest", "lowerTrapezius", "neck", "obliques", "outerQuad", "quadriceps", "rearDeltoid", "rhomboids",
  "rotatorCuff", "serratus", "tibialis", "trapezius", "triceps", "upperAbs", "upperBack", "upperChest",
  "upperTrapezius",
];

// The region each sub-region is drawn inside; unlinked, it takes that region's shade.
const PARENT = {
  upperChest: "chest", lowerChest: "chest",
  innerQuad: "quadriceps", outerQuad: "quadriceps", hipFlexors: "quadriceps",
  upperAbs: "abs", lowerAbs: "abs",
  frontDeltoid: "deltoids", rearDeltoid: "deltoids",
  upperTrapezius: "trapezius", lowerTrapezius: "trapezius",
  serratus: "obliques",
  ankles: "feet",
  adductors: "hamstring",
  neck: "head",
};

/**
 * "primary" or "secondary" per linked region; a region primary for any muscle is primary.
 * @returns {Record<string, string>}
 */
export function regionShades(links) {
  /** @type {Record<string, string>} */
  const shades = {};
  for (const link of links) {
    if (!BODY_REGIONS.includes(link.body_region)) continue;
    if (link.is_primary) shades[link.body_region] = "primary";
    else shades[link.body_region] ??= "secondary";
  }
  return shades;
}

/** How one outline region is drawn: "primary", "secondary", "body", "head" or "hair". */
export function partShade(region, shades) {
  if (region === "hair" || region === "head") return region;
  return shades[region] ?? shades[PARENT[region]] ?? "body";
}

/** Whether any drawn region is shaded, so the diagram has something to show. */
export function shownParts(links) {
  const shades = regionShades(links);
  return [FRONT, BACK].some((side) =>
    side.parts.some((part) => ["primary", "secondary"].includes(partShade(part.region, shades))),
  );
}

/** The diagram's accessible name, naming the linked muscles. */
export function diagramLabel(links) {
  const primary = links.filter((l) => l.is_primary).map((l) => l.name);
  const secondary = links.filter((l) => !l.is_primary).map((l) => l.name);
  const parts = ["Muscle diagram"];
  if (primary.length) parts.push(`Primary: ${primary.join(", ")}`);
  if (secondary.length) parts.push(`Secondary: ${secondary.join(", ")}`);
  return parts.join(". ");
}
