import XCTest

/// The first workout tour, from the end of onboarding to the first finished
/// session. Runs on the onboarding stub (`--ui-testing-onboarding`, see
/// `OnboardingUITestStub`): its "Starter Strength" program schedules
/// "Starter Strength A" today, its "Sprint Session" workout goes on the
/// week's queue, and either opens as Push-Up then Plank Hold. The stub
/// clears the tour at launch unless `UI_TEST_KEEP_TOUR=1`. A workout
/// created in Train is kept by the stub, whose exercise catalog is Squat.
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

    // MARK: - One card at a time

    func testTheGettingStartedCardWaitsForTheTourToEnd() throws {
        app.launchArguments.append("--ui-testing-getting-started")
        app.launch()
        startStarterStrength()

        XCTAssertTrue(tourCard.waitForExistence(timeout: 10), "no first workout card on Home")
        let gettingStarted = app.descendants(matching: .any)["gettingStartedCard"]
        XCTAssertFalse(gettingStarted.exists, "the checklist showed beside the tour's card")

        app.buttons["tourNotNowButton"].tap()
        XCTAssertTrue(tourCard.waitForNonExistence(timeout: 5))
        XCTAssertTrue(gettingStarted.waitForExistence(timeout: 5), "the checklist did not take the tour card's place")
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

    func testFinishingEveryExerciseShowsTheFinishCalloutOverTheLargeButton() throws {
        app.launch()
        startStarterStrength()
        app.buttons["tourStartButton"].tapWhenHittable(timeout: 10)

        // Log a set of Push-Up, then move on past it and Plank Hold.
        app.buttons["Log Set"].tapWhenHittable(timeout: 10)
        app.buttons["Skip Rest"].tapWhenHittable()
        app.buttons["Skip"].tapWhenHittable()
        XCTAssertTrue(app.staticTexts["Plank Hold"].waitForExistence(timeout: 5))
        app.buttons["Skip"].tapWhenHittable()

        XCTAssertTrue(app.staticTexts["All Exercises Complete"].waitForExistence(timeout: 5))
        let callout = app.buttons["tourCallout-finish"]
        XCTAssertTrue(callout.waitForExistence(timeout: 5), "no callout on finishing")
        let finish = app.buttons["finishWorkoutButton"]
        XCTAssertTrue(finish.isHittable, "the callout covers Finish")
        XCTAssertLessThanOrEqual(callout.frame.maxY, finish.frame.minY, "the callout is not above the button it points at")

        finish.tap()
        app.buttons["saveAndFinish"].tapWhenHittable()

        let closing = app.descendants(matching: .any)["firstWorkoutClosingLine"]
        XCTAssertTrue(closing.waitForExistence(timeout: 10), "the workout did not finish")
    }

    // MARK: - The guided first workout

    func testBuildingTheFirstWorkoutWalksThroughThreeStepsBackToHome() throws {
        forceExactExercisePicks()
        app.launch()
        buildMyOwn()

        app.buttons["Create a workout"].tapWhenHittable(timeout: 10)

        // 1. Name it, on Add Workout.
        let guide = app.descendants(matching: .any)["firstWorkoutGuide"]
        XCTAssertTrue(guide.waitForExistence(timeout: 10), "no guide on Add Workout")
        XCTAssertEqual(step("name").value as? String, "Current step")
        XCTAssertTrue(step("name").label.hasPrefix("Step 1 of 3"), step("name").label)
        let name = app.textFields["Name"]
        name.tapWhenHittable()
        name.typeText("Leg Day")
        app.navigationBars["New Workout"].buttons["Save"].tap()

        // 2. Add an exercise, on the new workout's own screen.
        XCTAssertTrue(app.navigationBars["Leg Day"].waitForExistence(timeout: 10), "the new workout did not open")
        XCTAssertTrue(guide.waitForExistence(timeout: 5))
        XCTAssertEqual(step("name").value as? String, "Done")
        XCTAssertEqual(step("exercise").value as? String, "Current step")
        app.navigationBars["Leg Day"].buttons["Add"].tap()
        app.buttons["Add Exercise…"].tapWhenHittable()
        let squat = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Squat'")).firstMatch
        XCTAssertTrue(squat.waitForExistence(timeout: 10))
        squat.tap()
        // The picker under this sheet is titled Add Exercise too, with an Add of its own.
        let addExercise = app.buttons["addExerciseToWorkoutButton"]
        XCTAssertTrue(addExercise.waitForExistence(timeout: 10))
        XCTAssertTrue(app.textFields["Sets"].exists)
        XCTAssertTrue(app.textFields["Reps"].exists)
        addExercise.tap()

        // 3. Put it on this week.
        XCTAssertTrue(app.navigationBars["Leg Day"].waitForExistence(timeout: 10))
        XCTAssertTrue(waitForValue("Done", of: step("exercise")), "adding the exercise did not tick step 2")
        XCTAssertEqual(step("week").value as? String, "Current step")
        app.buttons["workoutDetailMenu"].tap()
        app.buttons["Add to This Week"].tapWhenHittable()
        app.navigationBars["Add to This Week"].buttons["Add"].tapWhenHittable()

        // Back on Home, the tour card names the new workout.
        let card = tourCard
        XCTAssertTrue(card.waitForExistence(timeout: 10), "not back on Home with the tour card")
        XCTAssertTrue(app.tabBars.firstMatch.buttons["Home"].isSelected)
        XCTAssertTrue(card.staticTexts["Leg Day"].exists, "the card does not name the new workout")
        XCTAssertEqual(app.buttons["tourStartButton"].label, "Start your first workout")
    }

    func testClosingTheGuideKeepsTheWorkoutAndTheTour() throws {
        app.launch()
        buildMyOwn()
        app.buttons["Create a workout"].tapWhenHittable(timeout: 10)

        let guide = app.descendants(matching: .any)["firstWorkoutGuide"]
        XCTAssertTrue(guide.waitForExistence(timeout: 10))
        app.buttons["firstWorkoutGuideClose"].tap()
        XCTAssertTrue(guide.waitForNonExistence(timeout: 5))

        let name = app.textFields["Name"]
        name.tapWhenHittable()
        name.typeText("Leg Day")
        app.navigationBars["New Workout"].buttons["Save"].tap()

        // Saved as ever: into the list, with no guide to follow.
        let row = app.descendants(matching: .any).matching(NSPredicate(format: "label BEGINSWITH 'Leg Day'")).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 10), "the workout is not in the list")
        XCTAssertFalse(app.navigationBars["Leg Day"].exists)
        XCTAssertFalse(guide.exists)

        // The tour goes on: Home still offers it.
        app.tabBars.firstMatch.buttons["Home"].tap()
        XCTAssertTrue(tourEmptyWeekLine.waitForExistence(timeout: 10))
    }

    func testWithoutTheTourCreatingAWorkoutShowsNoGuide() throws {
        app.launchEnvironment["UI_TEST_PROFILE"] = "accepted"
        app.launch()

        app.buttons["Create a workout"].tapWhenHittable(timeout: 10)

        XCTAssertTrue(app.navigationBars["New Workout"].waitForExistence(timeout: 10))
        XCTAssertFalse(app.descendants(matching: .any)["firstWorkoutGuide"].exists)
    }

    // MARK: - Helpers

    private func step(_ name: String) -> XCUIElement {
        app.descendants(matching: .any)["firstWorkoutGuideStep-\(name)"]
    }

    private func waitForValue(_ value: String, of element: XCUIElement, timeout: TimeInterval = 5) -> Bool {
        let expectation = XCTNSPredicateExpectation(predicate: NSPredicate(format: "value == %@", value), object: element)
        return XCTWaiter().wait(for: [expectation], timeout: timeout) == .completed
    }

    /// The add flow opens on the level used last; the exact level picks one
    /// exercise straight from the list.
    private func forceExactExercisePicks() {
        app.launchArguments += ["-slotDrillDown.lastLevel", "exact"]
    }

    private func buildMyOwn() {
        reachStarterStep(focus: "Strength")
        app.buttons["I'll Build My Own"].tap()
        XCTAssertTrue(app.tabBars.firstMatch.buttons["Home"].waitForExistence(timeout: 10))
    }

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

    /// Next on the two welcome cards, Get Started on the last, then the steps.
    private func reachStarterStep(focus: String) {
        XCTAssertTrue(app.buttons["Next"].waitForExistence(timeout: 5))
        app.buttons["Next"].tap()
        app.buttons["Next"].tap()
        XCTAssertTrue(app.buttons["Get Started"].waitForExistence(timeout: 5))
        app.buttons["Get Started"].tap()
        XCTAssertTrue(app.staticTexts["Units"].waitForExistence(timeout: 5))
        app.buttons["Continue"].tap()
        XCTAssertTrue(app.staticTexts["Experience"].waitForExistence(timeout: 5))
        app.buttons["Continue"].tap()
        XCTAssertTrue(app.buttons[focus].waitForExistence(timeout: 5))
        app.buttons[focus].tap()
        app.buttons["Continue"].tap()
        XCTAssertTrue(app.staticTexts["Starter Program"].waitForExistence(timeout: 5))
    }
}
