# iOS Memory Profiling — Instruments Baseline Findings

**Epic:** #493 — Memory profiling in iOS  
**Task:** #494 — Run Instruments (Allocations + Leaks) on four target workflows  
**Date:** 2026-06-30  
**Method:** Static code analysis (Instruments cannot be run in CI; findings are
derived from reading the relevant Swift source. Instrument data should be
collected on a device or simulator before setting `measure{}` baselines.)

---

## Summary

This document identifies the expected top memory consumers in each of the four
profiled workflows. It informs the scope of `measure(metrics:)` blocks and the
expected variance ranges for subsequent tasks.

---

## Workflow 1 — Marketplace Load

**Entry point:** `MarketplaceView` (the Library tab, 4th). Default segment: `MarketplaceExercisesView`.

### Top allocators

| Rank | Allocator | Source | Notes |
|------|-----------|--------|-------|
| 1 | `URLSession` in-memory response cache | `APIClient.shared.fetchExercises()` | `URLSession.shared` caches each response in `NSURLCache`. With 100+ exercises the raw JSON `Data` object (several KB) lives in the URL cache until evicted. |
| 2 | `[Exercise]` heap array | `@State var exercises: [Exercise]` in `MarketplaceExercisesView` | Each `Exercise` struct carries ~25 fields. A full catalog at 100 entries ≈ 40–80 KB. Kept in memory for the tab's lifetime. |
| 3 | `[Movement]` + `[Muscle]` arrays | `MovementsView.load()` (concurrent fetch) | Both responses are decoded simultaneously: `async let` holds two `Data` buffers in memory at the same time before decoding. Each `Movement` struct includes `[String]` arrays for `muscleTargeted`, `muscleLinks`, and optional `instructions`. |
| 4 | `AsyncImage` photo cache | `MovementRow` (Movements segment) | Each `Movement` row with `hasPhoto == true` triggers an independent `URLSession` fetch to `/movements/{id}/photo`. Photos are BYTEA blobs from PostgreSQL with no enforced size cap. The shared `URLSession` image cache can accumulate several MB if many photo-bearing rows are rendered. |
| 5 | Computed `filtered` transient array | `var filtered: [Exercise]` / `var filtered: [Movement]` | Re-evaluated on every SwiftUI render pass. Creates a temporary array on the stack; small per call, but contributes to allocator churn. |

### Key observation

The `AsyncImage` in `MovementRow` is the only unbounded allocator; all others
are bounded by the API response size. Photo cache growth during the Movements
segment scroll (workflow 3) is the same pressure as here. The `measure{}`
block for Marketplace load should wrap the sequence: app launch → tap
Library tab → wait for `MarketplaceExercisesView` list to appear. It should
**not** navigate to the Movements segment, since that adds `AsyncImage` load
on top of the base cost and inflates variance.

---

## Workflow 2 — Workout Mode Session Start/End

**Entry point:** `WorkoutModeView` (You Lead) / `AppLeadsModeView` (App Leads),
reached from `WorkoutDetailView` → mode picker.

### Top allocators — Session Start

| Rank | Allocator | Source | Notes |
|------|-----------|--------|-------|
| 1 | `WorkoutSession` in-memory dictionaries | `pendingSetLogs`, `pendingTimerLogs`, `pendingDistanceLogs`, `exerciseNotes` | Keyed by `UUID`. Dictionaries grow throughout the session as the user logs sets. A 20-exercise session with 5 sets each = 100 `SetLog` entries in memory at finish time. |
| 2 | `[LoggedSet]` per-exercise state | `WorkoutModeView` local state | One `LoggedSet` array per exercise, held for the duration of the session. In You Lead mode all exercise cards are visible and their states are live simultaneously. |
| 3 | `ExerciseInput` per card | `WorkoutModeView` local state | One `ExerciseInput` struct per exercise (holds text field strings). Trivial individually; grows linearly with exercise count in You Lead mode. |
| 4 | `AVPlayer` + decoded frame buffer | App Leads mode: `Movement.videoURL` looped background video | `AVPlayer` holds decoded video frame data in memory. Typical 720p looped clip: 5–20 MB depending on length and codec. This is the largest single allocation in App Leads mode. |
| 5 | Recurring timer | `workoutSeconds` / `restTimeRemaining` / `exerciseSeconds` counters | A `Timer` or `DispatchSourceTimer` fires every second. The allocation is tiny, but it remains alive for the full session duration. |

