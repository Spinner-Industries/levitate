import XCTest

/// #158: the exercise editor's Alternatives section, as VoiceOver and the QA
/// simulator driver reach it: each control is its own labelled element, at
/// the default and the largest text size.
final class ExerciseAlternativesUITests: XCTestCase {
    var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchEnvironment["UIAnimationDurationScale"] = "0"
        app.launchArguments = ["--ui-testing-exercise-alternatives"]
    }

    override func tearDownWithError() throws {
        app = nil
    }

    func testAlternativesAreListedInOrderByNameWithEquipment() throws {
        app.launch()
        scrollToAlternatives()
        let names = app.staticTexts.matching(identifier: "alternative-name")
        XCTAssertEqual(names.count, 2)
        XCTAssertEqual(names.element(boundBy: 0).label, "Bench Press (Dumbbell)")
        XCTAssertEqual(names.element(boundBy: 1).label, "Floor Press")
    }

    func testEachNoteIsLabelledByItsAlternative() throws {
        app.launch()
        scrollToAlternatives()
        // A vertical-axis field can surface as a text view, so by label alone.
        let note = labelled("Note for Bench Press (Dumbbell)")
        XCTAssertTrue(note.exists)
        XCTAssertEqual(note.value as? String, "Neutral grip")
        XCTAssertTrue(labelled("Note for Floor Press").exists)
    }

    func testAnUnlinkedAlternativeSaysSoAndOffersAReplacement() throws {
        app.launch()
        scrollToAlternatives()
        XCTAssertTrue(app.staticTexts["Not linked to an exercise"].exists)
        let replace = app.buttons["alternative-replace"]
        XCTAssertTrue(replace.exists)
        XCTAssertEqual(replace.label, "Replace Floor Press with an exercise")
        XCTAssertEqual(app.buttons.matching(identifier: "alternative-replace").count, 1, "the linked one has none")
    }

    func testAddAlternativeIsReachableAtTheLargestTextSize() throws {
        app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        app.launch()
        scrollToAlternatives()
        let add = app.buttons["add-alternative"]
        XCTAssertTrue(add.isHittable)
        XCTAssertEqual(add.label, "Add Alternative")
    }

    private func labelled(_ label: String) -> XCUIElement {
        app.descendants(matching: .any).matching(NSPredicate(
            format: "label == %@ AND elementType != %@",
            label, NSNumber(value: XCUIElement.ElementType.cell.rawValue))).firstMatch
    }

    /// The section sits below the exercise's own settings, and a Form lists
    /// only the rows on screen: scrolls until Add Alternative, the section's
    /// last row, is hittable, with the rows above it on screen.
    private func scrollToAlternatives() {
        XCTAssertTrue(app.navigationBars["Edit Exercise"].waitForExistence(timeout: 10))
        let add = app.buttons["add-alternative"]
        for _ in 0..<20 where !(add.exists && add.isHittable) {
            app.swipeUp()
        }
        XCTAssertTrue(add.isHittable, "Add Alternative never scrolled into view")
    }
}
