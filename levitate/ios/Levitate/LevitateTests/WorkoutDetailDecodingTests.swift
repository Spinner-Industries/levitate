import XCTest
@testable import Levitate

final class WorkoutDetailDecodingTests: XCTestCase {
    func testDecodesOrderedSectionsAndCustomSectionAssignments() throws {
        let data = Data(#"""
        {
          "id": "workout-1",
          "name": "Custom sections",
          "workout_type": "personalized",
          "default_session_mode": "youLead",
          "default_rest_duration": 60,
          "edit_permission": "full",
          "notes": null,
          "sport_id": null,
          "sport_name": null,
          "setup_duration": 0,
          "exercise_count": 1,
          "root_id": "root-1",
          "version": 1,
          "sections": [
            {"id": "section-main", "name": "Main", "sort_order": 0, "is_optional": false},
            {"id": "section-strength", "name": "Strength", "sort_order": 1, "is_optional": true}
          ],
          "exercises": [{
            "id": "exercise-1",
            "workout_id": "workout-1",
            "movement_id": null,
            "movement_name": "Deadlift",
            "exercise_name": "Deadlift",
            "exercise_type": "set",
            "section": "strength",
            "section_id": "section-strength",
            "sort_order": 0,
            "is_bilateral": false,
            "is_optional": true,
            "has_photo": false
          }],
          "supersets": [{
            "id": "superset-1",
            "workout_id": "workout-1",
            "name": "Strength Pair",
            "section": "strength",
            "section_id": "section-strength",
            "sort_order": 0,
            "rounds": 3,
            "group_kind": "choice",
            "is_optional": false,
            "rest_between_exercises_sec": 0,
            "rest_after_round_sec": 60
          }]
        }
        """#.utf8)

        let detail = try JSONDecoder().decode(WorkoutDetail.self, from: data)

        XCTAssertEqual(detail.sections.map(\.id), ["section-main", "section-strength"])
        XCTAssertEqual(detail.sections.map(\.name), ["Main", "Strength"])
        XCTAssertEqual(detail.sections.map(\.sortOrder), [0, 1])
        XCTAssertEqual(detail.sections.map(\.isOptional), [false, true])
        XCTAssertEqual(detail.exercises.first?.sectionId, "section-strength")
        XCTAssertEqual(detail.exercises.first?.isOptional, true)
        XCTAssertEqual(detail.supersets.first?.sectionId, "section-strength")
        XCTAssertEqual(detail.supersets.first?.groupKind, .choice)
        XCTAssertEqual(detail.exercises.first?.section, "strength")
        XCTAssertEqual(detail.supersets.first?.section, "strength")
    }

    func testUnknownGroupKindFallsBackToSuperset() throws {
        let data = Data(#"""
        {
          "id": "workout-1", "name": "Future group", "workout_type": "personalized",
          "default_session_mode": "youLead", "default_rest_duration": 60,
          "edit_permission": "full", "notes": null, "sport_id": null, "sport_name": null,
          "setup_duration": 0, "exercise_count": 0, "root_id": "root-1", "version": 1,
          "sections": [], "exercises": [],
          "supersets": [{
            "id": "superset-1", "workout_id": "workout-1", "name": "Future",
            "section": "main", "section_id": null, "sort_order": 0, "rounds": 1,
            "group_kind": "future_kind", "is_optional": false,
            "rest_between_exercises_sec": 0, "rest_after_round_sec": 0
          }]
        }
        """#.utf8)

        let detail = try JSONDecoder().decode(WorkoutDetail.self, from: data)

        XCTAssertEqual(detail.supersets.first?.groupKind, .superset)
    }
}
