import XCTest

/// UI tests for WorkoutModeView (You Lead mode).
///
/// Each test boots the app with --ui-testing-you-lead, which skips auth and
/// launches directly into WorkoutModeView with the two-exercise fixture workout:
///   Exercise 1 — Push-Up (set, 3 × 10, bodyweight)
///   Exercise 2 — Plank Hold (timer, 2 × 30s, unilateral: a timer per side)
/// Only the current row (Push-Up) starts expanded; Plank Hold starts as a
/// collapsed summary button, so timer tests expand it first.
final class WorkoutModeUITests: XCTestCase {

    private static let nonSmokeTests: Set<String> = [
        "testSkipRestDismissesRestTimer",
        "testStartTimerShowsCountdown",
        "testStopEarlyLogsTimerSet",
        "testTimerIsRestartableAfterFirstSet",
    ]

    var app: XCUIApplication!

    override func setUpWithError() throws {
        try skipIfSmokeRun(slowTests: Self.nonSmokeTests)
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing-you-lead"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
        app.launch()
    }

    override func tearDownWithError() throws {
        app = nil
    }

    /// Plank Hold's collapsed summary row, labelled "Plank Hold, 2×30s, 0 of 2 sets".
    private var collapsedPlank: XCUIElement {
        app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Plank Hold'")).firstMatch
    }

    /// Expands the collapsed Plank Hold card so its timer controls are on screen.
    private func expandPlank() {
        XCTAssertTrue(collapsedPlank.waitForExistence(timeout: 5))
        collapsedPlank.tap()
    }

    // MARK: - Basic Load

    /// Both fixture exercises are visible after launch: the current one
    /// expanded, the next as its collapsed summary row.
    func testViewLoadsWithBothExercises() throws {
        XCTAssertTrue(app.staticTexts["Push-Up"].waitForExistence(timeout: 5))
        XCTAssertTrue(collapsedPlank.exists)
    }

    /// The elapsed timer header is shown.
    func testElapsedTimerVisible() throws {
        let elapsed = app.staticTexts.matching(identifier: "elapsedTime").firstMatch
        XCTAssertTrue(elapsed.waitForExistence(timeout: 5))
    }

    /// Show Pose in the ellipsis menu opens the figure's preview in a
    /// sheet, and the workout clock keeps running underneath.
    func testFigureOpensPreviewSheetAndTimerKeepsRunning() throws {
        let elapsed = app.staticTexts.matching(identifier: "elapsedTime").firstMatch
        XCTAssertTrue(elapsed.waitForExistence(timeout: 5))
        let before = elapsed.label

        let preview = app.descendants(matching: .any).matching(NSPredicate(format: "label == %@", "Push-Up figure")).firstMatch
        let done = app.buttons["posePreviewDone"]
        // The sheet's Done button is what shows the pick took; the figure is checked after.
        pickExerciseAction("Show Pose", until: { done.exists || preview.exists })
        XCTAssertTrue(preview.waitForExistence(timeout: 5), "the sheet shows the figure")
        done.tap()
        XCTAssertTrue(preview.waitForNonExistence(timeout: 5))

        // Generous: the hosted macOS runner can starve the app for seconds at
        // a time, and the clock only has to move at all.
        let advanced = expectation(for: NSPredicate(format: "label != %@", before), evaluatedWith: elapsed)
        wait(for: [advanced], timeout: 15)
    }

    // MARK: - Form cues

    /// The link under the inputs, not the ellipsis menu's item of the same name.
    private var youTubeLink: XCUIElement {
        app.descendants(matching: .any).matching(identifier: "formCuesWatchLink").firstMatch
    }

    /// The card's inputs sit at the top, on screen without scrolling, and the
    /// reference content starts hidden.
    func testCardInputsAreVisibleWithoutScrolling() throws {
        let reps = app.textFields["repsField"].firstMatch
        XCTAssertTrue(reps.waitForExistence(timeout: 5))
        XCTAssertTrue(reps.isHittable, "The reps field must be visible without scrolling")
        XCTAssertTrue(app.buttons["logSetButton"].firstMatch.isHittable,
                      "Log Set must be visible without scrolling")
        XCTAssertFalse(youTubeLink.exists)
        XCTAssertFalse(app.descendants(matching: .any)["sessionNoteField"].exists,
                       "The session note lives in the ellipsis menu, not on the card")
    }

    /// Form Cues & Video in the ellipsis menu shows the video link; Hide Form Cues hides it.
    func testFormCuesShowAndHideFromTheEllipsisMenu() throws {
        let link = youTubeLink
        pickExerciseAction("Form Cues & Video", until: { link.exists }, tookWhenMenuOffers: "Hide Form Cues")
        pickExerciseAction("Hide Form Cues", until: { !link.exists }, tookWhenMenuOffers: "Form Cues & Video")
    }

    /// #187: the ellipsis menu offers the video link itself, without
    /// opening the form cues first. The fixture has no curated video, so it
    /// searches YouTube, and the header shows no play button.
    func testEllipsisMenuOffersTheYouTubeLink() throws {
        XCTAssertFalse(app.buttons["watchVideoButton"].exists)
        let actions = app.buttons["Exercise actions"].firstMatch
        let item = app.buttons["Search on YouTube"]
        for _ in 0..<3 where !item.exists {
            XCTAssertTrue(actions.waitForExistence(timeout: 5))
            actions.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
            _ = item.waitForExistence(timeout: 3)
        }
        XCTAssertTrue(item.exists, "the ellipsis menu offers Search on YouTube")
    }

    /// The ellipsis menu opens the exercise's note.
    func testSessionNoteOpensFromTheEllipsisMenu() throws {
        let noteSheet = app.navigationBars["Push-Up"]
        pickExerciseAction("Add Note", until: { noteSheet.exists })
    }

