import XCTest
@testable import Levitate

/// Which exercises' set entry takes a weight (#55): a bodyweight exercise the
/// plan loads (its Suggested row names a weight) does, as a weighted one does.
final class WorkoutExerciseLogsWeightTests: XCTestCase {
    private func exercise(resistance: String?, laterality: String = "bilateral",
                          targetWeights: [Double?] = []) throws -> WorkoutExercise {
        let type = resistance.map { "\"\($0)\"" } ?? "null"
        let sets = targetWeights.enumerated().map { index, weight in
            let target = weight.map { #","target_weight":\#($0),"target_weight_unit":"lb""# } ?? ""
            return #"{"id":"r\#(index)","workout_exercise_id":"lunge-1","set_index":\#(index + 1),"set_type":"working","reps_lo":10\#(target)}"#
        }
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(#"""
        {"id": "lunge-1", "workout_id": "workout-1", "movement_name": "Lunge", "exercise_name": "Lunge",
         "exercise_type": "set", "section": "main", "sort_order": 0, "laterality": "\#(laterality)",
         "has_photo": false, "resistance_type": \#(type), "sets": [\#(sets.joined(separator: ","))]}
        """#.utf8))
    }

    func testWeightedExerciseLogsWeight() throws {
        XCTAssertTrue(try exercise(resistance: "weight").logsWeight)
        XCTAssertTrue(try exercise(resistance: "machine").logsWeight)
        XCTAssertTrue(try exercise(resistance: nil).logsWeight)
    }

    func testBandLogsNoWeight() throws {
        XCTAssertFalse(try exercise(resistance: "band").logsWeight)
        XCTAssertFalse(try exercise(resistance: "band", targetWeights: [25]).logsWeight)
    }

    func testPlainBodyweightLogsNoWeight() throws {
        XCTAssertFalse(try exercise(resistance: "bodyweight").logsWeight)
        XCTAssertFalse(try exercise(resistance: "bodyweight", targetWeights: [nil, nil]).logsWeight)
    }

    func testBodyweightWithSuggestedWeightLogsWeight() throws {
        XCTAssertTrue(try exercise(resistance: "bodyweight", targetWeights: [25, 25, 30]).logsWeight)
        XCTAssertTrue(try exercise(resistance: "bodyweight", targetWeights: [nil, 25]).logsWeight,
                      "a weight on any set of the prescription loads the exercise")
    }

    func testLoadedBodyweightLogsWeightOnEachSidePinned() throws {
        let lunge = try exercise(resistance: "bodyweight", laterality: "unilateral", targetWeights: [25])
        XCTAssertTrue(GroupSideOrder.exercise(lunge, on: .left).logsWeight)
        XCTAssertTrue(GroupSideOrder.exercise(lunge, on: .right).logsWeight)
    }
}
