// Run with: node --test .github/scripts/ci-areas.test.js
const test = require('node:test');
const assert = require('node:assert/strict');
const { AREAS, MAX_LISTED_FILES, areasFor, failures } = require('./ci-areas.js');

const files = (...names) => names.map((filename) => ({ filename }));
const none = { api: false, web: false, ios: false, gate: false };
const every = { api: true, web: true, ios: true, gate: true };

test('a web change runs only the web CI', () => {
  assert.deepEqual(areasFor(files('levitate/web/app/page.tsx')), { ...none, web: true });
});

test('documentation runs none of them', () => {
  assert.deepEqual(areasFor(files('docs/testing.md', 'README.md', 'CLAUDE.md')), none);
});

test('an empty pull request runs none of them', () => {
  assert.deepEqual(areasFor([]), none);
});

test('the API area covers both Go modules and the workspace files', () => {
  for (const name of ['levitate/api/internal/handlers/x.go', 'auth-kit/go.mod', 'go.work', 'go.work.sum']) {
    assert.deepEqual(areasFor(files(name)), { ...none, api: true }, name);
  }
});

test('the iOS area covers the app and auth-kit-swift, which is not auth-kit', () => {
  for (const name of ['levitate/ios/Levitate/App.swift', 'auth-kit-swift/Package.swift']) {
    assert.deepEqual(areasFor(files(name)), { ...none, ios: true }, name);
  }
});

test('a workflow file runs its own CI', () => {
  assert.deepEqual(areasFor(files('.github/workflows/api-ci.yml')), { ...none, api: true });
  assert.deepEqual(areasFor(files('.github/workflows/web-ci.yml')), { ...none, web: true });
  assert.deepEqual(areasFor(files('.github/workflows/ios-tests.yml')), { ...none, ios: true });
});

test('a change to the gate runs every area', () => {
  for (const name of ['.github/workflows/ci-gate.yml', '.github/scripts/ci-areas.js', '.github/scripts/ci-areas.test.js']) {
    assert.deepEqual(areasFor(files(name)), every, name);
  }
});

test('paths only match from the start, and whole file names', () => {
  assert.deepEqual(
    areasFor(files('docs/levitate/web/x.md', 'levitate/webhooks/x', 'go.work.bak', '.github/workflows/api-ci.yml.orig')),
    none,
  );
});

test('a renamed file counts under its old name too', () => {
  const renamed = [{ filename: 'docs/old-web.md', previous_filename: 'levitate/web/notes.md' }];
  assert.deepEqual(areasFor(renamed), { ...none, web: true });
});

test('several areas at once', () => {
  assert.deepEqual(areasFor(files('levitate/api/x.go', 'levitate/ios/y.swift')), { ...none, api: true, ios: true });
});

test('a pull request past the listing limit runs every area', () => {
  assert.deepEqual(areasFor(files('docs/a.md'), MAX_LISTED_FILES), every);
  assert.deepEqual(areasFor(files('docs/a.md'), MAX_LISTED_FILES - 1), none);
});

const outputs = (touched) =>
  Object.fromEntries(Object.keys(AREAS).map((a) => [a, String(touched.includes(a))]));
const needs = (touched, results) => ({
  changes: { result: 'success', outputs: outputs(touched) },
  ...Object.fromEntries(
    Object.keys(AREAS).map((a) => [a, { result: results[a] || (touched.includes(a) ? 'success' : 'skipped') }]),
  ),
});

test('passes when the touched areas succeeded and the rest were skipped', () => {
  assert.deepEqual(failures(needs(['web'], {})), []);
});

test('passes when nothing was touched and everything was skipped', () => {
  assert.deepEqual(failures(needs([], {})), []);
});

test('fails when a touched area failed', () => {
  assert.deepEqual(failures(needs(['api'], { api: 'failure' })), ['api: failure']);
});

test('fails when a touched area was cancelled', () => {
  assert.deepEqual(failures(needs(['ios', 'web'], { ios: 'cancelled' })), ['ios: cancelled']);
});

test('fails when a touched area was skipped', () => {
  assert.deepEqual(failures(needs(['api'], { api: 'skipped' })), ['api: skipped']);
});

test('fails when the changed areas could not be worked out', () => {
  for (const result of ['failure', 'cancelled', 'skipped']) {
    const n = needs([], {});
    n.changes = { result, outputs: {} };
    assert.deepEqual(failures(n), [`working out the changed areas ${result}`]);
  }
  const { changes, ...rest } = needs([], {});
  assert.deepEqual(failures(rest), ['working out the changed areas did not run']);
});

test('fails when an area has no job in the gate', () => {
  const { gate, ...rest } = needs([], {});
  assert.deepEqual(failures(rest), ["gate: not among the gate's needs"]);
});
