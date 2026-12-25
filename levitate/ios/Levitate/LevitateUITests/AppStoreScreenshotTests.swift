import XCTest

/// Captures the App Store screenshot set. Not a test of the app: it walks the
/// Staging build, signed in as the seeded fictional account, and writes one PNG
/// per screen. `levitate/scripts/app-store-screenshots.sh` seeds the account,
/// mints the session and runs this; see `docs/app-store/screenshots.md`.
///
/// Each screen is its own step: one that fails is reported, the app is
/// relaunched, and the steps after it still run, so one broken screen does
/// not cost the rest of the set.
///
/// It skips unless the script's environment is present, so the ordinary UI
/// test runs never start it.
final class AppStoreScreenshotTests: XCTestCase {
    /// Fixed ids from `cmd/seed-staging-screenshots`
    /// (`internal/seed/staging_screenshot_social.go`).
    private static let postWithComments = "12090000-0000-0000-0006-000000000004"
    private static let togetherSession = "12090000-0000-0000-0008-000000000001"

    private struct StepFailure: Error, CustomStringConvertible {
        let description: String
    }

    private var app: XCUIApplication!
    private var outputDirectory: URL!

    override func setUpWithError() throws {
        let environment = ProcessInfo.processInfo.environment
        guard let token = environment["LEVITATE_QA_TOKEN"], !token.isEmpty,
              let directory = environment["SCREENSHOT_DIR"], !directory.isEmpty else {
            throw XCTSkip("run through levitate/scripts/app-store-screenshots.sh")
        }
        continueAfterFailure = true
        outputDirectory = URL(fileURLWithPath: directory)
        app = XCUIApplication()
        // -showBugButton NO hides the ladybug through the argument domain,
        // without touching the stored preference.
        app.launchArguments = ["-qaToken", token, "-appStoreScreenshots", "-showBugButton", "NO"]
    }

    func testCaptureScreenshots() throws {
        app.launch()
        passFirstRunScreens()

        // Home: today's workout, the week ahead, the lobby invite and the
        // Friends card.
        step("01-home") {
            try require(labeled("Foundation A"), "Home never showed the seeded workout: is staging seeded?", timeout: 30)
            _ = app.descendants(matching: .any)["homeFriendsCard"].waitForExistence(timeout: 10)
            capture("01-home")
        }

        // The together lobby, joined from Home's invite: Maya hosting, Jordan in.
        step("04-together-lobby") {
            openTab("Home")
            let join = app.buttons["togetherJoinInvite-\(Self.togetherSession)"]
            try require(join, "no together invite on Home: is staging seeded, and within four hours?")
            join.tap()
            try require(app.descendants(matching: .any)["togetherCode"], "the lobby didn't open", timeout: 20)
            _ = app.descendants(matching: .any)["togetherWaiting"].waitForExistence(timeout: 5)
            capture("04-together-lobby")
            app.buttons["togetherLeave"].tap()
            try requireGone(app.buttons["togetherLeave"], "the lobby didn't close")
        }

        // Train: the workouts list.
        step("10-train") {
            openTab("Train")
            try require(labeled("Foundation A"), "no Foundation A on Train")
            capture("10-train")
        }

        // Routine detail with the muscle map, then Workout Mode with one set
        // logged and the rest timer running, then the exercise figure.
        step("06-routine-muscle-map") {
            try openRoutine()
            capture("06-routine-muscle-map")
        }
        step("05-workout-logging") {
            try openRoutine()
            app.buttons["Start Workout"].firstMatch.tap()
            tapIfPresent(app.buttons["You Lead (Default)"], timeout: 5)
            tapIfPresent(app.buttons["Skip"], timeout: 5) // Quick Check-In
            let logSet = app.buttons["logSetButton"].firstMatch
            try require(logSet, "Workout Mode didn't open")
            let weight = app.textFields["weightField"].firstMatch
            try require(weight, "no weight field")
            weight.tap()
            weight.typeText("20")
            tapIfPresent(app.buttons["keyboardDone"], timeout: 3)
            tapIfPresent(app.buttons["2"], timeout: 3) // reps in reserve
            logSet.tap()
            tapIfPresent(app.buttons["Not Now"], timeout: 4) // rest notification prompt
            try require(app.descendants(matching: .any)["restSecondsRemaining"].firstMatch, "the rest timer didn't start")
            capture("05-workout-logging")
        }
        step("07-exercise-figure") {
            let actions = app.buttons["Exercise actions"].firstMatch
            try require(actions, "no ellipsis menu on the workout card")
            actions.tap()
            let figure = app.buttons["Show Pose"].firstMatch
            try require(figure, "no exercise figure in the workout card's menu")
            figure.tap()
            let done = app.buttons["Done"].firstMatch
            try require(done, "the figure sheet didn't open")
            capture("07-exercise-figure")
            done.tap()
            try requireGone(done, "the figure sheet didn't close")

            // Leave the workout without saving the made-up set, and wait for
            // Workout Mode to be gone: a tab tapped while it is still
            // closing lands on the cover, not the tab bar.
            let logSet = app.buttons["logSetButton"].firstMatch
            app.buttons["Cancel"].firstMatch.tap()
            let end = app.buttons["End Without Saving"].firstMatch
            try require(end, "no End Without Saving")
            end.tap()
            try requireGone(logSet, "Workout Mode didn't close")
        }

        // Progress, on You.
        step("08-progress") {
            openTab("Progress")
            try require(app.navigationBars["Progress"], "the Progress tab didn't open")
            tapIfPresent(segment("You"), timeout: 3)
            let thisWeek = app.descendants(matching: .any).matching(NSPredicate(
                format: "identifier == 'progressThisWeek' OR label BEGINSWITH 'Sessions'")).firstMatch
            try require(thisWeek, "Progress didn't load", timeout: 30)
            capture("08-progress")
        }

        // Progress → Friends: the weekly board over the feed. The script
        // waits out the board's five-minute server cache before this runs.
        step("02-friends") {
            openTab("Progress")
            let friends = segment("Friends")
            try require(friends, "no Friends segment on Progress")
            friends.tap()
            try require(app.descendants(matching: .any)["friendsFeed"], "the feed didn't load", timeout: 30)
            try require(app.descendants(matching: .any)["boardRow-2"], "the weekly board has fewer than two people", timeout: 20)
            try require(app.descendants(matching: .any)["postCaption-\(Self.postWithComments)"], "the seeded post isn't in the feed")
            capture("02-friends")
        }

        // The post with its comments.
        step("03-post-comments") {
            let comments = app.buttons["commentCount-\(Self.postWithComments)"]
            try require(comments, "the seeded post isn't in the feed")
            comments.tap()
            try require(app.navigationBars["Post"], "the post didn't open")
            let comment = app.descendants(matching: .any)
                .matching(NSPredicate(format: "identifier BEGINSWITH 'comment-'")).firstMatch
            try require(comment, "the post's comments didn't load")
            capture("03-post-comments")
            tapIfPresent(app.navigationBars["Post"].buttons["Progress"], timeout: 2)
        }

        // History.
        step("09-history") {
            openTab("Train")
            tapIfPresent(app.navigationBars.buttons["Train"], timeout: 3) // back out of the routine
            let history = app.buttons["History"].firstMatch
            try require(history, "no History button on Train")
            history.tap()
            try require(labeled("Reports"), "History didn't open")
            capture("09-history")
        }
    }

