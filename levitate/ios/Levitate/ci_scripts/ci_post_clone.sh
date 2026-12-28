#!/usr/bin/env bash
# Xcode Cloud runs this after cloning. A build of the public tree has
# no Owner.xcconfig, so it would build against Hosts.xcconfig's local-stack
# defaults. The workflow's environment carries the deployment's hosts instead,
# and this writes them to the Owner.xcconfig that Hosts.xcconfig includes. It
# names no value of its own. A key Hosts.xcconfig gains belongs here too: the
# test (.github/scripts/test-ios-ci-post-clone.sh) fails until it is.
# (EXTENSION_PROVIDER, empty there, is not: it names a class in the fork's own
# tree, which sets it in an Owner.xcconfig it commits.)
set -euo pipefail

owner="$(cd "$(dirname "$0")/.." && pwd)/Levitate/Configurations/Owner.xcconfig"
if [ -f "$owner" ]; then
  echo "Owner.xcconfig is in the tree; leaving it as it is."
  exit 0
fi

# Needed together. The previous hosts (the names a deployment used before its
# current ones) are optional: unset, they repeat the current hosts, as
# Hosts.xcconfig's own defaults do.
names="LEVITATE_PRODUCTION_WEB_HOST LEVITATE_STAGING_WEB_HOST LEVITATE_DEVELOPMENT_TEAM"
present=0
missing=""
for name in $names; do
  if [ -n "${!name:-}" ]; then
    present=$((present + 1))
  else
    missing="$missing $name"
  fi
done

# The app's identity: each optional on its own, with or without the hosts, and
# left to Hosts.xcconfig's default when unset.
identity=""
for key in APP_BUNDLE_ID APP_DISPLAY_NAME APP_ICON_NAME; do
  name="LEVITATE_$key"
  if [ -n "${!name:-}" ]; then
    identity="$identity$key = ${!name}"$'\n'
  fi
done

if [ "$present" -eq 0 ] && [ -z "$identity" ]; then
  echo "No LEVITATE_* values set; building with Hosts.xcconfig's defaults."
  exit 0
fi
if [ "$present" -gt 0 ] && [ -n "$missing" ]; then
  echo "error: the workflow sets some LEVITATE_* values but not:$missing" >&2
  exit 1
fi

cat >"$owner" <<XCCONFIG
// Written by ci_scripts/ci_post_clone.sh from the Xcode Cloud workflow's
// environment.
XCCONFIG
printf '%s' "$identity" >>"$owner"
if [ "$present" -gt 0 ]; then
  # xcconfig treats // as a comment; the empty $() keeps the URL whole.
  cat >>"$owner" <<XCCONFIG
PRODUCTION_WEB_HOST = $LEVITATE_PRODUCTION_WEB_HOST
STAGING_WEB_HOST = $LEVITATE_STAGING_WEB_HOST
PRODUCTION_PREVIOUS_WEB_HOST = ${LEVITATE_PRODUCTION_PREVIOUS_WEB_HOST:-$LEVITATE_PRODUCTION_WEB_HOST}
STAGING_PREVIOUS_WEB_HOST = ${LEVITATE_STAGING_PREVIOUS_WEB_HOST:-$LEVITATE_STAGING_WEB_HOST}
API_BASE_URL = https:/\$()/\$(WEB_HOST)/levitate/v1
DEVELOPMENT_TEAM = $LEVITATE_DEVELOPMENT_TEAM
XCCONFIG
fi
echo "Wrote Owner.xcconfig from the workflow's LEVITATE_* values."
