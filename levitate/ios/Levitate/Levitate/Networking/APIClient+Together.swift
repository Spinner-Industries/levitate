import AuthKit
import Foundation

// MARK: - Workout together (ADR 063, #2675)

extension APIClient {
    /// `POST /together`: the host opens a lobby running `workoutID` on
    /// `steps`, inviting `invites` (mutual follows). Plus only.
    func createTogether(workoutID: String, steps: [TogetherStep], invites: [UUID]) async throws -> TogetherSession {
        struct Body: Encodable {
            let workoutID: String
            let steps: [TogetherStep]
            let inviteUserIDs: [String]

            enum CodingKeys: String, CodingKey {
                case steps
                case workoutID = "workout_id"
                case inviteUserIDs = "invite_user_ids"
            }
        }
        return try await post("/together", body: Body(
            workoutID: workoutID.lowercased(), steps: steps,
            inviteUserIDs: invites.map { $0.uuidString.lowercased() }))
    }

    func joinTogether(code: String) async throws -> TogetherJoinResult {
        struct Body: Encodable { let code: String }
        return try await post("/together/join", body: Body(code: code))
    }

    func joinTogether(sessionID: UUID) async throws -> TogetherJoinResult {
        try await post("/together/\(sessionID.uuidString.lowercased())/join")
    }

    func fetchTogether(sessionID: UUID) async throws -> TogetherSession {
        try await get("/together/\(sessionID.uuidString.lowercased())")
    }

    /// `POST /together/{id}/invites`: the host invites more friends.
    func inviteToTogether(sessionID: UUID, userIDs: [UUID]) async throws -> TogetherSession {
        struct Body: Encodable {
            let inviteUserIDs: [String]

            enum CodingKeys: String, CodingKey {
                case inviteUserIDs = "invite_user_ids"
            }
        }
        return try await post("/together/\(sessionID.uuidString.lowercased())/invites",
                              body: Body(inviteUserIDs: userIDs.map { $0.uuidString.lowercased() }))
    }

    func startTogether(sessionID: UUID) async throws -> TogetherSession {
        try await post("/together/\(sessionID.uuidString.lowercased())/start")
    }

    func leaveTogether(sessionID: UUID) async throws {
        struct Empty: Encodable {}
        try await post("/together/\(sessionID.uuidString.lowercased())/leave", body: Empty())
    }

    func fetchTogetherInvites() async throws -> [TogetherInvite] {
        try await get("/together/invites")
    }

    /// `GET /together/{id}/summary`: the group's finish screen (#2678).
    func fetchTogetherSummary(sessionID: UUID) async throws -> TogetherSummary {
        try await get("/together/\(sessionID.uuidString.lowercased())/summary")
    }
}

/// What the together lobby, joining and the Home banner read and write, so UI
/// tests can run them against `TogetherUITestStub`.
protocol TogetherSource {
    func create(workoutID: String, steps: [TogetherStep], invites: [UUID]) async throws -> TogetherSession
    func join(_ target: TogetherJoinTarget) async throws -> TogetherJoinResult
    func session(_ id: UUID) async throws -> TogetherSession
    func invite(_ id: UUID, userIDs: [UUID]) async throws -> TogetherSession
    func start(_ id: UUID) async throws -> TogetherSession
    func leave(_ id: UUID) async throws
    func invites() async throws -> [TogetherInvite]
    /// The workout a participant runs, for App Leads.
    func workoutDetail(id: String) async throws -> WorkoutDetail
    /// The group's finish screen.
    func summary(_ id: UUID) async throws -> TogetherSummary
}

struct APITogetherSource: TogetherSource {
    func create(workoutID: String, steps: [TogetherStep], invites: [UUID]) async throws -> TogetherSession {
        try await APIClient.shared.createTogether(workoutID: workoutID, steps: steps, invites: invites)
    }

    func join(_ target: TogetherJoinTarget) async throws -> TogetherJoinResult {
        switch target {
        case .code(let code): try await APIClient.shared.joinTogether(code: code)
        case .session(let id): try await APIClient.shared.joinTogether(sessionID: id)
        }
    }

    func session(_ id: UUID) async throws -> TogetherSession {
        try await APIClient.shared.fetchTogether(sessionID: id)
    }

    func invite(_ id: UUID, userIDs: [UUID]) async throws -> TogetherSession {
        try await APIClient.shared.inviteToTogether(sessionID: id, userIDs: userIDs)
    }

    func start(_ id: UUID) async throws -> TogetherSession {
        try await APIClient.shared.startTogether(sessionID: id)
    }

    func leave(_ id: UUID) async throws {
        try await APIClient.shared.leaveTogether(sessionID: id)
    }

    func invites() async throws -> [TogetherInvite] {
        try await APIClient.shared.fetchTogetherInvites()
    }

    func workoutDetail(id: String) async throws -> WorkoutDetail {
        try await APIClient.shared.fetchWorkoutDetail(id: id)
    }

    func summary(_ id: UUID) async throws -> TogetherSummary {
        try await APIClient.shared.fetchTogetherSummary(sessionID: id)
    }
}

enum TogetherSources {
    /// The API, unless a UI test launched with `--ui-testing-together`.
    static var current: TogetherSource {
        TogetherUITestStub.isEnabled ? TogetherUITestStub.shared : APITogetherSource()
    }
}

