# Architecture Overview

This repo contains the Levitate fitness app: an iOS app and a web app over one Go API.

## Components

### `levitate/ios` — iOS App
SwiftUI app targeting iOS 16+. Offline-first: Core Data is the local cache and dirty queue; `SyncEngine` pushes changes to the API on reconnect and pulls server updates on foreground. Auth uses Sign in with Apple via the local `auth-kit` Swift package, which stores the JWT in Keychain and attaches it to every `APIClient` request. State is managed by two `ObservableObject`s injected at the root: `UserSession` (profile, tier) and `WorkoutSession` (in-memory active session — written to Core Data only on finish).

### `levitate/api` — Go REST API
Chi router, PostgreSQL, pgx v5, JWT auth. Single binary deployed as a container. All routes except `/auth/apple` require a Bearer token; the `userID` from the JWT `sub` claim scopes every query. Routes are prefixed `/levitate/v1/`. Migrations live in `internal/migrations/` (Goose). Integration tests use the `internal/testutil` package and skip when `DATABASE_URL` is unset.

### `levitate/web` — Web App
Next.js + Tailwind web interface for the community exercise encyclopedia. Serves public exercise pages at `/exercises/{slug}` (SEO-optimised) and gated editing/moderation tools for registered users. Talks to the same Go API as the iOS app; no separate backend.

## How They Relate

```
levitate/api  ◄──── levitate/web  (same Go API, web-specific routes)
     ▲
     │  REST/JWT
     ▼
levitate/ios  (Core Data ↔ SyncEngine ↔ API)
```

**Data flow:** the iOS app writes to Core Data first, then syncs via `PUT /entity/{id}` for dirty records and pulls server deltas on foreground. The web app talks to the same API for the exercise encyclopedia (revisions, sources, votes). There is no direct iOS ↔ web communication — both go through the API.

**Auth:** `auth-kit-swift` (local Swift package in `auth-kit-swift/`) handles Sign in with Apple on the client side. The API mints its own short-lived JWT from the Apple identity token; that JWT is stored in Keychain and used for all subsequent requests.
