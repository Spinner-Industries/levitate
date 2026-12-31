# Architecture

Levitate is three programs over one API: an iOS app, a web app, and the Go
API they both call. There is no other backend, and the apps never talk to each
other directly.

```
levitate/ios  ──┐
                ├── HTTPS, bearer JWT ──►  levitate/api  ──►  PostgreSQL
levitate/web  ──┘   (/levitate/v1/…)          │
                                              └── auth-kit (Sign in with Apple, JWTs)
```

## `levitate/api`: the API

A single Go binary (`cmd/server`) built on Chi and pgx v5, over PostgreSQL 16.

- **Routes** are all registered in `newServer` in `cmd/server/main.go`, under
  `/levitate/v1` (plus `GET /levitate/health`). The complete reference is
  [`levitate/api/openapi.yaml`](../levitate/api/openapi.yaml), which a test
  keeps in step with the router; [api.md](api.md) explains how to read it.
- **Auth.** `POST /levitate/v1/auth/apple` exchanges a Sign in with Apple
  credential for a 30-day session JWT. Most routes require it as a bearer
  token, a few are public, and the admin routes also require the admin role.
  Every query is scoped to the user in the token's `sub` claim.
- **Layout.** `internal/handlers` decodes requests and writes responses;
  `internal/db` holds one store per area with the SQL; `internal/middleware`
  holds auth, account gates, body limits and request headers. Domain logic
  that is more than a query lives in its own package: `internal/adaptive`
  (load suggestions and deloads), `internal/progress` (strength trends),
  `internal/science` (paper lookups for the science library), `internal/push`
  and `internal/apns` (push notifications), `internal/ugc` (the text filter
  for user content).
- **Migrations** are goose SQL files in `internal/migrations`, applied by
  `cmd/migrate`. `internal/testset` holds the development and test data.
  [data-model.md](data-model.md) describes the tables.
- **Background work** runs in the same process: rolling the weekly plan over
  each Sunday, deleting crash reports after 30 days, bug-report screenshots
  and ended coach relationships after 90, and draining the push outbox to
  APNs when push is configured.
- **Telemetry.** Every response carries an `X-Request-Id`. Metrics are
  exported over OTLP when `OTEL_EXPORTER_OTLP_ENDPOINT` is set.

## `auth-kit`: sign-in, server side

A Go module the API imports: Apple identity-token verification and the code
exchange (`apple`), the sign-in and logout handlers (`handlers`), the JWT
middleware (`middleware`) and the user and credential tables (`db`,
`migrations`).

## `levitate/ios`: the iOS app

A SwiftUI app for iOS 26.2 and later, with five tabs: Home, Train, Progress,
Library and Profile. It reads and writes through the API as each screen needs
it; it keeps no local database. `Networking/APIClient+*.swift` has one file of
calls per area, and `UserSession` holds the signed-in user's profile and role.

- **Sign-in** uses `auth-kit-swift`, a local Swift package: Sign in with
  Apple, the token exchange, and the JWT stored in the keychain.
- **Workout sessions** run in two modes: *You Lead* (`WorkoutModeView`, the
  whole workout on one screen) and *App Leads* (`AppLeadsModeView`, one step
  at a time with timers). The `LevitateWidgets` extension shows the running
  session as a Live Activity.
- **Hosts** come from `Configurations/Hosts.xcconfig`, which defaults to the
  local stack ([local-stack.md](local-stack.md)). The app's bundle identifier,
  name and icon come from there too, and a fork can add a tab of its own
  ([Forking the iOS app](../levitate/ios/README.md#forking-the-ios-app)).

## `levitate/web`: the web app

A Next.js app (`app/`) with Tailwind.

- **Public pages:** the exercise encyclopedia (`/exercises`, `/movements`),
  the science library (`/science`), contributor pages, shared workout cards
  (`/w/{id}`), and the landing pages for invite and workout-together links
  (`/i/{code}`, `/t/{code}`).
- **Signed in:** suggesting edits to exercises and their revision history.
- **Admin:** catalog editing and review, moderation queues, users, media,
  bug reports and the science library, under `/admin`.
- **Talking to the API.** Sign-in (`app/api/auth`) exchanges the Apple
  credential with the API and keeps the JWT in an httpOnly `levitate_session`
  cookie. Signed-in calls go through `app/session-api/[...path]`, which adds
  the token and forwards to the API; public reads go to the API directly
  (`lib/api.ts`). `API_BASE_URL` names the API.