### Top allocators — Session End (`finish()`)

| Rank | Allocator | Source | Notes |
|------|-----------|--------|-------|
| 1 | NSManagedObject graph | Core Data `context.save()` | `finish()` creates `WorkoutLog` + typed log entities in the managed object context before calling `save()`. The context materialises all pending objects as `NSManagedObject` instances; memory is released after `save()` returns. This is a brief peak, not a sustained leak. |
| 2 | `AVPlayer` teardown | App Leads mode | `AVPlayer` deallocation happens asynchronously; frame buffers may linger for a few hundred milliseconds after the view is dismissed. |

### Key observation

The `AVPlayer` allocation in App Leads mode means the two modes have very
different memory profiles: You Lead ≈ small dictionaries + timer; App Leads =
same + significant video frame buffer. The `measure{}` block should cover You
Lead only to minimise variance from video decode. A separate optional test can
cover App Leads if the video budget matters.

---

## Workflow 3 — Exercise List Scroll

**Entry point:** `MarketplaceView` → Movements segment → `MovementsView`.

### Top allocators

| Rank | Allocator | Source | Notes |
|------|-----------|--------|-------|
| 1 | `AsyncImage` URL cache | `MovementRow` (for every `movement.hasPhoto == true` row) | **This is the dominant risk.** As the user scrolls, `AsyncImage` fires one `URLSession` fetch per visible row with a photo. Fetched image data lands in `NSURLCache` (in-memory + on-disk). There is no cap on how many photos are cached; a long list with many photos can accumulate 10+ MB in the URL cache. `NSURLCache.shared.memoryCapacity` defaults to 4 MB on iOS 16+; excess spills to disk, but the in-memory watermark still contributes to physical footprint. |
| 2 | SwiftUI `List` cell view hierarchy | `MovementRow` + container views | SwiftUI `List` maps to `UITableView`; off-screen cells are recycled but the `UIImage` backing the `AsyncImage` stays in `NSURLCache`. The view hierarchy is small per cell. |
| 3 | `UIImage` SF Symbol cache | `MovementRow.iconPlaceholder` (for rows without photos) | `UIImage(systemName:)` is cached globally by UIKit. Accessing new symbol names grows the cache once; reuse after that is free. |
| 4 | `filtered` transient arrays | `var filtered: [Movement]` | Same as workflow 1: a transient `[Movement]` is built on every render. Not a leak, but shows up in Allocations as repeated short-lived array allocs. |

### Key observation

The scoped `measure{}` block for scroll should seed the view with a fixed,
locally-available dataset rather than hitting the network — the design doc notes
this explicitly. This eliminates URL cache growth from the measurement and
isolates the scroll-induced allocations (cell recycling, view hierarchy churn).
A test with network data will show `AsyncImage` dominating; a test with a local
dataset will show the SwiftUI list overhead clearly. Both numbers are useful:
use the local-dataset test as the CI baseline and annotate the expected network
overhead separately.

---

## Workflow 4 — User Profile Load

**Entry point:** `ProfileView` (Tab 5), triggered after the tab is tapped or
when `UserSession.loadFromAPI()` is called at launch.

### Top allocators

