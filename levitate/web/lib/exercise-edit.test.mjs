import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const source = (path) => readFileSync(new URL(path, import.meta.url), "utf8");

// The web app signs in with an httpOnly session cookie; nothing writes a token
// to localStorage, so a signed-in admin saw "Sign in required" (#2815).
test("the exercise edit page reads sign-in from the session cookie", () => {
  const page = source("../app/exercises/[slug]/edit/page.tsx");
  const form = source("../app/exercises/[slug]/edit/EditForm.tsx");
  assert.match(page, /getSessionToken\(\)/);
  assert.match(page, /<EditForm[^>]*signedIn=/);
  assert.doesNotMatch(form, /localStorage|levitate_token/);
  assert.match(form, /api\.submitRevision\(movement\.id, \{/);
});

test("exercise sources read sign-in from the session cookie", () => {
  const page = source("../app/exercises/[slug]/page.tsx");
  const sources = source("../app/exercises/[slug]/SourcesSection.tsx");
  assert.match(page, /getSessionToken\(\)/);
  assert.match(page, /<SourcesSection[^>]*signedIn=/);
  assert.doesNotMatch(sources, /localStorage|levitate_token|Authorization/);
  assert.doesNotMatch(sources, /fetch\(`\/api\//);
});

// A source URL is contributed data on a public page: link it only when it is
// http or https (#3388).
test("exercise sources link through the sourceURL allowlist", () => {
  const sources = source("../app/exercises/[slug]/SourcesSection.tsx");
  assert.match(sources, /href=\{sourceURL\(src\.url\)!\}/);
  assert.doesNotMatch(sources, /href=\{src\.url\}/);
});

// Adding a source is admin only in the API, so a basic user who filled in the
// form got a bare 403 (#3388): the page asks for the role and the button and
// form follow it, not sign-in alone.
test("only admins are offered the add-source form", () => {
  const page = source("../app/exercises/[slug]/page.tsx");
  const sources = source("../app/exercises/[slug]/SourcesSection.tsx");
  assert.match(page, /api\.getOwnRole\(token\)/);
  assert.match(page, /<SourcesSection[^>]*isAdmin=\{isAdmin\}/);
  assert.match(sources, /\{isAdmin && !showForm && \(/);
  assert.match(sources, /\{isAdmin && showForm && \(/);
  assert.doesNotMatch(sources, /\{signedIn && !showForm && \(/);
  assert.doesNotMatch(sources, /Sign in to add sources/);
});

test("revision and source writes go through the session proxy", () => {
  const api = source("./api.ts");
  for (const path of [
    "/session-api/movements/${movementId}/revisions",
    "/session-api/movements/${movementId}/sources",
    "/session-api/movements/${movementId}/sources/${sourceId}",
    "/session-api/movements/${movementId}/sources/${sourceId}/verify",
  ]) {
    assert.ok(api.includes(`\`${path}\``), path);
  }
});
