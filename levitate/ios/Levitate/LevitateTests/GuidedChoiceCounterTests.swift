import XCTest
@testable import Levitate

/// The "Exercise X of Y" counter when the picked option of a choice group is
/// unilateral. Every other choice fixture in the suite is bilateral, which is
/// how the counter came to treat a choice slot as a single step regardless of
/// which option was picked — the left and right sides then showed the same X.
final class GuidedChoiceCounterTests: XCTestCase {
    private let choiceGroupID = "choice"
    private let unilateralOption = "choice-uni"
    private let bilateralOption = "choice-bi"

    func testUnpickedChoiceCountsAsOneUnit() throws {
        let slots = try makeSlots()
        XCTAssertEqual(slots.map { $0.guidedUnitCount(selectedChoiceIDs: [:]) }, [1, 1, 1])
        XCTAssertEqual(total(slots, picked: nil), 3)
    }

    func testPickingUnilateralOptionAddsItsSecondSideToTheTotal() throws {
        let slots = try makeSlots()
        XCTAssertEqual(total(slots, picked: bilateralOption), 3)
        XCTAssertEqual(total(slots, picked: unilateralOption), 4)
    }

    func testCounterAdvancesBetweenSidesOfAUnilateralChoice() throws {
        let slots = try makeSlots()
        let selection = [choiceGroupID: unilateralOption]
        let picked = slots[1].selectedChoice(unilateralOption)
        XCTAssertEqual(picked?.isBilateral, false)

        // Warmup (1) → choice left (2) → choice right (3) → finisher (4 of 4).
        XCTAssertEqual(
            step(slots, slotIndex: 1, exercise: picked, selection: selection, onSecondSide: false),
            2
        )
        XCTAssertEqual(
            step(slots, slotIndex: 1, exercise: picked, selection: selection, onSecondSide: true),
            3
        )
        XCTAssertEqual(
            step(slots, slotIndex: 2, exercise: slots[2].members.first, selection: selection, onSecondSide: false),
            4
        )
    }

    func testBilateralChoiceStillCountsAsASingleStep() throws {
        let slots = try makeSlots()
        let selection = [choiceGroupID: bilateralOption]
        let picked = slots[1].selectedChoice(bilateralOption)

        XCTAssertEqual(
            step(slots, slotIndex: 1, exercise: picked, selection: selection, onSecondSide: false),
            2
        )
        XCTAssertEqual(
            step(slots, slotIndex: 2, exercise: slots[2].members.first, selection: selection, onSecondSide: false),
            3
        )
    }

    /// Before an option is picked there is nothing to resolve laterality from,
    /// so the slot stays at one step — the pre-existing behaviour.
    func testUnpickedChoiceShowsASingleStep() throws {
        let slots = try makeSlots()
        XCTAssertEqual(
            step(slots, slotIndex: 1, exercise: nil, selection: [:], onSecondSide: false),
            2
        )
    }

    func testSkippedChoiceIsExcludedFromTheTotalEvenWhenUnilateralIsPicked() throws {
        var state = GuidedWorkoutSkipState(slots: try makeSlots(), sections: [])
        let selection = [choiceGroupID: unilateralOption]

        XCTAssertEqual(state.totalUnits(selectedChoiceIDs: selection), 4)
        XCTAssertTrue(state.skipSlot(at: 1))
        XCTAssertEqual(state.totalUnits(selectedChoiceIDs: selection), 2)
        state.unskipLast()
        XCTAssertEqual(state.totalUnits(selectedChoiceIDs: selection), 4)
    }

    // MARK: - Helpers

    private func total(_ slots: [WorkoutSlot], picked: String?) -> Int {
        let selection = picked.map { [choiceGroupID: $0] } ?? [:]
        return slots.reduce(0) { $0 + $1.guidedUnitCount(selectedChoiceIDs: selection) }
    }

    private func step(
        _ slots: [WorkoutSlot],
        slotIndex: Int,
        exercise: WorkoutExercise?,
        selection: [String: String],
        onSecondSide: Bool
    ) -> Int {
        guidedExerciseStep(
            slots: slots,
            isSlotActive: { _ in true },
            currentSlotIndex: slotIndex,
            currentMemberIndex: 0,
            currentExercise: exercise,
            selectedChoiceIDs: selection,
            isOnSecondSide: onSecondSide,
            totalUnits: slots.reduce(0) { $0 + $1.guidedUnitCount(selectedChoiceIDs: selection) }
        )
    }

