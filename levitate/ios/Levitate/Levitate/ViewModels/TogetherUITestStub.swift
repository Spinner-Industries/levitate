import AuthKit
import Foundation

/// Stands in for the together API when UI tests run with
/// `--ui-testing-together` (with `--ui-testing-social`, which signs in a
/// persona and answers the follow graph).
///
/// Pat Pro hosts a lobby on "Pat's Push Day" whose code is `PAT2GX`; joining
/// by that code adds the signed-in user. A session the signed-in user hosts
/// gets the code `BEA4UP`, and anyone invited to it joins at the next poll,
/// as staging's training-partner bot does. `--ui-testing-together-invited`
/// also invites the signed-in user to Pat's lobby, for the Home banner, and
/// `--ui-testing-together-partner-first` has partners log each step at the
/// next read, before the user, as staging's training-partner bot does.
/// Kept in memory for one launch.
@MainActor
final class TogetherUITestStub: TogetherSource {
    static let launchArgument = "--ui-testing-together"
    static let invitedArgument = "--ui-testing-together-invited"
    static let partnerFirstArgument = "--ui-testing-together-partner-first"
    static let patCode = "PAT2GX"
    static let hostedCode = "BEA4UP"
    static let patSessionID = UUID(uuidString: "00000000-0000-0000-0000-0000000007a1")!

    static var isEnabled: Bool {
        ProcessInfo.processInfo.arguments.contains(launchArgument)
    }

    static let shared = TogetherUITestStub()

    private var sessions: [UUID: TogetherSession] = [:]
    /// Each hosted session's steps, for the clock (#2676).
    private var steps: [UUID: [TogetherStep]] = [:]

    init() {
        let pat = SocialUITestStub.personas[1]
        var session = TogetherSession(
            id: Self.patSessionID, hostUserID: pat.id, code: Self.patCode,
            workoutID: WorkoutShareUITestStub.patWorkout.id, workoutName: WorkoutShareUITestStub.patWorkout.name,
            status: "lobby", stepIndex: 0, version: 1, myWorkoutID: nil,
            participants: [Self.participant(pat, status: "joined", isHost: true)]
        )
        if ProcessInfo.processInfo.arguments.contains(Self.invitedArgument) {
            session.participants.append(TogetherParticipant(user: me, status: "invited", isHost: false))
        }
        sessions[session.id] = session
    }

    /// One exercise for the stub's workouts, so their Start button shows.
    static func exercise(workoutID: String) -> WorkoutExercise {
        WorkoutExercise(
            id: "\(workoutID)-bench", workoutId: workoutID, movementId: nil, movementName: "Bench Press",
            exerciseName: "Bench Press", exerciseType: "set", section: "main", sectionId: nil, sortOrder: 0,
            suggestedSets: 3, suggestedReps: 8, resistanceType: "weight", weightType: "total", laterality: .bilateral,
            suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, restDuration: 90, interSideRestSec: nil,
            notes: nil, supersetId: nil, movementNotes: nil, videoURL: nil, hasPhoto: false, movementInstructions: nil,
            exerciseCatalogId: nil, sets: nil, alternatives: nil, interval: nil, cardio: nil
        )
    }

    /// The signed-in persona as a participant shows them.
    private var me: PostAuthor {
        let profile = SocialUITestStub.shared.signedInProfile
        return PostAuthor(id: profile.id, handle: profile.handle, displayName: profile.displayName,
                          avatarUpdatedAt: profile.avatarUpdatedAt)
    }

    private static func participant(_ persona: SocialUITestStub.Persona, status: String, isHost: Bool) -> TogetherParticipant {
        TogetherParticipant(
            user: PostAuthor(id: persona.id, handle: persona.handle, displayName: persona.displayName,
                             avatarUpdatedAt: "2026-01-01T00:00:00Z"),
            status: status, isHost: isHost)
    }

    private func notFound() -> APIError { APIError.httpError(404, "not found") }

    private func viewed(_ session: TogetherSession) -> TogetherSession {
        var copy = session
        copy.serverNow = Self.stamp(Date())
        copy.myWorkoutID = session.hostUserID == me.id ? session.workoutID : "\(session.workoutID)-together-copy"
        return copy
    }

