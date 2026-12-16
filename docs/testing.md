# Testing

How to run each suite is in [`CONTRIBUTING.md`](../CONTRIBUTING.md) → *Run the
tests*. This page says what each suite covers and when CI runs it.

## What CI runs

| Workflow | Runs on | What it does |
| --- | --- | --- |
| `ci-gate.yml` | Every pull request to `main` and `release/**` | Calls `api-ci.yml`, `web-ci.yml` and `ios-tests.yml` for the areas the pull request touches (the path lists are in `.github/scripts/ci-areas.js`); its `ci gate` check passes only when each passed or was skipped because its area is untouched |
| `api-ci.yml` | Pull requests touching `levitate/api`, `auth-kit` or `go.work*`, through `ci-gate.yml` | `go build`, `go vet` and `go test -race` for both modules, against a Postgres service |
| `api-smoke.yml` | API pull requests labelled `dependency:major` | The endpoint smoke tests in `levitate/api/internal/smoke` |
| `migration-versions.yml` | Pull requests and pushes to `main` that touch migrations | Timestamped, unique, idempotent migrations (see `CLAUDE.md` → *Migrations*) |
| `web-ci.yml` | Pull requests touching `levitate/web`, through `ci-gate.yml` | `npm run lint`, `npm test` and `npm run build` |
| `local-stack.yml` | Pull requests touching the API, web app, auth-kit or `docs/local-stack.md` | Starts the [local stack](local-stack.md) and smokes both apps |
| `ios-tests.yml` | Pull requests touching `levitate/ios` or `auth-kit-swift`, through `ci-gate.yml`; pushes to `release/**`; nightly | Pull requests run the unit tests and a smoke pass of the UI tests; the nightly run is the full UI suite and the performance tests |

## The API

The Go tests in `levitate/api` and `auth-kit` are mostly integration tests:
each builds the real handlers over a real database (`internal/testutil`) and
skips when `DATABASE_URL` is unset. They empty the tables they use, so give
them a database of their own, and run packages one at a time (`-p 1`).

`cmd/server`'s `TestOpenAPIMatchesRouter` needs no database. It builds the
router the server runs and fails when it and
[`openapi.yaml`](../levitate/api/openapi.yaml) disagree (see
[api.md](api.md)).

## The iOS app

- `LevitateTests`: unit tests.
- `LevitateUITests`: UI tests that launch the app with `--ui-testing`.
  Unless `RUN_FULL_SUITE=1`, the slower tests skip themselves; CI's nightly
  run sets it.
- `LevitateUITests/LevitatePerformanceTests`: four tests that measure memory
  and CPU with `measure(metrics:)`: loading the Library tab, opening and
  leaving a workout session, scrolling the exercise picker, and scrolling the
  workout history. They run nightly and on a manual run with
  `full_suite=true`, never on pull requests.

### Performance baselines

`measure(metrics:)` compares each run against the baseline in
`levitate/ios/Levitate/LevitateUITests/LevitateUITests.xcbaseline`. That
bundle has no recorded values, so the performance tests record measurements
but cannot fail on a regression. To make them a gate, record a baseline on the
same Xcode version and simulator model that CI uses (`ios-tests.yml` names
both):

1. Run `LevitatePerformanceTests` in Xcode (Test navigator, ⌘6, right-click
   the class, *Run*).
2. In the Report navigator (⌘9), open each of the four results and choose
   **Set Baseline**.
3. Run the tests again to check they pass against it, and commit the changed
   files in `LevitateUITests.xcbaseline`.

A baseline holds only for the hardware, OS and Xcode that recorded it; record
it again when CI moves to a new Xcode, macOS or simulator model.
