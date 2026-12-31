# The local stack

One command starts Postgres, the API and the web app on your machine, with a
small test set to work with. It needs Docker with Compose 2.23 or later, no
secret, and no network beyond pulling images and packages.

```sh
cd levitate/api
docker compose up --build
```

| Service | What it does | Reach it at |
| --- | --- | --- |
| `db` | Postgres 16 | `localhost:5433` (user `app`, password `secret`, database `levitatedb`) |
| `testset` | Applies the migrations and loads the test set, then exits | — |
| `api` | The Go API, with the Apple sign-in stub | <http://localhost:8080/levitate/v1> |
| `web` | The Next.js web app, with the stub sign-in button | <http://localhost:3000> |

Every port is bound to `127.0.0.1` only. The values in
`levitate/api/docker-compose.yml` are development defaults; override any of
them (`DB_HOST_PORT`, `API_HOST_PORT`, `WEB_HOST_PORT`, `JWT_SECRET`, …) in the
environment or a `levitate/api/.env` file.

CI starts this stack on every pull request that
touches the API, the web app or auth-kit, and smokes both apps
(`.github/workflows/local-stack.yml`).

## The test set

`testset` loads `levitate/api/internal/testset/testset.sql`: three users, six
movements, nine exercises, two workouts and a program. Everything in it is made
up, and every id starts `7e570000-`. Loading it again changes nothing, so the
service runs on every `up`. The real exercise catalog is not part of the public
repository, so this is all a fresh stack holds.

To start again from an empty database:

```sh
docker compose down --volumes
```

## Signing in

The stack signs you in as one development user (`apple-sdk-stub@localhost`),
created on first sign-in. Real Sign in with Apple needs an Apple developer
team's keys, which the stack does not have; the API accepts a fixed stub token
instead, and only with `APP_ENV=development`.

- **Web:** open <http://localhost:3000/sign-in> and choose
  **Sign in with Apple (local stub)**.
- **API directly:** exchange the stub token for a JWT.

  ```sh
  curl -s -X POST http://localhost:8080/levitate/v1/auth/apple \
    -H 'Content-Type: application/json' \
    -d '{"identity_token":"local-apple-sdk-fixture-token","authorization_code":"local"}'
  # → {"token":"<jwt>"}
  ```

  Send it as `Authorization: Bearer <jwt>`. A new user must accept the terms
  (`POST /user-profile/accept-terms`) before the other authenticated routes
  answer.

## Working on the web app

To run the web app with hot reload instead of the container, start everything
but `web` and run Next.js yourself:

```sh
cd levitate/api && docker compose up --build db testset api
cd levitate/web && cp .env.local.example .env.local && npm install && npm run dev
```

`.env.local.example` already points at `http://localhost:8080` with the stub
on. See `levitate/web/docs/local-apple-auth.md` for how the stub works.

## Integrations are off

Connecting another service (Strava, Google Calendar, Wahoo) needs
configuration the stack does not have, so `GET /integrations` lists every
OAuth provider as unavailable and none can be connected. Apple Health is the
exception: it needs nothing configured, so it is always available, and
connected once the app sends a batch. To turn one of the others on, give the
API:

| Variable | What it is |
| --- | --- |
| `INTEGRATION_TOKEN_KEY` | A base64-encoded 32-byte key that encrypts connected accounts' tokens at rest (`openssl rand -base64 32`). Without it no integration is available. |
| `STRAVA_CLIENT_ID`, `STRAVA_CLIENT_SECRET` | Your Strava API application's OAuth client (below). |
| `WAHOO_CLIENT_ID`, `WAHOO_CLIENT_SECRET` | Your Wahoo developer application's OAuth client (below). |
| `WAHOO_BASE_URL` | Optional. Where the API reaches Wahoo (default `https://api.wahooligan.com`) — for a stub. |
| `WAHOO_WEBHOOK_TOKEN` | Optional. The webhook token set on the Wahoo application, which every workout summary Wahoo posts must carry. Unset, the webhook refuses every post (below). |
| `PUBLIC_SITE_URL` | The web app's address, where a connect flow comes back to (`http://localhost:3000` in the stack); calendar events link to the week planner there. |
| `GOOGLE_CALENDAR_CLIENT_ID`, `GOOGLE_CALENDAR_CLIENT_SECRET` | Your Google Cloud OAuth client (below). |
| `GOOGLE_CALENDAR_REDIRECT_URI` | Where Google sends the browser back after consent; must be listed on the OAuth client. |
| `GOOGLE_API_BASE_URL` | Optional. Replaces every Google host (consent page, token, revoke, Calendar API) — for a stub; unset is Google. |
| `GOOGLE_CALENDAR_NOTIFICATION_URL` | Optional. The public HTTPS address of `POST /levitate/v1/integrations/google-calendar/notifications`, where Google tells the API a calendar changed. Unset (as locally, where Google cannot reach you), changes made in Google Calendar come back with the periodic sync only. |

A provider is available only when the key and both of its own values are
set, and never on a copy running with outward sends off. Changing the key
makes every stored token unreadable, so users would have to connect again.

Put them in `levitate/api/.env`; `docker-compose.yml` passes them to the API.

