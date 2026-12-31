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

    func testDistanceHasNoTrailingZero() {
        XCTAssertEqual(SetSummary.distance(10, unit: "m"), "10 m")
        XCTAssertEqual(SetSummary.distance(2.5, unit: "km"), "2.5 km")
        XCTAssertEqual(SetSummary.distance(nil, unit: "m"), "—")
    }

    /// A distance is not rounded to a weight's one decimal.
    func testDistanceKeepsItsDecimals() {
        XCTAssertEqual(SetSummary.distance(1.25, unit: "km"), "1.25 km")
    }

    func testDistanceShowsEachSide() {
        XCTAssertEqual(SetSummary.distance(40, right: 37.5, unit: "m"), "L 40 m · R 37.5 m")
        XCTAssertEqual(SetSummary.distance(nil, right: 40, unit: "m"), "L — · R 40 m")
    }
}
