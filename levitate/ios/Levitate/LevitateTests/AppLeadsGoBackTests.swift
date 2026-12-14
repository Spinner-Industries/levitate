import XCTest
@testable import Levitate

final class AppLeadsGoBackTests: XCTestCase {
    // MARK: - step

    func testLoggedCurrentExerciseUndoesInPlace() {
        XCTAssertEqual(
            AppLeadsGoBack.step(currentSetCount: 2, isInSuperset: true, memberIndex: 1, slotIndex: 3),
            .undoCurrent
        )
    }

    func testUnloggedLaterSupersetMemberStepsToPreviousMember() {
        XCTAssertEqual(
            AppLeadsGoBack.step(currentSetCount: 0, isInSuperset: true, memberIndex: 1, slotIndex: 3),
            .previousMember
        )
    }

    func testUnloggedFirstSupersetMemberStepsToPreviousSlot() {
        XCTAssertEqual(
            AppLeadsGoBack.step(currentSetCount: 0, isInSuperset: true, memberIndex: 0, slotIndex: 3),
            .previousSlot
        )
    }

    func testUnloggedSingleStepsToPreviousSlot() {
        XCTAssertEqual(
            AppLeadsGoBack.step(currentSetCount: 0, isInSuperset: false, memberIndex: 0, slotIndex: 1),
            .previousSlot
        )
    }

    func testUnloggedFirstSlotDoesNothing() {
        XCTAssertEqual(
            AppLeadsGoBack.step(currentSetCount: 0, isInSuperset: false, memberIndex: 0, slotIndex: 0),
            .nothing
        )
    }

    func testOnlyUndoAndPreviousMemberRemoveASet() {
        XCTAssertTrue(AppLeadsGoBack.Step.undoCurrent.undoesSet)
        XCTAssertTrue(AppLeadsGoBack.Step.previousMember.undoesSet)
        XCTAssertFalse(AppLeadsGoBack.Step.previousSlot.undoesSet)
        XCTAssertFalse(AppLeadsGoBack.Step.nothing.undoesSet)
    }

    /// #2647: Bench Press 3 sets logged, forward arrow to Goblet Squat, Back.
    /// Bench Press comes back with all 3 sets.
    func testBackToPreviousExerciseKeepsItsSets() {
        var logs: [String: [Int]] = ["bench": [1, 2, 3]]

        let step = AppLeadsGoBack.step(
            currentSetCount: logs["squat"]?.count ?? 0, isInSuperset: false, memberIndex: 0, slotIndex: 1
        )
        XCTAssertEqual(step, .previousSlot)
        if step.undoesSet { AppLeadsGoBack.undoLastSet(of: "bench", in: &logs) }
        XCTAssertEqual(logs["bench"], [1, 2, 3])
    }

    func testRoundOnReturnIsTheLastMembersLastLoggedRound() {
        XCTAssertEqual(AppLeadsGoBack.roundOnReturn(lastMemberSetCount: 3, rounds: 3), 3)
        XCTAssertEqual(AppLeadsGoBack.roundOnReturn(lastMemberSetCount: 2, rounds: 3), 2)
        XCTAssertEqual(AppLeadsGoBack.roundOnReturn(lastMemberSetCount: 0, rounds: 3), 1)
        XCTAssertEqual(AppLeadsGoBack.roundOnReturn(lastMemberSetCount: 5, rounds: 3), 3)
        XCTAssertEqual(AppLeadsGoBack.roundOnReturn(lastMemberSetCount: 2, rounds: 0), 1)
    }

    // MARK: - undoLastSet

    func testUndoRemovesOnlyTheLastSet() {
        var logs: [String: [Int]] = ["a": [1, 2, 3], "b": [9]]

        XCTAssertEqual(AppLeadsGoBack.undoLastSet(of: "a", in: &logs), 3)
        XCTAssertEqual(logs["a"], [1, 2])
        XCTAssertEqual(logs["b"], [9])
    }

    /// Back over a superset member that was skipped without logging: its entry
    /// is an empty array, which `removeLast()` traps on.
    func testUndoOnUnloggedMemberIsANoOp() {
        var logs: [String: [Int]] = ["skipped": [], "b": [9]]

        XCTAssertNil(AppLeadsGoBack.undoLastSet(of: "skipped", in: &logs))
        XCTAssertEqual(logs["skipped"], [])
        XCTAssertEqual(logs["b"], [9])
    }

    func testUndoOnMissingExerciseIsANoOp() {
        var logs: [String: [Int]] = ["b": [9]]

        XCTAssertNil(AppLeadsGoBack.undoLastSet(of: "absent", in: &logs))
        XCTAssertNil(AppLeadsGoBack.undoLastSet(of: nil, in: &logs))
        XCTAssertNil(logs["absent"])
        XCTAssertEqual(logs["b"], [9])
    }

    /// The reported crash: on member 2 with nothing logged, member 1 skipped
    /// with nothing logged either. Back moves to member 1 and undoes nothing.
    func testBackOverUnloggedSupersetMember() {
        var logs: [String: [Int]] = ["m1": [], "m2": []]

        let step = AppLeadsGoBack.step(
            currentSetCount: logs["m2"]?.count ?? 0, isInSuperset: true, memberIndex: 1, slotIndex: 0
        )
        XCTAssertEqual(step, .previousMember)
        XCTAssertNil(AppLeadsGoBack.undoLastSet(of: "m1", in: &logs))
        XCTAssertEqual(logs, ["m1": [], "m2": []])
    }

