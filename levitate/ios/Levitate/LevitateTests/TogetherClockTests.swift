import AuthKit
import XCTest
@testable import Levitate

/// App Leads on a together session's clock (ADR 063, #2676): the clock
/// offset, stale documents, the state → phase mapping, the waiting strip,
/// the stream's lines, and training solo after leaving or dropping out.
@MainActor
final class TogetherClockTests: XCTestCase {

    private static let hostID = UUID(uuidString: "00000000-0000-0000-0000-000000000003")!
    private static let ownID = UUID(uuidString: "00000000-0000-0000-0000-000000000002")!
    private static let t0 = Date(timeIntervalSinceReferenceDate: 815_000_000)

    private static func stamp(_ date: Date) -> String {
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return formatter.string(from: date)
    }

    private static func session(
        version: Int = 2, status: String = "active", step: Int = 0, phase: String = "work",
        endsAt: Date? = nil, total: Int? = nil, pausedRemaining: Int? = nil, paused: Bool = false,
        serverNow: Date = t0, logged: [UUID] = []
    ) -> TogetherSession {
        TogetherSession(
            id: UUID(uuidString: "00000000-0000-0000-0000-0000000007a1")!, hostUserID: hostID, code: "PAT2GX",
            workoutID: "w", workoutName: "Push Day", status: status, stepIndex: step, version: version,
            myWorkoutID: "copy-1",
            participants: [hostID, ownID].map {
                TogetherParticipant(user: PostAuthor(id: $0, handle: nil, displayName: $0 == hostID ? "Pat Pro" : "Bea Basic",
                                                     avatarUpdatedAt: nil),
                                    status: "joined", isHost: $0 == hostID, loggedStep: logged.contains($0))
            },
            phase: phase, phaseEndsAt: endsAt.map(stamp), phaseTotalSeconds: total,
            pausedRemainingSeconds: pausedRemaining, pausedAt: paused ? stamp(serverNow) : nil,
            serverNow: stamp(serverNow)
        )
    }

    // MARK: - Clock offset

    func testOffsetMathsPutsTheServersEndOnThePhonesClock() {
        // The server's clock is 10 s ahead of the phone's.
        let offset = TogetherClock.offset(serverNow: Self.t0.addingTimeInterval(10), receivedAt: Self.t0)
        XCTAssertEqual(offset, 10, accuracy: 0.001)
        let serverEnd = Self.t0.addingTimeInterval(100)
        XCTAssertEqual(TogetherClock.local(serverEnd, offset: offset), Self.t0.addingTimeInterval(90))
        // Behind works the same way.
        XCTAssertEqual(TogetherClock.local(serverEnd, offset: -5), Self.t0.addingTimeInterval(105))
    }

    func testRemainingRoundsUpAndStopsAtZero() {
        XCTAssertEqual(TogetherClock.remaining(until: Self.t0.addingTimeInterval(89.2), now: Self.t0), 90)
        XCTAssertEqual(TogetherClock.remaining(until: Self.t0.addingTimeInterval(90), now: Self.t0), 90)
        XCTAssertEqual(TogetherClock.remaining(until: Self.t0.addingTimeInterval(-3), now: Self.t0), 0)
    }

    func testTheClientKeepsTheOffsetFromServerNow() {
        let client = TogetherSessionClient(TogetherLaunch(sessionID: UUID(), ownID: Self.ownID, initial: nil),
                                           source: FakeLiveSource(), now: { Self.t0 })
        client.apply(Self.session(serverNow: Self.t0.addingTimeInterval(4)), receivedAt: Self.t0)
        XCTAssertEqual(client.offset, 4, accuracy: 0.001)
    }

    // MARK: - Versions

