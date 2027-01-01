import XCTest

/// UI tests for AppLeadsModeView.
///
/// Each test boots the app with --ui-testing-app-leads, which skips auth and
/// launches directly into AppLeadsModeView with a two-exercise fixture workout:
///   Exercise 1 — Push-Up (set, 3 × 10, bodyweight)
///   Exercise 2 — Plank Hold (timer, 2 × 30s)
final class AppLeadsModeUITests: XCTestCase {

    /// Tests skipped on PR runs:
    ///   * `testCompletingFirstExerciseAdvancesToTimerExercise` — runs 3 full Log/Rest cycles
    ///   * `testElapsedPlusRemainingEqualsTotal` — pauses then reads both labels
    ///   * `testPauseFreezesElapsedTime` — has 3.5 s of `Thread.sleep`
    ///   * `testRepsExerciseFitsOnScreen` — visual layout check
    ///   * `testTimerExerciseFitsOnScreen` — visual layout + 3-cycle prelude
    ///   * `testUnilateralTimerShowsSwitchSidesRestThenRightSide` — navigates left→switch→right→rest timer states
    ///   * `testSkipSupersetButtonVisible` — re-launches app with superset fixture; adds memory pressure
    ///   * `testSkipSupersetAdvancesPastGroup` — re-launches app with superset fixture; adds memory pressure
    ///   * `testSupersetRotatesToSecondRound` — re-launches app + logs a full superset round
    private static let nonSmokeTests: Set<String> = [
        "testCompletingFirstExerciseAdvancesToTimerExercise",
        "testIndeterminateWorkoutKeepsElapsedTime",
        "testPauseFreezesElapsedTime",
        "testProgressCounterCountsEachSideOfUnilateral",
        "testRepsExerciseFitsOnScreen",
        "testSkipRestDismissesOverlay",
        "testTimerExerciseFitsOnScreen",
        "testUnilateralTimerShowsSwitchSidesRestThenRightSide",
        "testSkipSupersetButtonVisible",
        "testSkipSupersetAdvancesPastGroup",
        "testSupersetRotatesToSecondRound",
        "testLogTimeLogsTheStopwatch",
        "testTypedDurationTurnsLogTimeIntoLogSet",
        "testNextSetKeepsThePreviousSetsReps",
    ]

    var app: XCUIApplication!

    override func setUpWithError() throws {
        try skipIfSmokeRun(slowTests: Self.nonSmokeTests)
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing-app-leads"]
        // Disable animations so state changes are instant.
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
        app.launch()
    }

    override func tearDownWithError() throws {
        XCUIDevice.shared.appearance = .light
        app = nil
    }

    // MARK: - Tests

