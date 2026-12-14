#!/usr/bin/env bash
# check-migration-idempotency.sh
#
# Checks a single goose migration file's Up section for non-idempotent DDL.
# Exits 0 (pass) or 1 (violations found).
#
# Usage:
#   levitate/scripts/check-migration-idempotency.sh <file.sql>
#
# Flagged patterns (case-insensitive, Up section only):
#   CREATE TABLE          without IF NOT EXISTS
#   ADD COLUMN            without IF NOT EXISTS
#   CREATE [UNIQUE] INDEX without IF NOT EXISTS
#
# Opt-out: append  -- idempotency-check: ignore  to any line to suppress it.

set -euo pipefail

if [ $# -ne 1 ]; then
  echo "Usage: $(basename "$0") <migration.sql>" >&2
  exit 1
fi

file=$1
status=0
in_up=0
lineno=0

while IFS= read -r line; do
  lineno=$((lineno + 1))

  # Track Up / Down sections.
  case "$line" in
    *'-- +goose Up'*)   in_up=1; continue ;;
    *'-- +goose Down'*) in_up=0; continue ;;
  esac

  [ "$in_up" -eq 0 ] && continue

  # Line-level opt-out.
  case "$line" in
    *'idempotency-check: ignore'*) continue ;;
  esac

  # Skip pure comment lines (possibly indented).
  printf '%s' "$line" | grep -qE '^\s*--' && continue

  upper=$(printf '%s' "$line" | tr '[:lower:]' '[:upper:]')

  if printf '%s' "$upper" | grep -qE 'CREATE[[:space:]]+TABLE[[:space:]]' && \
     ! printf '%s' "$upper" | grep -qE 'IF[[:space:]]+NOT[[:space:]]+EXISTS'; then
    printf '::error file=%s,line=%d::Non-idempotent DDL: use CREATE TABLE IF NOT EXISTS (or annotate: -- idempotency-check: ignore)\n' \
      "$file" "$lineno"
    status=1
  fi

  if printf '%s' "$upper" | grep -qE 'ADD[[:space:]]+COLUMN[[:space:]]' && \
     ! printf '%s' "$upper" | grep -qE 'IF[[:space:]]+NOT[[:space:]]+EXISTS'; then
    printf '::error file=%s,line=%d::Non-idempotent DDL: use ADD COLUMN IF NOT EXISTS (or annotate: -- idempotency-check: ignore)\n' \
      "$file" "$lineno"
    status=1
  fi

  if printf '%s' "$upper" | grep -qE 'CREATE[[:space:]]+(UNIQUE[[:space:]]+)?INDEX[[:space:]]' && \
     ! printf '%s' "$upper" | grep -qE 'IF[[:space:]]+NOT[[:space:]]+EXISTS'; then
    printf '::error file=%s,line=%d::Non-idempotent DDL: use CREATE INDEX IF NOT EXISTS (or annotate: -- idempotency-check: ignore)\n' \
      "$file" "$lineno"
    status=1
  fi

done < "$file"

exit "$status"
