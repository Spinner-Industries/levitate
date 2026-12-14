#!/usr/bin/env bash
# Tests levitate/ios/Levitate/ci_scripts/ci_post_clone.sh (#3515) in a scratch
# copy of the project's layout: with every LEVITATE_* value set it writes
# Owner.xcconfig overriding each key Hosts.xcconfig sets, and the team; with
# none it writes nothing; with some of the required ones it fails naming the
# rest; without the optional previous hosts they repeat the current ones; and
# an Owner.xcconfig already in the tree is left alone.
set -euo pipefail

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
ios=$repo/levitate/ios/Levitate
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
fail() { echo "::error::ci_post_clone.sh: $*"; exit 1; }

mkdir -p "$work/ci_scripts" "$work/Levitate/Configurations"
cp "$ios/ci_scripts/ci_post_clone.sh" "$work/ci_scripts/"
cp "$ios/Levitate/Configurations/Hosts.xcconfig" "$work/Levitate/Configurations/"
owner=$work/Levitate/Configurations/Owner.xcconfig

[ -x "$ios/ci_scripts/ci_post_clone.sh" ] || fail "is not executable; Xcode Cloud will not run it"

# Runs the script with only the given variables in its environment.
post_clone() { env -i PATH="$PATH" HOME="$HOME" "$@" bash "$work/ci_scripts/ci_post_clone.sh"; }

required=(
  LEVITATE_PRODUCTION_WEB_HOST=app.example.com
  LEVITATE_STAGING_WEB_HOST=staging.example.com
  LEVITATE_DEVELOPMENT_TEAM=EXAMPLETEAM
)
all=(
  "${required[@]}"
  LEVITATE_PRODUCTION_PREVIOUS_WEB_HOST=old.example.com
  LEVITATE_STAGING_PREVIOUS_WEB_HOST=old-staging.example.com
)

# None set: nothing written.
post_clone >/dev/null || fail "failed with no LEVITATE_* values set"
[ ! -e "$owner" ] || fail "wrote Owner.xcconfig with no LEVITATE_* values set"

# Some set: fails, naming each missing one, and writes nothing.
if out=$(post_clone "${all[0]}" 2>&1); then
  fail "succeeded with only some LEVITATE_* values set"
fi
grep -q LEVITATE_STAGING_WEB_HOST <<<"$out" || fail "did not name the missing LEVITATE_STAGING_WEB_HOST: $out"
grep -q LEVITATE_DEVELOPMENT_TEAM <<<"$out" || fail "did not name the missing LEVITATE_DEVELOPMENT_TEAM: $out"
if grep -q LEVITATE_PRODUCTION_WEB_HOST <<<"$out"; then fail "named LEVITATE_PRODUCTION_WEB_HOST, which was set: $out"; fi
[ ! -e "$owner" ] || fail "wrote Owner.xcconfig with only some values set"

# All set: written with each value.
post_clone "${all[@]}" >/dev/null || fail "failed with every LEVITATE_* value set"
[ -f "$owner" ] || fail "wrote no Owner.xcconfig with every value set"
value() { sed -n "s/^$1 = //p" "$owner"; }
[ "$(value PRODUCTION_WEB_HOST)" = app.example.com ] || fail "PRODUCTION_WEB_HOST is '$(value PRODUCTION_WEB_HOST)'"
[ "$(value STAGING_WEB_HOST)" = staging.example.com ] || fail "STAGING_WEB_HOST is '$(value STAGING_WEB_HOST)'"
[ "$(value PRODUCTION_PREVIOUS_WEB_HOST)" = old.example.com ] || fail "PRODUCTION_PREVIOUS_WEB_HOST is '$(value PRODUCTION_PREVIOUS_WEB_HOST)'"
[ "$(value STAGING_PREVIOUS_WEB_HOST)" = old-staging.example.com ] || fail "STAGING_PREVIOUS_WEB_HOST is '$(value STAGING_PREVIOUS_WEB_HOST)'"
[ "$(value DEVELOPMENT_TEAM)" = EXAMPLETEAM ] || fail "DEVELOPMENT_TEAM is '$(value DEVELOPMENT_TEAM)'"
# shellcheck disable=SC2016 # the literal xcconfig value
[ "$(value API_BASE_URL)" = 'https:/$()/$(WEB_HOST)/levitate/v1' ] || fail "API_BASE_URL is '$(value API_BASE_URL)'"
# Every key Hosts.xcconfig gives a default is overridden.
for key in $(sed -nE 's/^([A-Z_]+) = .*/\1/p' "$work/Levitate/Configurations/Hosts.xcconfig"); do
  [ -n "$(value "$key")" ] || fail "does not set $key, which Hosts.xcconfig defaults"
done
# Settings in project.pbxproj win over the xcconfig files, so DEVELOPMENT_TEAM
# here would be ignored while the project names a team; once it names none,
# only Owner.xcconfig can.
if ! grep -q 'DEVELOPMENT_TEAM = ' "$ios/Levitate.xcodeproj/project.pbxproj"; then
  [ -n "$(value DEVELOPMENT_TEAM)" ] || fail "does not set DEVELOPMENT_TEAM, which project.pbxproj no longer sets"
fi

# No previous hosts set: they repeat the current ones.
rm -f "$owner"
post_clone "${required[@]}" >/dev/null || fail "failed without the optional previous hosts"
[ "$(value PRODUCTION_PREVIOUS_WEB_HOST)" = app.example.com ] || fail "PRODUCTION_PREVIOUS_WEB_HOST did not default to the current host: '$(value PRODUCTION_PREVIOUS_WEB_HOST)'"
[ "$(value STAGING_PREVIOUS_WEB_HOST)" = staging.example.com ] || fail "STAGING_PREVIOUS_WEB_HOST did not default to the current host: '$(value STAGING_PREVIOUS_WEB_HOST)'"

# Already in the tree: left as it is.
echo "PRODUCTION_WEB_HOST = kept.example.com" >"$owner"
post_clone "${all[@]}" >/dev/null || fail "failed with Owner.xcconfig already present"
[ "$(cat "$owner")" = "PRODUCTION_WEB_HOST = kept.example.com" ] || fail "changed an Owner.xcconfig already in the tree"

echo "ci_post_clone.sh: all cases passed"
