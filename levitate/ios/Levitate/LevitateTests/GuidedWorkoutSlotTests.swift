import XCTest
@testable import Levitate

final class GuidedWorkoutSlotTests: XCTestCase {
    func testBuildSlotsCreatesChoiceAndCountsItAsOneUnit() throws {
        let fixture = try makeFixture()
        let slots = WorkoutSlot.build(
            exercises: fixture.exercises,
            supersets: fixture.supersets,
            sections: fixture.sections
        )

        XCTAssertEqual(slots.count, 4)
        guard case .choice(let group, let options) = slots[2] else {
            return XCTFail("Expected a choice slot")
        }
        XCTAssertEqual(group.id, "choice")
        XCTAssertEqual(options.map(\.id), ["choice-a", "choice-b"])
        XCTAssertEqual(slots[2].selectedChoice("choice-b")?.id, "choice-b")
        XCTAssertNil(slots[2].selectedChoice(nil))
        XCTAssertEqual(slots.reduce(0) { $0 + $1.guidedUnitCount }, 5)
    }

    func testOptionalExerciseSkipAndUnskipRecalculatesCounter() throws {
        var state = try makeState()

        XCTAssertEqual(state.totalUnits, 5)
        XCTAssertTrue(state.skipSlot(at: 0))
        XCTAssertEqual(state.totalUnits, 4)
        XCTAssertEqual(state.activeSlots.map(\.id), ["superset", "choice", "required"])

        state.unskipLast()
        XCTAssertEqual(state.totalUnits, 5)
        XCTAssertEqual(state.activeSlots.map(\.id), ["optional", "superset", "choice", "required"])
    }

    func testOptionalSupersetSkipAndUnskipRecalculatesCounter() throws {
        var state = try makeState()

        XCTAssertTrue(state.skipSlot(at: 1))
        XCTAssertEqual(state.totalUnits, 3)
        XCTAssertFalse(state.activeSlots.contains { $0.id == "superset" })

        state.unskipLast()
        XCTAssertEqual(state.totalUnits, 5)
        XCTAssertEqual(state.activeSlots[1].id, "superset")
    }

    func testOptionalChoiceSkipsWholeChoiceAndRequiredChoiceCannotSkip() throws {
        var state = try makeState()

        XCTAssertTrue(state.skipSlot(at: 2))
        XCTAssertEqual(state.totalUnits, 4)
        state.unskipLast()
        XCTAssertEqual(state.totalUnits, 5)

        let requiredChoice = WorkoutSlot.choice(
            Superset(id: "required-choice", workoutId: "w", name: "Pick", section: "main",
                     sectionId: "main", sortOrder: 0, rounds: 1, groupKind: .choice,
                     isOptional: false, restBetweenExercisesSec: 0, restAfterRoundSec: 0),
            try makeFixture().exercises
        )
        var requiredState = GuidedWorkoutSkipState(slots: [requiredChoice], sections: [])
        XCTAssertFalse(requiredState.skipSlot(at: 0))
        XCTAssertEqual(requiredState.totalUnits, 1)
    }

    func testOptionalSectionSkipAndUnskipRestoresAllSlotsInPlace() throws {
        var state = try makeState()

        XCTAssertTrue(state.skipSection(containingSlotAt: 0))
        XCTAssertEqual(state.totalUnits, 2)
        XCTAssertEqual(state.activeSlots.map(\.id), ["choice", "required"])

        state.unskipLast()
        XCTAssertEqual(state.totalUnits, 5)
        XCTAssertEqual(state.activeSlots.map(\.id), ["optional", "superset", "choice", "required"])
    }

    /// A resumed session (#2354) skips what the draft skipped, with nothing to undo.
    func testRestoredSkipsLeaveThoseSlotsOutWithoutAnUndo() throws {
        var state = try makeState()
        state.restoreSkips(slotIDs: ["choice"], sectionIDs: ["optional-section"])

        // The optional section holds both "optional" and the superset.
        XCTAssertEqual(state.activeSlots.map(\.id), ["required"])
        XCTAssertNil(state.lastSkipped)
    }

    private func makeState() throws -> GuidedWorkoutSkipState {
        let fixture = try makeFixture()
        return GuidedWorkoutSkipState(
            slots: WorkoutSlot.build(exercises: fixture.exercises, supersets: fixture.supersets, sections: fixture.sections),
            sections: fixture.sections
        )
    }

