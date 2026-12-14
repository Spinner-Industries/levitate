import XCTest
@testable import Levitate

/// ADR 040 Task 3: authoring family slots ("<Exercise> — any equipment").
final class FamilySlotAuthoringTests: XCTestCase {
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
      "default_exercise_id": "ex-dumbbell",
      "excluded_exercise_ids": ["ex-kettlebell"],
      "sets": [
        {"id": "set-0", "workout_exercise_id": "slot-1", "set_index": 0, "set_type": "working", "reps_lo": 5, "reps_hi": 5,
         "loads": [{"equipment_type": "barbell", "target_weight": 225, "target_weight_unit": "lb"},
                   {"equipment_type": "dumbbell", "target_weight": 32.5, "target_weight_unit": "kg"}]}
      ]
    }
    """#

    private func decodeSlot() throws -> WorkoutExercise {
        try JSONDecoder().decode(WorkoutExercise.self, from: Data(slotJSON.utf8))
    }

    private func exercise(id: String, familyId: String?, weightType: String? = "barbell", resistanceType: String? = "weight",
                          isCustom: Bool = false, exerciseType: String = "set") throws -> Exercise {
        let family = familyId.map { #""family_id": "\#($0)", "family_name": "Deadlift","# } ?? ""
        let weight = weightType.map { #""\#($0)""# } ?? "null"
        let resistance = resistanceType.map { #""\#($0)""# } ?? "null"
        return try JSONDecoder().decode(Exercise.self, from: Data(#"""
        {"id": "\#(id)", "name": "Deadlift", "movement_id": "movement-hinge", "movement_name": "Hip Hinge",
         "exercise_type": "\#(exerciseType)", "suggested_sets": 4, "suggested_reps": 5, \#(family)
         "resistance_type": \#(resistance), "weight_type": \#(weight), "is_bilateral": true,
         "is_custom": \#(isCustom), "catalog_status": "approved", "created_at": "2026-10-16T00:00:00Z"}
        """#.utf8))
    }

    private func families(versions: Int) throws -> [ExerciseFamily] {
        let list = (0..<versions).map { #"{"exercise_id": "ex-\#($0)", "equipment_type": "barbell", "is_custom": false}"# }
        return try JSONDecoder().decode([ExerciseFamily].self, from: Data(#"""
        [{"id": "family-deadlift", "name": "Deadlift", "movement_id": "movement-hinge",
          "versions": [\#(list.joined(separator: ","))]}]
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

    func testDecodesAFamilySlot() throws {
        let slot = try decodeSlot()
        XCTAssertTrue(slot.isFamilySlot)
        XCTAssertTrue(slot.isSlot)
        XCTAssertFalse(slot.isMovementSlot)
        XCTAssertTrue(slot.needsSlotPick, "a family slot is picked in workout mode")
        XCTAssertEqual(slot.familyId, "family-deadlift")
        XCTAssertEqual(slot.displayName, "Deadlift — any equipment")
    }

    func testExercisesAndFamiliesDecode() throws {
        let ex = try exercise(id: "ex-1", familyId: "family-deadlift")
        XCTAssertEqual(ex.familyId, "family-deadlift")
        XCTAssertEqual(ex.familyName, "Deadlift")
        XCTAssertNil(try exercise(id: "ex-2", familyId: nil).familyId, "older servers send no family")

        let family = try families(versions: 2)[0]
        XCTAssertEqual(family.versions.map(\.exerciseId), ["ex-0", "ex-1"])
        XCTAssertEqual(family.versions.first?.equipmentType, "barbell")
    }

    // MARK: The add flow's toggle

    func testTheToggleIsOfferedOnlyForAFamilyWithMoreThanOneVersion() throws {
        let ex = try exercise(id: "ex-1", familyId: "family-deadlift")
        XCTAssertTrue(FamilySlotAuthoring.offersEquipmentChoice(for: ex, families: try families(versions: 2)),
                      "into any group, a Choose one group included (#1816)")
        XCTAssertFalse(FamilySlotAuthoring.offersEquipmentChoice(for: ex, families: try families(versions: 1)),
                       "one version adds a plain exercise as today")
        XCTAssertFalse(FamilySlotAuthoring.offersEquipmentChoice(for: ex, families: []),
                       "until the families load")
        XCTAssertFalse(FamilySlotAuthoring.offersEquipmentChoice(for: try exercise(id: "ex-2", familyId: nil),
                                                                 families: try families(versions: 2)))
        XCTAssertFalse(FamilySlotAuthoring.offersEquipmentChoice(for: try exercise(id: "ex-3", familyId: "family-deadlift", exerciseType: "timer"),
                                                                 families: try families(versions: 2)))
    }

    func testAddingCreatesAFamilySlotWithTheSuggestedSetsAndNoLoads() throws {
        let body = FamilySlotAuthoring.body(for: try exercise(id: "ex-1", familyId: "family-deadlift"), section: "Main",
                                            sectionId: "section-main", supersetId: nil, setCount: 4, reps: 5,
                                            restDuration: 120, notes: "Brace", videoURL: nil)
        let json = try JSONSerialization.jsonObject(with: JSONEncoder().encode(body)) as? [String: Any]
        XCTAssertEqual(json?["slot_kind"] as? String, "family")
        XCTAssertEqual(json?["family_id"] as? String, "family-deadlift")
        XCTAssertEqual(json?["exercise_name"] as? String, "Deadlift")
        XCTAssertEqual(json?["exercise_type"] as? String, "set")
        XCTAssertEqual(json?["rest_duration"] as? Int, 120)
        let sets = json?["sets"] as? [[String: Any]]
        XCTAssertEqual(sets?.count, 4)
        XCTAssertEqual(sets?.first?["reps_lo"] as? Int, 5)
        XCTAssertEqual(sets?.first?["reps_hi"] as? Int, 5)
        XCTAssertEqual((sets?.first?["loads"] as? [Any])?.count, 0)
        XCTAssertTrue(json?["default_exercise_id"] is NSNull)
    }

    func testANewDraftHasAtLeastOneSet() {
        XCTAssertEqual(MovementSlotDraft(setCount: 0, reps: nil).sets.count, 1)
        XCTAssertEqual(MovementSlotDraft(setCount: 2, reps: nil).setBodies().map(\.reps_lo), [nil, nil])
    }

    // MARK: Editing round-trip

    func testLoadsHiddenVersionsAndDefaultRoundTrip() throws {
        let slot = try decodeSlot()
        var draft = MovementSlotDraft(exercise: slot)
        XCTAssertEqual(draft.hiddenExerciseIds, ["ex-kettlebell"])
        XCTAssertEqual(draft.defaultExerciseId, "ex-dumbbell")
        XCTAssertEqual(draft.weightText(equipment: "dumbbell", setID: draft.sets[0].id), "32.5")
        draft.setWeightText("235", equipment: "barbell", setID: draft.sets[0].id)
        draft.toggleHidden("ex-kettlebell")
        draft.toggleHidden("ex-trap-bar")

        let body = MovementSlotBody(movementId: slot.movementId, movementName: slot.movementName,
                                    familyId: slot.familyId, familyName: slot.exerciseName,
                                    section: "main", sectionId: slot.sectionId, supersetId: nil, isOptional: false,
                                    restDuration: nil, notes: nil, videoURL: nil, draft: draft)
        let json = try JSONSerialization.jsonObject(with: JSONEncoder().encode(body)) as? [String: Any]
        XCTAssertEqual(json?["slot_kind"] as? String, "family")
        XCTAssertEqual(json?["family_id"] as? String, "family-deadlift")
        XCTAssertEqual(json?["exercise_name"] as? String, "Deadlift")
        XCTAssertEqual(json?["default_exercise_id"] as? String, "ex-dumbbell")
        XCTAssertEqual(json?["excluded_exercise_ids"] as? [String], ["ex-trap-bar"])
        let loads = (json?["sets"] as? [[String: Any]])?.first?["loads"] as? [[String: Any]]
        XCTAssertEqual(loads?.map { $0["target_weight"] as? Double }, [235, 32.5])
        XCTAssertEqual(loads?.last?["target_weight_unit"] as? String, "kg")
    }

    func testAMovementlessFamilySendsNoMovement() throws {
        let body = MovementSlotBody(movementId: nil, movementName: "", familyId: "family-1", familyName: "Turkish Get-Up",
                                    section: "main", sectionId: nil, supersetId: nil, isOptional: false,
                                    restDuration: nil, notes: nil, videoURL: nil, draft: MovementSlotDraft())
        let json = try JSONSerialization.jsonObject(with: JSONEncoder().encode(body)) as? [String: Any]
        XCTAssertNil(json?["movement_id"])
        XCTAssertEqual(json?["exercise_name"] as? String, "Turkish Get-Up")
    }

    func testAMovementSlotBodyIsUnchanged() throws {
        let body = MovementSlotBody(movementId: "movement-bench", movementName: "Bench Press", section: "main",
                                    sectionId: nil, supersetId: nil, isOptional: false, restDuration: nil,
                                    notes: nil, videoURL: nil, draft: MovementSlotDraft())
        let json = try JSONSerialization.jsonObject(with: JSONEncoder().encode(body)) as? [String: Any]
        XCTAssertEqual(json?["slot_kind"] as? String, "movement")
        XCTAssertNil(json?["family_id"])
        XCTAssertEqual(json?["exercise_name"] as? String, "Bench Press")
    }

    // MARK: The editor's versions

    func testTheEditorListsTheFamilysVersionsByEquipment() throws {
        let catalog = [
            try exercise(id: "ex-barbell", familyId: "family-deadlift", weightType: "barbell"),
            try exercise(id: "ex-trap-bar", familyId: "family-deadlift", weightType: "trap_bar"),
            try exercise(id: "ex-other", familyId: "family-rdl", weightType: "dumbbell"),
        ]
        let mine = [try exercise(id: "ex-machine", familyId: "family-deadlift", weightType: nil, resistanceType: "machine", isCustom: true),
                    catalog[0]]
        let versions = MovementSlotExercise.of(familyId: "family-deadlift", catalog: catalog, mine: mine)
        XCTAssertEqual(versions.map(\.id), ["ex-barbell", "ex-machine", "ex-trap-bar"])
        XCTAssertEqual(versions.map(\.name), ["Barbell", "Machine", "Trap Bar"])
        XCTAssertEqual(versions.map(\.equipmentType), ["barbell", "machine", "trap_bar"])
        XCTAssertEqual(versions.map(\.isCustom), [false, true, false])
    }

    // MARK: Session copies and groups

    func testPickingAnEquipmentKeepsTheFamily() throws {
        let slot = try decodeSlot()
        let option = MovementSlotOption(exerciseId: "ex-barbell", name: "Deadlift", equipmentType: "barbell",
                                        resistanceType: "weight", weightType: "barbell", laterality: .bilateral, isCustom: false)
        XCTAssertEqual(slot.resolvingSlot(choosing: option).familyId, "family-deadlift")
    }

    func testAFamilySlotCanJoinAChooseOneGroup() throws {
        let slot = try decodeSlot()
        XCTAssertTrue(WorkoutGroupAuthoring.canJoin(try group("choice"), exercise: slot))
        XCTAssertTrue(WorkoutGroupAuthoring.canJoin(try group("superset"), exercise: slot))
    }

    func testCopyUsesExerciseAndEquipmentOnly() {
        for copy in FamilySlotCopy.all {
            for word in ["variant", "alternative", "choice"] {
                XCTAssertFalse(copy.lowercased().contains(word), copy)
            }
        }
        XCTAssertEqual(FamilySlotCopy.title("Deadlift"), "Deadlift — any equipment")
    }
}
