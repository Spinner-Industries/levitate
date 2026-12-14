import AuthKit
import XCTest
@testable import Levitate

/// Starting and joining a workout together (ADR 063, #2675): the flat step
/// list the host posts, join codes and links, the invite push, and the lobby
/// model.
@MainActor
final class TogetherTests: XCTestCase {

    // MARK: - Fixtures

    private static func exercise(
        _ id: String,
        name: String,
        type: String = "set",
        sets: Int? = 3,
        rest: Int? = nil,
        duration: Int? = nil,
        superset: String? = nil,
        sortOrder: Int = 0
    ) -> WorkoutExercise {
        WorkoutExercise(
            id: id, workoutId: "w", movementId: nil, movementName: name, exerciseName: name,
            exerciseType: type, section: "main", sectionId: nil, sortOrder: sortOrder,
            suggestedSets: sets, suggestedReps: 8, resistanceType: nil, weightType: nil, laterality: .bilateral,
            suggestedDuration: duration, suggestedDistance: nil, distanceUnit: nil, restDuration: rest,
            interSideRestSec: nil, notes: nil, supersetId: superset, movementNotes: nil, videoURL: nil,
            hasPhoto: false, movementInstructions: nil, exerciseCatalogId: nil, sets: nil, alternatives: nil,
            interval: nil, cardio: nil
        )
    }

    private static func group(_ id: String, rounds: Int, kind: SupersetGroupKind = .superset,
                              between: Int = 15, after: Int = 120, setup: Int = 0) -> Superset {
        Superset(id: id, workoutId: "w", name: kind == .choice ? "Pick One" : "Arms", section: "main",
                 sectionId: nil, sortOrder: 1, rounds: rounds, groupKind: kind, isOptional: false,
                 restBetweenExercisesSec: between, restAfterRoundSec: after, setupSec: setup)
    }

    private static func detail(_ exercises: [WorkoutExercise], supersets: [Superset] = [], defaultRest: Int = 90) -> WorkoutDetail {
        WorkoutDetail(
            id: "w", name: "Push Day", workoutType: "personalized", defaultSessionMode: "appLeads",
            defaultRestDuration: defaultRest, editPermission: "full", notes: nil, sportId: nil, sportName: nil,
            setupDuration: 0, exerciseCount: exercises.count, rootId: "w", version: 1, createdBy: nil,
            sections: [], exercises: exercises, supersets: supersets, origin: "user"
        )
    }

    private static let hostID = UUID(uuidString: "00000000-0000-0000-0000-000000000003")!
    private static let ownID = UUID(uuidString: "00000000-0000-0000-0000-000000000002")!

    private static func session(status: String = "lobby", joined: [UUID] = [hostID]) -> TogetherSession {
        TogetherSession(
            id: UUID(uuidString: "00000000-0000-0000-0000-0000000007a1")!, hostUserID: hostID, code: "PAT2GX",
            workoutID: "w", workoutName: "Push Day", status: status, stepIndex: 0, version: 1, myWorkoutID: nil,
            participants: joined.map {
                TogetherParticipant(user: PostAuthor(id: $0, handle: nil, displayName: "P", avatarUpdatedAt: nil),
                                    status: "joined", isHost: $0 == hostID)
            }
        )
    }

    // MARK: - Steps

    func testStraightSetsAreOneStepPerSetWithTheExerciseRest() {
        let steps = TogetherSteps.build(Self.detail([
            Self.exercise("a", name: "Bench Press", sets: 3, rest: 120, sortOrder: 0),
            Self.exercise("b", name: "Row", sets: 2, rest: nil, sortOrder: 1),
        ], defaultRest: 90))

        XCTAssertEqual(steps, [
            TogetherStep(label: "Bench Press · Set 1", restSeconds: 120, workSeconds: nil),
            TogetherStep(label: "Bench Press · Set 2", restSeconds: 120, workSeconds: nil),
            TogetherStep(label: "Bench Press · Set 3", restSeconds: 120, workSeconds: nil),
            TogetherStep(label: "Row · Set 1", restSeconds: 90, workSeconds: nil),
            TogetherStep(label: "Row · Set 2", restSeconds: 90, workSeconds: nil),
        ])
    }

