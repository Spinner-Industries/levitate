#!/usr/bin/env bash
# Tests .github/scripts/xcresult-retried-tests.py against a saved
# `xcresulttool get test-results tests` tree: it names each test that failed
# and then passed on its retry, and no test that passed first time or failed
# both times; a run with no retries names none.
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
fail() { echo "::error::xcresult-retried-tests.py: $*"; exit 1; }

got=$(python3 "$here/xcresult-retried-tests.py" <"$here/fixtures/xcresult-tests-retried.json")
want='TogetherUITests/testHostLobbyShowsTheCodeAndAJoinedPartner()
WorkoutModeUITests/testLogSet()'
[[ "$got" == "$want" ]] || fail "named
$got
expected
$want"

got=$(echo '{"testNodes": [{"nodeType": "Test Case", "nodeIdentifier": "A/testB()", "result": "Passed"}]}' \
  | python3 "$here/xcresult-retried-tests.py")
[[ -z "$got" ]] || fail "named '$got' in a run with no retries"

echo "xcresult-retried-tests.py: all cases passed"
