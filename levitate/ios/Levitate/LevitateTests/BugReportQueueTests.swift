import XCTest
import AuthKit
@testable import Levitate

@MainActor
final class BugReportQueueTests: XCTestCase {
    private let directory = FileManager.default.temporaryDirectory
        .appendingPathComponent("bug-report-queue-\(UUID().uuidString)")
    /// What the fake API does with each send, in order; the last repeats.
    private var responses: [Error?] = [nil]
    private var sent: [UUID] = []

    private func makeQueue() -> BugReportQueue {
        addTeardownBlock { [directory] in try? FileManager.default.removeItem(at: directory) }
        return BugReportQueue(fileURL: directory.appendingPathComponent("queue.json")) { [unowned self] report in
            self.sent.append(report.id)
            let response = self.responses.count > 1 ? self.responses.removeFirst() : self.responses[0]
            if let response { throw response }
        }
    }

    private func report(_ text: String = "The rest timer froze.") -> BugReport {
        BugReport.make(description: text, screenshot: Data([0xFF, 0xD8, 0xFF]), log: [], screen: "Home")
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
        XCTAssertEqual(queue.pending.map(\.id), [made.id])

        let relaunched = makeQueue()
        XCTAssertEqual(relaunched.pending, [made])
    }

    func testOfflineReportKeepsKindAndExpectedAcrossARelaunch() async {
        responses = [URLError(.notConnectedToInternet)]
        let queue = makeQueue()
        let bug = BugReport.make(kind: .bug, description: "The rest timer froze.", expected: "It keeps counting.",
                                 screenshot: nil, log: [], screen: "Home")
        let idea = BugReport.make(kind: .idea, description: "Let me reorder exercises.", screenshot: nil,
                                  log: [], screen: "Home")
        _ = await queue.submit(bug)
        _ = await queue.submit(idea)

        let relaunched = makeQueue()
        XCTAssertEqual(relaunched.pending.map(\.kind), [.bug, .idea])
        XCTAssertEqual(relaunched.pending.map(\.expected), ["It keeps counting.", nil])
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

    func testRetryStopsAtTheFirstReportThatStillFails() async {
        responses = [URLError(.notConnectedToInternet)]
        let queue = makeQueue()
        let first = report("First report text."), second = report("Second report text.")
        _ = await queue.submit(first)
        _ = await queue.submit(second)
        sent = []

        await queue.retryPending()
        XCTAssertEqual(sent, [first.id], "offline: no point trying the rest")
        XCTAssertEqual(queue.pending.map(\.id), [first.id, second.id], "order is kept")

        responses = [nil]
        await queue.retryPending()
        XCTAssertTrue(queue.pending.isEmpty)
    }

    func testDailyLimitDropsTheReport() async {
        responses = [APIError.httpError(429, "bug report limit reached; try again tomorrow")]
        let queue = makeQueue()
        let outcome = await queue.submit(report())
        XCTAssertEqual(outcome, .limitReached)
        XCTAssertTrue(queue.pending.isEmpty)
    }

    func testRefusedReportIsDropped() async {
        responses = [APIError.httpError(400, "invalid bug report")]
        let queue = makeQueue()
        let outcome = await queue.submit(report())
        XCTAssertEqual(outcome, .rejected)
        XCTAssertTrue(queue.pending.isEmpty)
    }

    func testServerAndAuthErrorsKeepTheReport() async {
        for status in [500, 503, 401, 403] {
            responses = [APIError.httpError(status, "")]
            let queue = makeQueue()
            queue.removeAll()
            let outcome = await queue.submit(report())
            XCTAssertEqual(outcome, .queued, "status \(status)")
            XCTAssertEqual(queue.pending.count, 1, "status \(status)")
        }
    }

    func testOutcomeForStatus() {
        XCTAssertEqual(BugReportQueue.outcome(forStatus: 429), .limitReached)
        XCTAssertEqual(BugReportQueue.outcome(forStatus: 413), .rejected)
        XCTAssertEqual(BugReportQueue.outcome(forStatus: 409), .rejected)
        XCTAssertEqual(BugReportQueue.outcome(forStatus: 401), .queued)
        XCTAssertEqual(BugReportQueue.outcome(forStatus: 502), .queued)
    }

    func testQueueHoldsAtMostADaysReports() async {
        responses = [URLError(.notConnectedToInternet)]
        let queue = makeQueue()
        var reports: [BugReport] = []
        for i in 0..<(BugReportQueue.maxPending + 2) {
            let made = report("Report number \(i) text")
            reports.append(made)
            _ = await queue.submit(made)
        }
        XCTAssertEqual(queue.pending.map(\.id), reports.suffix(BugReportQueue.maxPending).map(\.id))
    }

    func testRemoveAllForgetsQueuedReports() async {
        responses = [URLError(.notConnectedToInternet)]
        let queue = makeQueue()
        _ = await queue.submit(report())
        queue.removeAll()
        XCTAssertTrue(queue.pending.isEmpty)
        XCTAssertTrue(makeQueue().pending.isEmpty)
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
