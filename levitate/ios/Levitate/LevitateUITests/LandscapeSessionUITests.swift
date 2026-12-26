import XCTest

/// Workout Mode and App Leads in landscape: Workout Mode lists the
/// exercises on the left and works the active one on the right; App Leads keeps
/// the rest countdown beside the inputs instead of over them.
final class LandscapeSessionUITests: XCTestCase {

    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        // Later tests assume portrait.
        XCUIDevice.shared.orientation = .portrait
        app = nil
    }

    private func launchInLandscape(_ argument: String) {
        app.launchArguments = [argument]
        app.launch()
        XCUIDevice.shared.orientation = .landscapeLeft
    }

    // MARK: - Workout Mode

    /// Logging a set in landscape lands it in the right column and counts it in
    /// the exercise list on the left.
    func testWorkoutModeLogsASetInLandscape() throws {
        launchInLandscape("--ui-testing-you-lead")

        let pushUpRow = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Push-Up'"))
            .matching(identifier: "sessionColumnRow").firstMatch
        XCTAssertTrue(pushUpRow.waitForExistence(timeout: 5))
        XCTAssertTrue(pushUpRow.label.hasSuffix("0 of 3 sets"), pushUpRow.label)

        let logSet = app.buttons["logSetButton"].firstMatch
        XCTAssertTrue(logSet.waitForExistence(timeout: 5))
        XCTAssertGreaterThan(logSet.frame.minX, pushUpRow.frame.maxX,
                             "The active exercise belongs in the right column")
        logSet.tap()

        XCTAssertTrue(app.staticTexts["loggedSetLabel"].waitForExistence(timeout: 3))
        XCTAssertTrue(pushUpRow.label.hasSuffix("1 of 3 sets"), pushUpRow.label)
    }

    /// Tapping another exercise in the left column brings it up on the right.
    func testWorkoutModeColumnPicksTheActiveExercise() throws {
        launchInLandscape("--ui-testing-you-lead")

        let plankRow = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Plank Hold'"))
            .matching(identifier: "sessionColumnRow").firstMatch
        XCTAssertTrue(plankRow.waitForExistence(timeout: 5))
        plankRow.tap()
        XCTAssertTrue(app.buttons["Start Left Timer"].waitForExistence(timeout: 3))
    }

    // MARK: - App Leads

    /// The rest countdown sits beside the inputs rather than covering them.
    func testAppLeadsShowsTheRestCountdownBesideTheInputs() throws {
        launchInLandscape("--ui-testing-app-leads")

        let logSet = app.buttons["Log Set"].firstMatch
        XCTAssertTrue(logSet.waitForExistence(timeout: 5))
        logSet.tap()

        let countdown = app.staticTexts["restSecondsRemaining"]
        XCTAssertTrue(countdown.waitForExistence(timeout: 10), "the rest starts once the set is logged")
        let reps = app.textFields["repsField"].firstMatch
        XCTAssertTrue(reps.waitForExistence(timeout: 3))
        XCTAssertTrue(reps.isEnabled, "The inputs must stay usable during the rest")
        XCTAssertLessThan(countdown.frame.maxX, reps.frame.minX, "The countdown belongs beside the inputs")

        app.buttons["Skip Rest"].tap()
        XCTAssertTrue(countdown.waitForNonExistence(timeout: 3))
    }

    /// At the largest text size landscape keeps the stacked layout, so Log Set
    /// has its own row above the other actions.
    func testAppLeadsStacksTheActionBarAtLargestText() throws {
        app.launchArguments = ["--ui-testing-app-leads",
                               "-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        app.launch()
        XCUIDevice.shared.orientation = .landscapeLeft
        let window = app.windows.firstMatch
        let rotated = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in
            window.frame.width > window.frame.height
        }, object: nil)
        XCTAssertEqual(XCTWaiter().wait(for: [rotated], timeout: 10), .completed, "the app never rotated")

        let logSet = app.buttons["Log Set"].firstMatch
        XCTAssertTrue(logSet.waitForExistence(timeout: 5))
        XCTAssertTrue(logSet.isHittable)
        for name in ["Previous", "Pause", "Skip"] {
            XCTAssertGreaterThanOrEqual(app.buttons[name].firstMatch.frame.minY, logSet.frame.maxY,
                                        "\(name) is not below Log Set")
        }
    }
}
