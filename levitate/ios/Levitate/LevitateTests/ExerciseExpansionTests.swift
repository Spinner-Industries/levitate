import XCTest
import Foundation
@testable import Levitate

/// Collapsing exercises: only the row being worked starts expanded.
final class ExerciseExpansionTests: XCTestCase {

    // MARK: - Planned set count

    func testPlannedSetCountFromSuggestedSets() throws {
        XCTAssertEqual(ExerciseExpansion.plannedSetCount(try exercise(suggestedSets: 3), superset: nil), 3)
    }

    func testPlannedSetCountPrefersPerSetPrescription() throws {
        let ex = try exercise(suggestedSets: 5, rows: ["warmup", "working"])
        XCTAssertEqual(ExerciseExpansion.plannedSetCount(ex, superset: nil), 2)
    }

    func testPlannedSetCountIsNilWithNothingPlanned() throws {
        XCTAssertNil(ExerciseExpansion.plannedSetCount(try exercise(suggestedSets: nil), superset: nil))
    }

    func testPlannedSetCountInSupersetIsRounds() throws {
        let ex = try exercise(suggestedSets: 5, supersetID: "ss", rows: ["working", "working"])
        XCTAssertEqual(ExerciseExpansion.plannedSetCount(ex, superset: superset(rounds: 3, kind: .superset)), 3)
        XCTAssertEqual(ExerciseExpansion.plannedSetCount(ex, superset: superset(rounds: 0, kind: .superset)), 1)
    }

    func testPlannedSetCountInChoiceGroupIsTheExercisesOwn() throws {
        let ex = try exercise(suggestedSets: 2, supersetID: "choice")
        XCTAssertEqual(ExerciseExpansion.plannedSetCount(ex, superset: superset(rounds: 4, kind: .choice)), 2)
    }

    // MARK: - Current row

    func testFirstUnfinishedRowIsCurrent() {
        let rows = [row("a", (3, 3)), row("b", (1, 3)), row("c", (0, 3))]
        XCTAssertEqual(ExerciseExpansion.currentRowID(in: rows), "b")
    }

    func testCurrentMovesOnOnceAllPlannedSetsAreLogged() {
        XCTAssertEqual(ExerciseExpansion.currentRowID(in: [row("a", (2, 3)), row("b", (0, 3))]), "a")
        XCTAssertEqual(ExerciseExpansion.currentRowID(in: [row("a", (3, 3)), row("b", (0, 3))]), "b")
        XCTAssertEqual(ExerciseExpansion.currentRowID(in: [row("a", (4, 3)), row("b", (0, 3))]), "b",
                       "an extra set past the plan still counts as finished")
    }

    func testAllFinishedHasNoCurrentRow() {
        XCTAssertNil(ExerciseExpansion.currentRowID(in: [row("a", (3, 3)), row("b", (2, 2))]))
        XCTAssertNil(ExerciseExpansion.currentRowID(in: []))
    }

    func testSkippedRowsAreSkippedOver() {
        let rows = [row("a", (3, 3)), row("b", (0, 3), skipped: true), row("c", (0, 3))]
        XCTAssertEqual(ExerciseExpansion.currentRowID(in: rows), "c")
        XCTAssertNil(ExerciseExpansion.currentRowID(in: [row("a", (0, 3), skipped: true)]))
    }

    func testRowWithNoPlannedCountDoesNotBlockCurrent() {
        let rows = [row("open", (0, nil)), row("b", (0, 3))]
        XCTAssertEqual(ExerciseExpansion.currentRowID(in: rows), "b")
        XCTAssertNil(ExerciseExpansion.currentRowID(in: [row("open", (5, nil))]))
    }

    func testRowWithNoPlannedCountIsExpandedByDefault() {
        XCTAssertTrue(ExerciseExpansion.isExpanded(rowID: "open", currentRowID: "b", hasPlannedCount: false, overrides: [:]))
        XCTAssertTrue(ExerciseExpansion.isExpanded(rowID: "open", currentRowID: nil, hasPlannedCount: false, overrides: [:]))
        XCTAssertFalse(row("open", (0, nil)).hasPlannedCount)
    }