    func testASupersetIsOneStepPerMemberPerRound() {
        let steps = TogetherSteps.build(Self.detail([
            Self.exercise("c", name: "Curl", superset: "ss", sortOrder: 0),
            Self.exercise("d", name: "Dip", superset: "ss", sortOrder: 1),
        ], supersets: [Self.group("ss", rounds: 2, between: 15, after: 120)]))

        XCTAssertEqual(steps, [
            TogetherStep(label: "Curl · Round 1", restSeconds: 15, workSeconds: nil),
            TogetherStep(label: "Dip · Round 1", restSeconds: 120, workSeconds: nil),
            TogetherStep(label: "Curl · Round 2", restSeconds: 15, workSeconds: nil),
            TogetherStep(label: "Dip · Round 2", restSeconds: 120, workSeconds: nil),
        ])
    }

    func testAGroupWithASetupTimeStartsWithASetUpRestStep() {
        let detail = Self.detail([
            Self.exercise("c", name: "Curl", superset: "ss", sortOrder: 0),
            Self.exercise("d", name: "Dip", superset: "ss", sortOrder: 1),
        ], supersets: [Self.group("ss", rounds: 2, between: 15, after: 120, setup: 20)])
        let steps = TogetherSteps.build(detail)

        XCTAssertEqual(steps, [
            TogetherStep(label: "Arms · Set up", restSeconds: 20, workSeconds: 1),
            TogetherStep(label: "Curl · Round 1", restSeconds: 15, workSeconds: nil),
            TogetherStep(label: "Dip · Round 1", restSeconds: 120, workSeconds: nil),
            TogetherStep(label: "Curl · Round 2", restSeconds: 15, workSeconds: nil),
            TogetherStep(label: "Dip · Round 2", restSeconds: 120, workSeconds: nil),
        ], "one Set up step, before round 1 only")
        let slots = WorkoutSlot.build(exercises: detail.exercises, supersets: detail.supersets, sections: detail.sections)
        let positions = TogetherSteps.positions(slots)
        XCTAssertEqual(positions.count, steps.count, "one position per step the host posts")
        XCTAssertEqual(positions.first, TogetherStepPosition(slotIndex: 0, memberIndex: 0, round: 1))
    }

    func testAChooseOneGroupWithASetupTimeStartsWithASetUpRestStep() {
        let steps = TogetherSteps.build(Self.detail([
            Self.exercise("x", name: "Squat", superset: "pick", sortOrder: 0),
            Self.exercise("y", name: "Lunge", superset: "pick", sortOrder: 1),
        ], supersets: [Self.group("pick", rounds: 2, kind: .choice, after: 60, setup: 30)]))

        XCTAssertEqual(steps.map(\.label), ["Pick One · Set up", "Pick One · Set 1", "Pick One · Set 2"])
        XCTAssertEqual(steps.first?.restSeconds, 30)
    }

    func testATimedExerciseCarriesItsWorkTime() {
        let steps = TogetherSteps.build(Self.detail([
            Self.exercise("p", name: "Plank", type: "timer", sets: 2, rest: 30, duration: 45),
        ]))

        XCTAssertEqual(steps, [
            TogetherStep(label: "Plank · Set 1", restSeconds: 30, workSeconds: 45),
            TogetherStep(label: "Plank · Set 2", restSeconds: 30, workSeconds: 45),
        ])
    }

    func testATimerWithNoTargetIsARepStep() {
        let steps = TogetherSteps.build(Self.detail([
            Self.exercise("p", name: "Plank", type: "timer", sets: 1, rest: 30, duration: nil),
        ]))
        XCTAssertNil(steps.first?.workSeconds)
    }

