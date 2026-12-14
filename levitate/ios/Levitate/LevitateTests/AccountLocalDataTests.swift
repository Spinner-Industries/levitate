import XCTest
import AuthKit
@testable import Levitate

/// Every change of whose token is in use clears one account's queued reports
/// and unfinished workout, so the next account never sends or resumes them
/// (#3107).
@MainActor
final class AccountLocalDataTests: XCTestCase {
    private let directory = FileManager.default.temporaryDirectory
        .appendingPathComponent("account-local-data-\(UUID().uuidString)")

    override func tearDown() {
        try? FileManager.default.removeItem(at: directory)
        super.tearDown()
    }

    private func bugQueue() -> BugReportQueue {
        BugReportQueue(fileURL: directory.appendingPathComponent("bugs.json")) { _ in
            throw URLError(.notConnectedToInternet)
        }
    }

    private func crashQueue() -> CrashReportQueue {
        CrashReportQueue(fileURL: directory.appendingPathComponent("crashes.json"), isSignedIn: { true }) { _ in
            throw URLError(.notConnectedToInternet)
        }
    }

    func testClearAccountLocalDataEmptiesBothQueuesAndTheDraft() async throws {
        let bugs = bugQueue()
        let crashes = crashQueue()
        let draftStore = WorkoutDraftStore(fileURL: directory.appendingPathComponent("workout-draft.json"))

        let bugOutcome = await bugs.submit(
            BugReport.make(description: "Offline report", screenshot: Data([0xFF, 0xD8, 0xFF]), log: [], screen: "Home")
        )
        XCTAssertEqual(bugOutcome, .queued)
        let crash = try XCTUnwrap(CrashReport.make(
            kind: .crash, payload: Data(CrashReportFixtures.crashDiagnostic.utf8), occurredAt: Date(), now: Date()
        ))
        let crashOutcome = await crashes.submit(crash)
        XCTAssertEqual(crashOutcome, .queued)
        draftStore.write(Data("{}".utf8))
        let draftURL = try XCTUnwrap(draftStore.fileURL)
        XCTAssertTrue(FileManager.default.fileExists(atPath: draftURL.path))

        UserSession.clearAccountLocalData(bugReports: bugs, crashReports: crashes, draftStore: draftStore)

        XCTAssertTrue(bugs.pending.isEmpty)
        XCTAssertTrue(crashes.pending.isEmpty)
        XCTAssertTrue(bugQueue().pending.isEmpty, "nothing left on disk")
        XCTAssertTrue(crashQueue().pending.isEmpty, "nothing left on disk")
        XCTAssertFalse(FileManager.default.fileExists(atPath: draftURL.path))
    }

    func testStopImpersonatingRemovesTheUnfinishedWorkout() async throws {
        try XCTSkipUnless(AppEnvironment.current.isStaging, "impersonation is staging-only")
        let draftURL = try XCTUnwrap(WorkoutDraftStore.shared.fileURL)
        WorkoutDraftStore.shared.write(Data("{}".utf8))
        XCTAssertTrue(FileManager.default.fileExists(atPath: draftURL.path))

        await UserSession().stopImpersonating()

        XCTAssertFalse(FileManager.default.fileExists(atPath: draftURL.path))
    }
}
