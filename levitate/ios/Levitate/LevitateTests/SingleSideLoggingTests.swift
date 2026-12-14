import XCTest
@testable import Levitate

/// A left-only or right-only workout exercise logs its one side like a
/// bilateral set: primary fields only, no side switch, one step per set.
final class SingleSideLoggingTests: XCTestCase {

    // MARK: - Rep sets

    func testOneSideRepSetHasNoRightSideFields() {
        for laterality in [Laterality.left, .right] {
            let logged = twoSidedInput.loggedSet(for: "set", laterality: laterality, weightUnit: "kg", distanceUnit: nil)

            XCTAssertEqual(logged.weight, 20, "\(laterality)")
            XCTAssertEqual(logged.reps, 8, "\(laterality)")
            XCTAssertEqual(logged.rir, 2, "\(laterality)")
            assertNoRightSide(logged, "\(laterality)")
        }
    }

    func testUnilateralRepSetStillRecordsBothSides() {
        let logged = twoSidedInput.loggedSet(for: "set", laterality: .unilateral, weightUnit: "kg", distanceUnit: nil)

        XCTAssertEqual(logged.weight, 20)
        XCTAssertEqual(logged.weightRight, 22)
        XCTAssertEqual(logged.repsRight, 7)
        XCTAssertEqual(logged.rirRight, 1)
        XCTAssertTrue(logged.isUnilateral)
    }

    func testOneSideInputIsNormalizedLikeBilateral() {
        let input = twoSidedInput.normalized(for: "set", laterality: .right)
        XCTAssertEqual(input.weightRightText, "")
        XCTAssertEqual(input.repsRightText, "")
        XCTAssertNil(input.rirRight)
    }

    // MARK: - Timed sets

    func testOneSideTimedSetIsLoggedWithoutSwitchingSides() throws {
        for laterality in [Laterality.left, .right] {
            let exercise = try timedExercise(laterality)
            // A countdown always starts on the left side.
            guard case .log(let logged) = GuidedTimedSet.outcome(
                for: exercise, isTimingLeftSide: true, elapsed: 30, leftSideElapsed: 0
            ) else {
                return XCTFail("\(laterality) scheduled an inter-side rest")
            }
            XCTAssertEqual(logged.durationSeconds, 30, "\(laterality)")
            assertNoRightSide(logged, "\(laterality)")
        }
    }

    func testOneSideTimedSetFromLoggedInputHasNoRightDuration() {
        var input = twoSidedInput
        input.durationText = "40"
        input.durationRightText = "35"
        let logged = input.loggedSet(for: "timer", laterality: .left, weightUnit: "lb", distanceUnit: nil)

        XCTAssertEqual(logged.durationSeconds, 40)
        assertNoRightSide(logged)
    }

    func testUnilateralTimedSetStillSwitchesSides() throws {
        let exercise = try timedExercise(.unilateral)
        guard case .switchSides(let left) = GuidedTimedSet.outcome(
            for: exercise, isTimingLeftSide: true, elapsed: 30, leftSideElapsed: 0
        ) else {
            return XCTFail("the left side of a unilateral set should rest between sides")
        }
        XCTAssertEqual(left, 30)

        guard case .log(let logged) = GuidedTimedSet.outcome(
            for: exercise, isTimingLeftSide: false, elapsed: 25, leftSideElapsed: 30
        ) else {
            return XCTFail("the right side of a unilateral set should log it")
        }
        XCTAssertEqual(logged.durationSeconds, 30)
        XCTAssertEqual(logged.durationRight, 25)
    }

    func testBilateralTimedSetIsUnchanged() throws {
        guard case .log(let logged) = GuidedTimedSet.outcome(
            for: try timedExercise(.bilateral), isTimingLeftSide: true, elapsed: 30, leftSideElapsed: 0
        ) else {
            return XCTFail("a bilateral set has one side")
        }
        XCTAssertEqual(logged.durationSeconds, 30)
        assertNoRightSide(logged)
    }

    func testOneSideTimedWorkCountsOneSideInSessionDuration() throws {
        let slots: [WorkoutSlot] = [.single(try timedExercise(.right, sets: 2, rest: 10))]
        XCTAssertEqual(
            AppLeadsSessionDuration.totalSeconds(setupDuration: 0, defaultRestDuration: 60, slots: slots),
            2 * (30 + 10)
        )
    }

    // MARK: - Progress

    func testOneSideExerciseIsOneStep() throws {
        XCTAssertEqual(WorkoutSlot.units(try timedExercise(.left)), 1)
        XCTAssertEqual(WorkoutSlot.units(try timedExercise(.right)), 1)
        XCTAssertEqual(WorkoutSlot.units(try timedExercise(.unilateral)), 2)
        XCTAssertEqual(WorkoutSlot.units(try timedExercise(.bilateral)), 1)
    }

