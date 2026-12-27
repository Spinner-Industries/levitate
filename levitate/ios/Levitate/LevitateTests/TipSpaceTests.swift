import XCTest
import SwiftUI
@testable import Levitate

/// Where Home's tip finds room under the This Week header: as the header
/// stands, or once Home has scrolled to it.
@MainActor
final class TipSpaceTests: XCTestCase {
    /// An iPhone 13's Home between its navigation bar and tab bar.
    private let viewport = CGRect(x: 0, y: 97, width: 390, height: 664)

    private func space(headerY: CGFloat, hasScrolled: Bool = false, userScrolled: Bool = false) -> TipSpace {
        TipSpace(viewport: viewport, header: CGRect(x: 16, y: headerY, width: 358, height: 24),
                 hasScrolled: hasScrolled, userScrolled: userScrolled)
    }

    func testAHeaderWithRoomUnderItShowsTheTipWhereItIs() {
        XCTAssertEqual(space(headerY: 400).placement(room: 160), .show)
        XCTAssertEqual(space(headerY: 577).placement(room: 160), .show, "exactly enough room")
        XCTAssertEqual(space(headerY: 97).placement(room: 160), .show, "right under the navigation bar")
    }

    func testAHeaderAtTheBottomEdgeScrollsToTheMiddleFirst() {
        XCTAssertEqual(space(headerY: 578).placement(room: 160), .scroll(to: .center))
        XCTAssertEqual(space(headerY: 730).placement(room: 160), .scroll(to: .center), "just above the tab bar")
        XCTAssertEqual(space(headerY: 1100).placement(room: 160), .scroll(to: .center), "below the screen")
    }

    func testAHeaderScrolledOffTheTopScrollsBackFirst() {
        XCTAssertEqual(space(headerY: -200).placement(room: 160), .scroll(to: .center))
    }

    func testATipTallerThanHalfTheScreenScrollsTheHeaderToTheTop() {
        XCTAssertEqual(space(headerY: 320).placement(room: 520), .scroll(to: .top))
    }

    func testHomeScrollsOnlyOnce() {
        XCTAssertEqual(space(headerY: 730, hasScrolled: true).placement(room: 160), .show)
        XCTAssertEqual(space(headerY: 97, hasScrolled: true).placement(room: 900), .show, "a tip taller than the screen still shows")
    }

    /// The header can still be measured where it was before Home scrolled to it.
    func testAHeaderNotMeasuredAgainAfterHomesScrollStillShowsTheTip() {
        var tipSpace = space(headerY: 1100)
        XCTAssertEqual(tipSpace.placement(room: 160), .scroll(to: .center))
        tipSpace.hasScrolled = true
        XCTAssertEqual(tipSpace.placement(room: 160), .show)
    }

    func testAHeaderTheUserScrolledAwayHoldsTheTipBack() {
        XCTAssertNil(space(headerY: -200, hasScrolled: true, userScrolled: true).placement(room: 160), "above the screen")
        XCTAssertNil(space(headerY: 1100, hasScrolled: true, userScrolled: true).placement(room: 160), "below the screen")
    }

    func testAHeaderTheUserLeftOnScreenShowsTheTip() {
        XCTAssertEqual(space(headerY: 300, hasScrolled: true, userScrolled: true).placement(room: 160), .show)
    }

    /// A tip whose popover never came up is placed again from new measurements.
    func testMeasuringAgainWaitsForBothMeasurements() {
        var tipSpace = space(headerY: 400)
        tipSpace.measureAgain()
        XCTAssertNil(tipSpace.placement(room: 160))
        tipSpace.viewport = viewport
        XCTAssertNil(tipSpace.placement(room: 160), "the header is yet to be measured")
        tipSpace.header = space(headerY: 400).header
        XCTAssertEqual(tipSpace.placement(room: 160), .show)
    }

    func testMeasuringAgainNeverScrollsHomeASecondTime() {
        var tipSpace = space(headerY: 417, hasScrolled: true)
        tipSpace.measureAgain()
        tipSpace.viewport = viewport
        tipSpace.header = space(headerY: 730).header
        XCTAssertEqual(tipSpace.placement(room: 160), .show)
    }

    func testMeasuringAgainStillWaitsForAHeaderTheUserScrolledAway() {
        var tipSpace = space(headerY: 417, hasScrolled: true, userScrolled: true)
        tipSpace.measureAgain()
        tipSpace.viewport = viewport
        tipSpace.header = space(headerY: 1100).header
        XCTAssertNil(tipSpace.placement(room: 160))
    }

    func testNothingIsPlacedBeforeTheHeaderIsMeasured() {
        XCTAssertNil(TipSpace().placement(room: 160))
        XCTAssertNil(TipSpace(viewport: viewport).placement(room: 160), "the week has not loaded")
    }
}
