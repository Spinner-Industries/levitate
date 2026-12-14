# Local Sign in with Apple

Apple does not allow `localhost` as a Services ID origin, so the real popup
cannot complete against a normal local Next.js server. Local development uses
an explicit SDK stub instead.

## Run locally

1. Start the database, test set and API from `levitate/api` (the whole stack,
   web app included, is in `docs/local-stack.md`):

   ```sh
   docker compose up --build db testset api
   ```

   The compose configuration sets `APP_ENV=development` and
   `APPLE_SDK_STUB=true`, enabling the API side of the stub, and publishes the
   API on `127.0.0.1:8080`. It needs no `.env`: every value has a development
   default.

2. Copy `levitate/web/.env.local.example` to `levitate/web/.env.local`.

3. Start the web app from `levitate/web`:

   ```sh
   npm install && npm run dev
   ```

4. Open <http://localhost:3000/sign-in> and select
   **Sign in with Apple (local stub)**. You should land on `/` signed in.

The browser sends the opaque fixture token `local-apple-sdk-fixture-token` to
the normal `/api/auth/apple` route. The local API accepts that exact value as a
stable development user (`local-apple-sdk-user` /
`apple-sdk-stub@localhost`) and returns a normal application JWT. The web route
stores it in the same `levitate_session` httpOnly cookie used in production.

To check the exchange without a browser:

```sh
curl -i -X POST http://localhost:3000/api/auth/apple \
  -H 'Content-Type: application/json' \
  -d '{"id_token":"local-apple-sdk-fixture-token","authorization_code":"local"}'
# → HTTP 200 and Set-Cookie: levitate_session=…; HttpOnly
```

## Troubleshooting

| Symptom | Cause |
| --- | --- |
| Sign-in button spins, then "Network error" | The API is not reachable on `localhost:8080`; check `docker compose ps` and that `API_BASE_URL` in `.env.local` matches. |
| `401 invalid identity token` | The API is running without `APPLE_SDK_STUB=true` and `APP_ENV=development`. |
| Sign-in button reads "Sign in with Apple" with no "(local stub)" | `NEXT_PUBLIC_APPLE_SDK_STUB` is not `true` in `.env.local`; the page is trying to load the real SDK, which cannot work on `localhost`. |

## Safety

The bypass requires both `APPLE_SDK_STUB=true` and `APP_ENV=development`. The
API refuses to start if the stub is enabled in any other environment, and an API
running without the stub rejects the fixture token like any other invalid token.

To test the real Apple SDK, disable `NEXT_PUBLIC_APPLE_SDK_STUB` and serve the
web app from an HTTPS origin registered with Apple as a Return URL on the
Services ID.

## Which Apple client the API uses

The web popup and the iOS app are **different Apple clients**: the web
authenticates as the Services ID (`APPLE_SERVICES_ID`), iOS as its bundle ID. Apple only accepts an authorization code exchanged
against the client that issued it, so the API picks the client from the
signature-verified `aud` claim of the identity token rather than using one
global client ID. An `aud` with no configured client is rejected; nothing the
caller sends can steer the choice.

Two consequences worth knowing:

- **`redirect_uri` is required for the web exchange and must match exactly.**
  Give the same value to the web (`APPLE_REDIRECT_URI`, used to initialise the
  JS SDK) and to the API (`APPLE_WEB_REDIRECT_URI`, sent with the code
  exchange): the site's origin, such as `https://levitate.example`, with no
  trailing slash. It must also be registered as a Return URL on the Services
  ID. The API also needs the Services ID in `APPLE_WEB_CLIENT_ID` and in
  `APPLE_ALLOWED_AUDIENCES`, and refuses to start with a web client ID but no
  redirect URI.
- **Credentials are stored per client.** `apple_credentials` is keyed by
  `(user_id, client_id)`, so signing in on the web does not discard the iOS
  refresh token. Account deletion revokes each stored credential through its own
  client. At startup the API gives any credential without a client ID to
  `APPLE_CLIENT_ID`.

When a sign-in fails, the API logs a line carrying only public identifiers:

```
apple sign-in failed: stage=code_exchange token_audience=com.example.levitate.web configured_clients=… category=invalid_client
```

`category` comes from a fixed allowlist of Apple's documented OAuth error codes;
identity tokens, authorization codes, refresh tokens and client secrets are
never logged.
