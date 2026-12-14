import XCTest

/// Sending a workout to a friend and the Train inbox (#2567), against
/// `WorkoutShareUITestStub`: signed in as Bea Basic, Pat Pro's "Pat's Push
/// Day" waits in her inbox with "Try this one!". Relaunching with
/// `--ui-testing-social-keep` as another persona stands in for impersonating
/// them on staging.
final class WorkoutSendUITests: XCTestCase {
    var app: XCUIApplication!

    /// Pat's seeded share to Bea.
    private let seededShare = "00000000-0000-0000-0000-0000000000a1"

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    private func launch(as persona: String, keep: Bool = false, _ extra: [String] = []) {
        app.terminate()
        app.launchArguments = ["--ui-testing", "--ui-testing-social", "--ui-testing-social-user=\(persona)"] + extra
        if keep { app.launchArguments.append("--ui-testing-social-keep") }
        app.launch()
    }

    private func element(_ identifier: String) -> XCUIElement {
        app.descendants(matching: .any)[identifier]
    }

    private func openTrain() {
        let train = app.tabBars.buttons["Train"]
        XCTAssertTrue(train.waitForExistence(timeout: 5))
        train.tap()
    }

    private func waitForGone(_ element: XCUIElement, file: StaticString = #filePath, line: UInt = #line) {
        let gone = NSPredicate(format: "exists == false")
        XCTAssertEqual(XCTWaiter().wait(for: [XCTNSPredicateExpectation(predicate: gone, object: element)], timeout: 5),
                       .completed, "\(element.identifier) should go", file: file, line: line)
    }

    func testAcceptAddsTheSharedWorkoutAndOpensIt() throws {
        launch(as: "basic")
        openTrain()

        let headline = element("shareHeadline-\(seededShare)")
        XCTAssertTrue(headline.waitForExistence(timeout: 5), "the inbox banner shows Pat's share")
        XCTAssertEqual(headline.label, "Pat Pro sent you Pat's Push Day")
        XCTAssertEqual(element("shareMessage-\(seededShare)").label, "\u{201C}Try this one!\u{201D}")
        XCTAssertTrue(app.staticTexts["Bea's Leg Day"].exists)
        XCTAssertFalse(app.staticTexts["Pat's Push Day"].exists, "not in Bea's workouts yet")

        app.buttons["acceptShare-\(seededShare)"].tap()

        let detail = app.navigationBars["Pat's Push Day"]
        XCTAssertTrue(detail.waitForExistence(timeout: 5), "Accept opens the copy")
        detail.buttons.element(boundBy: 0).tap()

        XCTAssertTrue(app.staticTexts["Pat's Push Day"].waitForExistence(timeout: 5), "the copy is in Bea's workouts")
        XCTAssertTrue(app.staticTexts["Bea's Leg Day"].exists)
        XCTAssertFalse(element("shareInbox").exists, "the inbox is empty")
    }

    func testDismissClearsTheShareAndAddsNothing() throws {
        launch(as: "basic")
        openTrain()

        let dismiss = app.buttons["dismissShare-\(seededShare)"]
        XCTAssertTrue(dismiss.waitForExistence(timeout: 5))
        dismiss.tap()

        waitForGone(element("shareInbox"))
        XCTAssertTrue(app.staticTexts["Bea's Leg Day"].exists)
        XCTAssertFalse(app.staticTexts["Pat's Push Day"].exists)
    }

    func testNoInboxWithoutPendingShares() throws {
        launch(as: "pro")
        openTrain()

        XCTAssertTrue(app.staticTexts["Pat's Push Day"].waitForExistence(timeout: 5))
        XCTAssertFalse(element("shareInbox").exists)
    }

    func testSentWorkoutArrivesInTheFriendsInbox() throws {
        // As Bea: a workout goes to a mutual follow (ADR 064). Pat follows
        // her back; her request to Ada is still pending.
        launch(as: "basic", ["--ui-testing-send-workout"])
        let pat = app.buttons["sendRecipient-persona_pro"]
        XCTAssertTrue(pat.waitForExistence(timeout: 5))
        XCTAssertFalse(app.buttons["sendRecipient-persona_admin"].exists, "a pending request is not a connection")

        let send = app.buttons["sendWorkoutButton"]
        XCTAssertFalse(send.isEnabled, "Send waits for a friend to be picked")
        pat.tap()
        XCTAssertTrue(pat.isSelected)
        XCTAssertTrue(send.isEnabled)

        let message = element("sendWorkoutMessage")
        message.tap()
        message.typeText("Leg day for you")
        send.tap()

        XCTAssertTrue(app.staticTexts["Sent to Pat Pro"].waitForExistence(timeout: 5))

        // As Pat: Bea's workout is in his inbox.
        launch(as: "pro", keep: true)
        openTrain()
        let headline = app.staticTexts.matching(NSPredicate(format: "identifier BEGINSWITH 'shareHeadline-'")).firstMatch
        XCTAssertTrue(headline.waitForExistence(timeout: 5))
        XCTAssertEqual(headline.label, "Bea Basic sent you Bea's Leg Day")
        let quoted = app.staticTexts.matching(NSPredicate(format: "identifier BEGINSWITH 'shareMessage-'")).firstMatch
        XCTAssertEqual(quoted.label, "\u{201C}Leg day for you\u{201D}")
    }
}