    func testSupersetUsesRoundsAndNeedsEveryMemberFinished() throws {
        let ss = superset(rounds: 3, kind: .superset)
        let a = try exercise(suggestedSets: 5, supersetID: "ss")
        let b = try exercise(suggestedSets: nil, supersetID: "ss")
        let planned = [a, b].map { ExerciseExpansion.plannedSetCount($0, superset: ss) }
        XCTAssertEqual(planned, [3, 3])

        func supersetRow(_ loggedA: Int, _ loggedB: Int) -> ExerciseExpansion.Candidate {
            ExerciseExpansion.Candidate(rowID: "ss", isSkipped: false, members: [
                .init(loggedCount: loggedA, plannedCount: planned[0]),
                .init(loggedCount: loggedB, plannedCount: planned[1]),
            ])
        }
        let next = row("next", (0, 3))
        XCTAssertEqual(ExerciseExpansion.currentRowID(in: [supersetRow(3, 2), next]), "ss",
                       "one member short keeps the superset current")
        XCTAssertEqual(ExerciseExpansion.currentRowID(in: [supersetRow(3, 3), next]), "next")
    }

    func testChoiceGroupUsesOnlyTheSelectedMember() throws {
        let choice = superset(rounds: 4, kind: .choice)
        let selected = try exercise(suggestedSets: 2, supersetID: "choice")
        let planned = ExerciseExpansion.plannedSetCount(selected, superset: choice)
        XCTAssertEqual(planned, 2, "a choice group ignores rounds")

        let choiceRow = ExerciseExpansion.Candidate(rowID: "choice", isSkipped: false, members: [
            .init(loggedCount: 2, plannedCount: planned),
        ])
        XCTAssertEqual(ExerciseExpansion.currentRowID(in: [choiceRow, row("next", (0, 3))]), "next")
    }

    // MARK: - Groups

    func testSupersetGroupIsFinishedWhenEveryMemberReachesRounds() throws {
        let ss = superset(rounds: 3, kind: .superset)
        let members = [try exercise(id: "a", suggestedSets: nil, supersetID: "ss"),
                       try exercise(id: "b", suggestedSets: nil, supersetID: "ss")]
        func group(_ a: Int, _ b: Int) -> ExerciseExpansion.Candidate {
            ExerciseExpansion.groupCandidate(rowID: "ss-ss", superset: ss, members: members,
                                             loggedCounts: ["a": a, "b": b], selectedExerciseID: nil,
                                             isSkipped: false)
        }
        XCTAssertTrue(group(0, 0).hasPlannedCount)
        XCTAssertEqual(ExerciseExpansion.currentRowID(in: [group(3, 2), row("next", (0, 3))]), "ss-ss")
        XCTAssertEqual(ExerciseExpansion.currentRowID(in: [group(3, 3), row("next", (0, 3))]), "next")
    }

    func testSupersetGroupIgnoresSkippedMembers() throws {
        let ss = superset(rounds: 2, kind: .superset)
        let members = [try exercise(id: "a", suggestedSets: nil, supersetID: "ss"),
                       try exercise(id: "b", suggestedSets: nil, supersetID: "ss")]
        let group = ExerciseExpansion.groupCandidate(rowID: "ss-ss", superset: ss, members: members,
                                                     loggedCounts: ["a": 2], selectedExerciseID: nil,
                                                     skippedMemberIDs: ["b"], isSkipped: false)
        XCTAssertTrue(group.isFinished)
    }

