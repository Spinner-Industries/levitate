import XCTest

/// Profile's header card and the gear, as Bea Basic against
/// `SocialUITestStub`: she and Pat Pro follow each other. Launched with
/// --ui-testing-resume-draft as well, an unfinished workout waits on Home.
final class ProfileHeaderUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    private func launch(_ extra: [String] = []) {
        app.launchArguments = ["--ui-testing", "--ui-testing-empty-home", "--ui-testing-social",
                               "--ui-testing-social-user=basic"] + extra
        app.launch()
    }

    private func element(_ identifier: String) -> XCUIElement {
        app.descendants(matching: .any)[identifier]
    }

    private func openTab(_ name: String) {
        app.tabBars.buttons[name].tapWhenHittable()
        XCTAssertTrue(app.navigationBars[name].waitForExistence(timeout: 5))
    }

    private func backToProfile(from title: String) {
        app.navigationBars[title].buttons["Profile"].tap()
        XCTAssertTrue(app.navigationBars["Profile"].waitForExistence(timeout: 5))
    }

    private func assertHeaderIsHidden(file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertTrue(element("findPeopleLink").waitForExistence(timeout: 5), "the content under the card", file: file, line: line)
        for identifier in ["publicProfileDisplayName", "ownFollowersLink", "ownFollowingLink", "editPublicProfileLink"] {
            XCTAssertFalse(element(identifier).exists, "\(identifier) shows during a workout", file: file, line: line)
        }
    }

    func testProfileOpensWithTheHeaderCard() throws {
        launch()
        openTab("Profile")

        XCTAssertTrue(element("publicProfileDisplayName").waitForExistence(timeout: 5))
        XCTAssertEqual(element("publicProfileDisplayName").label, "Bea Basic")
        XCTAssertEqual(element("publicProfileHandle").label, "@persona_basic")

        for (identifier, title) in [("ownFollowersLink", "Followers"), ("ownFollowingLink", "Following")] {
            let count = app.buttons[identifier]
            XCTAssertEqual(count.label, title)
            let one = XCTNSPredicateExpectation(predicate: NSPredicate(format: "value == '1'"), object: count)
            XCTAssertEqual(XCTWaiter().wait(for: [one], timeout: 5), .completed, "\(title): \(String(describing: count.value))")
            count.tap()
            XCTAssertTrue(app.navigationBars[title].waitForExistence(timeout: 5))
            XCTAssertTrue(element("person-persona_pro").waitForExistence(timeout: 5))
            backToProfile(from: title)
        }

        let edit = app.buttons["editPublicProfileLink"]
        XCTAssertEqual(edit.label, "Edit Profile")
        edit.tap()
        XCTAssertTrue(app.navigationBars["Public Profile"].waitForExistence(timeout: 5))
    }

    func testTheGearOpensSettingsWithTheRowsThatLeftProfile() throws {
        launch()
        openTab("Profile")
        XCTAssertTrue(element("findPeopleLink").waitForExistence(timeout: 5))
        for title in ["Integrations", "My Documents", "My Gyms", "Sign Out"] {
            XCTAssertFalse(app.buttons[title].exists, "\(title) is still on Profile")
        }

        app.openSettings()
        // In the order they appear; a row without an identifier goes by its label.
        for name in ["editAccountButton", "profileInviteCodeButton", "settingsPublicProfileLink",
                           "settingsFollowersLink", "settingsFollowingLink", "blockedUsersLink",
                           "restNotificationsToggle", "notificationSettingsLink", "showTipsToggle",
                           "showTipsAgainButton", "integrationsLink", "My Documents", "My Gyms", "My Bands",
                           "My Machines", "Bar & Plates", "Privacy Policy", "Terms", "Support",
                           "Sign Out", "Delete Account"] {
            let row = app.descendants(matching: .any)
                .matching(NSPredicate(format: "identifier == %@ OR label == %@", name, name)).firstMatch
            app.scrollToRow(row)
            XCTAssertTrue(row.exists, "\(name) is missing from Settings")
        }
        XCTAssertFalse(app.buttons["admin-users-link"].exists, "Bea is not an admin")
    }

    func testDiscardingTheUnfinishedWorkoutBringsTheHeaderBack() throws {
        launch(["--ui-testing-resume-draft"])
        XCTAssertTrue(app.staticTexts["Workout in progress"].waitForExistence(timeout: 10))
        openTab("Profile")
        assertHeaderIsHidden()

        // What the card held is still reachable, through the gear.
        app.openSettings()
        for identifier in ["settingsPublicProfileLink", "settingsFollowersLink", "settingsFollowingLink"] {
            XCTAssertTrue(element(identifier).waitForExistence(timeout: 5), "\(identifier) is missing from Settings")
        }
        backToProfile(from: "Settings")

        openTab("Home")
        app.buttons["discardWorkoutButton"].tapWhenHittable()
        app.buttons["Discard Workout"].tapWhenHittable()
        XCTAssertTrue(app.staticTexts["Workout in progress"].waitForNonExistence(timeout: 5))

        openTab("Profile")
        XCTAssertTrue(element("publicProfileDisplayName").waitForExistence(timeout: 5), "the header did not come back")
        XCTAssertTrue(app.buttons["ownFollowersLink"].exists)
    }

    func testCancellingAResumedWorkoutBringsTheHeaderBack() throws {
        launch(["--ui-testing-resume-draft"])
        openTab("Profile")
        assertHeaderIsHidden()

        openTab("Home")
        app.buttons["resumeWorkoutButton"].tapWhenHittable(timeout: 10)
        let elapsed = app.staticTexts.matching(identifier: "elapsedTime").firstMatch
        XCTAssertTrue(elapsed.waitForExistence(timeout: 10))
        app.buttons["Cancel"].firstMatch.tapWhenHittable()
        app.buttons["End Without Saving"].tapWhenHittable()
        XCTAssertTrue(elapsed.waitForNonExistence(timeout: 5))

        openTab("Profile")
        XCTAssertTrue(element("publicProfileDisplayName").waitForExistence(timeout: 5), "the header did not come back")
    }
}