    // MARK: - Records

    func testRecordFiresOnACommittedSetAndUndoRollsItBack() {
        var tracker = PersonalRecordTracker()
        var logs: [String: [LoggedSet]] = [:]
        let bench = exercise(id: "bench", name: "Bench")

        let heavy = set(110)
        logs["bench", default: []].append(heavy)
        XCTAssertEqual(commit(heavy, bench, &tracker)?.headline, .weight)

        let undone = AppLeadsGoBack.undoLastSet(of: "bench", in: &logs, records: &tracker)
        XCTAssertEqual(undone?.id, heavy.id)
        XCTAssertEqual(logs["bench"]?.count, 0)

        // 105 kg only beats history (100 kg) because the undone 110 kg is gone.
        let lighter = set(105)
        logs["bench", default: []].append(lighter)
        XCTAssertEqual(commit(lighter, bench, &tracker)?.headline, .weight)
    }

    func testUndoKeepsOtherSetsBests() {
        var tracker = PersonalRecordTracker()
        var logs: [String: [LoggedSet]] = [:]
        let bench = exercise(id: "bench", name: "Bench")
        let row = exercise(id: "row", name: "Row")

        // A superset: bench, then row, then Back undoes bench's set though
        // row's was logged after it.
        let benchSet = set(110)
        let rowSet = set(60)
        logs["bench", default: []].append(benchSet)
        XCTAssertNotNil(commit(benchSet, bench, &tracker))
        logs["row", default: []].append(rowSet)
        XCTAssertNotNil(commit(rowSet, row, &tracker))

        AppLeadsGoBack.undoLastSet(of: "bench", in: &logs, records: &tracker)

        XCTAssertNil(commit(set(58), row, &tracker), "row's 60 kg still stands")
        XCTAssertNotNil(commit(set(105), bench, &tracker))
    }

    func testUndoOnUnloggedMemberLeavesRecordsAlone() {
        var tracker = PersonalRecordTracker()
        var logs: [String: [LoggedSet]] = ["skipped": []]
        let bench = exercise(id: "bench", name: "Bench")
        XCTAssertNotNil(commit(set(110), bench, &tracker))

        XCTAssertNil(AppLeadsGoBack.undoLastSet(of: "skipped", in: &logs, records: &tracker))
        XCTAssertNil(commit(set(105), bench, &tracker), "the 110 kg set was never undone")
    }

    /// The finish screen's share card lists where records fell (#2357).
    func testRecordExerciseNamesListEachExerciseOnceInOrder() {
        var tracker = PersonalRecordTracker()
        let bench = exercise(id: "bench", name: "Bench")
        let row = exercise(id: "row", name: "Row")
        _ = commit(set(90), bench, &tracker)
        _ = commit(set(60), row, &tracker)
        _ = commit(set(110), bench, &tracker)
        _ = commit(set(120), bench, &tracker)
        XCTAssertEqual(tracker.recordExerciseNames, ["Row", "Bench"], "90 kg beat nothing; each exercise once")
        XCTAssertEqual(PersonalRecordTracker().recordExerciseNames, [])
    }

    func testUndoingTheOnlyRecordSetDropsItsExercise() {
        var tracker = PersonalRecordTracker()
        let row = exercise(id: "row", name: "Row")
        let record = set(60)
        _ = commit(record, row, &tracker)
        tracker.undo(setID: record.id)
        XCTAssertEqual(tracker.recordExerciseNames, [])
    }

    private let records = RecentSetsMapper.recordsMap([
        ExerciseRecords(historyKey: "name:bench", movementName: "Bench",
                        weight: PersonalRecordValue(value: 100, unit: "kg")),
        ExerciseRecords(historyKey: "name:row", movementName: "Row",
                        weight: PersonalRecordValue(value: 50, unit: "kg"))
    ])

    private func commit(_ set: LoggedSet, _ exercise: WorkoutExercise,
                        _ tracker: inout PersonalRecordTracker) -> PersonalRecordEvent? {
        tracker.commit(set, for: exercise, loggedMovementName: exercise.movementName,
                       exerciseName: exercise.movementName, isFreeForm: false,
                       records: records, recentSets: [:])
    }

    private func set(_ weight: Double) -> LoggedSet {
        LoggedSet(reps: 5, weight: weight, weightUnit: "kg", durationSeconds: nil, distance: nil,
                  distanceUnit: nil, bandBrand: "", bandColor: "", rir: nil, weightRight: nil,
                  repsRight: nil, durationRight: nil, distanceRight: nil)
    }

    private func exercise(id: String, name: String) -> WorkoutExercise {
        WorkoutExercise(
            id: id, workoutId: "workout-id", movementId: nil,
            movementName: name, exerciseName: name, exerciseType: "set",
            section: "main", sectionId: nil, sortOrder: 0, suggestedSets: nil, suggestedReps: nil,
            resistanceType: "weight", weightType: nil, laterality: .bilateral,
            suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil,
            restDuration: nil, interSideRestSec: nil, notes: nil, supersetId: nil,
            movementNotes: nil, videoURL: nil, hasPhoto: false, movementInstructions: nil,
            exerciseCatalogId: nil, sets: nil, alternatives: nil, interval: nil, cardio: nil
        )
    }
}
