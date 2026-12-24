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
        let names = app.staticTexts.matching(identifier: "alternative-name")
        XCTAssertTrue(names.firstMatch.waitForExistence(timeout: 10))
        XCTAssertEqual(names.count, 2)
        XCTAssertEqual(names.element(boundBy: 0).label, "Bench Press (Dumbbell)")
        XCTAssertEqual(names.element(boundBy: 1).label, "Floor Press")
    }

    func testEachNoteIsLabelledByItsAlternative() throws {
        app.launch()
        // A vertical-axis field can surface as a text view, so by label alone.
        let note = labelled("Note for Bench Press (Dumbbell)")
        XCTAssertTrue(note.waitForExistence(timeout: 10))
        XCTAssertEqual(note.value as? String, "Neutral grip")
        XCTAssertTrue(labelled("Note for Floor Press").exists)
    }

    func testAnUnlinkedAlternativeSaysSoAndOffersAReplacement() throws {
        app.launch()
        XCTAssertTrue(app.staticTexts["Not linked to an exercise"].waitForExistence(timeout: 10))
        let replace = app.buttons["alternative-replace"]
        XCTAssertTrue(replace.exists)
        XCTAssertEqual(replace.label, "Replace Floor Press with an exercise")
        XCTAssertEqual(app.buttons.matching(identifier: "alternative-replace").count, 1, "the linked one has none")
    }

    func testAddAlternativeIsReachableAtTheLargestTextSize() throws {
        app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        app.launch()
        XCTAssertTrue(app.staticTexts.matching(identifier: "alternative-name").firstMatch.waitForExistence(timeout: 10))
        let add = app.buttons["add-alternative"]
        scrollUntilHittable(add)
        XCTAssertTrue(add.isHittable)
        XCTAssertEqual(add.label, "Add Alternative")
    }

    private func labelled(_ label: String) -> XCUIElement {
        app.descendants(matching: .any).matching(NSPredicate(
            format: "label == %@ AND elementType != %@",
            label, NSNumber(value: XCUIElement.ElementType.cell.rawValue))).firstMatch
    }

    private func scrollUntilHittable(_ element: XCUIElement) {
        for _ in 0..<8 where !(element.exists && element.isHittable) {
            app.swipeUp()
        }
    }
}
