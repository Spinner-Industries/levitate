# The API reference

Every route the Levitate API serves is described in
[`levitate/api/openapi.yaml`](../levitate/api/openapi.yaml), an OpenAPI 3.1
document: method, path, who may call it, parameters, request body, and each
response with its status code and schema. Shared types are under
`components/schemas`.

## Reading it

The file is large; a renderer makes it browsable. From the repository root,
either of these works without installing anything permanently:

```sh
# A single HTML page (Redoc)
npx @redocly/cli@2.91.0 build-docs levitate/api/openapi.yaml -o api.html

# Swagger UI on http://localhost:8081, which can also send requests
docker run --rm -p 8081:8080 -e SWAGGER_JSON=/spec/openapi.yaml \
  -v "$PWD/levitate/api:/spec:ro" swaggerapi/swagger-ui
```

Operations are grouped by tag (Workouts, Workout logs, Movements, …), and
each operation's `operationId` is unique.

## Kept in step with the code

`TestOpenAPIMatchesRouter` in `levitate/api/cmd/server/openapi_test.go`
builds the router the server runs (`newServer` in `cmd/server/main.go`) and
walks it with `chi.Walk`. It fails when:

- a route is registered but missing from `openapi.yaml`,
- `openapi.yaml` lists a route the router does not serve,
- an operation's `security` (and `x-role`) differs from the middleware that
  guards the route, or
- `x-staging-only` is wrong (the test builds the router with and without the
  staging configuration).

`TestOpenAPIIsConsistent` checks that operation ids are unique, that every
path variable is declared as a parameter, and that every `$ref` resolves. Both
run in API CI and need no database:

```sh
cd levitate/api
go test ./cmd/server -run OpenAPI
```

So a pull request that adds, removes or re-guards a route updates
`openapi.yaml` in the same change. The test checks routes and auth, not
schemas: when you change what a handler reads or writes, update its request
and response schemas by hand.

## Base URL and versioning

All application routes are under `/levitate/v1`; `GET /levitate/health` is
the only one outside it. The local stack serves them at
`http://localhost:8080` ([local-stack.md](local-stack.md)). There is one API
version. `GET /levitate/v1/app-config` tells the apps the oldest app version
the server supports and the latest one.

## Authentication

Most routes need `Authorization: Bearer <token>`. The spec marks each
operation:

| `security` | Who may call it |
| --- | --- |
| `[]` | Anyone |
| `bearer` | A signed-in user, with a session JWT or a personal access token |
| `session` | A signed-in user, with a session JWT only |
| `session` and `x-role: admin` | A signed-in admin, with a session JWT only |

**Getting a session JWT.** `POST /levitate/v1/auth/apple` exchanges a Sign in
with Apple identity token and authorization code for a JWT that is valid for
30 days. The apps do this for you. Against the local stack, which runs with
the development stub (`APPLE_SDK_STUB=true`, allowed only with
`APP_ENV=development`), a fixed token signs in as a development user without
Apple:

```sh
curl -s -X POST http://localhost:8080/levitate/v1/auth/apple \
  -H 'Content-Type: application/json' \
  -d '{"identity_token":"local-apple-sdk-fixture-token","authorization_code":"local"}'
# {"token":"<jwt>"}
```

`POST /levitate/v1/auth/logout-all` revokes every JWT issued to the caller
so far.

**Personal access tokens** start `lvt_` and are accepted wherever `bearer` is.
The API has no route that issues them.

**Account gates.** A new account must accept the terms
(`POST /levitate/v1/user-profile/accept-terms`) before the other
authenticated routes answer, and a suspended account is refused. Until then,
every authenticated route except `GET /user-profile`,
`POST /user-profile/accept-terms` and `DELETE /users/me` answers `403`.

## Requests

- Bodies are JSON (`Content-Type: application/json`) unless an operation says
  otherwise. They are capped at 1 MiB unless the operation's description
  gives a larger limit (the routes that take a photo or a document); a larger body is a `413`.
- Text in a JSON body sent to an authenticated route passes a content filter.
  Prohibited text is refused with `422`.
- `X-Local-Date: YYYY-MM-DD` gives the caller's local date. The exercise
  the API suggests for a workout slot is seeded by it, so the suggestion
  changes at the caller's midnight; without it, UTC's date is used.
- `X-Pose-Version: 2` asks for 3D exercise figures wherever a response carries
  a pose; without it the API sends the 2D projection.

## Responses and errors

- Success is `200` with a JSON body, `201` for most creates, or `204` with no
  body. Each operation lists its codes.
- Errors are short `text/plain` messages, as `http.Error` writes them, with the
  status code carrying the meaning: `400` invalid input, `401` no valid token,
  `403` not allowed, `404` not found or not visible to the caller, `409` a
  conflict with the current state, `413` too large, `422` refused content,
  `500` and `503` server-side failures. A few conflicts answer with a JSON
  body that says what blocked them; those operations describe it.
- Every response carries an `X-Request-Id` header. Quote it when reporting a
  problem.

