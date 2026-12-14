import XCTest

/// Performance tests using `measure(metrics:)` to track memory and CPU usage
/// across key user workflows. These tests are excluded from smoke PR runs
/// (they run 5+ app-launch iterations each) and run on the nightly schedule
/// and when manually triggered with `full_suite=true`.
///
/// On the first run for a given Xcode Cloud pool (no recorded baseline),
/// `measure{}` always passes and records the result. On subsequent runs it
/// compares against the committed baseline in `LevitateUITests.xcbaseline`.
final class LevitatePerformanceTests: XCTestCase {

    // MAINTENANCE: every test method in this class must appear in this set.
    // Missing entries skip the smoke-run guard and add 5+ app launches to every PR.
    private static let performanceTests: Set<String> = [
        "testMarketplaceLoadMemoryAndCPU",
        "testWorkoutModeSessionMemoryAndCPU",
        "testExerciseListScrollMemoryAndCPU",
        "testWorkoutHistoryScrollMemoryAndCPU",
    ]

    var app: XCUIApplication!

    override func setUpWithError() throws {
        try skipIfSmokeRun(slowTests: Self.performanceTests)
        continueAfterFailure = false
        app = XCUIApplication()
    }

    override func tearDownWithError() throws {
        app = nil
    }

    // MARK: - Workout History Scroll

    func testWorkoutHistoryScrollMemoryAndCPU() {
        app.launchArguments = ["--ui-testing-profile-history"]
        measure(metrics: [XCTMemoryMetric(application: app), XCTCPUMetric(application: app)]) {
            app.launch()
            let list = app.collectionViews.firstMatch
            XCTAssertTrue(list.waitForExistence(timeout: 10))
            list.swipeUp()
            list.swipeDown()
            app.terminate()
        }
    }

    // MARK: - Exercise List Scroll

    func testExerciseListScrollMemoryAndCPU() {
        app.launchArguments = ["--ui-testing-exercise-list"]
        measure(metrics: [XCTMemoryMetric(application: app), XCTCPUMetric(application: app)]) {
            app.launch()
            let list = app.collectionViews.firstMatch
            XCTAssertTrue(list.waitForExistence(timeout: 10))
            list.swipeUp()
            list.swipeUp()
            list.swipeDown()
            app.terminate()
        }
    }

    // MARK: - Workout Session

    func testWorkoutModeSessionMemoryAndCPU() {
        app.launchArguments = ["--ui-testing-you-lead"]
        measure(metrics: [XCTMemoryMetric(application: app), XCTCPUMetric(application: app)]) {
            app.launch()
            XCTAssertTrue(app.staticTexts["Push-Up"].waitForExistence(timeout: 10))
            app.buttons["Cancel"].tap()
            XCTAssertTrue(app.buttons["End Without Saving"].waitForExistence(timeout: 5))
            app.buttons["End Without Saving"].tap()
            app.terminate()
        }
    }

    // MARK: - Marketplace Load

    func testMarketplaceLoadMemoryAndCPU() {
        app.launchArguments = ["--ui-testing"]
        measure(metrics: [XCTMemoryMetric(application: app), XCTCPUMetric(application: app)]) {
            app.launch()
            let tabBar = app.tabBars.firstMatch
            XCTAssertTrue(tabBar.waitForExistence(timeout: 10))
            tabBar.buttons["Library"].tap()
            XCTAssertTrue(app.scrollViews["subTabBar"].waitForExistence(timeout: 10))
            app.terminate()
        }
    }
}
