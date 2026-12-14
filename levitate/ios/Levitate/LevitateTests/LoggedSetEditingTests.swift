import XCTest
@testable import Levitate

/// Editing a set already in the session log (#2347).
final class LoggedSetEditingTests: XCTestCase {

    // MARK: - Applying an edit

    func testEditingASetReplacesItsValuesAndKeepsItsOrderAndID() {
        let first = set(reps: 8, weight: 100)
        let second = set(reps: 8, weight: 105)
        let third = set(reps: 6, weight: 110)
        var input = LoggedSetEditing.input(for: second)
        input.repsText = "10"
        input.weightText = "107.5"

        let edited = LoggedSetEditing.applying(input, to: second, exerciseType: "set", laterality: .bilateral)
        let sets = LoggedSetEditing.replacing(edited, in: [first, second, third])

        XCTAssertEqual(sets.map(\.id), [first.id, second.id, third.id])
        XCTAssertEqual(sets[1].reps, 10)
        XCTAssertEqual(sets[1].weight, 107.5)
        XCTAssertEqual(sets[0].reps, 8)
        XCTAssertEqual(sets[2].weight, 110)
    }

    func testReplacingAnUnknownSetChangesNothing() {
        let logged = [set(reps: 8, weight: 100)]
        let stranger = set(reps: 1, weight: 1)
        XCTAssertEqual(LoggedSetEditing.replacing(stranger, in: logged).map(\.reps), [8])
    }

    func testEditingKeepsTheSetsSnapshot() {
        var original = set(reps: 8, weight: 100)
        original.target = PrescribedTarget(repsLo: 8, repsHi: 10)
        original.isWorking = true
        original.setType = "working"
        original.chosenExerciseID = "ex-db"
        original.chosenName = "Dumbbell Press"
        var input = LoggedSetEditing.input(for: original)
        input.repsText = "9"

        let edited = LoggedSetEditing.applying(input, to: original, exerciseType: "set", laterality: .bilateral)

        XCTAssertEqual(edited.id, original.id)
        XCTAssertEqual(edited.target, original.target)
        XCTAssertTrue(edited.isWorking)
        XCTAssertEqual(edited.setType, "working")
        XCTAssertEqual(edited.chosenExerciseID, "ex-db")
        XCTAssertEqual(edited.chosenName, "Dumbbell Press")
    }

    func testEditingChangesTheUnitAndRIR() {
        let original = set(reps: 8, weight: 100)
        var input = LoggedSetEditing.input(for: original)
        input.weightText = "45"
        input.weightUnit = "kg"
        input.rir = 2

        let edited = LoggedSetEditing.applying(input, to: original, exerciseType: "set", laterality: .bilateral)

        XCTAssertEqual(edited.weight, 45)
        XCTAssertEqual(edited.weightUnit, "kg")
        XCTAssertEqual(edited.rir, 2)
    }

    func testEditingATimedSet() {
        let original = LoggedSet(reps: nil, weight: nil, weightUnit: "lb", durationSeconds: 30,
                                 bandBrand: "", bandColor: "")
        var input = LoggedSetEditing.input(for: original)
        input.durationText = "45"

        let edited = LoggedSetEditing.applying(input, to: original, exerciseType: "timer", laterality: .bilateral)

        XCTAssertEqual(edited.durationSeconds, 45)
        XCTAssertNil(edited.reps)
    }

    func testEditingADistanceSetKeepsItsUnit() {
        let original = LoggedSet(reps: nil, weight: nil, weightUnit: "lb", distance: 400, distanceUnit: "m",
                                 bandBrand: "", bandColor: "")
        var input = LoggedSetEditing.input(for: original)
        input.distanceText = "800"

        let edited = LoggedSetEditing.applying(input, to: original, exerciseType: "distance", laterality: .bilateral)

        XCTAssertEqual(edited.distance, 800)
        XCTAssertEqual(edited.distanceUnit, "m")
    }

    func testEditingEachSideOfAUnilateralSet() {
        let original = LoggedSet(reps: 8, weight: 30, weightUnit: "lb", bandBrand: "", bandColor: "",
                                 rir: 1, rirRight: 2, weightRight: 30, repsRight: 8)
        var input = LoggedSetEditing.input(for: original)
        XCTAssertEqual(input.repsRightText, "8")
        XCTAssertEqual(input.weightRightText, "30")
        XCTAssertEqual(input.rirRight, 2)
        input.repsRightText = "6"
        input.weightRightText = "25"

        let edited = LoggedSetEditing.applying(input, to: original, exerciseType: "set", laterality: .unilateral)

        XCTAssertEqual(edited.reps, 8)
        XCTAssertEqual(edited.repsRight, 6)
        XCTAssertEqual(edited.weightRight, 25)
        XCTAssertEqual(edited.rirRight, 2)
    }

    func testAnEmptyRightSideOpensEmpty() {
        // An unentered right side is logged as 0.
        let original = LoggedSet(reps: 8, weight: 30, weightUnit: "lb", bandBrand: "", bandColor: "",
                                 weightRight: 0, repsRight: 0)
        let input = LoggedSetEditing.input(for: original)
        XCTAssertEqual(input.repsRightText, "")
        XCTAssertEqual(input.weightRightText, "")
    }

