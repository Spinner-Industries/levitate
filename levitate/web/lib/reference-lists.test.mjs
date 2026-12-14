import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import test from "node:test";

import {
  BODY_REGIONS,
  CATALOG_DATA_LINKS,
  deleteBlockedReason,
  filterReferenceItems,
	goGymDeleteBlockedReason,
	goGymDescription,
	goGymMergeConfirmation,
	inventoryItemLabel,
  nameLocked,
  nullableNumber,
  nullableText,
  plural,
  REFERENCE_LISTS,
  referenceInput,
	submissionCounts,
	toggleInventoryID,
	upsertByID,
} from "./reference-lists.mjs";

const read = (path) => readFileSync(new URL(path, import.meta.url), "utf8");

test("web list metadata matches the API's db.ReferenceLists", () => {
  const go = read("../../api/internal/db/reference_lists.go");
  for (const [key, meta] of Object.entries(REFERENCE_LISTS)) {
    const block = go.slice(go.indexOf(`"${key}": {`), go.indexOf("},", go.indexOf(`"${key}": {`)));
    assert.ok(block, `${key} missing from db.ReferenceLists`);
    assert.equal(block.includes("HasLabel: true"), meta.hasLabel, `${key} hasLabel`);
    assert.equal(block.includes("HasSortOrder: true"), meta.hasSortOrder, `${key} hasSortOrder`);
    assert.equal(block.includes("HasActive: true"), meta.hasActive, `${key} hasActive`);
    assert.equal(block.includes("ReferencedByName: true"), meta.referencedByName, `${key} referencedByName`);
    assert.equal(block.includes("HasBodyRegion: true"), !!meta.hasBodyRegion, `${key} hasBodyRegion`);
  }
});

test("BODY_REGIONS matches the muscles.body_region CHECK", () => {
  const dir = "../../api/internal/migrations/";
  const file = readdirSync(new URL(dir, import.meta.url)).find((name) => name.endsWith("_add_muscle_body_region.sql"));
  const sql = read(dir + file);
  const check = sql.slice(sql.indexOf("CHECK (body_region IN ("), sql.indexOf("));", sql.indexOf("CHECK (body_region IN (")));
  const regions = [...check.matchAll(/'([A-Za-z]+)'/g)].map((match) => match[1]);
  assert.equal(regions.length, 36);
  assert.deepEqual([...BODY_REGIONS].sort(), regions.sort());
});

test("every catalog data link has a page", () => {
  for (const { href } of CATALOG_DATA_LINKS) {
    const segment = href.replace("/admin/data/", "");
    if (segment in REFERENCE_LISTS) continue;
    assert.doesNotThrow(() => read(`../app${href}/page.tsx`), `${href} has no page`);
  }
  assert.match(read("../app/admin/admin-nav.tsx"), /CATALOG_DATA_LINKS/);
});

test("names stored on other rows are locked only while in use", () => {
  const resistance = REFERENCE_LISTS["resistance-types"];
  assert.equal(nameLocked(resistance, { usage_count: 3 }), true);
  assert.equal(nameLocked(resistance, { usage_count: 0 }), false);
  assert.equal(nameLocked(REFERENCE_LISTS.equipment, { usage_count: 3 }), false);
});

test("deleting an entry in use is blocked with a reason", () => {
  assert.equal(deleteBlockedReason(REFERENCE_LISTS.equipment, { usage_count: 0 }), "");
  assert.equal(deleteBlockedReason(REFERENCE_LISTS.equipment, { usage_count: 1 }), "Used by 1 exercise. Deactivate it instead.");
  assert.equal(deleteBlockedReason(REFERENCE_LISTS.muscles, { usage_count: 2 }), "Used by 2 movement links.");
  assert.equal(plural(0, "workout"), "0 workouts");
});

test("filterReferenceItems matches name or label, ignoring case", () => {
  const items = [{ name: "kettlebell", label: "Kettlebell" }, { name: "trx" }, { name: "db", label: "Dumbbell" }];
  assert.deepEqual(filterReferenceItems(items, "  DUMB ").map((item) => item.name), ["db"]);
  assert.equal(filterReferenceItems(items, "").length, 3);
});

test("referenceInput sends only the fields a list has", () => {
  const draft = { name: " Rings ", label: " Gymnastic rings ", sort_order: "20", is_active: false };
  assert.deepEqual(referenceInput(REFERENCE_LISTS.sports, draft), { name: "Rings", label: "Gymnastic rings", sort_order: 20, is_active: false });
  assert.deepEqual(referenceInput(REFERENCE_LISTS.equipment, draft), { name: "Rings", sort_order: 20, is_active: false });
  assert.deepEqual(referenceInput(REFERENCE_LISTS.muscles, draft), { name: "Rings" });
  assert.deepEqual(referenceInput(REFERENCE_LISTS.muscles, { ...draft, body_region: "upperBack" }), { name: "Rings", body_region: "upperBack" });
  assert.deepEqual(referenceInput(REFERENCE_LISTS.equipment, { ...draft, body_region: "upperBack" }), { name: "Rings", sort_order: 20, is_active: false });
  assert.deepEqual(referenceInput(REFERENCE_LISTS.sports, { name: "x", label: "", sort_order: "", is_active: true }), { name: "x", is_active: true });
});

