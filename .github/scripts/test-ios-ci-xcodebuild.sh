#!/usr/bin/env bash
# Tests levitate/ios/scripts/ci-xcodebuild.sh against a stub xcodebuild that
# records its arguments: the retry arguments the UI test step passes reach
# xcodebuild as given, beside the defaults the wrapper adds; and in
# ios-tests.yml both UI test steps (Staging on every event, Levitate on
# pushes and the nightly run) retry a failed test once, run no unit tests,
# and the unit test step, which runs on every event, does not retry.
set -euo pipefail

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
fail() { echo "::error::ci-xcodebuild.sh: $*"; exit 1; }

# The stub answers -help with Xcode 27's spelling of -collect-test-diagnostics
# and records every other call's arguments, one per line.
mkdir "$work/bin"
cat >"$work/bin/xcodebuild" <<'STUB'
#!/usr/bin/env bash
if [[ "${1:-}" == "-help" ]]; then
  echo "    -collect-test-diagnostics on-failure|never"
  exit 0
fi
printf '%s\n' "$@" >"$XCODEBUILD_ARGS"
STUB
chmod +x "$work/bin/xcodebuild"

# Runs the wrapper with the stub first on PATH and prints the arguments
# xcodebuild received on one line.
wrapper() {
  PATH="$work/bin:$PATH" XCODEBUILD_ARGS="$work/args" CI_XCODEBUILD_PGID_FILE="$work/pgids" \
    bash "$repo/levitate/ios/scripts/ci-xcodebuild.sh" "$@" >/dev/null || fail "exited $? for: $*"
  tr '\n' ' ' <"$work/args"
}

# The UI test step: retry arguments passed through, in order, with the defaults.
got=$(wrapper test -scheme "Levitate (Staging)" -destination "platform=iOS Simulator,id=X" \
  -retry-tests-on-failure -test-iterations 2 CODE_SIGNING_ALLOWED=NO)
[[ "$got" == *" -retry-tests-on-failure -test-iterations 2 "* ]] || fail "did not pass the retry arguments through: $got"
[[ "$got" == *" -collect-test-diagnostics never "* ]] || fail "dropped -collect-test-diagnostics never: $got"
[[ "$got" == *" ONLY_ACTIVE_ARCH=YES "* ]] || fail "dropped ONLY_ACTIVE_ARCH=YES: $got"
[[ "$(grep -c -- '^2$' "$work/args")" == 1 ]] || fail "passed the iteration count more than once: $got"

# Without them the wrapper adds no retry of its own.
got=$(wrapper test -scheme Levitate -destination "platform=iOS Simulator,id=X" -only-testing LevitateTests)
[[ "$got" != *retry* && "$got" != *-test-iterations* ]] || fail "added retry arguments nobody passed: $got"

# The workflow: each UI step retries once and runs only UI tests; the unit
# test step runs on every event and does not retry.
step() {
  awk -v name="$1" '
    /^      - name: / { inside = ($0 == "      - name: " name) }
    inside' "$repo/.github/workflows/ios-tests.yml"
}
for name in "Run tests (Staging scheme)" "Run tests (iPhone 13)" "Run layout tests (iPhone 13)"; do
  ui=$(step "$name")
  [[ -n "$ui" ]] || fail "ios-tests.yml has no '$name' step"
  grep -q -- '-retry-tests-on-failure' <<<"$ui" || fail "'$name' does not pass -retry-tests-on-failure"
  grep -q -- '-test-iterations 2' <<<"$ui" || fail "'$name' does not pass -test-iterations 2"
done
# The Levitate scheme runs the unit tests too, so its UI step must narrow to them.
grep -q -- '-only-testing "LevitateUITests"' <<<"$(step "Run tests (iPhone 13)")" \
  || fail "'Run tests' does not pass -only-testing LevitateUITests, so it retries unit tests"
unit=$(step "Run unit tests")
[[ -n "$unit" ]] || fail "ios-tests.yml has no 'Run unit tests' step"
if grep -q '^        if:' <<<"$unit"; then
  fail "the unit test step does not run on every event"
fi
if grep -q -- '-retry-tests-on-failure\|-test-iterations' <<<"$unit"; then
  fail "the unit test step retries failed tests"
fi

echo "ci-xcodebuild.sh: all cases passed"
