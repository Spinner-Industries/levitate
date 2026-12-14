#!/usr/bin/env bash
#
# Run xcodebuild inside its own process group and guarantee its entire tree
# (xcodebuild, swift-frontend, xctest, lldb-rpc-server, debugserver, …) is killed
# when this wrapper exits — including on GitHub job cancellation — WITHOUT the
# blunt `pkill -f xcodebuild` the workflow used to run, which also killed an
# interactive Xcode session on this shared self-hosted-runner Mac (the "LLDB RPC
# server … signal 9" the developer was seeing).
#
# Usage:
#   ci-xcodebuild.sh <xcodebuild args…>   run xcodebuild; kill its tree on exit
#   ci-xcodebuild.sh --reap               kill leftover groups from prior runs
#
# How it works: `set -m` (job control) makes the backgrounded xcodebuild the
# leader of a new process group (PGID == its PID). `kill -9 -<PGID>` then targets
# only that tree — never the runner's other processes. Each run's PGID is
# recorded so a *later* run can reap it if this process is SIGKILLed (e.g. OOM)
# before the trap can fire.
#
# Assumes one runner per host (a single shared PGID file). With multiple runners
# on one machine, set CI_XCODEBUILD_PGID_FILE to a per-runner path.
set -uo pipefail

PGID_FILE="${CI_XCODEBUILD_PGID_FILE:-/tmp/levitate-ci-xcodebuild-pgids}"
# Command markers that identify an xcodebuild tree — used to avoid killing an
# unrelated process should the OS have recycled a recorded PGID.
MARKERS='xcodebuild|xctest|lldb-rpc-server|debugserver|swift-frontend'

reap() {
  [[ -f "$PGID_FILE" ]] || return 0
  while read -r pgid; do
    [[ "$pgid" =~ ^[0-9]+$ ]] || continue
    if pgrep -g "$pgid" -f "$MARKERS" >/dev/null 2>&1; then
      echo "ci-xcodebuild: reaping orphaned process group $pgid"
      kill -9 -"$pgid" 2>/dev/null || true
    fi
  done < "$PGID_FILE"
  rm -f "$PGID_FILE"
}

if [[ "${1:-}" == "--reap" ]]; then
  reap
  exit 0
fi

# The runner is a laptop, and a sleeping laptop stops heartbeating to GitHub.
# Actions then fails the job after ~10 minutes while xcodebuild plods on in the
# background — so the job lands as a `failure` with no failed step and nothing in
# its log but "The operation was canceled.". That reads to every consumer as a
# test failure whose logs are unreadable (see agents_common.github.is_runner_
# casualty, which exists to recognise the wreckage after the fact). Hold a power
# assertion for exactly as long as a build or test runs so the machine cannot
# sleep mid-job; `-w $$` releases it the moment this wrapper exits, so the laptop
# sleeps normally between runs.
#
# Started before `set -m` on purpose: that keeps caffeinate in *our* process
# group rather than xcodebuild's, so the `kill -9 -$pgid` tree-kill below can
# never take the wakelock down while the build is still running.
caffeinate_pid=""
if command -v caffeinate >/dev/null 2>&1; then
  caffeinate -dims -w "$$" &
  caffeinate_pid=$!
fi

# Two defaults every CI invocation wants, added here rather than in each
# workflow step so the steps stay plain xcodebuild calls:
#
# * `-collect-test-diagnostics never` on `test` runs. After the last test has
#   passed, xcodebuild asks the simulator for its diagnostics (system logs,
#   crash reports) and on this Mac that request never answers: every test
#   step sat idle for exactly 600 s and then logged "Failure collecting
#   diagnostics from simulator: Timed out after 600.0 seconds" — ten minutes
#   per pass, twenty per PR, with nothing to show for it (2026-11-02, run
#   41465307116). The value is read from this Xcode's `-help`: Xcode 27 takes
#   `on-failure|never` (anything else, such as `off`, exits 64 before a test
#   runs), older Xcodes took `on|off`, and an Xcode listing neither gets no
#   flag, so a renamed option can never turn every PR red.
# * `ONLY_ACTIVE_ARCH=YES` on simulator builds and tests. Without it the
#   Debug/Staging simulator builds compile arm64 and x86_64 slices, and only
#   arm64 ever runs on this Apple Silicon runner. Archives are left alone:
#   they build for a generic iOS device.
#
# Either is skipped when the caller already passes it.
extra=()
action=""
destination=""
for ((i = 1; i <= $#; i++)); do
  arg="${!i}"
  case "$arg" in
    build|test|build-for-testing|test-without-building|archive) [[ -z "$action" ]] && action="$arg" ;;
    -destination) j=$((i + 1)); destination="${!j:-}" ;;
  esac
done
case "$action" in
  test|test-without-building)
    # The value's spelling has changed between Xcode releases: 15 and 16 took
    # on|off, Xcode 27 takes on-failure|never ("option -collect-test-diagnostics
    # requires one of two values: on-failure or never", run 41507754308). Read
    # the accepted values from this Xcode's -help and use the one that means
    # "don't collect"; an Xcode that lists neither gets no flag at all.
    # grep reads all of -help rather than -q: with pipefail, a -q exit on the
    # first match can SIGPIPE xcodebuild and fail the pipeline.
    if [[ " $* " != *" -collect-test-diagnostics "* ]]; then
      help_line=$(xcodebuild -help 2>&1 | grep -- '-collect-test-diagnostics' | head -1 || true)
      if [[ "$help_line" == *never* ]]; then
        extra+=(-collect-test-diagnostics never)
      elif [[ "$help_line" == *off* ]]; then
        extra+=(-collect-test-diagnostics off)
      fi
    fi
    ;;
esac
if [[ "$destination" == *"iOS Simulator"* && " $* " != *" ONLY_ACTIVE_ARCH="* ]]; then
  extra+=(ONLY_ACTIVE_ARCH=YES)
fi
if (( ${#extra[@]} )); then
  echo "ci-xcodebuild: adding ${extra[*]}"
fi

# ${extra[@]+"${extra[@]}"}: the Mac's /bin/bash is 3.2, where expanding an
# empty array under `set -u` is fatal ("extra[@]: unbound variable"); this
# form expands to nothing when the array is empty on every bash version.
set -m
xcodebuild "$@" ${extra[@]+"${extra[@]}"} &
pgid=$!
set +m
echo "$pgid" >> "$PGID_FILE"

cleanup() {
  kill -9 -"$pgid" 2>/dev/null || true
  if [[ -n "$caffeinate_pid" ]]; then
    kill "$caffeinate_pid" 2>/dev/null || true
  fi
  # Drop our line from the reap file (best-effort).
  if [[ -f "$PGID_FILE" ]]; then
    grep -vxF "$pgid" "$PGID_FILE" > "$PGID_FILE.tmp" 2>/dev/null || true
    mv -f "$PGID_FILE.tmp" "$PGID_FILE" 2>/dev/null || true
  fi
}
trap cleanup EXIT INT TERM

wait "$pgid"
status=$?
exit "$status"
