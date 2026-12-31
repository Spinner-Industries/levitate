import XCTest

extension XCUIApplication {
    static let gymStatsArguments = ["--ui-testing", "--ui-testing-social", "--ui-testing-social-user=basic", "--ui-testing-gym-stats"]

    /// Settings → My Gyms, under `--ui-testing-gym-stats`.
    func openMyGyms(file: StaticString = #filePath, line: UInt = #line) {
        openSettings(file: file, line: line)
        let row = descendants(matching: .any).matching(NSPredicate(format: "label == 'My Gyms'")).firstMatch
        scrollToRow(row)
        row.tapWhenHittable()
        XCTAssertTrue(navigationBars["My Gyms"].waitForExistence(timeout: 5), "My Gyms did not open", file: file, line: line)
    }

    /// Opens the stub's gym from My Gyms.
    func openStatsGym(file: StaticString = #filePath, line: UInt = #line) {
        let gym = buttons.matching(NSPredicate(format: "label BEGINSWITH 'Harbor Strength'")).firstMatch
        _ = gym.waitForExistence(timeout: 5)
        scrollToRow(gym)
        gym.tapWhenHittable()
        XCTAssertTrue(navigationBars["Harbor Strength"].waitForExistence(timeout: 5), "the gym did not open", file: file, line: line)
    }

    func gymStatsRow(_ id: String) -> XCUIElement {
        descendants(matching: .any)["gymStats-\(id)"].firstMatch
    }
}

/// Gym Stats on a gym's screen, the notice on My Gyms and the switch in
/// Public Profile, against `GymStatsUITestStub` as Bea Basic.
final class GymStatsUITests: XCTestCase {
    private static let rowIDs = ["members", "sessions", "busiestTimes", "topExercises", "topMachines"]

    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    private func launch(_ mode: String = "full") {
        app.launchArguments = XCUIApplication.gymStatsArguments
        app.launchEnvironment["UI_TEST_GYM_STATS"] = mode
        app.launch()
    }

    private func openGym(_ mode: String) {
        launch(mode)
        app.openMyGyms()
        app.openStatsGym()
    }

    private func element(_ identifier: String) -> XCUIElement {
        app.descendants(matching: .any)[identifier].firstMatch
    }

    private func assertRows(_ labels: [String], file: StaticString = #filePath, line: UInt = #line) {
        for (id, label) in zip(Self.rowIDs, labels) {
            let row = app.gymStatsRow(id)
            _ = row.waitForExistence(timeout: 5)
            app.scrollToRow(row)
            XCTAssertTrue(row.exists, "no \(id) row", file: file, line: line)
            XCTAssertEqual(row.label, label, file: file, line: line)
        }
    }

    private let fullLabels = [
        "Members: 23",
        "Sessions a week: about 42",
        "Busiest times: evening, then morning",
        "Top exercises: 1, Back Squat; 2, Bench Press; 3, Deadlift",
        "Top machines: 1, Hammer Strength Leg Press; 2, Life Fitness Cable Crossover",
    ]

    func testEveryFigureHasAValue() throws {
        openGym("full")
        assertRows(fullLabels)
        XCTAssertFalse(element("gymStatsInsufficient").exists)
    }

    func testFiguresWithTooFewMembersSaySo() throws {
        openGym("partial")
        assertRows(Array(fullLabels.prefix(2)) + [
            "Busiest times: not enough activity yet",
            "Top exercises: not enough activity yet",
            "Top machines: not enough activity yet",
        ])
    }

    func testNoFiguresIsOneLine() throws {
        openGym("none")
        let line = element("gymStatsInsufficient")
        XCTAssertTrue(line.waitForExistence(timeout: 5))
        XCTAssertEqual(line.label, "Not enough activity yet")
        for id in Self.rowIDs {
            XCTAssertFalse(app.gymStatsRow(id).exists, "\(id) has a row of its own")
        }
    }