    func testStaleVersionsAreIgnored() {
        let client = TogetherSessionClient(TogetherLaunch(sessionID: UUID(), ownID: Self.ownID, initial: Self.session(version: 3)),
                                           source: FakeLiveSource(), now: { Self.t0 })
        XCTAssertFalse(client.apply(Self.session(version: 2, step: 5)), "an older version")
        XCTAssertFalse(client.apply(Self.session(version: 3, step: 5)), "the same version")
        XCTAssertEqual(client.session?.stepIndex, 0)
        XCTAssertTrue(client.apply(Self.session(version: 4, step: 1)))
        XCTAssertEqual(client.session?.stepIndex, 1)
    }

    // MARK: - State → phase

    func testWorkMapsToTheStepWithATimedEndOnThePhonesClock() {
        XCTAssertEqual(TogetherPhase.of(Self.session(step: 2), offset: 0), .work(step: 2, endsAt: nil))
        let timed = Self.session(step: 1, endsAt: Self.t0.addingTimeInterval(45), total: 45)
        XCTAssertEqual(TogetherPhase.of(timed, offset: 5), .work(step: 1, endsAt: Self.t0.addingTimeInterval(40)))
    }

    func testRestMapsToItsEndAndTotal() {
        let rest = Self.session(step: 3, phase: "rest", endsAt: Self.t0.addingTimeInterval(90), total: 90)
        XCTAssertEqual(TogetherPhase.of(rest, offset: 0), .rest(step: 3, endsAt: Self.t0.addingTimeInterval(90), total: 90))
    }

    func testPausedMapsToTheTimeLeft() {
        let paused = Self.session(step: 3, phase: "rest", total: 90, pausedRemaining: 42, paused: true)
        XCTAssertEqual(TogetherPhase.of(paused, offset: 0), .paused(step: 3, resting: true, remaining: 42, total: 90))
        let pausedWork = Self.session(step: 1, paused: true)
        XCTAssertEqual(TogetherPhase.of(pausedWork, offset: 0), .paused(step: 1, resting: false, remaining: nil, total: nil))
    }

    func testFinishedLobbyAndAbandoned() {
        XCTAssertEqual(TogetherPhase.of(Self.session(status: "finished"), offset: 0), .finished)
        XCTAssertEqual(TogetherPhase.of(Self.session(status: "lobby"), offset: 0), .lobby)
        XCTAssertEqual(TogetherPhase.of(Self.session(status: "abandoned"), offset: 0), .ended)
    }

    func testTheStripChecksWhoHasLogged() {
        let entries = TogetherStripEntry.entries(Self.session(logged: [Self.ownID]))
        XCTAssertEqual(entries.map(\.accessibilityLabel), ["Pat Pro, waiting", "Bea Basic, logged"])

        let client = TogetherSessionClient(TogetherLaunch(sessionID: UUID(), ownID: Self.ownID,
                                                          initial: Self.session(logged: [Self.ownID])),
                                           source: FakeLiveSource(), now: { Self.t0 })
        XCTAssertTrue(client.hasLoggedStep)
        XCTAssertFalse(client.isHost)
    }

    // MARK: - Steps and positions

