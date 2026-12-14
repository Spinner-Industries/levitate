import XCTest

/// Section Settings' How it runs (ADR 062, #2665), on Edit Workout with
/// `--ui-testing-section-settings`: two sections, Main and Finisher, saved
/// locally as the API would answer.
final class SectionSettingsUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing-section-settings"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
        app.launch()
    }

    override func tearDownWithError() throws {
        app = nil
    }

    /// A section's row; its chip reads as part of the row's label.
    private func row(_ section: String) -> XCUIElement {
        app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", section)).firstMatch
    }

    private func openSettings(for section: String) {
        XCTAssertTrue(row(section).waitForExistence(timeout: 5))
        row(section).tap()
        XCTAssertTrue(app.navigationBars["Section Settings"].waitForExistence(timeout: 5))
    }

    func testGuidedIsSavedAndShownOnReopen() throws {
        XCTAssertTrue(row("Finisher").waitForExistence(timeout: 5))
        XCTAssertFalse(row("Finisher").label.contains("Guided"))

        openSettings(for: "Finisher")
        let athletesChoice = app.buttons["Athlete's choice"]
        XCTAssertTrue(athletesChoice.waitForExistence(timeout: 3))
        XCTAssertTrue(athletesChoice.isSelected)
        app.buttons["Guided"].tap()
        app.navigationBars["Section Settings"].buttons["Save"].tap()
        XCTAssertTrue(app.navigationBars["Section Settings"].waitForNonExistence(timeout: 5))

        let guidedRow = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Finisher' AND label CONTAINS 'Guided'")).firstMatch
        XCTAssertTrue(guidedRow.waitForExistence(timeout: 3))
        XCTAssertFalse(row("Main").label.contains("Guided"))

        openSettings(for: "Finisher")
        XCTAssertTrue(app.buttons["Guided"].waitForExistence(timeout: 3))
        XCTAssertTrue(app.buttons["Guided"].isSelected)
        XCTAssertFalse(app.buttons["Athlete's choice"].isSelected)
    }
}
