import XCTest

/// The share card's link. On the finish screen
/// (`--ui-testing-finish-share`, signed in as Bea Basic), Share makes the post
/// behind the link first; under `--ui-testing-social` a probe stands in for
/// the system share sheet and lists what it was handed. A link opened at
/// launch (`--ui-testing-open-link=<url>`) opens its post over the tabs.
final class ShareCardLinkUITests: XCTestCase {
    var app: XCUIApplication!

    /// Pat Pro's newest post in `FeedUITestStub`'s feed, which Bea follows.
    private let patPost = "00000000-0000-0000-0000-0000000000f1"
    /// A post Bea can't open whose author has public share cards on.
    private let publicOnlyPost = "00000000-0000-0000-0000-0000000000f9"

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    private func launch(_ extra: [String]) {
        app.launchArguments = ["--ui-testing", "--ui-testing-social", "--ui-testing-social-user=basic"] + extra
        app.launch()
    }

    private func element(_ identifier: String) -> XCUIElement {
        app.descendants(matching: .any)[identifier]
    }

    private var toggle: XCUIElement { app.switches["shareToFollowersToggle"] }

    private func ownPosts(_ caption: String? = nil) -> XCUIElementQuery {
        let predicate = caption.map { NSPredicate(format: "identifier BEGINSWITH 'postCaption-' AND label == %@", $0) }
            ?? NSPredicate(format: "identifier BEGINSWITH 'postSummary-' AND label CONTAINS 'UI Test Workout'")
        return app.descendants(matching: .any).matching(predicate)
    }

    /// Taps Share and checks the share sheet got the card and a `/w/<id>`
    /// link; answers the link.
    @discardableResult
    private func shareAndCheckItems(file: StaticString = #filePath, line: UInt = #line) -> String {
        let share = app.buttons["shareSummaryButton"]
        XCTAssertTrue(share.waitForExistence(timeout: 10), "the card renders", file: file, line: line)
        share.tap()

        XCTAssertTrue(app.navigationBars["Share Sheet"].waitForExistence(timeout: 5), file: file, line: line)
        XCTAssertEqual(element("sharedItemCount").label, "2 items", file: file, line: line)
        XCTAssertTrue(element("sharedImage").exists, "the card image", file: file, line: line)
        let link = element("sharedLink").label
        XCTAssertNotNil(link.range(of: #"^https://[^/]+/w/[0-9a-f-]{36}$"#, options: .regularExpression),
                        "the session's link: \(link)", file: file, line: line)
        app.buttons["Close"].tap()
        return link
    }

    func testShareSendsTheCardAndItsLinkAndKeepsThePostPrivate() throws {
        launch(["--ui-testing-finish-share"])
        XCTAssertTrue(toggle.waitForExistence(timeout: 5))
        XCTAssertEqual(toggle.value as? String, "0")

        let first = shareAndCheckItems()
        XCTAssertEqual(shareAndCheckItems(), first, "sharing again links the same post")

        app.buttons["Done"].tap()
        XCTAssertTrue(app.navigationBars["Friends"].waitForExistence(timeout: 5))
        XCTAssertTrue(element("postSummary-\(patPost)").waitForExistence(timeout: 5))
        XCTAssertEqual(ownPosts().count, 0, "a private post is in no feed")
    }

    func testShareWithSharingOnPostsToFollowersOnce() throws {
        launch(["--ui-testing-finish-share"])
        XCTAssertTrue(toggle.waitForExistence(timeout: 5))
        let inner = toggle.switches.firstMatch
        if inner.exists {
            inner.tap()
        } else {
            toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.95, dy: 0.5)).tap()
        }
        let caption = element("shareCaptionField")
        XCTAssertTrue(caption.waitForExistence(timeout: 5))
        caption.tap()
        caption.typeText("Linked session")

        shareAndCheckItems()
        app.buttons["Done"].tap()

        XCTAssertTrue(app.navigationBars["Friends"].waitForExistence(timeout: 5))
        XCTAssertTrue(ownPosts("Linked session").firstMatch.waitForExistence(timeout: 5))
        XCTAssertEqual(ownPosts("Linked session").count, 1)
    }

    func testLinkOpensThePost() throws {
        launch(["--ui-testing-open-link=/w/\(patPost)"])
        let summary = element("postSummary-\(patPost)")
        XCTAssertTrue(summary.waitForExistence(timeout: 5))
        XCTAssertTrue(summary.label.contains("Push Day"), summary.label)
        XCTAssertTrue(app.buttons["addCommentButton"].exists, "the post's detail, with its comments")

        app.buttons["Close"].tap()
        XCTAssertTrue(app.tabBars.buttons["Home"].waitForExistence(timeout: 5))
    }

    func testLinkToAPostTheUserCannotOpenShowsItsPublicSummary() throws {
        launch(["--ui-testing-open-link=/w/\(publicOnlyPost)"])
        let header = element("publicPostHeader")
        XCTAssertTrue(header.waitForExistence(timeout: 5))
        XCTAssertEqual(header.label, "Ada Admin trained with Levitate")
        // A LabeledContent row may read as one element, its value apart from its label.
        let workout = app.descendants(matching: .any)
            .matching(NSPredicate(format: "label CONTAINS %@ OR value CONTAINS %@", "Ada's Row Day", "Ada's Row Day")).firstMatch
        XCTAssertTrue(workout.exists)
    }

    func testLinkToAMissingPostSaysUnavailable() throws {
        launch(["--ui-testing-open-link=/w/00000000-0000-0000-0000-0000000000ff"])
        XCTAssertTrue(app.staticTexts["Post Unavailable"].waitForExistence(timeout: 5))
    }

    func testPublicShareCardsToggleSaves() throws {
        launch([])
        let profileTab = app.tabBars.buttons["Profile"]
        XCTAssertTrue(profileTab.waitForExistence(timeout: 5))
        profileTab.tap()
        let edit = element("editPublicProfileLink")
        XCTAssertTrue(edit.waitForExistence(timeout: 5))
        edit.tap()
        XCTAssertTrue(app.navigationBars["Public Profile"].waitForExistence(timeout: 5))

        let cards = app.switches["publicCardsToggle"]
        for _ in 0..<4 where !cards.isHittable {
            app.swipeUp()
        }
        XCTAssertTrue(cards.isHittable)
        XCTAssertEqual(cards.value as? String, "0", "off by default")
        let save = app.buttons["savePublicProfile"]
        XCTAssertFalse(save.isEnabled)

        let inner = cards.switches.firstMatch
        if inner.exists {
            inner.tap()
        } else {
            cards.coordinate(withNormalizedOffset: CGVector(dx: 0.95, dy: 0.5)).tap()
        }
        // The switch's value updates a beat after the tap on a slow runner.
        let on = NSPredicate(format: "value == '1'")
        XCTAssertEqual(XCTWaiter().wait(for: [XCTNSPredicateExpectation(predicate: on, object: cards)], timeout: 5), .completed)
        XCTAssertTrue(save.isEnabled)
        save.tap()
        XCTAssertTrue(element("editPublicProfileLink").waitForExistence(timeout: 5), "saved and back on Profile")
    }
}
