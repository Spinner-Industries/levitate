import XCTest

/// The first workout tour, from the end of onboarding to the first finished
/// session. Runs on the onboarding stub (`--ui-testing-onboarding`, see
/// `OnboardingUITestStub`): its "Starter Strength" program schedules
/// "Starter Strength A" today, its "Sprint Session" workout goes on the
/// week's queue, and either opens as Push-Up then Plank Hold. The stub
/// clears the tour at launch unless `UI_TEST_KEEP_TOUR=1`.
final class FirstWorkoutTourUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing", "--ui-testing-onboarding"]
        app.launchEnvironment["UI_TEST_PROFILE"] = "onboarding"
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    // MARK: - The card

    func testStartingAProgramShowsTheCardNamingItsFirstWorkout() throws {
        app.launch()
        startStarterStrength()

        let card = tourCard
        XCTAssertTrue(card.waitForExistence(timeout: 10), "no first workout card on Home")
        XCTAssertTrue(card.staticTexts["Your first workout"].exists)
        XCTAssertTrue(card.staticTexts["Starter Strength A"].exists, "the card does not name week one's first workout")
        XCTAssertTrue(app.buttons["tourStartButton"].exists)
        XCTAssertEqual(app.buttons["tourStartButton"].label, "Start your first workout")
        XCTAssertTrue(app.buttons["tourNotNowButton"].exists)
        XCTAssertFalse(tourEmptyWeekLine.exists)
    }

    func testAddingTheStarterWorkoutShowsTheCard() throws {
        app.launch()
        reachStarterStep(focus: "Sport")
        let sprint = labelled("Sprint Session")
        XCTAssertTrue(sprint.waitForExistence(timeout: 5))
        sprint.tap()

        let card = tourCard
        XCTAssertTrue(card.waitForExistence(timeout: 10), "no first workout card on Home")
        XCTAssertTrue(card.staticTexts["Sprint Session"].exists, "the card does not name the added workout")
        XCTAssertEqual(app.buttons["tourStartButton"].label, "Start your first workout")
    }

    func testSkipShowsTheEmptyWeekLine() throws {
        app.launch()
        XCTAssertTrue(app.buttons["Skip"].waitForExistence(timeout: 5))
        app.buttons["Skip"].tap()

        let line = tourEmptyWeekLine
        XCTAssertTrue(line.waitForExistence(timeout: 10), "no tour line on the empty week")
        XCTAssertEqual(line.label, "Pick a program or build a workout, and the app walks you through your first session.")
        XCTAssertTrue(app.buttons["Browse programs"].exists)
        XCTAssertTrue(app.buttons["Create a workout"].exists)
        XCTAssertFalse(tourCard.exists, "an empty week has no workout to name")
    }

    func testNotNowEndsTheTourForGood() throws {
        app.launch()
        startStarterStrength()
        XCTAssertTrue(tourCard.waitForExistence(timeout: 10))

        app.buttons["tourNotNowButton"].tap()

        XCTAssertTrue(tourCard.waitForNonExistence(timeout: 5), "Not now left the card")
        XCTAssertTrue(labelled("Starter Strength A").exists, "the week itself stays")

        // Relaunch as the same user, now onboarded, keeping the tour as it was:
        // an active tour would show its line over the stub's fresh, empty week.
        app.terminate()
        app.launchEnvironment["UI_TEST_PROFILE"] = "accepted"
        app.launchEnvironment["UI_TEST_KEEP_TOUR"] = "1"
        app.launch()

        XCTAssertTrue(app.buttons["Browse programs"].waitForExistence(timeout: 10))
        XCTAssertFalse(tourEmptyWeekLine.exists, "the tour came back after a relaunch")
        XCTAssertFalse(tourCard.exists)
    }

    // MARK: - The session

    func testTheFirstWorkoutRunsInAppLeadsWithCalloutsAndEndsWithTheClosingLine() throws {
        app.launch()
        startStarterStrength()
        let start = app.buttons["tourStartButton"]
        XCTAssertTrue(start.waitForExistence(timeout: 10))
        start.tap()

        // App Leads, with the set callout above Log Set.
        let logSet = app.buttons["Log Set"]
        XCTAssertTrue(logSet.waitForExistence(timeout: 10), "the session did not open")
        XCTAssertTrue(app.staticTexts["Push-Up"].exists)
        let setCallout = app.buttons["tourCallout-logSet"]
        XCTAssertTrue(setCallout.waitForExistence(timeout: 5), "no callout on logging the first set")
        XCTAssertTrue(setCallout.label.hasPrefix("Tip:"), setCallout.label)
        XCTAssertTrue(logSet.isHittable, "the callout covers Log Set")

        // Logging the set puts it away; the first rest brings the rest callout.
        logSet.tap()
        XCTAssertTrue(setCallout.waitForNonExistence(timeout: 5))
        let restCallout = app.buttons["tourCallout-rest"]
        XCTAssertTrue(restCallout.waitForExistence(timeout: 5), "no callout at the first rest")
        XCTAssertTrue(app.buttons["restPlus15Button"].isHittable, "the callout covers the rest buttons")
        app.buttons["Skip Rest"].tap()
        XCTAssertTrue(restCallout.waitForNonExistence(timeout: 5))

        // Logging the next set brings no set callout back: each shows once.
        XCTAssertTrue(logSet.waitForExistence(timeout: 5))
        XCTAssertFalse(setCallout.exists)

        app.navigationBars.buttons["Finish"].tapWhenHittable()
        app.buttons["saveAndFinish"].tapWhenHittable()

        let closing = app.descendants(matching: .any)["firstWorkoutClosingLine"]
        XCTAssertTrue(closing.waitForExistence(timeout: 10), "no closing line on the completion screen")
        XCTAssertTrue(closing.label.contains("That's your first workout. It's saved in Train → History, and your trends build in Progress."),
                      closing.label)

        app.buttons["Done"].tap()
        XCTAssertTrue(app.tabBars.firstMatch.buttons["Home"].waitForExistence(timeout: 10))
        XCTAssertTrue(tourCard.waitForNonExistence(timeout: 5), "the card stayed after the first session")
    }

    // MARK: - Helpers

    private var tourCard: XCUIElement {
        app.descendants(matching: .any)["firstWorkoutTourCard"]
    }

    private var tourEmptyWeekLine: XCUIElement {
        app.descendants(matching: .any)["firstWorkoutTourEmptyWeek"]
    }

    /// An element whose label starts with `name`: a card's label joins its texts.
    private func labelled(_ name: String) -> XCUIElement {
        app.descendants(matching: .any).matching(NSPredicate(format: "label BEGINSWITH %@", name)).firstMatch
    }

    private func startStarterStrength() {
        reachStarterStep(focus: "Strength")
        let strength = labelled("Starter Strength")
        XCTAssertTrue(strength.waitForExistence(timeout: 5))
        strength.tap()
        let start = app.navigationBars["Start Program"].buttons["Start"]
        XCTAssertTrue(start.waitForExistence(timeout: 5))
        start.tap()
        XCTAssertTrue(app.tabBars.firstMatch.buttons["Home"].waitForExistence(timeout: 10))
    }

    private func reachStarterStep(focus: String) {
        XCTAssertTrue(app.buttons["Get Started"].waitForExistence(timeout: 5))
        app.buttons["Get Started"].tap()
        app.buttons["Continue"].tap()
        XCTAssertTrue(app.staticTexts["Experience"].waitForExistence(timeout: 5))
        app.buttons["Continue"].tap()
        XCTAssertTrue(app.buttons[focus].waitForExistence(timeout: 5))
        app.buttons[focus].tap()
        app.buttons["Continue"].tap()
        XCTAssertTrue(app.staticTexts["Starter Program"].waitForExistence(timeout: 5))
    }
}