    func testAChooseOneGroupIsOneStepPerRound() {
        let steps = TogetherSteps.build(Self.detail([
            Self.exercise("x", name: "Squat", superset: "pick", sortOrder: 0),
            Self.exercise("y", name: "Lunge", superset: "pick", sortOrder: 1),
        ], supersets: [Self.group("pick", rounds: 3, kind: .choice, after: 60)]))

        XCTAssertEqual(steps.map(\.label), ["Pick One · Set 1", "Pick One · Set 2", "Pick One · Set 3"])
        XCTAssertEqual(Set(steps.map(\.restSeconds)), [60])
    }

    func testStepsStayInsideTheAPILimits() {
        let steps = TogetherSteps.build(Self.detail([
            Self.exercise("a", name: String(repeating: "A", count: 300), sets: 0, rest: 9999, duration: nil),
        ]))
        XCTAssertEqual(steps.count, 1, "no sets still runs one")
        XCTAssertEqual(steps[0].restSeconds, 3600)
        XCTAssertLessThanOrEqual(steps[0].label.count, 200)
        XCTAssertTrue(TogetherSteps.build(Self.detail([])).isEmpty)
    }

    // MARK: - Codes and links

    func testCodeValidation() {
        XCTAssertEqual(TogetherCode.normalize("pat2gx"), "PAT2GX")
        XCTAssertEqual(TogetherCode.normalize(" PAT-2GX "), "PAT2GX")
        XCTAssertEqual(TogetherCode.normalize("pat 2gx"), "PAT2GX")
        for raw in ["", "PAT2G", "PAT2GXX", "PAT0GX", "PAT1GX", "PATIGX", "PATOGX", "PAT2G!"] {
            XCTAssertNil(TogetherCode.normalize(raw), raw)
        }
    }

    func testJoinLinkRoundTrips() {
        let hosts: Set<String> = ["levitate.example", "staging.levitate.example"]
        let url = TogetherCode.url(for: "PAT2GX", host: "staging.levitate.example")
        XCTAssertEqual(url.absoluteString, "https://staging.levitate.example/t/PAT2GX")
        XCTAssertEqual(TogetherCode.code(from: url, hosts: hosts), "PAT2GX")
        XCTAssertEqual(TogetherCode.code(from: TogetherCode.url(for: "PAT2GX")), "PAT2GX", "the build's own host")
        XCTAssertEqual(TogetherCode.code(from: URL(string: "https://levitate.example/t/pat2gx")!, hosts: hosts), "PAT2GX")
        XCTAssertNil(TogetherCode.code(from: URL(string: "https://example.com/t/PAT2GX")!, hosts: hosts))
        XCTAssertNil(TogetherCode.code(from: URL(string: "https://levitate.example/i/PAT2GX")!, hosts: hosts))
        XCTAssertNil(TogetherCode.code(from: URL(string: "https://levitate.example/t/nope")!, hosts: hosts))
    }

    func testALinkOpensTheJoinFlow() {
        let links = PostLinkModel()
        links.capture(WebHost.url("/t/PAT2GX"))
        XCTAssertEqual(links.pendingTogether, .code("PAT2GX"))
        XCTAssertNil(links.pending)
    }

    func testTheQRHoldsTheLink() {
        XCTAssertNotNil(TogetherQR.image(for: TogetherCode.url(for: "PAT2GX")))
    }

    func testAnInvitePushOpensItsSession() {
        let id = UUID()
        XCTAssertEqual(NotificationRoute(payload: ["kind": "together_invite", "session_id": id.uuidString]), .together(id))
        XCTAssertNil(NotificationRoute(payload: ["kind": "together_invite"]))
    }

