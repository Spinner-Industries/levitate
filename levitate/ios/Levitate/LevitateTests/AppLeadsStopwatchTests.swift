import XCTest
@testable import Levitate

/// A timed exercise with no target time gets a stopwatch instead of a
/// countdown, and stopping it logs the time counted (#2388).
final class AppLeadsStopwatchTests: XCTestCase {

    // MARK: - Timed vs. timed with a target

    func testTimerAndCardioAreTimed() throws {
        XCTAssertTrue(try exercise(type: "timer", duration: nil).isTimed)
        XCTAssertTrue(try exercise(type: "cardio", duration: nil).isTimed)
        XCTAssertFalse(try exercise(type: "set", duration: nil).isTimed)
        XCTAssertFalse(try exercise(type: "distance", duration: 30).isTimed)
    }

    func testTargetIsTheSuggestedDuration() throws {
        XCTAssertEqual(try exercise(type: "timer", duration: 45).timedTarget, 45)
        XCTAssertEqual(try exercise(type: "cardio", duration: 600).timedTarget, 600)
    }

    func testNoTargetWhenDurationIsMissingOrZero() throws {
        XCTAssertNil(try exercise(type: "timer", duration: nil).timedTarget)
        XCTAssertNil(try exercise(type: "timer", duration: 0).timedTarget)
        XCTAssertNil(try exercise(type: "cardio", duration: nil).timedTarget)
    }

    func testUntimedExerciseHasNoTargetEvenWithADuration() throws {
        XCTAssertNil(try exercise(type: "set", duration: 30).timedTarget)
    }

    // MARK: - Elapsed time

    func testStopwatchLogsTheTimeCounted() {
        XCTAssertEqual(GuidedTimedSet.elapsed(target: nil, remaining: 0, counted: 73), 73)
    }

    func testStopwatchStoppedAtOnceLogsOneSecond() {
        XCTAssertEqual(GuidedTimedSet.elapsed(target: nil, remaining: 0, counted: 0), 1)
    }

    func testCountdownStillLogsTheTimeRun() {
        XCTAssertEqual(GuidedTimedSet.elapsed(target: 45, remaining: 15, counted: 0), 30)
        XCTAssertEqual(GuidedTimedSet.elapsed(target: 45, remaining: 45, counted: 0), 1)
    }

    func testCountdownIgnoresTheStopwatchCount() {
        XCTAssertEqual(GuidedTimedSet.elapsed(target: 45, remaining: 5, counted: 999), 40)
    }

    // MARK: - Log Time

    func testLogTimeEntersTheStopwatchCount() {
        XCTAssertEqual(GuidedTimedSet.durationText(counted: 83), "83")
    }

    func testLogTimeTappedAtOnceEntersOneSecond() {
        XCTAssertEqual(GuidedTimedSet.durationText(counted: 0), "1")
    }

    func testATypedDurationIsLoggedInsteadOfTheStopwatch() {
        XCTAssertTrue(GuidedTimedSet.hasTypedDuration("45"))
        XCTAssertFalse(GuidedTimedSet.hasTypedDuration(""))
        XCTAssertFalse(GuidedTimedSet.hasTypedDuration("  "))
    }

    // MARK: - Logged set

    func testBilateralStopwatchLogsOneDuration() throws {
        let ex = try exercise(type: "timer", duration: nil)
        let elapsed = GuidedTimedSet.elapsed(target: ex.timedTarget, remaining: 0, counted: 52)
        guard case .log(let logged) = GuidedTimedSet.outcome(
            for: ex, isTimingLeftSide: true, elapsed: elapsed, leftSideElapsed: 0
        ) else {
            return XCTFail("a bilateral stopwatch set has one side")
        }
        XCTAssertEqual(logged.durationSeconds, 52)
        XCTAssertNil(logged.durationRight)
    }

    func testUnilateralStopwatchTimesLeftThenRight() throws {
        let ex = try exercise(type: "timer", duration: nil, laterality: .unilateral)

        let left = GuidedTimedSet.elapsed(target: ex.timedTarget, remaining: 0, counted: 40)
        guard case .switchSides(let leftElapsed) = GuidedTimedSet.outcome(
            for: ex, isTimingLeftSide: true, elapsed: left, leftSideElapsed: 0
        ) else {
            return XCTFail("the left side should rest before the right")
        }
        XCTAssertEqual(leftElapsed, 40)

        let right = GuidedTimedSet.elapsed(target: ex.timedTarget, remaining: 0, counted: 35)
        guard case .log(let logged) = GuidedTimedSet.outcome(
            for: ex, isTimingLeftSide: false, elapsed: right, leftSideElapsed: leftElapsed
        ) else {
            return XCTFail("the right side should log the set")
        }
        XCTAssertEqual(logged.durationSeconds, 40)
        XCTAssertEqual(logged.durationRight, 35)
    }

    func testCardioStopwatchLogsTheTimeCounted() throws {
        let ex = try exercise(type: "cardio", duration: nil)
        let elapsed = GuidedTimedSet.elapsed(target: ex.timedTarget, remaining: 0, counted: 1_205)
        guard case .log(let logged) = GuidedTimedSet.outcome(
            for: ex, isTimingLeftSide: true, elapsed: elapsed, leftSideElapsed: 0
        ) else {
            return XCTFail("a cardio set has one side")
        }
        XCTAssertEqual(logged.durationSeconds, 1_205)
    }

    // MARK: - Session duration

    func testUntargetedTimedExerciseHasNoKnownSessionDuration() throws {
        let slots: [WorkoutSlot] = [.single(try exercise(type: "timer", duration: nil))]
        XCTAssertNil(AppLeadsSessionDuration.totalSeconds(setupDuration: 0, defaultRestDuration: 60, slots: slots))
    }

    // MARK: - Fixtures

    private func exercise(type: String, duration: Int?, laterality: Laterality = .bilateral) throws -> WorkoutExercise {
        let json = #"""
        {"id": "we-1", "workout_id": "workout-1", "movement_id": null, "movement_name": "Plank",
         "exercise_name": "Plank", "exercise_type": "\#(type)", "section": "main", "section_id": null,
         "sort_order": 0, "suggested_sets": 3, "suggested_duration": \#(duration.map(String.init) ?? "null"),
         "rest_duration": null, "has_photo": false,
         "laterality": "\#(laterality.rawValue)", "is_bilateral": \#(laterality.isBilateral)}
        """#
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(json.utf8))
    }
}
