import XCTest

/// Invite Friends (#2562) against `SocialUITestStub`: a new invite shows in
/// the list with its uses, and its Share button opens the share sheet.
final class InviteFriendsUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    private func element(_ identifier: String) -> XCUIElement {
        app.descendants(matching: .any)[identifier]
    }

    private func firstElement(prefix: String) -> XCUIElement {
        app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH %@", prefix)).firstMatch
    }

    func testCreateInviteListsItAndShares() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-social", "--ui-testing-social-user=basic"]
        app.launch()
        let profileTab = app.tabBars.buttons["Profile"]
        XCTAssertTrue(profileTab.waitForExistence(timeout: 5))
        profileTab.tap()

        let inviteFriends = element("inviteFriendsLink")
        XCTAssertTrue(inviteFriends.waitForExistence(timeout: 5))
        inviteFriends.tap()
        XCTAssertTrue(app.staticTexts["No invites yet."].waitForExistence(timeout: 5))

        app.buttons["newInviteButton"].tap()
        let create = app.buttons["createInviteButton"]
        XCTAssertTrue(create.waitForExistence(timeout: 5))
        XCTAssertFalse(element("inviteFeaturesPicker").exists, "only admins choose grants")
        let stepper = app.steppers["inviteUsesStepper"]
        XCTAssertTrue(stepper.exists)
        // Decrement, then Increment; neither carries an identifier.
        stepper.buttons.element(boundBy: 1).tap()
        create.tap()
        XCTAssertTrue(create.waitForNonExistence(timeout: 5))

        let code = firstElement(prefix: "inviteCode-")
        XCTAssertTrue(code.waitForExistence(timeout: 5), "the new invite is listed")
        XCTAssertEqual(code.label.count, 8)
        let uses = element("inviteUses-\(code.label)")
        XCTAssertTrue(uses.label.hasPrefix("0 of 2 used"), uses.label)
        XCTAssertFalse(app.staticTexts["No invites yet."].exists)

        app.buttons["shareInvite-\(code.label)"].tap()
        let shareSheet = app.descendants(matching: .any)
            .matching(NSPredicate(format: "identifier IN %@", ["ActivityListView", "UIActivityContentView"]))
            .firstMatch
        XCTAssertTrue(shareSheet.waitForExistence(timeout: 10), "the share sheet opens")
    }
}