    private func makeFixture() throws -> (exercises: [WorkoutExercise], supersets: [Superset], sections: [WorkoutSection]) {
        let data = Data(#"""
        {
          "id":"w","name":"Guided","workout_type":"personalized","default_session_mode":"appLeads",
          "default_rest_duration":60,"setup_duration":0,"edit_permission":"full","notes":null,
          "sport_id":null,"sport_name":null,"exercise_count":6,"root_id":"w","version":1,
          "created_at":"","updated_at":"",
          "sections":[
            {"id":"optional-section","name":"Optional","sort_order":0,"is_optional":true},
            {"id":"main","name":"Main","sort_order":1,"is_optional":false}
          ],
          "exercises":[
            {"id":"optional","workout_id":"w","movement_id":null,"movement_name":"Optional","exercise_name":"Optional","exercise_type":"set","section":"optional","section_id":"optional-section","sort_order":0,"suggested_sets":1,"suggested_reps":5,"resistance_type":null,"weight_type":null,"is_bilateral":true,"suggested_duration":null,"suggested_distance":null,"distance_unit":null,"rest_duration":null,"inter_side_rest_sec":null,"notes":null,"superset_id":null,"is_optional":true,"movement_notes":null,"video_url":null,"has_photo":false,"movement_instructions":null,"catalog_exercise_id":null},
            {"id":"super-a","workout_id":"w","movement_id":null,"movement_name":"A","exercise_name":"A","exercise_type":"set","section":"optional","section_id":"optional-section","sort_order":1,"suggested_sets":null,"suggested_reps":5,"resistance_type":null,"weight_type":null,"is_bilateral":true,"suggested_duration":null,"suggested_distance":null,"distance_unit":null,"rest_duration":null,"inter_side_rest_sec":null,"notes":null,"superset_id":"superset","is_optional":false,"movement_notes":null,"video_url":null,"has_photo":false,"movement_instructions":null,"catalog_exercise_id":null},
            {"id":"super-b","workout_id":"w","movement_id":null,"movement_name":"B","exercise_name":"B","exercise_type":"set","section":"optional","section_id":"optional-section","sort_order":2,"suggested_sets":null,"suggested_reps":5,"resistance_type":null,"weight_type":null,"is_bilateral":true,"suggested_duration":null,"suggested_distance":null,"distance_unit":null,"rest_duration":null,"inter_side_rest_sec":null,"notes":null,"superset_id":"superset","is_optional":false,"movement_notes":null,"video_url":null,"has_photo":false,"movement_instructions":null,"catalog_exercise_id":null},
            {"id":"choice-a","workout_id":"w","movement_id":null,"movement_name":"C","exercise_name":"Choice A","exercise_type":"set","section":"main","section_id":"main","sort_order":3,"suggested_sets":2,"suggested_reps":8,"resistance_type":null,"weight_type":null,"is_bilateral":true,"suggested_duration":null,"suggested_distance":null,"distance_unit":null,"rest_duration":null,"inter_side_rest_sec":null,"notes":null,"superset_id":"choice","is_optional":false,"movement_notes":null,"video_url":null,"has_photo":false,"movement_instructions":null,"catalog_exercise_id":null},
            {"id":"choice-b","workout_id":"w","movement_id":null,"movement_name":"D","exercise_name":"Choice B","exercise_type":"timer","section":"main","section_id":"main","sort_order":4,"suggested_sets":1,"suggested_reps":null,"resistance_type":null,"weight_type":null,"is_bilateral":true,"suggested_duration":30,"suggested_distance":null,"distance_unit":null,"rest_duration":null,"inter_side_rest_sec":null,"notes":null,"superset_id":"choice","is_optional":false,"movement_notes":null,"video_url":null,"has_photo":false,"movement_instructions":null,"catalog_exercise_id":null},
            {"id":"required","workout_id":"w","movement_id":null,"movement_name":"Required","exercise_name":"Required","exercise_type":"set","section":"main","section_id":"main","sort_order":5,"suggested_sets":1,"suggested_reps":5,"resistance_type":null,"weight_type":null,"is_bilateral":true,"suggested_duration":null,"suggested_distance":null,"distance_unit":null,"rest_duration":null,"inter_side_rest_sec":null,"notes":null,"superset_id":null,"is_optional":false,"movement_notes":null,"video_url":null,"has_photo":false,"movement_instructions":null,"catalog_exercise_id":null}
          ],
          "supersets":[
            {"id":"superset","workout_id":"w","name":"Pair","section":"optional","section_id":"optional-section","sort_order":1,"rounds":2,"group_kind":"superset","is_optional":true,"rest_between_exercises_sec":10,"rest_after_round_sec":20},
            {"id":"choice","workout_id":"w","name":"Pick one","section":"main","section_id":"main","sort_order":3,"rounds":1,"group_kind":"choice","is_optional":true,"rest_between_exercises_sec":0,"rest_after_round_sec":0}
          ]
        }
        """#.utf8)
        let detail = try JSONDecoder().decode(WorkoutDetail.self, from: data)
        return (detail.exercises, detail.supersets, detail.sections)
    }
}
