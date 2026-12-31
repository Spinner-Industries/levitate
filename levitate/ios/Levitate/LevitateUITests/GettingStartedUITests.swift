import XCTest

/// The getting started card on Home, from the stub under
/// --ui-testing-getting-started: "Schedule a workout" and "Finish a session"
/// done, "Add an activity" and "Connect a service" not, unless
/// `UI_TEST_GETTING_STARTED_DONE` names other done steps. A dismissal is
/// kept in memory for the launch. Home's week is empty
/// (--ui-testing-empty-home).
final class GettingStartedUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing", "--ui-testing-empty-home", "--ui-testing-getting-started"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    func testTheCardCountsTwoOfFourWithTheDoneRowsTicked() throws {
        app.launch()
        XCTAssertTrue(card.waitForExistence(timeout: 10), "no getting started card on Home")

        let header = element("gettingStartedHeader")
        XCTAssertEqual(header.label, "Getting started, 2 of 4 done")
        XCTAssertEqual(row("schedule_workout").label, "Schedule a workout")
        XCTAssertEqual(row("schedule_workout").value as? String, "done")
        XCTAssertEqual(row("finish_session").value as? String, "done")
        XCTAssertEqual(row("add_activity").value as? String, "not done")
        XCTAssertEqual(row("connect_integration").value as? String, "not done")
        XCTAssertFalse(app.buttons["gettingStartedRow-schedule_workout"].exists, "a done row is a button")
        XCTAssertTrue(app.buttons["gettingStartedRow-add_activity"].exists)
        XCTAssertTrue(app.buttons["Dismiss getting started"].exists)

        // The empty week stays, above the card.
        XCTAssertTrue(app.buttons["Browse programs"].exists)
    }

    func testAddAnActivityOpensTheAddActivityForm() throws {
        app.launch()
        app.buttons["gettingStartedRow-add_activity"].tapWhenHittable(timeout: 10)
        XCTAssertTrue(app.navigationBars["Add Activity"].waitForExistence(timeout: 5), "the add-activity form did not open")
    }

    func testConnectAServiceOpensProfileOnIntegrations() throws {
        app.launch()
        app.buttons["gettingStartedRow-connect_integration"].tapWhenHittable(timeout: 10)
        XCTAssertTrue(app.navigationBars["Integrations"].waitForExistence(timeout: 5), "Integrations did not open")
        XCTAssertTrue(app.tabBars.firstMatch.buttons["Profile"].isSelected)
    }

    func testScheduleAWorkoutOpensAddToThisWeek() throws {
        app.launchEnvironment["UI_TEST_GETTING_STARTED_DONE"] = "add_activity,connect_integration"
        app.launch()
        app.buttons["gettingStartedRow-schedule_workout"].tapWhenHittable(timeout: 10)
        XCTAssertTrue(app.navigationBars["Add to This Week"].waitForExistence(timeout: 5), "the Add to This Week sheet did not open")
    }

    func testFinishASessionOpensTrainOnWorkouts() throws {
        app.launchEnvironment["UI_TEST_GETTING_STARTED_DONE"] = "add_activity,connect_integration"
        app.launch()
        app.buttons["gettingStartedRow-finish_session"].tapWhenHittable(timeout: 10)
        XCTAssertTrue(app.navigationBars["Train"].waitForExistence(timeout: 5), "Train did not open")
        let workouts = app.buttons["subTab.Workouts"]
        XCTAssertTrue(workouts.waitForExistence(timeout: 5))
        XCTAssertTrue(workouts.isSelected)
        XCTAssertFalse(app.navigationBars["New Workout"].exists, "a new workout opened")
    }

    func testDismissRemovesTheCardForGood() throws {
        app.launch()
        XCTAssertTrue(card.waitForExistence(timeout: 10))
        app.buttons["Dismiss getting started"].tap()
        XCTAssertTrue(card.waitForNonExistence(timeout: 5), "× left the card")

        let tabs = app.tabBars.firstMatch
        tabs.buttons["Train"].tap()
        XCTAssertTrue(app.navigationBars["Train"].waitForExistence(timeout: 5))
        tabs.buttons["Home"].tap()
        XCTAssertTrue(app.buttons["Browse programs"].waitForExistence(timeout: 5))
        XCTAssertFalse(card.exists, "the card came back on returning to Home")
    }

    // MARK: - Helpers

    private var card: XCUIElement {
        element("gettingStartedCard")
    }

    private func row(_ key: String) -> XCUIElement {
        element("gettingStartedRow-\(key)")
    }

    private func element(_ identifier: String) -> XCUIElement {
        app.descendants(matching: .any)[identifier]
    }
}
