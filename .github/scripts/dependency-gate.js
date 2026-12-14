// Pure decision logic for the dependency workflows:
//   .github/workflows/dependency-gate.yml     ("Blocked by: #N" on any issue)
//   .github/workflows/promote-dependents.yml  ("Depends on #N" on epics),
//     through dependency-gate-epics.js, which dependency-gate.yml runs too
//
// No GitHub I/O here — the workflows pass in the issue and an `isClosed`
// lookup, so the parsing and skip rules are unit-testable
// (dependency-gate.test.js, run by dependency-gate-ci.yml).

const { trustedAuthor } = require('./trust.js');

// Labels that mean "leave this issue alone". `ready` / `in-progress`: already
// promoted or being worked. `in-review`: its PR is open, or merged with
// post-merge human children still open — re-adding `ready` there invites the
// sprint runner to build the epic a second time (#2246). `parked`: a human deliberately un-readied it, and
// the gate must not undo that just because its blockers are closed.
const SKIP_LABELS = ['ready', 'in-progress', 'in-review', 'parked'];

const labelNames = (issue) =>
  (issue.labels || []).map((l) => (typeof l === 'string' ? l : l.name));

const uniq = (nums) => [...new Set(nums)];

// Every "Blocked by:" line counts, not just the first — design-agent children
// often carry two (one for the data dependency, one for the gating ADR). Every
// #N on a matching line is a blocker, trailing prose included: over-reading
// holds an issue back, under-reading readies it while a blocker is open.
function parseBlockers(body) {
  const nums = [];
  for (const line of (body || '').matchAll(/^\s*Blocked by:\s*(.+)$/gim)) {
    for (const ref of line[1].matchAll(/#(\d+)/g)) nums.push(parseInt(ref[1], 10));
  }
  return uniq(nums);
}

// "Depends on #N", any number of times, anywhere in the body.
function parseDependsOn(body) {
  return uniq([...(body || '').matchAll(/depends on #(\d+)/gi)].map((m) => parseInt(m[1], 10)));
}

// Decide what to do with one open issue. Returns
//   { action: 'skip',    reason }
//   { action: 'blocked', blockers, open }   — `open` lists the unclosed ones
//   { action: 'promote', blockers }
// `parse` extracts blocker numbers from the body; `isClosed(n)` resolves to a
// boolean (and should treat unknown issues as open). An outsider's issue is
// never promoted: its "Blocked by:" line is its author's, and closing a second
// issue of their own would otherwise hand them `ready` (#3390).
async function evaluate(issue, { parse, isClosed }) {
  if (issue.pull_request) return { action: 'skip', reason: 'pull request' };
  if (!trustedAuthor(issue)) {
    return { action: 'skip', reason: `author ${issue.user?.login || 'unknown'} is not a collaborator` };
  }
  const skip = labelNames(issue).find((l) => SKIP_LABELS.includes(l));
  if (skip) return { action: 'skip', reason: `labelled ${skip}` };

  const blockers = parse(issue.body);
  if (blockers.length === 0) return { action: 'skip', reason: 'no blockers declared' };

  const open = [];
  for (const n of blockers) {
    if (!(await isClosed(n))) open.push(n);
  }
  return open.length ? { action: 'blocked', blockers, open } : { action: 'promote', blockers };
}

const refs = (nums) => nums.map((n) => '#' + n).join(', ');

module.exports = { SKIP_LABELS, labelNames, parseBlockers, parseDependsOn, evaluate, refs };