    func testChoiceGroupWithNoSelectionFallsBackToTheFirstMember() throws {
        let choice = superset(rounds: 4, kind: .choice)
        let members = [try exercise(id: "a", suggestedSets: 2, supersetID: "choice"),
                       try exercise(id: "b", suggestedSets: 5, supersetID: "choice")]
        let unselected = ExerciseExpansion.groupCandidate(rowID: "ss-choice", superset: choice, members: members,
                                                          loggedCounts: ["a": 2], selectedExerciseID: nil,
                                                          isSkipped: false)
        XCTAssertEqual(unselected.members, [.init(loggedCount: 2, plannedCount: 2)])
        XCTAssertTrue(unselected.isFinished)

        let stale = ExerciseExpansion.groupCandidate(rowID: "ss-choice", superset: choice, members: members,
                                                     loggedCounts: ["a": 2], selectedExerciseID: "gone",
                                                     isSkipped: false)
        XCTAssertEqual(stale, unselected, "a selection that isn't a member falls back too")

        let chosen = ExerciseExpansion.groupCandidate(rowID: "ss-choice", superset: choice, members: members,
                                                      loggedCounts: ["a": 2, "b": 4], selectedExerciseID: "b",
                                                      isSkipped: false)
        XCTAssertEqual(chosen.members, [.init(loggedCount: 4, plannedCount: 5)])
        XCTAssertFalse(chosen.isFinished)
    }

    func testSkippedOrEmptyGroupIsSkippedOver() throws {
        let ss = superset(rounds: 3, kind: .superset)
        let members = [try exercise(id: "a", suggestedSets: nil, supersetID: "ss")]
        let skipped = ExerciseExpansion.groupCandidate(rowID: "ss-ss", superset: ss, members: members,
                                                       loggedCounts: [:], selectedExerciseID: nil,
                                                       isSkipped: true)
        let empty = ExerciseExpansion.groupCandidate(rowID: "ss-empty", superset: ss, members: [],
                                                     loggedCounts: [:], selectedExerciseID: nil,
                                                     isSkipped: false)
        XCTAssertEqual(ExerciseExpansion.currentRowID(in: [skipped, empty, row("next", (0, 3))]), "next")
    }

    // MARK: - Expansion

    func testCurrentRowExpandsAndOthersCollapse() {
        XCTAssertTrue(ExerciseExpansion.isExpanded(rowID: "b", currentRowID: "b", hasPlannedCount: true, overrides: [:]))
        XCTAssertFalse(ExerciseExpansion.isExpanded(rowID: "a", currentRowID: "b", hasPlannedCount: true, overrides: [:]))
        XCTAssertFalse(ExerciseExpansion.isExpanded(rowID: "a", currentRowID: nil, hasPlannedCount: true, overrides: [:]))
    }

    func testOverrideBeatsTheDefaultEitherWay() {
        XCTAssertTrue(ExerciseExpansion.isExpanded(rowID: "a", currentRowID: "b", hasPlannedCount: true, overrides: ["a": true]))
        XCTAssertFalse(ExerciseExpansion.isExpanded(rowID: "b", currentRowID: "b", hasPlannedCount: true, overrides: ["b": false]))
        XCTAssertFalse(ExerciseExpansion.isExpanded(rowID: "open", currentRowID: nil, hasPlannedCount: false, overrides: ["open": false]))
        XCTAssertFalse(ExerciseExpansion.isExpanded(rowID: "b", currentRowID: "b", hasPlannedCount: true, overrides: ["a": true, "b": false]))
    }

    // MARK: - Summary labels

    func testTargetLabelFromPerSetRowsSkipsWarmups() throws {
        let ex = try exercise(suggestedSets: nil, rows: ["warmup", "working", "working"],
                              reps: [5, 8, 8], weight: 135)
        XCTAssertEqual(ExerciseExpansion.targetLabel(ex, plannedCount: 3), "3×8 @ 135 lb")
    }

    func testTargetLabelForAnAlternativeLeavesOutThePlannedWeight() throws {
        let ex = try exercise(suggestedSets: nil, rows: ["working", "working"], reps: [8, 8], weight: 135)
        XCTAssertEqual(ExerciseExpansion.targetLabel(ex, plannedCount: 2, includesWeight: false), "2×8")
    }

    func testTargetLabelFromSuggestedSetsAndReps() throws {
        let ex = try exercise(suggestedSets: 4)
        XCTAssertEqual(ExerciseExpansion.targetLabel(ex, plannedCount: 4), "4×8")
        XCTAssertEqual(ExerciseExpansion.targetLabel(ex, plannedCount: nil), "8")
    }

