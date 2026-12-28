# Levitate Gym

A strength-training app for iPhone and the web. Plan workouts and programs,
log every set, follow progressions that adjust as you get stronger, and look
up exercises in a community-edited encyclopedia.

**The app is free, with no purchases.** Every feature in it is available to
everyone, and all of its code is here: the iOS app, the web app and the API
they share. You can run the whole thing on your own machine, change it, and
host your own.

## What is here

| Path | What it is |
| --- | --- |
| [`levitate/ios/`](levitate/ios/) | The iOS app: SwiftUI, Sign in with Apple |
| [`levitate/web/`](levitate/web/) | The web app: Next.js, the exercise encyclopedia and your account |
| [`levitate/api/`](levitate/api/) | The API both apps use: Go, Chi, PostgreSQL, goose migrations |
| [`auth-kit/`](auth-kit/), [`auth-kit-swift/`](auth-kit-swift/) | Sign-in, server side (Go) and app side (Swift) |
| [`docs/`](docs/README.md) | Architecture, features, the API reference and data model, and how-tos |

The code calls the app Levitate, in its directories, bundle identifiers and
API paths. [`docs/architecture.md`](docs/architecture.md) explains how the
parts fit together, and [`docs/api.md`](docs/api.md) introduces the API
reference, [`levitate/api/openapi.yaml`](levitate/api/openapi.yaml).

## Run it

You need Docker with Compose 2.23 or later. From a clone:

```sh
cd levitate/api
docker compose up --build
```

That starts Postgres, the API on <http://localhost:8080> with a small test
set loaded, and the web app on <http://localhost:3000>. No account, secret or
key is needed: sign-in uses a local stub. To run the iOS app against it from
Xcode and the simulator, and for everything else about the local stack, see
[`docs/local-stack.md`](docs/local-stack.md).

## Contribute

Bug reports, ideas and pull requests are welcome.
[`CONTRIBUTING.md`](CONTRIBUTING.md) covers setting up, running the tests and
opening a pull request. Every commit carries a `Signed-off-by` line (the
Developer Certificate of Origin); there is no contributor licence agreement.

Everyone taking part follows the [code of conduct](CODE_OF_CONDUCT.md). To
report a security problem, don't open an issue: follow
[`SECURITY.md`](SECURITY.md).

## Licences

The server — `levitate/api` and `auth-kit` — is under the
[GNU Affero General Public License 3.0](levitate/api/LICENSE). The apps —
`levitate/ios`, `levitate/web` and `auth-kit-swift` — are under the
[Apache License 2.0](levitate/web/LICENSE). [`LICENSE.md`](LICENSE.md) says
which licence covers each directory, and [`NOTICE`](NOTICE) lists third-party
attributions.

The name "Levitate", the app icon and the Levitate mark are not licensed. A
fork must use its own name and icon; [`levitate/ios/README.md`](levitate/ios/README.md#forking-the-ios-app)
says where the iOS app takes them from.