    func testDecodesTheStateDocumentAndInvites() throws {
        let json = Data("""
        {"workout_id":"copy-1","session":{"id":"00000000-0000-0000-0000-0000000007a1",
         "host_user_id":"00000000-0000-0000-0000-000000000003","code":"PAT2GX","workout_id":"w",
         "workout_name":"Push Day","status":"lobby","step_index":0,"phase":"work","version":3,
         "server_now":"2026-11-19T12:00:00Z","my_workout_id":"copy-1","steps":[{"label":"Bench · Set 1","rest_seconds":90}],
         "participants":[{"user":{"id":"00000000-0000-0000-0000-000000000003","handle":"persona_pro",
           "display_name":"Pat Pro","avatar_updated_at":null},"status":"joined","is_host":true,"logged_step":false}],
         "recent_sets":[]}}
        """.utf8)
        let result = try JSONDecoder().decode(TogetherJoinResult.self, from: json)
        XCTAssertEqual(result.workoutID, "copy-1")
        XCTAssertEqual(result.session.code, "PAT2GX")
        XCTAssertEqual(result.session.joined.first?.user.name, "Pat Pro")

        let invite = try JSONDecoder().decode(TogetherInvite.self, from: Data("""
        {"session_id":"00000000-0000-0000-0000-0000000007a1","code":"PAT2GX","status":"lobby",
         "workout_name":"Push Day","host":{"id":"00000000-0000-0000-0000-000000000003","handle":"persona_pro",
         "display_name":"Pat Pro","avatar_updated_at":null},"participant_count":1,"created_at":"2026-11-19T12:00:00Z"}
        """.utf8))
        XCTAssertEqual(invite.headline, "Pat Pro invited you to Push Day")
    }

    func testStepsEncodeForTheAPI() throws {
        let data = try JSONEncoder().encode(TogetherStep(label: "Plank · Set 1", restSeconds: 30, workSeconds: 45))
        let object = try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
        XCTAssertEqual(object["rest_seconds"] as? Int, 30)
        XCTAssertEqual(object["work_seconds"] as? Int, 45)
    }

    // MARK: - Lobby model

    func testTheHostPostsTheStepsAndOpensAppLeadsOnStart() async {
        let source = FakeTogetherSource()
        source.created = Self.session()
        let model = TogetherLobbyModel(role: .host(Self.detail([Self.exercise("a", name: "Bench Press", sets: 2)])),
                                       source: source)

        await model.connect()
        XCTAssertEqual(model.state, .lobby)
        XCTAssertEqual(source.postedSteps.map(\.label), ["Bench Press · Set 1", "Bench Press · Set 2"])
        XCTAssertTrue(model.isHost)
        XCTAssertTrue(model.canStart)
        XCTAssertNil(model.launch)

        source.started = Self.session(status: "active")
        await model.start()
        XCTAssertEqual(model.launch?.mode, "appLeads")
        XCTAssertEqual(model.launch?.primary.id, "w", "the host runs their own workout")
    }

    func testAJoinerWaitsThenRunsTheirOwnCopy() async {
        let source = FakeTogetherSource()
        source.joined = TogetherJoinResult(workoutID: "copy-1", session: Self.session(joined: [Self.hostID, Self.ownID]))
        let model = TogetherLobbyModel(role: .join(.code("PAT2GX")), source: source)

        await model.connect()
        XCTAssertEqual(model.state, .lobby)
        XCTAssertFalse(model.canStart, "only the host starts")
        XCTAssertNil(model.launch)

        source.current = Self.session(status: "active", joined: [Self.hostID, Self.ownID])
        await model.refresh()
        XCTAssertEqual(source.detailRequested, "copy-1")
        XCTAssertEqual(model.launch?.mode, "appLeads")
    }

    func testJoiningARunningSessionOpensAtOnce() async {
        let source = FakeTogetherSource()
        source.joined = TogetherJoinResult(workoutID: "copy-1", session: Self.session(status: "active"))
        let model = TogetherLobbyModel(role: .join(.session(UUID())), source: source)

        await model.connect()
        XCTAssertNotNil(model.launch)
    }

