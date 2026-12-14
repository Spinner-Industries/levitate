import XCTest

/// The exercise figure harness (#2252): each pose as a 24 and 40 pt icon and
/// as a preview, without catalog data.
final class PoseFigureUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing-pose-figure"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    func testShowsIconsAndPreviewForEachPose() throws {
        app.launch()
        for name in ["Back Squat", "Hip Hinge"] {
            for label in ["\(name) icon, 24 points", "\(name) icon, 40 points", "\(name) figure"] {
                let element = app.descendants(matching: .any).matching(NSPredicate(format: "label == %@", label)).firstMatch
                if !element.exists { app.swipeUp() }
                XCTAssertTrue(element.waitForExistence(timeout: 10), label)
            }
        }
    }

    /// #2711: the preview names its view; a sideways drag of a quarter of its
    /// width turns it a quarter turn, and a double tap returns it to the
    /// default. (XCUITest on iOS can't fire VoiceOver's adjustable action;
    /// PoseTurnTests covers its 45° steps.)
    func testThePreviewTurnsAndDoubleTapResetsIt() throws {
        app.launch()
        let figure = app.descendants(matching: .any).matching(NSPredicate(format: "label == %@", "Back Squat figure")).firstMatch
        XCTAssertTrue(figure.waitForExistence(timeout: 10))
        XCTAssertEqual(figure.value as? String, "side")
        let start = figure.coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.5))
        start.press(forDuration: 0.2, thenDragTo: start.withOffset(CGVector(dx: figure.frame.width / 4, dy: 0)))
        XCTAssertEqual(figure.value as? String, "front")
        figure.doubleTap()
        XCTAssertEqual(figure.value as? String, "side")
    }

    /// #2803: a vertical drag that starts on the figure scrolls the screen
    /// and leaves the figure's view alone.
    func testAVerticalDragOverThePreviewScrollsTheScreen() throws {
        app.launch()
        let figure = app.descendants(matching: .any).matching(NSPredicate(format: "label == %@", "Back Squat figure")).firstMatch
        XCTAssertTrue(figure.waitForExistence(timeout: 10))
        let top = figure.frame.minY
        let start = figure.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.8))
        start.press(forDuration: 0.1, thenDragTo: start.withOffset(CGVector(dx: 0, dy: -150)))
        XCTAssertLessThan(figure.frame.minY, top - 50, "the screen scrolled up")
        XCTAssertEqual(figure.value as? String, "side")
    }

    /// #2806: a quick sideways drag with no hold first turns the figure too;
    /// the List's scroll pan used to take it. The drag starts with no hold
    /// but at `.slow`: on the iOS 26 simulator a synthesized `.fast` drag
    /// still went to the scroll pan.
    func testAQuickSidewaysDragTurnsThePreview() throws {
        app.launch()
        let figure = app.descendants(matching: .any).matching(NSPredicate(format: "label == %@", "Back Squat figure")).firstMatch
        XCTAssertTrue(figure.waitForExistence(timeout: 10))
        XCTAssertEqual(figure.value as? String, "side")
        let start = figure.coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.5))
        start.press(
            forDuration: 0,
            thenDragTo: start.withOffset(CGVector(dx: figure.frame.width / 3, dy: 0)),
            withVelocity: .slow,
            thenHoldForDuration: 0
        )
        XCTAssertNotEqual(figure.value as? String, "side")
    }
}
