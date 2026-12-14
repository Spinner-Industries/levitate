import XCTest
import AuthKit
@testable import Levitate

@MainActor
final class CrashReportQueueTests: XCTestCase {
    private let directory = FileManager.default.temporaryDirectory
        .appendingPathComponent("crash-report-queue-\(UUID().uuidString)")
    /// What the fake API does with each send, in order; the last repeats.
    private var responses: [Error?] = [nil]
    private var sent: [UUID] = []
    private var signedIn = true

    private func makeQueue(now: Date = Date()) -> CrashReportQueue {
        addTeardownBlock { [directory] in try? FileManager.default.removeItem(at: directory) }
        return CrashReportQueue(
            fileURL: directory.appendingPathComponent("queue.json"), now: now,
            isSignedIn: { [unowned self] in self.signedIn }
        ) { [unowned self] report in
            self.sent.append(report.id)
            let response = self.responses.count > 1 ? self.responses.removeFirst() : self.responses[0]
            if let response { throw response }
        }
    }

    private func report(now: Date = Date()) -> CrashReport {
        CrashReport.make(kind: .crash, payload: Data(CrashReportFixtures.crashDiagnostic.utf8), occurredAt: now, now: now)!
    }

    func testSentReportLeavesTheQueue() async {
        let queue = makeQueue()
        let made = report()
        let outcome = await queue.submit(made)
        XCTAssertEqual(outcome, .sent)
        XCTAssertEqual(sent, [made.id])
        XCTAssertTrue(queue.pending.isEmpty)
        XCTAssertTrue(makeQueue().pending.isEmpty, "nothing left on disk")
    }

    func testOfflineReportIsKeptAcrossARelaunch() async {
        responses = [URLError(.notConnectedToInternet)]
        let queue = makeQueue()
        let made = report()
        let outcome = await queue.submit(made)
        XCTAssertEqual(outcome, .queued)
        XCTAssertEqual(makeQueue().pending, [made])
    }

    func testRetrySendsTheSameIDSoTheAPIStoresItOnce() async {
        responses = [URLError(.timedOut), nil]
        let queue = makeQueue()
        let made = report()
        _ = await queue.submit(made)
        await queue.retryPending()
        XCTAssertEqual(sent, [made.id, made.id])
        XCTAssertTrue(queue.pending.isEmpty)
    }

    func testReportsWaitUntilSomeoneSignsIn() async {
        signedIn = false
        let queue = makeQueue()
        let made = report()
        let outcome = await queue.submit(made)
        XCTAssertEqual(outcome, .queued)
        await queue.retryPending()
        XCTAssertTrue(sent.isEmpty, "nothing is sent without a session")
        XCTAssertEqual(makeQueue().pending.map(\.id), [made.id], "saved before any send")

        signedIn = true
        await queue.retryPending()
        XCTAssertEqual(sent, [made.id])
        XCTAssertTrue(queue.pending.isEmpty)
    }

    func testQueueHoldsAtMostADaysReports() async {
        responses = [URLError(.notConnectedToInternet)]
        let queue = makeQueue()
        var reports: [CrashReport] = []
        for _ in 0..<(CrashReportQueue.maxPending + 3) {
            let made = report()
            reports.append(made)
            _ = await queue.submit(made)
        }
        XCTAssertEqual(CrashReportQueue.maxPending, 25)
        XCTAssertEqual(queue.pending.map(\.id), reports.suffix(CrashReportQueue.maxPending).map(\.id), "oldest dropped first")
    }

    func testReportsOlderThanThirtyDaysAreDroppedAtLoad() async {
        signedIn = false
        let now = Date()
        let queue = makeQueue(now: now)
        let stale = report(now: now.addingTimeInterval(-31 * 86_400))
        let fresh = report(now: now.addingTimeInterval(-29 * 86_400))
        _ = await queue.submit(stale)
        _ = await queue.submit(fresh)
        XCTAssertEqual(queue.pending.map(\.id), [stale.id, fresh.id])

        XCTAssertEqual(makeQueue(now: now).pending.map(\.id), [fresh.id])
    }

