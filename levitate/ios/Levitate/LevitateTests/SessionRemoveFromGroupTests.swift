import XCTest
@testable import Levitate

/// Taking an exercise out of its group mid-workout (#3282): the session's
/// list and its current row follow, and nothing is saved to the workout.
final class SessionRemoveFromGroupTests: XCTestCase {
    private let section = WorkoutSection(id: "s", name: "Main", sortOrder: 0)

    func testRemovingAMemberMidGroupMakesItAStandaloneCardAfterTheGroup() throws {
        let exercises = [
            try exercise(id: "before", sortOrder: 0, suggestedSets: 3),
            try exercise(id: "a", sortOrder: 1, supersetId: "tri"),
            try exercise(id: "b", sortOrder: 2, supersetId: "tri", suggestedSets: 4),
            try exercise(id: "c", sortOrder: 3, supersetId: "tri"),
            try exercise(id: "after", sortOrder: 4, suggestedSets: 3),
        ]

        let removed = SessionGrouping.removing("b", in: exercises)
        let rows = list(removed, supersets: [superset(id: "tri", rounds: 3)]).rows(for: section)

        XCTAssertEqual(rows.map(\.rowID),
                       ["card-before", "rest-before", "ss-tri", "card-b", "rest-b", "card-after", "rest-after"])
        guard case .supersetGroup(_, let members) = rows[2] else { return XCTFail("expected the group") }
        XCTAssertEqual(members.map(\.id), ["a", "c"], "the group runs on with the others")
        guard case .exerciseCard(let standalone) = rows[3] else { return XCTFail("expected b's card") }
        XCTAssertNil(standalone.supersetId)
        XCTAssertEqual(ExerciseExpansion.plannedSetCount(standalone, superset: nil), 4,
                       "its own sets, not the group's rounds")
        XCTAssertEqual(Set(removed.map(\.sortOrder)).count, removed.count, "no two exercises share a place")
    }

    func testRemovingTheFirstMemberStillPutsItAfterTheGroup() throws {
        let exercises = [
            try exercise(id: "a", sortOrder: 0, supersetId: "tri"),
            try exercise(id: "b", sortOrder: 1, supersetId: "tri"),
            try exercise(id: "c", sortOrder: 2, supersetId: "tri"),
            try exercise(id: "after", sortOrder: 3, suggestedSets: 3),
        ]

        let rows = list(SessionGrouping.removing("a", in: exercises), supersets: [superset(id: "tri", rounds: 3)])
            .rows(for: section)

        XCTAssertEqual(rows.map(\.rowID), ["ss-tri", "card-a", "rest-a", "card-after", "rest-after"])
    }

    func testRemovingTheLastButOneMemberLeavesAGroupOfOne() throws {
        let exercises = [
            try exercise(id: "a", sortOrder: 0, supersetId: "pair", suggestedSets: 5),
            try exercise(id: "b", sortOrder: 1, supersetId: "pair", suggestedSets: 5),
        ]
        let pair = superset(id: "pair", rounds: 3)

        let rows = list(SessionGrouping.removing("a", in: exercises), supersets: [pair]).rows(for: section)

        XCTAssertEqual(rows.map(\.rowID), ["ss-pair", "card-a", "rest-a"])
        guard case .supersetGroup(_, let members) = rows[0] else { return XCTFail("expected the group") }
        XCTAssertEqual(members.map(\.id), ["b"], "the group is not dissolved")
        XCTAssertEqual(members.first.flatMap { ExerciseExpansion.plannedSetCount($0, superset: pair) }, 3,
                       "the one left keeps running the group's rounds")
    }

    func testRemovingTheOnlyMemberLeavesNoEmptyGroupRow() throws {
        let exercises = [try exercise(id: "a", sortOrder: 0, supersetId: "solo", suggestedSets: 3)]

        let rows = list(SessionGrouping.removing("a", in: exercises), supersets: [superset(id: "solo", rounds: 3)])
            .rows(for: section)

        XCTAssertEqual(rows.map(\.rowID), ["card-a", "rest-a"])
    }

