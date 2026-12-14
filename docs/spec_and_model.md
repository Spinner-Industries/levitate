# Levitate — Specification & Data Models

A native iOS fitness app + companion web knowledge base. The iOS app lets users build workouts, log sessions, and follow programs. The web app is a community-driven exercise encyclopedia — users create, edit, and moderate exercise content through a structured revision system.

---

## Table of Contents

1. [Platform & Stack](#platform--stack)
2. [iOS App](#ios-app)
   - [App Entry Point](#app-entry-point)
   - [State Management](#state-management)
   - [Workout Session Modes](#workout-session-modes)
   - [View Hierarchy](#view-hierarchy)
   - [Views — Detail](#views--detail)
   - [Movement Library Seed Data](#movement-library-seed-data)
   - [Progression System](#progression-system)
   - [Sync Architecture](#sync-architecture)
   - [Persistence](#persistence)
   - [User Tiers](#user-tiers)
   - [Key Workflows](#key-workflows)
   - [Notable Edge Cases](#notable-edge-cases)
3. [Web App](#web-app)
   - [Overview](#web-app-overview)
   - [Exercise Lifecycle](#exercise-lifecycle)
   - [Content Requirements](#content-requirements)
   - [Content Rules](#content-rules)
   - [Web App Responsibilities](#web-app-responsibilities)
   - [Moderation System](#moderation-system)
   - [Revision Workflow](#revision-workflow)
   - [SEO / Public Pages](#seo--public-pages)
4. [Data Models](#data-models)
   - [What's Different from V1](#whats-different-from-v1)
   - [Movement (Enhanced)](#movement-enhanced)
   - [MovementRevision](#movementrevision)
   - [MovementSource](#movementsource)
   - [MovementVote](#movementvote)
   - [MovementRelation](#movementrelation)
   - [ContributorReputation](#contributorreputation)
   - [Exercise Variants](#exercise-variants)
   - [Workout & Logs](#workout--logs)
   - [Progression System Entities](#progression-system-entities)
   - [Reference Data](#reference-data)
   - [Catalog & Community](#catalog--community)
   - [Entity Relationships (ER Diagram)](#entity-relationships-er-diagram)
   - [Workout Session (In-Memory)](#workout-session-in-memory)
   - [User & Auth State](#user--auth-state)
   - [Versioning Pattern](#versioning-pattern)
   - [Sync Architecture Diagrams](#sync-architecture-diagrams)
   - [Catalog Submission Flow](#catalog-submission-flow)
   - [Progression Flow](#progression-flow)
5. [Backend API](#backend-api)

---

## Platform & Stack

### iOS App
- **Platform:** iOS 16+ (NavigationStack)
- **UI:** SwiftUI
- **Data:** Core Data (offline-first) + centralized API backend
- **Pattern:** MVVM-lite — `ObservableObject` view models, `@FetchRequest` for reactive data
- **Auth:** auth-kit — Sign in with Apple → backend JWT in Keychain
- **Networking:** `APIClient` from auth-kit, extended with app-specific endpoints and a `put` helper
- **Dependencies:** auth-kit (local Swift package), Apple native frameworks only
- **Backend:** Go REST API (Chi router, PostgreSQL, pgx v5, JWT auth)

### Web App
- **Platform:** Web (browser)
- **Purpose:** Community-driven exercise encyclopedia — create, moderate, and version-control exercise content
- **Users:** Anyone can browse; registered users can contribute; trusted users and admins moderate
- **Backend:** Shared Go API with additional web-specific routes

---

## iOS App

### App Entry Point

`LevitateApp.swift` — calls `AuthKit.configure(apiBaseURL:keychainKey:)` at launch, initialises `PersistenceController.shared`, creates `UserSession` and `WorkoutSession` as `@StateObject`, injects the managed object context and `SyncEngine` as environment objects, and presents `RootView`.

`RootView` checks `AuthManager.shared.isSignedIn`:
- **Unauthenticated:** full-screen `SignInView` (from auth-kit)
- **Authenticated:** 5-tab `TabView` (`MainTabView`, order and names from #2371)
  1. **Home** — `HomeView`: today and this week's plan
  2. **Train** — `TrainView`: Workouts, Progressions, Upcoming, History, Exercises, Movements
  3. **Progress** — `ProgressOverviewView`: this week, recent records, bodyweight, and links to Strength, Records & Badges, Reports, Checkpoints and Bodyweight
  4. **Library** — `MarketplaceView`: Workouts, Progressions, Coaches
  5. **Profile** — `ProfileView`

Core Data container name: `Levitate`. Lightweight migration enabled. All entities use UUID primary keys.

Key design points:

**Sync fields** — every entity carries `updatedAt`, `needsSync`, `isDeletedLocally` for offline-first sync.

**`userID` scoping** — every entity carries a `userID: UUID` FK matching the authenticated user's `users.id` (the JWT `sub` claim). Required on every entity in both Core Data and the backend DB.

**Append-only versioning** — `Workout`, `ExerciseSet`, `ExerciseTimer`, `ExerciseDistance`, and `Progression` use `rootId + version`. Edits create a new row; old rows are never mutated. Logs point to the specific version that existed at session time.

---

### State Management

#### WorkoutSession (ObservableObject)

Manages the active session entirely in memory. Persists to Core Data only on "Finish". Supports two modes.

```swift
var mode: SessionMode          // .youLead | .appLeads
var items: [WorkoutItem]
var currentItemIndex: Int
var supersetRotationIndex: Int
var pendingSetLogs:      [UUID: [SetLog]]
var pendingTimerLogs:    [UUID: [TimerLog]]
var pendingDistanceLogs: [UUID: [DistanceLog]]
var exerciseNotes:       [UUID: String]
var workoutSeconds:      Int
var exerciseSeconds:     Int
var countdownRemaining:  Int
var isCountingDown:      Bool
var isResting:           Bool
var restTimeRemaining:   Int
var currentSetNumber:    Int
```

Key methods: `start(workout:mode:gym:)`, `logSet(...)`, `logTimer(...)`, `logDistance(...)`, `beginRest(duration:)`, `skipRest()`, `nextExercise()`, `previousExercise()`, `addExercise(_:)`, `removeExercise(_:)`, `skipExercise()`, `finish() → WorkoutLog`

`finish()` sequence:
1. Create `WorkoutLog(id, date: now, durationSeconds, sessionMode, workout, gym?)`
2. For each exercise with at least one pending log entry: create `SetLog` / `TimerLog` / `DistanceLog` records linked to the log and to the specific exercise version
3. `context.save()`

#### UserSession (ObservableObject)

Wraps auth-kit's `AuthManager`. Manages the user profile. There is no tier or
level to check (ADR 069); `isAdmin` is the only role check views make.

```swift
class UserSession: ObservableObject {
    @Published var profile: UserProfile?
    var isAdmin: Bool { profile?.role == .admin }
}

struct UserProfile: Codable {
    var id: UUID          // mirrors JWT sub — users.id
    var name: String
    var email: String
    var role: UserRole    // user | admin
    var createdAt: String
}
```

`UserProfile` persisted to `UserDefaults` key `"userProfile_v2"`.

---

### Workout Session Modes

Every workout has a `defaultSessionMode` ("youLead" or "appLeads"). Users can override at start time.

#### You Lead
All exercises shown simultaneously. User logs sets in any order. Rest timing is self-directed.

Each section header has a small play button that runs that section in App Leads (ADR 062): App Leads opens full-screen on just that section's exercises, at its first unlogged set, with no setup countdown. It logs into the same session and saves no log of its own; when the section's last set is logged, or the user taps **Back to list**, the list takes the sets back, keeps any rest still running on its own rest pane, saves the draft, and scrolls to the next section with sets left. The button is hidden on a skipped section and on one with nothing left to log, and is drawn filled when more than half of the section's exercises are timer or interval exercises. A combined session has one on every section. Whoever edits the workout can set each section's **How it runs** in Section Settings: *Athlete's choice* (the default), *Guided* or *Self-paced* (`workout_sections.session_mode`: null, `appLeads`, `youLead`). The workout detail and Marketplace detail show a **Guided** or **Self-paced** chip on the section's header. In the session a Self-paced section has no play button, and a Guided one has a filled play button labelled **Guided**. When the athlete reaches a Guided section (it is first, or every section before it is done, skipped or optional), a "Guided section: <name>" card offers **Start now** and **Stay in list** and opens App Leads for it after a 3-second countdown. The card shows at most once per section per session, and the sections already offered are saved in the draft, so resuming doesn't offer them again; the play button stays, and **Back to list** always works. Whole-workout App Leads chosen at Start guides every section whatever its mode. The session is still one You Lead session: one clock, one draft, one Live Activity, and its log saves with `session_mode = 'youLead'` and every set from both views.

| Action | `full` | `reorder` | `skipOnly` |
|---|---|---|---|
| Log a set | ✅ | ✅ | ✅ |
| Skip exercise | ✅ | ✅ | ✅ |
| Reorder | ✅ | ✅ | ❌ |
| Add exercise | ✅ | ❌ | ❌ |
| Remove exercise | ✅ | ❌ | ❌ |

#### App Leads
One exercise at a time. `Movement.videoURL` plays in the background. After each set, a rest timer counts down automatically using `ExerciseSet.restDuration ?? Workout.defaultRestDuration`. Skip rest available. Auto-advances to next set or exercise on completion.

App Leads is free: the mode picker offers it to everyone.

---

### View Hierarchy

```
(The original tab design. The current tabs are listed above: My Routines and
MySchedule are now Train, Marketplace is Library, and Coach lives in Profile.)

LevitateApp
└─ RootView
   ├─ [Unauthenticated] SignInView (auth-kit)
   └─ [Authenticated] TabView
      ├─ [Tab 1] MyRoutines
      │   ├─ Section: Workouts
      │   │   ├─ Sub-section: Professional Workouts (trainer-assigned or purchased)
      │   │   │   └─ List<Workout> → WorkoutDetailView
      │   │   ├─ Sub-section: Custom Workouts (workoutType == "personalized")
      │   │   │   └─ List<Workout> → WorkoutDetailView
      │   │   └─ "+" toolbar → Sheet: AddWorkoutView
      │   ├─ Section: Progressions
      │   │   ├─ Sub-section: Enrolled Progressions
      │   │   │   └─ List<ProgressionEnrollment> → ProgressionEnrollmentView
      │   │   │       └─ Reminder banner → ScheduleWeekSheet
      │   │   └─ Sub-section: Custom Progressions (source == "custom")
      │   │       └─ List<Progression> → ProgressionDetailView
      │   └─ Section: Custom Exercises (isCustom == true movements)
      │       ├─ Category filter bar
      │       ├─ List<Movement> → MovementDetailView → EditMovementView
      │       └─ "+" toolbar → AddMovementView
      │
      ├─ [Tab 2] Coach (Pro only)
      │   ├─ Section: My Pro Workouts → WorkoutDetailView
      │   │   └─ "+" toolbar → AddWorkoutView (type defaults to "professional")
      │   ├─ Section: My Pro Progressions → ProgressionDetailView
      │   │   └─ "+" toolbar → AddProgressionView
      │   └─ Section: Clients
      │       ├─ List<CoachClientRelationship> → ClientDetailView
      │       ├─ Pending invites row
      │       └─ "+" toolbar → AddClientSheet
      │
      ├─ [Tab 3] MySchedule
      │   ├─ CalendarView (month/week toggle)
      │   │   └─ Tap day → ScheduledWorkoutDetailView → WorkoutModeView
      │   ├─ Today's Workouts list
      │   └─ "+" toolbar → ScheduleWorkoutSheet
      │
      ├─ [Tab 4] Marketplace
      │   ├─ Segment: Workouts (isMarketplace == true) → WorkoutDetailView
      │   ├─ Segment: Progressions (isMarketplace == true) → ProgressionDetailView
      │   └─ Segment: Exercises (catalog) → MovementDetailView
      │
      └─ [Tab 5] ProfileView
          ├─ Edit profile
          ├─ NavigationLink → GymManagementView
          ├─ NavigationLink → BandTypeManagementView
          ├─ NavigationLink → MachineTypeManagementView
          ├─ NavigationLink → CoachInviteView
          └─ Admin section
              ├─ CatalogReviewQueueView (badge: open submission + flag count)
              ├─ CatalogMovementAdminView
              ├─ CatalogMachineAdminView
              ├─ CatalogBandAdminView
              └─ WeightTypeAdminView
```

`FeatureMatrixView` remains declared for the deferred paywall, but is not
reachable from `RootView` or `MainTabView`. The RevenueCat dependency and
`UpgradeSheet` are excluded from the 1.0.0 client and must be reintroduced as
part of a future paid release.

---

### Views — Detail

#### MyScheduleView
- Month/week calendar showing `ScheduledWorkout` entries by date
- Completion indicator on days with a finished `WorkoutLog`
- Tap day → `ScheduledWorkoutDetailView`
- "+" toolbar → `ScheduleWorkoutSheet` (pick any workout + date)
- Today's Workouts section below calendar

#### WorkoutDetailView
- Exercises grouped by section (warmup / main / cooldown)
- Exercise row: movement name, type badge, photo thumbnail (if `hasPhoto`), video link (if `videoURL` set), suggested sets/reps
- Swipe to delete, tap to edit (gated by `editPermission`)
- Setup time + default rest duration shown in details section
- "Add Exercise" → `AddExerciseView` (`editPermission == "full"` only)
- "Create Superset" → `SupersetBuilderSheet`
- "Start" → mode picker → `WorkoutModeView`

#### WorkoutModeView (You Lead)
- Full-screen session, all exercises visible
- Per-exercise card: movement name, video thumbnail, section badge, suggested sets/reps, logged sets, input fields by type
- Toolbar: Cancel, elapsed timer, Finish
- Section headers: a play button that runs the section in App Leads (see *You Lead* above)

#### WorkoutModeView (App Leads)
- Full-screen, one exercise at a time with setup countdown before first exercise
- `Movement.videoURL` plays looped in background
- Exercise card shows photo (if `hasPhoto`) and "Watch Video" link (if `videoURL` set)
- "Up next" bar shows the next **set** (not next exercise) — e.g. "Bench Press — Set 2 of 4"
- After each set: rest timer overlay showing the next set up for this exercise
- Setup timer: counts down `workout.setupDuration` before the first exercise begins; "Skip" available
- "Log Set" → rest timer overlay → auto-advance

#### AddWorkoutView
- Fields: name, workout type, default session mode, default rest duration, setup duration (stepper, 0–120s, step 5), notes
- `editPermission` defaults to `"full"` for self-created

#### AddExerciseToWorkoutView / EditWorkoutExerciseView
- Exercise/Movement picker
- Exercise type, section, suggested sets/reps/duration/distance
- Rest duration override
- Notes, photo (camera or photo library), video URL
- All sheets consolidated into a single `.sheet(item:)` to avoid SwiftUI sheet conflicts

#### MovementDetailView
- Name, category, muscle targeted, icon
- Video player if `videoURL` set
- Catalog status badge when `isCustom == true`
- `catalogNote` shown on rejection
- "Submit to Catalog" (when `catalogStatus == "private"` or `"rejected"`)
- "Flag" (catalog items only)

#### WorkoutHistoryView
- All `WorkoutLog` entries reverse-chronological
- Exercises grouped with their typed logs
- Shows versioned workout definition used at completion time

#### ProgressionDetailView / ProgressionEnrollmentView / ScheduleWeekSheet
- Week-by-week accordion of workouts
- User schedules weeks at their own pace
- Reminder banner when current week is done and more weeks remain

#### GymManagementView
- List of `Gym` records; add (name + address), swipe to delete

#### BandTypeManagementView / MachineTypeManagementView
- User's reference data with catalog status badges
- "Submit to Catalog" and "Flag" actions

#### CatalogReviewQueueView (Admin)
- Four-segment view: Movements / Machines / Bands / Flags
- Tap submission → `CatalogSubmissionReviewView` (Approve / Reject with note)
- Tap flag → `CatalogFlagReviewView` (No action / Edit item / Remove from catalog)

#### CoachView
- My Pro Workouts, My Pro Progressions, Clients sections
- `AddClientSheet` — search by email → sends `CoachClientRelationship` invite
- `ClientDetailView` — assign workouts/progressions, view client schedule + history

---

### Movement Library Seed Data

The app ships with 100+ catalog movements across 8 categories (`isCustom = false`).

| Category | Sample Movements |
|---|---|
| Chest | Bench Press, Push-up, Cable Crossover, Incline Press |
| Back | Deadlift, Pull-up, Lat Pulldown, Barbell Row |
| Shoulders | Overhead Press, Lateral Raise, Shrug, Face Pull |
| Biceps | Barbell Curl, Hammer Curl, Incline Curl |
| Triceps | Tricep Pushdown, Skull Crusher, Dip |
| Legs | Squat, Leg Press, Lunge, Romanian Deadlift |
| Core | Plank, Crunch, Russian Twist, Ab Wheel |
| Cardio | Run, Row, Jump Rope, Cycling |

---

### Progression System

`Progression` can come from:
- **catalog** — shipped, `isCustom = false`
- **custom** — user-created, `isCustom = true`
- **assigned** — pushed by a trainer to a specific client

`Progression.structure` pins specific workout versions (JSON):

```json
{
  "week1": [
    { "workoutRootId": "uuid", "version": 2, "name": "Upper Body Pull" },
    { "workoutRootId": "uuid", "version": 1, "name": "Lower Body Push" }
  ],
  "week2": [...]
}
```

---

### Sync Architecture

Offline-first. Core Data written first; network never blocks the UI.

**syncUp** — for each entity where `needsSync == true`:
- `isDeletedLocally == true` → `DELETE /entity/{id}` → `context.delete(record)`
- otherwise → `PUT /entity/{id}` with full payload → `needsSync = false`

**syncDown** — for each entity from server since `lastSyncTimestamp`:
- local record exists and `needsSync == true` → skip (local wins)
- otherwise → upsert into Core Data
- update `lastSyncTimestamp`

`SyncEngine` uses `NWPathMonitor` to trigger sync on connectivity restore and app foreground.

---

### Persistence

| Mechanism | Key / Container | Content |
|---|---|---|
| API Server | PostgreSQL | All structured app data (source of truth) |
| Core Data | `Levitate` | Local offline-first cache + dirty queue |
| Keychain | `"com.yourcompany.levitate.jwt"` | JWT (managed by auth-kit) |
| UserDefaults | `"userProfile_v2"` | JSON-encoded `UserProfile` |
| UserDefaults | `"weightUnit"` | `"kg"` or `"lbs"` |
| UserDefaults | `"lastSyncTimestamp"` | ISO8601 date of last successful sync-down |

---

### User Tiers

There are none. Every feature is free for every signed-in user (ADR 069,
superseding the Free / Plus / Coach levels of ADR 064 and the paid tiers of
ADR 011). The one role check left is **admin**, for admin work only:
reviewing and approving catalog submissions, editing catalog movements
directly, and managing users and their content.

`user_entitlements` and its related tables stay in the database, and an admin
can still set grants on `/admin/users`, but no route, screen or control reads
them to decide what a user may do.

---

### Key Workflows

**Create and run a workout (You Lead)**
1. Train → "+" → `AddWorkoutView` → save
2. `WorkoutDetailView` → add exercises, organise sections, optionally group supersets
3. "Schedule" → pick date → `ScheduledWorkout` created
4. My Schedule → tap day → "Start" → mode picker → `WorkoutModeView`
5. Log sets; "Finish" → `WorkoutLog` + typed logs saved

**Run a workout (App Leads)**
1. Workout appears in Marketplace (`editPermission = "skipOnly"` or `"reorder"`)
2. "Start" → mode defaults to App Leads
3. Setup countdown → each exercise auto-advances with rest timer
4. Finish → log saved against pinned exercise versions

**Enroll in a progression**
1. Marketplace → Progressions → "Start Program" → `ProgressionEnrollment` created
2. Tap enrollment → "Schedule Week 1" → assign workouts to dates → `ScheduledWorkout` records created
3. Reminder appears when week is done → schedule week 2

**Submit a movement to the catalog**
1. Create custom movement → `catalogStatus = "private"`
2. `MovementDetailView` → "Submit to Catalog" → `catalogStatus = "pending"`
3. Admin approves → `isCustom = false`, visible to all users
4. Or rejected → submitter sees note, can revise and resubmit

---

### Notable Edge Cases

**Versioning on edit:** editing any field creates a new row. UI always resolves `WHERE root_id = ? ORDER BY version DESC LIMIT 1`.

**Supersets:** exercises sharing `supersetGroupID` rotate in App Leads mode. `supersetRotationIndex` tracks position within the superset.

**Exercise photo/video:** stored as `BYTEA` in PostgreSQL (photos) and `TEXT` (video URLs). Served via public endpoint `/workout-exercises/{exerciseId}/photo`. No cloud storage required.

**Catalog approval transition:** when approved, server sets `isCustom = false` and removes `userID` scoping. Submitter's local record updated in place on next sync — no duplicate.

**Catalog item removal via flag:** movement row still exists as `isCustom = true, catalogStatus = "private"`. Existing workouts and logs are not broken.

---

## Web App

### Web App Overview

The web app turns the exercise catalog into a structured, community-driven knowledge base — similar to Wikipedia but purpose-built for fitness. Content is user-generated, flows through a revision/moderation system, and is fully version-controlled.

The system separates responsibilities:
- **Consumption:** mobile app (browse, follow workouts, view instructions, suggest edits)
- **Creation and moderation:** web app (full editing tools, revision review, source management)

### Exercise Lifecycle

1. User creates or edits an exercise → creates a **pending revision**
2. Revision enters the review queue
3. Reviewer approves or rejects (with note)
4. Approved revision becomes the live version
5. Full revision history is preserved permanently

### Content Requirements

To be published, an exercise must include:
- Description
- Instructions (step-by-step, structured array — not plain text)
- At least one media asset (video or image)
- Primary muscle group
- Category

### Content Rules

**Instructions format:** stored as structured JSON steps (array), not freeform text.

**Claims & sources:** basic descriptive claims allowed without citation. Performance or health claims require at least one source linked via `MovementSource`.

**Duplicate prevention:** system checks for similar exercises before allowing new entries.

**Variations:** exercises are linked via `MovementRelation` instead of duplicated.

### Web App Responsibilities

- Create and edit exercises (all structured fields)
- Submit revisions with change summaries
- Review queue and moderation tools for trusted users and admins
- Source management (add, verify, link sources to claims)
- Version history UI with structured diffs between revisions
- Contributor reputation dashboard

### Moderation System

| Role | Permissions |
|---|---|
| New User | Suggest edits (creates pending revision) |
| Trusted User | Approve low-risk edits; reject with note |
| Admin | Full moderation control; direct edits; remove from catalog |

Trust level is derived from `ContributorReputation.score` (thresholds TBD) and can also be set manually by admins.

### Revision Workflow

- Each edit creates a `MovementRevision` with `status = "pending"`
- Reviewers see a structured diff against the current approved revision
- Reviewer adds a `changeSummary` note when approving or rejecting
- Approved revision becomes `currentRevisionId` on the Movement
- Rejected revisions stay in history — submitter can revise and resubmit
- Trusted users can approve low-risk edits (description, cue corrections); structural changes (muscle groups, category) always require admin review

### SEO / Public Pages

Each exercise has a canonical public URL: `/exercises/{slug}`

Public page includes:
- Overview and description
- Step-by-step instructions
- Primary + secondary muscles worked (with diagram)
- Common mistakes
- Form cues
- Variations (linked `MovementRelation` entries)
- Sources / citations
- Edit history link

---

## Data Models

### What's Different from V1

| Area | V1 | V2 |
|---|---|---|
| Exercise definition | Single `Exercise` entity | Three typed variants: `ExerciseSet`, `ExerciseTimer`, `ExerciseDistance` |
| Movement library | Name is a plain string per workout | `Movement` is a first-class entity — reusable, with revision history |
| Session logging | `ExerciseLog` + `SetEntry` (dual-purpose fields) | Three typed log entities |
| Band/machine tracking | Free-text fields on `SetEntry` | `BandType` and `MachineType` as reference entities |
| Progression definition | Static Swift structs | `Progression` is a Core Data entity |
| Progression scheduling | Auto-generated all workouts upfront | Lightweight header + user-driven `ScheduledWorkout` per day |
| Workout editing | Mutates existing row | Append-only: edits create a new row |
| Movement content | Name + category + video | Full structured content with revisions, sources, votes, and relations |

All entities include three sync-tracking fields:

| Field | Type | Default | Notes |
|---|---|---|---|
| `updatedAt` | Date? | now | Set on every mutation |
| `needsSync` | Bool | true | Cleared after successful sync-up |
| `isDeletedLocally` | Bool | false | Soft-delete flag |

---

### Movement (Enhanced)

The Movement is the canonical library entry for an exercise. It is reusable across workouts and drives the web knowledge base.

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `name` | String | |
| `slug` | String | URL-safe identifier for public pages (`/exercises/{slug}`) |
| `category` | String | Chest \| Back \| Shoulders \| Biceps \| Triceps \| Legs \| Core \| Cardio |
| `primaryMuscle` | String | Primary muscle group — used for Marketplace filter |
| `secondaryMuscles` | [String] | JSON array |
| `equipment` | [String] | JSON array — e.g. barbell, cable, bodyweight |
| `description` | String | Overview paragraph |
| `instructions` | JSON | Structured array of step objects (not freeform text) |
| `commonMistakes` | String | |
| `cues` | String | Form cues and coaching notes |
| `difficulty` | String | Beginner \| Intermediate \| Advanced |
| `icon` | String | SF Symbol name (used in iOS app) |
| `videoURL` | String | Demo video for App Leads mode and web pages |
| `photo` | BYTEA | Exercise-specific photo (stored on API server) |
| `isCustom` | Bool | false = catalog, true = user-created |
| `catalogStatus` | String | private \| pending \| approved \| rejected \| null (admin-created) |
| `catalogNote` | String | Admin's note shown to submitter on rejection |
| `status` | String | draft \| review \| published \| deprecated (web lifecycle) |
| `currentRevisionId` | UUID | FK → MovementRevision — the currently live revision |
| `updatedAt` | Date | |
| `needsSync` | Bool | |
| `isDeletedLocally` | Bool | |

---

### MovementRevision

Tracks every edit to a Movement. Edits create a new revision; the current approved revision becomes live via `Movement.currentRevisionId`.

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `movementId` | UUID | FK → Movement |
| `version` | Int | Monotonically incrementing |
| `description` | String | Full description at this revision |
| `instructions` | JSON | Structured steps at this revision |
| `commonMistakes` | String | |
| `cues` | String | |
| `changeSummary` | String | Submitter's explanation of what changed and why |
| `createdBy` | UUID | FK → users.id |
| `createdAt` | Date | |
| `status` | String | pending \| approved \| rejected |
| `reviewedBy` | UUID | FK → users.id — null until reviewed |
| `reviewedAt` | Date | null until reviewed |
| `reviewNote` | String | Reviewer's note to submitter (on rejection or approval) |

**Migration note:** existing Movement records should be backfilled into a first approved `MovementRevision`. `Movement.currentRevisionId` should be set accordingly.

---

### MovementSource

Citations linked to a Movement. Performance or health claims require at least one source.

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `movementId` | UUID | FK → Movement |
| `type` | String | study \| article \| expert \| textbook |
| `title` | String | |
| `author` | String | |
| `url` | String | |
| `publisher` | String | |
| `publishedAt` | Date | |
| `isVerified` | Bool | Admin-verified source |
| `addedBy` | UUID | FK → users.id |

---

### MovementVote

Community voting on Movement quality.

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `movementId` | UUID | FK → Movement |
| `userId` | UUID | FK → users.id |
| `value` | Int | +1 or -1 |

One vote per user per movement. Score aggregated server-side for display.

---

### MovementRelation

Links exercises that are variations, regressions, or progressions of each other instead of duplicating content.

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `parentMovementId` | UUID | FK → Movement |
| `childMovementId` | UUID | FK → Movement |
| `type` | String | variation \| regression \| progression |

---

### ContributorReputation

Tracks user contribution history for trust-level calculation.

| Field | Type | Notes |
|---|---|---|
| `userId` | UUID PK | FK → users.id |
| `score` | Int | Computed from accepted/rejected edits and flags |
| `acceptedEdits` | Int | |
| `rejectedEdits` | Int | |
| `flagsReceived` | Int | Flags received on this user's contributions |

---

### Exercise Variants

Three typed exercise entities replace V1's single `Exercise`. All link to a `Movement` and belong to a `Workout`.

**ExerciseSet** — Sets & reps

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | Unique per version |
| `rootId` | UUID | Stable identity across versions |
| `version` | Int16 | Increments on each edit |
| `sortOrder` | Int16 | |
| `section` | String | warmup \| main \| cooldown |
| `suggestedSets` | Int16 | |
| `suggestedReps` | Int16 | |
| `resistanceType` | String | weight \| machine \| band \| bodyweight |
| `weightType` | String | barbell \| dumbbell \| kettlebell \| landmine \| ezBar \| cablePulley |
| `isBilateral` | Bool | |
| `supersetGroupID` | UUID | null if not in a superset |
| `restDuration` | Int32 | Seconds; null = use `Workout.defaultRestDuration` |
| `notes` | String | |
| `photo` | BYTEA | Exercise-specific photo (stored on API server) |
| `videoURL` | String | |
| `hasPhoto` | Bool | Computed — `photo IS NOT NULL AND octet_length(photo) > 0` |
| `updatedAt` | Date | |
| `needsSync` | Bool | |
| `isDeletedLocally` | Bool | |

**ExerciseTimer** — Timed sets

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `rootId` | UUID | |
| `version` | Int16 | |
| `sortOrder` | Int16 | |
| `section` | String | |
| `suggestedDuration` | Int32 | Seconds |
| `suggestedSets` | Int16 | |
| `suggestedWeight` | String | Optional hint e.g. "20kg" |
| `resistanceType` | String | null if pure cardio |
| `weightType` | String | null if not weight |
| `isBilateral` | Bool | |
| `supersetGroupID` | UUID | |
| `restDuration` | Int32 | |
| `notes` | String | |
| `updatedAt` | Date | |
| `needsSync` | Bool | |
| `isDeletedLocally` | Bool | |

**ExerciseDistance** — Distance-based

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `rootId` | UUID | |
| `version` | Int16 | |
| `sortOrder` | Int16 | |
| `section` | String | |
| `suggestedDistance` | Double | |
| `distanceUnit` | String | m \| km \| miles |
| `suggestedSets` | Int16 | |
| `notes` | String | |
| `updatedAt` | Date | |
| `needsSync` | Bool | |
| `isDeletedLocally` | Bool | |

---

### Workout & Logs

**Workout**

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | Unique per version |
| `rootId` | UUID | Stable identity across versions |
| `version` | Int16 | |
| `name` | String | |
| `createdAt` | Date | |
| `workoutType` | String | personalized \| professional |
| `defaultSessionMode` | String | youLead \| appLeads |
| `defaultRestDuration` | Int32 | Seconds between sets for App Leads |
| `setupDuration` | Int32 | Seconds of countdown before first exercise (0 = none) |
| `editPermission` | String | full \| reorder \| skipOnly |
| `isMarketplace` | Bool | |
| `notes` | String | |
| `owner` | String | |
| `price` | Double | |
| `updatedAt` | Date | |
| `needsSync` | Bool | |
| `isDeletedLocally` | Bool | |

**WorkoutLog**

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `scheduledWorkoutId` | UUID | Optional FK — links back to the ScheduledWorkout it fulfilled |
| `date` | Date | |
| `durationSeconds` | Int32 | |
| `sessionMode` | String | youLead \| appLeads — which mode was used |
| `notes` | String | |
| `updatedAt` | Date | |
| `needsSync` | Bool | |
| `isDeletedLocally` | Bool | |

**SetLog**

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `setNumber` | Int16 | |
| `weight` | Double | null for bodyweight or band |
| `weightUnit` | String | kg \| lbs |
| `reps` | Int16 | |
| `bandCompany` | String | |
| `bandColor` | String | |
| `updatedAt` | Date | |
| `needsSync` | Bool | |
| `isDeletedLocally` | Bool | |

**TimerLog**

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `setNumber` | Int16 | |
| `durationSeconds` | Int32 | Actual duration performed |
| `weight` | Double | null if no load |
| `weightUnit` | String | kg \| lbs |
| `bandCompany` | String | |
| `bandColor` | String | |
| `updatedAt` | Date | |
| `needsSync` | Bool | |
| `isDeletedLocally` | Bool | |

**DistanceLog**

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `setNumber` | Int16 | |
| `distance` | Double | |
| `distanceUnit` | String | m \| km \| miles |
| `durationSeconds` | Int32 | null if not recorded |
| `updatedAt` | Date | |
| `needsSync` | Bool | |
| `isDeletedLocally` | Bool | |

---

### Progression System Entities

**Progression**

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | Unique per version |
| `rootId` | UUID | |
| `version` | Int16 | |
| `name` | String | e.g. "6-Week Pull-up Program" |
| `description` | String | |
| `goal` | String | e.g. "First unassisted pull-up" |
| `category` | String | upper body \| lower body \| full body \| cardio \| flexibility \| other |
| `difficulty` | String | Beginner \| Intermediate \| Advanced |
| `totalWeeks` | Int16 | |
| `workoutsPerWeek` | Int16 | |
| `source` | String | catalog \| custom \| professional |
| `createdBy` | String | userID of creator |
| `editPermission` | String | full \| reorder \| skipOnly |
| `structure` | JSON | `{week1:[{workoutRootId,version,name},...], ...}` |
| `icon` | String | SF Symbol name |
| `isMarketplace` | Bool | |
| `price` | Double | |
| `updatedAt` | Date | |
| `needsSync` | Bool | |
| `isDeletedLocally` | Bool | |

**ProgressionEnrollment**

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `progressionId` | UUID | Pinned to the version at enrollment time |
| `assignedByUserID` | UUID | null if self-enrolled |
| `startDate` | Date | |
| `status` | String | active \| completed \| paused |
| `lastScheduledWeek` | Int16 | Highest week scheduled so far; 0 if none |
| `updatedAt` | Date | |
| `needsSync` | Bool | |
| `isDeletedLocally` | Bool | |

**ScheduledWorkout** — universal scheduling primitive

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `enrollmentId` | UUID | null if standalone |
| `date` | Date | The day this workout is planned |
| `weekNumber` | Int16 | null if standalone |
| `dayInWeek` | Int16 | null if standalone |
| `updatedAt` | Date | |
| `needsSync` | Bool | |
| `isDeletedLocally` | Bool | |

---

### Reference Data

**BandType**

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `company` | String | e.g. Theraband, Rogue |
| `color` | String | e.g. Green, Red |
| `resistanceLevel` | String | Light \| Medium \| Heavy |
| `swatchHex` | String | UI color swatch |
| `isCustom` | Bool | false = global catalog |
| `catalogStatus` | String | private \| pending \| approved \| rejected |
| `catalogNote` | String | |
| `updatedAt` | Date | |
| `needsSync` | Bool | |
| `isDeletedLocally` | Bool | |

**MachineType**

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `name` | String | e.g. Leg Press |
| `brand` | String | e.g. Life Fitness |
| `baseWeight` | Int32 | Starting load in kg |
| `imageURL` | String | |
| `notes` | String | |
| `isCustom` | Bool | |
| `catalogStatus` | String | |
| `catalogNote` | String | |
| `updatedAt` | Date | |
| `needsSync` | Bool | |
| `isDeletedLocally` | Bool | |

**Gym**

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `name` | String | |
| `address` | String | |
| `notes` | String | |
| `updatedAt` | Date | |
| `needsSync` | Bool | |
| `isDeletedLocally` | Bool | |

---

### Catalog & Community

**CatalogFlag**

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `targetId` | UUID | Polymorphic — Movement, BandType, MachineType, or catalog Exercise |
| `targetType` | String | movement \| band \| machine \| exercise |
| `category` | String? | Exercises only: wrong_video \| wrong_muscles \| wrong_name \| wrong_equipment \| duplicate \| other |
| `reason` | String | duplicate \| incorrect_info \| wrong_category \| inappropriate \| other |
| `notes` | String | Optional detail from the flagger |
| `status` | String | open \| resolved |
| `updatedAt` | Date | |
| `needsSync` | Bool | |
| `isDeletedLocally` | Bool | |

**CoachClientRelationship**

| Field | Type | Notes |
|---|---|---|
| `id` | UUID PK | |
| `coachUserID` | UUID | FK → users.id |
| `clientUserID` | UUID | FK → users.id |
| `status` | String | pending \| active \| declined \| removed |
| `invitedAt` | Date | |
| `acceptedAt` | Date | null until accepted |
| `updatedAt` | Date | |
| `needsSync` | Bool | |
| `isDeletedLocally` | Bool | |

---

### Entity Relationships (ER Diagram)

```mermaid
erDiagram

    Movement {
        UUID   id
        String name
        String slug
        String category
        String primaryMuscle
        String secondaryMuscles   "JSON array"
        String equipment          "JSON array"
        String description
        String instructions       "JSON steps"
        String commonMistakes
        String cues
        String difficulty
        String icon
        String videoURL
        Bool   isCustom
        String catalogStatus      "private | pending | approved | rejected"
        String catalogNote
        String status             "draft | review | published | deprecated"
        UUID   currentRevisionId
        Date   updatedAt
        Bool   needsSync
        Bool   isDeletedLocally
    }

    MovementRevision {
        UUID   id
        UUID   movementId
        Int    version
        String description
        String instructions       "JSON steps"
        String commonMistakes
        String cues
        String changeSummary
        UUID   createdBy
        Date   createdAt
        String status             "pending | approved | rejected"
        UUID   reviewedBy
        Date   reviewedAt
        String reviewNote
    }

    MovementSource {
        UUID   id
        UUID   movementId
        String type               "study | article | expert | textbook"
        String title
        String author
        String url
        String publisher
        Date   publishedAt
        Bool   isVerified
        UUID   addedBy
    }

    MovementVote {
        UUID   id
        UUID   movementId
        UUID   userId
        Int    value              "+1 or -1"
    }

    MovementRelation {
        UUID   id
        UUID   parentMovementId
        UUID   childMovementId
        String type               "variation | regression | progression"
    }

    ContributorReputation {
        UUID   userId
        Int    score
        Int    acceptedEdits
        Int    rejectedEdits
        Int    flagsReceived
    }

    ExerciseSet {
        UUID   id
        UUID   rootId
        Int16  version
        Int16  sortOrder
        String section
        Int16  suggestedSets
        Int16  suggestedReps
        String resistanceType
        String weightType
        Bool   isBilateral
        UUID   supersetGroupID
        Int32  restDuration
        String notes
        BYTEA  photo
        String videoURL
        Bool   hasPhoto           "computed"
        Date   updatedAt
        Bool   needsSync
        Bool   isDeletedLocally
    }

    ExerciseTimer {
        UUID   id
        UUID   rootId
        Int16  version
        Int16  sortOrder
        String section
        Int32  suggestedDuration
        Int16  suggestedSets
        String suggestedWeight
        String resistanceType
        String weightType
        Bool   isBilateral
        UUID   supersetGroupID
        Int32  restDuration
        String notes
        Date   updatedAt
        Bool   needsSync
        Bool   isDeletedLocally
    }

    ExerciseDistance {
        UUID   id
        UUID   rootId
        Int16  version
        Int16  sortOrder
        String section
        Double suggestedDistance
        String distanceUnit
        Int16  suggestedSets
        String notes
        Date   updatedAt
        Bool   needsSync
        Bool   isDeletedLocally
    }

    BandType {
        UUID   id
        String company
        String color
        String resistanceLevel
        String swatchHex
        Bool   isCustom
        String catalogStatus
        String catalogNote
        Date   updatedAt
        Bool   needsSync
        Bool   isDeletedLocally
    }

    MachineType {
        UUID   id
        String name
        String brand
        Int32  baseWeight
        String imageURL
        String notes
        Bool   isCustom
        String catalogStatus
        String catalogNote
        Date   updatedAt
        Bool   needsSync
        Bool   isDeletedLocally
    }

    Workout {
        UUID   id
        UUID   rootId
        Int16  version
        String name
        Date   createdAt
        String workoutType
        String defaultSessionMode
        Int32  defaultRestDuration
        Int32  setupDuration
        String editPermission
        Bool   isMarketplace
        String notes
        String owner
        Double price
        Date   updatedAt
        Bool   needsSync
        Bool   isDeletedLocally
    }

    WorkoutLog {
        UUID   id
        UUID   scheduledWorkoutId
        Date   date
        Int32  durationSeconds
        String sessionMode
        String notes
        Date   updatedAt
        Bool   needsSync
        Bool   isDeletedLocally
    }

    SetLog {
        UUID   id
        Int16  setNumber
        Double weight
        String weightUnit
        Int16  reps
        String bandCompany
        String bandColor
        Date   updatedAt
        Bool   needsSync
        Bool   isDeletedLocally
    }

    TimerLog {
        UUID   id
        Int16  setNumber
        Int32  durationSeconds
        Double weight
        String weightUnit
        String bandCompany
        String bandColor
        Date   updatedAt
        Bool   needsSync
        Bool   isDeletedLocally
    }

    DistanceLog {
        UUID   id
        Int16  setNumber
        Double distance
        String distanceUnit
        Int32  durationSeconds
        Date   updatedAt
        Bool   needsSync
        Bool   isDeletedLocally
    }

    Progression {
        UUID   id
        UUID   rootId
        Int16  version
        String name
        String description
        String goal
        String category
        String difficulty
        Int16  totalWeeks
        Int16  workoutsPerWeek
        String source
        String createdBy
        String editPermission
        String structure          "JSON week schedule"
        String icon
        Bool   isMarketplace
        Double price
        Date   updatedAt
        Bool   needsSync
        Bool   isDeletedLocally
    }

    ProgressionEnrollment {
        UUID   id
        UUID   progressionId
        UUID   assignedByUserID
        Date   startDate
        String status
        Int16  lastScheduledWeek
        Date   updatedAt
        Bool   needsSync
        Bool   isDeletedLocally
    }

    ScheduledWorkout {
        UUID   id
        UUID   enrollmentId
        Date   date
        Int16  weekNumber
        Int16  dayInWeek
        Date   updatedAt
        Bool   needsSync
        Bool   isDeletedLocally
    }

    Gym {
        UUID   id
        String name
        String address
        String notes
        Date   updatedAt
        Bool   needsSync
        Bool   isDeletedLocally
    }

    CatalogFlag {
        UUID   id
        UUID   targetId
        String targetType
        String reason
        String notes
        String status
        Date   updatedAt
        Bool   needsSync
        Bool   isDeletedLocally
    }

    CoachClientRelationship {
        UUID   id
        UUID   coachUserID
        UUID   clientUserID
        String status
        Date   invitedAt
        Date   acceptedAt
        Date   updatedAt
        Bool   needsSync
        Bool   isDeletedLocally
    }

    Movement      ||--o{ MovementRevision  : "revisions"
    Movement      ||--o{ MovementSource    : "sources"
    Movement      ||--o{ MovementVote      : "votes"
    Movement      ||--o{ MovementRelation  : "relations (parent)"
    Movement      ||--o{ MovementRelation  : "relations (child)"

    Movement      ||--o{ ExerciseSet      : "used in"
    Movement      ||--o{ ExerciseTimer    : "used in"
    Movement      ||--o{ ExerciseDistance : "used in"

    ExerciseSet   }o--o| BandType         : "defaultBand (nullify)"
    ExerciseSet   }o--o| MachineType      : "machine (nullify)"

    Workout       ||--o{ ExerciseSet      : "sets (cascade)"
    Workout       ||--o{ ExerciseTimer    : "timers (cascade)"
    Workout       ||--o{ ExerciseDistance : "distances (cascade)"
    Workout       ||--o{ WorkoutLog       : "logs (cascade)"

    WorkoutLog    ||--o{ SetLog           : "setLogs (cascade)"
    WorkoutLog    ||--o{ TimerLog         : "timerLogs (cascade)"
    WorkoutLog    ||--o{ DistanceLog      : "distanceLogs (cascade)"
    WorkoutLog    }o--o| Gym              : "gym (nullify)"
    WorkoutLog    }o--o| ScheduledWorkout : "scheduledWorkout (nullify)"

    SetLog        }o--|| ExerciseSet      : "exercise (nullify)"
    TimerLog      }o--|| ExerciseTimer    : "exercise (nullify)"
    DistanceLog   }o--|| ExerciseDistance : "exercise (nullify)"

    Progression           ||--o{ ProgressionEnrollment : "enrollments (cascade)"
    ProgressionEnrollment ||--o{ ScheduledWorkout      : "scheduledWorkouts (cascade)"
    ScheduledWorkout      }o--|| Workout                : "workout (nullify)"
    Workout               ||--o{ ScheduledWorkout      : "schedules (nullify)"
```

---

### Workout Session (In-Memory)

`WorkoutSession` manages the active session entirely in memory and persists to Core Data only on finish. Both modes produce identical `WorkoutLog`/`SetLog`/`TimerLog`/`DistanceLog` output.

```mermaid
classDiagram
    class WorkoutSession {
        +SessionMode mode
        +[WorkoutItem] items
        +Int currentItemIndex
        +Int supersetRotationIndex
        +[UUID: [SetLog]] pendingSetLogs
        +[UUID: [TimerLog]] pendingTimerLogs
        +[UUID: [DistanceLog]] pendingDistanceLogs
        +[UUID: String] exerciseNotes
        +Int workoutSeconds
        +Int exerciseSeconds
        +Int countdownRemaining
        +Bool isCountingDown
        +Bool isResting
        +Int restTimeRemaining
        +Int currentSetNumber
        +Bool isInSetup
        +Int setupSecondsRemaining
        +start(workout, mode, gym)
        +logSet(reps, weight, weightUnit, bandCompany, bandColor)
        +logTimer(durationSeconds, weight, weightUnit)
        +logDistance(distance, distanceUnit, durationSeconds)
        +beginRest(duration)
        +skipRest()
        +nextExercise()
        +previousExercise()
        +addExercise(exercise)
        +removeExercise(exercise)
        +skipExercise()
        +finish() WorkoutLog
    }

    class SessionMode {
        <<enumeration>>
        youLead
        appLeads
    }

    class WorkoutItem {
        +ExerciseVariant exercise
        +ExerciseItemType type
        +Bool isSkipped
    }

    class ExerciseItemType {
        <<enumeration>>
        set
        timer
        distance
    }

    WorkoutSession "1" *-- "1" SessionMode
    WorkoutSession "1" *-- "many" WorkoutItem
    WorkoutItem --> ExerciseItemType
```

**editPermission matrix:**

| Action | `full` | `reorder` | `skipOnly` | App Leads |
|---|---|---|---|---|
| Log a set | ✅ | ✅ | ✅ | ✅ |
| Skip exercise | ✅ | ✅ | ✅ | ✅ |
| Reorder exercises | ✅ | ✅ | ❌ | ❌ |
| Add exercise | ✅ | ❌ | ❌ | ❌ |
| Remove exercise | ✅ | ❌ | ❌ | ❌ |

---

### User & Auth State

Auth is provided by auth-kit (Sign in with Apple → backend JWT). The `users` table in auth-kit is minimal:

| Column | Type | Notes |
|---|---|---|
| `id` | UUID PK | Internal user ID — becomes JWT `sub` claim |
| `apple_id` | TEXT UNIQUE | Apple's stable user identifier |
| `created_at` | TIMESTAMPTZ | |
| `token_generation` | BIGINT | Carried by every JWT as `gen`; bumping it (sign-out everywhere, suspension, role change) revokes the user's sessions |

The app adds a `user_profiles` table: `name`, `email`, `userType`. Every entity carries `userID: UUID` (FK → `users.id`) for query scoping.

```mermaid
classDiagram
    class AuthKit {
        +configure(apiBaseURL, keychainKey)
    }
    class AuthManager {
        +Bool isSignedIn
        +String? currentJWT
        +authenticate(identityToken)
        +signOut()
    }
    class APIClient {
        +get(path) T
        +post(path, body) T
        +put(path, body) T
        +delete(path)
    }
    class UserSession {
        +UserProfile profile
        +Bool isAdmin
    }
    class UserProfile {
        +UUID id
        +String name
        +String email
        +UserType userType
        +Date createdAt
    }
    class UserType {
        <<enumeration>>
        free
        basic
        pro
        admin
    }
    AuthKit --> AuthManager : configures
    AuthKit --> APIClient : configures
    UserSession "1" *-- "1" UserProfile
    UserProfile --> UserType
```

---

### Versioning Pattern

`Workout`, `ExerciseSet`, `ExerciseTimer`, `ExerciseDistance`, and `Progression` are append-only. Edits create a new row with the same `rootId` and an incremented `version`.

```mermaid
flowchart LR
    subgraph "Workout rootId = ABC"
        W1["Workout id=1a\nrootId=ABC\nversion=1\nOverhead Press 3×10"]
        W2["Workout id=2b\nrootId=ABC\nversion=2\nOverhead Press 3×8 ← trainer edit"]
    end
    WL["WorkoutLog\nworkout → id=1a"]
    W1 --> WL
    W2 -. "not referenced\nby this log" .-> WL
```

**Current version query:** `WHERE root_id = ? ORDER BY version DESC LIMIT 1`

**Rules:**
- Any edit creates a new version
- `WorkoutLog` FK set at `finish()` and never changed
- `ScheduledWorkout` stores `Workout.id` at scheduling time; once a log exists the FK is fixed
- `ProgressionEnrollment` stores `Progression.id` at enrollment; unaffected by later trainer edits

---

### Sync Architecture Diagrams

```mermaid
flowchart TD
    A[App Foreground / Network Restored] --> B[SyncEngine.sync]
    B --> C[syncUp]
    B --> D[syncDown]

    C --> E{For each entity\nwhere needsSync = true}
    E --> F{isDeletedLocally?}
    F -- Yes --> G[DELETE /entity/id\nthen context.delete]
    F -- No --> H[PUT /entity/id\nfull payload]
    G --> I[needsSync = false]
    H --> I

    D --> J{For each entity\nfrom server}
    J --> K{Local record exists\nand needsSync = true?}
    K -- Yes --> L[Skip — local wins]
    K -- No --> M[Upsert into Core Data]
    M --> N[Update lastSyncTimestamp]
```

---

### Catalog Submission Flow

```mermaid
flowchart TD
    A[User creates custom Movement/Band/Machine\ncatalogStatus = private] --> B[User taps Submit to Catalog\ncatalogStatus = pending]
    B --> C[Admin sees item in Review Queue]
    C --> D{Admin decision}
    D -- Approve --> E[isCustom = false\ncatalogStatus = approved\nVisible to all users on sync]
    D -- Reject --> F[catalogStatus = rejected\ncatalogNote = reason\nUser notified]
    F --> G[User revises and resubmits\ncatalogStatus = pending]
    G --> C

    E --> H[Any user can Flag\nCatalogFlag created — status = open]
    H --> I[Admin reviews flag]
    I --> J{Flag decision}
    J -- No action --> K[CatalogFlag.status = resolved]
    J -- Edit item --> L[Admin edits catalog item\nCatalogFlag.status = resolved]
    J -- Remove item --> M[isCustom = true\ncatalogStatus = private\nRemoved from catalog]
```

**`catalogStatus` lifecycle:**

| Status | Visible to | Description |
|---|---|---|
| `null` | Everyone | Admin-created catalog item |
| `private` | Submitter only | User's custom entry — usable, not submitted |
| `pending` | Submitter + Admins | Under review — still usable by submitter |
| `approved` | Everyone | `isCustom = false` — in global catalog |
| `rejected` | Submitter only | `catalogNote` carries admin's reason; can revise + resubmit |

---

### Progression Flow

```mermaid
flowchart TD
    A[User browses Progressions] --> B[Tap Start]
    B --> C[Create ProgressionEnrollment\nstartDate + status=active]

    C --> D[User picks a week to schedule]
    D --> E{For each day the user wants to train}
    E --> F[User picks a date]
    F --> G[Resolve Workout version from JSON structure]
    G --> H[Create ScheduledWorkout\ndate + weekNumber + pinned workout version]
    H --> P[Update enrollment.lastScheduledWeek]
    P --> D

    J[Standalone workout] --> K[User picks any date]
    K --> L[Create ScheduledWorkout\ndate + workout, enrollmentId=null]

    H --> M[Calendar / schedule view]
    L --> M
    M --> N[Tap day → ScheduledWorkoutDetailView]
    N --> O[Start → WorkoutModeView → log session]
    O --> Q{All workouts in lastScheduledWeek completed?}
    Q -- Yes + more weeks remain --> R[Remind user to schedule next week]
    Q -- No --> S[No reminder]
```

---

## Backend API

Go REST API. All routes except `POST /levitate/v1/auth/apple` require `Authorization: Bearer <jwt>`. The `userID` is extracted from the JWT `sub` claim and used to scope all queries. All paths are prefixed with `/levitate/v1/`. JSON body, `snake_case` on wire.

### Auth
| Method | Path | Description |
|---|---|---|
| POST | `/auth/apple` | Exchange Apple identity token for app JWT |
| POST | `/auth/logout-all` | Revoke every JWT issued to the caller (bumps `users.token_generation`); 204 |

### User Profile
| Method | Path | Description |
|---|---|---|
| GET | `/user-profile` | Fetch authenticated user's profile |
| PUT | `/user-profile` | Upsert name, email, userType |

### Movements
| Method | Path | Description | Auth |
|---|---|---|---|
| GET | `/movements` | List all movements for user (catalog + custom) | Required |
| POST | `/movements` | Create custom movement | Required |
| PUT | `/movements/{id}` | Upsert movement | Required |
| DELETE | `/movements/{id}` | Soft delete | Required |
| GET | `/movements/{id}/photo` | Serve movement photo | Public |
| PUT | `/movements/{id}/submit` | Submit for catalog review | Any user |
| POST | `/movements/{id}/flag` | Flag a catalog movement | Any user |
| POST | `/exercises/{id}/flag` | Flag a catalog exercise: `{"category", "reason"}`, reason required only for `other` | Required |

### Movement Knowledge Base (Web)
| Method | Path | Description | Auth |
|---|---|---|---|
| GET | `/movements/{id}/revisions` | List all revisions | Required |
| POST | `/movements/{id}/revisions` | Submit a new revision | Required |
| PUT | `/movements/{id}/revisions/{revId}/approve` | Approve revision | Trusted+ |
| PUT | `/movements/{id}/revisions/{revId}/reject` | Reject with note | Trusted+ |
| GET | `/movements/{id}/sources` | List sources | Public |
| POST | `/movements/{id}/sources` | Add source (`http`/`https` URL only) | Admin |
| DELETE | `/movements/{id}/sources/{sourceId}` | Remove source | Required |
| PUT | `/movements/{id}/sources/{sourceId}/verify` | Mark source verified | Admin |
| POST | `/movements/{id}/votes` | Upvote or downvote | Required |
| GET | `/movements/{id}/relations` | List relations (variations, etc.) | Public |
| POST | `/movements/{id}/relations` | Add relation | Admin |
| DELETE | `/movements/{id}/relations/{relationId}` | Remove relation | Required |
| GET | `/contributors/{userId}/reputation` | Get contributor reputation | Required |

### Workouts
| Method | Path | Description |
|---|---|---|
| GET | `/my-workouts` | List user's workouts (latest version of each) |
| GET | `/professional-workouts` | List trainer-published workouts |
| GET | `/workouts/library` | List marketplace workouts |
| POST | `/workouts` | Create workout |
| PUT | `/workouts/{id}` | Upsert specific version |
| DELETE | `/workouts/{id}` | Soft delete |

### Workout Exercises
| Method | Path | Description | Auth |
|---|---|---|---|
| GET | `/workouts/{id}/exercises` | List exercises for workout | Required |
| POST | `/workouts/{id}/exercises` | Add exercise | Required |
| PUT | `/workout-exercises/{id}` | Update exercise | Required |
| DELETE | `/workout-exercises/{id}` | Remove exercise | Required |
| GET | `/workout-exercises/{id}/photo` | Serve exercise photo | Public |

### Workout Logs
| Method | Path | Description |
|---|---|---|
| GET | `/workout-logs` | List for authenticated user |
| POST | `/workout-logs` | Create (idempotent — ON CONFLICT DO NOTHING) |
| PUT | `/workout-logs/{id}` | Upsert |
| DELETE | `/workout-logs/{id}` | Soft delete |
| POST/PUT/DELETE | `/set-logs/{id}` | Same pattern |
| POST/PUT/DELETE | `/timer-logs/{id}` | Same pattern |
| POST/PUT/DELETE | `/distance-logs/{id}` | Same pattern |

### Progressions & Scheduling
| Method | Path | Description |
|---|---|---|
| GET | `/progressions` | List (catalog + assigned + custom) |
| POST | `/progressions` | Create custom progression |
| PUT | `/progressions/{id}` | Upsert specific version |
| DELETE | `/progressions/{id}` | Soft delete |
| GET | `/progression-enrollments` | List for user |
| POST | `/progression-enrollments` | Enroll |
| PUT | `/progression-enrollments/{id}` | Update status / lastScheduledWeek |
| DELETE | `/progression-enrollments/{id}` | Unenroll |
| GET | `/scheduled-workouts` | List for user |
| POST | `/scheduled-workouts` | Create |
| PUT | `/scheduled-workouts/{id}` | Upsert |
| DELETE | `/scheduled-workouts/{id}` | Delete |

### Coach / Client
| Method | Path | Description |
|---|---|---|
| GET | `/coach-client-relationships` | List relationships for current user |
| POST | `/marketplace/coaches/{id}/connect` | Client asks a listed coach to connect |
| PUT | `/coach-client-relationships/{id}` | Update status: the client accepts a coach's invite; either party declines or removes |

The coach's side (inviting a client, accepting a client's request, deleting a
relationship, and the `/clients/{clientUserID}/…` routes that read and write a
client's schedule, logs and programs) left the API with ADR 069; see
`docs/open-source/coaching-inventory.md`.

### Reference Data
| Method | Path | Description |
|---|---|---|
| GET/POST/PUT/DELETE | `/gyms/{id}` | User's gym list |
| GET/POST/PUT/DELETE | `/band-types/{id}` | User's band reference data |
| GET/POST/PUT/DELETE | `/machine-types/{id}` | User's machine reference data |

### Admin
| Method | Path | Description |
|---|---|---|
| GET | `/admin/catalog-submissions` | List all pending submissions |
| PUT | `/admin/movements/{id}/approve` | Approve movement |
| PUT | `/admin/movements/{id}/reject` | Reject with note |
| PUT | `/admin/band-types/{id}/approve` | Approve band |
| PUT | `/admin/band-types/{id}/reject` | Reject with note |
| PUT | `/admin/machine-types/{id}/approve` | Approve machine |
| PUT | `/admin/machine-types/{id}/reject` | Reject with note |
| GET | `/admin/catalog-flags` | List open flags; movement/band/machine only unless `?item_type=exercise` |
| PUT | `/admin/catalog-flags/{id}` | Resolve flag (`remove` is 400 for exercise flags) |
| GET | `/admin/exercises/{id}/flags` | Open flags on one exercise |
| PUT | `/admin/exercises/{id}/flags/resolve` | Resolve every open flag on one exercise (`none` \| `edit`) |
| GET/POST/PUT/DELETE | `/admin/movements/{id}` | Manage catalog movements directly |
| GET/POST/PUT/DELETE | `/admin/machine-types/{id}` | Manage machine catalog directly |
| GET/POST/PUT/DELETE | `/admin/band-types/{id}` | Manage band catalog directly |
| GET/POST/PUT/DELETE | `/admin/weight-types/{id}` | Manage weight type enum values |

---

## Future Extensions

- Media standardization (multiple angles, muscle overlay diagrams)
- Verified expert contributor badges
- Automated duplicate detection using embedding similarity
- AI-assisted edit suggestions
- Video hosting (upload rather than URL-only)
