import XCTest

/// What Library draws above its sub-tabs' lists. A covered title or chip keeps
/// its frame and its place in the accessibility tree, so these look at the
/// pixels.
final class LibraryTitleUITests: XCTestCase {
    var app: XCUIApplication!

    /// Text on its background is well above this; text behind a bar's material
    /// is a faint blur, well below it.
    private let textContrast = 0.6

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing", "--ui-testing-library"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
        app.launch()

        let library = app.tabBars.firstMatch.buttons["Library"]
        XCTAssertTrue(library.waitForExistence(timeout: 10))
        library.tap()
        let row = app.descendants(matching: .any)
            .matching(NSPredicate(format: "label CONTAINS %@", "Test Workout")).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 5), "no workouts in Library")
    }

    override func tearDownWithError() throws {
        app = nil
    }

    func testWorkoutsOpensWithItsLargeTitleUncovered() throws {
        try assertLargeTitleIsDrawn(above: "Search workouts", on: "Workouts")
    }

    /// Changing sub-tab, or leaving Library and coming back, keeps the title
    /// and the sub-tab's search field (#293).
    func testEachSubTabKeepsTheLargeTitleAndItsSearchField() throws {
        app.buttons["subTab.Progressions"].tap()
        let row = app.descendants(matching: .any)
            .matching(NSPredicate(format: "label CONTAINS %@", "Test Progression")).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 5), "no progressions in Library")
        try assertLargeTitleIsDrawn(above: "Search progressions", on: "Progressions")

        app.tabBars.firstMatch.buttons["Home"].tap()
        XCTAssertTrue(app.navigationBars["Library"].waitForNonExistence(timeout: 5))
        app.tabBars.firstMatch.buttons["Library"].tap()
        XCTAssertTrue(app.buttons["subTab.Progressions"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["subTab.Progressions"].isSelected)
        try assertLargeTitleIsDrawn(above: "Search progressions", on: "Progressions, reopened")

        // Coaches has no search field, and no rows here: its fetch fails.
        app.buttons["subTab.Coaches"].tap()
        XCTAssertTrue(app.searchFields["Search progressions"].waitForNonExistence(timeout: 5))
        try assertLargeTitleIsDrawn(on: "Coaches")

        app.buttons["subTab.Workouts"].tap()
        try assertLargeTitleIsDrawn(above: "Search workouts", on: "Workouts, reopened")
    }

    func testSearchFiltersProgressions() throws {
        app.buttons["subTab.Progressions"].tap()
        let row = app.descendants(matching: .any)
            .matching(NSPredicate(format: "label CONTAINS %@", "Test Progression")).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 5), "no progressions in Library")

        let search = app.searchFields["Search progressions"]
        XCTAssertTrue(search.waitForExistence(timeout: 5))
        search.tap()
        search.typeText("zzqx")
        XCTAssertTrue(app.staticTexts["No results for \"zzqx\"."].waitForExistence(timeout: 5))
        XCTAssertTrue(row.waitForNonExistence(timeout: 5))
        try assertLargeTitleIsDrawn(above: "Search progressions", on: "Progressions with no results")

        search.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: 4))
        XCTAssertTrue(row.waitForExistence(timeout: 5))
    }

    func testSportChipsAreDrawnUnderTheSubTabs() throws {
        XCTAssertTrue(app.buttons["Cycling"].waitForExistence(timeout: 5))
        let all = app.buttons["All"].firstMatch
        XCTAssertTrue(all.isHittable, "the chips can't be reached")
        XCTAssertGreaterThanOrEqual(all.frame.minY, app.buttons["subTab.Workouts"].frame.maxY,
                                    "the chips are behind the sub-tab bar")
        try assertTextIsDrawn(in: all.frame, "the All chip")
    }

    private func assertLargeTitleIsDrawn(above field: String? = nil, on subTab: String,
                                         file: StaticString = #filePath, line: UInt = #line) throws {
        let navigationBar = app.navigationBars["Library"]
        XCTAssertTrue(navigationBar.waitForExistence(timeout: 5), "\(subTab) has no navigation bar", file: file, line: line)
        let bar = navigationBar.frame
        XCTAssertGreaterThan(bar.height, 80, "\(subTab)'s title is not large", file: file, line: line)
        // The leading half of the bar, below its row of buttons.
        let title = CGRect(x: bar.minX, y: bar.minY + 50, width: bar.width / 2, height: min(bar.height - 50, 44))
        try assertTextIsDrawn(in: title, "\(subTab)'s large title", file: file, line: line)
        guard let field else { return }
        let search = app.searchFields[field]
        XCTAssertTrue(search.waitForExistence(timeout: 5), "\(subTab) has no search field", file: file, line: line)
        XCTAssertTrue(search.isHittable, "\(subTab)'s search field can't be reached", file: file, line: line)
        XCTAssertGreaterThanOrEqual(search.frame.minY, title.maxY - 1, "\(subTab)'s search field is over the title",
                                    file: file, line: line)
    }

    private func assertTextIsDrawn(in rect: CGRect, _ name: String,
                                   file: StaticString = #filePath, line: UInt = #line) throws {
        let deadline = Date().addingTimeInterval(5)
        var screenshot = app.screenshot()
        var contrast = try self.contrast(of: screenshot, in: rect)
        while contrast < textContrast, Date() < deadline {
            screenshot = app.screenshot()
            contrast = try self.contrast(of: screenshot, in: rect)
        }
        let attachment = XCTAttachment(screenshot: screenshot)
        attachment.name = name
        add(attachment)
        XCTAssertGreaterThanOrEqual(contrast, textContrast, "\(name) is not drawn", file: file, line: line)
    }

    /// The difference between the lightest and darkest pixel, from 0 to 1.
    private func contrast(of screenshot: XCUIScreenshot, in rect: CGRect) throws -> Double {
        let image = try XCTUnwrap(screenshot.image.cgImage)
        let scale = CGFloat(image.width) / app.frame.width
        let pixels = CGRect(x: rect.minX * scale, y: rect.minY * scale,
                            width: rect.width * scale, height: rect.height * scale).integral
        let cropped = try XCTUnwrap(image.cropping(to: pixels))
        let width = cropped.width, height = cropped.height
        var data = [UInt8](repeating: 0, count: width * height)
        try data.withUnsafeMutableBytes { buffer in
            let context = try XCTUnwrap(CGContext(data: buffer.baseAddress, width: width, height: height,
                                                  bitsPerComponent: 8, bytesPerRow: width,
                                                  space: CGColorSpaceCreateDeviceGray(),
                                                  bitmapInfo: CGImageAlphaInfo.none.rawValue))
            context.draw(cropped, in: CGRect(x: 0, y: 0, width: width, height: height))
        }
        let lightest = try XCTUnwrap(data.max()), darkest = try XCTUnwrap(data.min())
        return Double(lightest - darkest) / 255
    }
}
