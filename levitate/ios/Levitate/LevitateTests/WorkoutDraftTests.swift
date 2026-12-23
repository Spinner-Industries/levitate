import XCTest
@testable import Levitate

final class WorkoutDraftTests: XCTestCase {
    private let directory = FileManager.default.temporaryDirectory
        .appendingPathComponent("workout-draft-\(UUID().uuidString)")

    private var fileURL: URL { directory.appendingPathComponent("workout-draft.json") }

    private let startedAt = Date(timeIntervalSinceReferenceDate: 815_000_000)

    private func makeStore() -> WorkoutDraftStore {
        addTeardownBlock { [directory] in try? FileManager.default.removeItem(at: directory) }
        return WorkoutDraftStore(fileURL: fileURL)
    }

    private func loggedSet(reps: Int = 8) -> LoggedSet {
        LoggedSet(reps: reps, weight: 135, weightUnit: "lb", durationSeconds: nil, distance: nil,
                  distanceUnit: nil, bandBrand: "", bandColor: "", rir: 2, weightRight: nil,
                  repsRight: nil, durationRight: nil, distanceRight: nil)
    }

    private func draft() -> WorkoutDraft {
        var set = loggedSet()
        set.target = PrescribedTarget(weight: 135, repsLo: 8, repsHi: 10, rirLo: 1, rirHi: 2)
        set.isWorking = true
        set.terminationReason = .hitTarget
        set.setType = "working"
        set.chosenExerciseID = "catalog-1"
        set.chosenName = "Bench Press"
        var rest = SessionRestAdjustments()
        rest.adjust("planned-1", planned: 90, by: 15)
        var planned = exercise(id: "planned-1", workoutId: "fixture-workout")
        var baseline = WorkoutExerciseCorrectionBaseline()
        baseline.register([planned])
        planned.restDuration = 120
        return WorkoutDraft(
            workout: .uiTestFixture,
            sections: [.uiTestMain],
            plannedExercises: [planned],
            supersets: [.uiTestSupersetFixture],
            scheduledWorkoutID: "scheduled-1",
            scheduledWorkoutIDsByWorkoutID: ["fixture-workout": "scheduled-1"],
            mode: WorkoutDraft.youLead,
            startedAt: startedAt,
            readiness: ReadinessCheckIn(sleep: 4, soreness: 2, energy: nil),
            addedExercises: [exercise(id: "added-1")],
            chosenExerciseIDs: ["planned-1": "catalog-1"],
            selectedChoices: ["group-1": "planned-1"],
            logs: ["planned-1": [set], "added-1": []],
            sessionNotes: "Felt strong",
            exerciseNotes: ["planned-1": "Elbows in"],
            restAdjustments: rest,
            correctionBaseline: baseline,
            rest: WorkoutDraft.Rest(id: "planned-1", endDate: startedAt.addingTimeInterval(600), planned: 90, total: 105),
            guidedPosition: WorkoutDraft.GuidedPosition(slotIndex: 2, memberIndex: 1, round: 3,
                                                        skippedSlotIDs: ["slot-a"], skippedSectionIDs: ["section-b"])
        )
    }

    private func exercise(id: String, workoutId: String = "") -> WorkoutExercise {
        WorkoutExercise(
            id: id, workoutId: workoutId, movementId: "movement-1",
            movementName: "Horizontal Push", exerciseName: "Push-Up", exerciseType: "set",
            section: "main", sectionId: "section-main", sortOrder: 4, suggestedSets: 3, suggestedReps: 10,
            resistanceType: "bodyweight", weightType: nil, laterality: .bilateral,
            suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil,
            restDuration: 60, interSideRestSec: nil, notes: nil, supersetId: nil,
            movementNotes: nil, videoURL: nil, hasPhoto: false, movementInstructions: nil,
            exerciseCatalogId: "catalog-2", sets: nil, alternatives: nil, interval: nil, cardio: nil
        )
    }

    // MARK: - Store

