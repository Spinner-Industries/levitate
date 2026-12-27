import XCTest

/// Controls the QA simulator driver couldn't reach because they weren't
/// accessibility elements of their own. The driver taps elements,
/// never coordinates, so each must be found by itself and be hittable.
final class AccessibilityReachabilityUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    /// "Sides" and the button are separate elements, not one merged
    /// "Sides, Both sides", and tapping the button walks the full cycle.
    func testLateralityButtonIsItsOwnElementAndCycles() throws {
        app.launchArguments = ["--ui-testing-laterality"]
        app.launch()

        let button = app.buttons["lateralityButton"]
        XCTAssertTrue(button.waitForExistence(timeout: 10))
        XCTAssertTrue(button.isHittable)
        XCTAssertEqual(button.label, "Both sides")
        XCTAssertTrue(app.staticTexts["Sides"].exists)

        // Cells excluded: in a Form, the row's cell can carry its children's
        // labels joined, though VoiceOver still visits them one by one.
        let merged = app.descendants(matching: .any).matching(NSPredicate(
            format: "label == %@ AND elementType != %@",
            "Sides, Both sides", NSNumber(value: XCUIElement.ElementType.cell.rawValue)))
        XCTAssertEqual(merged.count, 0)
        // Not asserted: that the row's value text is gone. It is hidden from
        // VoiceOver, but XCUITest's automation tree still lists it as a static
        // text, so its absence can't be checked from here.

        for expected in ["Each side separately", "Left side only", "Right side only", "Both sides"] {
            button.tap()
            XCTAssertTrue(app.buttons["lateralityButton"].waitForExistence(timeout: 2))
            XCTAssertEqual(app.buttons["lateralityButton"].label, expected)
        }
    }

    /// The sheet opens with the keyboard up; scrolled to the end, the footer's
    /// Privacy Policy link and the Remove screenshot toggle are still in the tree.
    func testBugReportFooterIsReachableAfterScrolling() throws {
        app.launchArguments = ["--ui-testing-bug-report"]
        app.launch()

        XCTAssertTrue(app.descendants(matching: .any)["bugReportDescription"].waitForExistence(timeout: 10))

        // On a new simulator the system's slide-to-type introduction covers the keys,
        // and until it's dismissed the form didn't scroll under a drag.
        let keyboard = app.keyboards.firstMatch
        _ = keyboard.waitForExistence(timeout: 10)
        let introductionContinue = app.buttons["Continue"].firstMatch
        if introductionContinue.waitForExistence(timeout: 3) { introductionContinue.tap() }
        // The first drag starts on the form itself: a plain swipeUp() on the app can
        // start on the keyboard, which scrolls nothing.
        let middle = CGVector(dx: 0.5, dy: 0.5)
        app.staticTexts["What did you expect?"].firstMatch.coordinate(withNormalizedOffset: middle)
            .press(forDuration: 0.05, thenDragTo: app.navigationBars["Report a Problem"].coordinate(withNormalizedOffset: middle))
        XCTAssertTrue(keyboard.waitForNonExistence(timeout: 5),
                      "scrolling the form left the keyboard up. On screen:\n\(app.debugDescription)")

        // Each is checked as the scroll reaches it: a List drops cells that are
        // scrolled well off screen, so the toggle may be gone by the footer.
        let removeToggle = app.switches["bugReportRemoveScreenshot"]
        scrollUntilHittable(removeToggle)
        XCTAssertTrue(removeToggle.exists, "no Remove screenshot toggle. On screen:\n\(app.debugDescription)")
        XCTAssertTrue(removeToggle.isHittable)

        let privacyLink = app.descendants(matching: .any)["bugReportPrivacyPolicy"]
        scrollUntilHittable(privacyLink)
        XCTAssertTrue(privacyLink.exists)
        XCTAssertTrue(privacyLink.isHittable)
        XCTAssertEqual(privacyLink.label, "Privacy Policy")
    }

    /// A goal row is one element with the Button trait, not three static
    /// texts, and activating it opens Edit Goal.
    func testGoalRowIsOneButtonThatOpensEditGoal() throws {
        app.launchArguments = ["--ui-testing-load-failure"]
        app.launchEnvironment["UI_TEST_LOAD_FAILURE_SCREEN"] = "goals"
        app.launch()

        let retry = app.buttons["loadStateRetry"]
        XCTAssertTrue(retry.waitForExistence(timeout: 10), "no Retry")
        retry.tap()

        // The merged label is what proves the three texts became one element;
        // in a List it can surface as a button or as its cell, so any type.
        let row = app.descendants(matching: .any)["goalRow"]
        XCTAssertTrue(row.waitForExistence(timeout: 10), "no goalRow element")
        XCTAssertTrue(row.label.hasPrefix("Fixture Goal, Custom, "),
                      "goalRow label is \"\(row.label)\" (type \(row.elementType.rawValue))")
        XCTAssertTrue(row.isHittable, "goalRow isn't hittable")

        row.tap()
        XCTAssertTrue(app.navigationBars["Edit Goal"].waitForExistence(timeout: 5), "tapping goalRow didn't open Edit Goal")
    }

    /// Home's tip on a fresh install's first visit, signed in, where TipKit
    /// never calls it available: its title, message and Close are whole,
    /// between This Week's + and the tab bar. Here because this class runs on
    /// the iPhone 13 too on pull requests.
    func testHomesFirstVisitTipIsWhollyOnScreen() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-onboarding", "--ui-testing-getting-started", "--ui-testing-tips"]
        app.launchEnvironment["UI_TEST_PROFILE"] = "accepted"
        app.launchEnvironment["UI_TEST_WITHOUT_TIPKIT"] = "1"
        app.launch()

        assertHomesTipIsWhollyOnScreenUntilClosed()
    }

    /// The same over a week with workouts in it, two of them today, which
    /// push This Week down.
    func testHomesTipIsWhollyOnScreenOverAPopulatedWeek() throws {
        app.launchArguments = ["--ui-testing-home-plan", "--ui-testing-tips"]
        app.launchEnvironment["UI_TEST_HOME_TODAY"] = "two"
        app.launchEnvironment["UI_TEST_WITHOUT_TIPKIT"] = "1"
        app.launch()

        assertHomesTipIsWhollyOnScreenUntilClosed()
    }

    private func assertHomesTipIsWhollyOnScreenUntilClosed() {
        let title = app.staticTexts["Plan your week"]
        XCTAssertTrue(title.waitForExistence(timeout: 20), "no tip on the first visit to Home")
        let message = app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH 'A This Week entry takes'")).firstMatch
        let close = app.buttons["Close"].firstMatch
        XCTAssertTrue(message.exists, "no message")
        XCTAssertTrue(close.exists, "no Close")

        // The tip is laid out before Home scrolls to it.
        let window = app.windows.firstMatch.frame
        let tabBar = app.tabBars.firstMatch
        let bottom = tabBar.exists ? tabBar.frame.minY : window.maxY
        XCTAssertTrue(message.waitToSettle(above: bottom), "Home did not scroll to its tip")

        let add = app.buttons["Add to This Week"]
        let addBottom = add.frame.maxY
        for (name, part) in [("title", title), ("message", message), ("Close", close)] {
            let frame = part.frame
            XCTAssertGreaterThanOrEqual(frame.minX, window.minX, "the tip's \(name) is cut off")
            XCTAssertLessThanOrEqual(frame.maxX, window.maxX, "the tip's \(name) is cut off")
            XCTAssertGreaterThanOrEqual(frame.minY, addBottom, "the tip's \(name) is not under +")
            XCTAssertLessThanOrEqual(frame.maxY, bottom, "the tip's \(name) is behind the tab bar")
        }
        XCTAssertFalse(title.frame.intersects(close.frame), "Close covers the title")
        XCTAssertFalse(message.frame.intersects(close.frame), "Close covers the message")
        XCTAssertTrue(add.isHittable, "the tip blocks the rest of Home")

        close.tapWhenHittable()
        XCTAssertTrue(title.waitForNonExistence(timeout: 5), "Close left the tip")
    }

    /// The same visit with This Week wholly below the screen, as the QA
    /// user's cards leave it, and the scroll to it animated.
    func testHomesFirstVisitTipShowsWhenThisWeekStartsBelowTheScreen() throws {
        app.launchArguments = [
            "--ui-testing", "--ui-testing-onboarding", "--ui-testing-getting-started", "--ui-testing-tips",
            "-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityM",
        ]
        app.launchEnvironment["UI_TEST_PROFILE"] = "accepted"
        app.launchEnvironment["UI_TEST_WITHOUT_TIPKIT"] = "1"
        app.launchEnvironment["UIAnimationDurationScale"] = nil
        app.launch()

        let title = app.staticTexts["Plan your week"]
        XCTAssertTrue(title.waitForExistence(timeout: 20), "no tip on the first visit to Home")
        let add = app.buttons["Add to This Week"]
        let tabBar = app.tabBars.firstMatch
        XCTAssertTrue(add.waitToSettle(above: tabBar.frame.minY), "Home did not scroll to its tip")
        XCTAssertTrue(add.isHittable, "+ is not on screen")
        app.buttons["Close"].firstMatch.tapWhenHittable()
        XCTAssertTrue(title.waitForNonExistence(timeout: 5), "Close left the tip")

        // With the tip closed Home stays at its top, which shows where This Week starts.
        app.terminate()
        app.launchEnvironment["UI_TEST_KEEP_TIPS"] = "1"
        app.launch()
        XCTAssertTrue(app.buttons["Dismiss getting started"].waitForExistence(timeout: 10))
        XCTAssertTrue(add.waitForExistence(timeout: 10))
        XCTAssertGreaterThanOrEqual(add.frame.minY, tabBar.frame.minY, "This Week starts on screen, so this test proves nothing")
    }

    /// At the largest text size the workout page shows the workout's whole name
    /// itself, and the navigation bar no longer shows it cut off (#285). Here
    /// because this class runs on the iPhone 13 too on pull requests.
    func testWorkoutNameIsInThePageAtTheLargestTextSize() throws {
        // The together stub gives the workout an exercise.
        openPatsWorkoutAtTheLargestTextSize(["--ui-testing-together"])
        XCTAssertTrue(app.buttons["Start Workout"].waitForExistence(timeout: 10))
        assertNameIsInThePage()
    }

    func testEmptyWorkoutNameIsInThePageAtTheLargestTextSize() throws {
        openPatsWorkoutAtTheLargestTextSize()
        XCTAssertTrue(app.staticTexts["No exercises yet"].waitForExistence(timeout: 10))
        assertNameIsInThePage()
    }

    /// Signed in as Pat, whose inbox is empty: Bea's has a share, whose banner
    /// at this size leaves her list no room to scroll to its workout.
    private func openPatsWorkoutAtTheLargestTextSize(_ extra: [String] = []) {
        app.launchArguments = [
            "--ui-testing", "--ui-testing-social", "--ui-testing-social-user=pro",
            "-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL",
        ] + extra
        app.launch()

        let train = app.tabBars.buttons["Train"]
        XCTAssertTrue(train.waitForExistence(timeout: 10))
        train.tap()
        let workout = app.staticTexts["Pat's Push Day"]
        _ = workout.waitForExistence(timeout: 10)
        scrollUntilHittable(workout)
        workout.tapWhenHittable()
    }

    private func assertNameIsInThePage(file: StaticString = #filePath, line: UInt = #line) {
        let name = app.staticTexts["workoutName"]
        XCTAssertTrue(name.waitForExistence(timeout: 5), "no name in the page", file: file, line: line)
        XCTAssertEqual(name.label, "Pat's Push Day", file: file, line: line)
        XCTAssertTrue(name.isHittable, "the name is not on screen", file: file, line: line)
        XCTAssertTrue(app.navigationBars.staticTexts["Pat's Push Day"].waitForNonExistence(timeout: 5),
                      "the navigation bar still shows the name", file: file, line: line)
    }

    private func scrollUntilHittable(_ element: XCUIElement) {
        for _ in 0..<6 where !(element.exists && element.isHittable) {
            app.swipeUp()
        }
    }
}
