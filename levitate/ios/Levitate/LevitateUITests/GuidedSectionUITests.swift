import XCTest

/// A section the coach set to Guided (ADR 062, #2666), on WorkoutModeView with
/// `--ui-testing-you-lead-guided`: Main holds one set of Push-Up, then the
/// Guided Finisher two sets of Burpees.
final class GuidedSectionUITests: XCTestCase {

    /// The PR smoke pass runs the card-to-App-Leads round trip; Start now and
    /// Stay in list run in the full suite, to keep the pass inside its budget.
    private static let nonSmokeTests: Set<String> = [
        "testStartNowOpensAppLeadsAtOnce",
        "testStayInListDismissesTheCardForGoodAndKeepsThePlayButton",
    ]

    var app: XCUIApplication!

    override func setUpWithError() throws {
        try skipIfSmokeRun(slowTests: Self.nonSmokeTests)
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing-you-lead-guided"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
        app.launch()
    }

    override func tearDownWithError() throws {
        app = nil
    }

    private var card: XCUIElement { app.staticTexts["Guided section: Finisher"] }

    /// Logs Main's only set, which reaches the Guided Finisher.
    private func finishMain() {
        let logSet = app.buttons["logSetButton"].firstMatch
        XCTAssertTrue(logSet.waitForExistence(timeout: 5))
        XCTAssertFalse(card.exists, "Finisher isn't reached while Main has a set left")
        XCTAssertTrue(app.buttons["sectionPlay-fixture-section-finisher"].exists)
        logSet.tap()
        XCTAssertTrue(card.waitForExistence(timeout: 5))
    }

    func testReachingTheGuidedSectionCountsDownIntoAppLeadsAndBackToListKeepsItsSets() throws {
        finishMain()

        // No tap: the card's countdown opens App Leads on its own.
        let back = app.buttons["Back to list"]
        XCTAssertTrue(back.waitForExistence(timeout: 8))
        app.buttons["Log Set"].firstMatch.tap()
        back.tap()

        XCTAssertTrue(back.waitForNonExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["loggedSetLabel"].firstMatch.waitForExistence(timeout: 5))
        // Offered once: coming back doesn't bring the card up again.
        XCTAssertFalse(card.exists)
        XCTAssertTrue(app.buttons["sectionPlay-fixture-section-finisher"].exists)
    }

    func testStartNowOpensAppLeadsAtOnce() throws {
        finishMain()
        app.buttons["Start now"].tap()
        XCTAssertTrue(app.buttons["Back to list"].waitForExistence(timeout: 3))
    }

    func testStayInListDismissesTheCardForGoodAndKeepsThePlayButton() throws {
        finishMain()
        app.buttons["Stay in list"].tap()

        XCTAssertTrue(card.waitForNonExistence(timeout: 3))
        // Past the countdown nothing opens, and the card doesn't return.
        XCTAssertFalse(app.buttons["Back to list"].waitForExistence(timeout: 5))
        XCTAssertFalse(card.exists)
        let play = app.buttons["sectionPlay-fixture-section-finisher"]
        XCTAssertTrue(play.exists)
        play.tap()
        XCTAssertTrue(app.buttons["Back to list"].waitForExistence(timeout: 5))
    }
}
