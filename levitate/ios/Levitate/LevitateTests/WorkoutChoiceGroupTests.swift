import XCTest
@testable import Levitate

final class WorkoutChoiceGroupTests: XCTestCase {
    private func member(kind: String?) throws -> WorkoutExercise {
        let slot: String
        switch kind {
        case "movement": slot = #""movement_id": "hinge", "movement_name": "Deadlift", "exercise_name": "Deadlift", "slot_kind": "movement","#
        case "family": slot = #""movement_id": "hinge", "movement_name": "Hip Hinge", "exercise_name": "Deadlift", "slot_kind": "family", "family_id": "family-deadlift","#
        case "body_area": slot = #""movement_id": null, "movement_name": "Hamstrings", "exercise_name": "Hamstrings", "slot_kind": "body_area", "muscle_groups": ["Hamstrings"],"#
        default: slot = #""movement_id": null, "movement_name": "Hip Thrust", "exercise_name": "Hip Thrust","#
        }
        let id = "member-" + (kind ?? "plain")
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(#"""
        {"id": "\#(id)", "workout_id": "workout-1", \#(slot)
         "exercise_type": "set", "section": "main", "section_id": null, "sort_order": 0,
         "is_bilateral": true, "has_photo": false, "superset_id": "choice-1"}
        """#.utf8))
    }

    private func choiceGroup() throws -> Superset {
        try JSONDecoder().decode(Superset.self, from: Data(#"""
        {"id": "choice-1", "workout_id": "workout-1", "name": "", "section": "main", "section_id": null,
         "sort_order": 0, "rounds": 1, "group_kind": "choice", "is_optional": false,
         "rest_between_exercises_sec": 0, "rest_after_round_sec": 0}
        """#.utf8))
    }

    // MARK: Naming

    func testAnUnnamedChooseOneGroupIsNotCalledASuperset() throws {
        XCTAssertEqual(try choiceGroup().displayName, "Choose one")
        XCTAssertEqual(SupersetGroupKind.superset.defaultName, "Superset")
    }

    // MARK: "Any" exercises as options (#1816)

    func testEverySlotKindCanJoinAChooseOneGroup() throws {
        for kind in ["movement", "family", "body_area"] {
            let slot = try member(kind: kind)
            XCTAssertTrue(slot.isSlot, kind)
            XCTAssertTrue(WorkoutGroupAuthoring.canJoin(try choiceGroup(), exercise: slot), kind)
        }
    }

    func testAChooseOneGroupCanBeMadeFromSlotsOrASlotAndAnExercise() throws {
        let anyDeadlift = try member(kind: "movement"), anyArea = try member(kind: "body_area")
        let thrust = try member(kind: nil)
        for members in [[anyDeadlift, anyArea], [anyDeadlift, thrust], [try member(kind: "family"), thrust]] {
            XCTAssertTrue(WorkoutGroupAuthoring.canCreate(kind: .choice, selectedCount: members.count,
                                                          containsOptionalExercise: members.contains(where: \.isOptional)),
                          members.map(\.id).joined(separator: " + "))
        }
        XCTAssertFalse(WorkoutGroupAuthoring.canCreate(kind: .choice, selectedCount: 1, containsOptionalExercise: false),
                       "a lone slot still isn't a choice")
    }

    func testASlotOptionKeepsItsSlotTitle() throws {
        XCTAssertEqual(try member(kind: "movement").displayName, "Any Deadlift")
        XCTAssertEqual(try member(kind: "family").displayName, "Deadlift — any equipment")
    }

    func testChoiceSelectionDefaultsToFirstMember() {
        XCTAssertEqual(
            selectedChoiceExerciseID(
                groupID: "choice-1",
                selectedExerciseIDs: [:],
                memberIDs: ["exercise-a", "exercise-b"]
            ),
            "exercise-a"
        )
    }

    func testChoiceSelectionRoutesToSelectedMember() {
        XCTAssertEqual(
            selectedChoiceExerciseID(
                groupID: "choice-1",
                selectedExerciseIDs: ["choice-1": "exercise-b"],
                memberIDs: ["exercise-a", "exercise-b"]
            ),
            "exercise-b"
        )
    }

    func testChoiceSelectionIgnoresStaleMemberID() {
        XCTAssertEqual(
            selectedChoiceExerciseID(
                groupID: "choice-1",
                selectedExerciseIDs: ["choice-1": "removed-exercise"],
                memberIDs: ["exercise-a", "exercise-b"]
            ),
            "exercise-a"
        )
    }
}
