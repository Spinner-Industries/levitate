import XCTest

/// Resume an unfinished workout from Home. Boots Home with
/// --ui-testing-home-plan and seeds a saved You Lead session of the fixture
/// workout, two sets of Push-Up logged, with --ui-testing-resume-draft.
final class ResumeWorkoutUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing-home-plan", "--ui-testing-resume-draft"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
        app.launch()
    }

    override func tearDownWithError() throws {
        app = nil
    }

    func testHomeShowsTheWorkoutInProgressCard() throws {
        XCTAssertTrue(app.staticTexts["Workout in progress"].waitForExistence(timeout: 10))
        XCTAssertTrue(app.staticTexts["Test Workout"].exists)
        XCTAssertTrue(app.staticTexts["Started 20 min ago · 2 sets logged"].exists)
        XCTAssertTrue(app.buttons["resumeWorkoutButton"].exists)
        XCTAssertTrue(app.buttons["discardWorkoutButton"].exists)
    }

    /// The workout in progress is the hero: Resume is full width, and today's
    /// workout is a row under it.
    func testTheWorkoutInProgressTakesTheHerosPlace() throws {
        let resume = app.buttons["resumeWorkoutButton"]
        let start = app.buttons["todayStartButton"]
        XCTAssertTrue(resume.waitForExistence(timeout: 10))
        XCTAssertTrue(start.waitForExistence(timeout: 10))
        XCTAssertTrue(resume.isHittable)
        XCTAssertGreaterThan(resume.frame.width, app.windows.firstMatch.frame.width * 0.7, "Resume is not full width")
        XCTAssertLessThan(resume.frame.maxY, start.frame.minY)
        XCTAssertLessThan(start.frame.width, resume.frame.width)
    }

    func testResumeOpensWorkoutModeWithTheLoggedSets() throws {
        let resume = app.buttons["resumeWorkoutButton"]
        XCTAssertTrue(resume.waitForExistence(timeout: 10))
        resume.tap()

        let elapsed = app.staticTexts.matching(identifier: "elapsedTime").firstMatch
        XCTAssertTrue(elapsed.waitForExistence(timeout: 10))
        XCTAssertTrue(app.staticTexts["Push-Up"].exists)
        XCTAssertEqual(app.staticTexts.matching(identifier: "loggedSetLabel").count, 2)
        XCTAssertTrue(elapsed.label.hasPrefix("20:"), "the session clock picks up from when it started, not \(elapsed.label)")
    }

    /// From review: coming back from a section's App Leads run must not
    /// re-run the session's startup, which would restore the draft over the
    /// sets logged since resuming.
    func testPlayingASectionAfterResumingKeepsEverySet() throws {
        let resume = app.buttons["resumeWorkoutButton"]
        XCTAssertTrue(resume.waitForExistence(timeout: 10))
        resume.tap()

        let play = app.buttons["sectionPlay-fixture-section-main"]
        XCTAssertTrue(play.waitForExistence(timeout: 10))
        XCTAssertEqual(app.staticTexts.matching(identifier: "loggedSetLabel").count, 2)
        play.tap()
        let back = app.buttons["Back to list"]
        XCTAssertTrue(back.waitForExistence(timeout: 5))
        // Push-Up's third set, the first one after the draft.
        app.buttons["Log Set"].firstMatch.tap()
        back.tap()
        XCTAssertTrue(back.waitForNonExistence(timeout: 5))

        // Push-Up is done, so it shows as a collapsed row; open it to count.
        let pushUp = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Push-Up'")).firstMatch
        if pushUp.waitForExistence(timeout: 3) { pushUp.tap() }
        let sets = app.staticTexts.matching(identifier: "loggedSetLabel")
        let three = expectation(for: NSPredicate(format: "count == 3"), evaluatedWith: sets)
        wait(for: [three], timeout: 5)

        let elapsed = app.staticTexts.matching(identifier: "elapsedTime").firstMatch
        XCTAssertTrue(elapsed.label.hasPrefix("20:") || elapsed.label.hasPrefix("21:"),
                      "the session clock carried on through the run, not \(elapsed.label)")
    }

    func testDiscardAsksFirstAndThenRemovesTheCard() throws {
        let discard = app.buttons["discardWorkoutButton"]
        XCTAssertTrue(discard.waitForExistence(timeout: 10))
        discard.tap()

        let confirm = app.buttons["Discard Workout"]
        XCTAssertTrue(confirm.waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["Workout in progress"].exists, "nothing is discarded before confirming")
        confirm.tap()

        XCTAssertTrue(app.staticTexts["Workout in progress"].waitForNonExistence(timeout: 5))
    }

    func testStartingAnotherWorkoutAsksToDiscardTheUnfinishedOne() throws {
        let start = app.buttons["todayStartButton"]
        XCTAssertTrue(start.waitForExistence(timeout: 10))
        start.tap()

        XCTAssertTrue(app.buttons["Discard and Start"].waitForExistence(timeout: 10))
        XCTAssertFalse(app.staticTexts.matching(identifier: "elapsedTime").firstMatch.exists,
                       "no session starts until the discard is confirmed")
        app.buttons["Discard and Start"].tap()

        XCTAssertTrue(app.staticTexts.matching(identifier: "elapsedTime").firstMatch.waitForExistence(timeout: 10))
        XCTAssertEqual(app.staticTexts.matching(identifier: "loggedSetLabel").count, 0, "the new session starts empty")
    }
}
