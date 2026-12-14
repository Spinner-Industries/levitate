# Testing

## iOS performance tests — baseline reset procedure

The iOS performance tests use Xcode's `measure(metrics:)` API to track memory
(physical footprint) and CPU across four key workflows:

| Test | Workflow |
|---|---|
| `testMarketplaceLoadMemoryAndCPU` | App launch → Library tab (`MarketplaceView`) loads |
| `testWorkoutModeSessionMemoryAndCPU` | Enter workout session → cancel/exit |
| `testExerciseListScrollMemoryAndCPU` | Exercise picker opens → scroll through list |
| `testWorkoutHistoryScrollMemoryAndCPU` | Workout history list scroll |

Each test runs five iterations and compares the average against a stored
baseline. If any metric exceeds the baseline by more than 10% (Xcode's default
threshold), the test fails and the PR is blocked.

> **Note — `testMarketplaceLoadMemoryAndCPU` uses the live network.** Unlike
> the other three tests, which load static local fixtures, the Marketplace test
> triggers a real `APIClient.shared.fetchExercises()` call. Network latency and
> API response size both influence the measured metrics, so its baseline is
> expected to drift as the exercise catalog grows. Do not treat a Marketplace
> baseline failure the same way you would treat a static-fixture failure — check
> whether the catalog size changed before concluding there is a regression.

The committed baseline lives at:

```
levitate/ios/Levitate/LevitateUITests/LevitateUITests.xcbaseline
```

### When to reset the baseline

The stored values are tied to the hardware and OS that produced them. A reset
is required when any of the following changes:

- **Xcode major version upgrade** (e.g. Xcode 15 → Xcode 16). The Swift
  runtime and UIKit internals change enough that old values are no longer
  comparable.
- **CI runner macOS upgrade** (e.g. macOS 14 → macOS 15). Simulator behaviour
  and memory accounting differ across OS versions.
- **Simulator model change** (e.g. iPhone 17 → iPhone 18 in the CI workflow).
  Physical memory totals and CPU scheduling differ per device model.

You do **not** need to reset the baseline for code changes that happen to
reduce memory usage — just let the new lower value be recorded on the next CI
run and commit the updated bundle.

### How to generate a new baseline

1. Open `levitate/ios/Levitate/Levitate.xcodeproj` in Xcode on a Mac that
   matches (or closely matches) the CI runner configuration.

2. In the Xcode menu bar choose **Product → Test** (⌘U). All tests in the
   scheme run, including the four performance tests.

   Alternatively, to run only the performance tests: open the **Test navigator**
   (⌘6), right-click `LevitatePerformanceTests` and choose **Run
   "LevitatePerformanceTests"**.

3. Wait for all four performance tests to complete. On the first run after a
   reset there is no stored baseline, so the tests always pass and record the
   measured values.

4. In the **Report navigator** (⌘9), open the latest test run. Click any of
   the four performance test results. A chart shows the five iterations and the
   measured average.

5. Click **Set Baseline** in the lower-right corner of the chart. Xcode writes
   the new reference values into
   `LevitateUITests.xcbaseline/Info.plist` (and per-device JSON files inside
   the bundle).

   Repeat for each of the four tests.

6. Run the tests a second time (⌘U) to confirm they all pass against the newly
   set baseline.

### How to commit the updated baseline

The `.xcbaseline` directory is a bundle tracked in git like any other
directory. After setting the baseline in Xcode, commit every changed file
inside it:

```sh
# From the repository root
git add levitate/ios/Levitate/LevitateUITests/LevitateUITests.xcbaseline
git commit -m "chore: reset iOS performance test baseline after Xcode/OS upgrade"
git push
```

The next CI run will compare against the new values.

### Troubleshooting

**Tests still fail after reset.** Make sure you ran the tests on the same
Xcode and simulator OS version as CI. Check the `ios-tests.yml` workflow for
the exact simulator runtime (e.g. `com.apple.CoreSimulator.SimRuntime.iOS-26-2`)
and Xcode path (`DEVELOPER_DIR`), and match them locally.

**"No baseline" warning appears in CI logs.** This is expected on the very
first run after committing an empty `Info.plist`. The test passes and records
values; no action is needed until the bundle contains real baseline data.

**CI run fails but local run passes.** The baseline values were recorded on
different hardware. Run on a machine with the same simulator model and OS as
the CI runner, then re-set and commit.