| Rank | Allocator | Source | Notes |
|------|-----------|--------|-------|
| 1 | Admin catalog submissions decode | `UserSession.loadPendingReviewCount()` → `fetchAdminCatalogSubmissions()` | Admin users trigger this on every profile load. `CatalogSubmissions` decodes three arrays (movements, bandTypes, machineTypes) simultaneously. This is the largest allocation for admin tier; non-admin users skip it entirely. |
| 2 | `fetchCoachClientRelationships()` response | `UserSession.loadCoachRelationships()` | Decodes all coach-client relationships for the user. For trainers with many clients, this array can be substantial. |
| 3 | `fetchAdminCatalogFlags()` response | `UserSession.loadPendingReviewCount()` (admin only) | Second admin-only concurrent fetch. `[CatalogFlag]` array; size proportional to open flag count. |
| 4 | `UserProfile` JSON encode/decode | `UserDefaults` round-trip in `UserSession` | `UserProfile` is a 5-field struct. JSONDecoder and JSONEncoder each allocate an intermediate `Data` buffer. Trivially small; not a profiling concern. |
| 5 | NavigationStack sub-view prefetch | Any `NavigationLink` destination that eagerly loads | Sub-views (e.g., `GymManagementView`, `BandTypeManagementView`) are not loaded until navigated to, so they do not contribute to the profile-load phase. |

### Key observation

Profile load has **two very different profiles** by user tier:
- **Non-admin:** single `fetchUserProfile()` call + optional invite count. Memory footprint is negligible.
- **Admin:** three concurrent fetches. The `measure{}` block for profile load must control for tier — run as a non-admin user for a stable baseline, or run as admin and document the expected overhead separately.

The `measure{}` scope should cover: tap Profile tab → wait for profile name to
appear. It should not navigate into any sub-view.

---

## Cross-workflow findings

### No detected leak patterns

Static analysis found no obvious retain-cycle candidates in the four workflows.
`ObservableObject` view models (`UserSession`, `WorkoutSession`) are injected as
`@EnvironmentObject` and `@StateObject` — these do not cause retain cycles by
themselves. `Task {}` closures inside `MarketplaceExercisesView.deleteExercises`
and `MovementsView.deleteMovements` capture `self` implicitly; these are `@MainActor`-isolated views, so the capture is safe but should be watched.

### `URLSession` response cache

Both workflow 1 and workflow 3 share `URLSession.shared` / `APIClient.shared`.
The default `NSURLCache` is 4 MB in-memory + 20 MB on-disk. Heavy Marketplace
use can saturate the in-memory cache and degrade subsequent fetches. Consider
calling `URLCache.shared.removeAllCachedResponses()` in `tearDown` of every
performance test to ensure tests are independent.

### `AsyncImage` vs explicit image loading

`AsyncImage` (used in `MovementRow`) provides no hook to observe cache eviction
or cap cache size per-view. If photo memory becomes a regression target,
replacing `AsyncImage` with an explicit `URLSession` + `UIImageView` pattern
with a capped `NSCache<NSURL, UIImage>` would give precise control.

---

## Recommended `measure{}` scopes

| Test | Scope | Tier | Data source |
|------|-------|------|-------------|
| `testMarketplaceLoadMemoryAndCPU` | App launch → Library tab appears → Exercises list visible | Pro (default) | Network (live API) |
| `testWorkoutModeSessionMemoryAndCPU` | Enter WorkoutModeView (You Lead) → cancel immediately (no set logged) → dismiss | Pro | `--ui-testing-you-lead` fixture (no network) |
| `testExerciseListScrollMemoryAndCPU` | Movements list visible → scroll to bottom → scroll to top | Pro | Local fixture dataset (no `AsyncImage` fetches) |
| `testWorkoutHistoryScrollMemoryAndCPU` | Workout history list visible → scroll down → scroll up | Pro | `--ui-testing-profile-history` fixture (no network) |

> **Note:** The User Profile load workflow (Workflow 4 above — Tap Profile tab →
> profile name label appears, exercising `UserSession.loadFromAPI()` and its
> admin/coach concurrent fetches) has **no CI coverage** yet. A future
> `testUserProfileLoadMemoryAndCPU` test should launch with `--ui-testing`,
> navigate to the Profile tab (Tab 5), and wait for the profile name label using
> a live API connection to capture the full `loadFromAPI()` chain.

Using a non-admin Pro user for all four tests gives a consistent, representative
baseline that avoids the admin-only allocation spikes documented above.
