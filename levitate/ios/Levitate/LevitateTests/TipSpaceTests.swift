import XCTest
import SwiftUI
@testable import Levitate

/// Whether Home has to scroll for its tip: only when the This Week header and
/// the tip under it are not both wholly on screen.
@MainActor
final class TipSpaceTests: XCTestCase {
    /// An iPhone 13's Home between its navigation bar and tab bar.
    private let viewport = CGRect(x: 0, y: 97, width: 390, height: 664)

    private func space(tipY: CGFloat, height: CGFloat = 160) -> TipSpace {
        TipSpace(viewport: viewport, tip: CGRect(x: 16, y: tipY, width: 358, height: height))
    }

    func testATipWhollyOnScreenLeavesHomeWhereItIs() {
        XCTAssertEqual(space(tipY: 400).placement, .stay)
        XCTAssertEqual(space(tipY: 601).placement, .stay, "right above the tab bar")
        XCTAssertEqual(space(tipY: 97).placement, .stay, "right under the navigation bar")
    }

    func testATipBehindTheTabBarScrollsToTheMiddle() {
        XCTAssertEqual(space(tipY: 602).placement, .scroll(to: .center), "its last line is cut off")
        XCTAssertEqual(space(tipY: 730).placement, .scroll(to: .center), "only the header shows")
        XCTAssertEqual(space(tipY: 1100).placement, .scroll(to: .center), "below the screen")
    }

    func testATipScrolledOffTheTopScrollsBack() {
        XCTAssertEqual(space(tipY: 60).placement, .scroll(to: .center), "the header is behind the navigation bar")
        XCTAssertEqual(space(tipY: -300).placement, .scroll(to: .center))
    }

    func testATipTallerThanTheScreenScrollsItsHeaderToTheTop() {
        XCTAssertEqual(space(tipY: 97, height: 664).placement, .stay, "exactly the screen")
        XCTAssertEqual(space(tipY: 320, height: 664).placement, .scroll(to: .center))
        XCTAssertEqual(space(tipY: 320, height: 665).placement, .scroll(to: .top))
    }

    func testHomeDoesNotScrollWhileTheUserDoes() {
        for tipY: CGFloat in [400, 1100] {
            var tipSpace = space(tipY: tipY)
            tipSpace.isUserScrolling = true
            XCTAssertNil(tipSpace.placement, "tip at \(tipY)")
            tipSpace.isUserScrolling = false
            XCTAssertNotNil(tipSpace.placement, "tip at \(tipY)")
        }
    }

    func testHomeDoesNotScrollBeforeTheTipIsMeasured() {
        XCTAssertNil(TipSpace().placement)
        XCTAssertNil(TipSpace(viewport: viewport).placement, "the week has not loaded")
        XCTAssertNil(TipSpace(tip: CGRect(x: 16, y: 400, width: 358, height: 160)).placement)
    }
}
