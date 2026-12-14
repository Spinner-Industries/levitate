import XCTest
@testable import Levitate

/// Logged sets read in the order the set input takes them: reps, then "@ weight".
final class SetSummaryTests: XCTestCase {
    func testDescribeMatchesInputOrder() {
        XCTAssertEqual(SetSummary.describe(reps: 8, weight: 135, unit: "lb"), "8 reps @ 135 lb")
        XCTAssertEqual(SetSummary.describe(reps: 5, weight: 62.5, unit: "kg"), "5 reps @ 62.5 kg")
        XCTAssertEqual(SetSummary.describe(reps: 12, weight: nil, unit: "lb"), "12 reps")
        XCTAssertEqual(SetSummary.describe(reps: nil, weight: 135, unit: "lb"), "135 lb")
        XCTAssertEqual(SetSummary.describe(reps: nil, weight: nil, unit: "lb"), "—")
    }

    func testSideMatchesInputOrder() {
        XCTAssertEqual(SetSummary.side(reps: 8, weight: 50, unit: "lb"), "8 @ 50 lb")
        XCTAssertEqual(SetSummary.side(reps: 10, weight: nil, unit: "lb"), "10 reps")
        XCTAssertEqual(SetSummary.side(reps: nil, weight: 50, unit: "lb"), "@ 50 lb")
        XCTAssertEqual(SetSummary.side(reps: nil, weight: nil, unit: "lb"), "—")
    }

    /// An unentered side's weight is logged as 0; it reads like no weight, so a
    /// bodyweight set is "L 12 reps · R 12 reps", not "R 12 @ 0 lb".
    func testSideTreatsZeroWeightAsNone() {
        XCTAssertEqual(SetSummary.side(reps: 12, weight: 0, unit: "lb"), "12 reps")
        XCTAssertEqual(SetSummary.side(reps: nil, weight: 0, unit: "lb"), "—")
    }
}
