import XCTest

/// Nothing is locked, against the social stubs: Bea Basic's account,
/// which holds no entitlement, sees every section a Plus or Coach used to.
final class OpenAccessUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    private func launch(_ extra: [String] = []) {
        app.launchArguments = ["--ui-testing", "--ui-testing-progress", "--ui-testing-social",
                               "--ui-testing-social-user=basic"] + extra
        app.launch()
    }

    private func element(_ identifier: String) -> XCUIElement {
        app.descendants(matching: .any)[identifier]
    }

    private func openTab(_ name: String) {
        let tab = app.tabBars.buttons[name]
        XCTAssertTrue(tab.waitForExistence(timeout: 5))
        tab.tap()
    }

    /// Opens Bea's Leg Day and its menu; whether Send to a Friend is in it.
    private func workoutMenuHasSendToAFriend() -> Bool {
        openTab("Train")
        let workout = app.staticTexts["Bea's Leg Day"]
        XCTAssertTrue(workout.waitForExistence(timeout: 5))
        workout.tap()
        XCTAssertTrue(app.navigationBars["Bea's Leg Day"].waitForExistence(timeout: 5))
        let menu = element("workoutDetailMenu")
        XCTAssertTrue(menu.waitForExistence(timeout: 5))
        menu.tap()
        XCTAssertTrue(app.buttons["Clone to Train"].waitForExistence(timeout: 5), "the menu opened")
        return app.buttons["Send to a Friend"].exists
    }

    private func scrollTo(_ element: XCUIElement) {
        for _ in 0..<6 where !(element.exists && element.isHittable) {
            app.swipeUp()
        }
    }

    func testEverySectionIsUnlocked() throws {
        launch()

        openTab("Progress")
        let friends = app.segmentedControls.buttons["Friends"]
        XCTAssertTrue(friends.waitForExistence(timeout: 5), "the Friends feed is for everyone")
        friends.tap()
        XCTAssertTrue(element("postSummary-00000000-0000-0000-0000-0000000000f1").waitForExistence(timeout: 5),
                      "the feed loads Pat's post")

        openTab("Profile")
        XCTAssertTrue(app.navigationBars["Profile"].waitForExistence(timeout: 5))
        XCTAssertTrue(element("findPeopleLink").waitForExistence(timeout: 5), "social shows on Profile")
        XCTAssertFalse(app.staticTexts["Tier"].exists, "no level badge")
        let goals = app.buttons["Goals"]
        scrollTo(goals)
        XCTAssertTrue(goals.exists, "Goals is for everyone")
        app.openSettings()
        let documents = app.buttons["My Documents"]
        app.scrollToRow(documents)
        XCTAssertTrue(documents.exists, "Health Documents is for everyone")

        XCTAssertTrue(workoutMenuHasSendToAFriend(), "Send to a Friend is for everyone")
    }

    /// Anyone can have a coach; nobody manages clients in the free app.
    func testEveryoneSeesMyCoachesAndNoClients() throws {
        launch(["--ui-testing-coach-load-failure"])

        openTab("Profile")
        XCTAssertTrue(app.navigationBars["Profile"].waitForExistence(timeout: 5))
        let coaches = app.buttons["My Coaches"]
        scrollTo(coaches)
        XCTAssertTrue(coaches.exists, "everyone has the My Coaches row")
        coaches.tap()
        XCTAssertTrue(app.navigationBars["My Coaches"].waitForExistence(timeout: 5))
        // The first load fails under --ui-testing-coach-load-failure; retry.
        let retry = app.buttons["loadStateRetry"]
        XCTAssertTrue(retry.waitForExistence(timeout: 10))
        retry.tap()
        XCTAssertTrue(app.staticTexts["No pending invites."].waitForExistence(timeout: 10))
        XCTAssertFalse(app.buttons["Manage Clients"].exists, "no client list")
        XCTAssertFalse(app.staticTexts["My Pro Workouts"].exists, "no coach dashboard")
    }

    /// A workout accepted from the inbox was itself sent, so it cannot be
    /// sent on.
    func testAcceptedWorkoutHasNoSendToAFriend() throws {
        launch()
        openTab("Train")
        let accept = app.buttons["acceptShare-00000000-0000-0000-0000-0000000000a1"]
        XCTAssertTrue(accept.waitForExistence(timeout: 5))
        accept.tap()
        XCTAssertTrue(app.navigationBars["Pat's Push Day"].waitForExistence(timeout: 5), "Accept opens the copy")
        let menu = element("workoutDetailMenu")
        XCTAssertTrue(menu.waitForExistence(timeout: 5))
        menu.tap()
        XCTAssertTrue(app.buttons["Clone to Train"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.buttons["Send to a Friend"].exists)
    }
}