    func testStepAdvancesByOneForAOneSideExercise() throws {
        let first = try timedExercise(.left, id: "first")
        let second = try timedExercise(.bilateral, id: "second")
        let slots: [WorkoutSlot] = [.single(first), .single(second)]

        XCTAssertEqual(step(slots, slotIndex: 0, exercise: first, onSecondSide: true), 1,
                       "a one-side exercise has no second side")
        XCTAssertEqual(step(slots, slotIndex: 1, exercise: second, onSecondSide: false), 2)
    }

    func testUnilateralStepStillCountsTheSecondSide() throws {
        let first = try timedExercise(.unilateral, id: "first")
        let slots: [WorkoutSlot] = [.single(first), .single(try timedExercise(.bilateral, id: "second"))]

        XCTAssertEqual(step(slots, slotIndex: 0, exercise: first, onSecondSide: true), 2)
    }

    // MARK: - Effort and scoring

    func testOneSideSetIsScoredOnItsOwnReps() {
        // 8 reps on the logged side is in range; the 7 typed into the unused
        // right field must not drag it below.
        var oneSide = twoSidedInput.loggedSet(for: "set", laterality: .left, weightUnit: "kg", distanceUnit: nil)
        oneSide.target = PrescribedTarget(repsLo: 8, repsHi: 10)
        XCTAssertFalse(oneSide.isUnilateral)
        XCTAssertEqual(oneSide.repOutcome, .inRange)

        var bothSides = twoSidedInput.loggedSet(for: "set", laterality: .unilateral, weightUnit: "kg", distanceUnit: nil)
        bothSides.target = PrescribedTarget(repsLo: 8, repsHi: 10)
        XCTAssertEqual(bothSides.repOutcome, .belowRange)
    }

    // MARK: - Labels

    func testSideLabels() {
        XCTAssertEqual(Laterality.left.sideName, "Left side")
        XCTAssertEqual(Laterality.right.sideName, "Right side")
        XCTAssertNil(Laterality.unilateral.sideName)
        XCTAssertEqual(Laterality.left.sideTag, "(L)")
        XCTAssertEqual(Laterality.right.sideTag, "(R)")
        XCTAssertNil(Laterality.bilateral.sideTag)
    }

    func testLogDetailSetCarriesItsSideTag() throws {
        let json = #"""
        [{"id": "s1", "movement_name": "Lunge", "set_number": 1, "weight_unit": "kg", "reps": 8, "laterality": "right"},
         {"id": "s2", "movement_name": "Lunge", "set_number": 2, "weight_unit": "kg", "reps": 8, "laterality": "unilateral"},
         {"id": "s3", "movement_name": "Plank", "set_number": 1, "weight_unit": "kg", "duration_seconds": 30}]
        """#
        let sets = try JSONDecoder().decode([SetLog].self, from: Data(json.utf8))
        XCTAssertEqual(sets.map(\.sideTag), ["(R)", nil, nil])
    }

    // MARK: - Fixtures

    private var twoSidedInput: ExerciseInput {
        var input = ExerciseInput(weightText: "20", repsText: "8", weightUnit: "kg", rir: 2)
        input.weightRightText = "22"
        input.repsRightText = "7"
        input.rirRight = 1
        return input
    }

    private func assertNoRightSide(_ set: LoggedSet, _ message: String = "", line: UInt = #line) {
        XCTAssertNil(set.weightRight, message, line: line)
        XCTAssertNil(set.repsRight, message, line: line)
        XCTAssertNil(set.durationRight, message, line: line)
        XCTAssertNil(set.distanceRight, message, line: line)
        XCTAssertNil(set.rirRight, message, line: line)
    }

    private func timedExercise(_ laterality: Laterality, id: String = "we-1", sets: Int = 3, rest: Int? = nil) throws -> WorkoutExercise {
        let json = #"""
        {"id": "\#(id)", "workout_id": "workout-1", "movement_id": null, "movement_name": "Side Plank",
         "exercise_name": "Side Plank", "exercise_type": "timer", "section": "main", "section_id": null,
         "sort_order": 0, "suggested_sets": \#(sets), "suggested_duration": 30,
         "rest_duration": \#(rest.map(String.init) ?? "null"), "has_photo": false,
         "laterality": "\#(laterality.rawValue)", "is_bilateral": \#(laterality.isBilateral)}
        """#
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(json.utf8))
    }

    private func step(_ slots: [WorkoutSlot], slotIndex: Int, exercise: WorkoutExercise, onSecondSide: Bool) -> Int {
        guidedExerciseStep(
            slots: slots,
            isSlotActive: { _ in true },
            currentSlotIndex: slotIndex,
            currentMemberIndex: 0,
            currentExercise: exercise,
            selectedChoiceIDs: [:],
            isOnSecondSide: onSecondSide,
            totalUnits: slots.reduce(0) { $0 + $1.guidedUnitCount(selectedChoiceIDs: [:]) }
        )
    }
}