    /// The view loads and shows the first exercise with its action button.
    func testViewLoadsWithFirstExercise() throws {
        XCTAssertTrue(app.staticTexts["Push-Up"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Log Set"].exists)
        XCTAssertTrue(app.buttons["Pause"].exists)
    }

    /// The ladybug sits in the top bar next to Cancel and opens the report sheet.
    func testBugButtonInToolbarOpensReportSheet() throws {
        let bug = app.navigationBars.firstMatch.buttons["bugReportButton"]
        XCTAssertTrue(bug.waitForExistence(timeout: 5))
        bug.tap()
        XCTAssertTrue(app.descendants(matching: .any)["bugReportDescription"].waitForExistence(timeout: 5))
    }

    /// The keyboard's Done button puts it away, leaving Log Set tappable.
    func testKeyboardDoneDismissesKeyboardAndLeavesLogSetTappable() throws {
        assertKeyboardDoneDismisses(in: app, logSet: "Log Set")
    }

    /// The action bar sits wholly above the keyboard whenever it rises from
    /// nothing, not only when focus moves between fields with it already up.
    func testActionBarClearsKeyboardEachTimeItRises() throws {
        let reps = app.textFields["repsField"].firstMatch
        XCTAssertTrue(reps.waitForExistence(timeout: 5))
        let done = app.buttons["keyboardDone"].firstMatch
        for _ in 0..<2 {
            reps.tap()
            XCTAssertTrue(done.waitForExistence(timeout: 5))
            let keyboard = app.keyboards.firstMatch
            XCTAssertTrue(keyboard.waitForExistence(timeout: 5))
            let keyTop = keyboard.frame.minY
            for name in ["Log Set", "Pause", "Skip"] {
                XCTAssertLessThanOrEqual(app.buttons[name].firstMatch.frame.maxY, keyTop,
                                         "\(name) is under the keyboard")
            }
            XCTAssertFalse(done.frame.intersects(app.buttons["Skip"].firstMatch.frame),
                           "Done sits on top of Skip")
            done.tap()
            XCTAssertTrue(done.waitForNonExistence(timeout: 5))
            XCTAssertEqual(app.keyboards.count, 0)
        }
    }

    /// A short set shows "Why short?" instead of opening a sheet.
    func testShortSetShowsWhyShortChipWithoutASheet() throws {
        let reps = app.textFields["repsField"].firstMatch
        XCTAssertTrue(reps.waitForExistence(timeout: 5))
        let current = reps.value as? String ?? ""
        // Past the centred digits, so the cursor lands after them.
        reps.coordinate(withNormalizedOffset: CGVector(dx: 0.95, dy: 0.5)).tap()
        reps.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: current.count) + "5")
        app.buttons["keyboardDone"].firstMatch.tapWhenHittable()
        app.buttons["Log Set"].tap()

        // Rest starts at once: no shortfall sheet in the way. Generous: the
        // hosted macOS runner can starve the app for seconds at a time.
        XCTAssertTrue(app.buttons["Skip Rest"].waitForExistence(timeout: 10))
        app.buttons["Skip Rest"].tap()
        XCTAssertEqual(app.navigationBars.count, 1, "a sheet opened over the workout")
        // The set's row and the "Last set" line under the rest can both carry
        // the chip, and firstMatch may be either, one of them off screen. Open
        // whichever can be tapped, and count the pick when any chip reads it.
        let chips = app.buttons.matching(identifier: "whyShortChip")
        XCTAssertTrue(chips.firstMatch.waitForExistence(timeout: 3))
        XCTAssertEqual(chips.firstMatch.label, "Why short?")
        let picked = app.buttons.matching(NSPredicate(format: "identifier == %@ AND label == %@",
                                                      "whyShortChip", "Out of time")).firstMatch
        // The menu item is in the tree while the menu is still opening, and a
        // tap then is dropped: the reason is never set. No chip reading "Out of
        // time" means the pick didn't land, so open the menu and pick again, as
        // WorkoutModeUITests does; a landed pick is never repeated, since
        // picking the chosen reason again would clear it. The chip's own tap
        // can be dropped too, just after the rest overlay closes; the menu
        // then never opens, and nothing is picked, so tap it again.
        var menuOpened = false
        for _ in 0..<3 {
            // Just after Skip Rest the rows are still settling: a chip can be in
            // the tree before either copy is hittable, and a tap then opens
            // nothing. Wait for one that can be tapped.
            var chip = chips.allElementsBoundByIndex.first(where: \.isHittable)
            let deadline = Date().addingTimeInterval(5)
            while chip == nil && Date() < deadline {
                Thread.sleep(forTimeInterval: 0.25)
                chip = chips.allElementsBoundByIndex.first(where: \.isHittable)
            }
            // Still none on a loaded runner: tapping one that is not hittable
            // fails the test outright (continueAfterFailure is off), so the
            // attempts left would never run. Wait again in the next attempt;
            // the assertions after the loop fail the test if none lands.
            guard let chip else { continue }
            chip.tap()
            let reason = app.buttons["Out of time"]
            // A dropped tap opens no menu; open it again, as a dropped pick is
            // picked again. The assertions after the loop fail the test if no
            // attempt lands.
            guard reason.waitForExistence(timeout: 3) else { continue }
            menuOpened = true
            // While the menu is still opening its items move, and a tap at where
            // the item was lands on its neighbour or on nothing. Wait until its
            // frame holds still between two reads, then tap that frame, offset
            // from the app's origin, as WorkoutModeUITests picks its menu items.
            var frame = CGRect.infinite
            let settled = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in
                let now = reason.frame
                defer { frame = now }
                return !now.isInfinite && !now.isEmpty && now == frame
            }, object: nil)
            guard XCTWaiter().wait(for: [settled], timeout: 5) == .completed else { continue }
            app.coordinate(withNormalizedOffset: .zero)
                .withOffset(CGVector(dx: frame.midX, dy: frame.midY)).tap()
            // The chip relabels once the menu has closed, not on the tap itself.
            // The menu's dismiss animation alone has run past 3 s on a loaded
            // runner, so give it the same headroom as a launch wait.
            if picked.waitForExistence(timeout: 10) { break }
        }
        XCTAssertTrue(menuOpened, "the Why short? menu did not open")
        XCTAssertTrue(picked.exists, "no Why short? chip reads Out of time after picking it")
    }

    /// Tapping Log Set triggers the rest overlay.
    func testLogSetShowsRestOverlay() throws {
        XCTAssertTrue(app.buttons["Log Set"].waitForExistence(timeout: 5))
        app.buttons["Log Set"].tap()
        XCTAssertTrue(app.staticTexts["Rest"].waitForExistence(timeout: 3))
        XCTAssertTrue(app.buttons["Skip Rest"].exists)
    }

    /// Tapping Skip Rest dismisses the rest overlay and returns to the exercise.
    func testSkipRestDismissesOverlay() throws {
        XCTAssertTrue(app.buttons["Log Set"].waitForExistence(timeout: 5))
        app.buttons["Log Set"].tap()
        XCTAssertTrue(app.buttons["Skip Rest"].waitForExistence(timeout: 3))
        app.buttons["Skip Rest"].tap()
        XCTAssertFalse(app.staticTexts["Rest"].waitForExistence(timeout: 2))
        XCTAssertTrue(app.buttons["Log Set"].waitForExistence(timeout: 3))
    }

    /// Tapping +15 s during a rest grows the countdown.
    func testPlusFifteenGrowsTheRestCountdown() throws {
        XCTAssertTrue(app.buttons["Log Set"].waitForExistence(timeout: 5))
        app.buttons["Log Set"].tap()
        let countdown = app.staticTexts["restSecondsRemaining"]
        XCTAssertTrue(countdown.waitForExistence(timeout: 3))
        let before = restSeconds(countdown.label)
        XCTAssertGreaterThan(before, 0)

        app.buttons["restPlus15Button"].tap()

        let after = restSeconds(countdown.label)
        XCTAssertGreaterThan(after, before + 10, "\(before)s → \(after)s")
    }

    /// Reps sets are open-ended (4cee6cf4): logging Push-Up's 3 suggested sets
    /// keeps it on Push-Up, and the forward arrow moves on to the timer exercise.
    func testCompletingFirstExerciseAdvancesToTimerExercise() throws {
        logPushUpsSetsAndMoveOn()
        // Should now be on Plank Hold with a Stop Early button (timer exercise).
        XCTAssertEqual(app.staticTexts["exerciseTitle"].label, "Plank Hold")
        XCTAssertTrue(app.buttons["Stop Early"].exists)
    }

    /// Logs Push-Up's 3 suggested sets, skipping each rest, checks the session
    /// stays on Push-Up, then taps the forward arrow (labelled "Skip").
    private func logPushUpsSetsAndMoveOn() {
        XCTAssertTrue(app.buttons["Log Set"].waitForExistence(timeout: 5))
        for _ in 0..<3 {
            app.buttons["Log Set"].tap()
            XCTAssertTrue(app.buttons["Skip Rest"].waitForExistence(timeout: 3))
            app.buttons["Skip Rest"].tap()
        }
        let title = app.staticTexts["exerciseTitle"]
        XCTAssertTrue(title.waitForExistence(timeout: 3))
        XCTAssertEqual(title.label, "Push-Up", "a reps exercise stays put after its suggested sets")
        app.buttons["Skip"].tap()
        XCTAssertTrue(app.staticTexts["Plank Hold"].waitForExistence(timeout: 5))
    }

    /// The Cancel button shows a confirmation dialog before ending the session.
    func testCancelButtonShowsConfirmation() throws {
        XCTAssertTrue(app.buttons["Cancel"].waitForExistence(timeout: 5))
        app.buttons["Cancel"].tap()
        XCTAssertTrue(app.buttons["End Without Saving"].waitForExistence(timeout: 3))
    }

    /// Past the last exercise, the large Finish button opens the same
    /// confirmation as the toolbar's Finish.
    func testAllDoneFinishButtonOpensTheSameConfirmationAsTheToolbar() throws {
        let finish = app.buttons["finishWorkoutButton"]
        XCTAssertTrue(app.staticTexts["Push-Up"].waitForExistence(timeout: 5))
        XCTAssertFalse(finish.exists, "the large button waits for the last exercise")
        app.buttons["Skip"].tapWhenHittable()
        XCTAssertTrue(app.staticTexts["Plank Hold"].waitForExistence(timeout: 5))
        app.buttons["Skip"].tapWhenHittable()

        XCTAssertTrue(app.staticTexts["All Exercises Complete"].waitForExistence(timeout: 5))
        XCTAssertTrue(finish.waitForExistence(timeout: 3))
        XCTAssertEqual(finish.label, "Finish")
        XCTAssertGreaterThan(finish.frame.width, app.windows.firstMatch.frame.width * 0.8, "not full width")

        let confirmation = app.navigationBars["Finish workout?"]
        for button in [finish, app.navigationBars.buttons["Finish"]] {
            button.tapWhenHittable()
            XCTAssertTrue(confirmation.waitForExistence(timeout: 5))
            XCTAssertTrue(app.buttons["saveAndFinish"].exists)
            confirmation.buttons["Cancel"].tapWhenHittable()
            XCTAssertTrue(confirmation.waitForNonExistence(timeout: 5))
        }
    }

    /// In dark mode the large Finish button's label clears WCAG's 4.5:1 against
    /// its fill, as drawn (#364).
    func testAllDoneFinishButtonIsReadableInDarkMode() throws {
        XCUIDevice.shared.appearance = .dark
        XCTAssertTrue(app.staticTexts["Push-Up"].waitForExistence(timeout: 5))
        app.buttons["Skip"].tapWhenHittable()
        XCTAssertTrue(app.staticTexts["Plank Hold"].waitForExistence(timeout: 5))
        app.buttons["Skip"].tapWhenHittable()

        let finish = app.buttons["finishWorkoutButton"]
        XCTAssertTrue(finish.waitForExistence(timeout: 5))
        // The middle of the button: its label and fill, clear of its edges.
        let middle = finish.frame.insetBy(dx: finish.frame.width * 0.3, dy: finish.frame.height * 0.2)
        let deadline = Date().addingTimeInterval(5)
        var screenshot = app.screenshot()
        var ratio = try contrastRatio(of: screenshot, in: middle)
        while ratio < 4.5, Date() < deadline {
            screenshot = app.screenshot()
            ratio = try contrastRatio(of: screenshot, in: middle)
        }
        let attachment = XCTAttachment(screenshot: screenshot)
        attachment.name = "All done in dark mode"
        add(attachment)
        XCTAssertGreaterThanOrEqual(ratio, 4.5, "Finish's label is washed out: \(ratio):1")
    }

    /// The WCAG contrast ratio between the lightest and darkest pixel.
    private func contrastRatio(of screenshot: XCUIScreenshot, in rect: CGRect) throws -> Double {
        let image = try XCTUnwrap(screenshot.image.cgImage)
        let scale = CGFloat(image.width) / app.frame.width
        let pixels = CGRect(x: rect.minX * scale, y: rect.minY * scale,
                            width: rect.width * scale, height: rect.height * scale).integral
        let cropped = try XCTUnwrap(image.cropping(to: pixels))
        let width = cropped.width, height = cropped.height
        var data = [UInt8](repeating: 0, count: width * height * 4)
        try data.withUnsafeMutableBytes { buffer in
            let context = try XCTUnwrap(CGContext(data: buffer.baseAddress, width: width, height: height,
                                                  bitsPerComponent: 8, bytesPerRow: width * 4,
                                                  space: try XCTUnwrap(CGColorSpace(name: CGColorSpace.sRGB)),
                                                  bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue))
            context.draw(cropped, in: CGRect(x: 0, y: 0, width: width, height: height))
        }
        func linear(_ byte: UInt8) -> Double {
            let channel = Double(byte) / 255
            return channel <= 0.04045 ? channel / 12.92 : pow((channel + 0.055) / 1.055, 2.4)
        }
        let luminances = stride(from: 0, to: data.count, by: 4).map { index in
            0.2126 * linear(data[index]) + 0.7152 * linear(data[index + 1]) + 0.0722 * linear(data[index + 2])
        }
        let lightest = try XCTUnwrap(luminances.max()), darkest = try XCTUnwrap(luminances.min())
        return (lightest + 0.05) / (darkest + 0.05)
    }

    // MARK: - Timer Tests

    /// Elapsed time reads "0:00" at the moment the session starts.
    func testElapsedTimeStartsAtZero() throws {
        app.terminate()
        app.launchArguments = ["--ui-testing-app-leads", "--ui-testing-start-paused"]
        app.launch()
        let elapsed = app.staticTexts.matching(identifier: "elapsedTime").firstMatch
        XCTAssertTrue(elapsed.waitForExistence(timeout: 5))
        XCTAssertEqual(elapsed.label, "0:00")
    }

    /// A mixed reps/timer workout must not claim a precise remaining duration.
    func testIndeterminateWorkoutHidesTimeRemaining() throws {
        app.terminate()
        app.launchArguments = ["--ui-testing-app-leads", "--ui-testing-start-paused"]
        app.launch()
        let remaining = app.staticTexts.matching(identifier: "workoutTimeRemaining").firstMatch
        XCTAssertTrue(app.staticTexts["Push-Up"].waitForExistence(timeout: 5))
        XCTAssertFalse(remaining.exists)
    }

    /// Elapsed time remains visible when planned duration is indeterminate.
    func testIndeterminateWorkoutKeepsElapsedTime() throws {
        let elapsed = app.staticTexts.matching(identifier: "elapsedTime").firstMatch
        XCTAssertTrue(elapsed.waitForExistence(timeout: 5))
    }

    /// While paused the elapsed time label does not change.
    func testPauseFreezesElapsedTime() throws {
        let elapsed = app.staticTexts.matching(identifier: "elapsedTime").firstMatch
        XCTAssertTrue(elapsed.waitForExistence(timeout: 5))

        // Let one second tick so the timer has actually started, then pause.
        Thread.sleep(forTimeInterval: 1.5)
        app.buttons["Pause"].tap()
        let frozenLabel = elapsed.label

        // Two more seconds should pass with no change.
        Thread.sleep(forTimeInterval: 2)
        XCTAssertEqual(elapsed.label, frozenLabel,
            "Elapsed time must not change while the session is paused")
    }

    // MARK: - Fits on Screen Tests

    /// The exercise name and Log Set button are both hittable at the same time —
    /// neither requires scrolling to reach.
    func testRepsExerciseFitsOnScreen() throws {
        // By identifier: "Push-Up" also appears in the "Up next" line.
        let title = app.staticTexts["exerciseTitle"]
        XCTAssertTrue(title.waitForExistence(timeout: 5))
        XCTAssertEqual(title.label, "Push-Up")
        XCTAssertTrue(title.isHittable,
            "Exercise name must be visible without scrolling")
        XCTAssertTrue(app.buttons["Log Set"].isHittable,
            "Log Set button must be visible without scrolling")
    }

    /// After advancing to the timer exercise, the exercise name and Stop Early
    /// button are both hittable — the earlier image fix should hold here.
    func testTimerExerciseFitsOnScreen() throws {
        logPushUpsSetsAndMoveOn()
        let title = app.staticTexts["exerciseTitle"]
        XCTAssertEqual(title.label, "Plank Hold")
        XCTAssertTrue(title.isHittable,
            "Exercise name must be visible without scrolling")
        XCTAssertTrue(app.buttons["Stop Early"].isHittable,
            "Stop Early button must be visible without scrolling")
    }

    // MARK: - Unilateral Timer Tests

    /// A unilateral timed exercise runs left side first, shows "Switch Sides" rest,
    /// then runs right side, then shows the normal "Rest" overlay.
    func testUnilateralTimerShowsSwitchSidesRestThenRightSide() throws {
        // Skip the Push-Up slot to land directly on Plank Hold (unilateral timer).
        XCTAssertTrue(app.buttons["Skip"].waitForExistence(timeout: 5))
        app.buttons["Skip"].tap()

        // Plank Hold is a timer exercise — "Left side" label and Stop Early are visible.
        XCTAssertTrue(app.staticTexts["Plank Hold"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["Left side"].waitForExistence(timeout: 3))

        // End the left side early — should show the inter-side rest ("Switch Sides").
        app.buttons["Stop Early"].tap()
        XCTAssertTrue(app.staticTexts["Switch Sides"].waitForExistence(timeout: 3))
        XCTAssertTrue(app.buttons["Switch Now"].exists)

        // Skip the inter-side rest → should start the right-side countdown.
        app.buttons["Switch Now"].tap()
        XCTAssertTrue(app.staticTexts["Right side"].waitForExistence(timeout: 3))
        XCTAssertTrue(app.buttons["Stop Early"].exists)

        // End the right side early — should show a normal "Rest" overlay (not "Switch Sides").
        app.buttons["Stop Early"].tap()
        XCTAssertTrue(app.staticTexts["Rest"].waitForExistence(timeout: 3))
        XCTAssertTrue(app.buttons["Skip Rest"].exists)
        XCTAssertFalse(app.staticTexts["Switch Sides"].exists)
    }

    /// The progress counter treats every side as its own step: a unilateral
    /// exercise counts as two. The fixture is Push-Up (unilateral) + Plank Hold
    /// (unilateral timer) = 4 steps total. At start we're on Push-Up's first
    /// side ("1 of 4"); skipping to Plank's left side reads "3 of 4".
    func testProgressCounterCountsEachSideOfUnilateral() throws {
        let progress = app.staticTexts.matching(identifier: "exerciseProgress").firstMatch
        XCTAssertTrue(progress.waitForExistence(timeout: 5))
        XCTAssertEqual(progress.label, "Exercise 1 of 4")

        XCTAssertTrue(app.buttons["Skip"].waitForExistence(timeout: 3))
        app.buttons["Skip"].tap()

        XCTAssertTrue(app.staticTexts["Plank Hold"].waitForExistence(timeout: 5))
        XCTAssertEqual(progress.label, "Exercise 3 of 4")
    }

    // MARK: - Set-to-set carry-over

    /// The reps typed for set 1 are still in the field when set 2 opens.
    func testNextSetKeepsThePreviousSetsReps() throws {
        XCTAssertTrue(app.buttons["Log Set"].waitForExistence(timeout: 5))
        let reps = app.textFields["repsField"].firstMatch
        XCTAssertTrue(reps.waitForExistence(timeout: 3))
        reps.tap()
        reps.typeText("12")
        XCTAssertEqual(reps.value as? String, "12")

        app.buttons["Log Set"].tap()
        XCTAssertTrue(app.buttons["Skip Rest"].waitForExistence(timeout: 3))
        app.buttons["Skip Rest"].tap()

        XCTAssertTrue(app.staticTexts["Set 2"].waitForExistence(timeout: 3))
        XCTAssertEqual(reps.value as? String, "12", "set 2 should open on set 1's reps")
    }

    // MARK: - Stopwatch Tests

    /// A timed exercise with no target runs a stopwatch, and Log Time logs it
    /// without the user typing a duration: the field previews the count and
    /// the tap goes straight to the rest overlay.
    func testLogTimeLogsTheStopwatch() throws {
        app.terminate()
        app.launchArguments = ["--ui-testing-app-leads-stopwatch"]
        app.launch()
        XCTAssertTrue(app.staticTexts["Dead Hang"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.descendants(matching: .any)["stopwatch"].waitForExistence(timeout: 3))
        let logTime = app.buttons["Log Time"]
        XCTAssertTrue(logTime.waitForExistence(timeout: 3))
        XCTAssertFalse(app.buttons["Done"].exists, "the stopwatch's action is Log Time, not Done")
        XCTAssertTrue(logTime.isHittable, "Log Time must be reachable without scrolling")

        logTime.tap()
        XCTAssertTrue(app.staticTexts["Rest"].waitForExistence(timeout: 3))
        XCTAssertTrue(app.buttons["Skip Rest"].exists)
    }

    /// Typing a duration while the stopwatch runs makes the action a plain
    /// Log Set of what was typed.
    func testTypedDurationTurnsLogTimeIntoLogSet() throws {
        app.terminate()
        app.launchArguments = ["--ui-testing-app-leads-stopwatch"]
        app.launch()
        XCTAssertTrue(app.buttons["Log Time"].waitForExistence(timeout: 5))
        let field = app.textFields["durationField"]
        XCTAssertTrue(field.waitForExistence(timeout: 3))
        field.tap()
        field.typeText("45")
        XCTAssertTrue(app.buttons["Log Set"].waitForExistence(timeout: 3))
        XCTAssertFalse(app.buttons["Log Time"].exists)
    }

    // MARK: - Superset Tests

    /// Skip Superset button is visible for optional supersets.
    func testSkipSupersetButtonVisible() throws {
        app.terminate()
        app.launchArguments = ["--ui-testing-app-leads-superset"]
        app.launch()
        XCTAssertTrue(app.staticTexts["Squat"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Skip Superset"].exists)
    }

    /// Tapping Skip Superset advances past all superset members to the all-done screen.
    func testSkipSupersetAdvancesPastGroup() throws {
        app.terminate()
        app.launchArguments = ["--ui-testing-app-leads-superset"]
        app.launch()
        XCTAssertTrue(app.buttons["Skip Superset"].waitForExistence(timeout: 5))
        app.buttons["Skip Superset"].tap()
        // Superset is the only slot — should reach "All Exercises Complete".
        XCTAssertTrue(app.staticTexts["All Exercises Complete"].waitForExistence(timeout: 5))
    }

    /// After logging one full round (both members), the superset rotates back to the first member.
    func testSupersetRotatesToSecondRound() throws {
        app.terminate()
        app.launchArguments = ["--ui-testing-app-leads-superset"]
        app.launch()
        // Round 1, Member 1: Squat
        XCTAssertTrue(app.staticTexts["Squat"].waitForExistence(timeout: 5))
        app.buttons["Log Set"].tap()
        XCTAssertTrue(app.buttons["Skip Rest"].waitForExistence(timeout: 3))
        app.buttons["Skip Rest"].tap()
        // Round 1, Member 2: Lunge
        XCTAssertTrue(app.staticTexts["Lunge"].waitForExistence(timeout: 5))
        app.buttons["Log Set"].tap()
        // After last member of round 1, rest starts (restAfterRoundSec=30)
        XCTAssertTrue(app.buttons["Skip Rest"].waitForExistence(timeout: 3))
        app.buttons["Skip Rest"].tap()
        // Round 2, Member 1: Squat again
        XCTAssertTrue(app.staticTexts["Squat"].waitForExistence(timeout: 5))
    }
}

// MARK: - Large Text UI Tests

/// App Leads at the largest accessibility text size: the action bar
/// stacks so Log Set keeps its label, the exercise header keeps whole words,
/// and the set inputs scroll into view above the bar.
final class AppLeadsModeLargeTextUITests: XCTestCase {

    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = [
            "--ui-testing-app-leads",
            "-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL",
        ]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
        app.launch()
    }

    override func tearDownWithError() throws {
        app = nil
    }

    /// Log Set takes the bar's full width, above Previous, Pause and Skip, and the
    /// bar leaves most of the screen to the session.
    func testActionBarStacksLogSetAboveNavigation() throws {
        let logSet = app.buttons["Log Set"].firstMatch
        XCTAssertTrue(logSet.waitForExistence(timeout: 5))
        XCTAssertTrue(logSet.isHittable)
        XCTAssertGreaterThan(logSet.frame.width, logSet.frame.height, "Log Set collapsed: \(logSet.frame)")
        for name in ["Previous", "Pause", "Skip"] {
            let button = app.buttons[name].firstMatch
            XCTAssertTrue(button.exists, name)
            XCTAssertGreaterThanOrEqual(button.frame.minY, logSet.frame.maxY, "\(name) is not below Log Set")
        }
        let screen = app.windows.firstMatch.frame
        XCTAssertGreaterThan(logSet.frame.minY, screen.minY + screen.height * 0.5,
                             "the action bar covers more than half the screen")
    }

    /// The all-done screen's Finish stays on screen, below the rest of it.
    func testAllDoneFinishButtonIsReachable() throws {
        app.buttons["Skip"].firstMatch.tapWhenHittable()
        XCTAssertTrue(app.staticTexts["Plank Hold"].firstMatch.waitForExistence(timeout: 5))
        app.buttons["Skip"].firstMatch.tapWhenHittable()

        let finish = app.buttons["finishWorkoutButton"]
        XCTAssertTrue(finish.waitForExistence(timeout: 5))
        XCTAssertTrue(finish.isHittable)
        XCTAssertGreaterThan(finish.frame.width, finish.frame.height, "Finish collapsed: \(finish.frame)")
    }

    /// The exercise name and its set indicator each read on one line.
    func testExerciseHeaderKeepsWholeWords() throws {
        let title = app.staticTexts["exerciseTitle"].firstMatch
        XCTAssertTrue(title.waitForExistence(timeout: 5))
        XCTAssertGreaterThan(title.frame.width, title.frame.height, "name wrapped: \(title.frame)")
        // Push-Up is a "set" exercise: open-ended, so plain "Set 1" with no "of N".
        let setLabel = app.staticTexts.matching(NSPredicate(format: "label == 'Set 1'")).firstMatch
        XCTAssertTrue(setLabel.waitForExistence(timeout: 3))
        XCTAssertGreaterThan(setLabel.frame.width, setLabel.frame.height, "set indicator wrapped: \(setLabel.frame)")
    }

    /// The session note's hint wraps above its field, which holds no
    /// placeholder to cut short (#264).
    func testSessionNoteHintWrapsAboveItsField() throws {
        let hint = app.staticTexts["sessionNoteHint"].firstMatch
        XCTAssertTrue(hint.waitForExistence(timeout: 5))
        XCTAssertEqual(hint.label, "Pain, feedback, anything")
        let field = app.descendants(matching: .any).matching(identifier: "sessionNoteField").firstMatch
        XCTAssertTrue(field.exists)
        XCTAssertNotEqual(field.placeholderValue, hint.label, "the field still holds the hint")
        XCTAssertGreaterThanOrEqual(field.frame.minY, hint.frame.maxY, "the hint is not above its field")
        let screen = app.windows.firstMatch.frame
        XCTAssertGreaterThanOrEqual(hint.frame.minX, screen.minX)
        XCTAssertLessThanOrEqual(hint.frame.maxX, screen.maxX, "the hint runs off the screen: \(hint.frame)")
    }

    /// The rest overlay's countdown and controls stay on screen and apart.
    func testRestTimerFitsAtLargestText() throws {
        let logSet = app.buttons["Log Set"].firstMatch
        XCTAssertTrue(logSet.waitForExistence(timeout: 5))
        logSet.tap()
        assertRestTimerFits(in: app)
    }

    /// After a logged set, the reps field still scrolls into view above the bar.
    func testRepsFieldScrollsIntoViewAfterLoggingASet() throws {
        let logSet = app.buttons["Log Set"].firstMatch
        XCTAssertTrue(logSet.waitForExistence(timeout: 5))
        logSet.tap()
        let skipRest = app.buttons["Skip Rest"].firstMatch
        XCTAssertTrue(skipRest.waitForExistence(timeout: 3))
        // At this size the rest panel can run past the screen and scroll.
        for _ in 0..<4 where !skipRest.isHittable {
            app.scrollViews.firstMatch.swipeUp()
        }
        skipRest.tap()
        XCTAssertTrue(app.staticTexts["loggedSetLabel"].firstMatch.waitForExistence(timeout: 3))

        let reps = app.textFields["repsField"].firstMatch
        XCTAssertTrue(reps.waitForExistence(timeout: 3))
        // Short drags held at the end, so no fling carries the field past the top.
        let content = app.scrollViews.firstMatch
        for _ in 0..<15 where !(reps.isHittable && reps.frame.maxY <= logSet.frame.minY) {
            let start = content.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.7))
            start.press(forDuration: 0.1, thenDragTo: start.withOffset(CGVector(dx: 0, dy: -120)),
                        withVelocity: .slow, thenHoldForDuration: 0.2)
        }
        XCTAssertTrue(reps.isHittable, "the reps field never scrolled into view")
        XCTAssertLessThanOrEqual(reps.frame.maxY, logSet.frame.minY, "the reps field is under the action bar")
    }
}
