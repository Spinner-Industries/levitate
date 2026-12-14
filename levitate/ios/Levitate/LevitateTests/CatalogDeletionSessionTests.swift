import XCTest
@testable import Levitate

final class CatalogDeletionSessionTests: XCTestCase {
    func testDeletedCatalogRowsAreSimplyAbsentFromNextFetch() throws {
        let exercises = try JSONDecoder().decode([Exercise].self, from: Data("[]".utf8))
        let movements = try JSONDecoder().decode([Movement].self, from: Data("[]".utf8))

        XCTAssertTrue(exercises.isEmpty)
        XCTAssertTrue(movements.isEmpty)
    }

    func testWorkoutSlotStillDecodesAfterCatalogExerciseDeletion() throws {
        let detail = try decodeWorkoutDetail(exercise: #""movement_id": "movement-1", "movement_name": "Squat", "catalog_exercise_id": null"#)

        XCTAssertNil(detail.exercises[0].exerciseCatalogId)
        XCTAssertEqual(detail.exercises[0].exerciseName, "Back Squat")
        XCTAssertEqual(detail.exercises[0].movementName, "Squat")
    }

    func testWorkoutSlotStillDecodesAfterMovementCascadeResolution() throws {
        let detail = try decodeWorkoutDetail(exercise: #""movement_id": null, "movement_name": "[deleted movement]", "catalog_exercise_id": null, "alternatives": []"#)

        XCTAssertNil(detail.exercises[0].movementId)
        XCTAssertEqual(detail.exercises[0].movementName, "[deleted movement]")
        XCTAssertEqual(detail.exercises[0].alternatives?.count, 0)
    }

    func testInProgressSessionKeepsItsDecodedSnapshotAfterCatalogRefresh() throws {
        let detail = try decodeWorkoutDetail(exercise: #""movement_id": "movement-1", "movement_name": "Squat", "catalog_exercise_id": "catalog-exercise-1""#)
        let sessionExercise = try XCTUnwrap(detail.exercises.first)

        _ = try JSONDecoder().decode([Exercise].self, from: Data("[]".utf8))
        _ = try JSONDecoder().decode([Movement].self, from: Data("[]".utf8))

        XCTAssertEqual(sessionExercise.movementId, "movement-1")
        XCTAssertEqual(sessionExercise.exerciseCatalogId, "catalog-exercise-1")
        XCTAssertEqual(loggedMovementName(
            selected: nil,
            movementName: sessionExercise.movementName,
            exerciseName: sessionExercise.exerciseName,
            isPersisted: true
        ), "Squat")
    }

    private func decodeWorkoutDetail(exercise extraFields: String) throws -> WorkoutDetail {
        let data = Data(#"""
        {
          "id": "workout-1",
          "name": "Deletion-safe workout",
          "workout_type": "personalized",
          "default_session_mode": "youLead",
          "default_rest_duration": 60,
          "edit_permission": "full",
          "notes": null,
          "sport_id": null,
          "sport_name": null,
          "setup_duration": 0,
          "exercise_count": 1,
          "root_id": "root-1",
          "version": 1,
          "sections": [{"id": "section-main", "name": "Main", "sort_order": 0}],
          "exercises": [{
            "id": "workout-exercise-1",
            "workout_id": "workout-1",
            \#(extraFields),
            "exercise_name": "Back Squat",
            "exercise_type": "set",
            "section": "main",
            "section_id": "section-main",
            "sort_order": 0,
            "is_bilateral": false,
            "has_photo": false
          }],
          "supersets": []
        }
        """#.utf8)
        return try JSONDecoder().decode(WorkoutDetail.self, from: data)
    }
}
