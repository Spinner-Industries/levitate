import XCTest

/// The Movement Catalog sheet's filter chips (#2430): they sat behind the
/// sheet's navigation bar, so the Muscle chip existed but couldn't be tapped.
final class MovementCatalogUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing-movement-catalog"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    func testMuscleChipSitsBelowTheNavigationBarAndFilters() throws {
        app.launch()

        let navBar = app.navigationBars["Movement Catalog"]
        XCTAssertTrue(navBar.waitForExistence(timeout: 10))
        XCTAssertTrue(app.staticTexts["Bench Press"].waitForExistence(timeout: 10))

        let push = app.buttons["Push"]
        XCTAssertTrue(push.isHittable)
        XCTAssertGreaterThanOrEqual(push.frame.minY, navBar.frame.maxY)
        let chipRowY = push.frame.midY

        // Muscle is the row's last chip, past the right edge until scrolled to.
        let muscle = app.buttons["Muscle"]
        XCTAssertTrue(muscle.exists)
        scrollChipsUntilOnScreen(muscle, rowY: chipRowY)
        XCTAssertTrue(muscle.isHittable)
        XCTAssertGreaterThanOrEqual(muscle.frame.minY, navBar.frame.maxY)

        muscle.tap()
        let hamstring = app.buttons["Hamstring"].firstMatch
        XCTAssertTrue(hamstring.waitForExistence(timeout: 5))
        hamstring.tap()

        let clear = app.buttons["Clear Hamstring filter"]
        XCTAssertTrue(clear.waitForExistence(timeout: 5))
        scrollChipsUntilOnScreen(clear, rowY: chipRowY)
        XCTAssertTrue(clear.isHittable)
        XCTAssertTrue(app.staticTexts["Hip Hinge (Conventional)"].exists)
        XCTAssertFalse(app.staticTexts["Bench Press"].exists)

        clear.tap()
        XCTAssertTrue(app.buttons["Muscle"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["Bench Press"].exists)
    }

    /// Drags the chip row left. An element off screen has no hit point, so
    /// `isHittable` throws on it rather than returning false.
    private func scrollChipsUntilOnScreen(_ element: XCUIElement, rowY: CGFloat) {
        let window = app.windows.firstMatch.frame
        let origin = app.coordinate(withNormalizedOffset: .zero)
        let start = origin.withOffset(CGVector(dx: window.maxX - 40, dy: rowY))
        let end = origin.withOffset(CGVector(dx: window.minX + 40, dy: rowY))
        for _ in 0..<4 where !window.contains(element.frame) {
            start.press(forDuration: 0.1, thenDragTo: end)
        }
    }
}
