import XCTest

/// Home is the plan: the queued row's actions, moved from the
/// Schedule tab's retired This Week view. Boots with --ui-testing-home-plan:
/// one workout scheduled today (reported as wrong), and one queued workout,
/// "Mobility Flow", not repeating, whose repeat and remove calls succeed.
/// `UI_TEST_HOME_TODAY` changes today: `none`, `done`, or `two` workouts.
final class HomePlanUITests: XCTestCase {
    var app: XCUIApplication!

    /// The queued row's name; it opens the workout, so it may surface as a button.
    private var mobilityFlow: XCUIElement {
        app.descendants(matching: .any).matching(NSPredicate(format: "label BEGINSWITH 'Mobility Flow'")).firstMatch
    }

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

    func testRepeatWeeklyToggleFlipsOnHome() throws {
        let repeatButton = app.buttons["Repeat weekly"]
        XCTAssertTrue(repeatButton.waitForExistence(timeout: 10))
        repeatButton.tap()
        XCTAssertTrue(app.buttons["Stop repeating weekly"].waitForExistence(timeout: 5))
    }

    func testRemoveTakesTheQueuedWorkoutOffHome() throws {
        let name = mobilityFlow
        XCTAssertTrue(name.waitForExistence(timeout: 10))
        app.buttons["Remove"].tap()

        let gone = expectation(for: NSPredicate(format: "exists == false"), evaluatedWith: name)
        wait(for: [gone], timeout: 5)
    }

    func testAssignToADayOpensTheAssignSheet() throws {
        let assign = app.buttons["Assign to a day"]
        XCTAssertTrue(assign.waitForExistence(timeout: 10))
        assign.tap()
        XCTAssertTrue(app.navigationBars["Assign a Day"].waitForExistence(timeout: 5))
    }

    /// The entry editor chooses the weekdays a queued workout is pinned to.
    func testEditDaysOpensTheWeekdayChoice() throws {
        let edit = app.buttons["Edit days"]
        XCTAssertTrue(edit.waitForExistence(timeout: 10))
        edit.tap()
        XCTAssertTrue(app.navigationBars["Edit Days"].waitForExistence(timeout: 5))
        let monday = app.buttons["weekday-1"]
        XCTAssertTrue(monday.waitForExistence(timeout: 5))
        monday.tap()
        XCTAssertTrue(monday.isSelected)
        XCTAssertFalse(app.staticTexts["Times per week: 1"].exists, "pinned days set how often it runs")
    }

    func testAReportedWorkoutShowsItsFlag() throws {
        XCTAssertTrue(app.descendants(matching: .any)["scheduledFlagIndicator"].waitForExistence(timeout: 10))
    }

    func testAddToThisWeekOpensTheAddSheet() throws {
        let add = app.buttons["Add to This Week"]
        XCTAssertTrue(add.waitForExistence(timeout: 10))
        add.tap()
        XCTAssertTrue(app.navigationBars["Add to This Week"].waitForExistence(timeout: 5))
    }

    /// Today's single row is not echoed as an empty week.
    func testAPopulatedWeekShowsNoEmptyStateCopy() throws {
        XCTAssertTrue(mobilityFlow.waitForExistence(timeout: 10))
        XCTAssertFalse(app.staticTexts["Nothing scheduled this week"].exists)
        XCTAssertFalse(app.staticTexts["Nothing scheduled for today."].exists)
    }

    // MARK: - The hero card

    /// The hero and its full-width Start are on screen without scrolling,
    /// clear of where the tab bar sits (this host has none), and above Home's
    /// other cards.
    func testTheHeroAndItsStartShowWithoutScrolling() throws {
        let start = app.buttons["todayStartButton"]
        XCTAssertTrue(start.waitForExistence(timeout: 10))
        XCTAssertTrue(hero.exists)
        XCTAssertTrue(start.isHittable)
        let screen = app.windows.firstMatch.frame
        XCTAssertLessThan(start.frame.maxY, screen.maxY - 100)
        XCTAssertGreaterThan(start.frame.width, screen.width * 0.7, "Start is not full width")
        XCTAssertLessThan(start.frame.maxY, app.buttons["togetherJoinWorkout"].frame.minY, "a prompt sits above the hero")
        XCTAssertTrue(labelled(containing: "2 exercises · about 45 min").waitForExistence(timeout: 5), "no summary line")
    }

    func testASecondWorkoutTodayStaysAsARowUnderTheHero() throws {
        relaunch(today: "two")
        let first = app.buttons["Start Test Workout"]
        let second = app.buttons["Start Evening Session"]
        XCTAssertTrue(first.waitForExistence(timeout: 10))
        XCTAssertTrue(second.exists)
        XCTAssertLessThan(first.frame.maxY, second.frame.minY)
        XCTAssertGreaterThan(first.frame.width, second.frame.width, "only the hero's Start is full width")
    }

    func testNothingTodaySaysSoWithNoStart() throws {
        relaunch(today: "none")
        XCTAssertTrue(app.staticTexts["Nothing scheduled for today."].waitForExistence(timeout: 10))
        XCTAssertTrue(hero.exists)
        XCTAssertFalse(app.buttons["todayStartButton"].exists)
    }

    func testADoneDaySaysSoWithNoStart() throws {
        relaunch(today: "done")
        XCTAssertTrue(app.staticTexts["Done for today."].waitForExistence(timeout: 10))
        XCTAssertTrue(hero.exists)
        XCTAssertFalse(app.buttons["todayStartButton"].exists)
    }

    // MARK: - Helpers

    private var hero: XCUIElement {
        app.descendants(matching: .any)["homeHeroCard"]
    }

    private func labelled(containing text: String) -> XCUIElement {
        app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", text)).firstMatch
    }

    private func relaunch(today: String) {
        app.terminate()
        app.launchEnvironment["UI_TEST_HOME_TODAY"] = today
        app.launch()
    }
}