    func testRemoveAllForgetsQueuedReports() async {
        signedIn = false
        let queue = makeQueue()
        _ = await queue.submit(report())
        queue.removeAll()
        XCTAssertTrue(queue.pending.isEmpty)
        XCTAssertTrue(makeQueue().pending.isEmpty)
    }

    func testDailyLimitDropsTheReport() async {
        responses = [APIError.httpError(429, "crash report limit reached; try again tomorrow")]
        let queue = makeQueue()
        let outcome = await queue.submit(report())
        XCTAssertEqual(outcome, .limitReached)
        XCTAssertTrue(queue.pending.isEmpty)
    }

    func testRefusedReportIsDropped() async {
        for error: Error in [APIError.httpError(400, "invalid crash report"), APIError.httpError(413, ""), APIError.conflict("")] {
            responses = [error]
            let queue = makeQueue()
            let outcome = await queue.submit(report())
            XCTAssertEqual(outcome, .rejected, "\(error)")
            XCTAssertTrue(queue.pending.isEmpty, "\(error)")
        }
    }

    func testServerAuthAndMissingEndpointErrorsKeepTheReport() async {
        for status in [500, 503, 401, 403, 404] {
            responses = [APIError.httpError(status, "")]
            let queue = makeQueue()
            queue.removeAll()
            let outcome = await queue.submit(report())
            XCTAssertEqual(outcome, .queued, "status \(status)")
            XCTAssertEqual(queue.pending.count, 1, "status \(status)")
        }
    }

    func testOutcomeForStatus() {
        XCTAssertEqual(CrashReportQueue.outcome(forStatus: 429), .limitReached)
        XCTAssertEqual(CrashReportQueue.outcome(forStatus: 413), .rejected)
        XCTAssertEqual(CrashReportQueue.outcome(forStatus: 400), .rejected)
        XCTAssertEqual(CrashReportQueue.outcome(forStatus: 404), .queued, "a 1.1.0 build waits for the endpoint")
        XCTAssertEqual(CrashReportQueue.outcome(forStatus: 401), .queued)
        XCTAssertEqual(CrashReportQueue.outcome(forStatus: 403), .queued)
        XCTAssertEqual(CrashReportQueue.outcome(forStatus: 502), .queued)
    }

    func testReportHeldThroughAnExpiredSessionIsSentWhenTheSameAccountSignsBackIn() async {
        responses = [APIError.httpError(401, "Unauthorized")]
        let queue = makeQueue()
        let made = report()
        let account = UUID()
        _ = await queue.submit(made)
        queue.hold(for: account)
        sent = []

        let relaunched = makeQueue()
        XCTAssertEqual(relaunched.heldFor, account, "the hold survives a relaunch")
        XCTAssertEqual(relaunched.pending.map(\.id), [made.id])
        responses = [nil]
        await relaunched.retryPending()
        XCTAssertTrue(sent.isEmpty, "nothing is sent while held")

        relaunched.claim(by: account)
        XCTAssertNil(relaunched.heldFor)
        await relaunched.retryPending()
        XCTAssertEqual(sent, [made.id])
        XCTAssertTrue(relaunched.pending.isEmpty)
    }

    func testReportHeldForOneAccountIsNeverSentAsAnother() async {
        responses = [APIError.httpError(401, "Unauthorized")]
        let queue = makeQueue()
        _ = await queue.submit(report())
        queue.hold(for: UUID())
        sent = []

        responses = [nil]
        queue.claim(by: UUID())
        await queue.retryPending()
        XCTAssertTrue(sent.isEmpty)
        XCTAssertTrue(queue.pending.isEmpty)
        XCTAssertNil(makeQueue().heldFor)
    }
}