    func create(workoutID: String, steps: [TogetherStep], invites: [UUID]) async throws -> TogetherSession {
        guard !steps.isEmpty, let detail = WorkoutShareUITestStub.shared.detail(id: workoutID) else { throw notFound() }
        var session = TogetherSession(
            id: UUID(), hostUserID: me.id, code: Self.hostedCode, workoutID: workoutID, workoutName: detail.name,
            status: "lobby", stepIndex: 0, version: 1, myWorkoutID: workoutID,
            participants: [TogetherParticipant(user: me, status: "joined", isHost: true)]
        )
        sessions[session.id] = session
        self.steps[session.id] = steps
        if !invites.isEmpty {
            session = try await invite(session.id, userIDs: invites)
        }
        return viewed(session)
    }

    func join(_ target: TogetherJoinTarget) async throws -> TogetherJoinResult {
        let found: TogetherSession?
        switch target {
        case .code(let code): found = sessions.values.first { $0.code == code && $0.isLive }
        case .session(let id): found = sessions[id]
        }
        guard var session = found, session.isLive else { throw notFound() }
        if let i = session.participants.firstIndex(where: { $0.id == me.id }) {
            session.participants[i].status = "joined"
        } else {
            session.participants.append(TogetherParticipant(user: me, status: "joined", isHost: false))
        }
        session.version += 1
        sessions[session.id] = session
        let viewed = viewed(session)
        return TogetherJoinResult(workoutID: viewed.myWorkoutID ?? session.workoutID, session: viewed)
    }

    /// A read: friends invited to a session the user hosts have joined by now.
    func session(_ id: UUID) async throws -> TogetherSession {
        guard var session = sessions[id] else { throw notFound() }
        settleClock(&session)
        if session.hostUserID == me.id, session.participants.contains(where: { $0.status == "invited" }) {
            for i in session.participants.indices where session.participants[i].status == "invited" {
                session.participants[i].status = "joined"
            }
            session.version += 1
            sessions[id] = session
        }
        return viewed(session)
    }

    func invite(_ id: UUID, userIDs: [UUID]) async throws -> TogetherSession {
        guard var session = sessions[id], session.hostUserID == me.id else { throw notFound() }
        for userID in userIDs {
            guard SocialUITestStub.shared.isMutual(me.id, userID) else {
                throw APIError.httpError(403, "you can only invite people who follow you and whom you follow")
            }
            guard let persona = SocialUITestStub.personas.first(where: { $0.id == userID }),
                  !session.participants.contains(where: { $0.id == userID }) else { continue }
            session.participants.append(Self.participant(persona, status: "invited", isHost: false))
        }
        session.version += 1
        sessions[id] = session
        return viewed(session)
    }

    func start(_ id: UUID) async throws -> TogetherSession {
        guard var session = sessions[id] else { throw notFound() }
        guard session.hostUserID == me.id else { throw APIError.httpError(403, "only the host can do that") }
        session.status = "active"
        session.phase = "work"
        session.stepIndex = 0
        session.version += 1
        sessions[id] = session
        return viewed(session)
    }

    func leave(_ id: UUID) async throws {
        guard var session = sessions[id],
              let i = session.participants.firstIndex(where: { $0.id == me.id }) else { throw notFound() }
        session.participants[i].status = "left"
        session.version += 1
        sessions[id] = session
    }

    func invites() async throws -> [TogetherInvite] {
        sessions.values
            .filter { $0.isLive && $0.participants.contains { $0.id == me.id && $0.status == "invited" } }
            .compactMap { session in
                guard let host = session.participants.first(where: \.isHost) else { return nil }
                return TogetherInvite(sessionID: session.id, code: session.code, status: session.status,
                                      workoutName: session.workoutName, host: host.user,
                                      participantCount: session.joined.count)
            }
    }

