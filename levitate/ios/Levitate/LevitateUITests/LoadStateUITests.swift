import XCTest

/// Load-failure states: each screen against `LoadFailureUITestStub`, whose
/// first load fails and whose retry succeeds. The failure must read as a
/// failure with a Retry, not as the screen's empty state.
final class LoadStateUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing-load-failure"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    private func launch(_ screen: String) {
        app.launchEnvironment["UI_TEST_LOAD_FAILURE_SCREEN"] = screen
        app.launch()
    }

    /// Waits for the failure, checks the empty state isn't showing, taps Retry
    /// and waits for `recovered`.
    private func assertFailsThenRecovers(
        failedTitle: String,
        emptyText: String?,
        recovered: XCUIElement,
        file: StaticString = #filePath,
        line: UInt = #line
    ) {
        XCTAssertTrue(app.staticTexts[failedTitle].waitForExistence(timeout: 10), file: file, line: line)
        if let emptyText {
            XCTAssertFalse(app.staticTexts[emptyText].exists, file: file, line: line)
        }

        let retry = app.buttons["loadStateRetry"]
        XCTAssertTrue(retry.exists, file: file, line: line)
        // Below a tall header (the calendar's month grid) Retry can start
        // under the fold; it must be reachable, not necessarily on screen.
        for _ in 0..<3 where !retry.isHittable {
            app.swipeUp()
        }
        XCTAssertTrue(retry.isHittable, file: file, line: line)
        retry.tap()

        XCTAssertTrue(recovered.waitForExistence(timeout: 10), file: file, line: line)
        XCTAssertFalse(app.staticTexts[failedTitle].exists, file: file, line: line)
        XCTAssertFalse(app.buttons["loadStateRetry"].exists, file: file, line: line)
    }

    /// A measured drag, not swipeLeft()/swipeRight(), so the row lands with its
    /// swipe actions showing: 110 pt is past half the action button and short
    /// of the long swipe that runs the action outright (as in WorkoutModeUITests).
    private func reveal(_ row: XCUIElement, by dx: CGFloat) {
        let start = row.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
        start.press(forDuration: 0.2, thenDragTo: start.withOffset(CGVector(dx: dx, dy: 0)))
    }

    /// Taps right of a history row's short last line, where it has no text.
    private func tapEmptySpace(of row: XCUIElement) {
        row.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.75)).tap()
    }

    func testFailedHistoryLoadShowsRetryNotEmptyState() throws {
        launch("history")
        assertFailsThenRecovers(
            failedTitle: "Couldn't Load History",
            emptyText: "No Workouts Yet",
            // A NavigationLink in a List can surface as a cell or a button.
            recovered: app.descendants(matching: .any)["historyReportsRow"]
        )
    }

    /// A tap on the empty space beside a row's text opens it too: a title that
    /// wraps leaves the middle of the row empty.
    func testHistoryRowOpensFromItsEmptySpace() throws {
        launch("history")
        let row = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Upper Body")).firstMatch
        assertFailsThenRecovers(failedTitle: "Couldn't Load History", emptyText: "No Workouts Yet", recovered: row)
        tapEmptySpace(of: row)
        XCTAssertTrue(app.navigationBars["Upper Body"].waitForExistence(timeout: 5), "the session didn't open")
    }

    func testSessionHistoryRowOpensFromItsEmptySpace() throws {
        launch("sessionHistoryList")
        let row = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "18 sets")).firstMatch
        assertFailsThenRecovers(failedTitle: "Couldn't Load History", emptyText: "No Sessions Yet", recovered: row)
        tapEmptySpace(of: row)
        XCTAssertTrue(app.navigationBars["Upper Body"].waitForExistence(timeout: 5), "the session didn't open")
    }

    func testFailedHomeLoadShowsRetryNotAnEmptyWeek() throws {
        launch("home")
        assertFailsThenRecovers(
            failedTitle: "Couldn't Load Your Week",
            emptyText: "Nothing scheduled this week",
            recovered: app.staticTexts["Nothing scheduled this week"]
        )
    }

    func testFailedCalendarLoadShowsRetryNotAnEmptyDay() throws {
        launch("calendar")
        assertFailsThenRecovers(
            failedTitle: "Couldn't Load Schedule",
            emptyText: "Nothing on the calendar today",
            recovered: app.staticTexts["Nothing on the calendar today"]
        )
    }

    func testFailedWorkoutLogDetailLoadShowsRetry() throws {
        launch("logDetail")
        assertFailsThenRecovers(
            failedTitle: "Couldn't Load Workout",
            emptyText: nil,
            // LabeledContent rows may merge their label and value.
            recovered: app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", "Duration")).firstMatch
        )
    }

    func testFailedScheduleSheetLoadShowsRetryNotNoWorkouts() throws {
        launch("scheduleSheet")
        assertFailsThenRecovers(
            failedTitle: "Couldn't Load Workouts",
            emptyText: "No workouts available",
            recovered: app.staticTexts["No workouts available"]
        )
    }

    // MARK: - My Routines, Marketplace and the pickers

    func testFailedMyWorkoutsLoadThenAFailingDeleteKeepsTheRow() throws {
        launch("myWorkouts")
        // The row may merge its texts into one label.
        let row = app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", "Test Workout")).firstMatch
        assertFailsThenRecovers(failedTitle: "Couldn't Load Workouts", emptyText: "No Workouts", recovered: row)

        // The stub's delete always fails: the alert says so and the row stays.
        reveal(row, by: -110)
        let delete = app.buttons["Delete"]
        XCTAssertTrue(delete.waitForExistence(timeout: 5), "the swipe didn't reveal Delete")
        delete.tap()
        let alert = app.alerts["Couldn't Delete Workout"]
        XCTAssertTrue(alert.waitForExistence(timeout: 10))
        alert.buttons["OK"].tap()
        XCTAssertTrue(row.waitForExistence(timeout: 5), "the failed delete took the row away")
        XCTAssertFalse(app.staticTexts["No Workouts"].exists)
    }

    func testFailedMyProgressionsLoadShowsRetryNotNoProgressions() throws {
        launch("myProgressions")
        assertFailsThenRecovers(failedTitle: "Couldn't Load Progressions", emptyText: "No Progressions",
                                recovered: app.staticTexts["No Progressions"])
    }

    func testFailedMyExercisesLoadShowsRetryNotNoExercises() throws {
        launch("myExercises")
        assertFailsThenRecovers(failedTitle: "Couldn't Load Exercises", emptyText: "No Exercises",
                                recovered: app.staticTexts["No Exercises"])
    }

    func testFailedMyMovementsLoadShowsRetryNotNoMovements() throws {
        launch("myMovements")
        assertFailsThenRecovers(failedTitle: "Couldn't Load Movements", emptyText: "No Movements",
                                recovered: app.staticTexts["No Movements"])
    }

    /// Train hosts Exercises and Movements under a `switch` in its own
    /// NavigationStack, where `.searchable` never reached the navigation bar;
    /// the field is laid out in the view itself. The host puts
    /// them under Train's sub-tab bar, and the field must show without
    /// scrolling.
    func testMyExercisesSearchShowsNoResultsThenClears() throws {
        launch("myExercises")
        assertFailsThenRecovers(failedTitle: "Couldn't Load Exercises", emptyText: "No Exercises",
                                recovered: app.staticTexts["No Exercises"])
        assertSearchShowsNoResultsThenClears(field: "Search exercises",
                                             emptyText: "Tap + to create your first custom exercise.")
    }

    func testMyMovementsSearchShowsNoResultsThenClears() throws {
        launch("myMovements")
        assertFailsThenRecovers(failedTitle: "Couldn't Load Movements", emptyText: "No Movements",
                                recovered: app.staticTexts["No Movements"])
        assertSearchShowsNoResultsThenClears(field: "Search movements",
                                             emptyText: "Tap + to create your first custom movement.")
    }

    /// With rows in the list the default drawer started hidden, and pulling
    /// the list down didn't reveal it.
    func testMyExercisesSearchWithRowsShowsNoResultsThenRestoresList() throws {
        launch("myExercisesList")
        let row = app.staticTexts.containing(NSPredicate(format: "label BEGINSWITH 'Bicep Curl'")).firstMatch
        assertFailsThenRecovers(failedTitle: "Couldn't Load Exercises", emptyText: nil, recovered: row)
        assertSearchWithRowsShowsNoResultsThenRestores(field: "Search exercises", row: row,
                                                       noResultsTitle: "No Matching Exercises")
    }

    func testMyMovementsSearchWithRowsShowsNoResultsThenRestoresList() throws {
        launch("myMovementsList")
        let row = app.staticTexts["Bench Press"]
        assertFailsThenRecovers(failedTitle: "Couldn't Load Movements", emptyText: nil, recovered: row)
        assertSearchWithRowsShowsNoResultsThenRestores(field: "Search movements", row: row)
    }

    private func assertSearchWithRowsShowsNoResultsThenRestores(
        field: String,
        row: XCUIElement,
        noResultsTitle: String? = nil,
        file: StaticString = #filePath,
        line: UInt = #line
    ) {
        // No pull-down first: the field must be there as the list loads.
        let search = app.searchFields[field]
        XCTAssertTrue(search.waitForExistence(timeout: 5), file: file, line: line)
        search.tap()
        search.typeText("zzqx")
        XCTAssertTrue(app.staticTexts["No results for \"zzqx\"."].waitForExistence(timeout: 5), file: file, line: line)
        XCTAssertFalse(row.exists, file: file, line: line)
        // A search hiding the user's exercises says so, not "No Exercises".
        if let noResultsTitle {
            XCTAssertTrue(app.staticTexts[noResultsTitle].exists, file: file, line: line)
            XCTAssertFalse(app.staticTexts["No Exercises"].exists, file: file, line: line)
        }

        search.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: 4))
        XCTAssertTrue(row.waitForExistence(timeout: 5), file: file, line: line)
    }

    private func assertSearchShowsNoResultsThenClears(
        field: String,
        emptyText: String,
        file: StaticString = #filePath,
        line: UInt = #line
    ) {
        let search = app.searchFields[field]
        XCTAssertTrue(search.waitForExistence(timeout: 5), file: file, line: line)
        search.tap()
        search.typeText("zzqx")
        XCTAssertTrue(app.staticTexts["No results for \"zzqx\"."].waitForExistence(timeout: 5), file: file, line: line)

        search.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: 4))
        XCTAssertTrue(app.staticTexts[emptyText].waitForExistence(timeout: 5), file: file, line: line)
    }

    func testFailedSessionHistoryLoadShowsRetryNotNoSessions() throws {
        launch("sessionHistory")
        assertFailsThenRecovers(failedTitle: "Couldn't Load History", emptyText: "No Sessions Yet",
                                recovered: app.staticTexts["No Sessions Yet"])
    }

    func testFailedMarketplaceWorkoutsLoadShowsRetryNotNoWorkouts() throws {
        launch("marketplaceWorkouts")
        assertFailsThenRecovers(failedTitle: "Couldn't Load Workouts", emptyText: "No Workouts",
                                recovered: app.staticTexts["No Workouts"])
    }

    func testFailedMarketplaceWorkoutDetailLoadShowsRetry() throws {
        launch("marketplaceDetail")
        assertFailsThenRecovers(
            failedTitle: "Couldn't Load Workout",
            emptyText: nil,
            recovered: app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", "Price")).firstMatch
        )
    }

    func testFailedExercisePickerLoadShowsRetryNotNoExercises() throws {
        launch("exercisePicker")
        assertFailsThenRecovers(failedTitle: "Couldn't Load Exercises", emptyText: "No Exercises",
                                recovered: app.staticTexts["No Exercises"])
    }

    func testFailedMovementPickerLoadShowsRetryNotNoMovements() throws {
        launch("movementPicker")
        assertFailsThenRecovers(failedTitle: "Couldn't Load Movements", emptyText: "No Movements",
                                recovered: app.staticTexts["No Movements"])
    }

    /// A search with no results offers Create, like the exercise picker, and the
    /// new movement opens named after the search.
    func testMovementPickerNoResultsOffersCreate() throws {
        launch("movementPicker")
        assertFailsThenRecovers(failedTitle: "Couldn't Load Movements", emptyText: "No Movements",
                                recovered: app.staticTexts["No Movements"])

        let search = app.searchFields["Search movements"]
        XCTAssertTrue(search.waitForExistence(timeout: 5))
        search.tap()
        search.typeText("Zercher Squat")

        let create = app.buttons["Create \u{201C}Zercher Squat\u{201D}"]
        XCTAssertTrue(create.waitForExistence(timeout: 5))
        create.tap()

        XCTAssertTrue(app.navigationBars["New Movement"].waitForExistence(timeout: 5))
        XCTAssertEqual(app.textFields["Name"].value as? String, "Zercher Squat")
    }

    func testFailedGymPickerLoadShowsRetry() throws {
        launch("gymPicker")
        assertFailsThenRecovers(
            failedTitle: "Couldn't Load Your Gyms",
            emptyText: nil,
            recovered: app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", "Fixture Gym")).firstMatch
        )
    }

    // MARK: - Profile, Goals, Equipment and Coach

    func testFailedGoalsLoadThenAFailingCompleteKeepsTheGoal() throws {
        launch("goals")
        // The row may merge its texts into one label.
        let row = app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", "Fixture Goal")).firstMatch
        assertFailsThenRecovers(failedTitle: "Couldn't Load Goals",
                                emptyText: "No active goals. Tap + to add your first goal.", recovered: row)

        // The stub's complete always fails: the alert says so and the goal stays.
        reveal(row, by: 110)
        let complete = app.buttons["Mark Complete"]
        XCTAssertTrue(complete.waitForExistence(timeout: 5), "the swipe didn't reveal Mark Complete")
        complete.tap()
        let alert = app.alerts["Couldn't Complete Goal"]
        XCTAssertTrue(alert.waitForExistence(timeout: 10))
        alert.buttons["OK"].tap()
        XCTAssertTrue(row.exists)
    }

    func testFailedGymsLoadShowsRetryNotNoGyms() throws {
        launch("gyms")
        assertFailsThenRecovers(failedTitle: "Couldn't Load Gyms", emptyText: "No Gyms",
                                recovered: app.staticTexts["No Gyms"])
    }

    func testFailedBandTypesLoadShowsRetry() throws {
        launch("bandTypes")
        assertFailsThenRecovers(failedTitle: "Couldn't Load Band Types", emptyText: nil,
                                recovered: app.staticTexts["Tap + to add a band that isn't in the catalog."])
    }

    func testFailedMachineTypesLoadShowsRetry() throws {
        launch("machineTypes")
        assertFailsThenRecovers(failedTitle: "Couldn't Load Machine Types", emptyText: nil,
                                recovered: app.staticTexts["Tap + to add a machine that isn't in the catalog."])
    }

    func testFailedDocumentsLoadShowsRetryNotNoDocuments() throws {
        launch("documents")
        assertFailsThenRecovers(failedTitle: "Couldn't Load Documents", emptyText: "No Documents",
                                recovered: app.staticTexts["No Documents"])
    }

    /// Through the real Profile entry, not a fixture route.
    func testFailedCoachLoadShowsRetryNotNoCoaches() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-coach-load-failure"]
        app.launch()
        let tabBar = app.tabBars.firstMatch
        XCTAssertTrue(tabBar.waitForExistence(timeout: 10))
        tabBar.buttons["Profile"].tap()
        let coaches = app.buttons["My Coaches"]
        XCTAssertTrue(app.navigationBars["Profile"].waitForExistence(timeout: 5))
        // Coaching sits below the header card, Friends and Training; bring it on screen.
        for _ in 0..<4 where !(coaches.exists && coaches.isHittable) {
            app.swipeUp()
        }
        XCTAssertTrue(coaches.waitForExistence(timeout: 5))
        coaches.tap()
        // A tap while the swiped list is still settling can miss the row, so
        // tap again if My Coaches didn't open.
        let coachesScreen = app.navigationBars["My Coaches"]
        if !coachesScreen.waitForExistence(timeout: 5) { coaches.tap() }
        XCTAssertTrue(coachesScreen.waitForExistence(timeout: 5), "My Coaches never opened")
        assertFailsThenRecovers(failedTitle: "Couldn't Load Coaches",
                                emptyText: "No coaches yet. Find one in Library under Coaches.",
                                recovered: app.staticTexts["No coaches yet. Find one in Library under Coaches."])
    }

    func testFailedInjuriesLoadShowsRetryNotNoInjuries() throws {
        launch("injuries")
        assertFailsThenRecovers(failedTitle: "Couldn't Load Injuries", emptyText: "No Injuries",
                                recovered: app.staticTexts["No Injuries"])
    }

    func testFailedPainHistoryLoadShowsRetryNotNoPainLogs() throws {
        launch("injuryDetail")
        assertFailsThenRecovers(failedTitle: "Couldn't Load Pain History", emptyText: "No pain logs yet.",
                                recovered: app.staticTexts["No pain logs yet."])
    }

    // MARK: - Catalog forms

    func testFailedEquipmentListsShowRetryAndBlockAddUntilThePickersAppear() throws {
        launch("addMarketExercise")
        let name = app.textFields["Name"]
        XCTAssertTrue(name.waitForExistence(timeout: 10))
        name.tap()
        // Return puts the keyboard away.
        name.typeText("Fixture Exercise\n")
        let add = app.navigationBars["Add Exercise"].buttons["Add"]
        XCTAssertTrue(app.staticTexts["Couldn't Load Equipment Lists"].waitForExistence(timeout: 10))
        XCTAssertFalse(add.isEnabled, "Add is offered without the equipment lists")

        assertFailsThenRecovers(
            failedTitle: "Couldn't Load Equipment Lists",
            emptyText: "No bands in catalog yet.",
            // A form's picker merges its title and value into one label.
            recovered: app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", "Resistance type")).firstMatch
        )
        XCTAssertTrue(app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", "Weight type")).firstMatch.exists)
        XCTAssertTrue(add.isEnabled)
    }
}
