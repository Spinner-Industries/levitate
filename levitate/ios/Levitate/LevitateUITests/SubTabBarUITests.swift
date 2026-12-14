import XCTest

/// The shared SubTabBar (#2372) on every tab that has sub-tabs: tapping one
/// selects it and only it, and at the largest accessibility size the bar stays
/// one scrolling row pinned under the navigation bar.
final class SubTabBarUITests: XCTestCase {
    var app: XCUIApplication!

    private let trainTabs = ["Workouts", "Progressions", "Upcoming", "History", "Exercises", "Movements"]
    private let libraryTabs = ["Workouts", "Progressions", "Coaches"]

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    func testTrainSelection() throws {
        app.launch()
        open("Train")
        XCTAssertTrue(subTab("Workouts").isSelected)
        assertEachSelects(trainTabs)
    }

    func testLibrarySelection() throws {
        app.launch()
        open("Library")
        XCTAssertTrue(subTab("Workouts").isSelected)
        assertEachSelects(libraryTabs)
    }

    func testLabelsAreTheTabNames() throws {
        app.launch()
        open("Train")
        for name in trainTabs {
            XCTAssertEqual(subTab(name).label, name)
        }
    }

    /// Exercises and Movements sit under the sub-tab bar, not at the top of
    /// Train's stack, so their search field has to be pinned open (#2900).
    func testTrainExercisesAndMovementsShowSearchField() throws {
        app.launch()
        open("Train")
        let bar = app.scrollViews["subTabBar"]
        let fields = ["Exercises": "Search exercises", "Movements": "Search movements"]
        // In order, as a person would scroll the bar: a tab far off its end
        // has no hit point to reveal it by.
        for name in trainTabs {
            let tab = subTab(name)
            reveal(tab, in: bar)
            tab.tap()
            if let field = fields[name] {
                XCTAssertTrue(app.searchFields[field].waitForExistence(timeout: 5), "\(name) has no search field")
            }
        }
    }

    func testAccessibilitySizeKeepsOneStickyRow() throws {
        app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        app.launch()
        open("Train")

        let bar = app.scrollViews["subTabBar"]
        XCTAssertTrue(bar.waitForExistence(timeout: 5))
        let window = app.windows.firstMatch.frame
        let navBar = app.navigationBars["Train"].frame
        // Measured on the tabs, not the scroll view: a scroll view at the top
        // of the safe area extends its frame up under the navigation bar.
        let first = subTab(trainTabs[0])
        // Under the navigation bar, and short enough to leave the content room.
        XCTAssertGreaterThanOrEqual(first.frame.minY, navBar.maxY - 1)
        XCTAssertLessThan(first.frame.maxY - navBar.maxY, window.height / 4)

        for name in trainTabs {
            let tab = subTab(name)
            reveal(tab, in: bar)
            XCTAssertTrue(tab.isHittable, "\(name) can't be reached")
            // One row: a tab never wraps below the first. Measured against the
            // first tab now, not before the loop: Exercises and Movements show
            // their search drawer, which moves the whole bar down (#2902).
            XCTAssertEqual(tab.frame.midY, first.frame.midY, accuracy: 1, "\(name) left the row")
            XCTAssertGreaterThanOrEqual(tab.frame.minY, app.navigationBars["Train"].frame.maxY - 1, "\(name) is under the navigation bar")
            XCTAssertGreaterThanOrEqual(tab.frame.height, 44, "\(name) is under the minimum tap target")
            tab.tap()
            XCTAssertTrue(subTab(name).isSelected)
        }

        // Scrolling the content leaves the bar where it was.
        let selected = subTab(trainTabs[trainTabs.count - 1])
        let tabTop = selected.frame.minY
        app.swipeUp()
        XCTAssertEqual(selected.frame.minY, tabTop, accuracy: 1)
    }

    private func open(_ tab: String) {
        let tabBar = app.tabBars.firstMatch
        XCTAssertTrue(tabBar.waitForExistence(timeout: 5))
        tabBar.buttons[tab].tap()
        XCTAssertTrue(app.navigationBars[tab].waitForExistence(timeout: 5))
        XCTAssertTrue(app.scrollViews["subTabBar"].waitForExistence(timeout: 5))
    }

    private func subTab(_ name: String) -> XCUIElement {
        app.buttons["subTab.\(name)"]
    }

    private func assertEachSelects(_ names: [String]) {
        let bar = app.scrollViews["subTabBar"]
        for name in names {
            let tab = subTab(name)
            reveal(tab, in: bar)
            tab.tap()
            XCTAssertTrue(subTab(name).isSelected, "\(name) isn't selected after a tap")
            for other in names where other != name {
                XCTAssertFalse(subTab(other).isSelected, "\(other) is still selected with \(name)")
            }
        }
    }

    /// Swipes the bar until the tab is on screen, left first, then back right.
    private func reveal(_ tab: XCUIElement, in bar: XCUIElement) {
        XCTAssertTrue(tab.waitForExistence(timeout: 5))
        for _ in 0..<5 where !tab.isHittable { bar.swipeLeft() }
        for _ in 0..<5 where !tab.isHittable { bar.swipeRight() }
    }
}
