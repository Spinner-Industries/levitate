import XCTest
@testable import Levitate

final class SessionInputPrimingTests: XCTestCase {
    func testUntouchedInputIsSeededFromLastLoggedSet() throws {
        let exercise = try exercise(type: "set")
        let primed = SessionInputPriming.primed(
            ExerciseInput().normalized(for: "set", laterality: .bilateral),
            from: lastSet(weight: 135, reps: 5), for: exercise, loggedCount: 0, weightUnit: "lb")

        XCTAssertEqual(primed?.weightText, "135")
        XCTAssertEqual(primed?.repsText, "5")
        XCTAssertNil(primed?.rir, "effort is never pre-filled")
    }

    func testWeightIsConvertedToTheTraineesUnit() throws {
        let exercise = try exercise(type: "set")
        let primed = SessionInputPriming.primed(
            ExerciseInput(), from: lastSet(weight: 100, reps: 5), for: exercise, loggedCount: 0, weightUnit: "kg")

        XCTAssertEqual(primed?.weightUnit, "kg")
        XCTAssertNotEqual(primed?.weightText, "100")
    }

    func testTypedInputIsLeftAlone() throws {
        let exercise = try exercise(type: "set")
        let typed = ExerciseInput(weightText: "150")
        XCTAssertNil(SessionInputPriming.primed(
            typed, from: lastSet(weight: 135, reps: 5), for: exercise, loggedCount: 0, weightUnit: "lb"))
    }

    func testExerciseWithALoggedSetIsLeftAlone() throws {
        let exercise = try exercise(type: "set")
        XCTAssertNil(SessionInputPriming.primed(
            ExerciseInput(), from: lastSet(weight: 135, reps: 5), for: exercise, loggedCount: 1, weightUnit: "lb"))
    }

    func testNoHistoryLeavesInputAlone() throws {
        let exercise = try exercise(type: "set")
        XCTAssertNil(SessionInputPriming.primed(ExerciseInput(), from: nil, for: exercise, loggedCount: 0, weightUnit: "lb"))
    }

    func testTimedExerciseOnItsPrescribedDurationCountsAsUntouched() throws {
        let exercise = try exercise(type: "timer", duration: 45)
        let seeded = ExerciseInput().normalized(for: "timer", laterality: .bilateral, suggestedDuration: 45)
        XCTAssertEqual(seeded.durationText, "45")
        XCTAssertTrue(SessionInputPriming.isUntouched(seeded, for: exercise))

        let primed = SessionInputPriming.primed(
            seeded, from: lastSet(weight: nil, reps: nil, duration: 60), for: exercise, loggedCount: 0, weightUnit: "lb")
        XCTAssertEqual(primed?.durationText, "60")
        XCTAssertEqual(primed?.weightText, "", "a timed exercise logs no weight")
    }

    // MARK: - The next set

    func testNextSetKeepsTheLoggedRepsWhenThePrescriptionIsFlat() throws {
        let exercise = try exercise(type: "set", sets: [(8, 10), (8, 10), (8, 10)])
        var logged = ExerciseInput(weightText: "135", repsText: "12")
        logged.rir = 2

        let next = SessionInputPriming.carriedForward(logged, for: exercise, loggedCount: 1, weightUnit: "lb")

        XCTAssertEqual(next.repsText, "12", "set 2 opens on the reps set 1 actually did, not the prescription's 8")
        XCTAssertEqual(next.weightText, "135")
        XCTAssertNil(next.rir, "effort is cleared after every set (#767)")
    }

    func testNextSetFollowsAPyramidPrescription() throws {
        let exercise = try exercise(type: "set", sets: [(12, nil), (10, nil), (8, nil)])
        let logged = ExerciseInput(weightText: "95", repsText: "12")

        XCTAssertEqual(SessionInputPriming.carriedForward(logged, for: exercise, loggedCount: 1, weightUnit: "lb").repsText, "10")
        XCTAssertEqual(SessionInputPriming.carriedForward(logged, for: exercise, loggedCount: 2, weightUnit: "lb").repsText, "8")
    }

    func testPrescriptionRowsWithoutRepsKeepTheLoggedReps() throws {
        let exercise = try exercise(type: "set", sets: [(nil, nil), (nil, nil)])
        let next = SessionInputPriming.carriedForward(
            ExerciseInput(repsText: "9"), for: exercise, loggedCount: 1, weightUnit: "lb")
        XCTAssertEqual(next.repsText, "9", "a row with no reps used to blank the field")
    }

    func testAnUpcomingAMRAPSetOpensBlank() throws {
        let exercise = try exercise(type: "set", sets: [(8, nil), (8, nil)], lastSetType: "amrap")
        let next = SessionInputPriming.carriedForward(
            ExerciseInput(repsText: "8"), for: exercise, loggedCount: 1, weightUnit: "lb")
        XCTAssertEqual(next.repsText, "")
    }

    func testTheSetAfterAnAMRAPFollowsItsOwnPrescription() throws {
        let exercise = try exercise(type: "set", sets: [(nil, nil), (8, nil)], firstSetType: "amrap")
        let next = SessionInputPriming.carriedForward(
            ExerciseInput(repsText: "17"), for: exercise, loggedCount: 1, weightUnit: "lb")
        XCTAssertEqual(next.repsText, "8")
    }

    func testEachSideExerciseCarriesBothSidesReps() throws {
        let exercise = try exercise(type: "set", sets: [(8, 10), (8, 10)], laterality: "unilateral")
        var logged = ExerciseInput(repsText: "11")
        logged.repsRightText = "10"
        logged.rirRight = 1

        let next = SessionInputPriming.carriedForward(logged, for: exercise, loggedCount: 1, weightUnit: "lb")

        XCTAssertEqual(next.repsText, "11")
        XCTAssertEqual(next.repsRightText, "10")
        XCTAssertNil(next.rirRight)
    }

