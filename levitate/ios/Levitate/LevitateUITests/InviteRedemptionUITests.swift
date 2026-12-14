import XCTest

/// Invite redemption (#2561) against `SocialUITestStub`: a code captured
/// before sign-in is redeemed once the tabs show, and the confirmation names
/// the inviter (Ada Admin, in the stub) and no grant: nothing is locked.
final class InviteRedemptionUITests: XCTestCase {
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

    func testPendingCodeIsRedeemedAndConfirmed() throws {
        // Bea Basic is signed in with a code from a link waiting.
        app.launchArguments = ["--ui-testing", "--ui-testing-social", "--ui-testing-social-user=basic",
                               "--ui-testing-pending-invite=abcd2345"]
        app.launch()

        XCTAssertTrue(element("inviteRedeemedTitle").waitForExistence(timeout: 10), "redeem runs once the tabs show")
        XCTAssertEqual(element("inviteRedeemedInviter").label, "Ada Admin")
        XCTAssertFalse(element("inviteGrant-features").exists, "nothing is locked, so no grant is listed")
        app.buttons["inviteRedeemedDone"].tap()
        XCTAssertTrue(element("inviteRedeemedTitle").waitForNonExistence(timeout: 5))

        // Bea now follows Ada, whose request was only pending in the seed.
        app.tabBars.buttons["Profile"].tap()
        let following = element("ownFollowingLink")
        XCTAssertTrue(following.waitForExistence(timeout: 5))
        following.tap()
        XCTAssertTrue(element("person-persona_admin").waitForExistence(timeout: 5))
    }

    func testCodeEnteredInProfileIsRedeemed() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-social", "--ui-testing-social-user=pro"]
        app.launch()
        XCTAssertFalse(element("inviteRedeemedTitle").waitForExistence(timeout: 2), "nothing is pending")

        app.tabBars.buttons["Profile"].tap()
        let haveCode = element("profileInviteCodeButton")
        XCTAssertTrue(haveCode.waitForExistence(timeout: 5))
        haveCode.tap()
        let field = app.textFields["inviteCodeField"]
        XCTAssertTrue(field.waitForExistence(timeout: 5))
        let redeem = app.buttons["inviteCodeRedeemButton"]
        field.tap()
        field.typeText("abcd")
        XCTAssertFalse(redeem.isEnabled, "half a code can't be redeemed")
        field.typeText("2345")
        XCTAssertTrue(redeem.isEnabled)
        redeem.tap()

        XCTAssertTrue(element("inviteRedeemedTitle").waitForExistence(timeout: 10))
        XCTAssertEqual(element("inviteRedeemedInviter").label, "Ada Admin")
    }

    func testExpiredCodeExplainsAndIsDropped() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-social", "--ui-testing-social-user=basic",
                               "--ui-testing-pending-invite=EXPRDCDE"]
        app.launch()

        let alert = app.alerts["Invite"]
        XCTAssertTrue(alert.waitForExistence(timeout: 10))
        XCTAssertTrue(alert.staticTexts["That invite has expired or has no uses left. Ask for a new one."].exists)
        alert.buttons["OK"].tap()
        XCTAssertTrue(alert.waitForNonExistence(timeout: 5))
        XCTAssertFalse(element("inviteRedeemedTitle").exists)
    }
}
