import XCTest
@testable import Levitate

/// #1817: an "Any" option in a Choose one group is picked in two steps — the
/// option, then the slot's exercise — and then runs like a standalone slot.
final class GuidedChoiceSlotTests: XCTestCase {
    private let groupID = "choice"
    private let anyDeadlift = "any-deadlift"
    private let anyPull = "any-pull"
    private let thrust = "thrust"

    private func exerciseJSON(id: String, name: String, movement: String, sortOrder: Int, slot: String) -> String {
        #"""
        {"id":"\#(id)","workout_id":"w","movement_id":"m-\#(id)","movement_name":"\#(movement)","exercise_name":"\#(name)","exercise_type":"set","section":"main","section_id":"main","sort_order":\#(sortOrder),"suggested_sets":2,"suggested_reps":5,"resistance_type":null,"weight_type":null,"is_bilateral":true,"suggested_duration":null,"suggested_distance":null,"distance_unit":null,"rest_duration":null,"inter_side_rest_sec":null,"notes":null,"superset_id":"choice","is_optional":false,"movement_notes":null,"video_url":null,"has_photo":false,"movement_instructions":null,"catalog_exercise_id":null\#(slot)}
        """#
    }

    /// One Choose one group: Any Deadlift (a movement slot whose last-done
    /// version is the dumbbell one), Pull-Up — any equipment, and Barbell Hip Thrust.
    private func makeSlots() throws -> [WorkoutSlot] {
        let deadlift = exerciseJSON(id: anyDeadlift, name: "Deadlift", movement: "Deadlift", sortOrder: 0, slot: #"""
        ,"slot_kind":"movement","selected_exercise_id":"dl-db",
        "options":[
          {"exercise_id":"dl-bb","name":"Deadlift","equipment_type":"barbell","resistance_type":"weight","weight_type":"barbell","is_bilateral":true,"is_custom":false},
          {"exercise_id":"dl-db","name":"Single-Leg Deadlift","equipment_type":"dumbbell","resistance_type":"weight","weight_type":"dumbbell","is_bilateral":false,"is_custom":false}
        ],
        "sets":[{"id":"s0","workout_exercise_id":"any-deadlift","set_index":0,"set_type":"working","reps_lo":5,"reps_hi":5,
          "loads":[{"equipment_type":"barbell","target_weight":225,"target_weight_unit":"lb"},
                   {"equipment_type":"dumbbell","target_weight":50,"target_weight_unit":"lb"}]}]
        """#)
        let pull = exerciseJSON(id: anyPull, name: "Pull-Up", movement: "Vertical Pull", sortOrder: 1, slot: #"""
        ,"slot_kind":"family","family_id":"f-pull","selected_exercise_id":"pu-bw",
        "options":[
          {"exercise_id":"pu-bw","name":"Pull-Up","equipment_type":"","resistance_type":"bodyweight","weight_type":null,"is_bilateral":true,"is_custom":false},
          {"exercise_id":"pu-band","name":"Pull-Up","equipment_type":"band","resistance_type":"band","weight_type":null,"is_bilateral":true,"is_custom":false}
        ]
        """#)
        let plain = exerciseJSON(id: thrust, name: "Barbell Hip Thrust", movement: "Hip Thrust", sortOrder: 2, slot: "")
        let detail = try JSONDecoder().decode(WorkoutDetail.self, from: Data(#"""
        {
          "id":"w","name":"Guided","workout_type":"personalized","default_session_mode":"appLeads",
          "default_rest_duration":60,"setup_duration":0,"edit_permission":"full","notes":null,
          "sport_id":null,"sport_name":null,"exercise_count":3,"root_id":"w","version":1,
          "created_at":"","updated_at":"",
          "sections":[{"id":"main","name":"Main","sort_order":0,"is_optional":false}],
          "exercises":[\#(deadlift),\#(pull),\#(plain)],
          "supersets":[
            {"id":"choice","workout_id":"w","name":"Hinge or pull","section":"main","section_id":"main","sort_order":0,"rounds":1,"group_kind":"choice","is_optional":true,"rest_between_exercises_sec":0,"rest_after_round_sec":0}
          ]
        }
        """#.utf8))
        return WorkoutSlot.build(exercises: detail.exercises, supersets: detail.supersets, sections: detail.sections)
    }

    private func option(_ id: String, of exercise: WorkoutExercise?) throws -> MovementSlotOption {
        try XCTUnwrap(exercise?.options?.first { $0.exerciseId == id })
    }

    /// The group after the trainee picks Any Deadlift, then its dumbbell version.
    private func pickedDeadlift(_ slots: [WorkoutSlot]) throws -> WorkoutSlot {
        let member = slots[0].selectedChoice(anyDeadlift)
        return slots[0].replacingMember(try XCTUnwrap(member).resolvingSlot(choosing: try option("dl-db", of: member)))
    }

    // MARK: Building the guided steps

    func testTheGroupIsOnePickStepThenTheChosenSlotsPick() throws {
        let slots = try makeSlots()
        XCTAssertEqual(slots.count, 1, "the group is one step, not one per option")
        guard case .choice(let group, let options) = slots[0] else { return XCTFail("expected a choice group") }
        XCTAssertEqual(group.id, groupID)
        XCTAssertEqual(options.map(\.id), [anyDeadlift, anyPull, thrust])
        XCTAssertEqual(slots[0].guidedUnitCount(selectedChoiceIDs: [:]), 1)

        // Step 1 names each option by its slot title.
        XCTAssertEqual(options.map { $0.slotTitle ?? $0.displayName },
                       ["Any Deadlift", "Pull-Up — any equipment", "Barbell Hip Thrust"])

        // Step 2: a slot option opens on its own pick, preselected to the last-done version.
        let deadlift = try XCTUnwrap(slots[0].selectedChoice(anyDeadlift))
        XCTAssertTrue(deadlift.needsSlotPick)
        XCTAssertEqual(deadlift.preselectedSlotOption?.exerciseId, "dl-db")
        XCTAssertEqual(try XCTUnwrap(slots[0].selectedChoice(anyPull)).preselectedSlotOption?.exerciseId, "pu-bw")
        XCTAssertEqual(slots[0].guidedUnitCount(selectedChoiceIDs: [groupID: anyDeadlift]), 1,
                       "an unpicked slot counts as one, like a choice")

        // A specific exercise goes straight to logging.
        let plain = try XCTUnwrap(slots[0].selectedChoice(thrust))
        XCTAssertFalse(plain.needsSlotPick)
        XCTAssertNil(plain.slotTitle)
    }

    func testPickingTheSlotsExerciseKeepsTheOptionAndRunsAsThatExercise() throws {
        let slots = try makeSlots()
        let picked = try pickedDeadlift(slots)
        guard case .choice(let group, let options) = picked else { return XCTFail("the group stays a choice") }
        XCTAssertEqual(group.id, groupID)
        XCTAssertEqual(options.map(\.id), [anyDeadlift, anyPull, thrust])

        let member = try XCTUnwrap(picked.selectedChoice(anyDeadlift))
        XCTAssertFalse(member.needsSlotPick)
        XCTAssertEqual(member.chosenExerciseId, "dl-db")
        XCTAssertEqual(member.exerciseName, "Single-Leg Deadlift")
        XCTAssertEqual(member.sets?.first?.targetWeight, 50, "the weight pre-fill is the dumbbell load")
        XCTAssertEqual(member.slotTitle, "Any Deadlift", "the option keeps its slot title once picked")
        XCTAssertEqual(picked.guidedUnitCount(selectedChoiceIDs: [groupID: anyDeadlift]), 2,
                       "a unilateral pick adds its second side")

        // Changing equipment within the slot keeps the option.
        let switched = picked.replacingMember(member.resolvingSlot(choosing: try option("dl-bb", of: member)))
        XCTAssertEqual(switched.selectedChoice(anyDeadlift)?.chosenExerciseId, "dl-bb")
        XCTAssertEqual(switched.selectedChoice(anyDeadlift)?.sets?.first?.targetWeight, 225)
        XCTAssertEqual(switched.members.count, 3)
    }

    func testChangingTheOptionDiscardsTheSlotPick() throws {
        let slots = try makeSlots()
        let originals = slots[0].members
        let reopened = try pickedDeadlift(slots).reopeningChoice(originals: originals)
        let deadlift = try XCTUnwrap(reopened.selectedChoice(anyDeadlift))
        XCTAssertTrue(deadlift.needsSlotPick, "picking Any Deadlift again asks for its exercise again")
        XCTAssertEqual(deadlift.exerciseName, "Deadlift")
        XCTAssertEqual(reopened.members.map(\.id), [anyDeadlift, anyPull, thrust])
        XCTAssertEqual(reopened.guidedUnitCount(selectedChoiceIDs: [:]), 1)
    }

    // MARK: Resuming mid-workout

    func testSkipStateResumesWithTheChosenOptionAndItsPickedExercise() throws {
        let slots = try makeSlots()
        var state = GuidedWorkoutSkipState(slots: slots, sections: [])
        let selection = [groupID: anyDeadlift]
        XCTAssertEqual(state.totalUnits(selectedChoiceIDs: selection), 1)

        state.replaceSlot(at: 0, with: try pickedDeadlift(slots))
        XCTAssertEqual(state.totalUnits(selectedChoiceIDs: selection), 2)

        // Skip and undo restore the group as it was left: option and pick intact.
        XCTAssertTrue(state.skipSlot(at: 0), "the optional choice can still be skipped")
        XCTAssertEqual(state.totalUnits(selectedChoiceIDs: selection), 0)
        state.unskipLast()
        XCTAssertEqual(state.totalUnits(selectedChoiceIDs: selection), 2)
        let resumed = try XCTUnwrap(state.slots[0].selectedChoice(anyDeadlift))
        XCTAssertEqual(resumed.chosenExerciseId, "dl-db")

        // The counter walks both sides of the picked unilateral exercise.
        let steps = [false, true].map { second in
            guidedExerciseStep(slots: state.slots, isSlotActive: { _ in true }, currentSlotIndex: 0,
                               currentMemberIndex: 0, currentExercise: resumed, selectedChoiceIDs: selection,
                               isOnSecondSide: second, totalUnits: state.totalUnits(selectedChoiceIDs: selection))
        }
        XCTAssertEqual(steps, [1, 2])
    }

    // MARK: Logging

    func testTheLoggedSetCarriesTheSlotsIdAndTheChosenExercise() throws {
        let member = try XCTUnwrap(try pickedDeadlift(try makeSlots()).selectedChoice(anyDeadlift))
        var input = SetLogInput(exerciseID: member.id, movementName: member.slotLoggedName ?? member.movementName,
                                setNumber: 1, weight: 50, weightUnit: "lb", reps: 5, durationSeconds: nil,
                                distance: nil, distanceUnit: nil, bandBrand: nil, bandColor: nil, rir: 2,
                                rirRight: nil, weightRight: nil, repsRight: nil, durationRight: nil, distanceRight: nil)
        input.chosenExerciseID = member.chosenExerciseId
        let json = try JSONSerialization.jsonObject(with: JSONEncoder().encode(input)) as? [String: Any]
        XCTAssertEqual(json?["exercise_id"] as? String, anyDeadlift, "sets log against the choice member's workout exercise")
        XCTAssertEqual(json?["chosen_exercise_id"] as? String, "dl-db")
        XCTAssertEqual(json?["movement_name"] as? String, "Single-Leg Deadlift")
    }
}
