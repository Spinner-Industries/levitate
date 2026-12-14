import XCTest
@testable import Levitate

final class SessionRestTests: XCTestCase {
    func testStandaloneExerciseRestsOnItsOwnDuration() throws {
        let exercise = try exercise(id: "a", rest: 90)
        XCTAssertEqual(SessionRest.afterSet(for: exercise, superset: nil, members: [], defaultRestDuration: 60),
                       .init(duration: 90, restID: "a"))
    }

    func testStandaloneExerciseWithoutRestUsesTheWorkoutDefault() throws {
        let exercise = try exercise(id: "a", rest: nil)
        XCTAssertEqual(SessionRest.afterSet(for: exercise, superset: nil, members: [], defaultRestDuration: 60).duration, 60)
    }

    func testChooseOneMemberRestsLikeAStandaloneExercise() throws {
        let group = superset(kind: .choice, restBetween: 0, restAfterRound: 0)
        let a = try exercise(id: "a", rest: 75, supersetID: group.id)
        let b = try exercise(id: "b", rest: nil, supersetID: group.id, sortOrder: 1)

        XCTAssertEqual(SessionRest.afterSet(for: a, superset: group, members: [a, b], defaultRestDuration: 60),
                       .init(duration: 75, restID: "a"))
        XCTAssertEqual(SessionRest.afterSet(for: b, superset: group, members: [a, b], defaultRestDuration: 60),
                       .init(duration: 60, restID: "b"), "the last member of a Choose one group is not an end of round")
        XCTAssertTrue(SessionRest.restsOnOwnDuration(a, in: [group]))
    }

    func testSupersetMemberRestsBetweenExercisesThenAfterTheRound() throws {
        let group = superset(kind: .superset, restBetween: 15, restAfterRound: 120)
        let a = try exercise(id: "a", rest: 75, supersetID: group.id)
        let b = try exercise(id: "b", rest: 75, supersetID: group.id, sortOrder: 1)

        XCTAssertEqual(SessionRest.afterSet(for: a, superset: group, members: [b, a], defaultRestDuration: 60),
                       .init(duration: 15, restID: "a"))
        XCTAssertEqual(SessionRest.afterSet(for: b, superset: group, members: [b, a], defaultRestDuration: 60),
                       .init(duration: 120, restID: "afterround-ss"))
        XCTAssertFalse(SessionRest.restsOnOwnDuration(a, in: [group]))
    }

    func testEditingASupersetsBetweenExercisesRestSetsItForEveryMember() throws {
        let a = try exercise(id: "a", rest: nil, supersetID: "ss")
        let b = try exercise(id: "b", rest: nil, supersetID: "ss", sortOrder: 1)
        let alone = try exercise(id: "c", rest: nil)

        XCTAssertEqual(SessionRest.groupRestIDs(editing: "a", exercises: [a, b, alone]), ["a", "b"])
        XCTAssertEqual(SessionRest.groupRestIDs(editing: "afterround-ss", exercises: [a, b, alone]), ["afterround-ss"],
                       "the between-rounds rest is one pane")
    }

    // MARK: - Fixtures

    private func superset(kind: SupersetGroupKind, restBetween: Int, restAfterRound: Int) -> Superset {
        Superset(id: kind == .choice ? "choice" : "ss", workoutId: "w", name: "", section: "main",
                 sectionId: nil, sortOrder: 0, rounds: 1, groupKind: kind,
                 isOptional: false, restBetweenExercisesSec: restBetween, restAfterRoundSec: restAfterRound)
    }

    private func exercise(id: String, rest: Int?, supersetID: String? = nil, sortOrder: Int = 0) throws -> WorkoutExercise {
        let json = #"""
        {"id": "\#(id)", "workout_id": "w", "movement_id": null, "movement_name": "Squat",
         "exercise_name": "Back Squat", "exercise_type": "set", "section": "main", "section_id": null,
         "sort_order": \#(sortOrder), "suggested_sets": 3, "suggested_reps": 8,
         "rest_duration": \#(rest.map(String.init) ?? "null"),
         "superset_id": \#(supersetID.map { "\"\($0)\"" } ?? "null"),
         "has_photo": false, "laterality": "bilateral", "is_bilateral": true}
        """#
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(json.utf8))
    }
}