    /// Runs one screen. A failure is reported with what the screen held,
    /// then the app is relaunched so the next step starts clean.
    private func step(_ name: String, _ body: () throws -> Void) {
        do {
            try body()
        } catch {
            XCTFail("\(name): \(error)\n\(app.debugDescription)")
            app.terminate()
            app.launch()
            passFirstRunScreens()
            _ = labeled("Foundation A").waitForExistence(timeout: 30)
        }
    }

    /// Terms and onboarding appear only when the seeded account was reset.
    private func passFirstRunScreens() {
        tapIfPresent(app.buttons["Accept"], timeout: 8)
        if app.descendants(matching: .any)["onboardingWelcomeCards"].waitForExistence(timeout: 3) {
            app.buttons["Skip"].tap()
        }
    }

    /// Taps a tab, and again if the first tap didn't select it: a tap while a
    /// sheet or cover is still animating away is lost.
    private func openTab(_ name: String) {
        let tab = app.tabBars.buttons[name].firstMatch
        guard tab.waitForExistence(timeout: 15) else { return }
        for _ in 0..<3 {
            tab.tap()
            if tab.waitForSelection(timeout: 3) { return }
        }
    }

    /// Progress's You / Friends control, the only segmented one there.
    private func segment(_ title: String) -> XCUIElement {
        app.segmentedControls.buttons[title].firstMatch
    }

    /// Foundation A's routine screen, opened from Train unless already on it.
    private func openRoutine() throws {
        let start = app.buttons["Start Workout"].firstMatch
        if start.waitForExistence(timeout: 2) { return }
        openTab("Train")
        let workout = labeled("Foundation A")
        try require(workout, "no Foundation A on Train")
        workout.tap()
        try require(start, "the routine didn't open")
    }

    /// The first element whose label starts with `text`, whatever its type:
    /// SwiftUI folds a row's text into its button, so the type isn't stable.
    private func labeled(_ text: String) -> XCUIElement {
        app.descendants(matching: .any)
            .matching(NSPredicate(format: "label BEGINSWITH %@", text)).firstMatch
    }

    private func require(_ element: XCUIElement, _ message: String, timeout: TimeInterval = 15) throws {
        if !element.waitForExistence(timeout: timeout) {
            throw StepFailure(description: message)
        }
    }

    private func requireGone(_ element: XCUIElement, _ message: String, timeout: TimeInterval = 10) throws {
        if !element.waitForNonExistence(timeout: timeout) {
            throw StepFailure(description: message)
        }
    }

    private func tapIfPresent(_ element: XCUIElement, timeout: TimeInterval) {
        let first = element.firstMatch
        if first.waitForExistence(timeout: timeout), first.isHittable { first.tap() }
    }

    /// Lets loading and transitions settle, then writes the whole screen.
    private func capture(_ name: String) {
        Thread.sleep(forTimeInterval: 2)
        let file = outputDirectory.appendingPathComponent("\(name).png")
        do {
            try XCUIScreen.main.screenshot().pngRepresentation.write(to: file)
        } catch {
            XCTFail("couldn't write \(file.path): \(error)")
        }
    }
}

private extension XCUIElement {
    func waitForSelection(timeout: TimeInterval) -> Bool {
        let expectation = XCTNSPredicateExpectation(predicate: NSPredicate(format: "isSelected == true"), object: self)
        return XCTWaiter().wait(for: [expectation], timeout: timeout) == .completed
    }
}