### Connecting Strava locally

1. Sign in at <https://www.strava.com/settings/api> and create an API
   application. Any name, website and category will do.
2. Set **Authorization Callback Domain** to `localhost`. Strava sends the
   browser back to `PUBLIC_SITE_URL` + `/api/integrations/strava/callback`,
   and the stack's `PUBLIC_SITE_URL` is `http://localhost:3000`: the web app
   passes `/api/*` on to the API. A deployment gives its own site's host
   instead (`staging-scotsgym.duckdns.org` on staging) and sets
   `PUBLIC_SITE_URL` to match.
3. Copy the application's **Client ID** and **Client Secret** into
   `STRAVA_CLIENT_ID` and `STRAVA_CLIENT_SECRET`, set `INTEGRATION_TOKEN_KEY`,
   and restart the API.

`GET /integrations` then lists `strava` as available, and
`GET /integrations/strava/connect` starts the flow. A new Strava application
can be connected by its own athlete only until Strava raises its athlete
limit, which is enough to try it.

Strava sends new activities to a webhook, which it can only reach on a
public address, so locally only the 90-day import on connect runs. A
deployment sets `STRAVA_WEBHOOK_VERIFY_TOKEN` to a random string and, once
the API answers on `PUBLIC_SITE_URL`, subscribes with the same environment
(from `levitate/api`):

```sh
go run ./cmd/strava-webhook create   # also: show, delete
```

Strava allows one subscription per application; `create` refuses while one
exists.

`STRAVA_BASE_URL` (default `https://www.strava.com`) is where the API reaches
Strava. Point it at a stub that answers `/oauth/authorize`, `/oauth/token`,
`/oauth/deauthorize`, `/api/v3/athlete/activities` and
`/api/v3/activities/{id}` to work without a Strava account, as the API's
tests do.

### Connecting Wahoo locally

1. Sign in at <https://developers.wahooligan.com/> with a Wahoo account and
   create an application. Any name and description will do.
2. Give it the redirect URI
   `http://localhost:3000/api/integrations/wahoo/callback`: Wahoo sends the
   browser back to `PUBLIC_SITE_URL` + `/api/integrations/wahoo/callback`,
   and the web app passes `/api/*` on to the API. A flow started in the iOS
   app comes back to the same URL with `?client=app` added, which Wahoo
   accepts for the registered URI. If Wahoo insists on an `https` URI, run
   the web app behind a tunnel and set `PUBLIC_SITE_URL` to its address. A
   deployment gives its own site's address instead
   (`https://staging-scotsgym.duckdns.org/api/integrations/wahoo/callback` on
   staging).
3. Tick the scopes `user_read`, `workouts_read` and `offline_data`; the
   connect flow asks for all three, and a consent without `workouts_read` and
   `offline_data` is reported as `missing_scope` and stores nothing.
4. Copy the application's **Client ID** and **Secret** into
   `WAHOO_CLIENT_ID` and `WAHOO_CLIENT_SECRET`, set `INTEGRATION_TOKEN_KEY`,
   and restart the API.

`GET /integrations` then lists `wahoo` as available, and
`GET /integrations/wahoo/connect` starts the flow.

A new application starts in Wahoo's **sandbox** tier: 25 requests per 5
minutes and 250 a day across all its users. The API's client keeps under
those limits by pausing, not failing, so an import on a sandbox application
is slow but finishes. Ask Wahoo to move the application to production for
higher limits. Wahoo also caps the unrevoked tokens one user can hold for an
application, so the API revokes a token it replaces (a reconnect) or does
not keep (a consent without the scopes it needs), and disconnecting revokes
the application's access at Wahoo (`DELETE /v1/permissions`); activities
already imported stay.

Connecting imports the user's workouts from the last 90 days in the
background: it pages through `GET /v1/workouts` and fetches each workout's
summary, pausing at the rate limits. On a sandbox application that can take
more than a day for a busy rider.

New workouts come by webhook, which Wahoo can only reach on a public
address, so locally only the import on connect runs. A deployment:

1. Generates a random token (`openssl rand -hex 32`) and sets it as
   `WAHOO_WEBHOOK_TOKEN` on the API.
2. In the Wahoo application's settings on
   <https://developers.wahooligan.com/>, sets the **Webhook URL** to its
   public API address +
   `/levitate/v1/integrations/wahoo/webhook`
   (`https://staging-scotsgym.duckdns.org/levitate/v1/integrations/wahoo/webhook`
   on staging) and the **Webhook token** to the same value, and enables the
   `workout_summary` event.

Wahoo puts the token in each post's body; the API compares it in constant
time and answers anything else `401`, and answers every post `401` while
`WAHOO_WEBHOOK_TOKEN` is unset. Wahoo retries a post that does not get a
`200` for days and can send one twice; the import upserts on the workout's
id, so a repeat changes nothing, and a workout the user deleted in Levitate
is not imported again.

`WAHOO_BASE_URL` points the API at a stub that answers `/oauth/authorize`,
`/oauth/token`, `/oauth/revoke`, `/v1/user`, `/v1/permissions`,
`/v1/workouts` and `/v1/workouts/{id}/workout_summary`, as the API's tests
do.

