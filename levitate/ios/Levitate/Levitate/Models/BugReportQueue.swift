import Foundation
import AuthKit

/// Bug reports waiting to reach the API. A report is saved here before it is
/// sent, so going offline or quitting the app never loses it, and it keeps
/// its id across retries, so the API's idempotent PUT never stores it twice.
///
/// Launch, activation and the sheet can all reach it at once, so it lives on
/// the main actor: `pending` and `inFlight` change only there, and `inFlight`
/// keeps a send that is suspended in `await` from being started twice.
@MainActor
final class BugReportQueue {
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
    static let maxPending = 10

    static let shared = BugReportQueue(fileURL: defaultFileURL) { report in
        try await APIClient.shared.submitBugReport(id: report.id, json: BugReport.encoder.encode(report))
    }

    private static var defaultFileURL: URL? {
        FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first?
            .appendingPathComponent("bug-report-queue.json")
    }

    private let fileURL: URL?
    private let send: (BugReport) async throws -> Void
    private var inFlight: Set<UUID> = []
    private(set) var pending: [BugReport] = []
    /// The account whose expired session left these reports here. Until that
    /// account signs back in, nothing is sent (#3106).
    private(set) var heldFor: UUID?

    init(fileURL: URL?, send: @escaping (BugReport) async throws -> Void) {
        self.fileURL = fileURL
        self.send = send
        if let fileURL, let held = try? String(contentsOf: Self.heldForURL(fileURL), encoding: .utf8) {
            heldFor = UUID(uuidString: held)
        }
        if let fileURL, let data = try? Data(contentsOf: fileURL),
           let reports = try? BugReport.decoder.decode([BugReport].self, from: data) {
            pending = reports
        }
    }

    /// Queues `report` and tries to send it straight away.
    func submit(_ report: BugReport) async -> Outcome {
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

    /// Forgets every queued report — on sign-out, so one account's reports are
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

    private func deliver(_ report: BugReport) async -> Outcome {
        guard heldFor == nil, !inFlight.contains(report.id) else { return .queued }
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

    /// 429 is the daily limit. Other client errors mean the API will never take
    /// this report — except 401 and 403, which a fresh sign-in can fix: a 401
    /// signs the account out with its queue held for it (`hold(for:)`).
    nonisolated static func outcome(forStatus status: Int) -> Outcome {
        switch status {
        case 429: return .limitReached
        case 401, 403: return .queued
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
                try BugReport.encoder.encode(pending).write(
                    to: fileURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            }
        } catch {
            // The report is still queued in memory for this launch.
        }
    }
}
