import XCTest

/// Profile → Admin → Users (#2545) against `AdminUsersUITestStub`: find a
/// user, grant features=plus, and the list shows it.
final class AdminUsersUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    /// Any element whose label contains `text`; rows combine their texts.
    private func element(containing text: String) -> XCUIElement {
        app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", text)).firstMatch
    }

    /// A LabeledContent row may carry its value as the label or the value.
    private func text(of element: XCUIElement) -> String {
        "\(element.label) \(element.value as? String ?? "")"
    }

    private func scrollUntilHittable(_ element: XCUIElement) {
        for _ in 0..<8 where !(element.exists && element.isHittable) {
            app.swipeUp()
        }
    }

    private func openProfile() {
        let tabBar = app.tabBars.firstMatch
        XCTAssertTrue(tabBar.waitForExistence(timeout: 5))
        tabBar.buttons["Profile"].tap()
        XCTAssertTrue(app.navigationBars["Profile"].waitForExistence(timeout: 5))
    }

    func testFindAUserGrantFeaturesPlusAndTheListShowsIt() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-admin-users"]
        app.launch()
        openProfile()

        let usersLink = app.buttons["admin-users-link"]
        scrollUntilHittable(usersLink)
        XCTAssertTrue(usersLink.exists, "Admin → Users is missing for an admin")
        usersLink.tap()
        XCTAssertTrue(app.navigationBars["Users"].waitForExistence(timeout: 5))

        // Both stub users, each with their tiers; then search narrows to one.
        let ada = app.buttons["admin-user-ui-ada"]
        let ben = app.buttons["admin-user-ui-ben"]
        XCTAssertTrue(ada.waitForExistence(timeout: 5))
        XCTAssertTrue(ben.exists)
        XCTAssertTrue(ada.label.contains("No grants"), ada.label)
        XCTAssertTrue(ben.label.contains("AI limited"), ben.label)

        let search = app.searchFields["Search name or email"]
        if !search.waitForExistence(timeout: 3) {
            app.swipeDown()
        }
        XCTAssertTrue(search.waitForExistence(timeout: 5))
        search.tap()
        search.typeText("ada@")
        XCTAssertTrue(ben.waitForNonExistence(timeout: 5))
        ada.tap()

        // The detail: account, then the Features editor.
        XCTAssertTrue(app.navigationBars["Ada Lifter"].waitForExistence(timeout: 5))
        XCTAssertTrue(element(containing: "ada@ui-testing.invalid").exists)
        let effective = app.descendants(matching: .any)["entitlement-effective-features"]
        scrollUntilHittable(effective)
        XCTAssertTrue(effective.waitForExistence(timeout: 5))
        XCTAssertTrue(text(of: effective).contains("None"), text(of: effective))
        let save = app.buttons["entitlement-save-features"]
        let remove = app.buttons["entitlement-remove-features"]
        app.segmentedControls["entitlement-tier-features"].buttons["plus"].tap()
        scrollUntilHittable(remove)
        XCTAssertFalse(remove.isEnabled, "nothing to remove yet")
        save.tap()
        let granted = NSPredicate { _, _ in self.text(of: effective).contains("plus · admin") }
        wait(for: [XCTNSPredicateExpectation(predicate: granted, object: nil)], timeout: 5)
        XCTAssertTrue(remove.isEnabled)

        // Back on the list, the row shows the new tier.
        app.navigationBars["Ada Lifter"].buttons["Users"].tap()
        XCTAssertTrue(app.navigationBars["Users"].waitForExistence(timeout: 5))
        XCTAssertTrue(ada.waitForExistence(timeout: 5))
        XCTAssertTrue(ada.label.contains("Features plus"), ada.label)
    }

    private func openAda() {
        app.launchArguments = ["--ui-testing", "--ui-testing-admin-users"]
        app.launch()
        openProfile()
        let usersLink = app.buttons["admin-users-link"]
        scrollUntilHittable(usersLink)
        usersLink.tap()
        XCTAssertTrue(app.navigationBars["Users"].waitForExistence(timeout: 5))
        let ada = app.buttons["admin-user-ui-ada"]
        XCTAssertTrue(ada.waitForExistence(timeout: 5))
        XCTAssertTrue(ada.label.contains("No grants"), ada.label)
        ada.tap()
        XCTAssertTrue(app.navigationBars["Ada Lifter"].waitForExistence(timeout: 5))
    }

    /// No Level picker or effective level (ADR 069): only the per-axis
    /// grant editors.
    func testDetailHasNoLevelPicker() throws {
        openAda()

        let features = app.descendants(matching: .any)["entitlement-effective-features"]
        XCTAssertTrue(features.waitForExistence(timeout: 5))
        XCTAssertFalse(app.descendants(matching: .any)["level-effective"].exists)
        XCTAssertFalse(app.segmentedControls["level-picker"].exists)
    }

    func testUsersIsHiddenForANonAdmin() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-free-tier"]
        app.launch()
        openProfile()
        for _ in 0..<8 { app.swipeUp() }
        XCTAssertFalse(app.buttons["admin-users-link"].exists)
    }
}
