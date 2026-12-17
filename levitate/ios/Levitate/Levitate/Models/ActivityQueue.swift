import Foundation
import AuthKit

/// The last list of activities the API sent, kept on disk so history still
/// shows them offline. It belongs to one account and is cleared whenever the
/// token in use changes.
@MainActor
final class ActivityCache {
    static let shared = ActivityCache(fileURL: FileManager.default
        .urls(for: .applicationSupportDirectory, in: .userDomainMask).first?
        .appendingPathComponent("activity-cache.json"))

    private let fileURL: URL?

    init(fileURL: URL?) {
        self.fileURL = fileURL
    }

    func load() -> [Activity]? {
        guard let fileURL, let data = try? Data(contentsOf: fileURL) else { return nil }
        return try? JSONDecoder().decode([Activity].self, from: data)
    }

    func save(_ activities: [Activity]) {
        guard let fileURL else { return }
        try? FileManager.default.createDirectory(at: fileURL.deletingLastPathComponent(), withIntermediateDirectories: true)
        try? JSONEncoder().encode(activities).write(
            to: fileURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
    }

    func removeAll() {
        guard let fileURL else { return }
        try? FileManager.default.removeItem(at: fileURL)
    }
}

/// Manual activities made offline, waiting to reach the API. An activity is
/// saved here before it is sent, so going offline or quitting the app never
/// loses it; it leaves the queue once the API has it, and `inFlight` keeps a
/// send that is suspended in `await` from being started twice. Each send
/// carries the draft's id as `client_id`, so a retry after a reply was lost
/// gets back the activity the API already made rather than a second one. As
/// with `BugReportQueue`, an expired session holds the queue for its account.
@MainActor
final class ActivityQueue {
    enum Outcome: Equatable {
        /// The API has it.
        case sent(UUID)
        /// It couldn't be sent yet; it stays queued and is retried later.
        case queued
        /// The API refused it, with why; retrying can't help, so it is dropped.
        case rejected(String)
    }

    static let maxPending = 50

    static let shared = ActivityQueue(fileURL: FileManager.default
        .urls(for: .applicationSupportDirectory, in: .userDomainMask).first?
        .appendingPathComponent("activity-queue.json")) { draft in
        try await APIClient.shared.createActivity(draft)
    }

    private let fileURL: URL?
    private let send: (ActivityDraft) async throws -> Activity
    private var inFlight: Set<UUID> = []
    private(set) var pending: [ActivityDraft] = []
    /// The account whose expired session left these activities here. Until
    /// that account signs back in, nothing is sent.
    private(set) var heldFor: UUID?

    init(fileURL: URL?, send: @escaping (ActivityDraft) async throws -> Activity) {
        self.fileURL = fileURL
        self.send = send
        if let fileURL, let held = try? String(contentsOf: Self.heldForURL(fileURL), encoding: .utf8) {
            heldFor = UUID(uuidString: held)
        }
        if let fileURL, let data = try? Data(contentsOf: fileURL),
           let stored = try? JSONDecoder().decode([ActivityDraft.Stored].self, from: data) {
            pending = stored.map(ActivityDraft.init)
        }
    }

    /// Queues `draft` and tries to send it straight away.
    func submit(_ draft: ActivityDraft) async -> Outcome {
        pending.append(draft)
        if pending.count > Self.maxPending {
            pending.removeFirst(pending.count - Self.maxPending)
        }
        persist()
        return await deliver(draft)
    }

    /// Sends every queued activity, oldest first, stopping at the first that
    /// still can't get through. Call on launch, on activation and when
    /// history loads.
    func retryPending() async {
        for draft in pending {
            if await deliver(draft) == .queued { return }
        }
    }

    /// Forgets every queued activity — on sign-out, so one account's are never
    /// sent as another's.
    func removeAll() {
        pending = []
        heldFor = nil
        persist()
    }

    func hold(for userID: UUID) {
        guard !pending.isEmpty else { removeAll(); return }
        heldFor = userID
        persist()
    }

    func claim(by userID: UUID) {
        guard let heldFor else { return }
        if heldFor == userID {
            self.heldFor = nil
            persist()
        } else {
            removeAll()
        }
    }

    private func deliver(_ draft: ActivityDraft) async -> Outcome {
        guard heldFor == nil, !inFlight.contains(draft.id), pending.contains(where: { $0.id == draft.id }) else {
            return .queued
        }
        inFlight.insert(draft.id)
        defer { inFlight.remove(draft.id) }

        let outcome: Outcome
        do {
            _ = try await send(draft)
            outcome = .sent(draft.id)
        } catch APIError.httpError(let status, let message) where (400..<500).contains(status) && status != 401 && status != 403 {
            outcome = .rejected(message)
        } catch {
            outcome = .queued
        }
        if outcome != .queued {
            pending.removeAll { $0.id == draft.id }
            persist()
        }
        return outcome
    }

    private static func heldForURL(_ fileURL: URL) -> URL {
        fileURL.appendingPathExtension("held-for")
    }

    private func persist() {
        guard let fileURL else { return }
        do {
            try FileManager.default.createDirectory(at: fileURL.deletingLastPathComponent(),
                                                    withIntermediateDirectories: true)
            if let heldFor {
                try Data(heldFor.uuidString.utf8).write(to: Self.heldForURL(fileURL), options: .atomic)
            } else {
                try? FileManager.default.removeItem(at: Self.heldForURL(fileURL))
            }
            if pending.isEmpty {
                try? FileManager.default.removeItem(at: fileURL)
            } else {
                try JSONEncoder().encode(pending.map(\.stored)).write(
                    to: fileURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            }
        } catch {
            // The activity is still queued in memory for this launch.
        }
    }
}
