import XCTest

/// The tab bar of a fork with an extension tab, from `ExtensionUITestStub`:
/// the tab follows Train, and Library moves from the bar into Profile. Signed
/// in as Ada Admin against `SocialUITestStub`, who has no workouts, so Train
/// offers to browse Library.
final class ExtensionTabUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing", "--ui-testing-extension-tab", "--ui-testing-empty-home",
                               "--ui-testing-social", "--ui-testing-social-user=admin"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
        app.launch()
        XCTAssertTrue(app.tabBars.firstMatch.waitForExistence(timeout: 10))
    }

    override func tearDownWithError() throws {
        app = nil
    }

    func testTheExtensionTabFollowsTrainAndLibraryLeavesTheBar() throws {
        let tabs = app.tabBars.firstMatch.buttons.allElementsBoundByIndex
            .sorted { $0.frame.minX < $1.frame.minX }
            .map(\.label)
        XCTAssertEqual(tabs, ["Home", "Train", "Extension", "Progress", "Profile"])

        app.tabBars.buttons["Extension"].tapWhenHittable()
        XCTAssertTrue(app.navigationBars["Extension"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["Extension tab content"].exists)
    }

    func testLibraryOpensFromProfile() throws {
        app.tabBars.buttons["Profile"].tapWhenHittable()
        XCTAssertTrue(app.navigationBars["Profile"].waitForExistence(timeout: 5))
        let library = app.buttons["libraryLink"]
        app.scrollToRow(library)
        library.tapWhenHittable()
        XCTAssertTrue(app.navigationBars["Library"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["subTab.Workouts"].waitForExistence(timeout: 5))
    }

    /// The second request finds Library already open in Profile, on Progressions.
    func testBrowsingLandsOnTheSubTabAskedFor() throws {
        app.buttons["Browse programs"].tapWhenHittable(timeout: 10)
        assertLibraryOpens(on: "Progressions")

        app.tabBars.buttons["Train"].tapWhenHittable()
        app.buttons["Browse the Library"].tapWhenHittable()
        assertLibraryOpens(on: "Workouts")
    }

    private func assertLibraryOpens(on subTab: String, file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertTrue(app.navigationBars["Library"].waitForExistence(timeout: 5), "Library", file: file, line: line)
        XCTAssertTrue(app.tabBars.buttons["Profile"].isSelected, "Library is not in Profile", file: file, line: line)
        let chip = app.buttons["subTab.\(subTab)"]
        let selected = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in chip.exists && chip.isSelected }, object: nil)
        XCTAssertEqual(XCTWaiter().wait(for: [selected], timeout: 5), .completed, "\(subTab) is not selected", file: file, line: line)
    }
}