    func workoutDetail(id: String) async throws -> WorkoutDetail {
        if let detail = WorkoutShareUITestStub.shared.detail(id: id) { return detail }
        guard let base = WorkoutShareUITestStub.shared.detail(id: id.replacingOccurrences(of: "-together-copy", with: "")) else {
            throw notFound()
        }
        return base
    }
}

// MARK: - The shared clock (#2676)

/// The clock for UI tests: the server's clock is the phone's (offset zero).
/// Logging a set marks the user logged; the partner logs at the next read,
/// when the rest starts, ending at the step's rest from then. A rest that
/// has run out moves on at the next read. The host's controls and ±15 s work
/// as the API's do. The stream always fails, so the client polls.
extension TogetherUITestStub: TogetherLiveSource {
    static func stamp(_ date: Date) -> String {
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return formatter.string(from: date)
    }

    func events(_ id: UUID) -> AsyncThrowingStream<TogetherEventParser.Event, Error> {
        AsyncThrowingStream { $0.finish(throwing: APIError.httpError(503, "no stream in UI tests")) }
    }

    private func restSeconds(_ session: TogetherSession) -> Int {
        steps[session.id].flatMap { $0.indices.contains(session.stepIndex) ? $0[session.stepIndex].restSeconds : nil } ?? 90
    }

    private func setLogged(_ session: inout TogetherSession, _ userID: UUID, _ logged: Bool) {
        if let i = session.participants.firstIndex(where: { $0.id == userID }) {
            session.participants[i].loggedStep = logged
        }
    }

    private func startRest(_ session: inout TogetherSession, at date: Date) {
        let rest = restSeconds(session)
        session.phase = "rest"
        session.phaseEndsAt = Self.stamp(date.addingTimeInterval(TimeInterval(rest)))
        session.phaseTotalSeconds = rest
    }

    private func nextStep(_ session: inout TogetherSession) {
        let count = steps[session.id]?.count ?? 1
        session.pausedAt = nil
        session.pausedRemainingSeconds = nil
        session.phaseEndsAt = nil
        session.phaseTotalSeconds = nil
        for i in session.participants.indices { session.participants[i].loggedStep = false }
        if session.stepIndex + 1 >= count {
            session.status = "finished"
            return
        }
        session.stepIndex += 1
        session.phase = "work"
    }

    /// What a read applies: the partner's set, and a rest that has run out.
    private func settleClock(_ session: inout TogetherSession) {
        guard session.status == "active", session.pausedAt == nil else { return }
        let before = session
        if session.phase == "work", ProcessInfo.processInfo.arguments.contains(Self.partnerFirstArgument),
           !session.participants.contains(where: { $0.id == me.id && $0.loggedStep == true }) {
            for p in session.joined where p.id != me.id && p.loggedStep != true {
                setLogged(&session, p.id, true)
                appendEvent(&session, p.id, TogetherSetBody(
                    stepIndex: session.stepIndex, exerciseName: "Bench Press", weight: 185, weightUnit: "lb",
                    reps: 8, isPR: false, skipped: false))
            }
        } else if session.phase == "work", session.participants.contains(where: { $0.id == me.id && $0.loggedStep == true }) {
            for p in session.joined where p.id != me.id {
                setLogged(&session, p.id, true)
                appendEvent(&session, p.id, TogetherSetBody(
                    stepIndex: session.stepIndex, exerciseName: "Bench Press", weight: 185, weightUnit: "lb",
                    reps: 8, isPR: false, skipped: false))
            }
            startRest(&session, at: Date())
        } else if session.phase == "rest", let end = session.phaseEndsAt.flatMap(ServerDate.parse), end <= Date() {
            nextStep(&session)
        }
        if session != before {
            session.version += 1
            sessions[session.id] = session
        }
    }

    func logSet(_ id: UUID, _ set: TogetherSetBody) async throws -> TogetherSession {
        guard var session = sessions[id], session.status == "active" else { throw APIError.conflict("the session is not running") }
        setLogged(&session, me.id, true)
        appendEvent(&session, me.id, set)
        if session.joined.allSatisfy({ $0.loggedStep == true }) { startRest(&session, at: Date()) }
        session.version += 1
        sessions[id] = session
        return viewed(session)
    }

