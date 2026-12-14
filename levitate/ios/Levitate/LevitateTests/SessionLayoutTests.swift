import SwiftUI
import XCTest
@testable import Levitate

/// When Workout Mode and App Leads go side by side, and which row Workout
/// Mode's right column shows (#2360).
final class SessionLayoutTests: XCTestCase {

    // MARK: - Side by side

    func testPortraitPhoneStaysStacked() {
        XCTAssertFalse(SessionLayout.isSideBySide(horizontal: .compact, vertical: .regular, typeSize: .large))
    }

    func testLandscapePhoneGoesSideBySide() {
        XCTAssertTrue(SessionLayout.isSideBySide(horizontal: .compact, vertical: .compact, typeSize: .large))
        // Larger phones report a regular width in landscape.
        XCTAssertTrue(SessionLayout.isSideBySide(horizontal: .regular, vertical: .compact, typeSize: .large))
    }

    func testRegularWidthGoesSideBySide() {
        XCTAssertTrue(SessionLayout.isSideBySide(horizontal: .regular, vertical: .regular, typeSize: .large))
    }

    func testAccessibilitySizesStayStacked() {
        XCTAssertFalse(SessionLayout.isSideBySide(horizontal: .compact, vertical: .compact,
                                                  typeSize: .accessibility1))
        XCTAssertFalse(SessionLayout.isSideBySide(horizontal: .regular, vertical: .regular,
                                                  typeSize: .accessibility5))
    }

    func testUnknownSizeClassesStayStacked() {
        XCTAssertFalse(SessionLayout.isSideBySide(horizontal: nil, vertical: nil, typeSize: .large))
    }

    // MARK: - Stacked controls

    func testControlsStayInARowUpToTheLargestStandardSize() {
        for size in [DynamicTypeSize.xSmall, .large, .xxxLarge] {
            XCTAssertFalse(SessionLayout.stacksControls(typeSize: size), "\(size)")
        }
    }

    func testControlsStackAtAccessibilitySizes() {
        for size in [DynamicTypeSize.accessibility1, .accessibility3, .accessibility5] {
            XCTAssertTrue(SessionLayout.stacksControls(typeSize: size), "\(size)")
        }
    }

    // MARK: - Active row

    private let rows = ["card-a", "ss-b", "card-c"]

    func testShowsTheCurrentRowByDefault() {
        XCTAssertEqual(SessionLayout.activeRowID(selected: nil, current: "ss-b", rowIDs: rows), "ss-b")
    }

    func testAPickedRowWinsOverTheCurrentOne() {
        XCTAssertEqual(SessionLayout.activeRowID(selected: "card-c", current: "card-a", rowIDs: rows), "card-c")
    }

    func testARemovedPickFallsBackToTheCurrentRow() {
        XCTAssertEqual(SessionLayout.activeRowID(selected: "card-gone", current: "card-a", rowIDs: rows), "card-a")
    }

    /// Everything finished, or a free-form session: the last row, where the
    /// latest work happened.
    func testNoCurrentRowShowsTheLastRow() {
        XCTAssertEqual(SessionLayout.activeRowID(selected: nil, current: nil, rowIDs: rows), "card-c")
    }

    func testNoRowsHasNoActiveRow() {
        XCTAssertNil(SessionLayout.activeRowID(selected: nil, current: nil, rowIDs: []))
    }
}