    func testDraftSurvivesARoundTrip() throws {
        let store = makeStore()
        let saved = draft()
        store.save(saved)

        let loaded = try XCTUnwrap(makeStore().load())
        XCTAssertEqual(loaded.version, WorkoutDraft.currentVersion)
        XCTAssertEqual(loaded.workout, .uiTestFixture)
        XCTAssertEqual(loaded.sections, [.uiTestMain])
        XCTAssertEqual(loaded.plannedExercises.map(\.id), ["planned-1"])
        XCTAssertEqual(loaded.supersets.map(\.id), [Superset.uiTestSupersetFixture.id])
        XCTAssertEqual(loaded.scheduledWorkoutID, "scheduled-1")
        XCTAssertEqual(loaded.scheduledWorkoutIDsByWorkoutID, ["fixture-workout": "scheduled-1"])
        XCTAssertEqual(loaded.mode, WorkoutDraft.youLead)
        XCTAssertEqual(loaded.startedAt, saved.startedAt)
        XCTAssertEqual(loaded.readiness, saved.readiness)
        XCTAssertEqual(loaded.addedExercises.map(\.id), ["added-1"])
        XCTAssertEqual(loaded.addedExercises.first?.exerciseName, "Push-Up")
        XCTAssertEqual(loaded.addedExercises.first?.restDuration, 60)
        XCTAssertEqual(loaded.chosenExerciseIDs, ["planned-1": "catalog-1"])
        XCTAssertEqual(loaded.selectedChoices, ["group-1": "planned-1"])
        XCTAssertEqual(loaded.logs, saved.logs, "every logged set, its id included")
        XCTAssertEqual(loaded.sessionNotes, "Felt strong")
        XCTAssertEqual(loaded.exerciseNotes, ["planned-1": "Elbows in"])
        XCTAssertEqual(loaded.restAdjustments.duration(for: "planned-1", planned: 90), 105)
        XCTAssertEqual(loaded.correctionBaseline, saved.correctionBaseline)
        let planned = try XCTUnwrap(loaded.plannedExercises.first)
        XCTAssertEqual(planned.restDuration, 120)
        XCTAssertTrue(loaded.correctionBaseline.restDurationChanged(for: planned),
                      "a rest edited before the app quit is still saved to the workout on Finish")
        XCTAssertFalse(loaded.correctionBaseline.lateralityChanged(for: planned))
        XCTAssertEqual(loaded.rest, saved.rest)
        XCTAssertEqual(loaded.guidedPosition, saved.guidedPosition)
    }

    /// ADR 062: the Guided sections already offered survive a relaunch, and a
    /// draft written before they were saved still loads.
    func testOfferedGuidedSectionsSurviveAndOlderDraftsStillLoad() throws {
        let store = makeStore()
        var saved = draft()
        saved.guidedSectionsOffered = ["finisher"]
        store.save(saved)
        XCTAssertEqual(try XCTUnwrap(store.load()).guidedSectionsOffered, ["finisher"])

        var older = try XCTUnwrap(JSONSerialization.jsonObject(with: XCTUnwrap(WorkoutDraftStore.encode(draft()))) as? [String: Any])
        older.removeValue(forKey: "guidedSectionsOffered")
        store.write(try JSONSerialization.data(withJSONObject: older))
        let loaded = try XCTUnwrap(store.load())
        XCTAssertNil(loaded.guidedSectionsOffered)
    }

    /// A session that followed a group keeps its sets and the session id,
    /// so Resume rejoins (#2676); an older draft loads with none.
    func testTogetherSessionSurvivesAndOlderDraftsStillLoad() throws {
        let store = makeStore()
        var saved = draft()
        saved.togetherSessionID = "00000000-0000-0000-0000-0000000007a1"
        store.save(saved)
        let loaded = try XCTUnwrap(store.load())
        XCTAssertEqual(loaded.togetherSessionID, "00000000-0000-0000-0000-0000000007a1")
        XCTAssertEqual(loaded.logs, saved.logs)

        var older = try XCTUnwrap(JSONSerialization.jsonObject(with: XCTUnwrap(WorkoutDraftStore.encode(draft()))) as? [String: Any])
        older.removeValue(forKey: "togetherSessionID")
        store.write(try JSONSerialization.data(withJSONObject: older))
        XCTAssertNil(try XCTUnwrap(store.load()).togetherSessionID)
    }