### Google Calendar

Connecting Google Calendar is separate from signing in with Google: it uses
its own OAuth client, and a user who signs in with Apple can connect one. It
asks only for `https://www.googleapis.com/auth/calendar.app.created`, which
lets Levitate make its own calendar (named **Levitate**) and manage events on
it, and nothing else in the account, plus `openid email`, so the Integrations
card can name the connected account. To set it up for local use:

1. In the [Google Cloud console](https://console.cloud.google.com/), create
   (or pick) a project.
2. **APIs & Services → Library**: enable the **Google Calendar API**.
3. **APIs & Services → OAuth consent screen**: choose **External**, fill in
   the app name and support address, add the scopes
   `.../auth/calendar.app.created`, `openid` and `.../auth/userinfo.email`, and while the app is in *Testing* add your
   Google account under **Test users** (only test users can consent).
4. **APIs & Services → Credentials → Create credentials → OAuth client ID**:
   type **Web application**, and under **Authorized redirect URIs** add
   `http://localhost:3000/settings/integrations/google-calendar/callback` (the
   web app's page, which hands Google's `code` and `state` to
   `GET /integrations/google-calendar/callback`; with no web session, as in
   the iOS app's sign-in sheet, it hands them to the app on
   `levitate://integrations/google-calendar/callback` instead). Set the same URL as
   `GOOGLE_CALENDAR_REDIRECT_URI`.
5. Give the API the client's id and secret as `GOOGLE_CALENDAR_CLIENT_ID` and
   `GOOGLE_CALENDAR_CLIENT_SECRET`, with `INTEGRATION_TOKEN_KEY`.

`GET /integrations/google-calendar/connect` then returns Google's consent URL.
Disconnecting (`DELETE /integrations/google_calendar`) revokes the grant and
keeps the Levitate calendar unless `?delete_calendar=true`. If you delete the
calendar in Google Calendar yourself, the next sync marks the connection
`needs_reconnect`, and connecting again makes a new one.

## Push notifications are off

The API sends no push until it has an Apple push key. To turn push on, set:

| Variable | What it is |
| --- | --- |
| `APNS_TEAM_ID` | Your Apple developer team's ID. |
| `APNS_KEY_ID`, `APNS_PRIVATE_KEY` | An APNs key of that team: its ID, and the `.p8` file's text (`\n` allowed for newlines). |
| `APNS_TOPIC` | The app's bundle identifier, where every push goes by default. |
| `APNS_ALLOWED_TOPICS` | Optional. A comma-separated list of other bundle identifiers the API may send to, for a second build of the app beside the first. The key must be able to send to each. |

The app registers its bundle identifier with its device token. A push goes to
that app when it is on `APNS_ALLOWED_TOPICS`, and to `APNS_TOPIC` when it is
not, or when the token has none. With `APNS_ALLOWED_TOPICS` unset, every push
goes to `APNS_TOPIC`.

## The legal pages are not yours

The privacy policy (`/legal/privacy`), terms (`/legal/terms`) and support page
(`/support`) are the text of the hosted Levitate service. They take the operator's name and support address from `OPERATOR_NAME`
and `SUPPORT_EMAIL`, and with neither set they show a placeholder rather than
anyone's name. Setting your own name there does not make the text yours to
rely on: anyone running their own instance must replace these pages with a
privacy policy and terms of their own, written for their service and the law
that applies to it.

## Pointing the iOS app at it

The iOS app's hosts come from
`levitate/ios/Levitate/Levitate/Configurations/Hosts.xcconfig`, whose defaults
are this stack: `API_BASE_URL = http://localhost:8080/levitate/v1`. A clone of
the public repository builds against it with no change. The simulator shares
the Mac's network, so `localhost` in the app is the Mac, where the API
listens. (A physical device would need the Mac's LAN address and an API bound
beyond `127.0.0.1`; use the simulator.)

The project names no Apple development team. If Xcode asks for one, pick
your own under
*Signing & Capabilities*, or put `DEVELOPMENT_TEAM = <your team ID>` in an
`Owner.xcconfig` of your own beside `Hosts.xcconfig`, which includes it when
present and passes it to every target.

The app only signs in with real Sign in with Apple, but the **Levitate
(Staging)** build also accepts a JWT at launch, which is how you sign in
against the stack:

1. With the stack up, mint a JWT with the `curl` above.
2. In Xcode, choose the **Levitate (Staging)** scheme and an iOS simulator.
3. **Product → Scheme → Edit Scheme… → Run → Arguments**, and under
   *Arguments Passed On Launch* add `-qaToken <jwt>` (or set the environment
   variable `LEVITATE_QA_TOKEN` to it).
4. Run. The app starts signed in as the development user, asks you to accept
   the terms, and reads the test set from your stack.

From the command line, with the app already installed on a booted simulator:

```sh
xcrun simctl launch booted ScotSpinner.Levitate.staging -qaToken "$jwt"
```

The token is stored in the simulator's keychain, so later launches stay signed
in without the argument. JWTs are signed with the stack's `JWT_SECRET`, so a
token stops working if you change it.
