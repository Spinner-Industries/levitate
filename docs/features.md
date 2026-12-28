# Features

What Levitate does, by area. Every feature is free to every signed-in user;
the only role is admin, for the catalog and moderation tools. The API routes
behind each feature are in [`openapi.yaml`](../levitate/api/openapi.yaml),
grouped by the same areas as its tags.

## Workouts (iOS: Train)

- **Build workouts** from sections (warm-up, main, cool-down) of exercises,
  supersets done in rounds, and *choice* groups where the athlete picks one.
  An entry can name an exercise or be a slot that fills itself from a
  movement, an exercise family or a body area.
- **Prescribe each set:** set type, rep range or duration, target weight,
  target RIR or RPE, tempo and rest. Timer, distance, interval and cardio
  entries have prescriptions of their own. Exercises can list alternatives,
  a photo and a video.
- **Versions.** Every edit saves a new version; the history can be viewed and
  an earlier version restored. Logs keep pointing at the version performed.
- **Adaptive mode.** Turned on per workout, the API suggests the next
  session's loads from the RIR logged, offers deloads, and offers
  substitutions when an exercise hurts.
- **Copy** catalog workouts and exercises into your own, or add catalog
  workouts to your library unchanged.

## Training sessions

- Two modes: **You Lead**, the whole workout on one screen, and **App Leads**,
  one step at a time with set, rest and setup timers and the exercise video.
- Log weight, reps, duration, distance, band and RIR or RPE per set, with
  separate left and right values for one-sided sets. The last session's sets
  prefill the inputs. A plate calculator, a gym picker, per-exercise notes and
  an optional readiness check-in (sleep, soreness, energy) are on hand.
- Change whether an exercise is done on both sides together, each side
  separately or one side only. The choice is remembered per exercise, and
  later sessions of any workout start with it.
- **Free-form sessions** log without a workout.
- **Pain logging** against an injury, from any exercise.
- On finishing, new **personal records** and **badges** are shown.
- The running session appears as a **Live Activity**.
- **Workout together:** start a session, invite friends or share a code, and
  train on a shared clock with each other's sets shown live.

## Planning (iOS: Home and Train)

- **Home** opens on a hero card: today's workout with a full-width Start, or
  the workout in progress with Resume. Under it are today's other workouts,
  cards for due checkpoints and the weekly weigh-in, and this week's plan.
- **This Week:** a list of workouts to do this week, each with a target count
  and optional weekdays, repeating weekly if wanted. An entry can be put on a
  calendar day or skipped for a day.
- **Calendar:** workouts scheduled on dates, each with an optional start time
  (set when scheduling, changed or cleared with Change Day or Time; on the
  web, on each day of `/plan/week`), and the history of past sessions.
- **Google Calendar:** connected from Integrations, every scheduled workout
  from a week ago to 60 days ahead appears on a calendar named **Levitate** in
  the user's Google account: a timed event lasting the workout's estimate when
  it has a start time, an all-day event otherwise, with the workout's sections
  and exercises and a link back, and a ✓ once it is logged. It works both
  ways: moving the event to another day or time moves the workout, deleting it
  unschedules the workout, and other edits (title, description, length) are
  put back. Levitate writes only to that calendar and reads nothing else.
  Disconnecting asks whether to delete the calendar too. A calendar kept is
  left as it is: connecting again later makes a new Levitate calendar, and
  the old one, with its events, stays until the user deletes it.
- **Progressions:** multi-week programs of workouts. Make your own or start
  one from the library; starting one puts its weeks on the calendar a week
  at a time.
- **Fitness goals** with categories and target dates, and a schedule
  suggestion based on how many planned sessions were completed.

## Progress (iOS: Progress)

- An overview of this week's sessions and volume, recent records and the
  bodyweight trend.
- **Strength:** each movement's estimated one-rep max over time, with a trend
  that is only called up or down when it is larger than the athlete's typical
  session-to-session variation.
- **Records and badges**, per exercise.
- **Reports:** volume, sets and sessions by week or month, exportable as CSV.
- **Checkpoints:** a fixed-load test of reps to failure for one lift per
  slot (lower, upper push, upper pull), repeated at intervals to measure
  progress.
- **Bodyweight** entries, and **injuries** with their pain history. Injury
  suggestions appear when the server is configured with a model command.
