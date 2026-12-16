// Which CI a pull request needs, and whether what ran passed. ci-gate.yml
// calls api-ci.yml, web-ci.yml and ios-tests.yml for the areas a pull request
// touches, and its `ci gate` job, the one check to require, passes only when
// each of them passed or was skipped because its area is untouched.
// Tested in ci-areas.test.js.

// The gate itself: a change to how the workflows are called must run them all,
// otherwise a fix to it can't be validated before merge.
const GATE = [/^\.github\/workflows\/ci-gate\.yml$/, /^\.github\/scripts\/ci-areas(\.test)?\.js$/];

// A regular expression list over each changed file's path, per area. Each
// lists its workflow's own file, so a change to it re-runs it. ios-tests.yml's
// `push` filter lists the iOS paths again: keep the two in step.
const AREAS = {
  api: [/^levitate\/api\//, /^auth-kit\//, /^go\.work(\.sum)?$/, /^\.github\/workflows\/api-ci\.yml$/],
  web: [/^levitate\/web\//, /^\.github\/workflows\/web-ci\.yml$/],
  ios: [/^levitate\/ios\//, /^auth-kit-swift\//, /^\.github\/workflows\/ios-tests\.yml$/],
  gate: GATE,
};

// The API lists at most 3000 files of a pull request; past that the list is
// incomplete, and every area runs.
const MAX_LISTED_FILES = 3000;

// `files` are pulls.listFiles entries; a renamed file counts under both names.
// Returns { api, web, ios, gate } as booleans.
function areasFor(files, changedFiles = files.length) {
  const names = files.flatMap((f) => [f.filename, f.previous_filename].filter(Boolean));
  const touches = (patterns) => names.some((n) => patterns.some((p) => p.test(n)));
  const all = changedFiles >= MAX_LISTED_FILES || touches(GATE);
  return Object.fromEntries(Object.keys(AREAS).map((area) => [area, all || touches(AREAS[area])]));
}

// `needs` is the gate job's `needs` context: `changes`, plus one job per area
// named after it. Returns the reasons the gate fails; none means it passes.
// A job passes when it succeeded, or was skipped and `changes` said its area is
// untouched. Anything else, a cancellation included, fails: a skipped or
// cancelled run is not a passing one.
function failures(needs) {
  const changes = needs.changes;
  if (!changes || changes.result !== 'success') {
    return [`working out the changed areas ${changes ? changes.result : 'did not run'}`];
  }
  const reasons = [];
  for (const area of Object.keys(AREAS)) {
    const job = needs[area];
    if (!job) {
      reasons.push(`${area}: not among the gate's needs`);
    } else if (job.result === 'success') {
      continue;
    } else if (job.result === 'skipped' && changes.outputs[area] === 'false') {
      continue;
    } else {
      reasons.push(`${area}: ${job.result}`);
    }
  }
  return reasons;
}

module.exports = { AREAS, MAX_LISTED_FILES, areasFor, failures };
