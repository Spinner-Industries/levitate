# CLAUDE.md / AGENTS.md

Project standards for every contributor and agent working in this repository,
whichever tool is driving it. **`AGENTS.md` is a symlink to this file**: Claude
Code loads `CLAUDE.md` and Codex looks for `AGENTS.md`, so one file under two
names keeps them from drifting. Edit `CLAUDE.md`; never replace the symlink
with a second real file.

## Feature workflow

For every feature, create a new branch from the latest `main`, commit the
implementation, push the branch, and open a pull request. Do not leave
completed feature work only in the local working tree.

## Pull request descriptions

When you open a pull request, always fill the standard sections so the change
carries **recoverable context**: reviewers, human or agent, rely on it, and a
later fix re-grounds from it rather than re-deriving the design.

- **## Summary** — what changed and why (one paragraph).
- **## Closes** — `Closes #<issue>` for every issue this PR finishes, and
  `Part of #<issue>` for one it only contributes to.
- **## Approach** — key design decisions, trade-offs, and non-obvious choices.
  This is the load-bearing section. Don't skip it, even for small PRs.
- **## Test plan** — what's covered and how to verify; what CI should show green.
- **## Notes for review** — known gaps / deferrals / uncertainty (optional).

`.github/pull_request_template.md` pre-fills these.

## API reference

`levitate/api/openapi.yaml` describes every route the API serves. A pull
request that adds, removes or changes a route — its method, path, auth,
parameters, request body or responses — updates `openapi.yaml` in the same
change. `TestOpenAPIMatchesRouter` (`levitate/api/cmd/server/openapi_test.go`)
builds the server's router and fails when a route is missing from the spec,
the spec lists one the router lacks, or an operation's security differs from
the route's middleware; it cannot see schemas, so keep those right by hand.
See `docs/api.md`.

## Migrations

All **new** migrations use a 14-digit UTC timestamp prefix (`YYYYMMDDHHMMSS`),
which goose treats as the migration version number. Parallel branches creating
migrations at different seconds can never collide; sequential integers would.

**Never** renumber or reuse existing integer-prefixed migrations — prod has
already recorded their version numbers in `goose_db_version`. Renaming would
cause goose to re-run or skip them.

### Creating a new migration

Run from the **repository root**:

```sh
levitate/scripts/new-migration.sh <name> [dir]
```

- `name` — snake_case description, e.g. `add_user_streak`
- `dir`  — one of (defaults to `levitate/api/internal/migrations`):
  - `levitate/api/internal/migrations`
  - `auth-kit/migrations`

The script writes `<dir>/YYYYMMDDHHMMSS_<name>.sql` with the standard
`-- +goose Up` / `-- +goose Down` stubs.

### Migration rules

1. **Timestamp prefix** — use the script; never hand-pick a version number.
2. **No renumbering** — an existing file's version and schema statements are
   frozen. Its data statements are not: goose never re-reads a migration it
   has applied, so removing an `INSERT` or `UPDATE` changes nothing for a
   database that ran it. That is how the catalog data left these files.
3. **Out-of-order safe** — goose runs with `allowMissing`, so a lower-timestamp
   migration merged after a higher one is still applied (not skipped).
4. **Idempotent** — every `Up` block must be safe to apply more than once.
   Use the guarded forms:
   - `CREATE TABLE IF NOT EXISTS`
   - `ADD COLUMN IF NOT EXISTS`
   - `CREATE [UNIQUE] INDEX IF NOT EXISTS`
   - `INSERT … ON CONFLICT DO NOTHING`
   - `DROP …` statements already use `IF EXISTS` by convention.

   The CI check (`idempotent-up` job) flags bare `CREATE TABLE`, `ADD COLUMN`,
   and `CREATE INDEX` in any migration file added by a PR.  To suppress the
   check for a line with a legitimate exception, append:
   ```sql
   CREATE TABLE legacy_compat (...); -- idempotency-check: ignore
   ```

5. **Schema, not data** — a migration carries schema and only the lookup rows
   the code cannot run without (an enum-like list the API reads). Data for
   development and tests goes in `levitate/api/internal/testset/testset.sql`,
   which the API tests load, and which
   `MIGRATION_DATABASE_URL=<url> go run ./cmd/load-testset` (from
   `levitate/api`) loads into any database after migrating it.

The first four rules are enforced by the GitHub Action (`.github/workflows/migration-versions.yml`)
and by `TestUniqueVersionNumbers` / `TestOutOfOrderMigration` in
`levitate/api/internal/migrations/migrations_test.go`.