    /// #3103: a combined session whose Save failed after its first log keeps
    /// that log in the draft, so a retry after Resume doesn't post it again;
    /// an older draft loads with none.
    func testSavedLogsSurviveAndOlderDraftsStillLoad() throws {
        let store = makeStore()
        var saved = draft()
        saved.savedLogs = ["fixture-workout": WorkoutLog(
            id: "log-1", workoutID: "fixture-workout", scheduledWorkoutID: "scheduled-1", gymId: nil,
            date: "2026-12-01", durationSeconds: 1800, sessionMode: "youLead", notes: nil,
            createdAt: "2026-12-01T10:00:00Z", latestWorkoutID: "fixture-workout-v2",
            badgesEarned: [])]
        store.save(saved)
        let loaded = try XCTUnwrap(store.load())
        let log = try XCTUnwrap(loaded.savedLogs?["fixture-workout"])
        XCTAssertEqual(log.id, "log-1")
        XCTAssertEqual(log.latestWorkoutID, "fixture-workout-v2")
        XCTAssertEqual(loaded.logs, saved.logs)

        var older = try XCTUnwrap(JSONSerialization.jsonObject(with: XCTUnwrap(WorkoutDraftStore.encode(draft()))) as? [String: Any])
        older.removeValue(forKey: "savedLogs")
        store.write(try JSONSerialization.data(withJSONObject: older))
        XCTAssertNil(try XCTUnwrap(store.load()).savedLogs)
    }

    /// #152: the alternative picked under an exercise's name survives a
    /// relaunch, so the next set logs under it; an older draft loads with none.
    func testSelectedMovementsSurviveAndOlderDraftsStillLoad() throws {
        let store = makeStore()
        var saved = draft()
        saved.selectedMovements = ["planned-1": "Incline Bench Press"]
        store.save(saved)
        let loaded = try XCTUnwrap(store.load())
        XCTAssertEqual(loaded.selectedMovements, ["planned-1": "Incline Bench Press"])
        XCTAssertEqual(loaded.logs, saved.logs)

        var older = try XCTUnwrap(JSONSerialization.jsonObject(with: XCTUnwrap(WorkoutDraftStore.encode(draft()))) as? [String: Any])
        older.removeValue(forKey: "selectedMovements")
        store.write(try JSONSerialization.data(withJSONObject: older))
        XCTAssertNil(try XCTUnwrap(store.load()).selectedMovements)
    }

    func testSavingAgainReplacesTheDraft() throws {
        let store = makeStore()
        store.save(draft())
        var changed = draft()
        changed.sessionNotes = "Cut short"
        store.save(changed)

        XCTAssertEqual(try XCTUnwrap(store.load()).sessionNotes, "Cut short")
    }

    func testEncodingIsStableSoAnUnchangedSessionIsNotRewritten() {
        // One draft: each call to draft() logs sets with new ids.
        let session = draft()
        XCTAssertEqual(WorkoutDraftStore.encode(session), WorkoutDraftStore.encode(session))
    }

    func testRemovingTheDraftOnFinishOrCancelLeavesNothing() {
        let store = makeStore()
        store.save(draft())
        store.remove()

        XCTAssertNil(store.load())
        XCTAssertFalse(FileManager.default.fileExists(atPath: fileURL.path))
    }

    // MARK: - Sign-out (#3105)

    func testSameUserSigningBackInKeepsTheDraft() {
        let store = makeStore()
        let user = UUID()
        store.save(draft())

        store.holdForSignedOutUser(user)
        store.release(to: user)

        XCTAssertEqual(store.load()?.sessionNotes, "Felt strong")
    }

