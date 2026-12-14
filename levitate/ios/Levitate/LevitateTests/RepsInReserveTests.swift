import XCTest
import Foundation
import SwiftUI
@testable import Levitate

/// ADR 031: reps in reserve is the only set-level effort scale the app shows.
final class RepsInReserveTests: XCTestCase {

    // MARK: - Picker labels

    func testPickerOffersZeroThroughFiveWithFiveShownAsFivePlus() {
        XCTAssertEqual(RepsInReserve.values, [0, 1, 2, 3, 4, 5])
        XCTAssertEqual(RepsInReserve.values.map(RepsInReserve.label), ["0", "1", "2", "3", "4", "5+"])
    }

    func testPrescribedRangeLabels() {
        XCTAssertEqual(RepsInReserve.rangeLabel(lo: 1, hi: 3), "1–3")
        XCTAssertEqual(RepsInReserve.rangeLabel(lo: 4, hi: 5), "4–5+")
        XCTAssertEqual(RepsInReserve.rangeLabel(lo: 2, hi: 2), "2")
        XCTAssertEqual(RepsInReserve.rangeLabel(lo: 2, hi: nil), "2")
        XCTAssertEqual(RepsInReserve.rangeLabel(lo: nil, hi: 2), "2")
        XCTAssertEqual(RepsInReserve.rangeLabel(lo: nil, hi: nil), "—")
    }

    // MARK: - Input row layout

    /// Reps, "@", weight, unit and RIR share one row up to the largest standard size;
    /// accessibility sizes stack them so nothing overlaps or wraps (#2117).
    func testWeightedSetInputStacksOnlyAtAccessibilitySizes() {
        for size in [DynamicTypeSize.xSmall, .large, .xxxLarge] {
            XCTAssertFalse(WeightedSetInput.stacksFields(at: size), "\(size)")
        }
        for size in [DynamicTypeSize.accessibility1, .accessibility3, .accessibility5] {
            XCTAssertTrue(WeightedSetInput.stacksFields(at: size), "\(size)")
        }
    }

    /// The Workout Mode toolbar stays at the default size so the trailing buttons never
    /// cover the elapsed timer at accessibility sizes (#2119).
    func testWorkoutModeToolbarCapsAtDefaultSize() {
        XCTAssertEqual(WorkoutModeView.toolbarTypeSizeLimit, .large)
        XCTAssertFalse(WorkoutModeView.toolbarTypeSizeLimit.isAccessibilitySize)
    }

    /// A logged set's description sits beside "Set n" up to the largest standard size
    /// and moves below it at accessibility sizes so it no longer wraps per character (#2128).
    func testLoggedSetDescriptionStacksOnlyAtAccessibilitySizes() {
        for size in [DynamicTypeSize.xSmall, .large, .xxxLarge] {
            XCTAssertFalse(workoutLoggedSetStacksDescription(at: size), "\(size)")
        }
        for size in [DynamicTypeSize.accessibility1, .accessibility3, .accessibility5] {
            XCTAssertTrue(workoutLoggedSetStacksDescription(at: size), "\(size)")
        }
    }

    func testLoggedSetSummary() {
        XCTAssertEqual(RepsInReserve.summary(left: 2, right: nil), "RIR 2")
        XCTAssertEqual(RepsInReserve.summary(left: 5, right: 0), "RIR L 5+ · R 0")
        XCTAssertEqual(RepsInReserve.summary(left: nil, right: 1), "RIR R 1")
        XCTAssertNil(RepsInReserve.summary(left: nil, right: nil))
    }

    // MARK: - Inline control (#2348)

    func testTappingAValueSelectsIt() {
        XCTAssertEqual(RepsInReserve.tapped(2, current: nil), 2)
        XCTAssertEqual(RepsInReserve.tapped(0, current: 3), 0, "0 (to failure) is a value")
    }