// MARK: - The shared clock (#2676)

extension APIClient {
    func postTogetherSet(sessionID: UUID, set: TogetherSetBody) async throws -> TogetherSession {
        try await post("/together/\(sessionID.uuidString.lowercased())/sets", body: set)
    }

    /// `advance` (start the rest now, or end it), `skip-step`, `pause` or
    /// `resume`: the host's controls.
    func togetherControl(sessionID: UUID, _ control: String) async throws -> TogetherSession {
        try await post("/together/\(sessionID.uuidString.lowercased())/\(control)")
    }

    /// `POST /together/{id}/sets/{set_id}/bump`: one fist bump per set.
    func bumpTogetherSet(sessionID: UUID, setID: UUID) async throws -> TogetherSession {
        try await post("/together/\(sessionID.uuidString.lowercased())/sets/\(setID.uuidString.lowercased())/bump")
    }

    func adjustTogetherRest(sessionID: UUID, by delta: Int) async throws -> TogetherSession {
        struct Body: Encodable {
            let deltaSeconds: Int

            enum CodingKeys: String, CodingKey {
                case deltaSeconds = "delta_seconds"
            }
        }
        return try await post("/together/\(sessionID.uuidString.lowercased())/rest-adjust", body: Body(deltaSeconds: delta))
    }
}

/// What App Leads reads and writes while it follows a session, so UI tests
/// can run it against `TogetherUITestStub`.
protocol TogetherLiveSource {
    /// The state document on every change, and heartbeats, until the stream
    /// fails or ends.
    func events(_ id: UUID) -> AsyncThrowingStream<TogetherEventParser.Event, Error>
    func session(_ id: UUID) async throws -> TogetherSession
    func logSet(_ id: UUID, _ set: TogetherSetBody) async throws -> TogetherSession
    func control(_ id: UUID, _ control: TogetherControl) async throws -> TogetherSession
    func adjustRest(_ id: UUID, by delta: Int) async throws -> TogetherSession
    func bump(_ id: UUID, setID: UUID) async throws -> TogetherSession
    func leave(_ id: UUID) async throws
}

/// The host's controls, by their route.
enum TogetherControl: String {
    case advance
    case skip = "skip-step"
    case pause
    case resume
}

struct APITogetherLiveSource: TogetherLiveSource {
    func events(_ id: UUID) -> AsyncThrowingStream<TogetherEventParser.Event, Error> {
        AsyncThrowingStream { continuation in
            let task = Task {
                do {
                    let url = URL(string: AuthKit.config.apiBaseURL + "/together/\(id.uuidString.lowercased())/events")!
                    var request = await APIClient.shared.makeRequest(url: url)
                    request.setValue("text/event-stream", forHTTPHeaderField: "Accept")
                    // The stream stays open for as long as the session lasts.
                    request.timeoutInterval = 3600
                    if let token = await MainActor.run(body: { AuthManager.shared.currentJWT }) {
                        request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
                    }
                    let (bytes, response) = try await URLSession.shared.bytes(for: request)
                    guard (response as? HTTPURLResponse)?.statusCode == 200 else {
                        throw APIError.httpError((response as? HTTPURLResponse)?.statusCode ?? 0, "stream refused")
                    }
                    var parser = TogetherEventParser()
                    // `lines` drops blank lines, which end an event, so the
                    // bytes are split here instead.
                    var line = Data()
                    for try await byte in bytes {
                        if byte == UInt8(ascii: "\n") {
                            if let event = parser.feed(String(decoding: line, as: UTF8.self)) {
                                continuation.yield(event)
                            }
                            line.removeAll(keepingCapacity: true)
                        } else if byte != UInt8(ascii: "\r") {
                            line.append(byte)
                        }
                    }
                    continuation.finish()
                } catch {
                    continuation.finish(throwing: error)
                }
            }
            continuation.onTermination = { _ in task.cancel() }
        }
    }

    func session(_ id: UUID) async throws -> TogetherSession {
        try await APIClient.shared.fetchTogether(sessionID: id)
    }

    func logSet(_ id: UUID, _ set: TogetherSetBody) async throws -> TogetherSession {
        try await APIClient.shared.postTogetherSet(sessionID: id, set: set)
    }

    func control(_ id: UUID, _ control: TogetherControl) async throws -> TogetherSession {
        try await APIClient.shared.togetherControl(sessionID: id, control.rawValue)
    }

    func adjustRest(_ id: UUID, by delta: Int) async throws -> TogetherSession {
        try await APIClient.shared.adjustTogetherRest(sessionID: id, by: delta)
    }

    func bump(_ id: UUID, setID: UUID) async throws -> TogetherSession {
        try await APIClient.shared.bumpTogetherSet(sessionID: id, setID: setID)
    }

    func leave(_ id: UUID) async throws {
        try await APIClient.shared.leaveTogether(sessionID: id)
    }
}

enum TogetherLiveSources {
    /// The API, unless a UI test launched with `--ui-testing-together`.
    static var current: TogetherLiveSource {
        TogetherUITestStub.isEnabled ? TogetherUITestStub.shared : APITogetherLiveSource()
    }
}