    /// Picks `name` from the card's ellipsis menu until `element` shows.
    private func pickExerciseAction(_ name: String, until element: XCUIElement,
                                    file: StaticString = #filePath, line: UInt = #line) {
        pickExerciseAction(name, until: { element.exists }, file: file, line: line)
    }

    /// `taken` is the item a toggle's menu offers once the pick has taken
    /// (Hide Form Cues after Form Cues & Video): seeing it means the effect is
    /// only slow to show, so the menu is closed and the effect waited for,
    /// rather than the pick tried again against an item no longer there.
    private func pickExerciseAction(_ name: String, until done: @escaping () -> Bool,
                                    tookWhenMenuOffers taken: String? = nil,
                                    file: StaticString = #filePath, line: UInt = #line) {
        let actions = app.buttons["Exercise actions"].firstMatch
        // As with the Why-short menu: a tap on an item while the menu is still
        // animating open only dismisses it, so reopen the menu and pick again
        // until the item's effect shows.
        // The ellipsis is tapped at its centre: the iOS 26 simulator reports its
        // Menu as not hittable, as it does the Why-short chip's, so tap() fails.
        let item = app.buttons[name]
        for _ in 0..<5 where !done() {
            // A pick that landed on a neighbour leaves the card covered, and
            // every later try would miss the menu: come back from the browser
            // the YouTube link opens, and close the sheet Add Note opens.
            if app.state != .runningForeground { app.activate() }
            let strayDone = app.buttons["Done"].firstMatch
            if strayDone.exists, strayDone.isHittable {
                strayDone.tap()
                _ = strayDone.waitForNonExistence(timeout: 5)
            }
            XCTAssertTrue(actions.waitForExistence(timeout: 5), "the card lost its ellipsis menu",
                          file: file, line: line)
            // A menu still open from the last try would be closed by this tap.
            if !item.exists {
                actions.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
            }
            guard item.waitForExistence(timeout: 3) else {
                // The last pick took and the menu now offers its opposite:
                // close the menu with a tap on the clock, which does nothing
                // else, and give the starved runner time to show the effect.
                if let taken, app.buttons[taken].exists {
                    app.staticTexts.matching(identifier: "elapsedTime").firstMatch
                        .coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
                    let tookEffect = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in done() }, object: nil)
                    _ = XCTWaiter().wait(for: [tookEffect], timeout: 20)
                    break
                }
                // A dropped tap opens no menu; open it again.
                continue
            }
            // As with Form broke down, asking isHittable before the menu lays the
            // item out fails the test, and the iOS 26 simulator can find no hit
            // point on it. Wait until its frame holds still between two reads, so
            // a tap can't land on the item that was there a moment before, then
            // tap that frame, offset from the app's origin.
            var frame = CGRect.infinite
            let settled = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in
                // Reading the frame of an item whose menu has closed fails the test.
                guard item.exists else { return false }
                let now = item.frame
                defer { frame = now }
                return !now.isInfinite && !now.isEmpty && now == frame
            }, object: nil)
            guard XCTWaiter().wait(for: [settled], timeout: 5) == .completed else { continue }
            app.coordinate(withNormalizedOffset: .zero)
                .withOffset(CGVector(dx: frame.midX, dy: frame.midY)).tap()
            // Generous: the hosted macOS runner can starve the app for seconds
            // at a time while the menu closes and a sheet comes up.
            let tookEffect = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in done() }, object: nil)
            if XCTWaiter().wait(for: [tookEffect], timeout: 10) == .completed { return }
        }
        if !done() {
            let onScreen = app.buttons.allElementsBoundByIndex.map(\.label)
            XCTFail("picking \(name) from the ellipsis menu never took effect; app state \(app.state.rawValue), buttons: \(onScreen)",
                    file: file, line: line)
        }
    }

    // MARK: - Rest Timer

    /// Logging a set on any exercise shows the rest timer in the header.
    func testLogSetShowsRestTimer() throws {
        XCTAssertTrue(app.buttons["logSetButton"].firstMatch.waitForExistence(timeout: 5))
        app.buttons["logSetButton"].firstMatch.tap()
        XCTAssertTrue(app.staticTexts["Rest"].waitForExistence(timeout: 3))
        XCTAssertTrue(app.buttons["Skip Rest"].exists)
    }

    /// The rest pane's buttons are big enough for a tired thumb, and Skip Rest
    /// is as wide as the two above it.
    func testRestPaneButtonsAreFullSize() throws {
        XCTAssertTrue(app.buttons["logSetButton"].firstMatch.waitForExistence(timeout: 5))
        app.buttons["logSetButton"].firstMatch.tap()
        assertRestTimerFits(in: app)

        let minus = app.buttons["restMinus15Button"].firstMatch.frame
        let plus = app.buttons["restPlus15Button"].firstMatch.frame
        let skip = app.buttons["Skip Rest"].firstMatch.frame
        for frame in [minus, plus, skip] {
            XCTAssertEqual(frame.height, 44, accuracy: 1)
            XCTAssertGreaterThanOrEqual(frame.width, 63)
        }
        XCTAssertEqual(skip.width, plus.maxX - minus.minX, accuracy: 1)
    }

    // MARK: - Play a section

    /// Main's play button runs it in App Leads; a set logged there and
    /// Back to list bring the set, and the rest it started, into the list.
    func testPlayingASectionBringsItsSetsBackToTheList() throws {
        let play = app.buttons["sectionPlay-fixture-section-main"]
        XCTAssertTrue(play.waitForExistence(timeout: 5))
        XCTAssertFalse(app.staticTexts["loggedSetLabel"].exists)
        play.tap()

        let back = app.buttons["Back to list"]
        XCTAssertTrue(back.waitForExistence(timeout: 5))
        // Back to list replaces App Leads' Finish. The list's own Finish is
        // still in the tree under the cover, so look in App Leads' bar only.
        let appLeadsBar = app.navigationBars.containing(.button, identifier: "Back to list").firstMatch
        XCTAssertFalse(appLeadsBar.buttons["Finish"].exists)
        // By identifier: the list's own Log Set is still in the tree too.
        app.buttons["logSet"].firstMatch.tap()
        XCTAssertTrue(app.buttons["Skip Rest"].waitForExistence(timeout: 3))
        // With the rest counting down the app is never idle, and on a slow
        // runner a tap on Back to list can be dropped: tap again while it is
        // still there rather than failing on the first miss.
        for _ in 0..<3 where back.exists {
            back.tap()
            if back.waitForNonExistence(timeout: 10) { break }
        }

        XCTAssertFalse(back.exists, "Back to list never closed App Leads")
        XCTAssertTrue(app.staticTexts["loggedSetLabel"].firstMatch.waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["restSecondsRemaining"].waitForExistence(timeout: 3))
        XCTAssertTrue(app.buttons["Finish"].exists)
        // Main still has sets to log, so its button stays.
        XCTAssertTrue(play.exists)
    }

    /// Log Set and the exercise's name are the same size in the list and in
    /// App Leads.
    func testLogSetAndTitleMatchBetweenTheModes() throws {
        let listLogSet = app.buttons["logSetButton"].firstMatch
        XCTAssertTrue(listLogSet.waitForExistence(timeout: 5))
        let logSetHeight = listLogSet.frame.height
        let title = NSPredicate(format: "identifier == 'exerciseTitle' AND label == 'Push-Up'")
        let titleHeight = app.staticTexts.matching(title).firstMatch.frame.height
        XCTAssertGreaterThan(titleHeight, 0)

        app.buttons["sectionPlay-fixture-section-main"].tap()

        let guidedLogSet = app.buttons["logSet"].firstMatch
        XCTAssertTrue(guidedLogSet.waitForExistence(timeout: 5))
        XCTAssertEqual(guidedLogSet.label, "Log Set")
        XCTAssertEqual(guidedLogSet.frame.height, logSetHeight, accuracy: 1)
        // The list's title can still be in the tree under App Leads.
        for match in app.staticTexts.matching(title).allElementsBoundByIndex {
            XCTAssertEqual(match.frame.height, titleHeight, accuracy: 1)
        }
    }

    /// Tapping "Skip Rest" dismisses the rest timer.
    func testSkipRestDismissesRestTimer() throws {
        XCTAssertTrue(app.buttons["logSetButton"].firstMatch.waitForExistence(timeout: 5))
        app.buttons["logSetButton"].firstMatch.tap()
        XCTAssertTrue(app.buttons["Skip Rest"].waitForExistence(timeout: 3))
        app.buttons["Skip Rest"].tap()
        XCTAssertFalse(app.staticTexts["Rest"].waitForExistence(timeout: 2))
    }

    /// Tapping +15 s during a rest grows the countdown.
    func testPlusFifteenGrowsTheRestCountdown() throws {
        XCTAssertTrue(app.buttons["logSetButton"].firstMatch.waitForExistence(timeout: 5))
        app.buttons["logSetButton"].firstMatch.tap()
        let countdown = app.staticTexts["restSecondsRemaining"]
        XCTAssertTrue(countdown.waitForExistence(timeout: 3))
        let before = restSeconds(countdown.label)
        XCTAssertGreaterThan(before, 0)

        app.buttons["restPlus15Button"].tap()

        let after = restSeconds(countdown.label)
        XCTAssertGreaterThan(after, before + 10, "\(before)s → \(after)s")
    }

    /// At the largest accessibility text size a logged set's "Set 1" label stays
    /// on one line instead of wrapping mid-word down the row's left edge.
    func testLoggedSetLabelStaysOnOneLineAtLargestTextSize() throws {
        app.terminate()
        app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        app.launch()

        let logSet = app.buttons["logSetButton"].firstMatch
        XCTAssertTrue(logSet.waitForExistence(timeout: 5))
        logSet.tap()

        let setLabels = app.staticTexts.matching(NSPredicate(format: "label == 'Set 1'"))
        XCTAssertTrue(setLabels.firstMatch.waitForExistence(timeout: 3))
        for label in setLabels.allElementsBoundByIndex {
            XCTAssertGreaterThan(label.frame.width, label.frame.height,
                                 "'Set 1' wrapped onto several lines: \(label.frame)")
        }
    }

    /// At the largest accessibility text size a logged set's description moves below
    /// "Set 1" instead of squeezing into a sliver between the label and the buttons.
    func testLoggedSetDescriptionStacksBelowLabelAtLargestTextSize() throws {
        app.terminate()
        app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        app.launch()

        let logSet = app.buttons["logSetButton"].firstMatch
        XCTAssertTrue(logSet.waitForExistence(timeout: 5))
        logSet.tap()

        // By identifier: "Set 1 of 3" heads the card above it.
        let setLabel = app.staticTexts["loggedSetLabel"].firstMatch
        let description = app.staticTexts["loggedSetDescription"].firstMatch
        XCTAssertTrue(setLabel.waitForExistence(timeout: 3))
        XCTAssertTrue(description.waitForExistence(timeout: 3))
        XCTAssertGreaterThanOrEqual(description.frame.minY, setLabel.frame.maxY,
                                    "Description not below 'Set 1': \(description.frame) vs \(setLabel.frame)")
        XCTAssertEqual(description.frame.minX, setLabel.frame.minX, accuracy: 1,
                       "Description not aligned under 'Set 1': \(description.frame) vs \(setLabel.frame)")
    }

    // MARK: - Exercise Timer

    /// Plank Hold is unilateral, so each side has its own timer button.
    func testStartTimerButtonAppearsForTimerExercise() throws {
        expandPlank()
        XCTAssertTrue(app.buttons["Start Left Timer"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Start Right Timer"].exists)
        XCTAssertFalse(app.buttons["Start Timer"].exists, "a unilateral exercise has no shared timer")
    }

    /// There is no timer button for the Push-Up (set-type) exercise, and one
    /// per side for Plank Hold.
    func testOnlyTimerExercisesHaveTimerButton() throws {
        expandPlank()
        XCTAssertTrue(app.buttons["Start Left Timer"].waitForExistence(timeout: 5))
        XCTAssertEqual(app.buttons.matching(identifier: "startLeftTimer").count, 1)
        XCTAssertEqual(app.buttons.matching(identifier: "startRightTimer").count, 1)
    }

    /// Starting a side's timer shows a countdown and replaces "Log Set" with "Stop Early".
    func testStartTimerShowsCountdown() throws {
        expandPlank()
        XCTAssertTrue(app.buttons["Start Left Timer"].waitForExistence(timeout: 5))
        app.buttons["Start Left Timer"].tap()
        XCTAssertTrue(app.buttons["Stop Early"].waitForExistence(timeout: 3))
    }

    /// Timing one side fills it without logging; timing the other logs one set
    /// with both sides and starts the rest.
    func testStopEarlyLogsTimerSet() throws {
        expandPlank()
        timeSideAndStopEarly("Start Left Timer")
        XCTAssertFalse(app.staticTexts["Rest"].exists, "one side timed must not log the set")
        XCTAssertFalse(app.staticTexts["loggedSetLabel"].exists)
        timeSideAndStopEarly("Start Right Timer")
        XCTAssertTrue(app.staticTexts["Rest"].waitForExistence(timeout: 3))
        XCTAssertFalse(app.buttons["Stop Early"].exists)
        XCTAssertEqual(app.staticTexts.matching(identifier: "loggedSetLabel").count, 1)
    }

    // MARK: - Timer reuse (second set)

    /// After a set is timed (which starts rest), skipping rest shows the side timers again.
    /// Validates the bug where the second-set timer was broken.
    func testTimerIsRestartableAfterFirstSet() throws {
        expandPlank()
        timeSideAndStopEarly("Start Left Timer")
        timeSideAndStopEarly("Start Right Timer")
        XCTAssertTrue(app.staticTexts["Rest"].waitForExistence(timeout: 3))
        app.buttons["Skip Rest"].tap()
        XCTAssertTrue(app.buttons["Start Left Timer"].waitForExistence(timeout: 3))
        XCTAssertTrue(app.buttons["Start Right Timer"].exists)
    }

    private func timeSideAndStopEarly(_ button: String) {
        XCTAssertTrue(app.buttons[button].waitForExistence(timeout: 5))
        app.buttons[button].tap()
        XCTAssertTrue(app.buttons["Stop Early"].waitForExistence(timeout: 3))
        app.buttons["Stop Early"].tap()
        XCTAssertTrue(app.buttons["Stop Early"].waitForNonExistence(timeout: 3))
    }

    // MARK: - One timer at a time

    /// Logging a set-type exercise while the exercise timer is running cancels the exercise timer.
    func testLoggingSetCancelsActiveExerciseTimer() throws {
        expandPlank()
        XCTAssertTrue(app.buttons["Start Left Timer"].waitForExistence(timeout: 5))
        app.buttons["Start Left Timer"].tap()
        XCTAssertTrue(app.buttons["Stop Early"].waitForExistence(timeout: 3))
        // Log a set on Push-Up (the set-type exercise), which starts rest and should cancel the exercise timer
        let logSet = app.buttons["logSetButton"].firstMatch
        XCTAssertTrue(logSet.waitForExistence(timeout: 3))
        logSet.tap()
        // Push-Up's Log Set sits above the expanded Plank card, so reaching it scrolls
        // the list, and a tap that lands while the list still glides only stops it.
        if app.buttons["Stop Early"].exists, logSet.isHittable { logSet.tap() }
        XCTAssertTrue(app.buttons["Stop Early"].waitForNonExistence(timeout: 3))
        XCTAssertTrue(app.staticTexts["Rest"].waitForExistence(timeout: 3))
    }

    // MARK: - Current set

    /// The card leads with the set being logged and its target, and moves on
    /// once it is logged.
    func testCardShowsTheCurrentSetAndItsTarget() throws {
        let progress = app.staticTexts["setProgress"].firstMatch
        XCTAssertTrue(progress.waitForExistence(timeout: 5))
        XCTAssertEqual(progress.label, "Set 1 of 3")
        XCTAssertEqual(app.staticTexts["setTarget"].firstMatch.label, "10 reps")
        XCTAssertEqual(app.buttons["logSetButton"].firstMatch.label, "Log Set")

        logSetAndSkipRest()

        XCTAssertEqual(progress.label, "Set 2 of 3")
    }

    /// The bar above the list counts the session's logged sets and its exercises.
    func testSessionProgressCountsLoggedSets() throws {
        let sets = app.staticTexts["sessionSetsProgress"]
        XCTAssertTrue(sets.waitForExistence(timeout: 5))
        XCTAssertTrue(sets.label.hasPrefix("0 of "), sets.label)
        XCTAssertTrue(app.staticTexts["2 exercises"].exists)

        logSetAndSkipRest()

        XCTAssertTrue(sets.label.hasPrefix("1 of "), sets.label)
    }

    // MARK: - Edit Rest Duration

    /// Each standalone rest pane shows an "Edit rest duration" button.
    func testEditRestDurationButtonAppearsOnRestPane() throws {
        XCTAssertTrue(app.staticTexts["Push-Up"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["editRestDurationButton"].firstMatch.waitForExistence(timeout: 3))
    }

    /// Tapping the edit button opens the Rest Duration sheet.
    func testEditRestDurationOpensSheet() throws {
        XCTAssertTrue(app.buttons["editRestDurationButton"].firstMatch.waitForExistence(timeout: 5))
        app.buttons["editRestDurationButton"].firstMatch.tap()
        XCTAssertTrue(app.navigationBars["Rest Duration"].waitForExistence(timeout: 3))
        app.navigationBars["Rest Duration"].buttons["Cancel"].tap()
    }

    /// Saving a new rest duration updates the value shown in the rest pane.
    func testEditRestDurationUpdatesDisplay() throws {
        XCTAssertTrue(app.buttons["editRestDurationButton"].firstMatch.waitForExistence(timeout: 5))
        app.buttons["editRestDurationButton"].firstMatch.tap()
        XCTAssertTrue(app.navigationBars["Rest Duration"].waitForExistence(timeout: 3))
        // Use the accessibility identifier so we get the sheet's field, not a
        // background exercise-input field (the partial sheet leaves background
        // views accessible and firstMatch may resolve to the wrong element).
        let field = app.textFields["restDurationField"]
        XCTAssertTrue(field.waitForExistence(timeout: 3))
        field.tap()
        field.typeText("90")
        app.navigationBars["Rest Duration"].buttons["Save"].tap()
        XCTAssertTrue(app.staticTexts["1:30"].waitForExistence(timeout: 3))
    }

    // MARK: - Cancel

    /// The Cancel button shows a confirmation dialog.
    func testCancelButtonShowsConfirmation() throws {
        XCTAssertTrue(app.buttons["Cancel"].waitForExistence(timeout: 5))
        app.buttons["Cancel"].tap()
        XCTAssertTrue(app.buttons["End Without Saving"].waitForExistence(timeout: 3))
    }

    /// The ladybug sits in the workout's top bar and opens the report sheet.
    func testBugButtonInToolbarOpensReportSheet() throws {
        let bug = app.navigationBars.firstMatch.buttons["bugReportButton"]
        XCTAssertTrue(bug.waitForExistence(timeout: 5))
        bug.tap()
        XCTAssertTrue(app.descendants(matching: .any)["bugReportDescription"].waitForExistence(timeout: 5))
    }

    // MARK: - Keyboard

    /// The keyboard's Done button puts it away, leaving Log Set tappable.
    func testKeyboardDoneDismissesKeyboardAndLeavesLogSetTappable() throws {
        assertKeyboardDoneDismisses(in: app)
    }

    // MARK: - Quick fill

    /// The reps steppers move the field by one, and never below zero.
    func testRepsSteppersStepByOne() throws {
        let reps = app.textFields["repsField"].firstMatch
        XCTAssertTrue(reps.waitForExistence(timeout: 5))
        replaceText(in: reps, with: "10")
        app.buttons["keyboardDone"].firstMatch.tap()

        // Push-Up logs each side, so its steppers are the left row's.
        app.buttons["repsLPlus"].firstMatch.tap()
        XCTAssertEqual(reps.value as? String, "11")
        app.buttons["repsLMinus"].firstMatch.tap()
        app.buttons["repsLMinus"].firstMatch.tap()
        XCTAssertEqual(reps.value as? String, "9")
    }

    /// A set logged in reps alone gets the weighted set's big stepper: − and +
    /// at least 44 pt each way, on either side of the number.
    func testRepsOnlySetHasBigSteppersAroundTheNumber() throws {
        for (field, side) in [("repsField", "L"), ("repsRightField", "R")] {
            let reps = app.textFields[field].firstMatch
            XCTAssertTrue(reps.waitForExistence(timeout: 5), "no \(field)")
            let minus = app.buttons["reps\(side)Minus"].firstMatch.frame
            let plus = app.buttons["reps\(side)Plus"].firstMatch.frame
            XCTAssertLessThanOrEqual(minus.maxX, reps.frame.minX, "− is not left of the \(side) number")
            XCTAssertGreaterThanOrEqual(plus.minX, reps.frame.maxX, "+ is not right of the \(side) number")
            for button in [minus, plus] {
                XCTAssertGreaterThanOrEqual(button.width, 44)
                XCTAssertGreaterThanOrEqual(button.height, 44)
            }
        }
    }

    // MARK: - Editing a logged set

    /// Tapping a logged set opens it in place; a saved edit shows in its row.
    func testEditingTheFirstSetsRepsChangesItsRow() throws {
        let reps = app.textFields["repsField"].firstMatch
        XCTAssertTrue(reps.waitForExistence(timeout: 5))
        replaceText(in: reps, with: "10")
        app.buttons["keyboardDone"].firstMatch.tap()
        logSetAndSkipRest()

        let description = app.staticTexts.matching(identifier: "loggedSetDescription").firstMatch
        XCTAssertTrue(description.waitForExistence(timeout: 3))
        let before = description.label
        description.tap()

        let editReps = app.textFields["editRepsField"]
        XCTAssertTrue(editReps.waitForExistence(timeout: 3))
        XCTAssertEqual(editReps.value as? String, "10")
        replaceText(in: editReps, with: "7")
        app.buttons["editSaveSet"].tap()

        XCTAssertTrue(editReps.waitForNonExistence(timeout: 3))
        let after = app.staticTexts.matching(identifier: "loggedSetDescription").firstMatch
        XCTAssertNotEqual(after.label, before)
        XCTAssertTrue(after.label.contains("7"), "row reads \(after.label)")
        XCTAssertEqual(app.staticTexts.matching(identifier: "loggedSetLabel").count, 1, "the edit added or lost a set")
    }

    /// Cancel leaves the set as it was.
    func testCancellingAnEditKeepsTheSet() throws {
        logSetAndSkipRest()
        let description = app.staticTexts.matching(identifier: "loggedSetDescription").firstMatch
        XCTAssertTrue(description.waitForExistence(timeout: 3))
        let before = description.label
        description.tap()

        let editReps = app.textFields["editRepsField"]
        XCTAssertTrue(editReps.waitForExistence(timeout: 3))
        replaceText(in: editReps, with: "3")
        app.buttons["editCancelSet"].tap()

        XCTAssertTrue(editReps.waitForNonExistence(timeout: 3),
                      "Cancel didn't close the editor. On screen:\n\(app.debugDescription)")
        XCTAssertEqual(app.staticTexts.matching(identifier: "loggedSetDescription").firstMatch.label, before)
    }

    /// Swiping a set away deletes it, with no confirmation.
    func testSwipingASetAwayDeletesIt() throws {
        logSetAndSkipRest()
        let description = app.staticTexts.matching(identifier: "loggedSetDescription").firstMatch
        XCTAssertTrue(description.waitForExistence(timeout: 3))
        // A measured drag, not swipeLeft(), so the row lands in one known state: 110 pt is
        // past half the Delete button and short of the long swipe that deletes outright.
        let start = description.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
        start.press(forDuration: 0.2, thenDragTo: start.withOffset(CGVector(dx: -110, dy: 0)))
        let delete = app.buttons["deleteLoggedSet"]
        XCTAssertTrue(delete.waitForExistence(timeout: 3), "the swipe didn't reveal Delete")
        delete.tap()

        XCTAssertTrue(description.waitForNonExistence(timeout: 3))
        XCTAssertEqual(app.alerts.count, 0)
        XCTAssertEqual(app.sheets.count, 0)
    }

    /// The editor's Delete removes the set, with no confirmation.
    func testDeletingFromTheEditorRemovesTheSet() throws {
        logSetAndSkipRest()
        let description = app.staticTexts.matching(identifier: "loggedSetDescription").firstMatch
        XCTAssertTrue(description.waitForExistence(timeout: 3))
        description.tap()
        let delete = app.buttons["editDeleteSet"]
        XCTAssertTrue(delete.waitForExistence(timeout: 3))
        delete.tap()

        XCTAssertTrue(description.waitForNonExistence(timeout: 3))
        XCTAssertEqual(app.alerts.count, 0)
    }

    // MARK: - RIR and "Why short?"

    /// The final working set with RIR blank logs straight away: no sheet asks for effort.
    func testFinalWorkingSetWithBlankRIRLogsWithoutASheet() throws {
        // Push-Up is 3 × 10; the third set is the final working set.
        for _ in 0..<2 { logSetAndSkipRest() }
        let logSet = app.buttons["logSetButton"].firstMatch
        XCTAssertTrue(logSet.waitForExistence(timeout: 3))
        logSet.tap()
        // Rest only starts once the set is logged; the old sheet held it back.
        XCTAssertTrue(app.buttons["Skip Rest"].waitForExistence(timeout: 3))
        XCTAssertEqual(app.navigationBars.count, 1, "a sheet opened over the workout")
    }

    /// RIR is picked inline and cleared after the set is logged.
    func testInlineRIRIsClearedAfterEachSet() throws {
        let two = app.buttons["rirL-2"].firstMatch
        XCTAssertTrue(two.waitForExistence(timeout: 5))
        two.tap()
        XCTAssertTrue(two.isSelected)
        logSetAndSkipRest()
        XCTAssertFalse(app.buttons["rirL-2"].firstMatch.isSelected)
        XCTAssertTrue(app.staticTexts.matching(identifier: "loggedSetDescription").firstMatch.label.contains("RIR"),
                      "the logged set lost its RIR")
    }

    /// Tapping the selected RIR value clears it, so blank stays a choice.
    func testTappingTheSelectedRIRClearsIt() throws {
        let three = app.buttons["rirL-3"].firstMatch
        XCTAssertTrue(three.waitForExistence(timeout: 5))
        three.tap()
        XCTAssertTrue(three.isSelected)
        three.tap()
        XCTAssertFalse(three.isSelected)
    }

    /// A short set shows "Why short?" on its row; picking a reason relabels the chip.
    func testShortSetShowsWhyShortChip() throws {
        let reps = app.textFields["repsField"].firstMatch
        XCTAssertTrue(reps.waitForExistence(timeout: 5))
        replaceText(in: reps, with: "5")
        app.buttons["keyboardDone"].firstMatch.tap()
        logSetAndSkipRest()

        let chip = app.buttons["whyShortChip"].firstMatch
        XCTAssertTrue(chip.waitForExistence(timeout: 3))
        XCTAssertEqual(chip.label, "Why short?")
        // The item exists while the menu is still animating open, and a tap
        // then only dismisses the menu, even once it reports hittable. The
        // chip still reading "Why short?" means the pick didn't land, so open
        // the menu and pick again; a landed pick is never repeated, since
        // picking the chosen reason again would clear it.
        // The chip is tapped at its centre: the iOS 26 simulator reports the
        // chip's Menu as not hittable, so a plain tap() fails there.
        for _ in 0..<3 {
            chip.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
            let reason = app.buttons["Form broke down"]
            // A dropped tap opens no menu; open it again. The assertion after
            // the loop fails the test if no attempt lands.
            guard reason.waitForExistence(timeout: 3) else { continue }
            // Until the menu lays the item out its frame is infinite, and asking
            // isHittable then fails the test instead of answering false; once
            // laid out, the iOS 26 simulator can still find no hit point on it
            // ("Activation point invalid"), so tap its centre, as Add Note does.
            var frame = CGRect.infinite
            let laidOut = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in
                frame = reason.frame
                return !frame.isInfinite && !frame.isEmpty
            }, object: nil)
            // A menu that never lays its item out on a loaded runner is retried
            // like a dropped tap: tapping the chip again closes it and reopens.
            guard XCTWaiter().wait(for: [laidOut], timeout: 5) == .completed else { continue }
            // Tap the frame just seen, offset from the app's origin: a coordinate
            // relative to the item re-reads its frame at tap time, and a menu
            // still settling can report it infinite again, which raises.
            app.coordinate(withNormalizedOffset: .zero)
                .withOffset(CGVector(dx: frame.midX, dy: frame.midY)).tap()
            // A menu item's action runs as the menu closes, so the chip relabels a
            // beat after the tap: wait for it rather than reading it at once.
            XCTAssertTrue(chip.waitForExistence(timeout: 3))
            let picked = XCTNSPredicateExpectation(predicate: NSPredicate(format: "label == %@", "Form broke down"), object: chip)
            if XCTWaiter().wait(for: [picked], timeout: 5) == .completed { break }
        }
        XCTAssertEqual(chip.label, "Form broke down",
                       "the chip still reads \"\(chip.label)\" after picking Form broke down")
    }

    /// A set that hits its target gets no chip.
    func testSetOnTargetHasNoChip() throws {
        logSetAndSkipRest()
        XCTAssertTrue(app.staticTexts.matching(identifier: "loggedSetLabel").firstMatch.waitForExistence(timeout: 3))
        XCTAssertFalse(app.buttons["whyShortChip"].exists)
    }

    private func logSetAndSkipRest() {
        let logSet = app.buttons["logSetButton"].firstMatch
        XCTAssertTrue(logSet.waitForExistence(timeout: 3))
        logSet.tap()
        let skip = app.buttons["Skip Rest"]
        XCTAssertTrue(skip.waitForExistence(timeout: 3))
        skip.tap()
    }

    /// Clears a field (an empty one reports its placeholder as its value) and types `text`.
    private func replaceText(in field: XCUIElement, with text: String) {
        let current = field.value as? String ?? ""
        // Past the text, which is centred in the big fields: a tap on it can put the
        // cursor before the digits, and the deletes would then remove nothing.
        field.coordinate(withNormalizedOffset: CGVector(dx: 0.95, dy: 0.5)).tap()
        field.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: current.count) + text)
    }
}

