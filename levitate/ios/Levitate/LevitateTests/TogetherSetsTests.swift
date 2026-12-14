import AuthKit
import XCTest
@testable import Levitate

/// Partner sets, fist bumps, shared records, swaps and skips in a together
/// session (ADR 063, #2677).
@MainActor
final class TogetherSetsTests: XCTestCase {

    private static let samID = UUID(uuidString: "00000000-0000-0000-0000-000000000003")!
    private static let ownID = UUID(uuidString: "00000000-0000-0000-0000-000000000002")!

    private static func event(
        _ n: Int, user: UUID = samID, step: Int = 0, name: String? = "Bench Press", weight: Double? = 185,
        unit: String? = "lb", reps: Int? = 8, isPR: Bool = false, skipped: Bool = false, bumpedBy: [UUID] = []
    ) -> TogetherSetEvent {
        TogetherSetEvent(
            id: UUID(uuidString: String(format: "00000000-0000-0000-0000-%012d", 900 + n))!, userID: user,
            stepIndex: step, exerciseName: name, weight: weight, weightUnit: unit, reps: reps, isPR: isPR,
            skipped: skipped, createdAt: "2026-11-19T12:00:00Z", bumpedBy: bumpedBy)
    }

    private static func session(step: Int = 0, sets: [TogetherSetEvent]) -> TogetherSession {
        TogetherSession(
            id: UUID(uuidString: "00000000-0000-0000-0000-0000000007a1")!, hostUserID: samID, code: "PAT2GX",
            workoutID: "w", workoutName: "Push Day", status: "active", stepIndex: step, version: 3, myWorkoutID: "copy-1",
            participants: [
                TogetherParticipant(user: PostAuthor(id: samID, handle: "sam", displayName: "Sam Strong", avatarUpdatedAt: nil),
                                    status: "joined", isHost: true),
                TogetherParticipant(user: PostAuthor(id: ownID, handle: "bea", displayName: nil, avatarUpdatedAt: nil),
                                    status: "joined", isHost: false),
            ],
            phase: "work", recentSets: sets)
    }

    private static func exercise(id: String, name: String) -> WorkoutExercise {
        WorkoutExercise(
            id: id, workoutId: "w", movementId: nil, movementName: name, exerciseName: name, exerciseType: "set",
            section: "main", sectionId: nil, sortOrder: 0, suggestedSets: 2, suggestedReps: 8, resistanceType: nil,
            weightType: nil, laterality: .bilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil,
            restDuration: nil, interSideRestSec: nil, notes: nil, supersetId: nil, movementNotes: nil, videoURL: nil,
            hasPhoto: false, movementInstructions: nil, exerciseCatalogId: nil, sets: nil, alternatives: nil,
            interval: nil, cardio: nil)
    }

    private static func loggedSet(weight: Double? = 100, unit: String = "kg", reps: Int? = 5) -> LoggedSet {
        LoggedSet(reps: reps, weight: weight, weightUnit: unit, durationSeconds: nil, distance: nil,
                  distanceUnit: nil, bandBrand: "", bandColor: "", rir: nil, weightRight: nil,
                  repsRight: nil, durationRight: nil, distanceRight: nil)
    }

    // MARK: - Formatting

    func testSetLinesInPoundsAndKilograms() {
        let session = Self.session(sets: [])
        XCTAssertEqual(TogetherSetLines.line(Self.event(1), in: session), "Sam · 185 lb × 8")
        XCTAssertEqual(TogetherSetLines.line(Self.event(2, weight: 82.5, unit: "kg", reps: 5), in: session), "Sam · 82.5 kg × 5")
        XCTAssertEqual(TogetherSetLines.line(Self.event(3, weight: 100, unit: "kg", reps: nil), in: session), "Sam · 100 kg")
        XCTAssertEqual(TogetherSetLines.line(Self.event(4, weight: nil, unit: nil, reps: 12), in: session), "Sam · 12 reps")
        XCTAssertEqual(TogetherSetLines.line(Self.event(5, weight: nil, unit: nil, reps: 1), in: session), "Sam · 1 rep")
        XCTAssertEqual(TogetherSetLines.line(Self.event(6, name: "Plank", weight: nil, unit: nil, reps: nil), in: session),
                       "Sam · Plank")
        XCTAssertEqual(TogetherSetLines.line(Self.event(7, weight: nil, unit: nil, reps: nil, skipped: true), in: session),
                       "Sam · skipped")
        // Without a display name, the handle.
        XCTAssertEqual(TogetherSetLines.line(Self.event(8, user: Self.ownID), in: session), "@bea · 185 lb × 8")
    }

    func testPartnerSetsAreOthersOnTheStepNewestFirst() {
        let session = Self.session(step: 1, sets: [
            Self.event(3, step: 1), Self.event(2, user: Self.ownID, step: 1), Self.event(1, step: 0),
        ])
        XCTAssertEqual(TogetherSetLines.partnerSets(session, ownID: Self.ownID, step: 1).map(\.id), [Self.event(3).id])
    }

    // MARK: - Fist bumps

    func testBumpsOnTheUsersOwnSetsCountAndNameWhoBumped() {
        let before = Self.session(sets: [Self.event(1, user: Self.ownID)])
        let after = Self.session(sets: [Self.event(1, user: Self.ownID, bumpedBy: [Self.samID]), Self.event(2, bumpedBy: [Self.ownID])])
        XCTAssertEqual(TogetherSetLines.ownBumpCount(before, ownID: Self.ownID), 0)
        XCTAssertEqual(TogetherSetLines.ownBumpCount(after, ownID: Self.ownID), 1, "only bumps on the user's own sets")
        XCTAssertEqual(TogetherSetLines.ownBumpers(after, ownID: Self.ownID, step: 0), ["Sam"])
    }

