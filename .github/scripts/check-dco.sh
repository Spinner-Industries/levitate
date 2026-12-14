#!/usr/bin/env bash
# Developer Certificate of Origin (https://developercertificate.org/): every
# commit in BASE..HEAD, merge commits aside, carries a Signed-off-by line for
# its own author's email. Run by dco.yml; self-tested by test-check-dco.sh.
#
# Usage: check-dco.sh BASE HEAD
set -euo pipefail
base=$1
head=$2
status=0
for sha in $(git rev-list --no-merges "$base..$head"); do
  email=$(git log -1 --format=%ae "$sha")
  if ! git log -1 --format='%(trailers:key=Signed-off-by,valueonly)' "$sha" \
      | grep -iqF "<$email>"; then
    echo "::error::$(git log -1 --format='%h %s' "$sha"): no Signed-off-by line for its author <$email>"
    status=1
  fi
done
if [ "$status" -ne 0 ]; then
  echo "Sign off every commit (git commit -s). To add the line to the commits"
  echo "already on your branch: git rebase --signoff <base branch>, then force-push."
  echo "See CONTRIBUTING.md."
else
  echo "Every commit is signed off."
fi
exit $status
