import XCTest

/// The Science library (epic #1630) against `ScienceUITestStub`'s fixtures:
/// Home's Science section → See all → search → a study's detail.
final class ScienceUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing", "--ui-testing-science"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    /// Any element whose label contains `text`; rows combine their texts.
    private func element(containing text: String) -> XCUIElement {
        app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", text)).firstMatch
    }

    private func scrollTo(_ element: XCUIElement, in scrollView: XCUIElement) {
        for _ in 0..<6 where !element.isHittable {
            scrollView.swipeUp()
        }
    }

    func testHomeSectionSeeAllSearchAndDetail() throws {
        app.launch()
        XCTAssertTrue(app.tabBars.firstMatch.waitForExistence(timeout: 5))
        XCTAssertTrue(app.navigationBars["Home"].exists)

        // Home: the newest studies, title and takeaway, then See all.
        let homeScroll = app.scrollViews.firstMatch
        let seeAll = app.buttons["science-see-all"]
        XCTAssertTrue(seeAll.waitForExistence(timeout: 10))
        scrollTo(seeAll, in: homeScroll)
        XCTAssertTrue(element(containing: "Training closer to failure built slightly more muscle.").exists)
        XCTAssertTrue(element(containing: "Proximity to failure and hypertrophy in trained men").exists)
        seeAll.tap()

        // The library: both studies, the disclaimer, then a search.
        XCTAssertTrue(app.navigationBars["Science"].waitForExistence(timeout: 5))
        XCTAssertTrue(element(containing: "not medical advice").waitForExistence(timeout: 5))
        let failureRow = element(containing: "Training closer to failure")
        let proteinRow = element(containing: "spread protein across meals")
        XCTAssertTrue(failureRow.waitForExistence(timeout: 5))
        XCTAssertTrue(proteinRow.exists)

        let search = app.searchFields["Search studies"]
        if !search.waitForExistence(timeout: 3) {
            app.swipeDown()
        }
        XCTAssertTrue(search.waitForExistence(timeout: 5))
        search.tap()
        search.typeText("protein")
        XCTAssertTrue(failureRow.waitForNonExistence(timeout: 5))
        XCTAssertTrue(proteinRow.exists)
        proteinRow.tap()

        // The detail: takeaway, at a glance, the paper link and the disclaimer.
        XCTAssertTrue(app.staticTexts["Older adults who spread protein across meals tended to keep more muscle."].waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["At a glance"].exists)
        XCTAssertTrue(element(containing: "1,200 adults over 65").exists)
        let detailScroll = app.scrollViews.firstMatch
        let readPaper = app.buttons["Read the paper"]
        scrollTo(readPaper, in: detailScroll)
        XCTAssertTrue(readPaper.exists)
        XCTAssertFalse(app.buttons["Read free version"].exists, "this study has no open-access copy")
        let disclaimer = element(containing: "not medical advice")
        scrollTo(disclaimer, in: detailScroll)
        XCTAssertTrue(disclaimer.exists)
    }

    func testTopicChipFiltersTheLibrary() throws {
        app.launch()
        let seeAll = app.buttons["science-see-all"]
        XCTAssertTrue(seeAll.waitForExistence(timeout: 10))
        scrollTo(seeAll, in: app.scrollViews.firstMatch)
        seeAll.tap()

        XCTAssertTrue(app.navigationBars["Science"].waitForExistence(timeout: 5))
        let failureRow = element(containing: "Training closer to failure")
        XCTAssertTrue(failureRow.waitForExistence(timeout: 5))
        app.buttons["Older adults"].tap()
        XCTAssertTrue(failureRow.waitForNonExistence(timeout: 5))
        XCTAssertTrue(element(containing: "spread protein across meals").exists)
        app.buttons["All topics"].tap()
        XCTAssertTrue(failureRow.waitForExistence(timeout: 5))
    }
}
