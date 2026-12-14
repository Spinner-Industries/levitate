#!/usr/bin/env bash
# Every action must be pinned to a full commit SHA, GitHub's own (actions/*,
# github/*) included: a tag can be moved to new code, and appleboy/ssh-action
# receives the deploy host's SSH key. Local actions (./…) are exempt.
#
# Scans workflows and composite actions, in both .yml and .yaml. Pass files as
# arguments to check those instead (the self-test does).
set -euo pipefail
shopt -s nullglob globstar

if [ "$#" -gt 0 ]; then
  files=("$@")
else
  files=(.github/workflows/*.yml .github/workflows/*.yaml \
    .github/actions/**/*.yml .github/actions/**/*.yaml)
fi

unpinned=$(grep -nHE '^\s*-?\s*uses:\s*[^ ./]' "${files[@]}" \
  | grep -vE 'uses:\s*[^ @]+@[0-9a-f]{40}(\s|$)' || true)

if [ -n "$unpinned" ]; then
  echo 'actions not pinned to a 40-character commit SHA:' >&2
  echo "$unpinned" >&2
  exit 1
fi
