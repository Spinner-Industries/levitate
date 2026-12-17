#!/usr/bin/env python3
"""
xcresult-retried-tests.py — name the tests that passed only on a retry.

Usage:
  xcrun xcresulttool get test-results tests --path <bundle> --compact \
    | python3 xcresult-retried-tests.py

With `-retry-tests-on-failure -test-iterations 2`, xcodebuild runs a failed
test again and passes the run if the second try passes. The result bundle
keeps each try as a "Repetition" node under its "Test Case" (under a "Device"
node too when there is more than one destination). A test with a failed and a
passed repetition flaked; this prints its identifier, one per line, so the job
summary can list it instead of the retry hiding it.
"""
import json
import sys


def repetitions(node):
    for child in node.get("children", []):
        if child.get("nodeType") == "Repetition":
            yield child
        else:
            yield from repetitions(child)


def retried(node):
    if node.get("nodeType") == "Test Case":
        results = {r.get("result") for r in repetitions(node)}
        if "Failed" in results and "Passed" in results:
            yield node.get("nodeIdentifier") or node.get("name", "?")
        return
    for child in node.get("children", []):
        yield from retried(child)


def main():
    for root in json.load(sys.stdin).get("testNodes", []):
        for name in retried(root):
            print(name)


if __name__ == "__main__":
    main()
