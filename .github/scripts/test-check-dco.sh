#!/usr/bin/env bash
# Self-test for check-dco.sh, against a scratch repository: a signed-off
# commit passes, an unsigned one or one signed off by someone else fails, and
# a merge commit is not checked.
set -euo pipefail
checker="$(cd "$(dirname "$0")" && pwd)/check-dco.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
git init -q -b main
export GIT_AUTHOR_NAME=Ada GIT_AUTHOR_EMAIL=ada@example.com
export GIT_COMMITTER_NAME=Ada GIT_COMMITTER_EMAIL=ada@example.com
git commit -q --allow-empty -m base
base=$(git rev-parse HEAD)

fail() { echo "::error::Self-test failed: $1"; exit 1; }

git commit -q --allow-empty -s -m signed
bash "$checker" "$base" HEAD >/dev/null || fail "a signed-off commit was rejected"

git checkout -q -b side "$base"
git commit -q --allow-empty -s -m "signed on a branch"
git checkout -q main
git merge -q --no-ff --no-edit side
bash "$checker" "$base" HEAD >/dev/null || fail "a merge commit was checked"

git commit -q --allow-empty -m "someone else signed" -m "Signed-off-by: Bob <bob@example.com>"
if bash "$checker" "$base" HEAD >/dev/null; then
  fail "a sign-off by someone other than the author was accepted"
fi
git reset -q --hard HEAD~1

git commit -q --allow-empty -m unsigned
if bash "$checker" "$base" HEAD >/dev/null; then
  fail "an unsigned commit was accepted"
fi

echo "Self-test passed"
