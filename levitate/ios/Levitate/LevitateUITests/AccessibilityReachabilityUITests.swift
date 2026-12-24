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

    private func scrollUntilHittable(_ element: XCUIElement) {
        for _ in 0..<6 where !(element.exists && element.isHittable) {
            app.swipeUp()
        }
    }
}