    func control(_ id: UUID, _ control: TogetherControl) async throws -> TogetherSession {
        guard var session = sessions[id], session.status == "active" else { throw APIError.conflict("the session is not running") }
        guard session.hostUserID == me.id else { throw APIError.httpError(403, "only the host can do that") }
        let now = Date()
        switch control {
        case .advance:
            if session.phase == "work" { startRest(&session, at: now) } else { nextStep(&session) }
        case .skip:
            nextStep(&session)
        case .pause:
            guard session.pausedAt == nil else { break }
            session.pausedAt = Self.stamp(now)
            if let end = session.phaseEndsAt.flatMap(ServerDate.parse) {
                session.pausedRemainingSeconds = TogetherClock.remaining(until: end, now: now)
                session.phaseEndsAt = nil
            }
        case .resume:
            guard session.pausedAt != nil else { break }
            if let left = session.pausedRemainingSeconds {
                session.phaseEndsAt = Self.stamp(now.addingTimeInterval(TimeInterval(left)))
            }
            session.pausedAt = nil
            session.pausedRemainingSeconds = nil
        }
        session.version += 1
        sessions[id] = session
        return viewed(session)
    }

    /// The newest set events first, twenty at most, as the API keeps them.
    private func appendEvent(_ session: inout TogetherSession, _ userID: UUID, _ set: TogetherSetBody) {
        let event = TogetherSetEvent(
            id: UUID(), userID: userID, stepIndex: set.stepIndex, exerciseName: set.exerciseName, weight: set.weight,
            weightUnit: set.weightUnit, reps: set.reps, isPR: set.isPR, skipped: set.skipped,
            createdAt: Self.stamp(Date()), bumpedBy: [])
        session.recentSets = Array(([event] + (session.recentSets ?? [])).prefix(20))
    }

    func bump(_ id: UUID, setID: UUID) async throws -> TogetherSession {
        guard var session = sessions[id], var events = session.recentSets,
              let i = events.firstIndex(where: { $0.id == setID }) else { throw notFound() }
        guard events[i].userID != me.id else { throw APIError.httpError(400, "you cannot fist-bump your own set") }
        if !events[i].bumpedBy.contains(me.id) {
            events[i].bumpedBy.append(me.id)
            session.recentSets = events
            session.version += 1
            sessions[id] = session
        }
        return viewed(session)
    }

    func adjustRest(_ id: UUID, by delta: Int) async throws -> TogetherSession {
        guard var session = sessions[id], session.status == "active", session.phase == "rest",
              let end = session.phaseEndsAt.flatMap(ServerDate.parse) else {
            throw APIError.conflict("the session is not at a point where that can happen")
        }
        session.phaseEndsAt = Self.stamp(max(Date(), end.addingTimeInterval(TimeInterval(delta))))
        session.phaseTotalSeconds = max(0, (session.phaseTotalSeconds ?? 0) + delta)
        session.version += 1
        sessions[id] = session
        return viewed(session)
    }
}

// MARK: - Finishing together (#2678)

extension TogetherUITestStub {
    /// The finish screen's group summary: the signed-in user and Pat Pro,
    /// both with a saved log, Pat with one record.
    func summary(_ id: UUID) async throws -> TogetherSummary {
        let pat = SocialUITestStub.personas[1]
        return TogetherSummary(sessionID: id, workoutName: "Pat's Push Day", status: "finished", participants: [
            TogetherSummaryEntry(user: me, status: "finished", workoutLogID: FeedUITestStub.finishLogID,
                                 durationSeconds: 3000, setCount: 12, volumeLb: 8000, volumeKg: 3628.7, prCount: 0),
            TogetherSummaryEntry(user: PostAuthor(id: pat.id, handle: pat.handle, displayName: pat.displayName,
                                                  avatarUpdatedAt: "2026-01-01T00:00:00Z"),
                                 status: "finished", workoutLogID: "00000000-0000-0000-0000-0000000000e8",
                                 durationSeconds: 3120, setCount: 14, volumeLb: 9450, volumeKg: 4286.5, prCount: 1),
        ])
    }
}
