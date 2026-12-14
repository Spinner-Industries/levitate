import XCTest
import Foundation
@testable import Levitate

/// ADR 031 Task 6: why a set ended.
final class SetTerminationTests: XCTestCase {

    private let range = PrescribedTarget(repsLo: 5, repsHi: 8)

    func testRawValuesMatchTheAPI() {
        XCTAssertEqual(
            SetTerminationReason.allCases.map(\.rawValue),
            ["hit_target", "too_easy", "form_breakdown", "pain", "out_of_time", "equipment_unavailable"]
        )
        XCTAssertEqual(SetTerminationReason.shortfall, [.formBreakdown, .pain, .outOfTime, .equipmentUnavailable])
    }

    // MARK: - Rep outcome

    func testOutcomeAgainstAnInclusiveRange() {
        XCTAssertEqual(RepOutcome.of(reps: [4], target: range), .belowRange)
        XCTAssertEqual(RepOutcome.of(reps: [5], target: range), .inRange)
        XCTAssertEqual(RepOutcome.of(reps: [8], target: range), .inRange)
        XCTAssertEqual(RepOutcome.of(reps: [9], target: range), .aboveRange)
    }

    func testOutcomeAgainstASingleTarget() {
        let single = PrescribedTarget(repsLo: 5, repsHi: nil)
        XCTAssertEqual(RepOutcome.of(reps: [4], target: single), .belowRange)
        XCTAssertEqual(RepOutcome.of(reps: [5], target: single), .inRange)
        XCTAssertEqual(RepOutcome.of(reps: [6], target: single), .aboveRange)
    }

    func testNoTargetOrNoReps() {
        XCTAssertEqual(RepOutcome.of(reps: [5], target: nil), .noTarget)
        XCTAssertEqual(RepOutcome.of(reps: [5], target: PrescribedTarget(rirLo: 1, rirHi: 2)), .noTarget)
        XCTAssertEqual(RepOutcome.of(reps: [nil], target: range), .noTarget)
    }

    func testUnilateralOutcomeUsesBothSides() {
        XCTAssertEqual(RepOutcome.of(reps: [8, 4], target: range), .belowRange, "either side short is a shortfall")
        XCTAssertEqual(RepOutcome.of(reps: [9, 8], target: range), .inRange)
        XCTAssertEqual(RepOutcome.of(reps: [9, 10], target: range), .aboveRange, "both sides must exceed")
    }

    func testWhatEachOutcomeRecordsAndOffers() {
        // In range: hit_target with no tap; pain still one tap away.
        XCTAssertEqual(RepOutcome.inRange.automaticReason, .hitTarget)
        XCTAssertFalse(RepOutcome.inRange.asksForShortfall)
        XCTAssertEqual(RepOutcome.inRange.quickActions, [.pain])

        // Below: nothing automatic, the "Why short?" chip shows, pain available.
        XCTAssertNil(RepOutcome.belowRange.automaticReason)
        XCTAssertTrue(RepOutcome.belowRange.asksForShortfall)
        XCTAssertEqual(RepOutcome.belowRange.quickActions, [.pain])

        // Above: no required tap; too_easy and pain offered.
        XCTAssertNil(RepOutcome.aboveRange.automaticReason)
        XCTAssertFalse(RepOutcome.aboveRange.asksForShortfall)
        XCTAssertEqual(RepOutcome.aboveRange.quickActions, [.tooEasy, .pain])

        XCTAssertNil(RepOutcome.noTarget.automaticReason)
        XCTAssertFalse(RepOutcome.noTarget.asksForShortfall)
        XCTAssertEqual(RepOutcome.noTarget.quickActions, [.pain])
    }

    // MARK: - Logged sets

    func testLoggedSetIgnoresAnUnperformedRightSide() {
        // A single-side unilateral set stores 0 on the right; it must not read as a shortfall.
        let set = loggedSet(reps: 6, repsRight: 0)
        XCTAssertEqual(set.repOutcome, .inRange)
        XCTAssertEqual(loggedSet(reps: 6, repsRight: 3).repOutcome, .belowRange)
    }