    func testEachSideExerciseFollowsAPyramidOnBothSides() throws {
        let exercise = try exercise(type: "set", sets: [(12, nil), (10, nil)], laterality: "unilateral")
        var logged = ExerciseInput(repsText: "12")
        logged.repsRightText = "12"

        let next = SessionInputPriming.carriedForward(logged, for: exercise, loggedCount: 1, weightUnit: "lb")

        XCTAssertEqual(next.repsText, "10")
        XCTAssertEqual(next.repsRightText, "10")
    }

    func testWithoutAPrescriptionEverythingButEffortCarries() throws {
        let exercise = try exercise(type: "set")
        var logged = ExerciseInput(weightText: "40", repsText: "15", weightUnit: "kg")
        logged.rir = 0

        let next = SessionInputPriming.carriedForward(logged, for: exercise, loggedCount: 3, weightUnit: "kg")

        XCTAssertEqual(next.repsText, "15")
        XCTAssertEqual(next.weightText, "40")
        XCTAssertEqual(next.weightUnit, "kg")
        XCTAssertNil(next.rir)
    }

    func testASetPastThePrescriptionCarriesTheLoggedReps() throws {
        let exercise = try exercise(type: "set", sets: [(12, nil), (10, nil)])
        let next = SessionInputPriming.carriedForward(
            ExerciseInput(repsText: "10"), for: exercise, loggedCount: 2, weightUnit: "lb")
        XCTAssertEqual(next.repsText, "10")
    }

    // MARK: - Switching to an alternative

    func testSwitchingTakesTheAlternativesWeightAndThePlannedReps() throws {
        let exercise = try exercise(type: "set", sets: [(8, 10), (6, nil)])
        let history = [lastSet(weight: 95, reps: 12), lastSet(weight: 105, reps: 11)]

        let first = SessionInputPriming.switched(to: history, for: exercise, loggedCount: 0, weightUnit: "lb")
        XCTAssertEqual(first.weightText, "95")
        XCTAssertEqual(first.repsText, "8")
        XCTAssertNil(first.rir)

        let second = SessionInputPriming.switched(to: history, for: exercise, loggedCount: 1, weightUnit: "lb")
        XCTAssertEqual(second.weightText, "105")
        XCTAssertEqual(second.repsText, "6")
    }

    func testSwitchingToAnUnloggedAlternativeLeavesTheWeightBlank() throws {
        let exercise = try exercise(type: "set", sets: [(8, nil)])
        let input = SessionInputPriming.switched(to: [], for: exercise, loggedCount: 0, weightUnit: "lb")
        XCTAssertEqual(input.weightText, "")
        XCTAssertEqual(input.repsText, "8")
    }

    func testSwitchingConvertsTheAlternativesWeightToTheUsersUnit() throws {
        let exercise = try exercise(type: "set", sets: [(8, nil)])
        let input = SessionInputPriming.switched(to: [lastSet(weight: 100, reps: 8)], for: exercise,
                                                 loggedCount: 0, weightUnit: "kg")
        XCTAssertEqual(input.weightText, "45.36")
        XCTAssertEqual(input.weightUnit, "kg")
    }

    func testAnAlternativesHistoryNeverFallsBackToTheOriginal() {
        let map = RecentSetsMapper.map([lastSet(weight: 185, reps: 5)])
        XCTAssertEqual(RecentSetsMapper.sets(forAlternative: "back squat ", in: map).count, 1)
        XCTAssertTrue(RecentSetsMapper.sets(forAlternative: "Front Squat", in: map).isEmpty)
    }

    // MARK: - Fixtures

    private func exercise(type: String, duration: Int? = nil, sets: [(Int?, Int?)]? = nil,
                          laterality: String = "bilateral", firstSetType: String = "working",
                          lastSetType: String = "working") throws -> WorkoutExercise {
        let rows = sets.map { rows in
            rows.enumerated().map { index, reps -> String in
                let setType = index == 0 ? firstSetType : (index == rows.count - 1 ? lastSetType : "working")
                return #"""
                {"id": "s-\#(index)", "workout_exercise_id": "we-1", "set_index": \#(index), "set_type": "\#(setType)",
                 "reps_lo": \#(reps.0.map(String.init) ?? "null"), "reps_hi": \#(reps.1.map(String.init) ?? "null")}
                """#
            }.joined(separator: ",")
        }
        let json = #"""
        {"id": "we-1", "workout_id": "workout-1", "movement_id": null, "movement_name": "Squat",
         "exercise_name": "Back Squat", "exercise_type": "\#(type)", "section": "main", "section_id": null,
         "sort_order": 0, "suggested_sets": 3, "suggested_duration": \#(duration.map(String.init) ?? "null"),
         "rest_duration": null, "has_photo": false, "laterality": "\#(laterality)",
         "is_bilateral": \#(laterality == "bilateral"), "sets": \#(rows.map { "[\($0)]" } ?? "null")}
        """#
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(json.utf8))
    }

    private func lastSet(weight: Double?, reps: Int?, duration: Int? = nil) -> SetLog {
        SetLog(
            id: "set-1", exerciseID: "we-1", historyKey: "name:back squat",
            movementName: "Back Squat", setNumber: 3,
            weight: weight, weightUnit: "lb", reps: reps, durationSeconds: duration,
            distance: nil, distanceUnit: nil, bandBrand: nil, bandColor: nil,
            rir: 2, rirRight: nil, weightRight: nil, repsRight: nil,
            durationRight: nil, distanceRight: nil
        )
    }
}
