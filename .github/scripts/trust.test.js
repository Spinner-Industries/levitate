// Run with: node --test .github/scripts/trust.test.js
const test = require('node:test');
const assert = require('node:assert/strict');
const { trustedAuthor, trustedLogins, senderCanWrite } = require('./trust.js');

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

test("a GitHub App is trusted whatever its association", () => {
  assert.equal(trustedAuthor({ author_association: 'NONE', user: { type: 'Bot' } }), true);
});

test('a missing issue is not trusted', () => {
  assert.equal(trustedAuthor(undefined), false);
});

// TRUSTED_LOGINS: a maintainer whose organization membership is private, so
// GitHub reports CONTRIBUTOR or NONE for their issues.
const env = { TRUSTED_LOGINS: 'maintainer, other-maintainer' };
const by = (login, type = 'User', association = 'CONTRIBUTOR') => ({
  author_association: association,
  user: { login, type },
});

test('trustedLogins reads a comma- or space-separated list, lowercased', () => {
  assert.deepEqual(trustedLogins({ TRUSTED_LOGINS: ' Maintainer,other  third ' }), ['maintainer', 'other', 'third']);
  assert.deepEqual(trustedLogins({}), []);
  assert.deepEqual(trustedLogins({ TRUSTED_LOGINS: '' }), []);
});

for (const association of ['CONTRIBUTOR', 'NONE', undefined]) {
  test(`a trusted login is trusted as ${association}`, () => {
    assert.equal(trustedAuthor(by('maintainer', 'User', association), env), true);
  });
}

test('a trusted login matches whatever its case', () => {
  assert.equal(trustedAuthor(by('Other-Maintainer'), env), true);
});

test('an outsider is still not trusted when logins are configured', () => {
  for (const login of ['mallory', 'maintainer2', 'maintaine', 'maintainer[bot]']) {
    assert.equal(trustedAuthor(by(login), env), false, login);
  }
});

test('only a User account matches a trusted login', () => {
  assert.equal(trustedAuthor(by('maintainer', 'Organization'), env), false);
  assert.equal(trustedAuthor({ author_association: 'CONTRIBUTOR', user: { login: 'maintainer' } }, env), false);
  assert.equal(trustedAuthor(by('maintainer', ''), env), false);
});

test('with TRUSTED_LOGINS unset nobody is trusted by login', () => {
  assert.equal(trustedAuthor(by('maintainer'), {}), false);
  assert.equal(trustedAuthor(by(''), { TRUSTED_LOGINS: '' }), false);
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
