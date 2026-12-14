import XCTest

/// The 'This Week' board card at the top of Progress → Friends (#2574),
/// against `FeedUITestStub`'s board over the staging personas: Bea Basic and
/// Pat Pro are friends and both on the board, Pat ahead; Ada Admin has not
/// joined.
final class WeeklyBoardUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    private func launch(as persona: String, _ extra: [String] = []) {
        app.launchArguments = ["--ui-testing", "--ui-testing-progress", "--ui-testing-social",
                               "--ui-testing-social-user=\(persona)"] + extra
        app.launch()
    }

    private func element(_ identifier: String) -> XCUIElement {
        app.descendants(matching: .any)[identifier]
    }

    private func openFriends() {
        let progressTab = app.tabBars.buttons["Progress"]
        XCTAssertTrue(progressTab.waitForExistence(timeout: 5))
        progressTab.tap()
        let friends = app.segmentedControls.buttons["Friends"]
        XCTAssertTrue(friends.waitForExistence(timeout: 5))
        friends.tap()
    }

    func testBoardListsThePersonasInOrder() throws {
        launch(as: "basic")
        openFriends()

        XCTAssertTrue(element("weeklyBoardHeader").waitForExistence(timeout: 5))
        let first = element("boardRow-1")
        XCTAssertTrue(first.waitForExistence(timeout: 5))
        XCTAssertTrue(first.label.hasPrefix("1. Pat Pro, 4 sessions"), first.label)
        XCTAssertTrue(first.label.contains("6-week streak"), first.label)
        XCTAssertTrue(element("boardRow-2").label.hasPrefix("2. Bea Basic, 3 sessions"), element("boardRow-2").label)
        XCTAssertFalse(element("boardRow-3").exists, "Ada isn't Bea's friend and hasn't joined")
        XCTAssertFalse(element("joinBoard").exists)
        XCTAssertTrue(element("friendsFeed").exists, "the feed stays below the card")
    }

    func testRowOpensTheProfile() throws {
        launch(as: "basic")
        openFriends()

        let first = element("boardRow-1")
        XCTAssertTrue(first.waitForExistence(timeout: 5))
        first.tap()
        let name = element("userProfileDisplayName")
        XCTAssertTrue(name.waitForExistence(timeout: 5))
        XCTAssertEqual(name.label, "Pat Pro")
    }

    func testOptedOutShowsThePromptAndJoining() throws {
        launch(as: "admin")
        openFriends()

        let join = app.buttons["joinBoard"]
        XCTAssertTrue(join.waitForExistence(timeout: 5))
        XCTAssertTrue(element("boardJoinPrompt").exists)
        XCTAssertFalse(element("boardRow-1").exists, "opted out, no one is shown")

        join.tap()
        let only = element("boardRow-1")
        XCTAssertTrue(only.waitForExistence(timeout: 5))
        XCTAssertTrue(only.label.hasPrefix("1. Ada Admin"), only.label)
        XCTAssertTrue(element("boardNoFriendsYet").exists, "Ada follows Pat, but Pat doesn't follow back")
        XCTAssertFalse(app.buttons["joinBoard"].exists)
    }

    func testPrivacyToggleLeavesTheBoard() throws {
        launch(as: "basic")
        let profileTab = app.tabBars.buttons["Profile"]
        XCTAssertTrue(profileTab.waitForExistence(timeout: 5))
        profileTab.tap()
        let edit = app.buttons["editPublicProfileLink"]
        XCTAssertTrue(edit.waitForExistence(timeout: 5))
        edit.tap()
        XCTAssertTrue(app.navigationBars["Public Profile"].waitForExistence(timeout: 5))

        let toggle = app.switches["boardOptInToggle"]
        XCTAssertTrue(toggle.waitForExistence(timeout: 5))
        scrollUntilHittable(toggle)
        XCTAssertEqual(toggle.value as? String, "1", "Bea is on the board")
        // The identifier sits on the whole row; on some iOS versions only the
        // switch at its trailing end flips it.
        let inner = toggle.switches.firstMatch
        if inner.exists {
            inner.tap()
        } else {
            toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.95, dy: 0.5)).tap()
        }
        let off = NSPredicate(format: "value == '0'")
        XCTAssertEqual(XCTWaiter().wait(for: [XCTNSPredicateExpectation(predicate: off, object: toggle)], timeout: 5), .completed)
        app.buttons["savePublicProfile"].tap()

        openFriends()
        XCTAssertTrue(app.buttons["joinBoard"].waitForExistence(timeout: 5), "off the board, the card asks to join")
    }

    private func scrollUntilHittable(_ element: XCUIElement) {
        for _ in 0..<6 where !(element.exists && element.isHittable) {
            app.swipeUp()
        }
    }
}
