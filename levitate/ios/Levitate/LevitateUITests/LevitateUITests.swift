import XCTest

extension XCTestCase {
    /// Throws `XCTSkip` when the running test is in `slowTests` and the
    /// `RUN_FULL_SUITE` environment variable is not `"1"`. This is how the
    /// smoke / full UI-test split works on Xcode Cloud:
    ///
    ///   * PR runs: env var unset → only smoke tests execute (< 5 min budget)
    ///   * Weekly run: env var set to `"1"` → every UI test executes
    ///
    /// Call this as the **first** line of `setUpWithError()` so the skip
    /// fires before any expensive setup like `app.launch()` — skipped tests
    /// cost ~0 s instead of a full simulator app boot.
    func skipIfSmokeRun(slowTests: Set<String>) throws {
        guard ProcessInfo.processInfo.environment["RUN_FULL_SUITE"] != "1" else { return }
        for slow in slowTests where self.name.hasSuffix("\(slow)]") {
            throw XCTSkip("Smoke run — set RUN_FULL_SUITE=1 to enable '\(slow)'.")
        }
    }
}

extension XCUIElement {
    /// Waits up to `timeout` for the element to exist and be hittable, then
    /// taps it. A tap straight after a screen change (a sheet sliding up, the
    /// keyboard coming in) can find the element still moving and fail with
    /// "not hittable" or "failed to tap"; `waitForExistence` alone does not
    /// wait for that. If it never becomes hittable the tap fails as before.
    func tapWhenHittable(timeout: TimeInterval = 5) {
        let hittable = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in
            self.exists && self.isHittable
        }, object: nil)
        _ = XCTWaiter().wait(for: [hittable], timeout: timeout)
        tap()
    }

    /// Waits until the element is hittable and has stopped moving, for a test
    /// that reads its frame: Home's tip exists just before Home scrolls to it.
    func waitUntilStill(timeout: TimeInterval = 10) -> Bool {
        let deadline = Date(timeIntervalSinceNow: timeout)
        var last = CGRect.null
        while Date() < deadline {
            let current = exists ? frame : .null
            if !current.isNull, current == last, isHittable { return true }
            last = current
            RunLoop.current.run(until: Date(timeIntervalSinceNow: 0.5))
        }
        return false
    }
}

extension XCUIApplication {
    /// Opens Settings: the Profile tab, then the gear in its navigation bar.
    /// Does nothing when Settings is already showing.
    func openSettings(file: StaticString = #filePath, line: UInt = #line) {
        let profileTab = tabBars.buttons["Profile"]
        XCTAssertTrue(profileTab.waitForExistence(timeout: 5), "the tab bar", file: file, line: line)
        // Tapping the selected tab would pop Settings.
        if !profileTab.isSelected { profileTab.tap() }
        let settings = navigationBars["Settings"]
        let gear = buttons["settingsButton"]
        let either = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in
            settings.exists || gear.exists
        }, object: nil)
        _ = XCTWaiter().wait(for: [either], timeout: 5)
        if !settings.exists { gear.tapWhenHittable() }
        XCTAssertTrue(settings.waitForExistence(timeout: 5), "the gear did not open Settings", file: file, line: line)
    }

    /// Scrolls a lazy list until `element` can be tapped: down it, then back
    /// up in case a swipe carried the row past the top.
    func scrollToRow(_ element: XCUIElement) {
        for _ in 0..<8 where !(element.exists && element.isHittable) {
            swipeUp()
        }
        for _ in 0..<8 where !(element.exists && element.isHittable) {
            swipeDown(velocity: .slow)
        }
    }
}

final class LevitateUITests: XCTestCase {

    /// Tests skipped on PR runs (the individual tab loaders are all covered
    /// by `testMainTabsExist`; `testMyRoutinesSegmentsExist` duplicates
    /// `testMyRoutinesTabLoads`).
    private static let nonSmokeTests: Set<String> = [
        "testMyRoutinesTabLoads",
        "testScheduleTabLoads",
        "testGoalsTabLoads",
        "testMyRoutinesSegmentsExist",
    ]

    var app: XCUIApplication!

    override func setUpWithError() throws {
        try skipIfSmokeRun(slowTests: Self.nonSmokeTests)
        continueAfterFailure = false
        app = XCUIApplication()
    }

    override func tearDownWithError() throws {
        app = nil
    }

    // MARK: - Sign-in screen