    func testABadCodeSaysSo() async {
        let source = FakeTogetherSource()
        source.joinError = APIError.httpError(404, "not found")
        let model = TogetherLobbyModel(role: .join(.code("ZZZZZZ")), source: source)

        await model.connect()
        XCTAssertEqual(model.state, .failed("That session isn't available. Check the code and try again."))
    }

    func testAFullSessionSaysSo() async {
        let source = FakeTogetherSource()
        source.joinError = APIError.conflict("this session is full")
        let model = TogetherLobbyModel(role: .join(.code("PAT2GX")), source: source)

        await model.connect()
        XCTAssertEqual(model.state, .failed("This session is full."))
    }

    func testAnEndedSessionClosesTheLobby() async {
        let source = FakeTogetherSource()
        source.joined = TogetherJoinResult(workoutID: "copy-1", session: Self.session())
        let model = TogetherLobbyModel(role: .join(.code("PAT2GX")), source: source)
        await model.connect()

        source.current = Self.session(status: "abandoned")
        await model.refresh()
        XCTAssertEqual(model.state, .failed("This session has ended."))
    }

    func testInvitingUpdatesTheLobbyOrSaysWhy() async {
        let source = FakeTogetherSource()
        source.created = Self.session()
        let model = TogetherLobbyModel(role: .host(Self.detail([Self.exercise("a", name: "Bench Press")])), source: source)
        await model.connect()

        source.invited = Self.session(joined: [Self.hostID, Self.ownID])
        await model.invite([Self.ownID])
        XCTAssertEqual(source.invitedIDs, [Self.ownID])
        XCTAssertEqual(model.session?.joined.count, 2)

        source.inviteError = APIError.httpError(403, "you can only invite people who follow you and whom you follow")
        await model.invite([UUID()])
        XCTAssertEqual(model.failure, "Couldn't invite: You can only invite people who follow you and whom you follow.")
    }
}

/// Answers the lobby model from fixtures.
@MainActor
private final class FakeTogetherSource: TogetherSource {
    var created: TogetherSession?
    var joined: TogetherJoinResult?
    var joinError: Error?
    var current: TogetherSession?
    var started: TogetherSession?
    var invited: TogetherSession?
    var inviteError: Error?
    private(set) var postedSteps: [TogetherStep] = []
    private(set) var invitedIDs: [UUID] = []
    private(set) var detailRequested: String?

    private func missing() -> APIError { APIError.httpError(404, "not found") }

    func create(workoutID: String, steps: [TogetherStep], invites: [UUID]) async throws -> TogetherSession {
        postedSteps = steps
        guard let created else { throw missing() }
        return created
    }

    func join(_ target: TogetherJoinTarget) async throws -> TogetherJoinResult {
        if let joinError { throw joinError }
        guard let joined else { throw missing() }
        return joined
    }

    func session(_ id: UUID) async throws -> TogetherSession {
        guard let current else { throw missing() }
        return current
    }

    func invite(_ id: UUID, userIDs: [UUID]) async throws -> TogetherSession {
        if let inviteError { throw inviteError }
        invitedIDs = userIDs
        guard let invited else { throw missing() }
        return invited
    }

    func start(_ id: UUID) async throws -> TogetherSession {
        guard let started else { throw missing() }
        return started
    }

    func leave(_ id: UUID) async throws {}

    func invites() async throws -> [TogetherInvite] { [] }

    func summary(_ id: UUID) async throws -> TogetherSummary {
        throw missing()
    }

    func workoutDetail(id: String) async throws -> WorkoutDetail {
        detailRequested = id
        return WorkoutDetail(
            id: id, name: "Push Day", workoutType: "personalized", defaultSessionMode: "appLeads",
            defaultRestDuration: 90, editPermission: "full", notes: nil, sportId: nil, sportName: nil,
            setupDuration: 0, exerciseCount: 0, rootId: id, version: 1, createdBy: nil,
            sections: [], exercises: [], supersets: [], origin: "together"
        )
    }
}
