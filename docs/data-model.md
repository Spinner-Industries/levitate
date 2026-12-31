# Data model

The API's data lives in PostgreSQL. The schema is the sum of the goose
migrations in `levitate/api/internal/migrations` and `auth-kit/migrations`;
read them, or a migrated database (`\d table` in `psql`), for every column and
constraint. This page explains the main tables and how they fit together. The
API's JSON shapes are in [`openapi.yaml`](../levitate/api/openapi.yaml).

Every id is a UUID. Times are `timestamptz`.

## Users

| Table | Holds |
| --- | --- |
| `users` (auth-kit) | One row per account: the Apple subject, and `token_generation`, which `POST /auth/logout-all` bumps to revoke every earlier JWT |
| `apple_credentials` (auth-kit) | Apple refresh tokens, encrypted, one per user and Apple client, so account deletion can revoke them |
| `user_profiles` | Name, email, role (`user` or `admin`), terms acceptance, suspension, onboarding, the public profile (handle, bio, visibility settings) and notification preferences |
| `personal_access_tokens` | Hashed long-lived tokens that the `bearer` routes accept in place of a JWT |
| `user_avatars`, `user_documents` | Uploaded files, stored in the database |
| `device_tokens`, `notification_outbox` | Push: each device's APNs token with the app it was registered from (`bundle_id`), and the queue the push worker drains |

## The catalog: movements, exercises and families

The catalog has three levels.

- A **movement** (`movements`) is a pattern of motion, such as *Hip Hinge*:
  category, primary and secondary muscles (`muscles`, `movement_muscles`),
  instructions, cues, common mistakes, a photo, a video link and a pose figure.
  It is what the web encyclopedia shows.
- An **exercise family** (`exercise_families`) groups the exercises that share
  a movement and a name, such as *Romanian Deadlift*, with a figure and
  alternative names (`exercise_family_aliases`).
- An **exercise** (`exercises`) is one concrete version a person performs:
  its movement and family, type (`set`, `timer` or `distance`), laterality,
  default sets and reps, and its equipment (a weight type, a band type, a
  machine type or an `equipment` item).

Movements, families, exercises, workouts, band types, machine types and gyms
share one lifecycle in `catalog_status`:

| Status | Meaning |
| --- | --- |
| `private` | The creator's own; only they see it |
| `pending` | Submitted for review |
| `approved` | In the shared catalog, visible to everyone |
| `rejected` | Turned down, with the reviewer's note in `catalog_note`; the creator may edit and resubmit |

An admin can soft-delete a catalog row (`deleted_at`) and restore it later.
A permanent delete copies the row to an archive table (`deleted_movements`,
`deleted_exercises`, `deleted_workouts`, `deleted_media`, with the operation
in `catalog_deletions`), from which an admin can purge it.

The encyclopedia's community features hang off movements:
`movement_revisions` (proposed edits, approved or rejected by an admin),
`movement_sources` (citations), `movement_votes`, `movement_relations`
(variation, regression or progression links) and `contributor_reputation`.
Users report problems with `catalog_flags`; admins work through
`catalog_reviews`, `catalog_suggestions` (proposed catalog changes applied on
approval), `media_reviews` and `content_access_restrictions`.

Equipment reference data: `resistance_types`, `weight_types`, `band_types`,
`machine_types`, `equipment`, and `sports`. Gyms are `gyms`, with members in
`user_gyms` and suggested equipment in `gym_inventory`. A gym's stats are
computed from its members' `workout_logs` on each request and stored nowhere;
`user_profiles.include_in_gym_stats` takes a member out of them.

## Workouts

