import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

import {
  addAlias,
  aliasConflict,
  aliasConflictMessage,
  aliasConflictTarget,
  aliasesMatch,
  aliasKey,
  aliasSuggestion,
  isAliasSuggestion,
  removeAlias,
} from "./exercise-aliases.mjs";

// ADR 068 Task 3: the admin edits an exercise's aliases, finds exercises by
// alias, and reviews alias suggestions.

const read = (path) => readFileSync(new URL(path, import.meta.url), "utf8");
const editor = read("../app/admin/exercises/[id]/aliases-section.tsx");
const exercisePage = read("../app/admin/exercises/[id]/page.tsx");
const exerciseList = read("../app/admin/exercises/page.tsx");
const table = read("../app/admin/catalog-table.tsx");
const list = read("../app/admin/suggestions-list.tsx");
const detail = read("../app/admin/review/suggestions/[suggestionId]/page.tsx");
const api = read("./api.ts");

const families = [
  { id: "f-rdl", name: "Romanian Deadlift", aliases: ["RDL"], versions: [
    { exercise_id: "e-private", is_custom: true }, { exercise_id: "e-barbell", is_custom: false },
  ] },
];

test("the API key ignores case and punctuation", () => {
  assert.equal(aliasKey("R.D.L."), "rdl");
  assert.equal(aliasKey("rdl"), aliasKey("RDL"));
});

test("adding an alias cleans it and skips one already listed", () => {
  assert.deepEqual(addAlias(["RDL"], "  Stiff   Leg  ", "Romanian Deadlift"), { aliases: ["RDL", "Stiff Leg"], error: "" });
  assert.deepEqual(addAlias(["RDL"], "r.d.l.", "Romanian Deadlift"), { aliases: ["RDL"], error: "" });
  assert.deepEqual(addAlias(["RDL"], "   ", "Romanian Deadlift"), { aliases: ["RDL"], error: "" });
});

test("adding an alias refuses empty keys, long text and the exercise's own name", () => {
  assert.match(addAlias([], "...", "Romanian Deadlift").error, /letter or a digit/);
  assert.match(addAlias([], "a".repeat(41), "Romanian Deadlift").error, /40 characters/);
  assert.equal(addAlias([], "a".repeat(40), "Romanian Deadlift").error, "");
  assert.match(addAlias([], "romanian-deadlift", "Romanian Deadlift").error, /own name/);
});

test("removing an alias drops only that one", () => {
  assert.deepEqual(removeAlias(["RDL", "Stiff Leg"], "RDL"), ["Stiff Leg"]);
});

test("a 409 names the exercise that has the alias and links to a catalog version", () => {
  const conflict = aliasConflict(JSON.stringify({ error: "alias_conflict", family_id: "f-rdl", name: "RDL" }));
  assert.deepEqual(conflict, { familyId: "f-rdl", name: "RDL" });
  const target = aliasConflictTarget(conflict, families);
  assert.deepEqual(target, { familyName: "Romanian Deadlift", exerciseId: "e-barbell" });
  assert.equal(aliasConflictMessage(conflict, target), "“RDL” is already the name or an alias of Romanian Deadlift.");
  const gone = aliasConflictTarget({ familyId: "f-gone", name: "Old" }, families);
  assert.deepEqual(gone, { familyName: null, exerciseId: null });
  assert.match(aliasConflictMessage({ name: "Old" }, gone), /no longer listed/);
  assert.equal(aliasConflict("an exercise with that name already exists"), null);
  assert.equal(aliasConflict(JSON.stringify({ error: "family_exists", family_id: "f" })), null);
});

test("the editor adds, removes and saves aliases through the family PATCH and shows a conflict link", () => {
  assert.match(editor, /addAlias\(/);
  assert.match(editor, /removeAlias\(/);
  assert.match(editor, /Also called/);
  assert.match(editor, /api\.patchExerciseFamilyAliases\(/);
  assert.match(editor, /aliasConflictMessage\(/);
  assert.match(editor, /href=\{`\/admin\/exercises\/\$\{conflictTarget\.exerciseId\}`\}/);
  assert.match(editor, /aria-label=\{`Remove \$\{alias\}`\}/);
  assert.match(exercisePage, /<AliasesSection exercise=\{exercise\}/);
  assert.match(api, /patchExerciseFamilyAliases\(familyId: string, aliases: string\[\]\)/);
  assert.match(api, /\/session-api\/admin\/exercise-families\/\$\{familyId\}/);
  assert.match(api, /aliases\?: string\[\]/);
});

test("searching matches aliases as well as names", () => {
  assert.equal(aliasesMatch(["RDL", "Stiff Leg"], "stiff"), true);
  assert.equal(aliasesMatch(["RDL"], "squat"), false);
  assert.equal(aliasesMatch(undefined, "rdl"), false);
  assert.match(exerciseList, /aliasesMatch\(exercise\.aliases, query\)/);
  assert.match(table, /aliasesMatch\(/);
});

const aliasRow = {
  id: "s1", entity_type: "family", operation: "modify", entity_id: "f-rdl",
  payload: { add_aliases: ["Stiff-Leg Deadlift", "RDL"] }, rationale: "Gym names.", status: "pending",
};

test("an alias suggestion names the exercise and the proposed aliases", () => {
  assert.equal(isAliasSuggestion(aliasRow), true);
  assert.equal(isAliasSuggestion({ ...aliasRow, payload: { movement_id: "m" } }), false);
  assert.equal(isAliasSuggestion({ ...aliasRow, payload: { add_aliases: [] } }), false);
  assert.equal(isAliasSuggestion({ ...aliasRow, entity_type: "exercise" }), false);
  assert.deepEqual(aliasSuggestion(aliasRow, families), {
    familyName: "Romanian Deadlift", aliases: ["Stiff-Leg Deadlift", "RDL"], existing: ["RDL"],
  });
  assert.equal(aliasSuggestion({ ...aliasRow, entity_id: "abcdef1234" }, []).familyName, "abcdef12");
  assert.equal(aliasSuggestion({ ...aliasRow, operation: "advise" }, families), null);
});

test("the queue and the detail page show alias suggestions with approve and reject", () => {
  assert.match(list, /aliasSuggestion\(/);
  assert.match(list, /Proposed aliases/);
  assert.match(list, /"aliases", "rationale"/);
  assert.match(detail, /aliasSuggestion\(/);
  assert.match(detail, /approve\(\)/);
  assert.match(detail, /reject\(\)/);
});