    // MARK: - "Why short?" chip (#2348)

    func testAShortWorkingSetShowsTheChip() {
        XCTAssertTrue(loggedSet(reps: 3).asksWhyShort)
    }

    func testNoChipInRangeOrOver() {
        XCTAssertFalse(loggedSet(reps: 8).asksWhyShort)
        XCTAssertFalse(loggedSet(reps: 12).asksWhyShort)
    }

    func testNoChipOnAWarmupSet() {
        var warmup = loggedSet(reps: 3)
        warmup.isWorking = false
        XCTAssertFalse(warmup.asksWhyShort)
    }

    func testTheChipReadsTheReasonOnceChosen() {
        var short = loggedSet(reps: 3)
        XCTAssertEqual(WhyShortChip.title(for: short), "Why short?")
        short.terminationReason = .formBreakdown
        XCTAssertEqual(WhyShortChip.title(for: short), "Form broke down")
    }

    func testTheChipOffersTheShortfallReasons() {
        XCTAssertEqual(WhyShortChip.reasons, SetTerminationReason.shortfall)
    }

    /// The chip stores what the sheet did: the reason picked, as is; picking it again clears it.
    func testChoosingAReasonStoresItAndChoosingItAgainClearsIt() {
        var short = loggedSet(reps: 3)
        for reason in SetTerminationReason.shortfall {
            XCTAssertEqual(short.toggling(reason), reason)
        }
        short.terminationReason = .outOfTime
        XCTAssertEqual(short.toggling(.outOfTime), nil)
        XCTAssertEqual(short.toggling(.equipmentUnavailable), .equipmentUnavailable)
        XCTAssertEqual(SetTerminationReason.outOfTime.rawValue, "out_of_time")
    }

    func testTogglingAQuickActionAndUndoingIt() {
        var set = loggedSet(reps: 6, reason: .hitTarget)
        XCTAssertEqual(set.toggling(.pain), .pain)
        set.terminationReason = .pain
        XCTAssertEqual(set.toggling(.pain), .hitTarget, "undo returns to the automatic reason")

        var over = loggedSet(reps: 10)
        XCTAssertEqual(over.toggling(.tooEasy), .tooEasy)
        over.terminationReason = .tooEasy
        XCTAssertNil(over.toggling(.tooEasy))
        XCTAssertEqual(over.toggling(.pain), .pain)

        var short = loggedSet(reps: 3, reason: .formBreakdown)
        XCTAssertEqual(short.toggling(.pain), .pain)
        short.terminationReason = .pain
        XCTAssertNil(short.toggling(.pain))
    }

    // MARK: - Working sets

    func testWorkingSetExcludesWarmupSectionsAndRows() throws {
        let ex = try exercise(section: "main", rows: ["warmup", "working"])
        XCTAssertFalse(ex.isWorkingSet(at: 0, sections: []))
        XCTAssertTrue(ex.isWorkingSet(at: 1, sections: []))
        XCTAssertTrue(ex.isWorkingSet(at: 2, sections: []), "an extra set past the plan still counts")

        XCTAssertFalse(try exercise(section: "warmup").isWorkingSet(at: 0, sections: []))
        XCTAssertFalse(try exercise(section: "cooldown").isWorkingSet(at: 0, sections: []))
        let custom = [WorkoutSection(id: "wu", name: "Warm-up", sortOrder: 0)]
        XCTAssertFalse(try exercise(section: "main", sectionID: "wu").isWorkingSet(at: 0, sections: custom))
    }

