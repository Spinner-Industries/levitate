import XCTest
import SwiftUI
@testable import Levitate

/// What You Lead and App Leads share: the rest timer's digits and ring, and
/// the Log Set button's wording.
final class SessionComponentsTests: XCTestCase {

    // MARK: - Rest timer

    func testRestDigitsReadAsMinutesAndSeconds() {
        XCTAssertEqual(RestTimer.digits(0), "0:00")
        XCTAssertEqual(RestTimer.digits(5), "0:05")
        XCTAssertEqual(RestTimer.digits(90), "1:30")
        XCTAssertEqual(RestTimer.digits(600), "10:00")
    }

    func testDigitsAreTheRestColourUntilTheSessionIsPaused() {
        XCTAssertEqual(RestTimer.digitColor(isPaused: false), Color.Theme.rest)
        XCTAssertEqual(RestTimer.digitColor(isPaused: true), Color.Theme.warning)
    }

    /// The digits and stroke keep their share of the ring at every size, and
    /// "0:00" fits inside the stroke without shrinking.
    func testDigitsFitInsideTheRingAtEverySize() {
        for size in [RestTimer.paneRingSize, RestTimer.columnRingSize, RestTimer.fullScreenRingSize] {
            // A monospaced digit is about 0.6 of its point size wide.
            let text = RestTimer.digitSize(ring: size) * 0.6 * 4
            // RestRingView pads its content by twice the stroke on each side.
            let inside = size - RestTimer.lineWidth(ring: size) * 4
            XCTAssertLessThanOrEqual(text, inside + 1, "\(size) pt ring")
        }
    }

    func testAFullScreenRestHasTheLargestRing() {
        XCTAssertGreaterThan(RestTimer.fullScreenRingSize, RestTimer.columnRingSize)
        XCTAssertGreaterThan(RestTimer.columnRingSize, RestTimer.paneRingSize)
    }

    // MARK: - Log Set

    func testLogSetWording() {
        XCTAssertEqual(LogSetButton.Kind.set.title, "Log Set")
        XCTAssertEqual(LogSetButton.Kind.time.title, "Log Time")
        XCTAssertEqual(LogSetButton.Kind.stopEarly.title, "Stop Early")
    }

    func testEachKindHasItsOwnIcon() {
        let icons = LogSetButton.Kind.allCases.map(\.systemImage)
        XCTAssertEqual(Set(icons).count, icons.count)
        for icon in icons { XCTAssertNotNil(UIImage(systemName: icon), icon) }
    }
}
