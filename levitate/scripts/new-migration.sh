#!/usr/bin/env bash
# new-migration.sh — creates a UTC-timestamp-prefixed goose migration file.
#
# Usage (run from repository root):
#   levitate/scripts/new-migration.sh <name> [dir]
#
# Arguments:
#   name  snake_case description, e.g. add_user_streak
#   dir   migration directory (default: levitate/api/internal/migrations)
#         Other valid values:
#           auth-kit/migrations
#           template_app/api/internal/migrations
#
# The 14-digit UTC timestamp prefix (YYYYMMDDHHMMSS) is what goose uses as
# the migration version number.  Parallel branches creating migrations at
# different seconds can never collide; sequential integers would.

set -euo pipefail

if [ $# -lt 1 ]; then
  echo "Usage: $(basename "$0") <name> [dir]" >&2
  exit 1
fi

NAME=$1
DIR=${2:-levitate/api/internal/migrations}

if [ ! -d "$DIR" ]; then
  echo "error: directory not found: $DIR" >&2
  echo "Run this script from the repository root." >&2
  exit 1
fi

TIMESTAMP=$(date -u +%Y%m%d%H%M%S)
FILE="$DIR/${TIMESTAMP}_${NAME}.sql"

cat > "$FILE" << 'GOOSE'
-- +goose Up


-- +goose Down
GOOSE

echo "Created: $FILE"
