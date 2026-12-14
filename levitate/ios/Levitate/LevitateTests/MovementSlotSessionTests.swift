import XCTest
@testable import Levitate

/// ADR 039 Task 5: picking and logging a movement slot's exercise in a session.
final class MovementSlotSessionTests: XCTestCase {
    private let slotJSON = #"""
    {
      "id": "slot-1",
      "workout_id": "workout-1",
      "movement_id": "movement-bench",
      "movement_name": "Bench Press",
      "exercise_name": "Bench Press",
      "exercise_type": "set",
      "section": "main",
      "section_id": "section-main",
      "sort_order": 0,
      "is_bilateral": true,
      "is_optional": true,
      "has_photo": false,
      "slot_kind": "movement",
      "default_exercise_id": "ex-barbell",
      "excluded_exercise_ids": [],
      "selected_exercise_id": "ex-dumbbell",
      "options": [
        {"exercise_id": "ex-barbell", "name": "Bench Press", "equipment_type": "barbell",
         "resistance_type": "weight", "weight_type": "barbell", "is_bilateral": true, "is_custom": false},
        {"exercise_id": "ex-dumbbell", "name": "Single-Arm Bench Press", "equipment_type": "dumbbell",
         "resistance_type": "weight", "weight_type": "dumbbell", "is_bilateral": false, "is_custom": false},
        {"exercise_id": "ex-machine", "name": "Chest Press", "equipment_type": "machine",
         "resistance_type": "machine", "weight_type": null, "is_bilateral": true, "is_custom": false},
        {"exercise_id": "ex-pushup", "name": "Push-Up", "equipment_type": "",
         "resistance_type": "bodyweight", "weight_type": null, "is_bilateral": true, "is_custom": true}
      ],
      "sets": [
        {"id": "set-0", "workout_exercise_id": "slot-1", "set_index": 0, "set_type": "working", "reps_lo": 8, "reps_hi": 8,
         "target_rir_lo": 1, "target_rir_hi": 3,
         "loads": [{"equipment_type": "barbell", "target_weight": 135, "target_weight_unit": "lb"},
                   {"equipment_type": "dumbbell", "target_weight": 20, "target_weight_unit": "kg"}]},
        {"id": "set-1", "workout_exercise_id": "slot-1", "set_index": 1, "set_type": "working", "reps_lo": 8, "reps_hi": 8,
         "loads": [{"equipment_type": "barbell", "target_weight": 145, "target_weight_unit": "lb"}]}
      ]
    }
    """#

    private func slot() throws -> WorkoutExercise {
        try JSONDecoder().decode(WorkoutExercise.self, from: Data(slotJSON.utf8))
    }

    private func option(_ id: String) throws -> MovementSlotOption {
        try XCTUnwrap(try slot().options?.first { $0.exerciseId == id })
    }

    private func lastSet(name: String, weight: Double, unit: String) throws -> SetLog {
        try JSONDecoder().decode(SetLog.self, from: Data(#"""
        {"id": "log-1", "exercise_id": "slot-1", "history_key": "name:\#(name.lowercased())", "movement_name": "\#(name)",
         "set_number": 1, "weight": \#(weight), "weight_unit": "\#(unit)", "reps": 8}
        """#.utf8))
    }

    // MARK: Resolving a pick

    func testPickingAnOptionMakesTheSlotRunAsThatExercise() throws {
        let picked = try slot().resolvingSlot(choosing: try option("ex-barbell"))
        XCTAssertEqual(picked.id, "slot-1", "sets still log against the slot")
        XCTAssertEqual(picked.chosenExerciseId, "ex-barbell")
        XCTAssertEqual(picked.exerciseName, "Bench Press")
        XCTAssertEqual(picked.resistanceType, "weight")
        XCTAssertEqual(picked.weightType, "barbell")
        XCTAssertEqual(picked.sets?.map(\.targetWeight), [135, 145])
        XCTAssertEqual(picked.sets?.map(\.targetWeightUnit), ["lb", "lb"])
        XCTAssertTrue(picked.isMovementSlot)
        XCTAssertEqual(picked.displayName, "Bench Press (Barbell)")
        XCTAssertEqual(picked.slotSubtitle, "Any Bench Press")
    }

    func testSwitchingMovesTheTargetToTheChosenEquipmentsLoad() throws {
        let barbell = try slot().resolvingSlot(choosing: try option("ex-barbell"))
        let dumbbell = barbell.resolvingSlot(choosing: try option("ex-dumbbell"))
        XCTAssertEqual(dumbbell.chosenExerciseId, "ex-dumbbell")
        XCTAssertFalse(dumbbell.isBilateral)
        XCTAssertEqual(dumbbell.sets?[0].targetWeight, 20)
        XCTAssertEqual(dumbbell.sets?[0].targetWeightUnit, "kg")
        XCTAssertNil(dumbbell.sets?[1].targetWeight, "no dumbbell load on set 2")
        XCTAssertEqual(dumbbell.sets?[1].loads?.count, 1, "the loads stay for switching back")

        let target = PrescribedTarget.resolve(for: dumbbell, setIndex: 0, weightUnit: "lb")
        XCTAssertEqual(target?.weight, PrescribedTarget.convert(20, from: "kg", to: "lb"))
        XCTAssertEqual(target?.repsLo, 8)
    }

    func testSessionStartPreselectsTheServersSelection() throws {
        let start = try slot().resolvingSlotSelection()
        XCTAssertEqual(start.chosenExerciseId, "ex-dumbbell")
        XCTAssertEqual(start.resolvingSlotSelection().chosenExerciseId, "ex-dumbbell", "resolving again keeps the pick")
        let switched = start.resolvingSlot(choosing: try option("ex-machine"))
        XCTAssertEqual(switched.resolvingSlotSelection().chosenExerciseId, "ex-machine")
    }

    func testSelectionFallsBackToTheFirstOption() throws {
        var unselected = try slot()
        unselected.selectedExerciseId = nil
        XCTAssertEqual(unselected.resolvingSlotSelection().chosenExerciseId, "ex-barbell")
        unselected.options = []
        XCTAssertNil(unselected.resolvingSlotSelection().chosenExerciseId, "a slot with no options runs as itself")
    }

    func testPlainExercisesAreUntouched() throws {
        let plain = try JSONDecoder().decode(WorkoutExercise.self, from: Data(#"""
        {"id": "ex-1", "workout_id": "w", "movement_id": null, "movement_name": "Row", "exercise_name": "Row",
         "exercise_type": "set", "section": "main", "section_id": null, "sort_order": 0, "is_bilateral": true,
         "has_photo": false}
        """#.utf8))
        XCTAssertNil(plain.resolvingSlotSelection().chosenExerciseId)
        XCTAssertNil(plain.slotSubtitle)
    }

    // MARK: Picker grouping

    func testOptionsGroupByEquipment() throws {
        let groups = MovementSlotPicker.groups(try slot().options ?? [])
        XCTAssertEqual(groups.map(\.title), ["Barbell", "Dumbbell", "Machine", "No Equipment"])
        XCTAssertEqual(groups.first?.options.map(\.exerciseId), ["ex-barbell"])
    }

    // MARK: Weight pre-fill

    func testPrefillUsesTheChosenEquipmentsLoadConverted() throws {
        let dumbbell = try slot().resolvingSlot(choosing: try option("ex-dumbbell"))
        let last = try lastSet(name: "Single-Arm Bench Press", weight: 50, unit: "lb")
        XCTAssertEqual(MovementSlotPrefill.weightText(for: dumbbell, setIndex: 0, weightUnit: "kg", lastLogged: last), "20")
        XCTAssertEqual(MovementSlotPrefill.weightText(for: dumbbell, setIndex: 0, weightUnit: "lb", lastLogged: last), "44.09")
    }

    func testPrefillFallsBackToTheLastWeightForThatExercise() throws {
        let dumbbell = try slot().resolvingSlot(choosing: try option("ex-dumbbell"))
        let last = try lastSet(name: "Single-Arm Bench Press", weight: 50, unit: "lb")
        XCTAssertEqual(MovementSlotPrefill.weightText(for: dumbbell, setIndex: 1, weightUnit: "lb", lastLogged: last), "50")
        XCTAssertEqual(MovementSlotPrefill.weightText(for: dumbbell, setIndex: 1, weightUnit: "lb", lastLogged: nil), "")
    }

    func testHistoryLookupForAPickUsesOnlyThatExercisesName() throws {
        let picked = try slot().resolvingSlot(choosing: try option("ex-dumbbell"))
        let keys = RecentSetsMapper.lookupKeys(for: picked, loggedMovementName: picked.exerciseName)
        XCTAssertEqual(keys.first, "name:single-arm bench press")
        XCTAssertFalse(keys.contains("slot-1"), "the slot's own id would match another exercise's last session")
        XCTAssertFalse(keys.contains("movement:movement-bench"))
        XCTAssertFalse(keys.contains("name:bench press"))
    }

    // MARK: Guided counter

    func testAnUnpickedSlotCountsAsOneExercise() throws {
        let unpicked = WorkoutSlot.single(try slot())
        XCTAssertTrue(try slot().needsSlotPick)
        XCTAssertEqual(unpicked.guidedUnitCount, 1)
        let unilateral = WorkoutSlot.single(try slot().resolvingSlot(choosing: try option("ex-dumbbell")))
        XCTAssertEqual(unilateral.guidedUnitCount, 2, "picking a unilateral exercise adds its second side")
        XCTAssertFalse(try slot().resolvingSlot(choosing: try option("ex-dumbbell")).needsSlotPick)
    }

    func testReplacingASlotUpdatesTheGuidedTotal() throws {
        var state = GuidedWorkoutSkipState(slots: [.single(try slot())], sections: [])
        XCTAssertEqual(state.totalUnits, 1)
        state.replaceSlot(at: 0, with: .single(try slot().resolvingSlot(choosing: try option("ex-dumbbell"))))
        XCTAssertEqual(state.totalUnits, 2)
        state.replaceSlot(at: 5, with: .single(try slot()))
        XCTAssertEqual(state.slots.count, 1)
    }

    // MARK: Logging

    func testSetLogCarriesTheChosenExercise() throws {
        var input = SetLogInput(exerciseID: "slot-1", movementName: "Single-Arm Bench Press", setNumber: 1,
                                weight: 20, weightUnit: "kg", reps: 8, durationSeconds: nil, distance: nil,
                                distanceUnit: nil, bandBrand: nil, bandColor: nil, rir: 2, rirRight: nil,
                                weightRight: nil, repsRight: nil, durationRight: nil, distanceRight: nil)
        var json = try JSONSerialization.jsonObject(with: JSONEncoder().encode(input)) as? [String: Any]
        XCTAssertNil(json?["chosen_exercise_id"], "a plain set sends no choice")
        input.chosenExerciseID = "ex-dumbbell"
        json = try JSONSerialization.jsonObject(with: JSONEncoder().encode(input)) as? [String: Any]
        XCTAssertEqual(json?["chosen_exercise_id"] as? String, "ex-dumbbell")
        XCTAssertEqual(json?["movement_name"] as? String, "Single-Arm Bench Press")
    }

    func testLoggedSetSnapshotsThePick() throws {
        let picked = try slot().resolvingSlot(choosing: try option("ex-machine"))
        XCTAssertEqual(picked.slotLoggedName, "Chest Press")
        XCTAssertNil(try slot().slotLoggedName, "an unpicked slot logs under the movement, as old clients do")
    }

    // MARK: YouTube search

    private func searchQuery(_ exercise: WorkoutExercise) throws -> String? {
        let url = try XCTUnwrap(exercise.youtubeSearchURL)
        return URLComponents(url: url, resolvingAgainstBaseURL: false)?
            .queryItems?.first { $0.name == "search_query" }?.value
    }

    func testPickedSlotSearchesYouTubeForTheExerciseNotTheMovement() throws {
        let picked = try slot().resolvingSlot(choosing: try option("ex-dumbbell"))
        XCTAssertEqual(try searchQuery(picked), "Single-Arm Bench Press (Dumbbell)")
        let machine = try slot().resolvingSlot(choosing: try option("ex-machine"))
        XCTAssertEqual(try searchQuery(machine), "Chest Press")
    }

    func testUnpickedSlotSearchesYouTubeForTheMovement() throws {
        XCTAssertEqual(try searchQuery(try slot()), "Bench Press")
    }

    func testPlainExerciseSearchesYouTubeForItsOwnName() throws {
        var json = try XCTUnwrap(try JSONSerialization.jsonObject(with: Data(slotJSON.utf8)) as? [String: Any])
        json["slot_kind"] = nil
        json["options"] = nil
        json["movement_name"] = "Horizontal Push"
        json["exercise_name"] = "Incline Bench Press"
        json["resistance_type"] = "weight"
        json["weight_type"] = "dumbbell"
        let plain = try JSONDecoder().decode(WorkoutExercise.self, from: JSONSerialization.data(withJSONObject: json))
        XCTAssertEqual(try searchQuery(plain), "Incline Bench Press (Dumbbell)")
    }
}
