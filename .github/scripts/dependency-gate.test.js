// Run with: node --test .github/scripts/dependency-gate.test.js
const test = require('node:test');
const assert = require('node:assert/strict');
const { parseBlockers, parseDependsOn, evaluate } = require('./dependency-gate.js');

const closedSet = (...nums) => async (n) => nums.includes(n);
const gate = (closed) => ({ parse: parseBlockers, isClosed: closed });
const issue = (body, labels = [], association = 'COLLABORATOR') => ({
  number: 1,
  body,
  labels: labels.map((name) => ({ name })),
  author_association: association,
  user: { login: 'someone', type: 'User' },
});

test('parseBlockers reads every Blocked by line, not just the first', () => {
  const body = [
    'Part of #1093',
    '',
    'Blocked by: #1080',
    'Blocked by: #1094 — ADR defines the shared planning rules',
  ].join('\n');
  assert.deepEqual(parseBlockers(body), [1080, 1094]);
});

test('parseBlockers handles comma lists, case, indentation and duplicates', () => {
  const body = 'blocked by: #1, #2\n   BLOCKED BY: #2 and #3\n';
  assert.deepEqual(parseBlockers(body), [1, 2, 3]);
});

test('parseBlockers ignores mid-line mentions and empty bodies', () => {
  assert.deepEqual(parseBlockers('This was Blocked by: #5 once'), []);
  assert.deepEqual(parseBlockers('Originally blocked by (parked): #1079'), []);
  assert.deepEqual(parseBlockers(null), []);
});

test('parseDependsOn reads every line', () => {
  assert.deepEqual(parseDependsOn('Depends on #238\ndepends on #239\n'), [238, 239]);
});

test('promotes only when every blocker on every line is closed', async () => {
  const body = 'Blocked by: #1080\nBlocked by: #1094 — ADR';
  assert.deepEqual(await evaluate(issue(body), gate(closedSet(1080, 1094))), {
    action: 'promote',
    blockers: [1080, 1094],
  });
});

test('second-line blocker still open keeps the issue blocked', async () => {
  // The first line's blocker is closed.
  const body = 'Blocked by: #1080\nBlocked by: #1094 — ADR';
  assert.deepEqual(await evaluate(issue(body), gate(closedSet(1080))), {
    action: 'blocked',
    blockers: [1080, 1094],
    open: [1094],
  });
});

test('mixed open and closed on one line reports the open ones', async () => {
  const result = await evaluate(issue('Blocked by: #1, #2, #3'), gate(closedSet(2)));
  assert.equal(result.action, 'blocked');
  assert.deepEqual(result.open, [1, 3]);
});

test('parked issues are skipped even when unblocked', async () => {
  // A human removed `ready`, the blocker is long closed.
  const result = await evaluate(issue('Blocked by: #1079', ['parked']), gate(closedSet(1079)));
  assert.deepEqual(result, { action: 'skip', reason: 'labelled parked' });
});

for (const label of ['ready', 'in-progress', 'in-review']) {
  test(`issues already labelled ${label} are skipped`, async () => {
    const result = await evaluate(issue('Blocked by: #1', [label]), gate(closedSet(1)));
    assert.deepEqual(result, { action: 'skip', reason: `labelled ${label}` });
  });
}

test('string labels (as some payloads send them) are honoured', async () => {
  const result = await evaluate({ ...issue('Blocked by: #1'), labels: ['parked'] }, gate(closedSet(1)));
  assert.equal(result.action, 'skip');
});

test('pull requests and issues without blockers are skipped', async () => {
  assert.equal((await evaluate({ ...issue('Blocked by: #1'), pull_request: {} }, gate(closedSet(1)))).action, 'skip');
  assert.deepEqual(await evaluate(issue('no deps here'), gate(closedSet())), {
    action: 'skip',
    reason: 'no blockers declared',
  });
});

test('promote-dependents path: parked epics are skipped too', async () => {
  const opts = { parse: parseDependsOn, isClosed: closedSet(238) };
  assert.equal((await evaluate(issue('Depends on #238'), opts)).action, 'promote');
  assert.equal((await evaluate(issue('Depends on #238', ['epic', 'parked']), opts)).action, 'skip');
});

test('promote-dependents path: an in-review epic is not re-readied', async () => {
  // Its PR merged as `Part of` with a human child open, then
  // another close re-ran the gate and put `ready` back on.
  const opts = { parse: parseDependsOn, isClosed: closedSet(2244) };
  assert.deepEqual(await evaluate(issue('Depends on #2244', ['epic', 'in-review']), opts), {
    action: 'skip',
    reason: 'labelled in-review',
  });
});

for (const association of ['NONE', 'CONTRIBUTOR']) {
  test(`an issue by a ${association} author is skipped even with every blocker closed`, async () => {
    // An outsider opens and closes a second issue to fire the gate.
    const result = await evaluate(issue('Blocked by: #2', [], association), gate(closedSet(2)));
    assert.deepEqual(result, { action: 'skip', reason: 'author someone is not a collaborator' });
  });
}

test("a collaborator's issue with every blocker closed is promoted", async () => {
  const result = await evaluate(issue('Blocked by: #2', [], 'COLLABORATOR'), gate(closedSet(2)));
  assert.equal(result.action, 'promote');
});

test("a GitHub App's issue is promoted (generated epics carry Depends on)", async () => {
  const epic = { ...issue('Depends on #2', ['epic'], 'NONE'), user: { login: 'agent[bot]', type: 'Bot' } };
  const result = await evaluate(epic, { parse: parseDependsOn, isClosed: closedSet(2) });
  assert.equal(result.action, 'promote');
});

test('promote-dependents path: an outsider epic is not readied', async () => {
  const opts = { parse: parseDependsOn, isClosed: closedSet(238) };
  assert.equal((await evaluate(issue('Depends on #238', ['epic'], 'NONE'), opts)).action, 'skip');
});

// A maintainer whose organization membership is private is shown as
// CONTRIBUTOR, so their epics were skipped as an outsider's until trust.js
// read TRUSTED_LOGINS (the 1.5 integration epics, 2026-12-17).
test('promote-dependents path: a TRUSTED_LOGINS maintainer epic is readied', async (t) => {
  const saved = process.env.TRUSTED_LOGINS;
  t.after(() => {
    if (saved === undefined) delete process.env.TRUSTED_LOGINS;
    else process.env.TRUSTED_LOGINS = saved;
  });
  process.env.TRUSTED_LOGINS = 'someone';
  const opts = { parse: parseDependsOn, isClosed: closedSet(70) };
  assert.equal((await evaluate(issue('Depends on #70', ['epic'], 'CONTRIBUTOR'), opts)).action, 'promote');

  process.env.TRUSTED_LOGINS = 'someone-else';
  assert.deepEqual(await evaluate(issue('Depends on #70', ['epic'], 'CONTRIBUTOR'), opts), {
    action: 'skip',
    reason: 'author someone is not a collaborator',
  });
});
