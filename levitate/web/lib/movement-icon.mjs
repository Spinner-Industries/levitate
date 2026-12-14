// The curated movement and progression icon (#2265), shared with iOS
// (Models/MovementIcon.swift). The stored value stays a string:
// `equipment:<name>` for one of the equipment SVGs (public/equipment/),
// `pattern:<template>` for a movement-pattern figure (ADR 055, frame B), and
// anything else is an SF Symbol name, which the web can only show as text.

import { PATTERN_POSES } from "./pattern-icons.mjs";

export const EQUIPMENT_NAMES = [
  "barbell", "dumbbell", "dumbbell-left", "dumbbell-right", "ez_bar",
  "kettlebell", "landmine", "trap_bar", "cable",
];

export const CURATED_SYMBOLS = [
  "figure.strengthtraining.traditional", "figure.strengthtraining.functional",
  "figure.cross.training", "figure.core.training", "figure.highintensity.intervaltraining",
  "figure.run", "figure.walk", "figure.cycling", "figure.rower", "figure.yoga",
  "figure.flexibility", "figure.cooldown", "dumbbell", "heart.circle", "timer",
];

export const PATTERN_NAMES = Object.keys(PATTERN_POSES).sort();

/** `{ kind: "equipment" | "pattern" | "symbol", name }`; unknown names are symbols. */
export function parseIcon(stored) {
  const value = (stored ?? "").trim();
  if (value.startsWith("equipment:") && EQUIPMENT_NAMES.includes(value.slice(10))) {
    return { kind: "equipment", name: value.slice(10) };
  }
  if (value.startsWith("pattern:") && Object.hasOwn(PATTERN_POSES, value.slice(8))) {
    return { kind: "pattern", name: value.slice(8) };
  }
  return { kind: "symbol", name: value };
}

export function patternPose(name) {
  return PATTERN_POSES[name] ?? null;
}

export function equipmentSrc(name) {
  return `/equipment/${name}.svg`;
}

/** The picker's groups, as stored values. */
export const ICON_GROUPS = [
  { title: "Equipment", values: EQUIPMENT_NAMES.map((n) => `equipment:${n}`) },
  { title: "Patterns", values: PATTERN_NAMES.map((n) => `pattern:${n}`) },
  { title: "Symbols", values: CURATED_SYMBOLS },
];

/** The groups, with a saved value the list doesn't offer shown first so it stays selected. */
export function pickerGroups(current) {
  const value = (current ?? "").trim();
  const offered = ICON_GROUPS.some((g) => g.values.includes(value));
  return value && !offered ? [{ title: "Current", values: [value] }, ...ICON_GROUPS] : ICON_GROUPS;
}

function words(key) {
  return key.replace(/[_\-.]/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());
}

export function iconLabel(stored) {
  const icon = parseIcon(stored);
  if (icon.kind === "pattern") return `${words(icon.name)} pattern`;
  return words(icon.name);
}
