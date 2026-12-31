import XCTest

/// The five tab roots open with a large title, which collapses to the inline
/// one as the tab scrolls.
final class TabTitleUITests: XCTestCase {
    var app: XCUIApplication!

    /// Between an inline navigation bar's height and a large-title one's.
    private let largeBarHeight: CGFloat = 80

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing", "--ui-testing-progress"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
        app.launch()
    }

    override func tearDownWithError() throws {
        app = nil
    }

    func testEachTabOpensWithALargeTitle() throws {
        for tab in ["Home", "Train", "Progress", "Library", "Profile"] {
            XCTAssertGreaterThan(open(tab).frame.height, largeBarHeight, "\(tab)'s title is not large")
        }
    }

    /// The bar can make room for a large title that something then covers, so
    /// this looks at the pixels. Train and Progress show a list from a fixture,
    /// as a signed-in user sees them.
    func testTheLargeTitleIsNotCovered() throws {
        app.terminate()
        app.launchArguments += ["--ui-testing-social", "--ui-testing-social-user=basic"]
        app.launch()

        let train = open("Train")
        XCTAssertTrue(app.staticTexts["Bea's Leg Day"].waitForExistence(timeout: 5))
        try assertLargeTitleIsDrawn(in: train, "Train")

        let progress = open("Progress")
        XCTAssertTrue(app.descendants(matching: .any)["progressThisWeek"].firstMatch.waitForExistence(timeout: 5))
        try assertLargeTitleIsDrawn(in: progress, "Progress")

        try assertLargeTitleIsDrawn(in: open("Library"), "Library")
    }

    /// On Progress, whose fixture is longer than the screen.
    func testTheTitleCollapsesOnScroll() throws {
        let bar = open("Progress")
        XCTAssertTrue(app.descendants(matching: .any)["progressThisWeek"].firstMatch.waitForExistence(timeout: 5))
        XCTAssertGreaterThan(bar.frame.height, largeBarHeight)
        app.swipeUp()
        XCTAssertLessThan(bar.frame.height, largeBarHeight, "the title stayed large")
    }

    private func open(_ tab: String) -> XCUIElement {
        let button = app.tabBars.firstMatch.buttons[tab]
        XCTAssertTrue(button.waitForExistence(timeout: 10))
        button.tap()
        let bar = app.navigationBars[tab]
        XCTAssertTrue(bar.waitForExistence(timeout: 5))
        return bar
    }

    /// Fails unless the leading half of the bar, below its row of buttons,
    /// holds both text and background. A title behind a bar's material is a
    /// faint blur, with far less contrast.
    private func assertLargeTitleIsDrawn(in bar: XCUIElement, _ tab: String,
                                         file: StaticString = #filePath, line: UInt = #line) throws {
        XCTAssertGreaterThan(bar.frame.height, largeBarHeight, "\(tab)'s title is not large", file: file, line: line)
        let frame = bar.frame
        let buttonRowHeight: CGFloat = 50
        let band = CGRect(x: frame.minX, y: frame.minY + buttonRowHeight,
                          width: frame.width / 2, height: min(frame.height - buttonRowHeight, 50))
        let deadline = Date().addingTimeInterval(5)
        var screenshot = app.screenshot()
        var contrast = try self.contrast(of: screenshot, in: band)
        while contrast < 0.6, Date() < deadline {
            screenshot = app.screenshot()
            contrast = try self.contrast(of: screenshot, in: band)
        }
        let attachment = XCTAttachment(screenshot: screenshot)
        attachment.name = "\(tab) large title"
        add(attachment)
        XCTAssertGreaterThanOrEqual(contrast, 0.6, "\(tab)'s large title is covered", file: file, line: line)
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
