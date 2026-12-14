import XCTest
@testable import Levitate

final class WorkoutLogGroupingTests: XCTestCase {
    func testCombinedSessionCreatesOneGroupPerSourceWorkout() {
        let first = exercise(id: "exercise-a", workoutID: "workout-a")
        let second = exercise(id: "exercise-b", workoutID: "workout-b")

        let groups = WorkoutLogGrouping.groups(
            primaryWorkoutID: "workout-a",
            primaryScheduledWorkoutID: "schedule-a",
            scheduledWorkoutIDsByWorkoutID: ["workout-b": "schedule-b"],
            exercises: [first, second],
            setsByExerciseID: [
                first.id: [set(exerciseID: first.id, setNumber: 1)],
                second.id: [set(exerciseID: second.id, setNumber: 1)],
            ],
            notesByExerciseID: [:]
        )

        XCTAssertEqual(groups.map(\.workoutID), ["workout-a", "workout-b"])
        XCTAssertEqual(groups.map(\.scheduledWorkoutID), ["schedule-a", "schedule-b"])
        XCTAssertEqual(groups.map { $0.sets.count }, [1, 1])
        XCTAssertEqual(groups[0].sets.first?.exerciseID, first.id)
        XCTAssertEqual(groups[1].sets.first?.exerciseID, second.id)
        XCTAssertEqual(groups[0].sets.first?.setNumber, 1)
        XCTAssertEqual(groups[1].sets.first?.setNumber, 1)
    }

    func testSingleWorkoutSessionRetainsExistingLogShape() {
        let item = exercise(id: "exercise", workoutID: "workout")
        let note = ExerciseNoteInput(exerciseID: item.id, movementName: "Squat", notes: "Good")

        let groups = WorkoutLogGrouping.groups(
            primaryWorkoutID: "workout",
            primaryScheduledWorkoutID: "schedule",
            scheduledWorkoutIDsByWorkoutID: [:],
            exercises: [item],
            setsByExerciseID: [item.id: [set(exerciseID: item.id, setNumber: 1)]],
            notesByExerciseID: [item.id: note]
        )

        XCTAssertEqual(groups.count, 1)
        XCTAssertEqual(groups[0].workoutID, "workout")
        XCTAssertEqual(groups[0].scheduledWorkoutID, "schedule")
        XCTAssertEqual(groups[0].sets.count, 1)
        XCTAssertEqual(groups[0].exerciseNotes.count, 1)
    }

    func testSingleWorkoutWithNoLoggedSetsStillCreatesLogGroup() {
        let groups = WorkoutLogGrouping.groups(
            primaryWorkoutID: "workout",
            primaryScheduledWorkoutID: nil,
            scheduledWorkoutIDsByWorkoutID: [:],
            exercises: [],
            setsByExerciseID: [:],
            notesByExerciseID: [:]
        )

        XCTAssertEqual(groups.count, 1)
        XCTAssertEqual(groups[0].workoutID, "workout")
        XCTAssertTrue(groups[0].sets.isEmpty)
    }

    func testRegisteredWorkoutWithoutLoggedSetsStillCreatesItsOwnGroup() {
        let groups = WorkoutLogGrouping.groups(
            primaryWorkoutID: "workout-a",
            primaryScheduledWorkoutID: nil,
            scheduledWorkoutIDsByWorkoutID: [:],
            registeredSourceWorkoutIDs: ["workout-a", "workout-b"],
            exercises: [],
            setsByExerciseID: [:],
            notesByExerciseID: [:]
        )

        XCTAssertEqual(groups.map(\.workoutID), ["workout-a", "workout-b"])
    }

    /// #3103: a saved log is matched to its group by workout, so a group
    /// added or reordered before a retry doesn't skip the wrong one.
    func testSavedLogKeyFollowsTheWorkoutNotTheGroupsPosition() {
        let first = exercise(id: "exercise-a", workoutID: "workout-a")
        let second = exercise(id: "exercise-b", workoutID: "workout-b")
        let before = WorkoutLogGrouping.groups(
            primaryWorkoutID: "workout-a", primaryScheduledWorkoutID: nil,
            scheduledWorkoutIDsByWorkoutID: [:], exercises: [first, second],
            setsByExerciseID: [:], notesByExerciseID: [:]
        )
        let after = WorkoutLogGrouping.groups(
            primaryWorkoutID: "workout-a", primaryScheduledWorkoutID: nil,
            scheduledWorkoutIDsByWorkoutID: [:], registeredSourceWorkoutIDs: ["workout-b", "workout-a"],
            exercises: [first, second], setsByExerciseID: [:], notesByExerciseID: [:]
        )

        XCTAssertEqual(before.map(\.savedLogKey), ["workout-a", "workout-b"])
        XCTAssertEqual(after.map(\.savedLogKey), ["workout-b", "workout-a"])
    }

    func testFreeFormSessionHasOneSavedLogKey() {
        let groups = WorkoutLogGrouping.groups(
            primaryWorkoutID: "", primaryScheduledWorkoutID: nil,
            scheduledWorkoutIDsByWorkoutID: [:], exercises: [exercise(id: "exercise", workoutID: "")],
            setsByExerciseID: [:], notesByExerciseID: [:]
        )

        XCTAssertEqual(groups.map(\.savedLogKey), [""])
    }

    private func exercise(id: String, workoutID: String) -> WorkoutExercise {
        WorkoutExercise(
            id: id, workoutId: workoutID, movementId: nil, movementName: "Squat",
            exerciseName: "Squat", exerciseType: "set", section: "main", sectionId: nil,
            sortOrder: 0, suggestedSets: nil, suggestedReps: nil,
            resistanceType: "weight", weightType: nil, laterality: .bilateral,
            suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil,
            restDuration: nil, interSideRestSec: nil, notes: nil, supersetId: nil,
            movementNotes: nil, videoURL: nil, hasPhoto: false, movementInstructions: nil,
            exerciseCatalogId: nil, sets: nil, alternatives: nil, interval: nil, cardio: nil
        )
    }

    private func set(exerciseID: String, setNumber: Int) -> SetLogInput {
        SetLogInput(
            exerciseID: exerciseID, movementName: "Squat", setNumber: setNumber,
            weight: 100, weightUnit: "lb", reps: 5, durationSeconds: nil,
            distance: nil, distanceUnit: nil, bandBrand: nil, bandColor: nil,
            rir: nil, rirRight: nil, weightRight: nil, repsRight: nil,
            durationRight: nil, distanceRight: nil
        )
    }
}
