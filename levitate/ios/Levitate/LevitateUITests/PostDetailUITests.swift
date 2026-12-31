import XCTest

/// A post's detail and comments against `FeedUITestStub`: Pat Pro's
/// "Push Day" post carries one comment by Ada Admin, and a comment with
/// "objectionable" in it is turned down as the API's UGC filter would. Signed
/// in as Bea Basic.
final class PostDetailUITests: XCTestCase {
    var app: XCUIApplication!

    private let patPost = "00000000-0000-0000-0000-0000000000f1"

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
        app.launchArguments = ["--ui-testing", "--ui-testing-progress", "--ui-testing-social",
                               "--ui-testing-social-user=basic"]
        app.launch()
    }

    override func tearDownWithError() throws {
        app = nil
    }

    private func element(_ identifier: String) -> XCUIElement {
        app.descendants(matching: .any)[identifier]
    }

    /// Progress → Friends → Pat's post, by its comment count.
    private func openPatPost() {
        let progressTab = app.tabBars.buttons["Progress"]
        XCTAssertTrue(progressTab.waitForExistence(timeout: 5))
        progressTab.tap()
        let friends = app.segmentedControls.buttons["Friends"]
        XCTAssertTrue(friends.waitForExistence(timeout: 5))
        friends.tap()
        let comments = app.buttons["commentCount-\(patPost)"]
        XCTAssertTrue(comments.waitForExistence(timeout: 5))
        comments.tap()
        XCTAssertTrue(app.navigationBars["Post"].waitForExistence(timeout: 5))
    }

    private func openCommentsSheet() {
        let add = app.buttons["addCommentButton"]
        XCTAssertTrue(add.waitForExistence(timeout: 5))
        add.tap()
        XCTAssertTrue(app.navigationBars["Comments"].waitForExistence(timeout: 5))
    }

    private func type(_ text: String) {
        let field = element("commentField")
        XCTAssertTrue(field.waitForExistence(timeout: 5))
        // Send stays disabled until the draft reaches the model; a tap before then is dropped.
        let send = app.buttons["sendComment"]
        let enabled = NSPredicate(format: "isEnabled == true")
        // Focusing the field grows the sheet to its large detent, and on a
        // loaded runner keystrokes sent during that resize can be lost: clear
        // what landed (an empty field reports its placeholder) and type again.
        var result = XCTWaiter.Result.timedOut
        for _ in 0..<3 {
            let current = field.value as? String ?? ""
            field.tap()
            guard app.keyboards.firstMatch.waitForExistence(timeout: 5) else { continue }
            field.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: current.count) + text)
            result = XCTWaiter().wait(for: [XCTNSPredicateExpectation(predicate: enabled, object: send)], timeout: 5)
            if result == .completed { break }
        }
        XCTAssertEqual(result, .completed, "Send enables once there's a comment to send")
        send.tap()
    }

    private func commentRow(containing text: String) -> XCUIElement {
        app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH 'comment-' AND label CONTAINS %@", text)).firstMatch
    }

    func testDetailShowsTheCardAndItsComments() throws {
        openPatPost()
        XCTAssertTrue(app.descendants(matching: .any).matching(identifier: "postSummary-\(patPost)").firstMatch.waitForExistence(timeout: 5))
        XCTAssertTrue(commentRow(containing: "Huge lift!").waitForExistence(timeout: 5), "Ada's seeded comment")
        XCTAssertTrue(app.buttons["postActionsMenu"].exists, "Bea can report or block Pat from his post")
    }

    func testAddedCommentAppears() throws {
        openPatPost()
        openCommentsSheet()
        type("Strong session")

        XCTAssertTrue(commentRow(containing: "Strong session").waitForExistence(timeout: 5),
                      "the sent comment shows in the sheet (it scrolls to the newest)")
        let field = element("commentField")
        let cleared = NSPredicate(format: "value == '' OR value == 'Add a comment'")
        // Generous, as for the count below; the message says what the field
        // held, to tell a slow runner from a draft that never cleared.
        XCTAssertEqual(XCTWaiter().wait(for: [XCTNSPredicateExpectation(predicate: cleared, object: field)], timeout: 15), .completed,
                       "the composer clears once the comment is in; it holds \"\(field.value as? String ?? "nothing")\"")
        XCTAssertFalse(element("commentError").exists)

        app.navigationBars["Comments"].buttons["Done"].tap()
        // The feed's card can sit behind the detail with the same identifier.
        let count = app.buttons.matching(identifier: "commentCount-\(patPost)").firstMatch
        let counted = NSPredicate(format: "label == '2 comments'")
        // Generous: the hosted macOS runner can starve the app for seconds at
        // a time while the sheet dismisses.
        XCTAssertEqual(XCTWaiter().wait(for: [XCTNSPredicateExpectation(predicate: counted, object: count)], timeout: 15), .completed,
                       "the card counts the new comment")
    }

    func testFilteredWordShowsTheAPIReason() throws {
        openPatPost()
        openCommentsSheet()
        type("That was objectionable")

        let error = element("commentError")
        XCTAssertTrue(error.waitForExistence(timeout: 5))
        XCTAssertEqual(error.label, "Comment contains prohibited content.")
        XCTAssertFalse(commentRow(containing: "That was objectionable").exists, "a turned-down comment isn't added")
    }
}