/// The rest countdown's "m:ss" as seconds.
func restSeconds(_ label: String) -> Int {
    label.split(separator: ":").reduce(0) { $0 * 60 + (Int($1) ?? 0) }
}

/// The running rest's countdown and controls are inside the screen's width and
/// clear of each other.
func assertRestTimerFits(in app: XCUIApplication, file: StaticString = #filePath, line: UInt = #line) {
    let skip = app.buttons["Skip Rest"].firstMatch
    XCTAssertTrue(skip.waitForExistence(timeout: 10), file: file, line: line)
    // You Lead's list scrolls the pane into view: wait until it holds still, so
    // the frames read one after another belong together.
    var last = CGRect.infinite
    let settled = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in
        let now = skip.frame
        defer { last = now }
        return !now.isInfinite && !now.isEmpty && now == last
    }, object: nil)
    XCTAssertEqual(XCTWaiter().wait(for: [settled], timeout: 15), .completed,
                   "the rest timer never settled", file: file, line: line)

    let screen = app.windows.firstMatch.frame
    let parts: [(name: String, frame: CGRect)] = [
        ("countdown", app.staticTexts["restSecondsRemaining"].firstMatch.frame),
        ("−15s", app.buttons["restMinus15Button"].firstMatch.frame),
        ("+15s", app.buttons["restPlus15Button"].firstMatch.frame),
        ("Skip Rest", skip.frame),
    ]
    for (index, part) in parts.enumerated() {
        XCTAssertFalse(part.frame.isEmpty, "\(part.name) has no size", file: file, line: line)
        XCTAssertGreaterThanOrEqual(part.frame.minX, screen.minX, "\(part.name) is cut off", file: file, line: line)
        XCTAssertLessThanOrEqual(part.frame.maxX, screen.maxX, "\(part.name) is cut off", file: file, line: line)
        for other in parts[(index + 1)...] {
            XCTAssertFalse(part.frame.intersects(other.frame), "\(part.name) overlaps \(other.name)",
                           file: file, line: line)
        }
    }
}