## Pagination

Lists that page say so in their parameters, in one of three styles:

- `limit` and `offset` (most admin lists, followers and following, coach
  messages, activities);
- `limit` and `cursor`, where the response's `next_cursor` is passed back as
  `cursor` for the next page and is null on the last (the feed,
  a user's posts, studies);
- `page` and `limit` (the public movement catalog).

Each parameter's default and maximum are in the spec. A list without paging
parameters returns every matching item.

## Activities

`/activities` holds what the caller did outside a workout (a ride, a day of
climbing); see `docs/data-model.md`. Every route reads and writes only the
caller's own rows, and another user's activity is a `404`.

- `GET /activities` lists them newest first, filtered by `from` and `to`
  (inclusive `local_date`s, `YYYY-MM-DD`) and `sport`, paged by `limit` and
  `offset`.
- `GET /activities/{id}` returns one. Every activity carries `climbs`, a day of
  climbing's routes in order (empty for any other).
- `POST /activities` records a manual entry: `sport` (an active `sports`
  name), `name` and `started_at` are required; `local_date` defaults to
  `started_at`'s date in the offset it was sent with. The new row's `source`
  is always `manual`; a `source` or external id in the body is ignored. An
  optional `client_id` (a UUID the client chose) makes it idempotent: a
  retry with the same one answers the activity already made, so an offline
  queue that never saw the reply does not record it twice.
- `PATCH /activities/{id}` changes `name`, `notes`, `duration_seconds` and
  `sport`; an omitted (or null) field keeps its value, so notes are cleared
  with an empty string, and an imported row keeps its source and external
  fields.
- `DELETE /activities/{id}` removes one. Deleting an imported activity
  records a tombstone so the next import does not bring it back.
- `POST /activities/import/mountain-project` imports a Mountain Project tick
  export: the CSV from the user's profile (Ticks → Export CSV), sent as the
  multipart form file `file`, at most 2 MB (`413` over). Mountain Project has
  no API for a user's climbs, so this file is the way in. Columns are read by
  header name, so order does not matter and a missing optional column is left
  empty; without `Date`, `Route` and `Rating` the file is a `400` that says
  what was expected. Each date and top-level area (the first segment of
  `Location`) becomes one `climbing` activity, source `mountain_project`,
  named for the deepest area its ticks share, at most three levels down
  ("Climbing: Red Rock"), with no duration (the export has none). Its ticks
  are its `climbs`, in file order, lengths converted from feet to meters.
  Running it again is safe: a day is matched by its `external_id` (date and
  area) and a climb by its route URL, so a newer export adds only new days and
  climbs, and a user's edits to a day's name, notes and duration stay. A day
  the user deleted stays deleted. A row without a route or with a date that is
  not `YYYY-MM-DD` is skipped. The response counts `days_created`,
  `days_updated` (given new climbs), `days_unchanged` and `climbs_added`,
  gives the file's date range (`from`, `to`), lists the days written with the
  climbs added, and lists `skipped` rows (by row number, the header being row
  1) with reasons. `dry_run=true` answers the same and writes nothing.

`GET /week-plan` shows the week's activities, those whose `local_date` falls
in it, oldest first, under `activities` (id, sport, name, local date,
duration, distance, elevation, source, an imported one's `external_url`, and
`climbs`, a day of climbing's routes, so the planner can show them without
another request). They are training but not a plan, so the totals count them
apart from the planned rows, in
`totals.done_outside`:

- `sessions` and `duration_sec` for the week. Each activity is one session;
  one with no duration adds no time.
- `by_sport`: per sport, its sessions, duration and distance.
- `by_body_area`: per area, its sessions and duration. A sport maps to one
  area (`weekstats.SportArea`): cycling, running, swimming, rowing and
  triathlon are `cardio`; climbing is `pull`; yoga and pilates are
  `stretching`; any other sport is `other`.

A body-area target in `targets` also carries `done_outside`, the week's
activities in its area, so a client can show "2 planned + 1 ride". It does
not add to `actual` or decide `status`; other targets have it null.

## Integrations

`GET /integrations` lists every provider the API knows (`strava`,
`google_calendar`) with `available` (whether this deployment can connect it;
see `docs/local-stack.md`), `connected`, the connection's `status`
(`connected`, or `needs_reconnect` after a token stopped working, with
`last_error` saying why), the account's display name and `last_sync_at`,
`importing` while a new connection's first import runs (connected, never
synced, no error; a first import that stops says why in `last_error`), and
`imported_count`, the activities that came from it.
`DELETE /integrations/{provider}` disconnects, revoking the connection with
the provider when it offers a way to. No response carries a token: they are
kept encrypted on the server. Deleting an account disconnects every
connection.

