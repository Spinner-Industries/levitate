# Contributing to Levitate Gym

Thank you for helping. This guide covers setting up, running the tests and
opening a pull request. The project's standards, the ones every contributor
follows whether a person or a coding agent is at the keyboard, are in
[`CLAUDE.md`](CLAUDE.md) (also readable as `AGENTS.md`).

Everyone taking part follows the [code of conduct](CODE_OF_CONDUCT.md).
Security problems go through [`SECURITY.md`](SECURITY.md), never a public
issue.

## Before you start

- **Small fixes** (a bug, a typo, a missing test): open the pull request
  directly.
- **Anything larger** (a new feature, a new screen, a schema change): open an
  issue first, so we can agree on the approach before you spend time on it.

Issues and pull requests use the templates in `.github/`. Fill in every
section.

## Set up

| To work on | You need |
| --- | --- |
| Anything | Git, and Docker with Compose 2.23 or later for the local stack |
| The API (`levitate/api`, `auth-kit`) | Go 1.26 |
| The web app (`levitate/web`) | Node.js 24 |
| The iOS app (`levitate/ios`, `auth-kit-swift`) | A Mac with a current Xcode |

Start the local stack (Postgres, the API with a test set, and the web app):

```sh
cd levitate/api
docker compose up --build
```

[`docs/local-stack.md`](docs/local-stack.md) explains what it runs, how to
sign in, how to run the web app with hot reload against it, and how to point
the iOS app at it from Xcode and the simulator.

## Run the tests

CI runs the same commands on every pull request, so run the ones for the parts
you changed before you push.

### API and auth-kit

The integration tests need a Postgres database of their own: they empty the
tables they use. Make one beside the local stack's:

```sh
cd levitate/api
docker compose up -d db
docker compose exec db createdb -U app levitate_test
```

Then, for the API:

```sh
cd levitate/api
export DATABASE_URL='postgres://app:secret@localhost:5433/levitate_test?sslmode=disable'
go build ./...
go vet ./...
go test -count=1 -p 1 ./...
```

and the same three commands from `auth-kit/`. `-p 1` runs one package at a
time, because the packages share the database. Without `DATABASE_URL` the
integration tests skip, and only the unit tests run.

A change to a route (adding, removing or re-guarding one, or changing what
it reads or returns) updates [`levitate/api/openapi.yaml`](levitate/api/openapi.yaml)
in the same pull request; `TestOpenAPIMatchesRouter` fails when the routes
and the spec disagree. [`docs/api.md`](docs/api.md) has the details.

A schema change needs a migration. Create it with
`levitate/scripts/new-migration.sh` and follow the rules in
[`CLAUDE.md`](CLAUDE.md) → *Migrations*: timestamped versions, guarded
idempotent statements, and schema rather than data.

### Web app

```sh
cd levitate/web
npm ci
npm run lint
npm test
npm run build
```

### iOS app

Open `levitate/ios/Levitate/Levitate.xcodeproj`, choose the **Levitate**
scheme and an iOS simulator, and run the tests (⌘U). From the command line,
with a simulator name from `xcrun simctl list devices`:

```sh
xcodebuild test \
  -project levitate/ios/Levitate/Levitate.xcodeproj \
  -scheme Levitate \
  -destination 'platform=iOS Simulator,name=iPhone 17' \
  -only-testing LevitateTests \
  CODE_SIGNING_ALLOWED=NO
```

The app has to work well on a smaller phone too. For a change to a screen, also
look at it on an iPhone 13 simulator (`name=iPhone 13`); CI runs the layout UI
tests there on every pull request that touches the iOS app.

## Sign off every commit

Every commit carries a `Signed-off-by` line with your name and email:

```
Signed-off-by: Your Name <you@example.com>
```

It certifies the [Developer Certificate of Origin](https://developercertificate.org/):
that you wrote the change, or otherwise have the right to submit it under the
project's licences. `git commit -s` adds the line for you, and the **DCO** check fails a
pull request with a commit that lacks it. To add it to commits you have
already made on your branch:

```sh
git rebase --signoff main
```

There is no contributor licence agreement. Your contribution stays yours, and
is accepted under the licence of the directory it changes: AGPL-3.0 for the
server, Apache-2.0 for the apps. [`LICENSE.md`](LICENSE.md) has the map.

## Open a pull request

1. Fork the repository and branch from the latest `main`.
2. Make the change, with tests for any behaviour you add or fix.
3. Run the tests above for the parts you touched.
4. Push, and open the pull request against `main`. The template asks for the
   sections [`CLAUDE.md`](CLAUDE.md) → *Pull request descriptions* requires:
   **Summary**, **Closes**, **Approach**, **Test plan** and, optionally,
   **Notes for review**. *Approach* matters most: it is what a reviewer, and a
   later fix, works from.
5. Keep the checks green and answer review comments. A maintainer merges once
   the pull request is approved.

Keep each pull request to one change. Two unrelated fixes are two pull
requests.

## The name and icon

The name "Levitate", the app icon and the Levitate mark are not licensed. A
fork that ships the app must use its own name and icon, in the app and in any
store listing or website.