/// Focuses the first reps field, then dismisses the keyboard with its Done button.
/// `logSet` is the Log Set button's identifier or label.
func assertKeyboardDoneDismisses(in app: XCUIApplication, logSet logSetName: String = "logSetButton",
                                 file: StaticString = #filePath, line: UInt = #line) {
    let reps = app.textFields["repsField"].firstMatch
    XCTAssertTrue(reps.waitForExistence(timeout: 5), file: file, line: line)
    reps.tap()
    let done = app.buttons["keyboardDone"].firstMatch
    XCTAssertTrue(done.waitForExistence(timeout: 5), "No Done button over the keyboard", file: file, line: line)
    // Focusing the field brings Log Set up above the keyboard; at the largest
    // text sizes it starts below the fold, so wait for that before putting it away.
    // Generous: the hosted macOS runner can starve the app for seconds at a time.
    let logSet = app.buttons[logSetName].firstMatch
    let inView = XCTNSPredicateExpectation(predicate: NSPredicate(format: "isHittable == true"), object: logSet)
    XCTAssertEqual(XCTWaiter().wait(for: [inView], timeout: 30), .completed,
                   "Log Set not brought above the keyboard", file: file, line: line)
    done.tap()
    XCTAssertTrue(done.waitForNonExistence(timeout: 5), "Keyboard still up after Done", file: file, line: line)
    XCTAssertEqual(app.keyboards.count, 0, file: file, line: line)
    XCTAssertTrue(logSet.isHittable, "Log Set covered after the keyboard went away", file: file, line: line)
}