    func testTheCurrentRowFollowsTheRemovedMember() throws {
        let exercises = [
            try exercise(id: "a", sortOrder: 0, supersetId: "pair"),
            try exercise(id: "b", sortOrder: 1, supersetId: "pair", suggestedSets: 3),
            try exercise(id: "after", sortOrder: 2, suggestedSets: 3),
        ]
        let supersets = [superset(id: "pair", rounds: 3)]
        let logged = ["a": 3, "b": 1]

        XCTAssertEqual(currentRowID(list(exercises, supersets: supersets), logged: logged), "ss-pair")

        let removed = list(SessionGrouping.removing("b", in: exercises), supersets: supersets)
        XCTAssertEqual(currentRowID(removed, logged: logged), "card-b",
                       "its logged set still counts, and its own card is what's left to work")
    }

    func testSkippingTheGroupAfterwardsDoesNotSkipTheRemovedExercise() throws {
        let exercises = [
            try exercise(id: "a", sortOrder: 0, supersetId: "tri"),
            try exercise(id: "b", sortOrder: 1, supersetId: "tri", suggestedSets: 3),
            try exercise(id: "c", sortOrder: 2, supersetId: "tri"),
            try exercise(id: "after", sortOrder: 3, suggestedSets: 3),
        ]
        let removed = list(SessionGrouping.removing("b", in: exercises), supersets: [superset(id: "tri", rounds: 3)])

        XCTAssertEqual(currentRowID(removed, logged: [:], skippedSupersets: ["tri"]), "card-b")
    }

    func testRemovingAnUngroupedOrUnknownExerciseChangesNothing() throws {
        let exercises = [
            try exercise(id: "a", sortOrder: 0, supersetId: "pair"),
            try exercise(id: "b", sortOrder: 1, supersetId: "pair"),
            try exercise(id: "solo", sortOrder: 2, suggestedSets: 3),
        ]

        for id in ["solo", "missing"] {
            let unchanged = SessionGrouping.removing(id, in: exercises)
            XCTAssertEqual(unchanged.map(\.supersetId), exercises.map(\.supersetId))
            XCTAssertEqual(unchanged.map(\.sortOrder), exercises.map(\.sortOrder))
        }
    }

    func testFinishSavesTheGroupTheExerciseStartedIn() throws {
        let member = try exercise(id: "b", sortOrder: 1, supersetId: "pair")
        var baseline = WorkoutExerciseCorrectionBaseline()
        baseline.register([member])

        let removed = try XCTUnwrap(SessionGrouping.removing("b", in: [member]).first)
        XCTAssertNil(removed.supersetId)
        XCTAssertEqual(baseline.savedSupersetId(for: removed), "pair", "the workout keeps its group")

        let decoded = try JSONDecoder().decode(WorkoutExerciseCorrectionBaseline.self,
                                               from: JSONEncoder().encode(baseline))
        XCTAssertEqual(decoded.savedSupersetId(for: removed), "pair", "a resumed session still knows it")
    }

    private func list(_ exercises: [WorkoutExercise], supersets: [Superset]) -> SessionList {
        SessionList(sections: [section], exercises: exercises, supersets: supersets, defaultRest: 90)
    }

    private func currentRowID(_ list: SessionList, logged: [String: Int],
                              skippedSupersets: Set<String> = []) -> String? {
        list.currentRowID(loggedCounts: logged, selectedChoices: [:], skippedExerciseIDs: [],
                          skippedSupersetIDs: skippedSupersets, skippedSectionIDs: [])
    }

    private func exercise(id: String, sortOrder: Int, supersetId: String? = nil,
                          suggestedSets: Int? = nil) throws -> WorkoutExercise {
        let group = supersetId.map { #""\#($0)""# } ?? "null"
        let sets = suggestedSets.map(String.init) ?? "null"
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(#"""
        {"id": "\#(id)", "workout_id": "workout", "movement_id": null, "movement_name": "Horizontal Pull",
         "exercise_name": "Row", "exercise_type": "set", "section": "main", "section_id": "s",
         "sort_order": \#(sortOrder), "suggested_sets": \#(sets), "is_bilateral": true, "is_optional": false,
         "has_photo": false, "superset_id": \#(group)}
        """#.utf8))
    }

    private func superset(id: String, rounds: Int) -> Superset {
        Superset(
            id: id, workoutId: "workout", name: "", section: "main", sectionId: "s",
            sortOrder: 0, rounds: rounds, groupKind: .superset, isOptional: false,
            restBetweenExercisesSec: 0, restAfterRoundSec: 0
        )
    }
}