    func testTargetLabelOmitsWhatIsNotPrescribed() throws {
        let noReps = try exercise(suggestedSets: 3, suggestedReps: nil)
        XCTAssertEqual(ExerciseExpansion.targetLabel(noReps, plannedCount: 3), "3 sets")
        XCTAssertEqual(ExerciseExpansion.targetLabel(noReps, plannedCount: 1), "1 set")
        XCTAssertNil(ExerciseExpansion.targetLabel(noReps, plannedCount: nil))

        let weightOnly = try exercise(suggestedSets: nil, rows: ["working"], reps: [nil], weight: 52.5)
        XCTAssertEqual(ExerciseExpansion.targetLabel(weightOnly, plannedCount: nil), "52.5 lb")
    }

    func testProgressDescription() {
        XCTAssertEqual(ExerciseExpansion.progressDescription(loggedCount: 2, plannedCount: 4), "2 of 4 sets")
        XCTAssertEqual(ExerciseExpansion.progressDescription(loggedCount: 4, plannedCount: 4), "Finished")
        XCTAssertEqual(ExerciseExpansion.progressDescription(loggedCount: 3, plannedCount: nil), "3 sets logged")
        XCTAssertEqual(ExerciseExpansion.progressDescription(loggedCount: 1, plannedCount: nil), "1 set logged")
    }

    // MARK: - Helpers

    private func row(_ id: String, _ member: (Int, Int?), skipped: Bool = false) -> ExerciseExpansion.Candidate {
        ExerciseExpansion.Candidate(rowID: id, isSkipped: skipped, members: [
            .init(loggedCount: member.0, plannedCount: member.1),
        ])
    }

    private func superset(rounds: Int, kind: SupersetGroupKind) -> Superset {
        Superset(id: kind == .choice ? "choice" : "ss", workoutId: "w", name: "", section: "main",
                 sectionId: nil, sortOrder: 0, rounds: rounds, groupKind: kind,
                 isOptional: false, restBetweenExercisesSec: 0, restAfterRoundSec: 0)
    }

    private func exercise(
        id: String = "e",
        suggestedSets: Int?,
        suggestedReps: Int? = 8,
        supersetID: String? = nil,
        rows: [String] = [],
        reps: [Int?] = [],
        weight: Double? = nil
    ) throws -> WorkoutExercise {
        let sets = rows.enumerated().map { index, kind in
            let repsLo = reps.indices.contains(index) ? reps[index].map(String.init) ?? "null" : "null"
            let target = weight.map { #","target_weight":\#($0),"target_weight_unit":"lb""# } ?? ""
            return #"{"id":"r\#(index)","workout_exercise_id":"e","set_index":\#(index + 1),"set_type":"\#(kind)","reps_lo":\#(repsLo)\#(target)}"#
        }
        let object: [String: Any?] = [
            "id": id, "workout_id": "w", "movement_id": nil, "movement_name": "Row",
            "exercise_name": "Row", "exercise_type": "set", "section": "main",
            "section_id": nil, "sort_order": 0, "suggested_sets": suggestedSets,
            "suggested_reps": suggestedReps, "resistance_type": nil, "weight_type": nil,
            "is_bilateral": true, "suggested_duration": nil, "suggested_distance": nil,
            "distance_unit": nil, "rest_duration": nil, "inter_side_rest_sec": nil,
            "notes": nil, "superset_id": supersetID, "is_optional": false,
            "movement_notes": nil, "video_url": nil, "has_photo": false,
            "movement_instructions": nil, "catalog_exercise_id": nil,
        ]
        var data = try JSONSerialization.data(withJSONObject: object.mapValues { $0 ?? NSNull() })
        if !rows.isEmpty {
            // Splice the prescription rows in as raw JSON.
            var text = String(decoding: data, as: UTF8.self)
            text.removeLast()
            text += #","sets":[\#(sets.joined(separator: ","))]}"#
            data = Data(text.utf8)
        }
        return try JSONDecoder().decode(WorkoutExercise.self, from: data)
    }
}
