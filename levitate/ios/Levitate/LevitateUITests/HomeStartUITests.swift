import XCTest

/// Start on Home's hero card. Boots with --ui-testing-home-plan, which
/// hosts Home with one You Lead workout scheduled today and serves its detail
/// from a fixture, with no remembered mode.
final class HomeStartUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing-home-plan"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
        app.launch()
    }

    override func tearDownWithError() throws {
        app = nil
    }

    /// Tapping Start opens Workout Mode straight away: no Start Workout dialog
    /// and no stop at the workout's detail screen.
    func testStartFromHomeOpensWorkoutModeWithoutADialog() throws {
        let start = app.buttons["todayStartButton"]
        XCTAssertTrue(start.waitForExistence(timeout: 10))
        start.tap()

        XCTAssertTrue(app.staticTexts.matching(identifier: "elapsedTime").firstMatch.waitForExistence(timeout: 10))
        XCTAssertTrue(app.staticTexts["Push-Up"].exists)
        XCTAssertFalse(app.buttons["You Lead (Default)"].exists)
        XCTAssertFalse(app.buttons["Combine with Other Workout"].exists)
    }

    /// A long press on Start offers the modes, and the picked one opens.
    func testPickingAppLeadsFromStartOpensAppLeads() throws {
        let start = app.buttons["todayStartButton"]
        XCTAssertTrue(start.waitForExistence(timeout: 10))
        start.press(forDuration: 1)
        app.buttons["App Leads"].tapWhenHittable()

        XCTAssertTrue(app.buttons["Log Set"].waitForExistence(timeout: 10), "App Leads did not open")
    }

    /// The Start button is its own element, separate from the name that opens
    /// the workout's detail.
    func testStartIsSeparateFromTheRow() throws {
        XCTAssertTrue(app.buttons["todayStartButton"].waitForExistence(timeout: 10))
        XCTAssertEqual(app.buttons["todayStartButton"].label, "Start Test Workout")
    }
}
