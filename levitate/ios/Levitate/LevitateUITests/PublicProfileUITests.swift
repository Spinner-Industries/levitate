import XCTest

/// Profile → Public Profile (#2549) against `SocialUITestStub`: a plus user
/// with no handle and an uploaded avatar picks a handle, and the Profile
/// header then shows `@handle` beside the avatar. "taken_handle" is the one
/// handle the stub says someone else holds.
final class PublicProfileUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing", "--ui-testing-social"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    private func element(_ identifier: String) -> XCUIElement {
        app.descendants(matching: .any)[identifier]
    }

    func testSetAHandleAndTheHeaderShowsItWithTheAvatar() throws {
        app.launch()
        let profileTab = app.tabBars.buttons["Profile"]
        XCTAssertTrue(profileTab.waitForExistence(timeout: 5))
        profileTab.tap()

        XCTAssertTrue(element("publicProfileNoHandle").waitForExistence(timeout: 5))
        XCTAssertTrue(element("profileAvatar").waitForExistence(timeout: 5), "the stub's avatar loads in the header")

        element("editPublicProfileLink").tap()
        XCTAssertTrue(app.navigationBars["Public Profile"].waitForExistence(timeout: 5))
        let save = app.buttons["savePublicProfile"]
        XCTAssertFalse(save.isEnabled, "nothing to save yet")

        let field = app.textFields["handleField"]
        XCTAssertTrue(field.waitForExistence(timeout: 5))
        field.tap()
        field.typeText("taken_handle")
        let availability = element("handleAvailability")
        XCTAssertTrue(availability.waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["That handle is taken."].waitForExistence(timeout: 5))
        XCTAssertFalse(save.isEnabled, "a taken handle can't be saved")

        field.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: "taken_handle".count))
        field.typeText("Lift_Queen")
        XCTAssertTrue(app.staticTexts["Available"].waitForExistence(timeout: 5))
        XCTAssertTrue(save.isEnabled)
        save.tap()

        // Back on Profile: the header has the lower-cased handle and the avatar.
        let handle = element("publicProfileHandle")
        XCTAssertTrue(handle.waitForExistence(timeout: 5))
        XCTAssertEqual(handle.label, "@lift_queen")
        XCTAssertFalse(element("publicProfileNoHandle").exists)
        XCTAssertTrue(element("profileAvatar").waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["editPublicProfileLink"].label.contains("Edit Public Profile"))
    }

    /// Social is for every level (ADR 064), so a free user sets up a public
    /// profile like anyone else.
    func testFreeUserSeesThePublicProfile() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-free-tier"]
        app.launch()
        let profileTab = app.tabBars.buttons["Profile"]
        XCTAssertTrue(profileTab.waitForExistence(timeout: 5))
        profileTab.tap()

        XCTAssertTrue(app.navigationBars["Profile"].waitForExistence(timeout: 5))
        let name = app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", "UI Test Free User")).firstMatch
        XCTAssertTrue(name.waitForExistence(timeout: 5), "the free profile loaded")
        XCTAssertTrue(element("editPublicProfileLink").exists)
        XCTAssertTrue(element("findPeopleLink").exists)
    }
}