    func testAnotherUserSigningInRemovesTheDraft() {
        let store = makeStore()
        store.save(draft())

        store.holdForSignedOutUser(UUID())
        store.release(to: UUID())

        XCTAssertNil(store.load())
    }

    func testSigningOutWithNoKnownUserRemovesTheDraft() {
        let store = makeStore()
        store.save(draft())

        store.holdForSignedOutUser(nil)

        XCTAssertNil(store.load())
    }

    func testOwnerIsForgottenOnceTheSameUserSignsBackIn() {
        let store = makeStore()
        let user = UUID()
        store.save(draft())
        store.holdForSignedOutUser(user)
        store.release(to: user)

        // Nothing is held any more, so a later sign-in doesn't touch it.
        store.release(to: UUID())

        XCTAssertNotNil(store.load())
    }

    func testSigningOutWithNoDraftHoldsNothingForTheNextDraft() {
        let store = makeStore()
        store.holdForSignedOutUser(UUID())
        store.release(to: UUID())

        store.save(draft())
        store.release(to: UUID())

        XCTAssertNotNil(store.load())
    }

    func testFinishingTheDraftForgetsItsOwner() {
        let store = makeStore()
        store.save(draft())
        store.holdForSignedOutUser(UUID())
        store.remove()

        store.save(draft())
        store.release(to: UUID())

        XCTAssertNotNil(store.load())
    }

    func testNoDraftLoadsNothing() {
        XCTAssertNil(makeStore().load())
    }

    func testUnreadableDraftIsIgnoredAndDeleted() throws {
        let store = makeStore()
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        try Data("{ not a draft".utf8).write(to: fileURL)

        XCTAssertNil(store.load())
        XCTAssertFalse(FileManager.default.fileExists(atPath: fileURL.path))
    }

    func testDraftFromAnotherSchemaVersionIsIgnoredAndDeleted() throws {
        let store = makeStore()
        var old = draft()
        old.version = WorkoutDraft.currentVersion + 1
        store.save(old)

        XCTAssertNil(store.load())
        XCTAssertFalse(FileManager.default.fileExists(atPath: fileURL.path))
    }

    // MARK: - Resume

    func testSetsLoggedCountsEveryExercise() {
        var d = draft()
        d.logs = ["a": [loggedSet(), loggedSet()], "b": [loggedSet()], "c": []]
        XCTAssertEqual(d.setsLogged, 3)
    }

    func testProgressSummaryNamesTheStartAndTheSets() {
        var d = draft()
        d.logs = ["a": [loggedSet(), loggedSet()]]
        XCTAssertEqual(d.progressSummary(now: startedAt.addingTimeInterval(25 * 60)), "Started 25 min ago · 2 sets logged")
        d.logs = ["a": [loggedSet()]]
        XCTAssertEqual(d.progressSummary(now: startedAt.addingTimeInterval(30)), "Started just now · 1 set logged")
        d.logs = [:]
        XCTAssertEqual(d.progressSummary(now: startedAt.addingTimeInterval(60)), "Started 1 min ago · No sets logged")
    }

    func testStartedLabelMovesToHoursAndDays() {
        XCTAssertEqual(WorkoutDraft.startedLabel(startedAt, now: startedAt.addingTimeInterval(59 * 60)), "Started 59 min ago")
        XCTAssertEqual(WorkoutDraft.startedLabel(startedAt, now: startedAt.addingTimeInterval(61 * 60)), "Started 1 hr ago")
        XCTAssertEqual(WorkoutDraft.startedLabel(startedAt, now: startedAt.addingTimeInterval(5 * 3600)), "Started 5 hr ago")
        XCTAssertEqual(WorkoutDraft.startedLabel(startedAt, now: startedAt.addingTimeInterval(26 * 3600)), "Started 1 day ago")
        XCTAssertEqual(WorkoutDraft.startedLabel(startedAt, now: startedAt.addingTimeInterval(3 * 86_400)), "Started 3 days ago")
        XCTAssertEqual(WorkoutDraft.startedLabel(startedAt, now: startedAt.addingTimeInterval(-30)), "Started just now",
                       "a clock that moved back never reads as the future")
    }

