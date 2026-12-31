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

    /// The getting started card pushes This Week below the screen, as Home's
    /// other prompt cards do: Home scrolls to it and its tip.
    func testHomesTipIsReadableWhenCardsPushThisWeekDown() throws {
        app.launchArguments += ["--ui-testing-getting-started"]
        app.launch()

        XCTAssertTrue(homeTip.waitForExistence(timeout: 15), "no tip on Home")
        let message = app.staticTexts[homeTipMessage]
        let add = app.buttons["Add to This Week"]
        let close = app.buttons["Close"].firstMatch
        XCTAssertTrue(message.exists, "the tip's sentence is not read")
        XCTAssertTrue(message.waitToSettle(above: app.tabBars.firstMatch.frame.minY), "Home did not scroll to its tip")
        XCTAssertGreaterThanOrEqual(homeTip.frame.minY, add.frame.maxY, "the tip is not under its button")
        XCTAssertLessThanOrEqual(message.frame.maxY, app.tabBars.firstMatch.frame.minY, "the tip runs behind the tab bar")
        XCTAssertTrue(app.windows.firstMatch.frame.contains(close.frame), "Close is cut off")

        closeTip()
        XCTAssertTrue(homeTip.waitForNonExistence(timeout: 5), "Close left the tip")
        XCTAssertTrue(add.isHittable, "+ is not on screen")
    }

    /// The launch a signed-in user gets: the tabs mount once the profile has
    /// loaded, not with the app as under --ui-testing alone.
    func testHomesTipShowsOnTheFirstVisitBehindTheProfileGate() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-onboarding", "--ui-testing-getting-started", "--ui-testing-tips"]
        app.launchEnvironment["UI_TEST_PROFILE"] = "accepted"
        app.launch()

        XCTAssertTrue(homeTip.waitForExistence(timeout: 20), "no tip on the launch's first visit to Home")
        XCTAssertEqual(app.staticTexts.matching(NSPredicate(format: "label == 'Plan your week'")).count, 1, "more than one tip")
        let add = app.buttons["Add to This Week"]
        XCTAssertGreaterThanOrEqual(homeTip.frame.minY, add.frame.maxY, "the tip is not under its button")

        closeTip()
        XCTAssertTrue(homeTip.waitForNonExistence(timeout: 5), "Close left the tip")
        XCTAssertFalse(homeTip.waitForExistence(timeout: 6), "the closed tip came back during the visit")
    }

    /// A Home as full as a long-time user's: cards above This Week, and
    /// friends' posts and studies under it. The tip shows, is the only one,
    /// and stays for as long as the user stays on Home.
    func testHomesTipShowsAndStaysOnAFullHome() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-onboarding", "--ui-testing-getting-started",
                               "--ui-testing-social", "--ui-testing-science", "--ui-testing-tips"]
        app.launchEnvironment["UI_TEST_PROFILE"] = "accepted"
        app.launchEnvironment["UI_TEST_WITHOUT_TIPKIT"] = "1"
        app.launch()

        XCTAssertTrue(homeTip.waitForExistence(timeout: 20), "no tip on Home")
        XCTAssertTrue(app.staticTexts[homeTipMessage].waitToSettle(above: app.tabBars.firstMatch.frame.minY),
                      "Home did not scroll to its tip")
        XCTAssertTrue(app.buttons["science-see-all"].exists, "Home has nothing under This Week")
        let add = app.buttons["Add to This Week"]
        XCTAssertGreaterThanOrEqual(homeTip.frame.minY, add.frame.maxY, "the tip is not under its button")

        XCTAssertFalse(homeTip.waitForNonExistence(timeout: 5), "the tip went away by itself")
        XCTAssertEqual(app.staticTexts.matching(NSPredicate(format: "label == 'Plan your week'")).count, 1, "more than one tip")
    }

    /// Nothing begins the visit as Home comes on screen: the same visit still
    /// gets its tip, once, with nothing touched.
    func testHomesTipShowsOnTheFirstVisitWhenDidAppearIsMissed() throws {
        app.launchArguments += ["--ui-testing-getting-started"]
        app.launchEnvironment["UI_TEST_WITHOUT_DID_APPEAR"] = "1"
        app.launch()

        XCTAssertTrue(homeTip.waitForExistence(timeout: 20), "no tip on the first visit to Home")
        closeTip()
        XCTAssertTrue(homeTip.waitForNonExistence(timeout: 5), "Close left the tip")
        XCTAssertFalse(homeTip.waitForExistence(timeout: 3), "the closed tip came back")
    }

    /// A fresh install's first launch, where TipKit never calls the tip
    /// available: Home shows it, and keeps it closed, all the same.
    func testHomesTipShowsAndStaysClosedWhenTipKitNeverMakesItAvailable() throws {
        app.launchArguments += ["--ui-testing-getting-started"]
        app.launchEnvironment["UI_TEST_WITHOUT_TIPKIT"] = "1"
        app.launch()

        XCTAssertTrue(homeTip.waitForExistence(timeout: 20), "no tip on Home")
        let message = app.staticTexts[homeTipMessage]
        let add = app.buttons["Add to This Week"]
        let close = app.buttons["Close"].firstMatch
        XCTAssertTrue(message.exists, "the tip's sentence is not read")
        XCTAssertTrue(message.waitToSettle(above: app.tabBars.firstMatch.frame.minY), "Home did not scroll to its tip")
        XCTAssertGreaterThanOrEqual(homeTip.frame.minY, add.frame.maxY, "the tip is not under its button")
        XCTAssertLessThanOrEqual(message.frame.maxY, app.tabBars.firstMatch.frame.minY, "the tip runs behind the tab bar")
        XCTAssertTrue(app.windows.firstMatch.frame.contains(close.frame), "Close is cut off")
        closeTip()
        XCTAssertTrue(homeTip.waitForNonExistence(timeout: 5), "Close left the tip")

        selectTab("Progress")
        selectTab("Home")
        XCTAssertTrue(app.buttons["Add to This Week"].waitForExistence(timeout: 10))
        XCTAssertFalse(homeTip.waitForExistence(timeout: 6), "the closed tip came back")

        // A relaunch that keeps the store, TipKit still calling it pending.
        app.terminate()
        app.launchEnvironment["UI_TEST_KEEP_TIPS"] = "1"
        app.launch()
        let dismissCard = app.buttons["Dismiss getting started"]
        XCTAssertTrue(dismissCard.waitForExistence(timeout: 10))
        XCTAssertFalse(homeTip.waitForExistence(timeout: 6), "the closed tip came back after a relaunch")
        XCTAssertTrue(dismissCard.isHittable, "Home scrolled with no tip to show")
    }

    func testHomeDoesNotScrollForADismissedTip() throws {
        app.launchArguments += ["--ui-testing-getting-started"]
        app.launch()
        XCTAssertTrue(homeTip.waitForExistence(timeout: 15))
        closeTip()
        XCTAssertTrue(homeTip.waitForNonExistence(timeout: 5))

        app.terminate()
        app.launchEnvironment["UI_TEST_KEEP_TIPS"] = "1"
        app.launch()
        let dismissCard = app.buttons["Dismiss getting started"]
        XCTAssertTrue(dismissCard.waitForExistence(timeout: 10))
        XCTAssertFalse(homeTip.waitForExistence(timeout: 5), "the dismissed tip came back")
        XCTAssertTrue(dismissCard.isHittable, "Home scrolled with no tip to show")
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

    // MARK: - Settings

    // Settings' sections only render with a profile, which --ui-testing alone
    // leaves out; --ui-testing-free-tier gives the session one.

    func testShowTipsAgainBringsADismissedTipBackOnce() throws {
        app.launchArguments += ["--ui-testing-free-tier"]
        app.launch()
        XCTAssertTrue(homeTip.waitForExistence(timeout: 10))
        closeTip()
        XCTAssertTrue(homeTip.waitForNonExistence(timeout: 5))

        openSettings()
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

    /// Train's + is in the navigation bar, which stays put while another tab
    /// shows: its tip has to come back on a plain switch of tabs.
    func testShowTipsAgainBringsTrainsTipBackOnASwitchOfTabs() throws {
        app.launchArguments += ["--ui-testing-free-tier"]
        app.launch()
        XCTAssertTrue(homeTip.waitForExistence(timeout: 10))
        closeTip()
        XCTAssertTrue(homeTip.waitForNonExistence(timeout: 5))

        // Use the tip up with +.
        selectTab("Train")
        XCTAssertTrue(trainTip.waitForExistence(timeout: 10), "no tip on Train")
        tap(app.buttons["addWorkoutButton"], until: app.navigationBars["New Workout"])
        app.navigationBars["New Workout"].buttons["Cancel"].tapWhenHittable()
        XCTAssertTrue(app.navigationBars["New Workout"].waitForNonExistence(timeout: 5))

        // Twice: after + used the tip, then after Close did.
        for use in ["+", "Close"] {
            openSettings()
            let again = app.buttons["showTipsAgainButton"]
            scrollUntilHittable(again)
            again.tap()
            let confirmed = XCTNSPredicateExpectation(predicate: NSPredicate(format: "label == 'Tips will show again'"), object: again)
            XCTAssertEqual(XCTWaiter().wait(for: [confirmed], timeout: 5), .completed, "the row does not confirm it")

            selectTab("Train")
            XCTAssertTrue(trainTip.waitForExistence(timeout: 10), "Train's tip did not come back after \(use) used it")
            XCTAssertEqual(app.staticTexts.matching(NSPredicate(format: "label == 'Your workouts'")).count, 1, "more than one tip")
            closeTip()
            XCTAssertTrue(trainTip.waitForNonExistence(timeout: 5), "Close left the tip")
        }

        selectTab("Progress")
        selectTab("Train")
        XCTAssertTrue(app.buttons["addWorkoutButton"].waitForExistence(timeout: 10))
        XCTAssertFalse(trainTip.waitForExistence(timeout: 3), "the closed tip came back")
    }

    func testShowTipsOffShowsNoTipAndDisablesShowTipsAgain() throws {
        app.launchArguments += ["--ui-testing-free-tier"]
        app.launch()
        XCTAssertTrue(app.buttons["Add to This Week"].waitForExistence(timeout: 10))
        if homeTip.waitForExistence(timeout: 5) { closeTip() }

        openSettings()
        // The lower of the two rows, so both are on screen.
        let again = app.buttons["showTipsAgainButton"]
        scrollUntilHittable(again)
        XCTAssertTrue(again.isEnabled)
        let toggle = app.switches["showTipsToggle"]
        XCTAssertEqual(toggle.value as? String, "1", "Show Tips is on by default")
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

    func testSettingsOffersBothRowsWithoutTheTipsArgument() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-free-tier"]
        app.launch()

        openSettings()
        scrollUntilHittable(app.buttons["showTipsAgainButton"])
        XCTAssertTrue(app.switches["showTipsToggle"].exists)
    }

    // MARK: - A workout

    /// The onboarding stub's "Sprint Session", queued on This Week, opens
    /// from Home as Push-Up and Plank Hold.
    func testAWorkoutOpenedFromHomeShowsItsTipOnStartWorkoutUntilStarted() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-onboarding", "--ui-testing-tips"]
        app.launchEnvironment["UI_TEST_PROFILE"] = "onboarding"
        app.launch()
        reachStarterStep(focus: "Sport")
        let sprint = labelled("Sprint Session")
        XCTAssertTrue(sprint.waitForExistence(timeout: 5))
        sprint.tap()
        app.buttons["tourNotNowButton"].tapWhenHittable(timeout: 10)

        openSprintSession()
        let start = app.buttons["Start Workout"]
        XCTAssertTrue(start.waitForExistence(timeout: 10))
        XCTAssertTrue(workoutTip.waitForExistence(timeout: 10), "no tip on Start Workout")
        let message = app.staticTexts.matching(NSPredicate(format: "label CONTAINS 'You Lead' AND label CONTAINS 'App Leads'")).firstMatch
        XCTAssertTrue(message.exists, "the tip does not name both leads")
        XCTAssertFalse(workoutTip.frame.intersects(start.frame), "the tip covers Start Workout")

        let youLead = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'You Lead'")).firstMatch
        tap(start, until: youLead)
        XCTAssertFalse(workoutTip.exists, "the tip shows over the choice")
        dismissDialog(showing: youLead)

        app.navigationBars.buttons["Home"].firstMatch.tapWhenHittable()
        openSprintSession()
        XCTAssertTrue(start.waitForExistence(timeout: 10))
        XCTAssertFalse(workoutTip.waitForExistence(timeout: 3), "a used tip came back")
    }

    /// The social stub's workout has an exercise, and so Start Workout, only
    /// with the together stub.
    func testTheWorkoutTipAtTheLargestTextSizeLeavesStartWorkoutHittable() throws {
        app.launchArguments = [
            "--ui-testing", "--ui-testing-social", "--ui-testing-social-user=basic", "--ui-testing-together",
            "--ui-testing-tips",
            "-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL",
        ]
        app.launch()

        selectTab("Train")
        if trainTip.waitForExistence(timeout: 10) {
            closeTip()
            XCTAssertTrue(trainTip.waitForNonExistence(timeout: 5))
        }
        let workout = app.staticTexts["Bea's Leg Day"]
        XCTAssertTrue(workout.waitForExistence(timeout: 15))
        let start = app.buttons["Start Workout"]
        tap(workout, until: start)
        XCTAssertTrue(workoutTip.waitForExistence(timeout: 10), "no tip on Start Workout")
        closeTip()
        XCTAssertTrue(workoutTip.waitForNonExistence(timeout: 5), "Close left the tip")
        XCTAssertTrue(start.isHittable, "Start Workout is not reachable")
    }

    /// The guided first workout (see `FirstWorkoutTourUITests`): its screen
    /// has the guide's strip, and Start Workout once it has an exercise.
    func testTheGuidedFirstWorkoutShowsTheStripAndNoTip() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-onboarding", "--ui-testing-tips",
                               "-slotDrillDown.lastLevel", "exact"]
        app.launchEnvironment["UI_TEST_PROFILE"] = "onboarding"
        app.launch()
        reachStarterStep(focus: "Strength")
        app.buttons["I'll Build My Own"].tap()
        app.buttons["Create a workout"].tapWhenHittable(timeout: 10)

        let name = app.textFields["Name"]
        name.tapWhenHittable(timeout: 10)
        name.typeText("Leg Day")
        app.navigationBars["New Workout"].buttons["Save"].tap()
        XCTAssertTrue(app.navigationBars["Leg Day"].waitForExistence(timeout: 10), "the new workout did not open")
        app.navigationBars["Leg Day"].buttons["Add"].tap()
        app.buttons["Add Exercise…"].tapWhenHittable()
        let squat = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Squat'")).firstMatch
        XCTAssertTrue(squat.waitForExistence(timeout: 10))
        squat.tap()
        let addExercise = app.buttons["addExerciseToWorkoutButton"]
        XCTAssertTrue(addExercise.waitForExistence(timeout: 10))
        addExercise.tap()

        XCTAssertTrue(app.navigationBars["Leg Day"].waitForExistence(timeout: 10))
        XCTAssertTrue(app.descendants(matching: .any)["firstWorkoutGuide"].waitForExistence(timeout: 5), "no guide strip")
        XCTAssertTrue(app.buttons["Start Workout"].waitForExistence(timeout: 10))
        XCTAssertFalse(workoutTip.waitForExistence(timeout: 3), "a tip shows beside the guide's strip")

        // A new visit to the same screen: still none.
        app.navigationBars["Leg Day"].buttons.element(boundBy: 0).tap()
        app.descendants(matching: .any).matching(NSPredicate(format: "label BEGINSWITH 'Leg Day'")).firstMatch.tapWhenHittable(timeout: 10)
        XCTAssertTrue(app.buttons["Start Workout"].waitForExistence(timeout: 10))
        XCTAssertFalse(workoutTip.waitForExistence(timeout: 3), "a tip shows beside the guide's strip")
    }

    // MARK: - Progress

    func testProgressShowsItsTipOnStrengthAndNoneOnFriends() throws {
        openProgressWithItsTip()
        XCTAssertTrue(app.staticTexts[progressTipMessage].exists, "the tip does not mention Checkpoints")

        let friends = app.segmentedControls["progressSegment"].buttons["Friends"]
        select(friends)
        XCTAssertFalse(progressTip.waitForExistence(timeout: 3), "a tip shows on Friends")
    }

    /// Strength is below this week, the records and bodyweight: Progress
    /// brings it on screen for its tip, which is all on screen above it.
    func testProgressBringsStrengthOnScreenForItsTipAndNotOnceClosed() throws {
        openProgressWithItsTip()

        let screen = app.windows.firstMatch.frame
        let tabBarTop = app.tabBars.firstMatch.frame.minY
        let strength = app.descendants(matching: .any)["progressLink.strength"].frame
        let checkpoints = app.descendants(matching: .any)["progressLink.checkpoints"].frame
        XCTAssertGreaterThan(strength.minY, app.segmentedControls["progressSegment"].frame.maxY, "Strength is not on screen")
        XCTAssertLessThanOrEqual(strength.maxY, tabBarTop, "Strength is not on screen")
        let close = app.buttons["Close"].firstMatch
        for part in [progressTip, app.staticTexts[progressTipMessage], close] {
            XCTAssertTrue(screen.contains(part.frame), "\(part) is cut off")
            XCTAssertLessThanOrEqual(part.frame.maxY, strength.minY, "\(part) is not above Strength")
            XCTAssertFalse(part.frame.intersects(checkpoints), "\(part) covers Checkpoints")
        }
        XCTAssertTrue(close.isHittable, "Close is not reachable")
        close.tap()
        XCTAssertTrue(progressTip.waitForNonExistence(timeout: 5), "Close left the tip")

        // A relaunch that keeps the store: no tip, and Progress stays at its top.
        app.terminate()
        app.launchEnvironment["UI_TEST_KEEP_TIPS"] = "1"
        app.launch()
        selectTab("Progress")
        let thisWeek = app.descendants(matching: .any)["progressThisWeek"]
        XCTAssertTrue(thisWeek.waitForExistence(timeout: 10), "Progress did not open at its top")
        XCTAssertFalse(progressTip.waitForExistence(timeout: 3), "the closed tip came back")
        XCTAssertTrue(thisWeek.isHittable, "Progress scrolled away from its top with no tip to show")
    }

    func testProgresssTipPutAwayStaysAwayWhileScrolling() throws {
        openProgressWithItsTip()

        // A tap away from the tip, not on its Close.
        app.navigationBars.firstMatch.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
        XCTAssertTrue(progressTip.waitForNonExistence(timeout: 5), "a tap outside left the tip")

        app.swipeDown()
        app.swipeDown()
        XCTAssertFalse(progressTip.exists, "the tip came back scrolling up")
        app.swipeUp()
        app.swipeUp()
        XCTAssertTrue(app.descendants(matching: .any)["progressLink.strength"].waitForExistence(timeout: 5))
        XCTAssertFalse(progressTip.waitForExistence(timeout: 3), "the tip came back over Strength")
    }

    // MARK: - Library

    func testLibraryShowsItsTipOnProgressionsAndChoosingItUsesIt() throws {
        app.launch()
        XCTAssertTrue(homeTip.waitForExistence(timeout: 10))
        closeTip()
        XCTAssertTrue(homeTip.waitForNonExistence(timeout: 5))

        selectTab("Library")
        let progressions = app.buttons["subTab.Progressions"]
        XCTAssertTrue(progressions.waitForExistence(timeout: 10))
        XCTAssertTrue(libraryTip.waitForExistence(timeout: 10), "no tip on Library")
        XCTAssertFalse(libraryTip.frame.intersects(progressions.frame), "the tip covers Progressions")

        select(progressions)
        XCTAssertTrue(libraryTip.waitForNonExistence(timeout: 5), "choosing Progressions left the tip")

        // Back on Workouts, then a new visit to Library.
        app.buttons["subTab.Workouts"].tapWhenHittable()
        selectTab("Progress")
        selectTab("Library")
        XCTAssertFalse(libraryTip.waitForExistence(timeout: 3), "a used tip came back")
    }

    // MARK: - Helpers

    private var workoutTip: XCUIElement { app.staticTexts["Start a workout"] }
    private var progressTip: XCUIElement { app.staticTexts["Track your lifts"] }
    private var libraryTip: XCUIElement { app.staticTexts["Workouts and programs"] }
    private let progressTipMessage = "Strength shows each lift's trend, and Checkpoints, in this list, test a lift at a fixed load every few weeks."

    /// Progress on its fixture, Home's tip closed on the way.
    private func openProgressWithItsTip() {
        app.launchArguments += ["--ui-testing-progress"]
        app.launch()
        XCTAssertTrue(homeTip.waitForExistence(timeout: 10))
        closeTip()
        XCTAssertTrue(homeTip.waitForNonExistence(timeout: 5))

        selectTab("Progress")
        let strength = app.descendants(matching: .any)["progressLink.strength"]
        XCTAssertTrue(progressTip.waitForExistence(timeout: 10),
                      "no tip on Progress; Strength is \(strength.exists ? "at \(strength.frame)" : "not in the list")")
    }

    /// An element whose label starts with `name`: a row's label joins its texts.
    private func labelled(_ name: String) -> XCUIElement {
        app.descendants(matching: .any).matching(NSPredicate(format: "label BEGINSWITH %@", name)).firstMatch
    }

    /// Home's This Week row for the stub's Sprint Session, which opens it.
    private func openSprintSession() {
        let row = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Sprint Session'")).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 10), "no Sprint Session row on Home")
        tap(row, until: app.buttons["Start Workout"])
    }

    /// Next on the first two welcome cards, Get Started on the last, then the steps.
    private func reachStarterStep(focus: String) {
        XCTAssertTrue(app.buttons["Next"].waitForExistence(timeout: 5))
        app.buttons["Next"].tap()
        app.buttons["Next"].tap()
        XCTAssertTrue(app.buttons["Get Started"].waitForExistence(timeout: 5))
        app.buttons["Get Started"].tap()
        XCTAssertTrue(app.staticTexts["Units"].waitForExistence(timeout: 5))
        app.buttons["Continue"].tap()
        XCTAssertTrue(app.staticTexts["Experience"].waitForExistence(timeout: 5))
        app.buttons["Continue"].tap()
        XCTAssertTrue(app.buttons[focus].waitForExistence(timeout: 5))
        app.buttons[focus].tap()
        app.buttons["Continue"].tap()
        XCTAssertTrue(app.staticTexts["Starter Program"].waitForExistence(timeout: 5))
    }

    /// Selects Profile first, as a tap may only put a tip's popover away.
    private func openSettings() {
        selectTab("Profile")
        app.openSettings()
    }

    private func scrollUntilHittable(_ element: XCUIElement) {
        app.scrollToRow(element)
        XCTAssertTrue(element.exists && element.isHittable, "\(element) is not in Settings")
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
        select(tab)
    }

    private func isSelected(_ element: XCUIElement, within timeout: TimeInterval) -> Bool {
        let selected = XCTNSPredicateExpectation(predicate: NSPredicate(format: "isSelected == true"), object: element)
        return XCTWaiter().wait(for: [selected], timeout: timeout) == .completed
    }

    /// Taps `control`. While a tip's popover is up the rest of the screen
    /// is not hittable, so the tap goes to its place on screen, which puts
    /// the popover away (or reaches the control).
    private func press(_ control: XCUIElement) {
        XCTAssertTrue(control.waitForExistence(timeout: 10), "\(control) is missing")
        if control.isHittable {
            control.tap()
        } else {
            control.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
        }
    }

    /// Presses `control` until `result` shows: the first press may only put
    /// a tip's popover away.
    private func tap(_ control: XCUIElement, until result: XCUIElement) {
        for _ in 0..<3 where !result.exists {
            press(control)
            _ = result.waitForExistence(timeout: 3)
        }
        XCTAssertTrue(result.waitForExistence(timeout: 10), "\(result) did not show")
    }

    /// Presses `control` until it is selected.
    private func select(_ control: XCUIElement) {
        for _ in 0..<3 where !control.isSelected {
            press(control)
            _ = isSelected(control, within: 2)
        }
        XCTAssertTrue(isSelected(control, within: 5), "\(control) was not selected")
    }

    /// Puts away a dialog that has no Cancel button (shown as a popover)
    /// with a tap away from it.
    private func dismissDialog(showing choice: XCUIElement) {
        let cancel = app.buttons["Cancel"].firstMatch
        if cancel.exists && cancel.isHittable {
            cancel.tap()
        } else {
            app.navigationBars.firstMatch.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
        }
        XCTAssertTrue(choice.waitForNonExistence(timeout: 5), "the dialog stayed")
    }

    private func startStarterStrength() {
        reachStarterStep(focus: "Strength")
        let strength = app.descendants(matching: .any).matching(NSPredicate(format: "label BEGINSWITH 'Starter Strength'")).firstMatch
        XCTAssertTrue(strength.waitForExistence(timeout: 5))
        strength.tap()
        let start = app.navigationBars["Start Program"].buttons["Start"]
        XCTAssertTrue(start.waitForExistence(timeout: 5))
        start.tap()
        XCTAssertTrue(app.tabBars.firstMatch.buttons["Home"].waitForExistence(timeout: 10))
    }
}
