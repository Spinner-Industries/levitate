import XCTest
import Foundation
@testable import Levitate

/// AuthKit decodes with a plain `JSONDecoder()`, so these payloads are decoded the
/// same way here. Both cases were silent failures found in the 1.0.0 dry run.
final class EquipmentAndSetLogDecodingTests: XCTestCase {

    /// The API sends ISO-8601 strings with fractional seconds. A `Date` field made
    /// every band and machine catalog fetch fail, so pickers showed an empty catalog.
    func testCatalogEquipmentDecodesWithISOStringDates() throws {
        let machines = #"[{"id":"m1","name":"Echo Bike","brand":"Rogue","base_weight_kg":32,"image_url":null,"notes":null,"machine_category":"cardio","weight_stack_kg":null,"min_weight_kg":null,"max_weight_kg":null,"weight_increment_kg":2.5,"is_custom":false,"catalog_status":"approved","catalog_note":null,"created_by":null,"created_at":"2026-05-28T15:01:05.244147Z","updated_at":"2026-05-28T15:01:05.244147Z"}]"#
        let decodedMachines = try JSONDecoder().decode([MachineType].self, from: Data(machines.utf8))
        XCTAssertEqual(decodedMachines.first?.name, "Echo Bike")

        let bands = #"[{"id":"b1","company":"TheraBand","color":"Red","resistance_level":"Medium","swatch_hex":"E53935","is_custom":false,"catalog_status":"approved","catalog_note":null,"created_by":null,"created_at":"2026-09-29T16:31:15.5Z","updated_at":"2026-09-29T16:31:15.5Z"}]"#
        let decodedBands = try JSONDecoder().decode([BandType].self, from: Data(bands.utf8))
        XCTAssertEqual(decodedBands.first?.color, "Red")
    }

    /// History groups by the exercise the user picked, not the underlying movement,
    /// and reads the right-side duration under the key the API actually sends.
    func testSetLogUsesExerciseNameAndRightSideDuration() throws {
        let json = #"{"id":"s1","exercise_id":"we1","movement_name":"Squat (Back Loaded)","exercise_name":"Air Squat","set_number":1,"weight":null,"weight_unit":"lb","reps":15,"duration_seconds":30,"distance":null,"distance_unit":null,"band_brand":null,"band_color":null,"rir":null,"rir_right":null,"weight_right":null,"reps_right":null,"duration_seconds_right":28,"distance_right":null}"#
        let set = try JSONDecoder().decode(SetLog.self, from: Data(json.utf8))
        XCTAssertEqual(set.displayName, "Air Squat")
        XCTAssertEqual(set.durationRight, 28)
        XCTAssertTrue(set.isUnilateral)
    }

    func testSetLogFallsBackToMovementNameWithoutExerciseName() throws {
        let json = #"{"id":"s1","exercise_id":null,"movement_name":"Trunk Flexion","set_number":1,"weight":null,"weight_unit":"lb","reps":10,"duration_seconds":null,"distance":null,"distance_unit":null,"band_brand":null,"band_color":null,"weight_right":null,"reps_right":null,"duration_seconds_right":null,"distance_right":null}"#
        let set = try JSONDecoder().decode(SetLog.self, from: Data(json.utf8))
        XCTAssertEqual(set.displayName, "Trunk Flexion")
    }
}