    func testElapsedResyncsFromTheStartDate() {
        XCTAssertEqual(draft().elapsedSeconds(now: startedAt.addingTimeInterval(1_234.6)), 1_234)
        XCTAssertEqual(draft().elapsedSeconds(now: startedAt.addingTimeInterval(-5)), 0)
    }

    func testRestResumesWithWhatIsLeftOfIt() {
        let d = draft()
        XCTAssertEqual(d.remainingRest(now: startedAt.addingTimeInterval(570)), 30)
        XCTAssertEqual(d.remainingRest(now: startedAt.addingTimeInterval(599.2)), 1, "a part second still shows as a second")
    }

    func testRestThatRanOutWhileAwayIsNotResumed() {
        var d = draft()
        XCTAssertNil(d.remainingRest(now: startedAt.addingTimeInterval(600)))
        XCTAssertNil(d.remainingRest(now: startedAt.addingTimeInterval(4_000)))
        d.rest = nil
        XCTAssertNil(d.remainingRest(now: startedAt))
    }

    func testRestoredExercisesKeepTheirSlotPicks() {
        var d = draft()
        d.chosenExerciseIDs = ["planned-1": "catalog-9", "added-1": "catalog-8"]
        XCTAssertEqual(d.restoredPlannedExercises.map(\.chosenExerciseId), ["catalog-9"])
        XCTAssertEqual(d.restoredAddedExercises.map(\.chosenExerciseId), ["catalog-8"])

        d.chosenExerciseIDs = [:]
        XCTAssertEqual(d.restoredPlannedExercises.map(\.chosenExerciseId), [nil])
    }

    func testChosenExerciseIDsAreCollectedFromPickedSlotsOnly() {
        var picked = exercise(id: "slot")
        picked.chosenExerciseId = "catalog-3"
        XCTAssertEqual(WorkoutDraft.chosenExerciseIDs(in: [picked, exercise(id: "plain")]), ["slot": "catalog-3"])
    }

    // MARK: - Starting over an unfinished workout

    func testStartingWithNoDraftStartsAtOnce() {
        let store = makeStore()
        var started = 0
        let pending = PendingSessionStart.gate(store: store) { started += 1 }
        XCTAssertNil(pending)
        XCTAssertEqual(started, 1)
    }

    func testStartingOverADraftWaitsForConfirmation() throws {
        let store = makeStore()
        store.save(draft())
        var started = 0
        let pending = try XCTUnwrap(PendingSessionStart.gate(store: store) { started += 1 })
        XCTAssertEqual(started, 0, "nothing starts until the discard is confirmed")

        pending.discardAndStart(store: store)
        XCTAssertEqual(started, 1)
        XCTAssertNil(store.load(), "the unfinished workout is gone")
    }

    // MARK: - UI tests

    func testUITestLaunchStartsWithoutALeftoverDraft() {
        let store = makeStore()
        store.save(draft())
        WorkoutDraftUITestStub.prepare(arguments: ["--ui-testing-home-plan"], store: store)
        XCTAssertNil(store.load())
    }

    func testUITestLaunchCanSeedADraft() throws {
        let store = makeStore()
        WorkoutDraftUITestStub.prepare(arguments: ["--ui-testing-home-plan", "--ui-testing-resume-draft"], store: store)
        let seeded = try XCTUnwrap(store.load())
        XCTAssertEqual(seeded.mode, WorkoutDraft.youLead)
        XCTAssertEqual(seeded.setsLogged, 2)
    }

    func testOrdinaryLaunchLeavesTheDraftAlone() {
        let store = makeStore()
        store.save(draft())
        WorkoutDraftUITestStub.prepare(arguments: [], store: store)
        XCTAssertNotNil(store.load())
    }
}