    func testRetryAfterAFailureWithTheNotesUsableThroughout() throws {
        openGym("failure")
        XCTAssertTrue(app.staticTexts["Couldn't load gym stats"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.gymStatsRow("members").exists)

        let notes = element("gymNotesField")
        notes.tapWhenHittable()
        notes.typeText("Locker 12")
        XCTAssertEqual(notes.value as? String, "Locker 12")

        app.buttons["gymStatsRetry"].tapWhenHittable()
        XCTAssertTrue(app.gymStatsRow("members").waitForExistence(timeout: 5), "Retry did not load the stats")
        XCTAssertFalse(app.staticTexts["Couldn't load gym stats"].exists)
        XCTAssertEqual(notes.value as? String, "Locker 12", "loading the stats lost the note")
        XCTAssertTrue(notes.isEnabled)
        // The keyboard is up, over the rows below these.
        XCTAssertEqual(app.gymStatsRow("members").label, fullLabels[0])
        XCTAssertEqual(app.gymStatsRow("sessions").label, fullLabels[1])
    }

    func testNoticeShowsOnMyGymsOnce() throws {
        launch()
        app.openMyGyms()
        let notice = element("gymStatsNotice")
        XCTAssertTrue(notice.waitForExistence(timeout: 5), "no notice the first time My Gyms opens")
        let gotIt = app.buttons["gymStatsNoticeGotIt"]
        let open = app.buttons["gymStatsNoticeOpenProfile"]
        XCTAssertTrue(gotIt.isHittable)
        XCTAssertTrue(open.isHittable)
        XCTAssertLessThan(gotIt.frame.minX, open.frame.minX, "Got It comes first")

        gotIt.tapWhenHittable()
        XCTAssertTrue(notice.waitForNonExistence(timeout: 5), "Got It left the notice")

        app.terminate()
        app.launchEnvironment["UI_TEST_KEEP_GYM_STATS_NOTICE"] = "1"
        app.launch()
        app.openMyGyms()
        XCTAssertTrue(app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Harbor Strength'")).firstMatch.waitForExistence(timeout: 5))
        XCTAssertFalse(notice.exists, "the notice came back")
    }

    func testNoticeOpensPublicProfile() throws {
        launch()
        app.openMyGyms()
        app.buttons["gymStatsNoticeOpenProfile"].tapWhenHittable()
        XCTAssertTrue(app.navigationBars["Public Profile"].waitForExistence(timeout: 5))
        app.navigationBars["Public Profile"].buttons["My Gyms"].tap()
        XCTAssertTrue(app.navigationBars["My Gyms"].waitForExistence(timeout: 5))
        XCTAssertFalse(element("gymStatsNotice").exists)
    }

    /// As the stub's default user, who has no handle: leaving gym stats
    /// doesn't take one.
    func testTheSwitchIsOnAndStaysOffOnceSaved() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-social"]
        app.launch()
        app.tabBars.buttons["Profile"].tapWhenHittable()

        var toggle = openPublicProfileToggle()
        XCTAssertEqual(toggle.value as? String, "1", "on by default")
        // The identifier sits on the whole row; on some iOS versions only the
        // switch at its trailing end flips it.
        let inner = toggle.switches.firstMatch
        if inner.exists {
            inner.tap()
        } else {
            toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.95, dy: 0.5)).tap()
        }
        let off = XCTNSPredicateExpectation(predicate: NSPredicate(format: "value == '0'"), object: toggle)
        XCTAssertEqual(XCTWaiter().wait(for: [off], timeout: 5), .completed, "the switch did not turn off")
        app.buttons["savePublicProfile"].tap()
        XCTAssertTrue(app.navigationBars["Profile"].waitForExistence(timeout: 5), "Save did not close the form")

        toggle = openPublicProfileToggle()
        XCTAssertEqual(toggle.value as? String, "0", "the switch is back on")
    }

    private func openPublicProfileToggle() -> XCUIElement {
        app.buttons["editPublicProfileLink"].tapWhenHittable()
        XCTAssertTrue(app.navigationBars["Public Profile"].waitForExistence(timeout: 5))
        let toggle = app.switches["gymStatsToggle"]
        app.scrollToRow(toggle)
        XCTAssertTrue(toggle.exists, "no switch")
        return toggle
    }
}
