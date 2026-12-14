import XCTest
@testable import Levitate

/// The catalog exercise a mid-workout Flag action reports.
final class WorkoutExerciseFlagTests: XCTestCase {
    private func row(catalogId: String?) throws -> WorkoutExercise {
        let id = catalogId.map { "\"\($0)\"" } ?? "null"
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(#"""
        {"id": "row-1", "workout_id": "workout-1", "movement_id": "movement-row", "movement_name": "Row",
         "exercise_name": "Row", "exercise_type": "set", "section": "main", "section_id": "section-main",
         "sort_order": 0, "is_bilateral": true, "has_photo": false, "slot_kind": "exercise",
         "resistance_type": "weight", "weight_type": "dumbbell", "catalog_exercise_id": \#(id)}
        """#.utf8))
    }

    private func slot() throws -> WorkoutExercise {
        try JSONDecoder().decode(WorkoutExercise.self, from: Data(#"""
        {"id": "slot-1", "workout_id": "workout-1", "movement_id": "movement-bench", "movement_name": "Bench Press",
         "exercise_name": "Bench Press", "exercise_type": "set", "section": "main", "section_id": "section-main",
         "sort_order": 0, "is_bilateral": true, "has_photo": false, "slot_kind": "movement",
         "selected_exercise_id": "ex-dumbbell",
         "options": [
           {"exercise_id": "ex-barbell", "name": "Bench Press", "equipment_type": "barbell",
            "resistance_type": "weight", "weight_type": "barbell", "is_bilateral": true, "is_custom": false},
           {"exercise_id": "ex-dumbbell", "name": "Single-Arm Bench Press", "equipment_type": "dumbbell",
            "resistance_type": "weight", "weight_type": "dumbbell", "is_bilateral": false, "is_custom": false},
           {"exercise_id": "ex-pushup", "name": "Push-Up", "equipment_type": "",
            "resistance_type": "bodyweight", "weight_type": null, "is_bilateral": true, "is_custom": true}
         ]}
        """#.utf8))
    }

    func testPlainRowFlagsItsCatalogExercise() throws {
        XCTAssertEqual(ExerciseFlagging.exerciseId(toFlag: try row(catalogId: "ex-row")), "ex-row")
    }

    func testRowWithoutCatalogExerciseHasNoFlag() throws {
        XCTAssertNil(ExerciseFlagging.exerciseId(toFlag: try row(catalogId: nil)))
    }

    func testPickedMovementSlotFlagsThePickedOption() throws {
        let slot = try slot()
        let option = try XCTUnwrap(slot.options?.first { $0.exerciseId == "ex-barbell" })
        XCTAssertEqual(ExerciseFlagging.exerciseId(toFlag: slot.resolvingSlot(choosing: option)), "ex-barbell")
        // The preselection counts as a pick once the session resolves it.
        XCTAssertEqual(ExerciseFlagging.exerciseId(toFlag: slot.resolvingSlotSelection()), "ex-dumbbell")
    }

    func testUnpickedSlotHasNoFlag() throws {
        XCTAssertNil(ExerciseFlagging.exerciseId(toFlag: try slot()))
    }

    func testSlotPickedOnACustomOptionHasNoFlag() throws {
        let slot = try slot()
        let option = try XCTUnwrap(slot.options?.first { $0.exerciseId == "ex-pushup" })
        XCTAssertNil(ExerciseFlagging.exerciseId(toFlag: slot.resolvingSlot(choosing: option)))
    }
}
