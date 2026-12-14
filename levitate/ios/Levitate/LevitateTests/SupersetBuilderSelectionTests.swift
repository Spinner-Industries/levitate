import XCTest
@testable import Levitate

final class SupersetBuilderSelectionTests: XCTestCase {
    func testSheetTitleNamesTheChosenGroupKind() {
        XCTAssertEqual(SupersetBuilderSheet.title(for: .superset), "New Superset")
        XCTAssertEqual(SupersetBuilderSheet.title(for: .choice), "New Choose One Group")
    }

    func testInitialExerciseIsSelectedAndLocksItsSection() {
        let selection = SupersetBuilderSelection(
            exerciseId: "first",
            sectionId: "custom-section"
        )

        XCTAssertEqual(selection.exerciseIds, ["first"])
        XCTAssertEqual(selection.activeSectionId, "custom-section")
        XCTAssertFalse(selection.canSelect(sectionId: "other-section"))
    }

    func testFirstSelectionLocksSectionAndRejectsOtherSections() {
        var selection = SupersetBuilderSelection()

        selection.toggle(exerciseId: "first", sectionId: "warmup")
        selection.toggle(exerciseId: "second", sectionId: "main")

        XCTAssertEqual(selection.activeSectionId, "warmup")
        XCTAssertEqual(selection.exerciseIds, ["first"])
        XCTAssertFalse(selection.canSelect(sectionId: "main"))
    }

    func testRemovingLastSelectionClearsSectionLock() {
        var selection = SupersetBuilderSelection()
        selection.toggle(exerciseId: "first", sectionId: "warmup")

        selection.toggle(exerciseId: "first", sectionId: "warmup")

        XCTAssertNil(selection.activeSectionId)
        XCTAssertTrue(selection.exerciseIds.isEmpty)
        XCTAssertTrue(selection.canSelect(sectionId: "main"))
    }

    func testMultipleExercisesInLockedSectionCanBeSelected() {
        var selection = SupersetBuilderSelection()

        selection.toggle(exerciseId: "first", sectionId: "custom-section")
        selection.toggle(exerciseId: "second", sectionId: "custom-section")

        XCTAssertEqual(selection.exerciseIds, ["first", "second"])
        XCTAssertEqual(selection.activeSectionId, "custom-section")
    }

    func testSameSectionSupersetsReturnsEveryMatchingCustomSectionGroup() {
        let sections = [
            WorkoutSection(id: "strength", name: "Heavy Strength", sortOrder: 0),
            WorkoutSection(id: "cooldown", name: "Cooldown", sortOrder: 1),
        ]
        let supersets = [
            superset(id: "first", name: "First Pair", sectionId: "strength"),
            superset(id: "second", name: "Second Pair", sectionId: "strength"),
            superset(id: "other", name: "Cooldown Pair", sectionId: "cooldown"),
        ]

        let matches = SupersetContextActions.sameSectionSupersets(
            sectionId: "strength",
            supersets: supersets,
            sections: sections
        )

        XCTAssertEqual(matches.map(\.id), ["first", "second"])
    }

    func testAGroupOffersItsSectionsUngroupedExercisesInWorkoutOrder() throws {
        let sections = [
            WorkoutSection(id: "strength", name: "Heavy Strength", sortOrder: 0),
            WorkoutSection(id: "cooldown", name: "Cooldown", sortOrder: 1),
        ]
        let exercises = [
            try exercise(id: "later", sectionId: "strength", sortOrder: 3),
            try exercise(id: "first", sectionId: "strength", sortOrder: 1),
            try exercise(id: "member", sectionId: "strength", sortOrder: 0, supersetId: "pair"),
            try exercise(id: "elsewhere", sectionId: "cooldown", sortOrder: 2),
            try exercise(id: "optional", sectionId: "strength", sortOrder: 4, isOptional: true),
        ]

        let pair = superset(id: "pair", name: "Pair", sectionId: "strength")
        XCTAssertEqual(SupersetContextActions.joinableExercises(for: pair, exercises: exercises, sections: sections).map(\.id),
                       ["first", "later", "optional"])

        let choice = superset(id: "choice", name: "Choose", sectionId: "strength", groupKind: .choice)
        XCTAssertEqual(SupersetContextActions.joinableExercises(for: choice, exercises: exercises, sections: sections).map(\.id),
                       ["first", "later"], "a Choose one group takes no optional exercise")
    }

    func testJoiningAGroupMidSessionPutsTheExerciseAfterItsLastMember() throws {
        let exercises = [
            try exercise(id: "before", sectionId: "s", sortOrder: 0),
            try exercise(id: "m1", sectionId: "s", sortOrder: 1, supersetId: "pair"),
            try exercise(id: "m2", sectionId: "s", sortOrder: 2, supersetId: "pair"),
            try exercise(id: "after", sectionId: "s", sortOrder: 3),
        ]

        let joined = SessionGrouping.joining("before", to: "pair", in: exercises)
        let members = joined.filter { $0.supersetId == "pair" }.sorted { $0.sortOrder < $1.sortOrder }
        XCTAssertEqual(members.map(\.id), ["m1", "m2", "before"])
        XCTAssertEqual(Set(joined.map(\.sortOrder)).count, joined.count, "no two exercises share a place")
        XCTAssertEqual(joined.sorted { $0.sortOrder < $1.sortOrder }.last?.id, "after")

        XCTAssertEqual(SessionGrouping.joining("before", to: "missing", in: exercises).map(\.supersetId),
                       exercises.map(\.supersetId), "an unknown group changes nothing")
    }

    private func exercise(id: String, sectionId: String, sortOrder: Int, supersetId: String? = nil,
                          isOptional: Bool = false) throws -> WorkoutExercise {
        let group = supersetId.map { #""\#($0)""# } ?? "null"
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(#"""
        {"id": "\#(id)", "workout_id": "workout", "movement_id": null, "movement_name": "Horizontal Pull",
         "exercise_name": "Row", "exercise_type": "set", "section": "legacy", "section_id": "\#(sectionId)",
         "sort_order": \#(sortOrder), "is_bilateral": true, "is_optional": \#(isOptional), "has_photo": false,
         "superset_id": \#(group)}
        """#.utf8))
    }

    private func superset(id: String, name: String, sectionId: String, groupKind: SupersetGroupKind = .superset) -> Superset {
        Superset(
            id: id, workoutId: "workout", name: name, section: "legacy", sectionId: sectionId,
            sortOrder: 0, rounds: 1, groupKind: groupKind, isOptional: false,
            restBetweenExercisesSec: 0, restAfterRoundSec: 0
        )
    }
}
