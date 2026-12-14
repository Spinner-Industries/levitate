import XCTest
@testable import Levitate

/// The curated movement icon (#2265): stored strings, and the fallback for
/// names saved before the picker.
final class MovementIconTests: XCTestCase {

    func testEquipmentAndPatternValuesParse() {
        XCTAssertEqual(MovementIcon("equipment:barbell"), .equipment("barbell"))
        XCTAssertEqual(MovementIcon("pattern:hinge"), .pattern("hinge"))
        XCTAssertEqual(MovementIcon("figure.run"), .symbol("figure.run"))
    }

    func testStoredValueRoundTrips() {
        for group in MovementIcon.pickerGroups {
            for value in group.values {
                XCTAssertEqual(MovementIcon(value).stored, value, value)
            }
        }
    }

    func testThePickerOffersEveryEquipmentSVGAndPattern() {
        XCTAssertEqual(MovementIcon.equipmentNames.count, 9)
        for key in ["hinge", "squat", "lunge", "carry", "rotation", "core", "isolation",
                    "horizontal_push", "horizontal_pull", "vertical_push", "vertical_pull"] {
            XCTAssertNotNil(MovementIcon.patternPoses[key], key)
        }
        XCTAssertEqual(MovementIcon.pickerGroups.map(\.title), ["Equipment", "Patterns", "Symbols"])
    }

    func testThePickerOffersTheFullPublishedPatternSet() {
        // #3375: the ~50 generic pattern templates are public, not a stub.
        XCTAssertGreaterThanOrEqual(MovementIcon.patternPoses.count, 50)
        let patterns = MovementIcon.pickerGroups.first { $0.title == "Patterns" }?.values ?? []
        XCTAssertEqual(patterns.count, MovementIcon.patternPoses.count)
    }

    // MARK: - Fallback

    func testAnOldSymbolNameStaysASymbol() {
        XCTAssertEqual(MovementIcon("figure.strengthtraining.functional"), .symbol("figure.strengthtraining.functional"))
        XCTAssertEqual(MovementIcon.resolvedSymbol("figure.strengthtraining.functional"), "figure.strengthtraining.functional")
        XCTAssertFalse(MovementIcon("figure.walk").overridesPose)
    }

    func testUnknownNamesFallBackToTheDefaultSymbol() {
        XCTAssertEqual(MovementIcon("pattern:not_a_pattern"), .symbol("pattern:not_a_pattern"))
        XCTAssertEqual(MovementIcon("equipment:anvil"), .symbol("equipment:anvil"))
        XCTAssertEqual(MovementIcon.resolvedSymbol("pattern:not_a_pattern"), MovementIcon.defaultSymbol)
        XCTAssertEqual(MovementIcon.resolvedSymbol("not.a.symbol"), MovementIcon.defaultSymbol)
        XCTAssertEqual(MovementIcon.resolvedSymbol(""), MovementIcon.defaultSymbol)
    }

    func testPickedEquipmentAndPatternIconsOverrideTheFigure() {
        XCTAssertTrue(MovementIcon("pattern:squat").overridesPose)
        XCTAssertTrue(MovementIcon("equipment:kettlebell").overridesPose)
    }

    func testAccessibilityLabels() {
        XCTAssertEqual(MovementIcon("pattern:horizontal_push").accessibilityLabel, "Horizontal Push pattern")
        XCTAssertEqual(MovementIcon("equipment:ez_bar").accessibilityLabel, "Ez Bar")
    }
}
