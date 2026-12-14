import XCTest
import Foundation
@testable import Levitate

/// ADR 031 Task 5: each logged set snapshots the prescription shown when it was logged.
final class PrescribedTargetTests: XCTestCase {

    func testPerSetRowSnapshotsBothBoundsAndLoad() throws {
        let ex = try exercise(rows: [
            #"{"reps_lo":5,"reps_hi":8,"target_rir_lo":1,"target_rir_hi":3,"target_weight":135,"target_weight_unit":"lb"}"#,
        ])
        XCTAssertEqual(
            PrescribedTarget.resolve(for: ex, setIndex: 0, weightUnit: "lb"),
            PrescribedTarget(weight: 135, repsLo: 5, repsHi: 8, rirLo: 1, rirHi: 3)
        )
    }

    func testSingleValuesFillBothBounds() throws {
        // An RPE-only ramp row arrives with just target_rir_hi.
        let ex = try exercise(rows: [#"{"reps_lo":10,"target_rpe_lo":8,"target_rir_hi":2}"#])
        XCTAssertEqual(
            PrescribedTarget.resolve(for: ex, setIndex: 0, weightUnit: "lb"),
            PrescribedTarget(weight: nil, repsLo: 10, repsHi: 10, rirLo: 2, rirHi: 2)
        )
    }

    func testRowIsChosenByLoggedSetIndex() throws {
        let ex = try exercise(rows: [
            #"{"set_type":"warmup","reps_lo":10}"#,
            #"{"reps_lo":5}"#,
        ])
        XCTAssertEqual(PrescribedTarget.resolve(for: ex, setIndex: 1, weightUnit: "lb")?.repsLo, 5)
        XCTAssertNil(PrescribedTarget.resolve(for: ex, setIndex: 2, weightUnit: "lb"), "an extra set past the plan has no target")
    }

    func testTargetLoadIsConvertedToTheSetsUnit() throws {
        let ex = try exercise(rows: [#"{"reps_lo":5,"target_weight":60,"target_weight_unit":"kg"}"#])
        XCTAssertEqual(PrescribedTarget.resolve(for: ex, setIndex: 0, weightUnit: "kg")?.weight, 60)
        XCTAssertEqual(PrescribedTarget.resolve(for: ex, setIndex: 0, weightUnit: "lb")?.weight, 132.28)

        let pounds = try exercise(rows: [#"{"reps_lo":5,"target_weight":100}"#])
        XCTAssertEqual(PrescribedTarget.resolve(for: pounds, setIndex: 0, weightUnit: "kg")?.weight, 45.36)
    }

    func testAMRAPRowHasNoRepTarget() throws {
        let ex = try exercise(rows: [
            #"{"set_type":"amrap","reps_lo":10,"target_rir_lo":0,"target_rir_hi":0}"#,
            #"{"set_type":"max_unbroken","reps_lo":10}"#,
        ])
        XCTAssertEqual(
            PrescribedTarget.resolve(for: ex, setIndex: 0, weightUnit: "lb"),
            PrescribedTarget(weight: nil, repsLo: nil, repsHi: nil, rirLo: 0, rirHi: 0)
        )
        XCTAssertNil(PrescribedTarget.resolve(for: ex, setIndex: 1, weightUnit: "lb"))
    }

    func testSuggestedRepsWithoutPerSetRows() throws {
        let ex = try exercise(suggestedSets: 3, suggestedReps: 8)
        XCTAssertEqual(
            PrescribedTarget.resolve(for: ex, setIndex: 2, weightUnit: "lb"),
            PrescribedTarget(weight: nil, repsLo: 8, repsHi: 8, rirLo: nil, rirHi: nil)
        )
        XCTAssertNil(PrescribedTarget.resolve(for: ex, setIndex: 3, weightUnit: "lb"))

        let superset = try exercise(suggestedSets: nil, suggestedReps: 8)
        XCTAssertEqual(PrescribedTarget.resolve(for: superset, setIndex: 4, weightUnit: "lb")?.repsLo, 8)
    }

    func testNothingNumericPrescribedIsNil() throws {
        XCTAssertNil(PrescribedTarget.resolve(for: try exercise(suggestedReps: nil), setIndex: 0, weightUnit: "lb"))
        XCTAssertNil(PrescribedTarget.resolve(for: try exercise(type: "timer", suggestedReps: 8), setIndex: 0, weightUnit: "lb"))
        XCTAssertNil(PrescribedTarget.resolve(for: try exercise(rows: [#"{"weight_hint":"light band"}"#]), setIndex: 0, weightUnit: "lb"))
    }

    func testFreeFormExercisesNeverCarryATarget() throws {
        let ex = try exercise(workoutID: "", suggestedSets: 3, suggestedReps: 8)
        XCTAssertNil(PrescribedTarget.resolve(for: ex, setIndex: 0, weightUnit: "lb"))
    }

    // MARK: - Wire format

    func testPrescriptionDecodesTargetLoad() throws {
        let json = #"[{"id":"a","workout_exercise_id":"we","set_index":1,"set_type":"working","target_weight":135,"target_weight_unit":"lb","weight_hint":"belt"},{"id":"b","workout_exercise_id":"we","set_index":2,"set_type":"working","target_weight":62.5,"target_weight_unit":"kg"},{"id":"c","workout_exercise_id":"we","set_index":3,"set_type":"working","weight_hint":"bodyweight"}]"#
        let sets = try JSONDecoder().decode([WorkoutExerciseSet].self, from: Data(json.utf8))
        XCTAssertEqual(sets.map(\.targetWeightLabel), ["135 lb", "62.5 kg", nil])
        XCTAssertEqual(sets[0].weightHint, "belt")
    }

    func testSetLogInputSendsTargetsOnlyWhenPresent() throws {
        var input = SetLogInput(
            exerciseID: "we", movementName: "Bench", setNumber: 1,
            weight: 140, weightUnit: "lb", reps: 5, durationSeconds: nil,
            distance: nil, distanceUnit: nil, bandBrand: nil, bandColor: nil,
            rir: 2, rirRight: nil, weightRight: nil, repsRight: nil,
            durationRight: nil, distanceRight: nil
        )
        var object = try encoded(input)
        XCTAssertFalse(object.keys.contains { $0.hasPrefix("target_") })

        input.targetWeight = 135
        input.targetRepsLo = 5
        input.targetRepsHi = 8
        input.targetRirLo = 1
        input.targetRirHi = 3
        object = try encoded(input)
        XCTAssertEqual(object["target_weight"] as? Double, 135)
        XCTAssertEqual(object["target_reps_lo"] as? Int, 5)
        XCTAssertEqual(object["target_reps_hi"] as? Int, 8)
        XCTAssertEqual(object["target_rir_lo"] as? Int, 1)
        XCTAssertEqual(object["target_rir_hi"] as? Int, 3)
    }

    // MARK: - Helpers

    private func encoded(_ input: SetLogInput) throws -> [String: Any] {
        try XCTUnwrap(JSONSerialization.jsonObject(with: JSONEncoder().encode(input)) as? [String: Any])
    }

    /// Builds a WorkoutExercise from JSON. Each row is a partial set object; the
    /// required id/index/type fields are filled in unless the row sets them.
    private func exercise(
        workoutID: String = "w",
        type: String = "set",
        suggestedSets: Int? = nil,
        suggestedReps: Int? = 8,
        rows: [String] = []
    ) throws -> WorkoutExercise {
        let sets = try rows.enumerated().map { index, row -> [String: Any] in
            var object = try XCTUnwrap(JSONSerialization.jsonObject(with: Data(row.utf8)) as? [String: Any])
            object["id"] = "r\(index)"
            object["workout_exercise_id"] = "e"
            object["set_index"] = index + 1
            if object["set_type"] == nil { object["set_type"] = "working" }
            return object
        }
        let object: [String: Any?] = [
            "id": "e", "workout_id": workoutID, "movement_id": nil, "movement_name": "Bench",
            "exercise_name": "Bench", "exercise_type": type, "section": "main",
            "section_id": nil, "sort_order": 0, "suggested_sets": suggestedSets,
            "suggested_reps": suggestedReps, "resistance_type": nil, "weight_type": nil,
            "is_bilateral": true, "suggested_duration": nil, "suggested_distance": nil,
            "distance_unit": nil, "rest_duration": nil, "inter_side_rest_sec": nil,
            "notes": nil, "superset_id": nil, "is_optional": false,
            "movement_notes": nil, "video_url": nil, "has_photo": false,
            "movement_instructions": nil, "catalog_exercise_id": nil,
            "sets": rows.isEmpty ? nil : sets,
        ]
        let data = try JSONSerialization.data(withJSONObject: object.mapValues { $0 ?? NSNull() })
        return try JSONDecoder().decode(WorkoutExercise.self, from: data)
    }
}
