import Foundation
import AuthKit

/// Crash reports waiting to reach the API (ADR 048), on the same pattern as
/// `BugReportQueue`. MetricKit delivers a diagnostic once, at launch, perhaps
/// offline or before sign-in, so each report is saved here before it is sent
/// and keeps its id across retries. Nothing is sent without a session: a
/// report made before sign-in waits for whoever signs in next.
@MainActor
final class CrashReportQueue {
    enum Outcome: Equatable {
        /// The API has the report.
        case sent
        /// It couldn't be sent yet; it stays queued and is retried later.
        case queued
        /// The user has sent the day's limit; the report is dropped.
        case limitReached
        /// The API refused the report outright; retrying can't help.
        case rejected
    }

    /// The API's own daily limit, so a queue can never hold more than a day's
    /// worth of reports.
    static let maxPending = 25
    /// The API deletes reports after 30 days, so an older one isn't worth
    /// sending.
    static let maxAge: TimeInterval = 30 * 24 * 60 * 60

    static let shared = CrashReportQueue(
        fileURL: defaultFileURL, isSignedIn: { AuthManager.shared.currentJWT != nil }
    ) { report in
        try await APIClient.shared.submitCrashReport(id: report.id, json: report.requestBody())
    }

    private static var defaultFileURL: URL? {
        FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first?
            .appendingPathComponent("crash-report-queue.json")
    }

    private let fileURL: URL?
    private let isSignedIn: () -> Bool
    private let send: (CrashReport) async throws -> Void
    private var inFlight: Set<UUID> = []
    private(set) var pending: [CrashReport] = []
    /// The account whose expired session left these reports here. Until that
    /// account signs back in, nothing is sent (#3106).
    private(set) var heldFor: UUID?

    init(
        fileURL: URL?, now: Date = Date(), isSignedIn: @escaping () -> Bool,
        send: @escaping (CrashReport) async throws -> Void
    ) {
        self.fileURL = fileURL
        self.isSignedIn = isSignedIn
        self.send = send
        if let fileURL, let held = try? String(contentsOf: Self.heldForURL(fileURL), encoding: .utf8) {
            heldFor = UUID(uuidString: held)
        }
        if let fileURL, let data = try? Data(contentsOf: fileURL),
           let reports = try? CrashReport.decoder.decode([CrashReport].self, from: data) {
            pending = reports.filter { now.timeIntervalSince($0.createdAt) <= Self.maxAge }
            if pending.count != reports.count { persist() }
        }
    }

    /// Queues `report` and tries to send it straight away.
    func submit(_ report: CrashReport) async -> Outcome {
        pending.append(report)
        if pending.count > Self.maxPending {
            pending.removeFirst(pending.count - Self.maxPending)
        }
        persist()
        return await deliver(report)
    }

    /// Sends every queued report, oldest first, stopping at the first that
    /// still can't get through. Call on launch and whenever the app becomes
    /// active.
    func retryPending() async {
        for report in pending {
            if await deliver(report) == .queued { return }
        }
    }

    /// Forgets every queued report — on sign-out, so one account's crashes are
    /// never sent as another's.
    func removeAll() {
        pending = []
        heldFor = nil
        persist()
    }

    /// Keeps the queue for `userID` when its session expires: the reports a
    /// 401 kept are waiting for this account to sign back in.
    func hold(for userID: UUID) {
        guard !pending.isEmpty else { removeAll(); return }
        heldFor = userID
        persist()
    }

    /// Called once a signed-in account is known. The account the queue was
    /// held for gets its reports back; any other account never sends them.
    func claim(by userID: UUID) {
        guard let heldFor else { return }
        if heldFor == userID {
            self.heldFor = nil
            persist()
        } else {
            removeAll()
        }
    }

    private func deliver(_ report: CrashReport) async -> Outcome {
        guard isSignedIn(), heldFor == nil, !inFlight.contains(report.id) else { return .queued }
        inFlight.insert(report.id)
        defer { inFlight.remove(report.id) }

        let outcome: Outcome
        do {
            try await send(report)
            outcome = .sent
        } catch APIError.httpError(let status, _) {
            outcome = Self.outcome(forStatus: status)
        } catch APIError.conflict {
            outcome = .rejected
        } catch {
            outcome = .queued
        }
        if outcome != .queued {
            pending.removeAll { $0.id == report.id }
            persist()
        }
        return outcome
    }

    /// As `BugReportQueue.outcome(forStatus:)`, except that 404 keeps the
    /// report: a 1.1.0 build can reach a production API that doesn't have the
    /// endpoint yet, and should hold its reports until it does.
    nonisolated static func outcome(forStatus status: Int) -> Outcome {
        switch status {
        case 429: return .limitReached
        case 401, 403, 404: return .queued
        case 400..<500: return .rejected
        default: return .queued
        }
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
                try CrashReport.encoder.encode(pending).write(
                    to: fileURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            }
        } catch {
            // The report is still queued in memory for this launch.
        }
    }
}