A **workout** (`workouts`) is a plan for one session. It is versioned: an edit
writes a new row with the same `root_id` and the next `version`, so a log
always points at the exact version that was performed. `workout_type` is
`personalized` (a user's own) or `professional` (a catalog workout), and
`origin` records where a personalized one came from (made by the user, copied
from the catalog, shared by a friend, and so on).

Inside a version:

| Table | Holds |
| --- | --- |
| `workout_sections` | Ordered sections, such as warm-up, main and cool-down |
| `workout_supersets` | Groups of exercises (`group_kind`): a `superset` done back to back in rounds, or a `choice` of one |
| `workout_exercises` | The ordered entries. Each names a catalog exercise, or is a *slot* (`slot_kind`) that the app fills from a movement, a family or a body area when the session starts |
| `workout_exercise_sets` | The per-set prescription: set type, rep range or duration, target weight, target RIR or RPE, tempo and rest |
| `workout_exercise_set_loads` | For a slot, each set's target weight per equipment type the slot may resolve to |
| `workout_exercise_alternatives` | Exercises the athlete may swap in |
| `workout_exercise_intervals`, `workout_exercise_cardio` | The prescription for interval and cardio entries |
| `workout_exercise_exclusions` | Exercises a slot must not pick |

`user_workout_library` holds the catalog workouts a user has added to their
library, and `workout_shares` workouts sent from one user to another.

`user_exercise_sides` holds the laterality a user chose for an exercise during
a session, one row per user and exercise (by name and implement). The iOS app
starts their later sessions with it, in any workout, except where the workout
pins the exercise to its left or right side.

## Logging

A **workout log** (`workout_logs`) is one finished session: its workout
version (or none, for a free-form session), date, duration, mode, notes,
readiness answers, session RPE and gym. Each set is a `set_logs` row, keyed by
the exercise's name as logged, with weight, reps, duration, distance, RIR or
RPE (and a right-side copy of each for unilateral sets), and the targets the
plan set. `exercise_log_notes` holds per-exercise notes.

Derived from logs: `user_badges` (badges earned), and the adaptive engine's
`engine_suggestions`, `suggestion_decisions`, `deloads`, `deload_workouts` and
`volume_escalations`. Health and progress tracking: `injuries`,
`exercise_pain_logs`, `pain_substitution_suggestions`, `bodyweight_entries`,
`amrap_checkpoints` and `fitness_goals`.

An **activity** (`activities`) is something done outside a workout: a ride, a
day of climbing. A workout log needs a workout; an activity has a `sport` (a
`sports.name`, which a rename cascades to), a name, `started_at`, and
`local_date`, the day in the user's time zone that the week counts it in.
Duration, moving time, distance and elevation gain are each optional, since
some sources have none. `source` is `manual` for an entry made in the app, or
the service it was imported from (`strava`, `mountain_project`), with
`external_id` and `external_url` naming it there; (`user_id`, `source`,
`external_id`) is unique, so an import can run twice. Deleting an imported
activity records its source and external id in `activity_tombstones`, so the
next import skips it. Activities are private: no feed, share or other user's
route reads them. Account deletion removes both tables, and the admin delete
preview counts activities.

A day of climbing lists its routes in **activity climbs** (`activity_climbs`),
each on one activity (deleted with it) at a `position`, in the order climbed:
`route_name`, `grade` as the source wrote it (`5.10b`, `V4`), `route_type`
(`sport`, `trad`, `boulder`, `top_rope`, `alpine` or `other`), `style` (`lead`,
`follow`, `top_rope`, `solo`, `send`, `attempt`, or null) and `lead_style`
(`onsight`, `flash`, `redpoint`, `pinkpoint`, `fell_hung`, or null) as the
source gave them, `pitches`, `length_meters`, `location` (the area path as
text), `notes`, the user's `stars` (0 to 4) and the route's `external_url`. An
activity's climbs come back with it as `climbs`. The Mountain Project import
(`mountainproject.Parse`, then `ActivityStore.Import`) writes them: one
activity per tick date and top-level area, its `external_id` the date and area,
and a climb matched on re-import by its route URL (the n-th tick of a route on
a day matches the n-th climb of it), so a newer export adds only what is new.

A **connected account** (`integration_connections`) is a user's link to
another service, one per user and provider: the external account's id and
name, the granted scopes, the access and refresh tokens AES-GCM encrypted with
`INTEGRATION_TOKEN_KEY`, when the access token expires, a `status`
(`connected` or `needs_reconnect`), the last sync and error, and per-provider
`settings` (Google Calendar's holds `calendar_id`, the Levitate calendar it
made in the user's account). `integration_oauth_states` records the OAuth states a connect flow
has used, so each is accepted once. Account deletion removes both.

Writing scheduled workouts to Google Calendar keeps `google_calendar_events`
(per connection and scheduled workout: the calendar, event id, last `etag`,
a hash of what was written and the date it was written for) and
`google_calendar_sync_queue` (users whose calendar needs writing, with a
version, the next attempt and a worker's lease). Triggers on
`scheduled_workouts`, `workouts`, `workout_exercises`, `workout_sections` and
`workout_logs` queue a connected user when something their events show
changes. `google_calendar_watches` (one per connection) holds what reading
changes back needs: the calendar's sync token, the push channel Google
notifies (its id, a hash of its token, Google's resource id and expiry) and
when either side last changed.

## Planning

| Table | Holds |
| --- | --- |
| `scheduled_workouts` | A workout on a calendar date, optionally at a `start_time`, optionally from a program enrollment |
| `queued_workouts` | The This Week list: workouts to do this week, with a target count, optional weekdays, and a weekly repeat that a background job rolls over each Sunday |
| `recurring_workouts`, `weekly_queue_items`, `weekly_queue_seeded` | The weekly queue filled from recurring workouts |
| `progressions` | A multi-week program: its weeks and their workouts are in `structure`. Versioned by `root_id` and `version`, like workouts |
| `progression_enrollments` | A user's run through a progression from a start date, with its status and the last week scheduled |
| `coach_notes` | Notes and open threads kept for a user's coaching conversations |

## Social

`user_follows` (follows and follow requests), `activity_posts` with
`activity_post_reactions` and `activity_post_comments` (the feed),
`invites` and `invite_redemptions`, `user_blocks`, `user_reports`, and the
workout-together tables `together_sessions`, `together_participants`,
`together_set_events` and `together_set_bumps`.

Coaching: `coach_profiles` (the coaches directory), `coach_client_relationships`
and `coach_messages`.

## Operations

`bug_reports` and `crash_reports` (sent from the apps), `admin_user_actions`
(the audit trail of admin changes to accounts), `studies` and `study_tags`
(the science library), `home_daily_messages`, and `user_entitlements`.

A few tables in a migrated database are not read by the API: backups taken by
data migrations, and tables of features the API does not serve.
