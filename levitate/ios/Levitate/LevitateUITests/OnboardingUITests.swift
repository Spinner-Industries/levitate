import XCTest

/// Drives the real onboarding gate in `RootView`: profile load → terms →
/// onboarding (with the starter program step) → tabs, plus the suspended and
/// load-failure branches. The stub serves two progressions ("Starter
/// Strength", "Muscle Builder") and one workout ("Sprint Session"), and Home
/// shows what the stub has scheduled or queued.
///
/// `--ui-testing` alone skips the gate entirely, so these tests also pass
/// `--ui-testing-onboarding`, which stubs the profile API (see
/// `OnboardingUITestStub`) and starts signed in — Sign in with Apple is a system
/// sheet a UI test can't drive.
final class OnboardingUITests: XCTestCase {

    private static let nonSmokeTests: Set<String> = [
        "testAcceptTermsFailureKeepsUserOnTerms",
        "testProfileLoadFailureCanRetry",
        "testProfileLoadFailureCanSignOut",
        "testOnboardingSaveFailureStillLandsOnHome",
    ]

    var app: XCUIApplication!

    override func setUpWithError() throws {
        try skipIfSmokeRun(slowTests: Self.nonSmokeTests)
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing", "--ui-testing-onboarding"]
    }

    override func tearDownWithError() throws {
        app = nil
    }

    // MARK: - New user

    func testNewUserAcceptsTermsThenOnboardingAndReachesTabs() throws {
        app.launch()

        XCTAssertTrue(app.staticTexts["Terms of Use"].waitForExistence(timeout: 5))
        // The heading plus the link to the full terms. SwiftUI's Link isn't
        // exposed as an XCUI link, so match any element type.
        XCTAssertGreaterThanOrEqual(app.descendants(matching: .any).matching(identifier: "Terms of Use").count, 2)
        XCTAssertFalse(app.tabBars.firstMatch.exists)

        app.buttons["Accept"].tap()

        XCTAssertTrue(welcomeCard("workouts").waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["Build your workouts"].exists)
        XCTAssertFalse(app.buttons["Accept"].exists)
        app.buttons["Skip"].tap()

        assertLandsOnHome()
    }

