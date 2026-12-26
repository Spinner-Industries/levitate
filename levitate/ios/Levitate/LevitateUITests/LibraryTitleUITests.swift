import XCTest

/// What Library draws above its Workouts list. A covered title or chip keeps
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
        let bar = app.navigationBars["Library"].frame
        XCTAssertGreaterThan(bar.height, 80, "the title is not large")
        // The leading half of the bar, between its row of buttons and the search field.
        let title = CGRect(x: bar.minX, y: bar.minY + 50, width: bar.width / 2, height: 44)
        try assertTextIsDrawn(in: title, "Library's large title")
    }

    func testSportChipsAreDrawnUnderTheSubTabs() throws {
        XCTAssertTrue(app.buttons["Cycling"].waitForExistence(timeout: 5))
        let all = app.buttons["All"].firstMatch
        XCTAssertTrue(all.isHittable, "the chips can't be reached")
        XCTAssertGreaterThanOrEqual(all.frame.minY, app.buttons["subTab.Workouts"].frame.maxY,
                                    "the chips are behind the sub-tab bar")
        try assertTextIsDrawn(in: all.frame, "the All chip")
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