    /// Warmup (bilateral single) → choice of one bilateral and one unilateral
    /// option → finisher (bilateral single).
    private func makeSlots() throws -> [WorkoutSlot] {
        let data = Data(#"""
        {
          "id":"w","name":"Guided","workout_type":"personalized","default_session_mode":"appLeads",
          "default_rest_duration":60,"setup_duration":0,"edit_permission":"full","notes":null,
          "sport_id":null,"sport_name":null,"exercise_count":4,"root_id":"w","version":1,
          "created_at":"","updated_at":"",
          "sections":[{"id":"main","name":"Main","sort_order":0,"is_optional":false}],
          "exercises":[
            {"id":"warmup","workout_id":"w","movement_id":null,"movement_name":"Warmup","exercise_name":"Warmup","exercise_type":"set","section":"main","section_id":"main","sort_order":0,"suggested_sets":1,"suggested_reps":5,"resistance_type":null,"weight_type":null,"is_bilateral":true,"suggested_duration":null,"suggested_distance":null,"distance_unit":null,"rest_duration":null,"inter_side_rest_sec":null,"notes":null,"superset_id":null,"is_optional":false,"movement_notes":null,"video_url":null,"has_photo":false,"movement_instructions":null,"catalog_exercise_id":null},
            {"id":"choice-bi","workout_id":"w","movement_id":null,"movement_name":"Bilateral","exercise_name":"Bilateral option","exercise_type":"set","section":"main","section_id":"main","sort_order":1,"suggested_sets":2,"suggested_reps":8,"resistance_type":null,"weight_type":null,"is_bilateral":true,"suggested_duration":null,"suggested_distance":null,"distance_unit":null,"rest_duration":null,"inter_side_rest_sec":null,"notes":null,"superset_id":"choice","is_optional":false,"movement_notes":null,"video_url":null,"has_photo":false,"movement_instructions":null,"catalog_exercise_id":null},
            {"id":"choice-uni","workout_id":"w","movement_id":null,"movement_name":"Unilateral","exercise_name":"Unilateral option","exercise_type":"set","section":"main","section_id":"main","sort_order":2,"suggested_sets":2,"suggested_reps":8,"resistance_type":null,"weight_type":null,"is_bilateral":false,"suggested_duration":null,"suggested_distance":null,"distance_unit":null,"rest_duration":null,"inter_side_rest_sec":null,"notes":null,"superset_id":"choice","is_optional":false,"movement_notes":null,"video_url":null,"has_photo":false,"movement_instructions":null,"catalog_exercise_id":null},
            {"id":"finisher","workout_id":"w","movement_id":null,"movement_name":"Finisher","exercise_name":"Finisher","exercise_type":"set","section":"main","section_id":"main","sort_order":3,"suggested_sets":1,"suggested_reps":5,"resistance_type":null,"weight_type":null,"is_bilateral":true,"suggested_duration":null,"suggested_distance":null,"distance_unit":null,"rest_duration":null,"inter_side_rest_sec":null,"notes":null,"superset_id":null,"is_optional":false,"movement_notes":null,"video_url":null,"has_photo":false,"movement_instructions":null,"catalog_exercise_id":null}
          ],
          "supersets":[
            {"id":"choice","workout_id":"w","name":"Pick one","section":"main","section_id":"main","sort_order":1,"rounds":1,"group_kind":"choice","is_optional":true,"rest_between_exercises_sec":0,"rest_after_round_sec":0}
          ]
        }
        """#.utf8)
        let detail = try JSONDecoder().decode(WorkoutDetail.self, from: data)
        let slots = WorkoutSlot.build(
            exercises: detail.exercises,
            supersets: detail.supersets,
            sections: detail.sections
        )
        XCTAssertEqual(slots.count, 3)
        guard case .choice = slots[1] else {
            XCTFail("Expected slot 1 to be a choice group")
            return slots
        }
        return slots
    }
}
