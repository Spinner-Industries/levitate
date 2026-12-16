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

    // MARK: - Countdown length (#54)

    func testLeftTimerCountsTheEditedLeftField() throws {
        var input = ExerciseInput(durationText: "50")
        input.durationRightText = "40"
        let ex = try exercise(duration: 40, laterality: .unilateral)
        XCTAssertEqual(input.countdownSeconds(for: ex, side: .left), 50)
    }

    func testRightTimerCountsTheEditedRightField() throws {
        var input = ExerciseInput(durationText: "40")
        input.durationRightText = "35"
        let ex = try exercise(duration: 40, laterality: .unilateral)
        XCTAssertEqual(input.countdownSeconds(for: ex, side: .right), 35)
    }

    func testOneRowTimerCountsTheEditedField() throws {
        let ex = try exercise(duration: 40, laterality: .bilateral)
        XCTAssertEqual(ExerciseInput(durationText: "55").countdownSeconds(for: ex, side: nil), 55)
    }

    func testFieldWithSpacesStillCounts() throws {
        let ex = try exercise(duration: 40, laterality: .unilateral)
        XCTAssertEqual(ExerciseInput(durationText: " 50 ").countdownSeconds(for: ex, side: .left), 50)
    }

    func testEmptyOrZeroFieldFallsBackToTheTarget() throws {
        let ex = try exercise(duration: 40, laterality: .unilateral)
        XCTAssertEqual(ExerciseInput(durationText: "").countdownSeconds(for: ex, side: .left), 40)
        XCTAssertEqual(ExerciseInput(durationText: "0").countdownSeconds(for: ex, side: .left), 40)
        XCTAssertEqual(ExerciseInput(durationText: "abc").countdownSeconds(for: ex, side: .left), 40)
    }

    func testNoTargetStaysAStopwatchWhateverTheField() throws {
        let ex = try exercise(duration: nil, laterality: .unilateral)
        XCTAssertNil(ExerciseInput(durationText: "50").countdownSeconds(for: ex, side: .left))
    }

    // MARK: - Writing a timed side back (#54 review)

    func testSideStoppedEarlyDoesNotShortenItsNextCountdown() throws {
        let ex = try exercise(duration: 40, laterality: .unilateral)
        var input = ExerciseInput(durationText: "40")
        input.durationRightText = "40"
        input.recordTimedSide(.left, seconds: 15, endedEarly: true, for: ex)
        XCTAssertEqual(input.durationText, "40")
        XCTAssertEqual(input.countdownSeconds(for: ex, side: .left), 40)
    }

    func testSideStoppedEarlyKeepsAnEditedLength() throws {
        let ex = try exercise(duration: 40, laterality: .unilateral)
        var input = ExerciseInput(durationText: "50")
        input.recordTimedSide(.left, seconds: 15, endedEarly: true, for: ex)
        XCTAssertEqual(input.countdownSeconds(for: ex, side: .left), 50)
    }

    func testSideRunToTimeFillsItsField() throws {
        let ex = try exercise(duration: 40, laterality: .unilateral)
        var input = ExerciseInput(durationText: "50")
        input.durationRightText = "40"
        input.recordTimedSide(.right, seconds: 45, endedEarly: false, for: ex)
        XCTAssertEqual(input.durationRightText, "45")
        XCTAssertEqual(input.durationText, "50")
    }

    func testStopwatchSideFillsItsField() throws {
        let ex = try exercise(duration: nil, laterality: .unilateral)
        var input = ExerciseInput()
        input.recordTimedSide(.left, seconds: 22, endedEarly: true, for: ex)
        XCTAssertEqual(input.durationText, "22")
    }

    // MARK: - Fixtures

    private func exercise(duration: Int?, laterality: Laterality) throws -> WorkoutExercise {
        let json = #"""
        {"id": "we-1", "workout_id": "workout-1", "movement_id": null, "movement_name": "Side Plank",
         "exercise_name": "Side Plank", "exercise_type": "timer", "section": "main", "section_id": null,
         "sort_order": 0, "suggested_sets": 3, "suggested_duration": \#(duration.map(String.init) ?? "null"),
         "rest_duration": null, "has_photo": false,
         "laterality": "\#(laterality.rawValue)", "is_bilateral": \#(laterality.isBilateral)}
        """#
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(json.utf8))
    }
}
