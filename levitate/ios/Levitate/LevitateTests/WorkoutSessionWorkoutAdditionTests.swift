import XCTest
@testable import Levitate

final class WorkoutSessionWorkoutAdditionTests: XCTestCase {
    func testAllowsNewWorkoutBelowFourSourceLimit() {
        XCTAssertEqual(
            WorkoutAdditionPolicy.decision(existingWorkoutIDs: ["one", "two"], candidateWorkoutID: "three"),
            .allowed
        )
    }

    func testRejectsWorkoutAlreadyInSession() {
        XCTAssertEqual(
            WorkoutAdditionPolicy.decision(existingWorkoutIDs: ["one", "two"], candidateWorkoutID: "two"),
            .duplicate
        )
    }

    func testRejectsFifthSourceWorkout() {
        XCTAssertEqual(
            WorkoutAdditionPolicy.decision(
                existingWorkoutIDs: ["one", "two", "three", "four"],
                candidateWorkoutID: "five"
            ),
            .limitReached
        )
    }

    func testCorrectionBaselineIncludesWorkoutAddedDuringSession() {
        var baseline = WorkoutExerciseCorrectionBaseline()
        let initial = exercise(id: "initial", isBilateral: true, restDuration: 60)
        let added = exercise(id: "added", isBilateral: false, restDuration: 30)

        baseline.register([initial])
        baseline.register([added])

        var correctedInitial = initial
        correctedInitial.isBilateral = false
        var correctedAdded = added
        correctedAdded.restDuration = 45

        XCTAssertTrue(baseline.lateralityChanged(for: correctedInitial))
        XCTAssertTrue(baseline.restDurationChanged(for: correctedAdded))
    }

    func testCorrectionBaselineSeesSingleSideToUnilateralChange() {
        var baseline = WorkoutExerciseCorrectionBaseline()
        var pinned = exercise(id: "pinned", isBilateral: false, restDuration: 60)
        pinned.laterality = .left
        baseline.register([pinned])

        XCTAssertFalse(baseline.lateralityChanged(for: pinned))

        var corrected = pinned
        corrected.laterality = .unilateral
        XCTAssertEqual(corrected.isBilateral, pinned.isBilateral)
        XCTAssertTrue(baseline.lateralityChanged(for: corrected))
    }

    private func exercise(id: String, isBilateral: Bool, restDuration: Int?) -> WorkoutExercise {
        WorkoutExercise(
            id: id, workoutId: "workout", movementId: nil, movementName: "Squat",
            exerciseName: "Squat", exerciseType: "set", section: "main", sectionId: nil,
            sortOrder: 0, suggestedSets: nil, suggestedReps: nil,
            resistanceType: "weight", weightType: nil, laterality: Laterality(isBilateral: isBilateral),
            suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil,
            restDuration: restDuration, interSideRestSec: nil, notes: nil, supersetId: nil,
            movementNotes: nil, videoURL: nil, hasPhoto: false, movementInstructions: nil,
            exerciseCatalogId: nil, sets: nil, alternatives: nil, interval: nil, cardio: nil
        )
    }
}