    func testLoggedSetTypeSnapshotsSectionThenPrescriptionRow() throws {
        let ex = try exercise(section: "main", rows: ["warmup", "working", "amrap"])
        XCTAssertEqual(ex.loggedSetType(at: 0, sections: []), "warmup")
        XCTAssertEqual(ex.loggedSetType(at: 1, sections: []), "working")
        XCTAssertEqual(ex.loggedSetType(at: 2, sections: []), "amrap")
        XCTAssertEqual(ex.loggedSetType(at: 3, sections: []), "working", "an extra set past the plan is a working set")
        XCTAssertEqual(try exercise(section: "main").loggedSetType(at: 0, sections: []), "working")

        XCTAssertEqual(try exercise(section: "warmup", rows: ["working"]).loggedSetType(at: 0, sections: []), "warmup")
        XCTAssertEqual(try exercise(section: "cooldown").loggedSetType(at: 0, sections: []), "cooldown")
        let custom = [WorkoutSection(id: "cd", name: "Cool Down", sortOrder: 2)]
        XCTAssertEqual(try exercise(section: "main", sectionID: "cd").loggedSetType(at: 0, sections: custom), "cooldown")
    }

    func testLoggedSetTypeAgreesWithWorkingSet() throws {
        for ex in [try exercise(section: "main", rows: ["warmup", "working", "max_unbroken"]),
                   try exercise(section: "warmup"), try exercise(section: "cooldown")] {
            for index in 0..<4 {
                let type = ex.loggedSetType(at: index, sections: [])
                XCTAssertEqual(ex.isWorkingSet(at: index, sections: []), type != "warmup" && type != "cooldown",
                               "\(ex.section) set \(index) is \(type)")
            }
        }
    }

    // MARK: - Wire format

    func testSetLogInputSendsSetTypeOnlyWhenPresent() throws {
        var input = SetLogInput(
            exerciseID: "we", movementName: "Squat", setNumber: 1,
            weight: 100, weightUnit: "lb", reps: 5, durationSeconds: nil,
            distance: nil, distanceUnit: nil, bandBrand: nil, bandColor: nil,
            rir: 2, rirRight: nil, weightRight: nil, repsRight: nil,
            durationRight: nil, distanceRight: nil
        )
        XCTAssertNil(try encoded(input)["set_type"])
        input.setType = "warmup"
        XCTAssertEqual(try encoded(input)["set_type"] as? String, "warmup")
    }

    func testSetLogInputSendsTheReasonOnlyWhenPresent() throws {
        var input = SetLogInput(
            exerciseID: "we", movementName: "Squat", setNumber: 1,
            weight: 100, weightUnit: "lb", reps: 5, durationSeconds: nil,
            distance: nil, distanceUnit: nil, bandBrand: nil, bandColor: nil,
            rir: nil, rirRight: nil, weightRight: nil, repsRight: nil,
            durationRight: nil, distanceRight: nil
        )
        XCTAssertNil(try encoded(input)["termination_reason"])
        input.terminationReason = SetTerminationReason.pain.rawValue
        XCTAssertEqual(try encoded(input)["termination_reason"] as? String, "pain")
    }

    // MARK: - Helpers

    private func loggedSet(reps: Int, repsRight: Int? = nil, reason: SetTerminationReason? = nil) -> LoggedSet {
        LoggedSet(
            reps: reps, weight: 100, weightUnit: "lb", durationSeconds: nil,
            distance: nil, distanceUnit: nil, bandBrand: "", bandColor: "",
            rir: nil, rirRight: nil, weightRight: repsRight.map(Double.init), repsRight: repsRight,
            durationRight: nil, distanceRight: nil,
            target: range, isWorking: true, terminationReason: reason
        )
    }

    private func encoded(_ input: SetLogInput) throws -> [String: Any] {
        try XCTUnwrap(JSONSerialization.jsonObject(with: JSONEncoder().encode(input)) as? [String: Any])
    }

    private func exercise(section: String, sectionID: String? = nil, rows: [String] = []) throws -> WorkoutExercise {
        let sets: [[String: Any]] = rows.enumerated().map { index, kind in
            ["id": "r\(index)", "workout_exercise_id": "e", "set_index": index + 1, "set_type": kind]
        }
        let object: [String: Any?] = [
            "id": "e", "workout_id": "w", "movement_id": nil, "movement_name": "Squat",
            "exercise_name": "Squat", "exercise_type": "set", "section": section,
            "section_id": sectionID, "sort_order": 0, "suggested_sets": 3,
            "suggested_reps": 5, "resistance_type": nil, "weight_type": nil,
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
