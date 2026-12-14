import XCTest
@testable import Levitate

/// #1733: adding a slot to a superset must keep the sets, loads and options the
/// update response leaves out, so a session started straight after still offers
/// the pick step.
final class SupersetAssignmentTests: XCTestCase {
    private let slotJSON = #"""
    {
      "id": "slot-1",
      "workout_id": "workout-1",
      "movement_id": "movement-press",
      "movement_name": "Vertical Press",
      "exercise_name": "Vertical Press",
      "exercise_type": "set",
      "section": "main",
      "section_id": "section-main",
      "sort_order": 2,
      "is_bilateral": true,
      "has_photo": false,
      "slot_kind": "movement",
      "default_exercise_id": "ex-barbell",
      "selected_exercise_id": "ex-barbell",
      "options": [
        {"exercise_id": "ex-barbell", "name": "Overhead Press", "equipment_type": "barbell",
         "resistance_type": "weight", "weight_type": "barbell", "is_bilateral": true, "is_custom": false}
      ],
      "sets": [
        {"id": "set-0", "workout_exercise_id": "slot-1", "set_index": 0, "set_type": "working", "reps_lo": 8, "reps_hi": 8,
         "loads": [{"equipment_type": "barbell", "target_weight": 95, "target_weight_unit": "lb"}]}
      ]
    }
    """#

    /// What PUT /my-workouts/{id}/exercises/{exerciseId} returns: the row with
    /// its new superset, no options or slot pick, and empty sets.
    private let updateResponseJSON = #"""
    {
      "id": "slot-1",
      "workout_id": "workout-1",
      "movement_id": "movement-press",
      "movement_name": "Vertical Press",
      "exercise_name": "Vertical Press",
      "exercise_type": "set",
      "section": "main",
      "section_id": "section-main",
      "sort_order": 3,
      "is_bilateral": true,
      "has_photo": false,
      "superset_id": "superset-1",
      "sets": [],
      "alternatives": []
    }
    """#

    private func decode(_ json: String) throws -> WorkoutExercise {
        try JSONDecoder().decode(WorkoutExercise.self, from: Data(json.utf8))
    }

    func testAssigningKeepsTheSlotsSetsLoadsAndOptions() throws {
        let assigned = try decode(slotJSON).assigningSuperset(from: try decode(updateResponseJSON))
        XCTAssertEqual(assigned.supersetId, "superset-1")
        XCTAssertEqual(assigned.sortOrder, 3)
        XCTAssertTrue(assigned.isMovementSlot)
        XCTAssertTrue(assigned.needsSlotPick)
        XCTAssertEqual(assigned.options?.map(\.exerciseId), ["ex-barbell"])
        XCTAssertEqual(assigned.selectedExerciseId, "ex-barbell")
        XCTAssertEqual(assigned.sets?.first?.loads?.first?.targetWeight, 95)
    }

    func testAssignedSlotStillResolvesToItsPickedExercise() throws {
        let assigned = try decode(slotJSON).assigningSuperset(from: try decode(updateResponseJSON))
        let picked = assigned.resolvingSlotSelection()
        XCTAssertEqual(picked.exerciseName, "Overhead Press")
        XCTAssertEqual(picked.slotLoggedName, "Overhead Press")
        XCTAssertEqual(picked.sets?.map(\.targetWeight), [95])
        XCTAssertEqual(picked.supersetId, "superset-1")
    }

    func testRemovingFromASupersetClearsTheMembership() throws {
        var inSuperset = try decode(slotJSON)
        inSuperset.supersetId = "superset-1"
        var response = try decode(updateResponseJSON)
        response.supersetId = nil
        let removed = inSuperset.assigningSuperset(from: response)
        XCTAssertNil(removed.supersetId)
        XCTAssertEqual(removed.options?.count, 1)
    }
}