    func testPositionsFollowTheStepsOrder() {
        let bench = WorkoutExercise(
            id: "a", workoutId: "w", movementId: nil, movementName: "Bench", exerciseName: "Bench", exerciseType: "set",
            section: "main", sectionId: nil, sortOrder: 0, suggestedSets: 2, suggestedReps: 8, resistanceType: nil,
            weightType: nil, laterality: .bilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil,
            restDuration: nil, interSideRestSec: nil, notes: nil, supersetId: nil, movementNotes: nil, videoURL: nil,
            hasPhoto: false, movementInstructions: nil, exerciseCatalogId: nil, sets: nil, alternatives: nil,
            interval: nil, cardio: nil)
        let curl = WorkoutExercise(
            id: "c", workoutId: "w", movementId: nil, movementName: "Curl", exerciseName: "Curl", exerciseType: "set",
            section: "main", sectionId: nil, sortOrder: 1, suggestedSets: 2, suggestedReps: 8, resistanceType: nil,
            weightType: nil, laterality: .bilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil,
            restDuration: nil, interSideRestSec: nil, notes: nil, supersetId: "ss", movementNotes: nil, videoURL: nil,
            hasPhoto: false, movementInstructions: nil, exerciseCatalogId: nil, sets: nil, alternatives: nil,
            interval: nil, cardio: nil)
        let dip = WorkoutExercise(
            id: "d", workoutId: "w", movementId: nil, movementName: "Dip", exerciseName: "Dip", exerciseType: "set",
            section: "main", sectionId: nil, sortOrder: 2, suggestedSets: 2, suggestedReps: 8, resistanceType: nil,
            weightType: nil, laterality: .bilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil,
            restDuration: nil, interSideRestSec: nil, notes: nil, supersetId: "ss", movementNotes: nil, videoURL: nil,
            hasPhoto: false, movementInstructions: nil, exerciseCatalogId: nil, sets: nil, alternatives: nil,
            interval: nil, cardio: nil)
        let group = Superset(id: "ss", workoutId: "w", name: "Arms", section: "main", sectionId: nil, sortOrder: 1,
                             rounds: 2, groupKind: .superset, isOptional: false,
                             restBetweenExercisesSec: 15, restAfterRoundSec: 60)
        let slots = WorkoutSlot.build(exercises: [bench, curl, dip], supersets: [group], sections: [])

        let positions = TogetherSteps.positions(slots)
        XCTAssertEqual(positions, [
            TogetherStepPosition(slotIndex: 0, memberIndex: 0, round: 1),
            TogetherStepPosition(slotIndex: 0, memberIndex: 0, round: 1),
            TogetherStepPosition(slotIndex: 1, memberIndex: 0, round: 1),
            TogetherStepPosition(slotIndex: 1, memberIndex: 1, round: 1),
            TogetherStepPosition(slotIndex: 1, memberIndex: 0, round: 2),
            TogetherStepPosition(slotIndex: 1, memberIndex: 1, round: 2),
        ])
        let detail = WorkoutDetail(
            id: "w", name: "Push Day", workoutType: "personalized", defaultSessionMode: "appLeads",
            defaultRestDuration: 90, editPermission: "full", notes: nil, sportId: nil, sportName: nil,
            setupDuration: 0, exerciseCount: 3, rootId: "w", version: 1, createdBy: nil,
            sections: [], exercises: [bench, curl, dip], supersets: [group], origin: "user")
        XCTAssertEqual(TogetherSteps.build(detail).count, positions.count, "one position per step the host posts")
    }

    // MARK: - Sets

    func testALoggedSetPostsForTheSessionsStep() throws {
        let set = LoggedSet(reps: 8, weight: 100, weightUnit: "kg", durationSeconds: nil, distance: nil,
                            distanceUnit: nil, bandBrand: "", bandColor: "", rir: nil, weightRight: nil,
                            repsRight: nil, durationRight: nil, distanceRight: nil)
        let body = TogetherSetBody.from(set, exerciseName: "Bench Press", stepIndex: 4, isPR: false)
        XCTAssertEqual(body, TogetherSetBody(stepIndex: 4, exerciseName: "Bench Press", weight: 100, weightUnit: "kg",
                                             reps: 8, isPR: false, skipped: false))
        let json = try XCTUnwrap(JSONSerialization.jsonObject(with: JSONEncoder().encode(body)) as? [String: Any])
        XCTAssertEqual(json["step_index"] as? Int, 4)
        XCTAssertEqual(json["weight_unit"] as? String, "kg")

        var bodyweight = set
        bodyweight.weight = nil
        XCTAssertNil(TogetherSetBody.from(bodyweight, exerciseName: "Dip", stepIndex: 0, isPR: false).weightUnit)
    }

    // MARK: - The stream

