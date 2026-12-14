import AuthKit
import Foundation
import Observation

/// What App Leads hands a session it follows (#2676): which session, who the
/// user is, and the state the lobby last saw, if any.
struct TogetherLaunch: Equatable {
    var sessionID: UUID
    var ownID: UUID?
    var initial: TogetherSession?
}

/// Follows a together session for App Leads (ADR 063, #2676): its state
/// document over Server-Sent Events, reconnecting with backoff, and from
/// `GET /together/{id}` every two seconds while the stream is down. It keeps
/// the clock offset from each document's `server_now`, drops any document
/// whose version is not newer than the one it has, and reports the
/// connection lost once neither the stream nor polling has answered for 20
/// seconds. The controls post to the session and apply what it answers.
@MainActor
@Observable
final class TogetherSessionClient {
    /// No contact for this long and the phone trains solo.
    static let dropAfter: TimeInterval = 20
    static let pollInterval: Duration = .seconds(2)
    static let maxBackoff: Duration = .seconds(16)

    private(set) var session: TogetherSession?
    /// Server time minus phone time.
    private(set) var offset: TimeInterval = 0
    private(set) var isConnected = true
    /// Why the last control or set didn't reach the session.
    private(set) var failure: String?

    let sessionID: UUID
    let ownID: UUID?
    private let source: TogetherLiveSource
    private let now: () -> Date
    @ObservationIgnored private var lastContact: Date

    init(_ launch: TogetherLaunch, source: TogetherLiveSource = TogetherLiveSources.current, now: @escaping () -> Date = { Date() }) {
        sessionID = launch.sessionID
        ownID = launch.ownID
        self.source = source
        self.now = now
        lastContact = now()
        if let initial = launch.initial { apply(initial) }
    }

    var isHost: Bool { ownID != nil && session?.hostUserID == ownID }

    var phase: TogetherPhase { session.map { TogetherPhase.of($0, offset: offset) } ?? .lobby }

    /// Whether the user has logged the session's current step.
    var hasLoggedStep: Bool {
        session?.participants.first { $0.id == ownID }?.loggedStep ?? false
    }

    /// Takes `doc` if it is newer than what the client has; answers whether
    /// it did. Any answer counts as contact.
    @discardableResult
    func apply(_ doc: TogetherSession, receivedAt: Date? = nil) -> Bool {
        let at = receivedAt ?? now()
        contact(at: at)
        if let session, doc.version <= session.version { return false }
        session = doc
        if let serverNow = doc.serverNow.flatMap(ServerDate.parse) {
            offset = TogetherClock.offset(serverNow: serverNow, receivedAt: at)
        }
        return true
    }

    func contact(at date: Date) {
        lastContact = date
        isConnected = true
    }

    /// Marks the connection lost once there has been no contact for 20 seconds.
    func checkConnection() {
        if now().timeIntervalSince(lastContact) >= Self.dropAfter { isConnected = false }
    }

    /// Follows the session until cancelled.
    func run() async {
        await withTaskGroup(of: Void.self) { group in
            group.addTask { await self.follow() }
            group.addTask { await self.watchConnection() }
        }
    }

    private func follow() async {
        var backoff: Duration = .seconds(1)
        while !Task.isCancelled {
            do {
                for try await event in source.events(sessionID) {
                    switch event {
                    case .state(let data):
                        if let doc = try? JSONDecoder().decode(TogetherSession.self, from: data) { apply(doc) }
                    case .heartbeat:
                        contact(at: now())
                    }
                    backoff = .seconds(1)
                }
            } catch {}
            // The stream is down: poll until it is time to try it again.
            let retryAt = ContinuousClock.now + backoff
            while !Task.isCancelled, ContinuousClock.now < retryAt {
                await poll()
                try? await Task.sleep(for: Self.pollInterval)
            }
            backoff = min(backoff * 2, Self.maxBackoff)
        }
    }

    private func watchConnection() async {
        while !Task.isCancelled {
            try? await Task.sleep(for: .seconds(1))
            checkConnection()
        }
    }

    func poll() async {
        if let doc = try? await source.session(sessionID) { apply(doc) }
    }

    // MARK: - Controls

    func logSet(_ set: TogetherSetBody) async {
        await send { try await self.source.logSet(self.sessionID, set) }
    }

    func control(_ control: TogetherControl) async {
        await send { try await self.source.control(self.sessionID, control) }
    }

    func adjustRest(by delta: Int) async {
        await send { try await self.source.adjustRest(self.sessionID, by: delta) }
    }

    func bump(_ setID: UUID) async {
        await send { try await self.source.bump(self.sessionID, setID: setID) }
    }

    /// Best effort: the phone trains solo either way.
    func leave() async {
        try? await source.leave(sessionID)
    }

    private func send(_ request: () async throws -> TogetherSession) async {
        failure = nil
        do {
            apply(try await request())
        } catch {
            failure = TogetherRules.failureMessage(for: error)
        }
    }
}
