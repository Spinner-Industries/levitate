import XCTest

/// Push (#2571), as Bea Basic under `--ui-testing-social`: Profile →
/// Notifications saves each toggle, and a push payload delivered at launch
/// (`--ui-testing-push-payload=<json>`, as `xcrun simctl push` would deliver
/// it) opens the screen its kind names.
final class PushNotificationsUITests: XCTestCase {
    var app: XCUIApplication!

    /// Pat Pro's newest post in `FeedUITestStub`'s feed, which Bea follows.
    private let patPost = "00000000-0000-0000-0000-0000000000f1"
    /// Pat Pro in `SocialUITestStub`.
    private let patID = "00000000-0000-0000-0000-000000000003"

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    private func launch(_ extra: [String] = []) {
        app.launchArguments = ["--ui-testing", "--ui-testing-social", "--ui-testing-social-user=basic"] + extra
        app.launch()
    }

    private func launch(payload: String) {
        launch([#"--ui-testing-push-payload="# + payload])
    }

    private func element(_ identifier: String) -> XCUIElement {
        app.descendants(matching: .any)[identifier]
    }

    /// Profile → Notifications. The row sits below Public Profile and Account
    /// in a lazy list, so it isn't in the tree until it is scrolled to.
    private func openNotificationSettings(file: StaticString = #filePath, line: UInt = #line) {
        if !app.navigationBars["Profile"].exists {
            let profileTab = app.tabBars.buttons["Profile"]
            XCTAssertTrue(profileTab.waitForExistence(timeout: 5), "the tab bar", file: file, line: line)
            profileTab.tap()
            XCTAssertTrue(app.navigationBars["Profile"].waitForExistence(timeout: 5), "Profile", file: file, line: line)
        }
        let link = element("notificationSettingsLink")
        for _ in 0..<8 where !(link.exists && link.isHittable) {
            app.swipeUp()
        }
        XCTAssertTrue(link.exists && link.isHittable, "the Notifications row", file: file, line: line)
        link.tap()
        XCTAssertTrue(app.navigationBars["Notifications"].waitForExistence(timeout: 5), "Notifications opens", file: file, line: line)
    }

    private func flip(_ toggle: XCUIElement) {
        let inner = toggle.switches.firstMatch
        if inner.exists {
            inner.tap()
        } else {
            toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.95, dy: 0.5)).tap()
        }
    }

    func testPrefsRoundTrip() throws {
        launch()
        openNotificationSettings()

        let comments = app.switches["notificationPref-comments"]
        XCTAssertTrue(comments.waitForExistence(timeout: 5), "the Comments toggle")
        for group in ["follows", "fist_bumps", "comments", "shares"] {
            XCTAssertEqual(app.switches["notificationPref-\(group)"].value as? String, "1", "\(group) on by default")
        }
        XCTAssertTrue(app.switches["notificationPref-coach_messages"].exists, "coach messages are offered to everyone (ADR 069)")

        flip(comments)
        let off = XCTNSPredicateExpectation(predicate: NSPredicate(format: "value == '0'"), object: comments)
        XCTAssertEqual(XCTWaiter().wait(for: [off], timeout: 5), .completed, "comments turned off")

        app.navigationBars["Notifications"].buttons["Profile"].tap()
        openNotificationSettings()
        let reopened = app.switches["notificationPref-comments"]
        XCTAssertTrue(reopened.waitForExistence(timeout: 5), "the Comments toggle, reopened")
        XCTAssertEqual(reopened.value as? String, "0", "saved")
        XCTAssertEqual(app.switches["notificationPref-fist_bumps"].value as? String, "1", "the others untouched")
    }

    func testACommentPushOpensThePostDetail() throws {
        launch(payload: #"{"kind":"comment","post_id":"\#(patPost)","comment_id":"c1","actor_id":"\#(patID)"}"#)
        let summary = element("postSummary-\(patPost)")
        XCTAssertTrue(summary.waitForExistence(timeout: 5))
        XCTAssertTrue(summary.label.contains("Push Day"), summary.label)
        XCTAssertTrue(app.buttons["addCommentButton"].exists, "the post's detail, with its comments")

        app.buttons["Close"].tap()
        XCTAssertTrue(app.tabBars.buttons["Home"].waitForExistence(timeout: 5))
    }

    func testAFollowRequestPushOpensTheRequests() throws {
        launch(payload: #"{"kind":"follow_request","follow_id":"f1","actor_id":"\#(patID)"}"#)
        XCTAssertTrue(app.navigationBars["Follow Requests"].waitForExistence(timeout: 5))
    }

    func testANewFollowerPushOpensTheirProfile() throws {
        launch(payload: #"{"kind":"new_follower","follow_id":"f1","actor_id":"\#(patID)"}"#)
        let handle = element("userProfileHandle")
        XCTAssertTrue(handle.waitForExistence(timeout: 5))
        XCTAssertEqual(handle.label, "@persona_pro")
    }

    func testASharedWorkoutPushOpensTrain() throws {
        launch(payload: #"{"kind":"workout_share","share_id":"s1","actor_id":"\#(patID)"}"#)
        XCTAssertTrue(app.tabBars.buttons["Train"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.tabBars.buttons["Train"].isSelected)
    }
}