    func testNewUserDeclinesTermsAndReturnsToSignIn() throws {
        app.launch()

        XCTAssertTrue(app.buttons["Decline"].waitForExistence(timeout: 5))
        app.buttons["Decline"].tap()

        XCTAssertTrue(app.buttons["Sign in with Apple"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.tabBars.firstMatch.exists)
    }

    func testAcceptTermsFailureKeepsUserOnTerms() throws {
        app.launchEnvironment["UI_TEST_ACCEPT_TERMS_FAILURE"] = "1"
        app.launch()

        XCTAssertTrue(app.buttons["Accept"].waitForExistence(timeout: 5))
        app.buttons["Accept"].tap()

        XCTAssertTrue(app.staticTexts["Terms could not be accepted. Please try again."].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Accept"].isEnabled)
        XCTAssertFalse(app.tabBars.firstMatch.exists)
    }

    // MARK: - Onboarding

    func testOnboardingCompletedLandsOnHomeAndStaysDone() throws {
        app.launchEnvironment["UI_TEST_PROFILE"] = "onboarding"
        app.launch()

        passWelcomeCards()

        XCTAssertTrue(app.staticTexts["Units"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["lb"].exists)
        XCTAssertTrue(app.buttons["kg"].exists)
        XCTAssertTrue(app.buttons["Male"].exists)
        XCTAssertTrue(app.buttons["Female"].exists)
        XCTAssertTrue(app.buttons["Skip"].exists)
        app.buttons["Continue"].tap()

        XCTAssertTrue(app.staticTexts["Experience"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Skip"].exists)
        app.buttons["I know when I started"].tap()
        XCTAssertTrue(app.datePickers.firstMatch.waitForExistence(timeout: 5))
        app.buttons["I'm new to lifting"].tap()
        app.buttons["Continue"].tap()

        XCTAssertTrue(app.staticTexts["Focus"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Skip"].exists)
        for focus in ["Strength", "Muscle Size", "General Fitness", "Sport"] {
            XCTAssertTrue(app.buttons[focus].exists, "missing focus \(focus)")
        }
        app.buttons["Strength"].tap()
        app.buttons["Continue"].tap()

        XCTAssertTrue(app.staticTexts["Starter Program"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Skip"].exists)
        app.buttons["I'll Build My Own"].tap()

        assertLandsOnHome()
        assertOnboardingStaysDismissedAfterForeground()
    }

    // MARK: - Starter program

    func testStarterProgressionMatchingTheFocusSchedulesWeekOneOnHome() throws {
        app.launchEnvironment["UI_TEST_PROFILE"] = "onboarding"
        app.launch()
        reachStarterStep(focus: "Strength")

        let strength = labelled("Starter Strength")
        XCTAssertTrue(strength.waitForExistence(timeout: 5))
        XCTAssertFalse(labelled("Muscle Builder").exists, "a hypertrophy program shown for a strength focus")
        strength.tap()

        let start = app.navigationBars["Start Program"].buttons["Start"]
        XCTAssertTrue(start.waitForExistence(timeout: 5))
        start.tap()

        assertLandsOnHome()
        XCTAssertTrue(labelled("Starter Strength A").waitForExistence(timeout: 10), "week one's first workout is not on Home")
        XCTAssertFalse(app.staticTexts["Nothing scheduled for today."].exists)
        assertOnboardingStaysDismissedAfterForeground()
    }

    func testStarterFallsBackToWorkoutsWhenNoProgressionMatches() throws {
        app.launchEnvironment["UI_TEST_PROFILE"] = "onboarding"
        app.launch()
        reachStarterStep(focus: "Sport")

        let sprint = labelled("Sprint Session")
        XCTAssertTrue(sprint.waitForExistence(timeout: 5))
        XCTAssertFalse(labelled("Starter Strength").exists)
        sprint.tap()

        assertLandsOnHome()
        XCTAssertTrue(labelled("Sprint Session").waitForExistence(timeout: 10), "the workout is not on This Week")
    }

    func testBuildMyOwnLandsOnTheEmptyHome() throws {
        app.launchEnvironment["UI_TEST_PROFILE"] = "onboarding"
        app.launch()
        reachStarterStep(focus: "Strength")

        app.buttons["I'll Build My Own"].tap()

        assertLandsOnHome()
        XCTAssertTrue(app.buttons["Browse programs"].waitForExistence(timeout: 10))
        XCTAssertTrue(app.buttons["Create a workout"].exists)
    }

    func testOnboardingSkippedLandsOnHomeAndStaysDone() throws {
        app.launchEnvironment["UI_TEST_PROFILE"] = "onboarding"
        app.launch()

        passWelcomeCards()
        XCTAssertTrue(app.staticTexts["Units"].waitForExistence(timeout: 5))
        app.buttons["Skip"].tap()

        assertLandsOnHome()
        assertOnboardingStaysDismissedAfterForeground()
    }

    func testOnboardingBackReturnsToThePreviousStep() throws {
        app.launchEnvironment["UI_TEST_PROFILE"] = "onboarding"
        app.launch()

        passWelcomeCards()
        XCTAssertTrue(app.staticTexts["Units"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Back"].waitForExistence(timeout: 5))
        app.buttons["Back"].tap()

        XCTAssertTrue(waitForPage(3))
        XCTAssertTrue(app.staticTexts["Follow a program"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Get Started"].exists)
    }

    // MARK: - Welcome cards

    func testWelcomeCardsRunToGetStarted() throws {
        app.launchEnvironment["UI_TEST_PROFILE"] = "onboarding"
        app.launch()

        XCTAssertTrue(app.descendants(matching: .any)["onboardingWelcomeCards"].waitForExistence(timeout: 5))
        XCTAssertTrue(welcomeCard("workouts").exists)
        XCTAssertTrue(app.staticTexts["Build your workouts"].isHittable)
        XCTAssertTrue(waitForPage(1))
        XCTAssertTrue(app.buttons["Next"].exists)
        XCTAssertTrue(app.buttons["Skip"].exists)
        XCTAssertFalse(app.buttons["Back"].exists)
        XCTAssertFalse(app.buttons["Get Started"].exists)

        app.buttons["Next"].tap()
        XCTAssertTrue(waitForPage(2))
        XCTAssertTrue(app.staticTexts["Plan your week"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Back"].exists)
        app.buttons["Next"].tap()

        XCTAssertTrue(waitForPage(3))
        XCTAssertTrue(app.staticTexts["Follow a program"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Get Started"].exists)
        XCTAssertFalse(app.buttons["Next"].exists)
        app.buttons["Get Started"].tap()

        XCTAssertTrue(app.staticTexts["Units"].waitForExistence(timeout: 5))
    }

    func testSwipingChangesTheWelcomeCard() throws {
        app.launchEnvironment["UI_TEST_PROFILE"] = "onboarding"
        app.launch()

        let first = welcomeCard("workouts")
        XCTAssertTrue(first.waitForExistence(timeout: 5))
        first.swipeLeft()
        XCTAssertTrue(waitForPage(2))
        XCTAssertTrue(app.staticTexts["Plan your week"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Next"].exists)

        welcomeCard("scheduling").swipeRight()
        XCTAssertTrue(waitForPage(1))
        XCTAssertFalse(app.buttons["Back"].exists)
    }

    func testSwipingPastTheLastCardStaysOnIt() throws {
        app.launchEnvironment["UI_TEST_PROFILE"] = "onboarding"
        app.launch()

        XCTAssertTrue(app.buttons["Next"].waitForExistence(timeout: 5))
        app.buttons["Next"].tap()
        app.buttons["Next"].tap()
        XCTAssertTrue(waitForPage(3))

        welcomeCard("progressions").swipeLeft()
        XCTAssertTrue(waitForPage(3))
        XCTAssertTrue(app.buttons["Get Started"].exists)
        XCTAssertFalse(app.staticTexts["Units"].exists)
    }

    func testSkipOnTheSecondCardLandsOnHomeAndStaysDone() throws {
        app.launchEnvironment["UI_TEST_PROFILE"] = "onboarding"
        app.launch()

        XCTAssertTrue(app.buttons["Next"].waitForExistence(timeout: 5))
        app.buttons["Next"].tap()
        XCTAssertTrue(waitForPage(2))
        app.buttons["Skip"].tap()

        assertLandsOnHome()
        assertOnboardingStaysDismissedAfterForeground()
    }

    func testEachPictureIsOneLabelledElementHidingItsRows() throws {
        app.launchEnvironment["UI_TEST_PROFILE"] = "onboarding"
        app.launch()

        XCTAssertTrue(app.buttons["Next"].waitForExistence(timeout: 5))
        for (index, card) in ["workouts", "scheduling", "progressions"].enumerated() {
            XCTAssertTrue(waitForPage(index + 1))
            let picture = app.descendants(matching: .any)["welcomeCard-\(card)-picture"]
            XCTAssertTrue(picture.waitForExistence(timeout: 5), "no picture on \(card)")
            XCTAssertTrue(picture.label.hasPrefix("Example:"), "\(card) picture label: \(picture.label)")
            XCTAssertEqual(picture.descendants(matching: .any).count, 0, "\(card) picture exposes its rows")
            if card != "progressions" { app.buttons["Next"].tap() }
        }

        for sample in ["Jumping Jacks", "Bench Press", "Bent-Over Row", "Back Squat", "Leg Press", "Superset A",
                       "Choose one", "Full Body A", "Full Body B", "Strength Basics", "Week 1", "Week 4"] {
            XCTAssertEqual(app.descendants(matching: .any).matching(
                NSPredicate(format: "label BEGINSWITH %@", sample)).count, 0, "\(sample) is exposed")
        }
        for identifier in ["sectionSessionModeChip", "scheduledDayLabel", "scheduledFlagIndicator",
                           "scheduledDoneIndicator", "todayStartButton"] {
            XCTAssertFalse(app.descendants(matching: .any)[identifier].exists, "\(identifier) is exposed")
        }
    }

    func testGetStartedIsHittableAtTheLargestTextSize() throws {
        app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        app.launchEnvironment["UI_TEST_PROFILE"] = "onboarding"
        app.launch()

        let next = app.buttons["Next"]
        XCTAssertTrue(next.waitForExistence(timeout: 5))
        XCTAssertTrue(next.isHittable)
        next.tap()
        XCTAssertTrue(waitForPage(2))
        next.tap()
        XCTAssertTrue(waitForPage(3))

        let getStarted = app.buttons["Get Started"]
        XCTAssertTrue(getStarted.waitForExistence(timeout: 5))
        XCTAssertTrue(getStarted.isHittable)
        XCTAssertTrue(app.buttons["Skip"].isHittable)
        getStarted.tap()
        XCTAssertTrue(app.staticTexts["Units"].waitForExistence(timeout: 5))
    }

    /// `--ui-testing` alone skips the profile gate, so the cards never show.
    func testUITestingAloneNeverShowsTheWelcomeCards() throws {
        app.launchArguments = ["--ui-testing"]
        app.launch()

        XCTAssertTrue(app.tabBars.firstMatch.waitForExistence(timeout: 5))
        XCTAssertFalse(app.descendants(matching: .any)["onboardingWelcomeCards"].exists)
    }

    func testOnboardingSaveFailureStillLandsOnHome() throws {
        app.launchEnvironment["UI_TEST_PROFILE"] = "onboarding"
        app.launchEnvironment["UI_TEST_ONBOARDING_FAILURE"] = "1"
        app.launch()

        XCTAssertTrue(app.buttons["Skip"].waitForExistence(timeout: 5))
        app.buttons["Skip"].tap()

        assertLandsOnHome()
        // The server still has no completion, so only the local record keeps it away.
        assertOnboardingStaysDismissedAfterForeground()
    }

    // MARK: - Returning and blocked users

    /// An existing account as the API's onboarding backfill leaves it
    /// (onboarding completed as of its terms acceptance) goes straight to the tabs.
    func testReturningUserSkipsTerms() throws {
        app.launchEnvironment["UI_TEST_PROFILE"] = "accepted"
        app.launch()

        XCTAssertTrue(app.tabBars.firstMatch.waitForExistence(timeout: 5))
        XCTAssertFalse(app.buttons["Accept"].exists)
        XCTAssertFalse(app.descendants(matching: .any)["onboardingWelcomeCards"].exists)
    }

    func testSuspendedUserIsBlocked() throws {
        app.launchEnvironment["UI_TEST_PROFILE"] = "suspended"
        app.launch()

        XCTAssertTrue(app.staticTexts["Account Suspended"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["Suspended for UI testing."].exists)
        XCTAssertFalse(app.tabBars.firstMatch.exists)
        XCTAssertFalse(app.buttons["Accept"].exists)

        app.buttons["Sign Out"].tap()
        XCTAssertTrue(app.buttons["Sign in with Apple"].waitForExistence(timeout: 5))
    }

    // MARK: - Profile load failure

    // Launch loads the profile twice — once from RootView's .task and again when
    // the scene turns active — so one stubbed failure is masked by the second
    // load. Two make the error screen deterministic; Retry is then tapped until
    // a load gets through, in case only one launch load ran.
    func testProfileLoadFailureCanRetry() throws {
        app.launchEnvironment["UI_TEST_PROFILE_FAILURES"] = "2"
        app.launch()

        XCTAssertTrue(app.staticTexts["We couldn't load your profile."].waitForExistence(timeout: 5))
        XCTAssertFalse(app.tabBars.firstMatch.exists)

        let accept = app.buttons["Accept"]
        for _ in 0..<2 where !accept.exists {
            app.buttons["Retry"].tap()
            _ = accept.waitForExistence(timeout: 5)
        }
        XCTAssertTrue(accept.exists)
    }

    func testProfileLoadFailureCanSignOut() throws {
        app.launchEnvironment["UI_TEST_PROFILE_FAILURES"] = "99"
        app.launch()

        XCTAssertTrue(app.buttons["Sign Out"].waitForExistence(timeout: 5))
        app.buttons["Sign Out"].tap()

        XCTAssertTrue(app.buttons["Sign in with Apple"].waitForExistence(timeout: 5))
    }

    // MARK: - Helpers

    /// An element whose label starts with `name`: a card's label joins its texts.
    private func labelled(_ name: String) -> XCUIElement {
        app.descendants(matching: .any).matching(NSPredicate(format: "label BEGINSWITH %@", name)).firstMatch
    }

    private func welcomeCard(_ card: String) -> XCUIElement {
        app.descendants(matching: .any)["welcomeCard-\(card)"]
    }

    /// Waits for the page dots to read "Page `page` of 3".
    private func waitForPage(_ page: Int, timeout: TimeInterval = 5) -> Bool {
        let dots = app.descendants(matching: .any)["welcomeCardsPageDots"]
        let expectation = XCTNSPredicateExpectation(
            predicate: NSPredicate(format: "value == %@", "Page \(page) of 3"), object: dots)
        return XCTWaiter().wait(for: [expectation], timeout: timeout) == .completed
    }

    /// Next on the first two welcome cards, then Get Started on the last.
    private func passWelcomeCards() {
        let next = app.buttons["Next"]
        XCTAssertTrue(next.waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["Build your workouts"].exists)
        XCTAssertFalse(app.buttons["Back"].exists)
        next.tap()
        XCTAssertTrue(waitForPage(2))
        next.tap()
        XCTAssertTrue(app.buttons["Get Started"].waitForExistence(timeout: 5))
        app.buttons["Get Started"].tap()
    }

    private func reachStarterStep(focus: String) {
        passWelcomeCards()
        XCTAssertTrue(app.staticTexts["Units"].waitForExistence(timeout: 5))
        app.buttons["Continue"].tap()
        XCTAssertTrue(app.staticTexts["Experience"].waitForExistence(timeout: 5))
        app.buttons["Continue"].tap()
        XCTAssertTrue(app.buttons[focus].waitForExistence(timeout: 5))
        app.buttons[focus].tap()
        app.buttons["Continue"].tap()
        XCTAssertTrue(app.staticTexts["Starter Program"].waitForExistence(timeout: 5))
    }

    private func assertLandsOnHome(file: StaticString = #filePath, line: UInt = #line) {
        let home = app.tabBars.firstMatch.buttons["Home"]
        XCTAssertTrue(home.waitForExistence(timeout: 5), file: file, line: line)
        XCTAssertTrue(home.isSelected, file: file, line: line)
        XCTAssertTrue(app.descendants(matching: .any)["onboardingWelcomeCards"].waitForNonExistence(timeout: 5),
                      file: file, line: line)
        XCTAssertTrue(app.staticTexts["Starter Program"].waitForNonExistence(timeout: 5), file: file, line: line)
    }

    /// Foregrounding reloads the profile from the stub, which would bring
    /// onboarding back if its completion had not been recorded.
    private func assertOnboardingStaysDismissedAfterForeground(file: StaticString = #filePath, line: UInt = #line) {
        XCUIDevice.shared.press(.home)
        app.activate()
        XCTAssertTrue(app.tabBars.firstMatch.waitForExistence(timeout: 5), file: file, line: line)
        XCTAssertFalse(app.descendants(matching: .any)["onboardingWelcomeCards"].waitForExistence(timeout: 2),
                       file: file, line: line)
    }
}
