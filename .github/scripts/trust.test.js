// Run with: node --test .github/scripts/trust.test.js
const test = require('node:test');
const assert = require('node:assert/strict');
const { trustedAuthor, senderCanWrite } = require('./trust.js');

for (const association of ['OWNER', 'MEMBER', 'COLLABORATOR']) {
  test(`an issue by ${association} is trusted`, () => {
    assert.equal(trustedAuthor({ author_association: association, user: { type: 'User' } }), true);
  });
}

for (const association of ['NONE', 'CONTRIBUTOR', 'FIRST_TIME_CONTRIBUTOR', 'FIRST_TIMER', undefined]) {
  test(`an issue by ${association} is not trusted`, () => {
    assert.equal(trustedAuthor({ author_association: association, user: { type: 'User' } }), false);
  });
}

test("the agents' App is trusted whatever its association", () => {
  assert.equal(trustedAuthor({ author_association: 'NONE', user: { type: 'Bot' } }), true);
});

test('a missing issue is not trusted', () => {
  assert.equal(trustedAuthor(undefined), false);
});

const permissions = (map) => async (login) => {
  if (!(login in map)) throw new Error('Not Found');
  return map[login];
};

test('a sender with write, maintain or admin can write', async () => {
  const of = permissions({ a: 'write', b: 'maintain', c: 'admin' });
  for (const login of ['a', 'b', 'c']) {
    assert.equal(await senderCanWrite({ login, type: 'User' }, of), true);
  }
});

test('a sender with read or triage, or none at all, cannot', async () => {
  const of = permissions({ r: 'read', t: 'triage', n: 'none' });
  for (const login of ['r', 't', 'n']) {
    assert.equal(await senderCanWrite({ login, type: 'User' }, of), false);
  }
});

test('a failed permission lookup counts as no', async () => {
  assert.equal(await senderCanWrite({ login: 'mallory', type: 'User' }, permissions({})), false);
});

test('an App sender can write; a missing sender cannot', async () => {
  assert.equal(await senderCanWrite({ login: 'agent[bot]', type: 'Bot' }, permissions({})), true);
  assert.equal(await senderCanWrite(undefined, permissions({})), false);
});