    func testSignInScreenAppears() throws {
        app.launch()
        XCTAssertTrue(app.staticTexts["Levitate"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["Lift. Grow. Repeat."].exists)
        XCTAssertTrue(app.buttons["Sign in with Apple"].exists)
    }

    // MARK: - Main tab navigation (bypasses auth via --ui-testing)

    func testMainTabsExist() throws {
        app.launchArguments = ["--ui-testing"]
        app.launch()

        XCTAssertTrue(app.tabBars.firstMatch.waitForExistence(timeout: 5))

        let tabBar = app.tabBars.firstMatch
        XCTAssertTrue(tabBar.buttons["Home"].exists)
        XCTAssertTrue(tabBar.buttons["Train"].exists)
        XCTAssertTrue(tabBar.buttons["Progress"].exists)
        XCTAssertTrue(tabBar.buttons["Library"].exists)
        XCTAssertTrue(tabBar.buttons["Profile"].exists)
        XCTAssertFalse(tabBar.buttons["Schedule"].exists)
    }

    func testMainTabsAreInOrder() throws {
        app.launchArguments = ["--ui-testing"]
        app.launch()

        let tabBar = app.tabBars.firstMatch
        XCTAssertTrue(tabBar.waitForExistence(timeout: 5))
        let tabs = tabBar.buttons.allElementsBoundByIndex
            .sorted { $0.frame.minX < $1.frame.minX }
            .map(\.label)
        XCTAssertEqual(tabs, ["Home", "Train", "Progress", "Library", "Profile"])
    }

    func testRequiredUpdateBlocksApp() throws {
        app.launchArguments = ["--ui-testing"]
        app.launchEnvironment["UI_TEST_APP_CONFIG"] = #"{"min_supported_version":"99.0.0","latest_version":"99.0.0","app_store_url":"https://apps.apple.com/app/id1234567890","flags":{}}"#
        app.launch()

        XCTAssertTrue(app.staticTexts["Update required"].waitForExistence(timeout: 5))
        // A SwiftUI Link is exposed as a button through iOS 26 but as a link on
        // the iOS 27 simulator, so match it by label whatever its element type.
        let updateLink = app.descendants(matching: .any).matching(
            NSPredicate(format: "label == %@", "Update on the App Store")
        ).firstMatch
        XCTAssertTrue(updateLink.waitForExistence(timeout: 5))
        // The tabs render until the gate's first refresh swaps them out, and
        // UIKit can leave the tab bar in the tree briefly after the swap.
        XCTAssertTrue(app.tabBars.firstMatch.waitForNonExistence(timeout: 5))
    }

    func testAppConfigFailureFailsOpen() throws {
        app.launchArguments = ["--ui-testing"]
        app.launchEnvironment["UI_TEST_APP_CONFIG_FAILURE"] = "1"
        app.launch()

        XCTAssertTrue(app.tabBars.firstMatch.waitForExistence(timeout: 5))
        XCTAssertFalse(app.staticTexts["Update required"].exists)
    }

    func testFreeTierLaunchNavigationHasRealContentAndNoPaywall() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-free-tier"]
        app.launch()

        let tabBar = app.tabBars.firstMatch
        XCTAssertTrue(tabBar.waitForExistence(timeout: 5))

        XCTAssertTrue(app.navigationBars["Home"].exists)
        XCTAssertTrue(app.scrollViews.firstMatch.exists)
        XCTAssertFalse(app.buttons["AI Coach"].exists)

        tabBar.buttons["Train"].tap()
        XCTAssertTrue(app.navigationBars["Train"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Workouts"].exists)
        XCTAssertTrue(app.buttons["Progressions"].exists)
        XCTAssertTrue(app.buttons["Upcoming"].exists)
        XCTAssertTrue(app.buttons["History"].exists)
        XCTAssertTrue(app.buttons["Exercises"].exists)
        XCTAssertTrue(app.buttons["Movements"].exists)
        XCTAssertFalse(app.buttons["This Week"].exists)

        tabBar.buttons["Progress"].tap()
        XCTAssertTrue(app.navigationBars["Progress"].waitForExistence(timeout: 5))

        tabBar.buttons["Library"].tap()
        XCTAssertTrue(app.navigationBars["Library"].waitForExistence(timeout: 5))
        let librarySubTabs = app.scrollViews["subTabBar"]
        XCTAssertTrue(librarySubTabs.waitForExistence(timeout: 5))
        XCTAssertTrue(librarySubTabs.buttons["Workouts"].exists)
        XCTAssertTrue(librarySubTabs.buttons["Progressions"].exists)
        XCTAssertTrue(librarySubTabs.buttons["Coaches"].exists)

        tabBar.buttons["Profile"].tap()
        XCTAssertTrue(app.navigationBars["Profile"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.descendants(matching: .any).matching(
            NSPredicate(format: "label CONTAINS %@ OR value CONTAINS %@", "UI Test Free User", "UI Test Free User")
        ).firstMatch.exists)
        XCTAssertTrue(app.descendants(matching: .any).matching(
            NSPredicate(format: "label CONTAINS %@ OR value CONTAINS %@", "Free", "Free")
        ).firstMatch.exists)
        XCTAssertFalse(app.buttons["Plans & Features"].exists)
        XCTAssertEqual(app.buttons.matching(NSPredicate(format: "label CONTAINS[c] %@", "upgrade")).count, 0)
        XCTAssertEqual(app.buttons.matching(NSPredicate(format: "label CONTAINS[c] %@", "purchase")).count, 0)
        XCTAssertEqual(app.buttons.matching(NSPredicate(format: "label CONTAINS[c] %@", "subscribe")).count, 0)

        // Injuries is part of the free v1 scope, so a free user must see it.
        let injuriesButton = app.buttons["Injuries"]
        for _ in 0..<4 where !injuriesButton.exists {
            app.swipeUp()
        }
        XCTAssertTrue(injuriesButton.exists)

        app.openSettings()
        let signOutButton = app.buttons["Sign Out"]
        for _ in 0..<8 where !signOutButton.exists {
            app.swipeUp()
        }
        XCTAssertTrue(signOutButton.exists)
    }

    func testAIEntryPointIsAbsent() throws {
        app.launchArguments = ["--ui-testing"]
        app.launch()

        XCTAssertTrue(app.tabBars.firstMatch.waitForExistence(timeout: 5))
        XCTAssertFalse(app.buttons["AI Coach"].exists)
    }

    func testTrainTabLoads() throws {
        app.launchArguments = ["--ui-testing"]
        app.launch()

        let tabBar = app.tabBars.firstMatch
        XCTAssertTrue(tabBar.waitForExistence(timeout: 5))
        tabBar.buttons["Train"].tap()

        // Navigation title should appear
        XCTAssertTrue(app.navigationBars["Train"].waitForExistence(timeout: 5))
    }

    // The schedule's Upcoming and History are Train sub-tabs.
    func testTrainHoldsTheSchedule() throws {
        app.launchArguments = ["--ui-testing"]
        app.launch()

        let tabBar = app.tabBars.firstMatch
        XCTAssertTrue(tabBar.waitForExistence(timeout: 5))
        tabBar.buttons["Train"].tap()
        XCTAssertTrue(app.navigationBars["Train"].waitForExistence(timeout: 5))

        let upcoming = app.buttons["Upcoming"]
        XCTAssertTrue(upcoming.waitForExistence(timeout: 5))
        upcoming.tap()
        XCTAssertTrue(app.navigationBars["Train"].exists)
        XCTAssertTrue(app.buttons["History"].exists)
    }

    func testGoalsTabLoads() throws {
        // Profile's sections only render with a profile.
        app.launchArguments = ["--ui-testing", "--ui-testing-free-tier"]
        app.launch()

        let tabBar = app.tabBars.firstMatch
        XCTAssertTrue(tabBar.waitForExistence(timeout: 5))
        // Goals now lives inside the Profile hub (Training section).
        tabBar.buttons["Profile"].tap()

        let goals = app.buttons["Goals"]
        XCTAssertTrue(goals.waitForExistence(timeout: 5))
        goals.tap()

        XCTAssertTrue(app.navigationBars["Goals"].waitForExistence(timeout: 5))
    }

    func testMyCoachesLoads() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-coach"]
        app.launch()

        let tabBar = app.tabBars.firstMatch
        XCTAssertTrue(tabBar.waitForExistence(timeout: 5))
        // My Coaches lives in the Profile hub; --ui-testing-coach
        // gives the session the profile the hub renders from.
        tabBar.buttons["Profile"].tap()

        let coaches = app.buttons["My Coaches"]
        XCTAssertTrue(app.navigationBars["Profile"].waitForExistence(timeout: 5))
        // Coaching sits below the header card, Friends and Training; bring it on screen.
        for _ in 0..<4 where !(coaches.exists && coaches.isHittable) {
            app.swipeUp()
        }
        XCTAssertTrue(coaches.waitForExistence(timeout: 5))
        coaches.tap()

        XCTAssertTrue(app.navigationBars["My Coaches"].waitForExistence(timeout: 5))
    }

    /// Every account can have a coach.
    func testFreeTierProfileHasMyCoaches() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-free-tier"]
        app.launch()

        let tabBar = app.tabBars.firstMatch
        XCTAssertTrue(tabBar.waitForExistence(timeout: 5))
        tabBar.buttons["Profile"].tap()

        let coaches = app.buttons["My Coaches"]
        XCTAssertTrue(app.navigationBars["Profile"].waitForExistence(timeout: 5))
        // Coaching sits below the header card, Friends and Training; bring it on screen.
        for _ in 0..<6 where !(coaches.exists && coaches.isHittable) {
            app.swipeUp()
        }
        XCTAssertTrue(coaches.waitForExistence(timeout: 5), "every account has the My Coaches row")
        XCTAssertFalse(app.buttons["Coach"].exists, "the coach's own page has left the free app")
    }
}
