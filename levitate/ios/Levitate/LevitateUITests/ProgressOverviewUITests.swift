import XCTest

/// The Progress tab's overview. --ui-testing-progress serves a fixture
/// with every section filled; --ui-testing-empty-progress a new account's.
final class ProgressOverviewUITests: XCTestCase {
    var app: XCUIApplication!

    private let links: [(id: String, title: String)] = [
        ("progressLink.strength", "Strength"),
        ("progressLink.records", "Records & Badges"),
        ("progressLink.reports", "Reports"),
        ("progressLink.checkpoints", "Checkpoints"),
        ("progressLink.bodyweight", "Bodyweight"),
    ]

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    func testEachLinkOpensItsScreen() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-progress"]
        app.launch()
        openProgress()

        for link in links {
            let row = app.buttons[link.id]
            scrollUntilHittable(row)
            XCTAssertTrue(row.isHittable, "\(link.title) isn't reachable")
            row.tap()
            XCTAssertTrue(app.navigationBars[link.title].waitForExistence(timeout: 5), "\(link.title) didn't open")
            app.navigationBars[link.title].buttons["Progress"].tap()
            XCTAssertTrue(app.navigationBars["Progress"].waitForExistence(timeout: 5))
        }
    }

    func testOverviewShowsThisWeekRecordsAndBodyweight() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-progress"]
        app.launch()
        openProgress()

        let thisWeek = app.descendants(matching: .any)["progressThisWeek"]
        XCTAssertTrue(thisWeek.waitForExistence(timeout: 5))
        XCTAssertTrue(thisWeek.label.contains("Sessions"))
        XCTAssertTrue(thisWeek.label.contains("Volume"))
        XCTAssertTrue(app.descendants(matching: .any)["Weekly volume"].exists)

        let squat = app.staticTexts["Back Squat"]
        scrollUntilHittable(squat)
        XCTAssertTrue(squat.exists)

        let bodyweight = app.descendants(matching: .any)["progressBodyweight"]
        scrollUntilHittable(bodyweight)
        XCTAssertTrue(bodyweight.label.contains("181 lb"))
        XCTAssertTrue(bodyweight.label.contains("−3 lb"))
    }

    /// The bar keeps its large-title height even when something covers the
    /// title, so this looks at the pixels: a title behind the segment control's
    /// material is a faint blur, with far less contrast than text.
    func testTheLargeTitleIsDrawnAboveTheSegmentControl() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-progress"]
        app.launch()
        openProgress()
        XCTAssertTrue(app.descendants(matching: .any)["progressThisWeek"].firstMatch.waitForExistence(timeout: 5))

        // The bar's leading half, below its row of buttons.
        let bar = app.navigationBars["Progress"].frame
        let buttonRowHeight: CGFloat = 50
        XCTAssertGreaterThan(bar.height, 80, "the title is not large")
        let title = CGRect(x: bar.minX, y: bar.minY + buttonRowHeight,
                           width: bar.width / 2, height: bar.height - buttonRowHeight)

        let deadline = Date().addingTimeInterval(5)
        var screenshot = app.screenshot()
        while try contrast(of: screenshot, in: title) < 0.6, Date() < deadline {
            screenshot = app.screenshot()
        }
        let attachment = XCTAttachment(screenshot: screenshot)
        attachment.name = "Progress large title"
        add(attachment)
        XCTAssertGreaterThanOrEqual(try contrast(of: screenshot, in: title), 0.6, "the large title is covered")
    }

    /// WCAG 1.1.1: the volume chart is one summarised element, not
    /// one Swift Charts element per range of bars.
    func testVolumeChartIsOneSummarisedElement() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-progress"]
        app.launch()
        openProgress()

        let chart = app.descendants(matching: .any)["progressVolumeChart"]
        XCTAssertTrue(chart.waitForExistence(timeout: 5))
        XCTAssertEqual(chart.label, "Weekly volume")
        let value = try XCTUnwrap(chart.value as? String)
        XCTAssertTrue(value.contains("weeks, highest"), "Unexpected value: \(value)")
        XCTAssertEqual(chart.descendants(matching: .any).count, 0)

        // Swift Charts' per-range elements carry a label ("Oct 11 … to Oct 25 …");
        // unlabelled layout containers in the same area aren't announced.
        let frame = chart.frame
        let inside = app.descendants(matching: .any).allElementsBoundByIndex.filter {
            $0.identifier != "progressVolumeChart" && !$0.label.isEmpty && frame.contains($0.frame)
        }
        XCTAssertTrue(inside.isEmpty, "Chart exposes extra elements: \(inside.map(\.label))")
    }

    func testANewAccountGetsTheEmptyStateAndTheLinks() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-empty-progress"]
        app.launch()
        openProgress()

        XCTAssertTrue(app.staticTexts["Your Progress Starts Here"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.descendants(matching: .any)["progressThisWeek"].exists)
        XCTAssertTrue(app.buttons["progressEmptyLibrary"].exists)
        for link in links {
            XCTAssertTrue(app.buttons[link.id].exists, "\(link.title) is missing from the empty overview")
        }

        app.buttons["progressEmptyTrain"].tap()
        XCTAssertTrue(app.navigationBars["Train"].waitForExistence(timeout: 5))
    }

    func testBrowseProgramsFromTheEmptyStateOpensTheLibrary() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-empty-progress"]
        app.launch()
        openProgress()

        let browse = app.buttons["progressEmptyLibrary"]
        XCTAssertTrue(browse.waitForExistence(timeout: 5))
        browse.tap()
        XCTAssertTrue(app.navigationBars["Library"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["subTab.Progressions"].isSelected)
    }

    /// Goals and Injuries stay in Profile; the progress screens moved out.
    /// The free tier is the --ui-testing flavour with a profile, and Profile's
    /// sections only render once there is one.
    func testProfileKeepsInjuriesButNotTheProgressScreens() throws {
        app.launchArguments = ["--ui-testing", "--ui-testing-free-tier"]
        app.launch()

        let tabBar = app.tabBars.firstMatch
        XCTAssertTrue(tabBar.waitForExistence(timeout: 5))
        tabBar.buttons["Profile"].tap()
        XCTAssertTrue(app.navigationBars["Profile"].waitForExistence(timeout: 5))

        let injuries = app.buttons["Injuries"]
        for _ in 0..<4 where !injuries.exists {
            app.swipeUp()
        }
        XCTAssertTrue(injuries.exists, "Injuries is missing from Profile")
        for title in ["Records & Badges", "Reports", "Checkpoints", "Bodyweight"] {
            XCTAssertFalse(app.buttons[title].exists, "\(title) is still in Profile")
        }
    }

    private func openProgress() {
        let tabBar = app.tabBars.firstMatch
        XCTAssertTrue(tabBar.waitForExistence(timeout: 5))
        tabBar.buttons["Progress"].tap()
        XCTAssertTrue(app.navigationBars["Progress"].waitForExistence(timeout: 5))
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

    private func scrollUntilHittable(_ element: XCUIElement) {
        for _ in 0..<6 where !(element.exists && element.isHittable) {
            app.swipeUp()
        }
    }
}
