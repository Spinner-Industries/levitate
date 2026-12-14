#!/usr/bin/env bash
# Print the identifier of the newest installed iOS simulator runtime.
#
# CI must not pin a runtime version. The app target builds with
# SWIFT_APPROACHABLE_CONCURRENCY=YES, which gives every @MainActor class an
# isolated deinit (a swift_task_deinitOnExecutor call). Running that build on a
# simulator runtime older than the Xcode SDK it was compiled against aborts with
#
#   malloc: *** error for object 0x...: pointer being freed was not allocated
#
# the moment any @MainActor object deallocates — which reads as an unrelated
# unit-test failure. Resolving the runtime instead of pinning it keeps the
# simulator in step with whatever Xcode the runner has.
set -eo pipefail

xcrun simctl list runtimes --json | python3 -c '
import json, sys
runtimes = [r for r in json.load(sys.stdin)["runtimes"]
            if r.get("isAvailable")
            and r["identifier"].startswith("com.apple.CoreSimulator.SimRuntime.iOS-")]
if not runtimes:
    sys.exit("No available iOS simulator runtime installed")
runtimes.sort(key=lambda r: [int(p) for p in r["version"].split(".")])
print(runtimes[-1]["identifier"])
'