- **Activities:** things done outside a workout (a ride, a day of climbing),
  in Train → History beside logged sessions and marked apart from them, and on
  the web week planner. A manual one can be added, edited and deleted; one
  added offline waits on the device and is sent once, and history keeps the
  last list for offline use.
- **Integrations** (Profile → Settings → Integrations; web
  `/settings/integrations`): the services an account can connect, each with
  its state, Connect and Disconnect. One a deployment is not configured for says "Not set up here".
  A connected Google Calendar (Google's "Continue with Google" button) names
  the Google account, says workouts go on the Levitate calendar, and when it
  last synced.
- **Strava**: **Connect with Strava** (Strava's own button) signs in at
  Strava, in an in-app browser on iOS, and comes back to Integrations saying
  which athlete was connected, or why not (consent declined, the activity
  permission unticked, the sign-in too old). A choice before connecting also
  imports the activities kept private on Strava.
  - **What is imported:** the last 90 days on connect, newest first (the card
    says so and counts them while it runs), then each activity as it is
    uploaded, changed or deleted on Strava. For each: its name, sport (the
    nearest Levitate sport, else Other), start time and day, elapsed and
    moving time, distance and elevation gain. Each imported activity links
    back with **View on Strava** on the week planner, in iOS history and on
    its detail screen.
  - **What is not:** no GPS streams or maps, heart rate, photos, kudos or
    comments. Imported activities are seen only by their owner.
  - The user's own notes on an imported activity survive Strava's changes;
    the rest follows Strava. One deleted in Levitate is not imported again.
  - **Disconnecting** (Integrations → Disconnect, or revoking Levitate in
    Strava's settings) stops the import and removes Levitate's access.
    Activities already imported stay; delete any that are no longer wanted.

## Library (iOS: Library; web)

- Catalog workouts, progressions and exercises to browse, filter and copy.
- The **exercise encyclopedia** on the web (`/exercises`, `/movements`):
  movements with muscles, instructions, cues, common mistakes, sources and
  related movements. Signed-in users propose edits, which an admin reviews;
  each movement keeps its revision history, and contributors have public
  pages with their reputation.
- The **science library** of research summaries, in the app and on the web
  (`/science`).
- The **coaches directory**: coach profiles, and a request to connect.

## Your own catalog items

Make private movements, exercises, band types, machine types and gyms, and
submit any of them to the shared catalog for review. A gym's members can
suggest the equipment it has. Anyone can flag a catalog movement, exercise,
band type or machine type as wrong.

In the iOS app a gym from the shared catalog also shows its members **gym
stats**: how many members it has, sessions a week, busiest times, and top
exercises and machines. They are totals with no names, each shown only with at
least five members behind it, and a switch in Public Profile leaves a user's
activity out. A gym's member count in the shared catalog leaves out the same
users.

## Social

- Public profiles with a handle, photo and bio; follows, with approval if the
  profile asks for it; finding people by name.
- A **feed** of friends' finished workouts, with fist bumps and comments, and
  an opt-in public card for a workout that can be shared as a link
  (`/w/{id}` on the web).
- A friends-only **weekly board**.
- **Invites** by link or code, and **sharing a workout** with a friend, who can
  accept a copy.
- **Blocking and reporting** users and content.
- **Push notifications**, with a preference for each kind.

## Coaching

A user can connect with a coach from the directory, accept a coach's
invitation, message their coach, and keep the workouts and programs a coach
assigned, which stay on their calendar.

## Account

- **Sign in with Apple** on iOS and the web.
- In the iOS app, **Profile** opens with a card of the user's public profile
  and follow counts, hidden while a workout is in progress; the gear opens
  **Settings**.
- Profile and preferences, terms acceptance, and **account deletion**, which
  also revokes the Apple sign-in.
- **Documents:** upload PDFs, images and text files to keep with the account.
- **Bug reports** with an optional screenshot, sent from the app, and crash
  reports.

## Admin

Admins see extra tools in the iOS app (Profile → Settings → Admin) and on the
web (`/admin`): editing the catalog and its figures, reviewing submissions,
revisions, flags, suggestions and media, archived and permanently deleted
catalog items, users (role, suspension, deletion), user reports, bug and
crash reports, coach listings, and the science library.