    func testTappingTheSelectedValueClearsIt() {
        XCTAssertNil(RepsInReserve.tapped(2, current: 2))
        XCTAssertNil(RepsInReserve.tapped(0, current: 0))
    }

    /// The final working set used to open a sheet when RIR was blank; now it simply logs without RIR.
    func testABlankRIRLogsNoRIR() {
        let set = ExerciseInput(repsText: "8").loggedSet(for: "set", laterality: .unilateral,
                                                        weightUnit: "lb", distanceUnit: nil)
        XCTAssertNil(set.rir)
        XCTAssertNil(set.rirRight)
    }

    // MARK: - Wire format

    func testSetLogDecodesRIRAndIgnoresLegacyEffortFields() throws {
        let json = #"{"id":"s1","exercise_id":null,"movement_name":"Row","set_number":1,"weight":50,"weight_unit":"lb","reps":8,"duration_seconds":null,"distance":null,"distance_unit":null,"band_brand":null,"band_color":null,"rpe":8,"rpe_right":9,"rir":2,"rir_right":1,"weight_right":45,"reps_right":8,"duration_seconds_right":null,"distance_right":null}"#
        let set = try JSONDecoder().decode(SetLog.self, from: Data(json.utf8))
        XCTAssertEqual(set.rir, 2)
        XCTAssertEqual(set.rirRight, 1)
    }

    func testSetLogWithoutRIRFieldsDecodesAsNil() throws {
        let json = #"{"id":"s1","exercise_id":null,"movement_name":"Row","set_number":1,"weight":50,"weight_unit":"lb","reps":8,"rpe":8}"#
        let set = try JSONDecoder().decode(SetLog.self, from: Data(json.utf8))
        XCTAssertNil(set.rir)
        XCTAssertNil(set.rirRight)
    }

    func testPrescriptionDecodesRIRTargets() throws {
        let json = #"[{"id":"a","workout_exercise_id":"we","set_index":1,"set_type":"working","target_rpe_lo":7,"target_rpe_hi":9,"target_rir_lo":1,"target_rir_hi":3},{"id":"b","workout_exercise_id":"we","set_index":2,"set_type":"working"}]"#
        let sets = try JSONDecoder().decode([WorkoutExerciseSet].self, from: Data(json.utf8))
        XCTAssertEqual(sets[0].rirLabel, "1–3")
        XCTAssertEqual(sets[1].rirLabel, "—")
    }

    /// A trainer's RPE 8→9→10 ramp arrives from the API as RIR 2→1→0.
    func testConvertedRampShowsAsRIR() throws {
        let json = #"[{"id":"a","workout_exercise_id":"we","set_index":1,"set_type":"working","target_rpe_lo":8,"target_rir_hi":2},{"id":"b","workout_exercise_id":"we","set_index":2,"set_type":"working","target_rpe_lo":9,"target_rir_hi":1},{"id":"c","workout_exercise_id":"we","set_index":3,"set_type":"working","target_rpe_lo":10,"target_rir_hi":0}]"#
        let sets = try JSONDecoder().decode([WorkoutExerciseSet].self, from: Data(json.utf8))
        XCTAssertEqual(sets.map(\.rirLabel), ["2", "1", "0"])
    }

    func testSetLogInputSendsOnlyRIR() throws {
        let input = SetLogInput(
            exerciseID: "we", movementName: "Row", setNumber: 1,
            weight: 50, weightUnit: "lb", reps: 8, durationSeconds: nil,
            distance: nil, distanceUnit: nil, bandBrand: nil, bandColor: nil,
            rir: 2, rirRight: nil, weightRight: nil, repsRight: nil,
            durationRight: nil, distanceRight: nil
        )
        let object = try XCTUnwrap(
            JSONSerialization.jsonObject(with: JSONEncoder().encode(input)) as? [String: Any]
        )
        XCTAssertEqual(object["rir"] as? Int, 2)
        XCTAssertNil(object["rir_right"])
        XCTAssertFalse(object.keys.contains { $0.hasPrefix("rpe") })
    }

}
