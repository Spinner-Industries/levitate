import XCTest
@testable import Levitate

/// Saving a cardio exercise takes two calls, the exercise and then its cardio
/// details. It is saved only when both succeed.
@MainActor
final class CardioExerciseSaveTests: XCTestCase {

    func testAFailedCardioStepReportsTheErrorAndSavesNothing() async throws {
        let exercise = try exercise()
        var saved: [WorkoutExercise] = []
        do {
            saved.append(try await EditWorkoutExerciseView.save(exerciseType: "cardio") {
                exercise
            } setCardio: { _ in
                throw URLError(.notConnectedToInternet)
            })
            XCTFail("expected the cardio step's error")
        } catch {
            XCTAssertEqual((error as? URLError)?.code, .notConnectedToInternet)
        }
        XCTAssertTrue(saved.isEmpty, "onSaved gets nothing to report")
    }

    func testSavingAgainAfterAFailedCardioStepRepeatsBoth() async throws {
        let exercise = try exercise()
        let cardio = self.cardio
        var calls: [String] = []
        var isOffline = true
        func save() async throws -> WorkoutExercise {
            try await EditWorkoutExerciseView.save(exerciseType: "cardio") {
                calls.append("exercise")
                return exercise
            } setCardio: { updated in
                calls.append("cardio \(updated.id)")
                if isOffline { throw URLError(.timedOut) }
                return cardio
            }
        }
        _ = try? await save()
        isOffline = false
        let updated = try await save()
        XCTAssertEqual(calls, ["exercise", "cardio we-1", "exercise", "cardio we-1"])
        XCTAssertEqual(updated.cardio?.modality, "row")
    }

    func testAFailedExerciseStepNeverSendsTheCardioDetails() async throws {
        do {
            _ = try await EditWorkoutExerciseView.save(exerciseType: "cardio") {
                throw URLError(.timedOut)
            } setCardio: { [cardio] _ in
                XCTFail("no call expected")
                return cardio
            }
            XCTFail("expected the exercise step's error")
        } catch {
            XCTAssertEqual((error as? URLError)?.code, .timedOut)
        }
    }

    func testOtherExerciseTypesSendNoCardioDetails() async throws {
        let exercise = try exercise()
        let updated = try await EditWorkoutExerciseView.save(exerciseType: "timer") {
            exercise
        } setCardio: { [cardio] _ in
            XCTFail("no call expected")
            return cardio
        }
        XCTAssertNil(updated.cardio)
    }

    // MARK: - Assigning cardio

    func testAssigningCardioLeavesEveryOtherFieldEqual() throws {
        let original = try exercise()
        var updated = original
        updated.cardio = cardio

        XCTAssertEqual(updated.cardio?.modality, "row")
        var before = try fields(original)
        var after = try fields(updated)
        before["cardio"] = nil
        after["cardio"] = nil
        XCTAssertEqual(before["slot_kind"] as? String, "family", "the fixture fills the fields a copy by hand missed")
        XCTAssertEqual(before as NSDictionary, after as NSDictionary)
    }

    // MARK: - Fixtures

    private let cardio = WorkoutExerciseCardio(id: "c-1", workoutExerciseId: "we-1", modality: "row", notes: nil)

    private func fields(_ exercise: WorkoutExercise) throws -> [String: Any] {
        let data = try JSONEncoder().encode(exercise)
        return try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }

    private func exercise() throws -> WorkoutExercise {
        let json = #"""
        {"id": "we-1", "workout_id": "w-1", "movement_id": "m-1", "movement_name": "Cardio",
         "exercise_name": "Easy Cardio", "exercise_type": "cardio", "section": "main", "section_id": "s-1",
         "sort_order": 4, "suggested_sets": 1, "suggested_reps": 2, "resistance_type": "machine",
         "weight_type": "barbell", "laterality": "unilateral", "is_bilateral": false,
         "suggested_duration": 600, "suggested_distance": 2.5, "distance_unit": "km",
         "rest_duration": 90, "inter_side_rest_sec": 15, "notes": "Easy pace", "superset_id": "ss-1",
         "is_optional": true, "movement_notes": "Breathe", "video_url": "https://example.test/v",
         "has_photo": true, "movement_instructions": ["Start slow"], "catalog_exercise_id": "e-1",
         "sets": [], "alternatives": [], "slot_kind": "family", "family_id": "f-1",
         "muscle_groups": ["Hamstrings"], "default_exercise_id": "e-1", "excluded_exercise_ids": ["e-2"],
         "options": [], "selected_exercise_id": "e-1"}
        """#
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(json.utf8))
    }
}