// MARK: - Toolbar at Largest Text

/// The You Lead toolbar at accessibility-extra-extra-extra-large: the trailing
/// gym / notes / + / Finish group must not cover the elapsed timer,
/// and neither may the leading bug button.
final class WorkoutModeLargeTextUITests: XCTestCase {

    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = [
            "--ui-testing-you-lead",
            "-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL",
        ]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
        app.launch()
    }

    override func tearDownWithError() throws {
        app = nil
    }

    func testToolbarTimerClearsButtonsAtLargestText() throws {
        let bar = app.navigationBars.firstMatch
        let elapsed = bar.staticTexts.matching(identifier: "elapsedTime").firstMatch
        XCTAssertTrue(elapsed.waitForExistence(timeout: 5))
        let cancel = bar.buttons["Cancel"]
        let finish = bar.buttons["Finish"]
        XCTAssertTrue(cancel.isHittable)
        XCTAssertTrue(finish.isHittable)
        XCTAssertTrue(elapsed.isHittable)
        XCTAssertLessThan(cancel.frame.maxX, elapsed.frame.minX)
        let bug = bar.buttons["bugReportButton"]
        XCTAssertTrue(bug.isHittable)
        XCTAssertLessThan(bug.frame.maxX, elapsed.frame.minX)
        for button in bar.buttons.allElementsBoundByIndex where button.exists {
            XCTAssertFalse(elapsed.frame.intersects(button.frame), "timer overlaps \(button.label)")
        }
    }

    /// The rest pane stacks at accessibility sizes, so nothing is squeezed.
    func testRestTimerFitsAtLargestText() throws {
        let logSet = app.buttons["logSetButton"].firstMatch
        XCTAssertTrue(logSet.waitForExistence(timeout: 5))
        logSet.tap()
        assertRestTimerFits(in: app)
    }

    /// The keyboard's Done at accessibility sizes, where the reps field stacks above the weight.
    func testKeyboardDoneDismissesKeyboardAtLargestText() throws {
        assertKeyboardDoneDismisses(in: app)
    }
}

