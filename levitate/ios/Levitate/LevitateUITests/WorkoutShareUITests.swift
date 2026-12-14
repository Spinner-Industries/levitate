import XCTest

/// The finish screen's 'Share to Followers' (#2558). `--ui-testing-finish-share`
/// shows the finish screen for a log `FeedUITestStub` knows; Done leads to the
/// Friends feed, so a shared session shows up there. Signed in as Bea Basic.
final class WorkoutShareUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
        app.launchArguments = ["--ui-testing", "--ui-testing-social", "--ui-testing-social-user=basic",
                               "--ui-testing-finish-share"]
    }

    override func tearDownWithError() throws {
        app = nil
    }

    private func element(_ identifier: String) -> XCUIElement {
        app.descendants(matching: .any)[identifier]
    }

    private func sharedPost(caption: String) -> XCUIElement {
        app.descendants(matching: .any)
            .matching(NSPredicate(format: "identifier BEGINSWITH 'postCaption-' AND label == %@", caption)).firstMatch
    }

    private var toggle: XCUIElement { app.switches["shareToFollowersToggle"] }

    /// Turns sharing on. The identifier sits on the whole row; on some iOS
    /// versions only the switch at its trailing end flips it.
    private func turnSharingOn(file: StaticString = #filePath, line: UInt = #line) {
        let inner = toggle.switches.firstMatch
        if inner.exists {
            inner.tap()
        } else {
            toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.95, dy: 0.5)).tap()
        }
        let on = NSPredicate(format: "value == '1'")
        XCTAssertEqual(XCTWaiter().wait(for: [XCTNSPredicateExpectation(predicate: on, object: toggle)], timeout: 5), .completed,
                       "Share to Followers should be on", file: file, line: line)
    }

    func testFinishWithTheToggleOnPostsToTheFeed() throws {
        app.launch()
        XCTAssertTrue(toggle.waitForExistence(timeout: 5))
        XCTAssertEqual(toggle.value as? String, "0", "Share Workouts by Default is off for Bea")
        turnSharingOn()

        let caption = element("shareCaptionField")
        XCTAssertTrue(caption.waitForExistence(timeout: 5))
        caption.tap()
        caption.typeText("First session with the new app")
        app.buttons["Done"].tap()

        XCTAssertTrue(app.navigationBars["Friends"].waitForExistence(timeout: 5))
        XCTAssertTrue(sharedPost(caption: "First session with the new app").waitForExistence(timeout: 5),
                      "the feed shows the shared session")
    }

    func testFinishWithTheToggleOffPostsNothing() throws {
        app.launch()
        XCTAssertTrue(toggle.waitForExistence(timeout: 5))
        XCTAssertFalse(element("shareCaptionField").exists, "the caption appears only when sharing")
        app.buttons["Done"].tap()

        XCTAssertTrue(app.navigationBars["Friends"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.descendants(matching: .any)["postSummary-00000000-0000-0000-0000-0000000000f1"].waitForExistence(timeout: 5))
        let ownPosts = app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH 'postSummary-' AND label CONTAINS 'UI Test Workout'"))
        XCTAssertEqual(ownPosts.count, 0, "nothing was shared")
    }

    func testFilteredCaptionShowsTheReasonAndStays() throws {
        app.launch()
        XCTAssertTrue(toggle.waitForExistence(timeout: 5))
        turnSharingOn()
        let caption = element("shareCaptionField")
        XCTAssertTrue(caption.waitForExistence(timeout: 5))
        caption.tap()
        caption.typeText("objectionable")
        app.buttons["Done"].tap()

        let error = element("shareError")
        XCTAssertTrue(error.waitForExistence(timeout: 5))
        XCTAssertEqual(error.label, "Couldn't share: Text contains prohibited content.")
        XCTAssertFalse(app.navigationBars["Friends"].exists, "the finish screen stays")
    }
}