    func testABilateralEditDropsRightSideValues() {
        let original = set(reps: 8, weight: 100)
        var input = LoggedSetEditing.input(for: original)
        input.repsRightText = "4"

        let edited = LoggedSetEditing.applying(input, to: original, exerciseType: "set", laterality: .bilateral)

        XCTAssertNil(edited.repsRight)
    }

    // MARK: - Termination reason

    func testAnAutomaticReasonFollowsTheEditedReps() {
        var original = set(reps: 9, weight: 100)
        original.target = PrescribedTarget(repsLo: 8, repsHi: 10)
        original.isWorking = true
        original.terminationReason = .hitTarget
        var input = LoggedSetEditing.input(for: original)
        input.repsText = "5"

        let edited = LoggedSetEditing.applying(input, to: original, exerciseType: "set", laterality: .bilateral)

        XCTAssertNil(edited.terminationReason, "below range waits for the user")
    }

    func testEditingIntoRangeRecordsHitTarget() {
        var original = set(reps: 5, weight: 100)
        original.target = PrescribedTarget(repsLo: 8, repsHi: 10)
        original.isWorking = true
        var input = LoggedSetEditing.input(for: original)
        input.repsText = "8"

        let edited = LoggedSetEditing.applying(input, to: original, exerciseType: "set", laterality: .bilateral)

        XCTAssertEqual(edited.terminationReason, .hitTarget)
    }

    func testAReasonTheUserPickedStays() {
        var original = set(reps: 9, weight: 100)
        original.target = PrescribedTarget(repsLo: 8, repsHi: 10)
        original.isWorking = true
        original.terminationReason = .pain
        var input = LoggedSetEditing.input(for: original)
        input.repsText = "5"

        let edited = LoggedSetEditing.applying(input, to: original, exerciseType: "set", laterality: .bilateral)

        XCTAssertEqual(edited.terminationReason, .pain)
    }

    // MARK: - Personal records

    func testRaisingASetToARecordFires() {
        var tracker = PersonalRecordTracker()
        let bench = exercise()
        let logged = set(reps: 5, weight: 95, unit: "kg")
        XCTAssertNil(commit(logged, bench, &tracker))

        var input = LoggedSetEditing.input(for: logged)
        input.weightText = "110"
        let edited = LoggedSetEditing.applying(input, to: logged, exerciseType: "set", laterality: .bilateral)

        XCTAssertEqual(tracker.revise(edited)?.headline, .weight)
    }

    func testAnEditThatBeatsNothingNewIsQuiet() {
        var tracker = PersonalRecordTracker()
        let bench = exercise()
        let logged = set(reps: 5, weight: 110, unit: "kg")
        XCTAssertNotNil(commit(logged, bench, &tracker))

        var input = LoggedSetEditing.input(for: logged)
        input.rir = 1
        let edited = LoggedSetEditing.applying(input, to: logged, exerciseType: "set", laterality: .bilateral)

        XCTAssertNil(tracker.revise(edited), "the record it already set isn't announced twice")
    }

    func testLoweringASetGivesBackItsRecord() {
        var tracker = PersonalRecordTracker()
        let bench = exercise()
        let logged = set(reps: 5, weight: 110, unit: "kg")
        XCTAssertNotNil(commit(logged, bench, &tracker))

        var input = LoggedSetEditing.input(for: logged)
        input.weightText = "90"
        XCTAssertNil(tracker.revise(LoggedSetEditing.applying(input, to: logged, exerciseType: "set",
                                                              laterality: .bilateral)))

        // 105 kg only beats history (100 kg) because the 110 kg was edited away.
        XCTAssertEqual(commit(set(reps: 5, weight: 105, unit: "kg"), bench, &tracker)?.headline, .weight)
    }

    func testRevisingAnUntrackedSetDoesNothing() {
        var tracker = PersonalRecordTracker()
        XCTAssertNil(tracker.revise(set(reps: 5, weight: 500, unit: "kg")))
    }

    // MARK: - Helpers

    private let records = RecentSetsMapper.recordsMap([
        ExerciseRecords(historyKey: "name:bench", movementName: "Bench",
                        weight: PersonalRecordValue(value: 100, unit: "kg"))
    ])

    private func commit(_ set: LoggedSet, _ exercise: WorkoutExercise,
                        _ tracker: inout PersonalRecordTracker) -> PersonalRecordEvent? {
        tracker.commit(set, for: exercise, loggedMovementName: exercise.movementName,
                       exerciseName: exercise.movementName, isFreeForm: false,
                       records: records, recentSets: [:])
    }

    private func set(reps: Int, weight: Double, unit: String = "lb") -> LoggedSet {
        LoggedSet(reps: reps, weight: weight, weightUnit: unit, bandBrand: "", bandColor: "")
    }

    private func exercise() -> WorkoutExercise {
        WorkoutExercise(
            id: "bench", workoutId: "workout-id", movementId: nil,
            movementName: "Bench", exerciseName: "Bench", exerciseType: "set",
            section: "main", sectionId: nil, sortOrder: 0, suggestedSets: nil, suggestedReps: nil,
            resistanceType: "weight", weightType: nil, laterality: .bilateral,
            suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil,
            restDuration: nil, interSideRestSec: nil, notes: nil, supersetId: nil,
            movementNotes: nil, videoURL: nil, hasPhoto: false, movementInstructions: nil,
            exerciseCatalogId: nil, sets: nil, alternatives: nil, interval: nil, cardio: nil
        )
    }
}
