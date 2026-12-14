import XCTest

/// The movement muscle diagram's accessibility (#1865): VoiceOver reads it as
/// one labelled element, not one "Not selected" button per body region.
final class MuscleDiagramUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["--ui-testing-muscle-diagram"]
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
    }

    override func tearDownWithError() throws {
        app = nil
    }

    func testDiagramIsOneLabelledElement() throws {
        app.launch()
        let label = "Muscle diagram. Primary: Biceps Femoris, Gluteus Maximus. Secondary: Adductor Magnus, Erector Spinae"
        let diagram = app.descendants(matching: .any).matching(NSPredicate(format: "label == %@", label)).firstMatch
        XCTAssertTrue(diagram.waitForExistence(timeout: 10))

        // No descendant-count check on `diagram`: in a List, the row's cell can
        // carry the same label as the element inside it, so `firstMatch` may be
        // the cell, whose one descendant is the diagram itself.
        // MuscleMap's per-region elements: a button per muscle, valued "Not selected".
        let regionElements = app.descendants(matching: .any)
            .matching(NSPredicate(format: "value == %@ OR value == %@", "Not selected", "Selected"))
        XCTAssertEqual(regionElements.count, 0)
        XCTAssertFalse(app.buttons["Gluteal"].exists)
        XCTAssertFalse(app.buttons["Hamstring"].exists)
    }
}