    func testTheParserReadsEventsAndHeartbeats() {
        var parser = TogetherEventParser()
        XCTAssertNil(parser.feed("id: 4"))
        XCTAssertNil(parser.feed("event: state"))
        XCTAssertNil(parser.feed(#"data: {"a":1}"#))
        XCTAssertEqual(parser.feed(""), .state(Data(#"{"a":1}"#.utf8)))
        XCTAssertEqual(parser.feed(": heartbeat"), .heartbeat)
        XCTAssertNil(parser.feed(""), "a blank line with no data is no event")
    }

    func testTheClientDropsAfterTwentySecondsWithoutContact() {
        var now = Self.t0
        let client = TogetherSessionClient(TogetherLaunch(sessionID: UUID(), ownID: Self.ownID, initial: nil),
                                           source: FakeLiveSource(), now: { now })
        now = Self.t0.addingTimeInterval(19)
        client.checkConnection()
        XCTAssertTrue(client.isConnected)
        now = Self.t0.addingTimeInterval(20)
        client.checkConnection()
        XCTAssertFalse(client.isConnected, "twenty seconds of silence drops the phone")
        client.apply(Self.session(version: 9))
        XCTAssertTrue(client.isConnected, "any answer brings it back")
    }

    func testControlsApplyTheAnswerOrSayWhy() async {
        let source = FakeLiveSource()
        let client = TogetherSessionClient(TogetherLaunch(sessionID: UUID(), ownID: Self.hostID, initial: Self.session(version: 2)),
                                           source: source, now: { Self.t0 })
        XCTAssertTrue(client.isHost)
        source.answer = Self.session(version: 3, phase: "rest", endsAt: Self.t0.addingTimeInterval(90), total: 90)
        await client.control(.advance)
        XCTAssertEqual(source.controls, [.advance])
        XCTAssertEqual(client.session?.version, 3)

        source.failure = APIError.httpError(403, "only the host can do that")
        await client.adjustRest(by: 15)
        XCTAssertEqual(client.failure, "Only the host can do that.")
    }

    // MARK: - Solo fallback

    func testLeavingOrDroppingTrainsSoloAndOnlyADropRejoins() {
        let id = UUID(uuidString: "00000000-0000-0000-0000-0000000007a1")!
        var link = TogetherLink.following
        XCTAssertEqual(link.draftSessionID(id), "00000000-0000-0000-0000-0000000007a1")

        link = link.losingConnection()
        XCTAssertEqual(link, .dropped)
        XCTAssertFalse(link.isFollowing, "a dropped phone trains solo")
        XCTAssertEqual(link.draftSessionID(id), "00000000-0000-0000-0000-0000000007a1", "and a relaunch rejoins")
        XCTAssertEqual(link.rejoining(connected: false), .dropped, "Rejoin waits for the connection")
        link = link.rejoining(connected: true)
        XCTAssertEqual(link, .following)

        link = link.leaving()
        XCTAssertEqual(link, .left)
        XCTAssertNil(link.draftSessionID(id), "after Leave the draft is an ordinary solo session")
        XCTAssertEqual(link.rejoining(connected: true), .left)
        XCTAssertEqual(link.losingConnection(), .left)
    }
}

/// Answers the client from fixtures.
@MainActor
private final class FakeLiveSource: TogetherLiveSource {
    var answer: TogetherSession?
    var failure: Error?
    private(set) var controls: [TogetherControl] = []

    func events(_ id: UUID) -> AsyncThrowingStream<TogetherEventParser.Event, Error> {
        AsyncThrowingStream { $0.finish() }
    }

    private func respond() throws -> TogetherSession {
        if let failure { throw failure }
        guard let answer else { throw APIError.httpError(404, "not found") }
        return answer
    }

    func session(_ id: UUID) async throws -> TogetherSession { try respond() }
    func logSet(_ id: UUID, _ set: TogetherSetBody) async throws -> TogetherSession { try respond() }

    func control(_ id: UUID, _ control: TogetherControl) async throws -> TogetherSession {
        controls.append(control)
        return try respond()
    }

    func adjustRest(_ id: UUID, by delta: Int) async throws -> TogetherSession { try respond() }
    func bump(_ id: UUID, setID: UUID) async throws -> TogetherSession { try respond() }
    func leave(_ id: UUID) async throws {}
}
