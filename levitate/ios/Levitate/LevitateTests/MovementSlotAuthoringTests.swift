import XCTest
@testable import Levitate

/// ADR 039 Task 4: authoring movement slots ("Any <movement>").
final class MovementSlotAuthoringTests: XCTestCase {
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
      "is_optional": false,
      "has_photo": false,
      "slot_kind": "movement",
      "default_exercise_id": "ex-dumbbell",
      "excluded_exercise_ids": ["ex-machine"],
      "selected_exercise_id": "ex-barbell",
      "options": [
        {"exercise_id": "ex-barbell", "name": "Barbell Bench Press", "equipment_type": "barbell",
         "resistance_type": "weight", "weight_type": "barbell", "is_bilateral": true, "is_custom": false},
        {"exercise_id": "ex-dumbbell", "name": "Dumbbell Bench Press", "equipment_type": "dumbbell",
         "resistance_type": "weight", "weight_type": "dumbbell", "is_bilateral": true, "is_custom": false}
      ],
      "sets": [
        {"id": "set-0", "workout_exercise_id": "slot-1", "set_index": 0, "set_type": "warmup", "reps_lo": 10, "reps_hi": 10,
         "loads": [{"equipment_type": "barbell", "target_weight": 95, "target_weight_unit": "lb"}]},
        {"id": "set-1", "workout_exercise_id": "slot-1", "set_index": 1, "set_type": "working", "reps_lo": 6, "reps_hi": 8,
         "target_rir_lo": 1, "target_rir_hi": 2,
         "loads": [{"equipment_type": "barbell", "target_weight": 135, "target_weight_unit": "lb"},
                   {"equipment_type": "dumbbell", "target_weight": 22.5, "target_weight_unit": "kg"}]},
        {"id": "set-2", "workout_exercise_id": "slot-1", "set_index": 2, "set_type": "working", "reps_lo": 6, "reps_hi": 8,
         "loads": [{"equipment_type": "barbell", "target_weight": 145, "target_weight_unit": "lb"},
                   {"equipment_type": "dumbbell", "target_weight": 25, "target_weight_unit": "kg"}]}
      ]
    }
    """#

    private func decodeSlot() throws -> WorkoutExercise {
        try JSONDecoder().decode(WorkoutExercise.self, from: Data(slotJSON.utf8))
    }

    private func plainExercise() throws -> WorkoutExercise {
        try JSONDecoder().decode(WorkoutExercise.self, from: Data(#"""
        {"id": "ex-1", "workout_id": "workout-1", "movement_id": null, "movement_name": "Row",
         "exercise_name": "Row", "exercise_type": "set", "section": "main", "section_id": null,
         "sort_order": 1, "is_bilateral": true, "has_photo": false}
        """#.utf8))
    }

    private func group(_ kind: String) throws -> Superset {
        try JSONDecoder().decode(Superset.self, from: Data(#"""
        {"id": "group-1", "workout_id": "workout-1", "name": "", "section": "main", "section_id": null,
         "sort_order": 0, "rounds": 1, "group_kind": "\#(kind)", "is_optional": false,
         "rest_between_exercises_sec": 0, "rest_after_round_sec": 0}
        """#.utf8))
    }

    // MARK: Decoding

    func testDecodesASlotWithLoadsHiddenExercisesAndOptions() throws {
        let slot = try decodeSlot()
        XCTAssertTrue(slot.isMovementSlot)
        XCTAssertEqual(slot.defaultExerciseId, "ex-dumbbell")
        XCTAssertEqual(slot.excludedExerciseIds, ["ex-machine"])
        XCTAssertEqual(slot.selectedExerciseId, "ex-barbell")
        XCTAssertEqual(slot.options?.map(\.equipmentType), ["barbell", "dumbbell"])
        XCTAssertEqual(slot.sets?[1].loads, [
            WorkoutExerciseSetLoad(equipmentType: "barbell", targetWeight: 135, targetWeightUnit: "lb"),
            WorkoutExerciseSetLoad(equipmentType: "dumbbell", targetWeight: 22.5, targetWeightUnit: "kg"),
        ])
        XCTAssertEqual(slot.displayName, "Any Bench Press")
    }

    func testAnExerciseWithoutSlotFieldsIsNotASlot() throws {
        let plain = try plainExercise()
        XCTAssertFalse(plain.isMovementSlot)
        XCTAssertNil(plain.options)
        XCTAssertEqual(plain.displayName, "Row")
    }

    // MARK: Equipment

    func testEquipmentTypeMatchesTheServerVocabulary() {
        XCTAssertEqual(MovementSlotEquipment.type(resistanceType: "weight", weightType: "dumbbell"), "dumbbell")
        XCTAssertEqual(MovementSlotEquipment.type(resistanceType: "weight", weightType: nil), "")
        XCTAssertEqual(MovementSlotEquipment.type(resistanceType: "machine", weightType: "plate_loaded"), "machine")
        XCTAssertEqual(MovementSlotEquipment.type(resistanceType: "barbell", weightType: nil), "barbell")
        XCTAssertEqual(MovementSlotEquipment.type(resistanceType: "cable", weightType: nil), "cable_pulley")
        XCTAssertEqual(MovementSlotEquipment.type(resistanceType: "bodyweight", weightType: nil), "")
        XCTAssertEqual(MovementSlotEquipment.label("cable_pulley"), "Cable Pulley")
        XCTAssertEqual(MovementSlotEquipment.label("barbell"), "Barbell")
    }

    // MARK: Draft round-trip

    func testLoadsRoundTripPerEquipmentAndPerSet() throws {
        let draft = MovementSlotDraft(exercise: try decodeSlot())
        XCTAssertEqual(draft.sets.count, 3)
        XCTAssertEqual(draft.unit(for: "dumbbell"), "kg")
        XCTAssertEqual(draft.weightText(equipment: "barbell", setID: draft.sets[2].id), "145")
        XCTAssertEqual(draft.weightText(equipment: "dumbbell", setID: draft.sets[0].id), "")

        let bodies = draft.setBodies()
        XCTAssertEqual(bodies.map(\.set_index), [0, 1, 2])
        XCTAssertEqual(bodies.map(\.set_type), ["warmup", "working", "working"])
        XCTAssertEqual(bodies[1].reps_lo, 6)
        XCTAssertEqual(bodies[1].reps_hi, 8)
        XCTAssertEqual(bodies[1].target_rir_lo, 1)
        XCTAssertEqual(bodies[0].loads, [WorkoutExerciseSetLoadBody(equipment_type: "barbell", target_weight: 95, target_weight_unit: "lb")])
        XCTAssertEqual(bodies[2].loads, [
            WorkoutExerciseSetLoadBody(equipment_type: "barbell", target_weight: 145, target_weight_unit: "lb"),
            WorkoutExerciseSetLoadBody(equipment_type: "dumbbell", target_weight: 25, target_weight_unit: "kg"),
        ])
    }

    func testEditingOneLoadChangesOnlyThatEquipmentAndSet() throws {
        var draft = MovementSlotDraft(exercise: try decodeSlot())
        draft.setWeightText("150", equipment: "barbell", setID: draft.sets[2].id)
        draft.setWeightText("", equipment: "dumbbell", setID: draft.sets[1].id)
        draft.setUnit("lb", for: "dumbbell")
        let bodies = draft.setBodies()
        XCTAssertEqual(bodies[1].loads.map(\.equipment_type), ["barbell"], "a blank weight means no load for that set")
        XCTAssertEqual(bodies[2].loads, [
            WorkoutExerciseSetLoadBody(equipment_type: "barbell", target_weight: 150, target_weight_unit: "lb"),
            WorkoutExerciseSetLoadBody(equipment_type: "dumbbell", target_weight: 25, target_weight_unit: "lb"),
        ])
    }

    func testAddingASetCopiesTheLastRowAndItsLoads() throws {
        var draft = MovementSlotDraft(exercise: try decodeSlot())
        draft.addSet()
        let bodies = draft.setBodies()
        XCTAssertEqual(bodies.count, 4)
        XCTAssertEqual(bodies[3].set_index, 3)
        XCTAssertEqual(bodies[3].loads, bodies[2].loads)
        draft.removeSets(at: IndexSet(integer: 0))
        XCTAssertEqual(draft.setBodies().map(\.set_index), [0, 1, 2])
        XCTAssertEqual(draft.setBodies()[0].set_type, "working")
    }

    func testANewSlotStartsWithThreeWorkingSetsAndNoLoads() {
        let draft = MovementSlotDraft()
        XCTAssertEqual(draft.setBodies().map(\.set_type), ["working", "working", "working"])
        XCTAssertTrue(draft.setBodies().allSatisfy { $0.loads.isEmpty })
        XCTAssertNil(draft.defaultExerciseId)
        XCTAssertTrue(draft.hiddenExerciseIds.isEmpty)
    }

    // MARK: Hidden exercises and default

    private let exercises = [
        MovementSlotExercise(id: "ex-barbell", name: "Barbell Bench Press", equipmentType: "barbell", isCustom: false),
        MovementSlotExercise(id: "ex-dumbbell", name: "Dumbbell Bench Press", equipmentType: "dumbbell", isCustom: false),
        MovementSlotExercise(id: "ex-machine", name: "Machine Chest Press", equipmentType: "machine", isCustom: false),
        MovementSlotExercise(id: "ex-pushup", name: "Push-Up", equipmentType: "", isCustom: false),
    ]

    func testHiddenExercisesRoundTrip() throws {
        var draft = MovementSlotDraft(exercise: try decodeSlot())
        XCTAssertEqual(draft.hiddenExerciseIds, ["ex-machine"])
        draft.toggleHidden("ex-barbell")
        draft.toggleHidden("ex-machine")
        XCTAssertEqual(draft.excludedExerciseIds, ["ex-barbell"])
    }

    func testHidingTheDefaultClearsIt() throws {
        var draft = MovementSlotDraft(exercise: try decodeSlot())
        draft.toggleHidden("ex-dumbbell")
        XCTAssertNil(draft.defaultExerciseId)
    }

    func testLoadsListEveryEquipmentAmongVisibleExercisesAndAnyAlreadyLoaded() throws {
        var draft = MovementSlotDraft()
        XCTAssertEqual(draft.equipmentTypes(exercises: exercises), ["barbell", "dumbbell", "machine"],
                       "no-equipment exercises get no load row")
        draft.toggleHidden("ex-machine")
        XCTAssertEqual(draft.equipmentTypes(exercises: exercises), ["barbell", "dumbbell"])

        var loaded = MovementSlotDraft(exercise: try decodeSlot())
        loaded.toggleHidden("ex-dumbbell")
        XCTAssertEqual(loaded.equipmentTypes(exercises: exercises), ["barbell", "dumbbell"],
                       "an equipment type with loads stays visible so they can be cleared")
    }

    // MARK: Request body

    func testBodyEncodesTheSlotFieldsAndAnExplicitNullDefault() throws {
        var draft = MovementSlotDraft(exercise: try decodeSlot())
        draft.defaultExerciseId = nil
        let body = MovementSlotBody(movementId: "movement-bench", movementName: "Bench Press", section: "main",
                                    sectionId: "section-main", supersetId: nil, isOptional: true, restDuration: 90,
                                    notes: nil, videoURL: nil, draft: draft)
        let json = try JSONSerialization.jsonObject(with: JSONEncoder().encode(body)) as? [String: Any]
        XCTAssertEqual(json?["slot_kind"] as? String, "movement")
        XCTAssertEqual(json?["exercise_type"] as? String, "set")
        XCTAssertEqual(json?["exercise_name"] as? String, "Bench Press")
        XCTAssertTrue(json?.keys.contains("default_exercise_id") == true)
        XCTAssertTrue(json?["default_exercise_id"] is NSNull, "a cleared default must be sent as null, not omitted")
        XCTAssertEqual(json?["excluded_exercise_ids"] as? [String], ["ex-machine"])
        XCTAssertEqual(json?["is_optional"] as? Bool, true)
        let sets = json?["sets"] as? [[String: Any]]
        let loads = sets?[1]["loads"] as? [[String: Any]]
        XCTAssertEqual(loads?.first?["equipment_type"] as? String, "barbell")
        XCTAssertEqual(loads?.first?["target_weight"] as? Double, 135)
        XCTAssertNil(sets?[1]["target_weight"], "a slot set never carries a single target weight")
    }

    // MARK: Display

    func testLoadsSummaryShowsEachEquipmentsRange() throws {
        XCTAssertEqual(MovementSlotDisplay.loadsSummary(try decodeSlot().sets ?? []), "Barbell 95–145 lb · Dumbbell 22.5–25 kg")
        XCTAssertNil(MovementSlotDisplay.loadsSummary([]))
    }

    // MARK: Groups

    func testASlotCanJoinAChooseOneGroup() throws {
        let slot = try decodeSlot()
        XCTAssertTrue(WorkoutGroupAuthoring.canJoin(try group("choice"), exercise: slot))
        XCTAssertTrue(WorkoutGroupAuthoring.canJoin(try group("superset"), exercise: slot))
        XCTAssertTrue(WorkoutGroupAuthoring.canJoin(try group("choice"), exercise: try plainExercise()))
    }

    func testSlotCopyNeverSaysAlternativeOrChoice() {
        for copy in MovementSlotCopy.all {
            XCTAssertFalse(copy.lowercased().contains("alternative"), copy)
            XCTAssertFalse(copy.lowercased().contains("choice"), copy)
        }
    }
}