test("submissionCounts tolerates null lists from the API", () => {
	assert.deepEqual(submissionCounts({ band_types: [{}, {}], machine_types: null, gyms: [{}], gym_inventory: 3 }), { band_types: 2, machine_types: 0, gyms: 4 });
	assert.deepEqual(submissionCounts(null), { band_types: 0, machine_types: 0, gyms: 0 });
});

test("gym inventory helpers label catalog items and toggle selections", () => {
	assert.equal(inventoryItemLabel("machine_type", { name: "Leg press", brand: "Cybex" }), "Cybex Leg press");
	assert.equal(inventoryItemLabel("band_type", { company: "Rogue", color: "Red", resistance_level: "Heavy" }), "Rogue Red (Heavy)");
	assert.equal(inventoryItemLabel("equipment", { name: "Rings" }), "Rings");
	assert.deepEqual(toggleInventoryID(["a", "b"], "a"), ["b"]);
	assert.deepEqual(toggleInventoryID(["a"], "b"), ["a", "b"]);
});

test("gym admin page wires inventory editing and member suggestion review", () => {
	const page = read("../app/admin/data/gyms/page.tsx");
	for (const phrase of ["Inventory", "Suggested by members", "approveGymInventory", "rejectGymInventory", "replaceGymInventory"]) assert.match(page, new RegExp(phrase));
	const api = read("./api.ts");
	for (const path of ["/admin/gym-inventory?status=pending", "/admin/gyms/${id}/inventory", "/gyms/${id}/inventory"]) assert.ok(api.includes(path));
});

test("gyms navigation and merge helpers carry the safety context", () => {
	const link = CATALOG_DATA_LINKS.find(({ href }) => href === "/admin/data/gyms");
	assert.equal(link?.submissions, "gyms");
	assert.equal(goGymDeleteBlockedReason({ member_count: 0, workout_log_count: 0 }), "");
	assert.equal(goGymDeleteBlockedReason({ member_count: 2, workout_log_count: 3 }), "Merge this gym instead; it has 2 members and 3 workout logs.");
	assert.equal(goGymMergeConfirmation({ name: "Old", member_count: 2, workout_log_count: 1 }, { name: "New" }), "Move 2 members and 1 workout log from Old into New, then delete Old");
});

test("form helpers turn blanks into null", () => {
  assert.equal(nullableText("  "), null);
  assert.equal(nullableText(" Rogue "), "Rogue");
  assert.equal(nullableNumber(""), null);
  assert.equal(nullableNumber("2.5"), 2.5);
  assert.equal(nullableNumber("abc"), null);
});

test("the machine form keeps the existing image instead of clearing it", () => {
  assert.match(read("../app/admin/data/machines/page.tsx"), /image_url: current\?\.image_url \?\? null/);
});

test("the machine form edits the product link and shows it as a safe external link", () => {
  const page = read("../app/admin/data/machines/page.tsx");
  assert.match(page, /key: "product_url"/);
  // Always sent (trimmed), so "" can clear a link; the API keeps it when the key is absent.
  assert.match(page, /product_url: \(form\.product_url \?\? ""\)\.trim\(\)/);
  assert.match(page, /rel="noopener noreferrer"/);
});

test("upsertByID replaces a listed row in place and appends a new one", () => {
	const rows = [{ id: "a", name: "A", member_count: 1 }, { id: "b", name: "B" }];
	assert.deepEqual(upsertByID(rows, { id: "a", name: "A", member_count: 2 }), [{ id: "a", name: "A", member_count: 2 }, { id: "b", name: "B" }]);
	assert.deepEqual(upsertByID(rows, { id: "c", name: "C" }).map((row) => row.id), ["a", "b", "c"]);
});

test("approving a submission upserts it into the catalog, since the catalog already lists pending rows", () => {
	assert.match(read("../app/admin/data/catalog-type-page.tsx"), /setRows\(\(current\) => upsertByID\(current, approved\)\)/);
});

test("goGymDescription leaves out a missing location", () => {
	assert.equal(goGymDescription({ name: "QA 1 Approve me" }), "QA 1 Approve me");
	assert.equal(goGymDescription({ name: "Iron", city: "Boston", country: "US" }), "Iron Boston, US");
});