Google Calendar connects with `GET /integrations/google-calendar/connect`,
which returns `{"url": …}`, Google's consent page with a signed `state`. Google
sends the browser to `GOOGLE_CALENDAR_REDIRECT_URI` with `code` and `state`
(or `error=access_denied`), and the client passes those query parameters to
`GET /integrations/google-calendar/callback`, which makes a calendar named
Levitate in the user's account (or keeps the one an earlier connection made)
and returns the connection. Everything the integration writes goes on that
calendar. `DELETE /integrations/google_calendar?delete_calendar=true` also
deletes it; without the parameter it is left in the user's account.

Once connected, every scheduled workout dated from 7 days ago to 60 days ahead
(in the calendar's time zone) has one event there: a timed event lasting the
workout's estimated time (rounded up to 5 minutes, at least 15) when it has a
`start_time`, an all-day event otherwise, titled with the workout's name (with
a ✓ once a session is logged against it). Scheduling, moving, renaming or
unscheduling only queues the change; a background worker writes it and
retries with backoff, so no request waits on or fails because of Google. While
writes fail, the connection's `last_error` says so.

Changes made on the Levitate calendar come back. Moving an event to another
day moves its workout; giving it a time, changing the time or making it
all-day sets or clears `start_time`; deleting it unschedules the workout (never
deleting the workout). A changed title, description or length is put back:
Levitate owns those. Events the user made on that calendar themselves, or with
no Levitate id, are left alone. A change is read back only when the event's
`etag` differs from the one Levitate last wrote, and applying it writes nothing
back unless Levitate's own fields differ, so edits do not bounce. When both
sides changed since the last sync, the newer change wins and is written to the
other side. Google tells the API of changes at the public
`POST /integrations/google-calendar/notifications`, which trusts only a channel
id and token it issued; channels are renewed a day before they expire, and a
sync every 15 minutes (for a connection with a change in the last day; hourly
otherwise) covers a missed notification.

`GET /integrations/strava/connect` redirects a signed-in user to Strava's
authorization page asking for `read` and `activity:read`
(`activity:read_all`, private activities included, with
`include_private=true`), with a signed `state` bound to the user, single-use
and good for ten minutes. Strava sends the browser back to the public
`GET /integrations/strava/callback` through the web site's `/api` proxy; the
callback checks the state, exchanges the code, stores the tokens with the
athlete's id and name, and redirects to the web Integrations page (or
`levitate://integrations` when the connect request carried `client=app`,
which also answers the authorization page's URL as JSON, `{"url": …}`, instead
of redirecting: the app's web authentication session cannot follow a redirect
that needs the user's token)
with `provider=strava&result=…`: `connected`, `denied`, `missing_scope`,
`invalid_state`, `expired`, `unavailable` or `failed`. Only `connected`
stores anything. An access token is refreshed when it expires within five
minutes, one refresh at a time per connection; a refresh Strava rejects
marks the connection `needs_reconnect`. Disconnecting deauthorizes with
Strava; imported activities stay.

Connecting imports the last 90 days of activities in the background, newest
first. After that Strava's webhook brings each one as it is uploaded:
`GET /integrations/strava/webhook` answers Strava's subscription check
(echoing `hub.challenge` when `hub.verify_token` is
`STRAVA_WEBHOOK_VERIFY_TOKEN`, `403` otherwise), and
`POST /integrations/strava/webhook` takes an event, answers at once and works
afterwards. Both are public, so an event is trusted only for the athlete and
activity it names, and nothing changes on its word alone: each is checked
with Strava using the stored token of the connection with that athlete id (an
athlete no one connected is ignored). An activity `create`, `update` or
`delete` reads the activity: one Strava has is upserted on (`strava`,
`external_id`), one it answers 403 or 404 for is removed, and a `delete` for
an activity Strava still has changes nothing. A deauthorization removes the
connection and its tokens only once Strava refuses the token (a rejected
refresh, or 401 on `GET /athlete`); the athlete's imported activities stay. Strava owns an import's sport, name, times, distance and
elevation gain; the user's `notes` survive an update, and an import the user
deleted stays deleted. Strava's `sport_type` maps to the nearest sport (the
ride types to `cycling`, the run types to `running`, `Swim` to `swimming`,
`Rowing` to `rowing`, `RockClimbing` to `climbing`, `Yoga` and `Pilates` to
theirs, …) and anything else to `other`; nothing is dropped. No stream, map,
heart rate or photo is stored. Requests to Strava pause, rather than fail,
near its rate limits. `go run ./cmd/strava-webhook show|create|delete` (from
`levitate/api`) manages the application's one webhook subscription.

## Scheduled workouts

`POST` and `PUT /scheduled-workouts[/{id}]` take an optional `start_time`,
`"HH:MM"` in the user's time zone, returned on every scheduled workout and on
the week plan's days. `null` is the day as a whole. A `PUT` without the field
keeps the start time, so clients that do not know it change nothing.

## Staging-only routes

Operations marked `x-staging-only: true` exist only on a server started with
`APP_ENV=staging` (and, for `/auth/qa` and `/qa/*`, `QA_LOGIN_ENABLED=true`).
They create test sessions and data for automated testing. Any other server
answers `404`.
