import XCTest
import SwiftUI
@testable import Levitate

/// The rest timer ring (#2263): how much of the ring is left, and when it
/// turns to the warning colour.
final class RestRingTests: XCTestCase {

    func testProgressIsTheFractionOfRestRemaining() {
        XCTAssertEqual(RestRing.progress(remaining: 60, total: 60), 1)
        XCTAssertEqual(RestRing.progress(remaining: 30, total: 60), 0.5)
        XCTAssertEqual(RestRing.progress(remaining: 15, total: 60), 0.25)
        XCTAssertEqual(RestRing.progress(remaining: 0, total: 60), 0)
    }

    func testProgressClampsToTheRing() {
        XCTAssertEqual(RestRing.progress(remaining: 90, total: 60), 1)
        XCTAssertEqual(RestRing.progress(remaining: -3, total: 60), 0)
        XCTAssertEqual(RestRing.progress(remaining: 10, total: 0), 0)
    }

    func testRingTurnsToWarningInTheLastFiveSeconds() {
        for remaining in [60, 30, 6] {
            XCTAssertFalse(RestRing.isWarning(remaining: remaining), "\(remaining)")
            XCTAssertEqual(RestRing.tint(remaining: remaining), Color.Theme.rest, "\(remaining)")
        }
        for remaining in [5, 3, 1, 0] {
            XCTAssertTrue(RestRing.isWarning(remaining: remaining), "\(remaining)")
            XCTAssertEqual(RestRing.tint(remaining: remaining), RestRing.warningColor, "\(remaining)")
        }
        XCTAssertEqual(RestRing.warningColor, Color.Theme.warning)
    }

    /// Reduce Motion drops the tween so the ring steps once per tick.
    func testReduceMotionStepsInsteadOfTweening() {
        XCTAssertNil(RestRing.drainAnimation(reduceMotion: true))
        XCTAssertNotNil(RestRing.drainAnimation(reduceMotion: false))
    }
}