// MARK: - Superset UI Tests

/// UI tests for WorkoutModeView (You Lead) with supersets.
///
/// Each test boots with --ui-testing-you-lead-superset, which launches into
/// WorkoutModeView with the "Leg Circuit" superset fixture:
///   Superset: "Leg Circuit" — 2 rounds, optional, 15s between, 30s after round
///   Member 1: Squat (set, bodyweight)
///   Member 2: Lunge (set, bodyweight)
final class WorkoutModeSupersetUITests: XCTestCase {

    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing-you-lead-superset"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
        app.launch()
    }

    override func tearDownWithError() throws {
        app = nil
    }

    /// The superset group header shows the superset name.
    func testSupersetHeaderVisible() throws {
        XCTAssertTrue(app.staticTexts["Leg Circuit"].waitForExistence(timeout: 5))
    }

    /// Both superset member exercises are rendered inside the group.
    func testMemberExercisesVisible() throws {
        XCTAssertTrue(app.staticTexts["Squat"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["Lunge"].exists)
    }

    /// Round counter shows "1/2" initially (no sets logged yet).
    func testRoundCounterInitial() throws {
        XCTAssertTrue(app.staticTexts["1/2"].waitForExistence(timeout: 5))
    }

    /// Optional badge is shown for the optional superset.
    func testOptionalBadgeVisible() throws {
        XCTAssertTrue(app.staticTexts["Optional"].waitForExistence(timeout: 5))
    }

    /// Skip button is visible for the optional superset.
    func testSkipButtonVisible() throws {
        XCTAssertTrue(app.buttons["Skip"].waitForExistence(timeout: 5))
    }

    /// Tapping Skip collapses the superset and shows "Superset skipped".
    func testSkipCollapsesSuperset() throws {
        XCTAssertTrue(app.buttons["Skip"].waitForExistence(timeout: 5))
        app.buttons["Skip"].tap()
        XCTAssertTrue(app.staticTexts["Superset skipped"].waitForExistence(timeout: 3))
        XCTAssertFalse(app.staticTexts["Squat"].exists)
    }

    /// Tapping Unskip after skipping restores the superset members.
    func testUnskipRestoresMembers() throws {
        XCTAssertTrue(app.buttons["Skip"].waitForExistence(timeout: 5))
        app.buttons["Skip"].tap()
        XCTAssertTrue(app.buttons["Unskip"].waitForExistence(timeout: 3))
        app.buttons["Unskip"].tap()
        XCTAssertTrue(app.staticTexts["Squat"].waitForExistence(timeout: 3))
    }

    /// Rest pane between members shows restBetweenExercisesSec (15s).
    func testBetweenMemberRestDurationShown() throws {
        XCTAssertTrue(app.staticTexts["0:15"].waitForExistence(timeout: 5))
    }

    /// Rest pane after round shows restAfterRoundSec (30s).
    func testAfterRoundRestDurationShown() throws {
        XCTAssertTrue(app.staticTexts["0:30"].waitForExistence(timeout: 5))
    }
}
