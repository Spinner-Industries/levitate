// Readies open epics whose every "Depends on #N" is closed. The body of
// promote-dependents.yml, here so dependency-gate.yml can run it in the same
// job when an issue closes: one runner for a close instead of two.
//
// Called from actions/github-script with its `github` and `context`.

module.exports = async ({ github, context }) => {
  const { owner, repo } = context.repo;
  const closedNum = context.payload.issue?.number ?? null;
  const gate = require('./dependency-gate.js');

  // Seed the cache with the triggering issue so we don't re-fetch it.
  const closedCache = new Map();
  if (closedNum !== null) closedCache.set(closedNum, true);

  const isClosed = async (n) => {
    if (closedCache.has(n)) return closedCache.get(n);
    let closed = false;
    try {
      const { data } = await github.rest.issues.get({ owner, repo, issue_number: n });
      closed = data.state === 'closed';
    } catch {
      closed = false; // unknown / inaccessible → treat as still blocking
    }
    closedCache.set(n, closed);
    return closed;
  };

  const open = await github.paginate(github.rest.issues.listForRepo, {
    owner, repo, state: 'open', labels: 'epic', per_page: 100,
  });

  for (const issue of open) {
    // Fast-path: when triggered by a specific close, skip epics that
    // don't reference the closed issue — they can't have changed state.
    if (closedNum !== null && !gate.parseDependsOn(issue.body).includes(closedNum)) continue;

    const r = await gate.evaluate(issue, { parse: gate.parseDependsOn, isClosed });
    if (r.action === 'skip') continue;
    if (r.action === 'blocked') {
      console.log(`Epic #${issue.number}: still has open deps ${gate.refs(r.open)}`);
      continue;
    }
    const deps = r.blockers;

    await github.rest.issues.addLabels({
      owner, repo, issue_number: issue.number, labels: ['ready'],
    });
    await github.rest.issues.createComment({
      owner, repo, issue_number: issue.number,
      body: `🤖 All dependencies (${deps.map(n => '#' + n).join(', ')}) are closed — marking \`ready\` for the sprint runner.`,
    });
    console.log(`Promoted epic #${issue.number} to ready.`);
  }
};