    func testBumpingPostsTheSet() async {
        let source = RecordingLiveSource()
        source.answer = Self.session(sets: [Self.event(1, bumpedBy: [Self.ownID])])
        let client = TogetherSessionClient(TogetherLaunch(sessionID: UUID(), ownID: Self.ownID, initial: nil), source: source)
        await client.bump(Self.event(1).id)
        XCTAssertEqual(source.bumped, [Self.event(1).id])
        XCTAssertEqual(client.session?.recentSets?.first?.bumpedBy, [Self.ownID])
    }

    // MARK: - Shared records

    func testOnlyPartnersNewRecordsAreCelebrated() {
        let session = Self.session(sets: [
            Self.event(3, isPR: true), Self.event(2, user: Self.ownID, isPR: true), Self.event(1, isPR: true),
        ])
        XCTAssertEqual(TogetherSetLines.newRecords(session, ownID: Self.ownID, seen: [Self.event(1).id]).map(\.id),
                       [Self.event(3).id])
        XCTAssertEqual(TogetherSetLines.recordText(Self.event(3, isPR: true), in: session), "Sam set a record on Bench Press")
    }

    // MARK: - Swaps and skips

    func testASwapKeepsTheStepAndCarriesTheExerciseDone() {
        let session = Self.session(step: 4, sets: [])
        var set = Self.loggedSet()
        set.chosenName = "Dumbbell Bench Press"
        let body = TogetherSetBody.forLog(set, exercise: Self.exercise(id: "slot", name: "Any Bench Press"),
                                          session: session, isPR: true)
        XCTAssertEqual(body.stepIndex, 4, "the session's step, whatever was swapped in")
        XCTAssertEqual(body.exerciseName, "Dumbbell Bench Press")
        XCTAssertTrue(body.isPR)

        let swapped = TogetherSetBody.forLog(Self.loggedSet(), exercise: Self.exercise(id: "slot", name: "Incline Press"),
                                             session: session, isPR: false)
        XCTAssertEqual(swapped.stepIndex, 4)
        XCTAssertEqual(swapped.exerciseName, "Incline Press")
    }

    func testASwapLeavesEveryStepWhereItWas() {
        let slots = WorkoutSlot.build(exercises: [Self.exercise(id: "a", name: "Bench Press"), Self.exercise(id: "b", name: "Row")],
                                      supersets: [], sections: [])
        var swapped = slots
        swapped[0] = swapped[0].replacingMember(Self.exercise(id: "a", name: "Dumbbell Bench Press"))
        XCTAssertEqual(TogetherSteps.positions(swapped), TogetherSteps.positions(slots))
    }

    func testASkipPostsSkipped() async throws {
        let body = TogetherSetBody.skip(stepIndex: 2)
        let json = try XCTUnwrap(JSONSerialization.jsonObject(with: JSONEncoder().encode(body)) as? [String: Any])
        XCTAssertEqual(json["skipped"] as? Bool, true)
        XCTAssertEqual(json["step_index"] as? Int, 2)

        let source = RecordingLiveSource()
        source.answer = Self.session(step: 2, sets: [])
        let client = TogetherSessionClient(TogetherLaunch(sessionID: UUID(), ownID: Self.ownID, initial: nil), source: source)
        await client.logSet(.skip(stepIndex: 2))
        XCTAssertEqual(source.sets, [TogetherSetBody.skip(stepIndex: 2)])
    }

    // MARK: - Decoding

    func testDecodesRecentSets() throws {
        let json = Data("""
        {"id":"00000000-0000-0000-0000-000000000901","user_id":"00000000-0000-0000-0000-000000000003",
         "step_index":0,"exercise_name":"Bench Press","weight":185,"weight_unit":"lb","reps":8,"is_pr":true,
         "skipped":false,"created_at":"2026-11-19T12:00:00Z","bumped_by":["00000000-0000-0000-0000-000000000002"]}
        """.utf8)
        let event = try JSONDecoder().decode(TogetherSetEvent.self, from: json)
        XCTAssertEqual(event, Self.event(1, isPR: true, bumpedBy: [Self.ownID]))
    }
}

/// Records what the client posts.
@MainActor
private final class RecordingLiveSource: TogetherLiveSource {
    var answer: TogetherSession?
    private(set) var sets: [TogetherSetBody] = []
    private(set) var bumped: [UUID] = []

    func events(_ id: UUID) -> AsyncThrowingStream<TogetherEventParser.Event, Error> {
        AsyncThrowingStream { $0.finish() }
    }

    private func respond() throws -> TogetherSession {
        guard let answer else { throw APIError.httpError(404, "not found") }
        return answer
    }

    func session(_ id: UUID) async throws -> TogetherSession { try respond() }

    func logSet(_ id: UUID, _ set: TogetherSetBody) async throws -> TogetherSession {
        sets.append(set)
        return try respond()
    }

    func control(_ id: UUID, _ control: TogetherControl) async throws -> TogetherSession { try respond() }
    func adjustRest(_ id: UUID, by delta: Int) async throws -> TogetherSession { try respond() }

    func bump(_ id: UUID, setID: UUID) async throws -> TogetherSession {
        bumped.append(setID)
        return try respond()
    }

    func leave(_ id: UUID) async throws {}
}
