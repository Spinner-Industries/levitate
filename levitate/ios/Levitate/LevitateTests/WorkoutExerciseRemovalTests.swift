import XCTest
@testable import Levitate

/// Removing an exercise on the workout screen: it goes at once, and comes
/// back where it was when the delete fails.
@MainActor
final class WorkoutExerciseRemovalTests: XCTestCase {

    func testASuccessfulDeleteRemovesOnlyThatExercise() throws {
        var exercises = try self.exercises("a", "b", "c")
        XCTAssertNotNil(WorkoutExerciseRemoval(of: "b", from: &exercises))
        XCTAssertEqual(exercises.map(\.id), ["a", "c"])
    }

    func testAFailedDeleteLeavesTheOriginalOrder() throws {
        for id in ["a", "b", "c"] {
            var exercises = try self.exercises("a", "b", "c")
            let removal = try XCTUnwrap(WorkoutExerciseRemoval(of: id, from: &exercises))
            removal.undo(in: &exercises)
            XCTAssertEqual(exercises.map(\.id), ["a", "b", "c"], "removed \(id)")
            XCTAssertEqual(exercises.map(\.sortOrder), [0, 1, 2], "removed \(id)")
        }
    }

    func testTwoFailedDeletesLeaveTheOriginalOrderWhicheverFailsFirst() throws {
        for firstBack in ["a", "b"] {
            var exercises = try self.exercises("a", "b", "c")
            let a = try XCTUnwrap(WorkoutExerciseRemoval(of: "a", from: &exercises))
            let b = try XCTUnwrap(WorkoutExerciseRemoval(of: "b", from: &exercises))
            for removal in firstBack == "a" ? [a, b] : [b, a] { removal.undo(in: &exercises) }
            XCTAssertEqual(exercises.map(\.id), ["a", "b", "c"], "\(firstBack) first")
        }
    }

    func testAFailedDeleteAfterAnotherSucceeded() throws {
        var exercises = try self.exercises("a", "b", "c")
        let a = try XCTUnwrap(WorkoutExerciseRemoval(of: "a", from: &exercises))
        XCTAssertNotNil(WorkoutExerciseRemoval(of: "b", from: &exercises))
        a.undo(in: &exercises)
        XCTAssertEqual(exercises.map(\.id), ["a", "c"])
    }

    func testUndoingAfterAReloadBroughtItBackAddsNoSecondCopy() throws {
        var exercises = try self.exercises("a", "b")
        let removal = try XCTUnwrap(WorkoutExerciseRemoval(of: "a", from: &exercises))
        exercises = try self.exercises("a", "b")
        removal.undo(in: &exercises)
        XCTAssertEqual(exercises.map(\.id), ["a", "b"])
    }

    func testAnExerciseAlreadyGoneIsNotRemovedAgain() throws {
        var exercises = try self.exercises("a")
        XCTAssertNil(WorkoutExerciseRemoval(of: "b", from: &exercises))
        XCTAssertEqual(exercises.map(\.id), ["a"])
    }

    // MARK: - Fixtures

    private func exercises(_ ids: String...) throws -> [WorkoutExercise] {
        try ids.enumerated().map { index, id in
            let json = #"""
            {"id": "\#(id)", "workout_id": "w", "movement_id": null, "movement_name": "Squat",
             "exercise_name": "Back Squat", "exercise_type": "set", "section": "main", "section_id": null,
             "sort_order": \#(index), "suggested_sets": 3, "suggested_reps": 8, "rest_duration": null,
             "has_photo": false, "laterality": "bilateral", "is_bilateral": true}
            """#
            return try JSONDecoder().decode(WorkoutExercise.self, from: Data(json.utf8))
        }
    }
}
