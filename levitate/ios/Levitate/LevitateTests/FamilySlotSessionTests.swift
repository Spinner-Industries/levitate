import XCTest
@testable import Levitate

/// ADR 040 Task 4: picking a family slot's equipment in a session, adding an
/// equipment version mid-workout, and history by equipment.
final class FamilySlotSessionTests: XCTestCase {
    private let slotJSON = #"""
    {
      "id": "slot-1",
      "workout_id": "workout-1",
      "movement_id": "movement-hinge",
      "movement_name": "Hip Hinge",
      "exercise_name": "Deadlift",
      "exercise_type": "set",
      "section": "main",
      "section_id": "section-main",
      "sort_order": 0,
      "is_bilateral": true,
      "is_optional": false,
      "has_photo": false,
      "slot_kind": "family",
      "family_id": "family-deadlift",
      "default_exercise_id": "ex-barbell",
      "excluded_exercise_ids": ["ex-kettlebell"],
      "selected_exercise_id": "ex-dumbbell",
      "options": [
        {"exercise_id": "ex-barbell", "name": "Deadlift", "equipment_type": "barbell",
         "resistance_type": "weight", "weight_type": "barbell", "is_bilateral": true, "is_custom": false},
        {"exercise_id": "ex-dumbbell", "name": "Deadlift", "equipment_type": "dumbbell",
         "resistance_type": "weight", "weight_type": "dumbbell", "is_bilateral": true, "is_custom": false},
        {"exercise_id": "ex-band", "name": "Deadlift", "equipment_type": "",
         "resistance_type": "band", "weight_type": null, "is_bilateral": true, "is_custom": true}
      ],
      "sets": [
        {"id": "set-0", "workout_exercise_id": "slot-1", "set_index": 0, "set_type": "working", "reps_lo": 5, "reps_hi": 5,
         "loads": [{"equipment_type": "barbell", "target_weight": 225, "target_weight_unit": "lb"},
                   {"equipment_type": "dumbbell", "target_weight": 32.5, "target_weight_unit": "kg"}]},
        {"id": "set-1", "workout_exercise_id": "slot-1", "set_index": 1, "set_type": "working", "reps_lo": 5, "reps_hi": 5,
         "loads": [{"equipment_type": "barbell", "target_weight": 235, "target_weight_unit": "lb"}]}
      ]
    }
    """#

    private func slot() throws -> WorkoutExercise {
        try JSONDecoder().decode(WorkoutExercise.self, from: Data(slotJSON.utf8))
    }

    private func option(_ id: String) throws -> MovementSlotOption {
        try XCTUnwrap(try slot().options?.first { $0.exerciseId == id })
    }

    private func setLog(name: String, equipment: String?, chosen: String?, exerciseName: String? = nil) throws -> SetLog {
        let equipmentJSON = equipment.map { #""\#($0)""# } ?? "null"
        let chosenJSON = chosen.map { #""\#($0)""# } ?? "null"
        let exerciseNameJSON = exerciseName.map { #""\#($0)""# } ?? "null"
        return try JSONDecoder().decode(SetLog.self, from: Data(#"""
        {"id": "log-\#(UUID().uuidString)", "exercise_id": "slot-1", "history_key": "name:\#(name.lowercased())",
         "movement_name": "\#(name)", "set_number": 1, "weight": 100, "weight_unit": "lb", "reps": 5,
         "equipment_type": \#(equipmentJSON), "chosen_exercise_id": \#(chosenJSON), "exercise_name": \#(exerciseNameJSON)}
        """#.utf8))
    }

    private func created(id: String, weightType: String) throws -> Exercise {
        try JSONDecoder().decode(Exercise.self, from: Data(#"""
        {"id": "\#(id)", "name": "Deadlift", "movement_id": "movement-hinge", "movement_name": "Hip Hinge",
         "exercise_type": "set", "resistance_type": "weight", "weight_type": "\#(weightType)", "is_bilateral": true,
         "is_custom": true, "catalog_status": "private", "created_at": "2026-10-16T00:00:00Z",
         "family_id": "family-deadlift", "family_name": "Deadlift"}
        """#.utf8))
    }

    // MARK: Picking equipment

    func testAFamilySlotOpensOnThePreselectedEquipment() throws {
        let slot = try slot()
        XCTAssertTrue(slot.needsSlotPick)
        XCTAssertEqual(slot.displayName, "Deadlift — any equipment")
        XCTAssertNil(slot.slotSubtitle, "a family slot's title already names it")

        let resolved = slot.resolvingSlotSelection()
        XCTAssertEqual(resolved.chosenExerciseId, "ex-dumbbell")
        XCTAssertFalse(resolved.needsSlotPick)
        XCTAssertEqual(resolved.displayName, "Deadlift — Dumbbell")
        XCTAssertEqual(resolved.familyId, "family-deadlift")
        XCTAssertEqual(resolved.sets?[0].targetWeight, 32.5)
        XCTAssertEqual(resolved.sets?[0].targetWeightUnit, "kg")
        XCTAssertEqual(resolved.slotLoggedName, "Deadlift")
    }

    func testSwitchingEquipmentMovesTheTargetWeight() throws {
        let barbell = try slot().resolvingSlotSelection().resolvingSlot(choosing: try option("ex-barbell"))
        XCTAssertEqual(barbell.chosenExerciseId, "ex-barbell")
        XCTAssertEqual(barbell.displayName, "Deadlift — Barbell")
        XCTAssertEqual(barbell.sets?.map(\.targetWeight), [225, 235])
        XCTAssertEqual(try slot().resolvingSlot(choosing: try option("ex-band")).displayName, "Deadlift — Band")
    }

    func testPickerRowsNameEquipmentWithItsLoad() throws {
        let slot = try slot()
        XCTAssertEqual(MovementSlotPicker.rowTitle(try option("ex-barbell"), in: slot, setIndex: 0), "Barbell · 225 lb")
        XCTAssertEqual(MovementSlotPicker.rowTitle(try option("ex-barbell"), in: slot, setIndex: 1), "Barbell · 235 lb")
        XCTAssertEqual(MovementSlotPicker.rowTitle(try option("ex-dumbbell"), in: slot, setIndex: 0), "Dumbbell · 32.5 kg")
        XCTAssertEqual(MovementSlotPicker.rowTitle(try option("ex-dumbbell"), in: slot, setIndex: 1), "Dumbbell",
                       "no load on that set for that equipment")
        XCTAssertEqual(MovementSlotPicker.rowTitle(try option("ex-barbell"), in: slot, setIndex: 5), "Barbell · 235 lb",
                       "past the prescription, the last working set's load")
        XCTAssertEqual(MovementSlotPicker.rowTitle(try option("ex-band"), in: slot, setIndex: 0), "Band")
    }

    func testAMovementSlotsRowsKeepTheirNames() throws {
        var movement = try slot()
        movement.slotKind = "movement"
        XCTAssertEqual(MovementSlotPicker.rowTitle(try option("ex-barbell"), in: movement, setIndex: 0), "Deadlift")
    }

    // MARK: Adding an equipment version mid-workout

    func testANewVersionIsSelectableAtOnce() throws {
        let slot = try slot().resolvingSlotSelection()
        let (updated, pick) = FamilySlotVersions.apply(.created(try created(id: "ex-trap", weightType: "trap_bar")), to: slot)
        XCTAssertEqual(pick?.exerciseId, "ex-trap")
        XCTAssertEqual(pick?.equipmentType, "trap_bar")
        XCTAssertEqual(updated.options?.map(\.exerciseId), ["ex-barbell", "ex-dumbbell", "ex-band", "ex-trap"])

        let picked = updated.resolvingSlot(choosing: try XCTUnwrap(pick))
        XCTAssertEqual(picked.chosenExerciseId, "ex-trap")
        XCTAssertEqual(picked.displayName, "Deadlift — Trap Bar")
        XCTAssertEqual(picked.options?.count, 4, "the new version stays offered after the pick")
    }

    func testAnExistingVersionIsPickedOrReportedHidden() throws {
        let slot = try slot()
        let existing = FamilySlotVersions.apply(.exists(resistanceType: "weight", weightType: "barbell"), to: slot)
        XCTAssertEqual(existing.pick?.exerciseId, "ex-barbell")
        XCTAssertEqual(existing.slot.options?.count, 3)
        XCTAssertNil(FamilySlotVersions.apply(.exists(resistanceType: "weight", weightType: "kettlebell"), to: slot).pick,
                     "the hidden kettlebell version can't be picked")
        XCTAssertEqual(FamilySlotVersions.apply(.exists(resistanceType: "band", weightType: nil), to: slot).pick?.exerciseId, "ex-band")
    }

    func testTheNewVersionCopiesThePickedOne() throws {
        let slot = try slot()
        XCTAssertEqual(FamilySlotVersions.sourceExerciseId(of: slot), "ex-dumbbell", "the preselection before a pick")
        XCTAssertEqual(FamilySlotVersions.sourceExerciseId(of: slot.resolvingSlot(choosing: try option("ex-band"))), "ex-band")
    }

    func testOnlyFreeWeightsSendAWeightType() {
        XCTAssertEqual(EquipmentVersionOutcome.weightType(resistanceType: "weight", weightType: "trap_bar"), "trap_bar")
        XCTAssertNil(EquipmentVersionOutcome.weightType(resistanceType: "machine", weightType: "barbell"))
    }

    func testOutcomeMessages() throws {
        XCTAssertEqual(EquipmentVersionOutcome.created(try created(id: "ex-trap", weightType: "trap_bar")).message,
                       "\"Deadlift (Trap Bar)\" was added to My Exercises.")
        XCTAssertEqual(EquipmentVersionOutcome.exists(resistanceType: "weight", weightType: "barbell").message,
                       FamilySlotCopy.existingVersion)
    }

    // MARK: History by equipment

    func testHistoryIsThePickedEquipmentsOnly() throws {
        let history = [
            try setLog(name: "Deadlift", equipment: "barbell", chosen: "ex-barbell"),
            try setLog(name: "Deadlift", equipment: "dumbbell", chosen: "ex-dumbbell"),
            try setLog(name: "Deadlift", equipment: nil, chosen: nil),
        ]
        let dumbbell = try slot().resolvingSlotSelection()
        XCTAssertEqual(FamilySlotHistory.sets(history, for: dumbbell).map(\.chosenExerciseID), ["ex-dumbbell"])
        XCTAssertEqual(FamilySlotHistory.sets(history, for: try slot()).count, 3, "unpicked: unfiltered")

        var plain = try slot()
        plain.slotKind = "exercise"
        XCTAssertEqual(FamilySlotHistory.sets(history, for: plain).count, 3)
    }

    func testHistoryShowsEachSetUnderItsOwnEquipment() throws {
        XCTAssertEqual(try setLog(name: "Deadlift", equipment: "barbell", chosen: "ex-barbell").displayName, "Deadlift (Barbell)")
        XCTAssertEqual(try setLog(name: "Deadlift", equipment: "machine", chosen: "ex-m").displayName, "Deadlift (Machine)")
        XCTAssertEqual(try setLog(name: "Dumbbell Bench Press", equipment: "dumbbell", chosen: "ex-d").displayName,
                       "Dumbbell Bench Press", "a name that already says its equipment")
        XCTAssertEqual(try setLog(name: "Deadlift", equipment: nil, chosen: nil).displayName, "Deadlift")
        XCTAssertEqual(try setLog(name: "x", equipment: "dumbbell", chosen: "ex-d", exerciseName: "Deadlift").displayName,
                       "Deadlift (Dumbbell)")

        let log = try JSONDecoder().decode(WorkoutLogDetail.self, from: Data(#"""
        {"id": "wl-1", "workout_name": "Pull", "exercise_notes": [], "date": "2026-10-16", "duration_seconds": 600, "session_mode": "youLead", "created_at": "2026-10-16T00:00:00Z",
         "sets": [
           {"id": "s1", "movement_name": "Deadlift", "set_number": 1, "weight_unit": "lb", "equipment_type": "barbell"},
           {"id": "s2", "movement_name": "Deadlift", "set_number": 1, "weight_unit": "kg", "equipment_type": "dumbbell"}
         ]}
        """#.utf8))
        XCTAssertEqual(log.setsByMovement.map(\.0), ["Deadlift (Barbell)", "Deadlift (Dumbbell)"])
    }
}
