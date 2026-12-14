import XCTest

/// A new account's Home (#2363): nothing scheduled and nothing queued points
/// to the Library's programs and to a new workout. Boots the full tab bar
/// with --ui-testing-empty-home, which serves Home an empty week.
final class EmptyHomeUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing", "--ui-testing-empty-home"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
        app.launch()
    }

    override func tearDownWithError() throws {
        app = nil
    }

    func testEmptyHomeOffersBothWaysInAndFreeForm() throws {
        XCTAssertTrue(app.buttons["Browse programs"].waitForExistence(timeout: 10))
        XCTAssertTrue(app.buttons["Create a workout"].exists)
        XCTAssertTrue(app.buttons["Start Free Form"].exists)
    }

    func testBrowseProgramsOpensLibraryProgressions() throws {
        let browse = app.buttons["Browse programs"]
        XCTAssertTrue(browse.waitForExistence(timeout: 10))
        browse.tap()

        XCTAssertTrue(app.navigationBars["Library"].waitForExistence(timeout: 5))
        let progressions = app.buttons["subTab.Progressions"]
        XCTAssertTrue(progressions.waitForExistence(timeout: 5))
        XCTAssertTrue(progressions.isSelected)
    }

    func testCreateAWorkoutOpensNewWorkoutInTrain() throws {
        let create = app.buttons["Create a workout"]
        XCTAssertTrue(create.waitForExistence(timeout: 10))
        create.tap()

        XCTAssertTrue(app.navigationBars["New Workout"].waitForExistence(timeout: 5))
        app.navigationBars["New Workout"].buttons["Cancel"].tap()
        XCTAssertTrue(app.navigationBars["Train"].waitForExistence(timeout: 5))
    }
}
