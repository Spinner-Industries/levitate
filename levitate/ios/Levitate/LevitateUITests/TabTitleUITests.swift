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
}
