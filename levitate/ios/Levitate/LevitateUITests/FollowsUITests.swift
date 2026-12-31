import XCTest

/// Follows against `SocialUITestStub`'s copy of the staging seed's
/// persona graph. Relaunching with `--ui-testing-social-user=<persona>` and
/// `--ui-testing-social-keep` stands in for impersonating another persona:
/// the graph carries over, the signed-in user changes.
final class FollowsUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    /// Launches signed in as `persona`; the first launch of a test starts
    /// the graph from the seed, later ones keep what earlier ones did.
    private func launch(as persona: String, keep: Bool) {
        app.terminate()
        app.launchArguments = ["--ui-testing", "--ui-testing-social", "--ui-testing-social-user=\(persona)"]
        if keep { app.launchArguments.append("--ui-testing-social-keep") }
        app.launch()
        let profileTab = app.tabBars.buttons["Profile"]
        XCTAssertTrue(profileTab.waitForExistence(timeout: 5))
        profileTab.tap()
    }

    private func element(_ identifier: String) -> XCUIElement {
        app.descendants(matching: .any)[identifier]
    }

    /// Waits for the Follow button to read `title`. Its identifier is fixed,
    /// so it is found by that and checked by label.
    private func assertFollowButton(_ title: String, _ message: String = "", file: StaticString = #filePath, line: UInt = #line) {
        let button = app.buttons["followButton"]
        let predicate = NSPredicate(format: "label == %@", title)
        let result = XCTWaiter().wait(for: [XCTNSPredicateExpectation(predicate: predicate, object: button)], timeout: 5)
        XCTAssertEqual(result, .completed, "Follow button should read \(title). \(message)", file: file, line: line)
    }

    /// Profile → Find People → search → open that person.
    private func openProfile(handle: String) {
        let findPeople = element("findPeopleLink")
        XCTAssertTrue(findPeople.waitForExistence(timeout: 5))
        findPeople.tap()
        let search = app.searchFields["Handle or name"]
        XCTAssertTrue(search.waitForExistence(timeout: 5))
        search.tap()
        search.typeText(handle)
        let row = element("person-\(handle)")
        XCTAssertTrue(row.waitForExistence(timeout: 5), "search finds @\(handle)")
        row.tap()
        XCTAssertTrue(element("userProfileHandle").waitForExistence(timeout: 5))
    }

    func testFollowRequestAcceptedByTheTargetShowsFollowing() throws {
        // Pat Pro asks to follow Ada Admin, who approves followers.
        launch(as: "pro", keep: false)
        openProfile(handle: "persona_admin")
        XCTAssertEqual(element("userProfileHandle").label, "@persona_admin")
        assertFollowButton("Follow")
        app.buttons["followButton"].tap()
        assertFollowButton("Requested", "Ada approves followers")

        // As Ada: Pat's request is in the inbox; accept it.
        launch(as: "admin", keep: true)
        let requests = element("followRequestsLink")
        XCTAssertTrue(requests.waitForExistence(timeout: 5))
        requests.tap()
        let accept = app.buttons["accept-persona_pro"]
        XCTAssertTrue(accept.waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["accept-persona_basic"].exists, "Bea's seeded request waits too")
        accept.tap()
        XCTAssertTrue(accept.waitForNonExistence(timeout: 5))

        // As Pat again: Ada's profile says Following, with Pat as her follower.
        launch(as: "pro", keep: true)
        openProfile(handle: "persona_admin")
        assertFollowButton("Following", "Ada accepted")
        let followers = element("followersLink")
        XCTAssertTrue(followers.label.contains("1"), "Ada's follower count: \(followers.label)")
        followers.tap()
        XCTAssertTrue(element("person-persona_pro").waitForExistence(timeout: 5))
    }

    func testFollowingAnOpenProfileIsImmediate() throws {
        // Bea follows Pat in the seed; Pat has Approve Followers off.
        launch(as: "basic", keep: false)
        openProfile(handle: "persona_pro")
        assertFollowButton("Following", "the seed has Bea following Pat")

        app.buttons["followButton"].tap()
        let unfollow = app.buttons["Unfollow"]
        XCTAssertTrue(unfollow.waitForExistence(timeout: 5), "unfollowing asks first")
        unfollow.tap()
        assertFollowButton("Follow")

        app.buttons["followButton"].tap()
        assertFollowButton("Following", "Pat has Approve Followers off, so there is no request")
    }

    func testFindPeopleRowsLeadWithTheName() throws {
        // VoiceOver reads who the person is before anything else.
        launch(as: "basic", keep: false)
        let findPeople = element("findPeopleLink")
        XCTAssertTrue(findPeople.waitForExistence(timeout: 5))
        findPeople.tap()
        let search = app.searchFields["Handle or name"]
        XCTAssertTrue(search.waitForExistence(timeout: 5))
        search.tap()
        search.typeText("persona")
        for (handle, name) in [("persona_pro", "Pat Pro"), ("persona_admin", "Ada Admin")] {
            let row = element("person-\(handle)")
            XCTAssertTrue(row.waitForExistence(timeout: 5), "search finds @\(handle)")
            XCTAssertTrue(row.label.hasPrefix(name), "row label leads with the name: \(row.label)")
            XCTAssertFalse(row.label.contains("profile photo") || row.label.contains("Profile photo"),
                           "the avatar isn't announced: \(row.label)")
        }
    }

    func testBlockedPersonIsListedAndCanBeUnblocked() throws {
        // Bea blocks Ada from her profile.
        launch(as: "basic", keep: false)
        openProfile(handle: "persona_admin")
        element("profileActionsMenu").tap()
        let blockItem = app.buttons["Block"]
        XCTAssertTrue(blockItem.waitForExistence(timeout: 5))
        blockItem.tap()
        let confirmBlock = app.buttons["Block"]
        XCTAssertTrue(confirmBlock.waitForExistence(timeout: 5), "blocking asks first")
        confirmBlock.tap()
        XCTAssertTrue(element("userProfileHandle").waitForNonExistence(timeout: 5), "blocking leaves the profile")

        // Relaunching keeps the block and opens on the Profile root, which an
        // active Find People search (hiding the back button) makes awkward to
        // navigate back to. Settings → Blocked: Ada is there.
        launch(as: "basic", keep: true)
        app.openSettings()
        let blockedLink = element("blockedUsersLink")
        app.scrollToRow(blockedLink)
        XCTAssertTrue(blockedLink.exists)
        blockedLink.tap()
        let unblock = app.buttons["unblock-persona_admin"]
        XCTAssertTrue(unblock.waitForExistence(timeout: 5), "Ada is on the Blocked list")
        unblock.tap()

        // The confirmation's button, not the row's.
        let confirm = app.buttons.matching(NSPredicate(format: "label == 'Unblock' AND NOT (identifier BEGINSWITH 'unblock-')")).firstMatch
        XCTAssertTrue(confirm.waitForExistence(timeout: 5), "unblocking asks first")
        confirm.tap()
        XCTAssertTrue(unblock.waitForNonExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["No One Blocked"].waitForExistence(timeout: 5))

        // Ada's profile opens from Find People again.
        launch(as: "basic", keep: true)
        openProfile(handle: "persona_admin")
        XCTAssertEqual(element("userProfileHandle").label, "@persona_admin")
    }

    func testPrivateListsAreLockedToStrangers() throws {
        // Pat doesn't follow Ada, who approves followers.
        launch(as: "pro", keep: false)
        openProfile(handle: "persona_admin")
        element("followersLink").tap()
        XCTAssertTrue(app.staticTexts["Private"].waitForExistence(timeout: 5))
    }
}
