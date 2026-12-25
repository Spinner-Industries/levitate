import XCTest

/// Tips in place: one tip per screen, anchored to its control, gone for good
/// once dismissed or used. UI test launches leave tips out unless
/// `--ui-testing-tips` is given, which clears the tip store at launch unless
/// `UI_TEST_KEEP_TIPS=1` and turns Show Tips back on. Boots the full tab bar on an empty week
/// (--ui-testing-empty-home), whose This Week header has its + button.
final class ScreenTipsUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing", "--ui-testing-empty-home", "--ui-testing-tips"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    // MARK: - Home

    func testHomeShowsItsTipOnAddToThisWeek() throws {
        app.launch()

        let add = app.buttons["Add to This Week"]
        XCTAssertTrue(add.waitForExistence(timeout: 10))
        XCTAssertTrue(homeTip.waitForExistence(timeout: 10), "no tip on Home")
        XCTAssertTrue(app.staticTexts[homeTipMessage].exists, "the tip's sentence is not read")
        XCTAssertFalse(homeTip.frame.intersects(add.frame), "the tip covers its button")
        XCTAssertFalse(app.staticTexts[homeTipMessage].frame.intersects(add.frame), "the tip covers its button")
    }

    func testADismissedHomeTipStaysGone() throws {
        app.launch()
        XCTAssertTrue(homeTip.waitForExistence(timeout: 10))

        closeTip()
        XCTAssertTrue(homeTip.waitForNonExistence(timeout: 5), "Close left the tip")

        // Another tab and back: a new visit to Home.
        selectTab("Progress")
        selectTab("Home")
        XCTAssertTrue(app.buttons["Add to This Week"].waitForExistence(timeout: 10))
        XCTAssertFalse(homeTip.waitForExistence(timeout: 3), "the dismissed tip came back")

        // A relaunch that keeps the store.
        app.terminate()
        app.launchEnvironment["UI_TEST_KEEP_TIPS"] = "1"
        app.launch()
        XCTAssertTrue(app.buttons["Add to This Week"].waitForExistence(timeout: 10))
        XCTAssertFalse(homeTip.waitForExistence(timeout: 3), "the dismissed tip came back after a relaunch")
    }

    func testAddingToThisWeekUsesTheHomeTip() throws {
        app.launch()
        XCTAssertTrue(homeTip.waitForExistence(timeout: 10))

        tap(app.buttons["Add to This Week"], until: app.navigationBars["Add to This Week"])
        XCTAssertFalse(homeTip.exists, "the tip shows over the sheet")
        app.navigationBars["Add to This Week"].buttons["Cancel"].tapWhenHittable()

        selectTab("Progress")
        selectTab("Home")
        XCTAssertTrue(app.buttons["Add to This Week"].waitForExistence(timeout: 10))
        XCTAssertFalse(homeTip.waitForExistence(timeout: 3), "a used tip came back")
    }

    // MARK: - Train

    func testTrainShowsItsTipOnPlusAndPlusUsesIt() throws {
        app.launch()
        XCTAssertTrue(homeTip.waitForExistence(timeout: 10))
        closeTip()
        XCTAssertTrue(homeTip.waitForNonExistence(timeout: 5))

        selectTab("Train")
        let add = app.buttons["addWorkoutButton"]
        XCTAssertTrue(add.waitForExistence(timeout: 10))
        XCTAssertTrue(trainTip.waitForExistence(timeout: 10), "no tip on Train")
        XCTAssertTrue(app.staticTexts[trainTipMessage].exists, "the tip does not mention History")
        XCTAssertFalse(trainTip.frame.intersects(add.frame), "the tip covers +")
        XCTAssertFalse(app.staticTexts[trainTipMessage].frame.intersects(add.frame), "the tip covers +")

        // Tapping + opens Add Workout and puts the tip away, with no Close.
        tap(add, until: app.navigationBars["New Workout"])
        XCTAssertFalse(trainTip.exists, "the tip shows over Add Workout")
        app.navigationBars["New Workout"].buttons["Cancel"].tapWhenHittable()
        XCTAssertTrue(app.navigationBars["New Workout"].waitForNonExistence(timeout: 5))
        XCTAssertFalse(trainTip.waitForExistence(timeout: 3), "the tip came back once Add Workout closed")

        selectTab("Progress")
        selectTab("Train")
        XCTAssertTrue(add.waitForExistence(timeout: 10))
        XCTAssertFalse(trainTip.waitForExistence(timeout: 3), "a used tip came back")
    }

    func testCreateAWorkoutFromHomeShowsNoTipUnderAddWorkout() throws {
        app.launch()
        XCTAssertTrue(homeTip.waitForExistence(timeout: 10))
        closeTip()
        XCTAssertTrue(homeTip.waitForNonExistence(timeout: 5))

        app.buttons["Create a workout"].tapWhenHittable()
        XCTAssertTrue(app.navigationBars["New Workout"].waitForExistence(timeout: 5))
        XCTAssertFalse(trainTip.exists, "the tip shows under Add Workout")
        app.navigationBars["New Workout"].buttons["Cancel"].tapWhenHittable()
        XCTAssertTrue(app.navigationBars["Train"].waitForExistence(timeout: 5))
        XCTAssertFalse(trainTip.waitForExistence(timeout: 3), "opening Add Workout did not count as using the tip")
    }

    // MARK: - Sessions

    func testNoTipInsideASessionStartedFromHome() throws {
        app.launchArguments = ["--ui-testing-home-plan", "--ui-testing-tips"]
        app.launch()
        XCTAssertTrue(homeTip.waitForExistence(timeout: 10))

        let elapsed = app.staticTexts.matching(identifier: "elapsedTime").firstMatch
        tap(app.buttons["todayStartButton"], until: elapsed)
        XCTAssertFalse(homeTip.exists, "Home's tip shows over the session")
        XCTAssertFalse(homeTip.waitForExistence(timeout: 3), "a tip shows in the session")
        XCTAssertFalse(trainTip.exists)
    }

    func testNoTipWhileASessionWaitsToBeResumed() throws {
        app.launchArguments += ["--ui-testing-resume-draft"]
        app.launch()

        let resume = app.buttons["resumeWorkoutButton"]
        XCTAssertTrue(resume.waitForExistence(timeout: 10))
        XCTAssertTrue(app.buttons["Add to This Week"].waitForExistence(timeout: 10))
        XCTAssertFalse(homeTip.waitForExistence(timeout: 3), "a tip shows beside the Resume card")

        resume.tap()
        XCTAssertTrue(app.staticTexts.matching(identifier: "elapsedTime").firstMatch.waitForExistence(timeout: 10))
        XCTAssertFalse(homeTip.waitForExistence(timeout: 3), "a tip shows in the resumed session")
    }

    // MARK: - The first workout tour

    /// The onboarding stub (see `FirstWorkoutTourUITests`): the tour card
    /// holds Home's tip back; after Not now, the next visit shows it.
    func testTheTourCardHoldsBackHomesTipUntilNotNow() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-onboarding", "--ui-testing-tips"]
        app.launchEnvironment["UI_TEST_PROFILE"] = "onboarding"
        app.launch()
        startStarterStrength()

        let card = app.descendants(matching: .any)["firstWorkoutTourCard"]
        XCTAssertTrue(card.waitForExistence(timeout: 10), "no first workout card on Home")
        XCTAssertTrue(app.buttons["Add to This Week"].waitForExistence(timeout: 10))
        XCTAssertFalse(homeTip.waitForExistence(timeout: 3), "a tip shows beside the tour card")

        app.buttons["tourNotNowButton"].tap()
        XCTAssertTrue(card.waitForNonExistence(timeout: 5))
        XCTAssertFalse(homeTip.waitForExistence(timeout: 2), "the held-back tip popped up during the visit")

        selectTab("Progress")
        selectTab("Home")
        XCTAssertTrue(homeTip.waitForExistence(timeout: 10), "no tip on the next visit to Home")
    }

    // MARK: - Without --ui-testing-tips

    func testAUITestLaunchWithoutTheTipsArgumentShowsNone() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-empty-home"]
        app.launch()

        XCTAssertTrue(app.buttons["Add to This Week"].waitForExistence(timeout: 10))
        XCTAssertFalse(homeTip.waitForExistence(timeout: 3), "a tip shows without --ui-testing-tips")
        selectTab("Train")
        XCTAssertTrue(app.buttons["addWorkoutButton"].waitForExistence(timeout: 10))
        XCTAssertFalse(trainTip.waitForExistence(timeout: 3), "a tip shows without --ui-testing-tips")
    }

    // MARK: - Profile

    func testShowTipsAgainBringsADismissedTipBackOnce() throws {
        app.launch()
        XCTAssertTrue(homeTip.waitForExistence(timeout: 10))
        closeTip()
        XCTAssertTrue(homeTip.waitForNonExistence(timeout: 5))

        selectTab("Profile")
        let again = app.buttons["showTipsAgainButton"]
        scrollUntilHittable(again)
        XCTAssertTrue(again.isEnabled)
        XCTAssertEqual(again.label, "Show Tips Again")
        again.tap()
        let confirmed = XCTNSPredicateExpectation(predicate: NSPredicate(format: "label == 'Tips will show again'"), object: again)
        XCTAssertEqual(XCTWaiter().wait(for: [confirmed], timeout: 5), .completed, "the row does not confirm it")

        selectTab("Home")
        XCTAssertTrue(homeTip.waitForExistence(timeout: 10), "the dismissed tip did not come back")
        XCTAssertEqual(app.staticTexts.matching(NSPredicate(format: "label == 'Plan your week'")).count, 1, "more than one tip")
    }

    func testShowTipsOffShowsNoTipAndDisablesShowTipsAgain() throws {
        app.launch()
        XCTAssertTrue(app.buttons["Add to This Week"].waitForExistence(timeout: 10))
        if homeTip.waitForExistence(timeout: 5) { closeTip() }

        selectTab("Profile")
        let toggle = app.switches["showTipsToggle"]
        scrollUntilHittable(toggle)
        XCTAssertEqual(toggle.value as? String, "1", "Show Tips is on by default")
        let again = app.buttons["showTipsAgainButton"]
        XCTAssertTrue(again.isEnabled)
        flip(toggle)
        let off = XCTNSPredicateExpectation(predicate: NSPredicate(format: "value == '0'"), object: toggle)
        XCTAssertEqual(XCTWaiter().wait(for: [off], timeout: 5), .completed, "Show Tips did not turn off")
        XCTAssertFalse(again.isEnabled, "Show Tips Again is enabled while tips are off")

        // Train's tip was never seen, and still does not show.
        selectTab("Train")
        XCTAssertTrue(app.buttons["addWorkoutButton"].waitForExistence(timeout: 10))
        XCTAssertFalse(trainTip.waitForExistence(timeout: 3), "a tip shows with Show Tips off")
        selectTab("Home")
        XCTAssertTrue(app.buttons["Add to This Week"].waitForExistence(timeout: 10))
        XCTAssertFalse(homeTip.waitForExistence(timeout: 3), "a tip shows with Show Tips off")
    }

    func testProfileOffersBothRowsWithoutTheTipsArgument() throws {
        app.launchArguments = ["--ui-testing"]
        app.launch()

        selectTab("Profile")
        let toggle = app.switches["showTipsToggle"]
        scrollUntilHittable(toggle)
        XCTAssertTrue(toggle.exists)
        XCTAssertTrue(app.buttons["showTipsAgainButton"].exists)
    }

    // MARK: - Helpers

    private func scrollUntilHittable(_ element: XCUIElement) {
        for _ in 0..<8 where !(element.exists && element.isHittable) {
            app.swipeUp()
        }
        XCTAssertTrue(element.exists, "\(element) is not on Profile")
    }

    /// A List row's switch: its own control when it has one.
    private func flip(_ toggle: XCUIElement) {
        let inner = toggle.switches.firstMatch
        if inner.exists {
            inner.tap()
        } else {
            toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.95, dy: 0.5)).tap()
        }
    }

    private let homeTipMessage = "A This Week entry takes how many times a week to do a workout and, if you like, the weekdays to do it on."
    private let trainTipMessage = "Tap + to create a workout. Your finished sessions and activities are in History."

    private var homeTip: XCUIElement {
        app.staticTexts["Plan your week"]
    }

    private var trainTip: XCUIElement {
        app.staticTexts["Your workouts"]
    }

    private func closeTip() {
        app.buttons["Close"].firstMatch.tapWhenHittable()
    }

    /// A tab, tapped again if the first tap only put a tip's popover away.
    private func selectTab(_ name: String) {
        let tab = app.tabBars.firstMatch.buttons[name]
        XCTAssertTrue(tab.waitForExistence(timeout: 5))
        tab.tap()
        if !isSelected(tab, within: 2) { tab.tap() }
        XCTAssertTrue(isSelected(tab, within: 5), "\(name) was not selected")
    }

    private func isSelected(_ element: XCUIElement, within timeout: TimeInterval) -> Bool {
        let selected = XCTNSPredicateExpectation(predicate: NSPredicate(format: "isSelected == true"), object: element)
        return XCTWaiter().wait(for: [selected], timeout: timeout) == .completed
    }

    /// Taps `control`, again if the first tap only put a tip's popover away,
    /// until `result` shows.
    private func tap(_ control: XCUIElement, until result: XCUIElement) {
        control.tapWhenHittable(timeout: 10)
        if !result.waitForExistence(timeout: 3) {
            control.tapWhenHittable()
        }
        XCTAssertTrue(result.waitForExistence(timeout: 10), "\(result) did not show")
    }

    private func startStarterStrength() {
        XCTAssertTrue(app.buttons["Get Started"].waitForExistence(timeout: 5))
        app.buttons["Get Started"].tap()
        app.buttons["Continue"].tap()
        XCTAssertTrue(app.staticTexts["Experience"].waitForExistence(timeout: 5))
        app.buttons["Continue"].tap()
        XCTAssertTrue(app.buttons["Strength"].waitForExistence(timeout: 5))
        app.buttons["Strength"].tap()
        app.buttons["Continue"].tap()
        XCTAssertTrue(app.staticTexts["Starter Program"].waitForExistence(timeout: 5))
        let strength = app.descendants(matching: .any).matching(NSPredicate(format: "label BEGINSWITH 'Starter Strength'")).firstMatch
        XCTAssertTrue(strength.waitForExistence(timeout: 5))
        strength.tap()
        let start = app.navigationBars["Start Program"].buttons["Start"]
        XCTAssertTrue(start.waitForExistence(timeout: 5))
        start.tap()
        XCTAssertTrue(app.tabBars.firstMatch.buttons["Home"].waitForExistence(timeout: 10))
    }
}
