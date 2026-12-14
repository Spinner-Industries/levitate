import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const page = readFileSync(new URL("../app/admin/workouts/[id]/page.tsx", import.meta.url), "utf8");
const api = readFileSync(new URL("./api.ts", import.meta.url), "utf8");

test("workout detail exposes every editable scalar field in grouped sections", () => {
  for (const heading of ["Identity", "Session", "Catalog", "Versioning"]) {
    assert.match(page, new RegExp(`>${heading}<`));
  }
  for (const field of [
    "name", "workout_type", "default_session_mode", "default_rest_duration",
    "setup_duration", "notes", "sport_id", "edit_permission", "catalog_status",
    "catalog_note",
  ]) {
    assert.match(page, new RegExp(`(?:id|name)=["']${field}["']`));
  }
});

test("sport is selected from the sports endpoint and PATCH accepts all fields", () => {
  assert.match(page, /api\.listSports\(\)/);
  assert.match(page, /<select[\s\S]*id="sport_id"/);
  assert.match(api, /listSports\s*\(\)/);
  assert.match(api, /patchAdminWorkout[\s\S]*workout_type\?:/);
});

test("workout structure remains explicitly read-only", () => {
  assert.match(page, /Exercise order and set counts are not editable here/);
  assert.match(page, /<WorkoutStructure detail=\{detail\}/);
});

test("choice groups render options with their own prescriptions", () => {
  assert.match(page, /superset\.group_kind === "choice"/);
  assert.match(page, /Choose one/);
  assert.match(page, /superset=\{isChoice \? null : superset\}/);
  assert.match(page, /exercise\.suggested_duration/);
  assert.match(page, /exercise\.suggested_distance/);
  assert.match(api, /group_kind:\s*"superset" \| "choice"/);
});

test("optional badges cover exercises, groups, and data-driven sections", () => {
  assert.match(page, /exercise\.is_optional/);
  assert.match(page, /superset\.is_optional/);
  assert.match(page, /section\.is_optional/);
  assert.match(page, /detail\.sections/);
  assert.match(api, /export type GoWorkoutSection/);
  assert.match(api, /is_optional:\s*boolean/);
});

test("a group shows its setup time only when it has one", () => {
  assert.match(api, /setup_sec: number;/);
  assert.match(page, /\{superset\.setup_sec > 0 && \([\s\S]*?\{superset\.setup_sec\}s setup/);
});

test("a per-side group says it runs all left sides first", () => {
  assert.match(api, /side_order: "per_exercise" \| "per_side";/);
  assert.match(page, /\{superset\.side_order === "per_side" && \([\s\S]*?All left, then all right/);
});
