import XCTest

/// Progress → Friends and the Home Friends card (#2556), against
/// `FeedUITestStub`'s seeded posts by the staging personas. Signed in as Bea
/// Basic, who has a handle, so the pick-a-handle sheet stays away.
final class FriendsFeedUITests: XCTestCase {
    var app: XCUIApplication!

    /// Pat Pro's newest post: "Push Day", two fist bumps, a bench record.
    private let patPost = "00000000-0000-0000-0000-0000000000f1"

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

    private func openFriendsFeed() {
        let progressTab = app.tabBars.buttons["Progress"]
        XCTAssertTrue(progressTab.waitForExistence(timeout: 5))
        progressTab.tap()
        let friends = app.segmentedControls.buttons["Friends"]
        XCTAssertTrue(friends.waitForExistence(timeout: 5), "plus users get the You | Friends segments")
        friends.tap()
    }

    private func waitForValue(_ element: XCUIElement, _ value: String, file: StaticString = #filePath, line: UInt = #line) {
        let predicate = NSPredicate(format: "value == %@", value)
        let result = XCTWaiter().wait(for: [XCTNSPredicateExpectation(predicate: predicate, object: element)], timeout: 5)
        XCTAssertEqual(result, .completed, "\(element.identifier) should read \(value), reads \(String(describing: element.value))",
                       file: file, line: line)
    }

    func testFeedRendersSeededPosts() throws {
        launch()
        openFriendsFeed()

        let summary = element("postSummary-\(patPost)")
        XCTAssertTrue(summary.waitForExistence(timeout: 5))
        XCTAssertTrue(summary.label.contains("Push Day"), summary.label)
        XCTAssertTrue(element("postAuthor-\(patPost)").label.contains("Pat Pro"))
        XCTAssertTrue(element("postRecords-\(patPost)").exists, "the bench record shows as a chip")
        XCTAssertTrue(element("postMuscles-\(patPost)").exists, "the muscle map shows")
        XCTAssertEqual(element("postCaption-\(patPost)").label, "New bench PR!")
        XCTAssertEqual(element("commentCount-\(patPost)").label, "1 comment")
        XCTAssertTrue(element("postSummary-00000000-0000-0000-0000-0000000000f2").exists, "Bea's own post is in her feed")
    }

    func testFistBumpTogglesAndTheCountUpdates() throws {
        launch()
        openFriendsFeed()

        let bump = app.buttons["fistBump-\(patPost)"]
        XCTAssertTrue(bump.waitForExistence(timeout: 5))
        waitForValue(bump, "2")
        XCTAssertFalse(bump.isSelected)

        bump.tap()
        waitForValue(bump, "3")
        XCTAssertTrue(bump.isSelected)

        bump.tap()
        waitForValue(bump, "2")
        XCTAssertFalse(bump.isSelected)
    }

    func testEmptyFeedOffersFindPeople() throws {
        launch(["--ui-testing-feed-empty"])
        openFriendsFeed()

        let findPeople = app.buttons["feedFindPeople"]
        XCTAssertTrue(findPeople.waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["Follow people to see their workouts"].exists)
        findPeople.tap()
        XCTAssertTrue(app.navigationBars["Find People"].waitForExistence(timeout: 5))
    }

    func testHomeCardOpensTheFeed() throws {
        launch()
        let card = element("homeFriendsCard")
        XCTAssertTrue(card.waitForExistence(timeout: 5))
        for _ in 0..<5 where !card.isHittable {
            app.swipeUp()
        }
        XCTAssertTrue(card.label.contains("Push Day"), card.label)
        card.tap()

        XCTAssertTrue(app.tabBars.buttons["Progress"].isSelected)
        XCTAssertTrue(element("postSummary-\(patPost)").waitForExistence(timeout: 5))
    }
}
