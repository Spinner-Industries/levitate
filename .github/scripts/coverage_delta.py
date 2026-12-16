#!/usr/bin/env python3
"""
coverage_delta.py — fail CI when a PR introduces an untested package.

Usage:
  python3 coverage_delta.py <test-output-file> [--base <ref>] [--min <pct>]

Rules:
  - NEW package (directory not present on base branch): coverage must be > 0%.
  - CHANGED package (existing directory modified): coverage must be >= --min (default 60%).
    Set env COVERAGE_STRICT=0 to downgrade changed-package failures to warnings.

Reads per-package coverage from the stdout of `go test -cover ./...`, which
emits lines like:
  ok   github.com/Spinner-Industries/levitate/levitate/api/internal/handlers   coverage: 45.2% of statements
  ?    github.com/Spinner-Industries/levitate/levitate/api/internal/db         [no test files]
"""
import sys
import os
import re
import subprocess
import argparse


def run(cmd):
    return subprocess.run(cmd, capture_output=True, text=True)


def changed_dirs(base):
    r = run(["git", "diff", "--name-only", "--diff-filter=ACMR", f"{base}...HEAD"])
    files = [
        f for f in r.stdout.splitlines()
        if f.endswith(".go") and not f.endswith("_test.go")
    ]
    return sorted({os.path.dirname(f) for f in files if os.path.dirname(f)})


def is_new_dir(d, base):
    r = run(["git", "ls-tree", base, "--", d])
    return not r.stdout.strip()


def resolve_pkg(d):
    r = run(["go", "list", f"./{d}"])
    return r.stdout.strip() if r.returncode == 0 else ""


def parse_coverage(path):
    """Return {import_path: pct} for packages that have test files."""
    cov = {}
    with open(path) as f:
        for line in f:
            # go test puts the elapsed time (or "(cached)") between the package and its coverage.
            m = re.match(r"^ok\s+(\S+)\s+(?:\S+\s+)?coverage:\s+([\d.]+)%", line)
            if m:
                cov[m.group(1)] = float(m.group(2))
    return cov


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("test_output", help="File containing go test -cover output")
    ap.add_argument("--base", default="origin/main", help="Base ref to compare against")
    ap.add_argument("--min", type=float, default=60.0, help="Min coverage %% for changed packages")
    args = ap.parse_args()

    # COVERAGE_STRICT=0 → warn on changed-package threshold, still fail on new packages at 0%.
    strict = os.environ.get("COVERAGE_STRICT", "1") != "0"

    run(["git", "fetch", "origin", "main", "--quiet"])

    dirs = changed_dirs(args.base)
    if not dirs:
        print("No Go source files changed — skipping delta check.")
        return

    coverage = parse_coverage(args.test_output)
    failed = False
    rows = []

    for d in dirs:
        pkg = resolve_pkg(d)
        if not pkg:
            continue
        new = is_new_dir(d, args.base)
        pct = coverage.get(pkg)

        if new:
            if pct is None or pct == 0.0:
                rows.append((pkg, "0.0%", "FAIL  new package must have tests"))
                failed = True
            else:
                rows.append((pkg, f"{pct:.1f}%", "ok    new"))
        else:
            if pct is None:
                rows.append((pkg, "n/a", "—     no test files"))
            elif pct < args.min:
                label = f"FAIL  below {args.min:.0f}% threshold" if strict else f"WARN  below {args.min:.0f}% (set COVERAGE_STRICT=1 to enforce)"
                rows.append((pkg, f"{pct:.1f}%", label))
                if strict:
                    failed = True
            else:
                rows.append((pkg, f"{pct:.1f}%", "ok"))

    if rows:
        width = max(len(r[0]) for r in rows)
        print(f"\n{'Package':<{width}}  {'Coverage':>9}  Status")
        print("-" * (width + 30))
        for pkg, pct, status in rows:
            print(f"{pkg:<{width}}  {pct:>9}  {status}")
        print()

    if failed:
        print("Coverage delta check failed.")
        sys.exit(1)

    mode = "strict" if strict else f"non-strict (threshold {args.min:.0f}% not enforced)"
    print(f"Coverage delta check passed [{mode}].")


main()
