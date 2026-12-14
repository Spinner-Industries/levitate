import XCTest
@testable import Levitate

/// In You Lead mode a unilateral timed exercise has a timer per side; the set
/// logs once both sides are timed, each with its own seconds.
final class SideTimedSetTests: XCTestCase {

    func testOneSideAloneDoesNotLog() {
        var timed = SideTimedSet()
        XCTAssertNil(timed.record(30, for: .left, input: ExerciseInput()))
        XCTAssertEqual(timed.left, 30)
        XCTAssertNil(timed.right)
    }

    func testBothSidesLogEachSidesTime() throws {
        var timed = SideTimedSet()
        _ = timed.record(30, for: .left, input: ExerciseInput())
        let set = try XCTUnwrap(timed.record(25, for: .right, input: ExerciseInput()))
        XCTAssertEqual(set.durationSeconds, 30)
        XCTAssertEqual(set.durationRight, 25)
        XCTAssertNil(set.reps)
    }

    func testSidesCanBeTimedRightFirst() throws {
        var timed = SideTimedSet()
        XCTAssertNil(timed.record(20, for: .right, input: ExerciseInput()))
        let set = try XCTUnwrap(timed.record(22, for: .left, input: ExerciseInput()))
        XCTAssertEqual(set.durationSeconds, 22)
        XCTAssertEqual(set.durationRight, 20)
    }

    func testRetimingASideKeepsTheLatestTime() throws {
        var timed = SideTimedSet()
        _ = timed.record(10, for: .left, input: ExerciseInput())
        _ = timed.record(40, for: .left, input: ExerciseInput())
        let set = try XCTUnwrap(timed.record(35, for: .right, input: ExerciseInput()))
        XCTAssertEqual(set.durationSeconds, 40)
        XCTAssertEqual(set.durationRight, 35)
    }

    func testSetCarriesEachSidesRIR() throws {
        var input = ExerciseInput()
        input.rir = 2
        input.rirRight = 1
        var timed = SideTimedSet()
        _ = timed.record(30, for: .left, input: input)
        let set = try XCTUnwrap(timed.record(30, for: .right, input: input))
        XCTAssertEqual(set.rir, 2)
        XCTAssertEqual(set.rirRight, 1)
    }
}
