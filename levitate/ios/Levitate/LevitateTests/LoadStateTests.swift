import XCTest
import Foundation
import AuthKit
@testable import Levitate

/// ADR 057 (#2367): loading, empty, loaded and failed stay distinct, so a
/// failed load never reads as an empty list.
final class LoadStateTests: XCTestCase {

    private struct Boom: Error {}

    // MARK: - begin

    func testStartsLoading() {
        let state = LoadState<[Int]>()
        XCTAssertTrue(state.isLoading)
    }

    func testBeginFromFailedShowsTheSpinner() {
        var state = LoadState<[Int]>.failed(Boom())
        state.begin()
        XCTAssertTrue(state.isLoading)
    }

    func testBeginFromEmptyShowsTheSpinner() {
        var state = LoadState<[Int]>.empty
        state.begin()
        XCTAssertTrue(state.isLoading)
    }

    func testBeginKeepsContentOnScreenDuringARefresh() {
        var state = LoadState<[Int]>.loaded([1, 2])
        state.begin()
        XCTAssertEqual(state.value, [1, 2])
    }

    // MARK: - finish

    func testSuccessWithItemsIsLoaded() {
        var state = LoadState<[Int]>()
        state.finish(.success([1, 2, 3]))
        XCTAssertEqual(state.value, [1, 2, 3])
    }

    func testSuccessWithNoItemsIsEmpty() {
        var state = LoadState<[Int]>()
        state.finish(.success([]))
        guard case .empty = state else { return XCTFail("expected .empty, got \(state)") }
    }

    func testFailureIsFailedNotEmpty() {
        var state = LoadState<[Int]>()
        state.finish(.failure(URLError(.notConnectedToInternet)))
        guard case .failed(let error) = state else { return XCTFail("expected .failed, got \(state)") }
        XCTAssertEqual((error as? URLError)?.code, .notConnectedToInternet)
        XCTAssertNil(state.value)
    }

    func testFailedRefreshReplacesStaleContent() {
        var state = LoadState<[Int]>.loaded([1])
        state.begin()
        state.finish(.failure(Boom()))
        guard case .failed = state else { return XCTFail("expected .failed, got \(state)") }
    }

    func testRetryAfterFailureCanSucceed() {
        var state = LoadState<[Int]>()
        state.finish(.failure(Boom()))
        state.begin()
        XCTAssertTrue(state.isLoading)
        state.finish(.success([7]))
        XCTAssertEqual(state.value, [7])
    }

    func testCancellationLeavesTheStateAlone() {
        var state = LoadState<[Int]>.loaded([1])
        state.begin()
        state.finish(.failure(CancellationError()))
        XCTAssertEqual(state.value, [1])

        state.finish(.failure(URLError(.cancelled)))
        XCTAssertEqual(state.value, [1])
    }

    func testCancelledFirstLoadStaysLoading() {
        var state = LoadState<[Int]>()
        state.finish(.failure(CancellationError()))
        XCTAssertTrue(state.isLoading)
    }

    func testCustomEmptinessForNonCollections() {
        var state = LoadState<Int>()
        state.finish(.success(0), isEmpty: { $0 == 0 })
        guard case .empty = state else { return XCTFail("expected .empty, got \(state)") }

        state.finish(.success(3), isEmpty: { $0 == 0 })
        XCTAssertEqual(state.value, 3)
    }

    // MARK: - update

    func testUpdateEditsLoadedContent() {
        var state = LoadState<[Int]>.loaded([1, 2])
        state.update { $0.append(3) }
        XCTAssertEqual(state.value, [1, 2, 3])
    }

    func testUpdateIgnoresStatesWithoutContent() {
        var state = LoadState<[Int]>.failed(Boom())
        state.update { $0.append(3) }
        guard case .failed = state else { return XCTFail("expected .failed, got \(state)") }

        state = .loading
        state.update { $0.append(3) }
        XCTAssertTrue(state.isLoading)
    }

    // MARK: - edit

    func testEditAddingToAnEmptyListShowsTheList() {
        var state = LoadState<[Int]>.empty
        state.edit { $0.insert(1, at: 0) }
        XCTAssertEqual(state.value, [1])
    }

    func testEditRemovingTheLastRowShowsTheEmptyState() {
        var state = LoadState<[Int]>.loaded([1])
        state.edit { $0.removeAll { $0 == 1 } }
        guard case .empty = state else { return XCTFail("expected .empty, got \(state)") }
    }

    func testEditIgnoresLoadingAndFailed() {
        var state = LoadState<[Int]>()
        state.edit { $0.append(1) }
        XCTAssertTrue(state.isLoading)

        state = .failed(Boom())
        state.edit { $0.append(1) }
        guard case .failed = state else { return XCTFail("expected .failed, got \(state)") }
    }

    func testEditWithCustomEmptiness() {
        var state = LoadState<Int>.empty
        state.edit(empty: 0, isEmpty: { $0 == 0 }) { $0 += 2 }
        XCTAssertEqual(state.value, 2)
        state.edit(empty: 0, isEmpty: { $0 == 0 }) { $0 -= 2 }
        guard case .empty = state else { return XCTFail("expected .empty, got \(state)") }
    }

    // MARK: - Messages

    func testOfflineErrorsAskTheUserToCheckTheirConnection() {
        for code in [URLError.notConnectedToInternet, .networkConnectionLost, .timedOut, .cannotConnectToHost] {
            XCTAssertEqual(LoadFailure.message(for: URLError(code)), LoadFailure.offlineMessage, "\(code)")
        }
    }

    func testConflictShowsTheServersMessage() {
        XCTAssertEqual(LoadFailure.message(for: APIError.conflict("A routine with that name exists.")),
                       "A routine with that name exists.")
    }

    func testOtherErrorsDoNotLeakRawResponseBodies() {
        let message = LoadFailure.message(for: APIError.httpError(500, #"{"error":"pq: connection refused"}"#))
        XCTAssertEqual(message, LoadFailure.genericMessage)
        XCTAssertFalse(message.contains("pq:"))
        XCTAssertEqual(LoadFailure.message(for: Boom()), LoadFailure.genericMessage)
    }

    // MARK: - Cancellation

    func testCancelledRequestsAreCancellationNotFailure() {
        XCTAssertTrue(LoadFailure.isCancellation(CancellationError()))
        XCTAssertTrue(LoadFailure.isCancellation(URLError(.cancelled)))
    }

    func testRealFailuresAreNotCancellation() {
        XCTAssertFalse(LoadFailure.isCancellation(URLError(.timedOut)))
        XCTAssertFalse(LoadFailure.isCancellation(APIError.httpError(500, "")))
        XCTAssertFalse(LoadFailure.isCancellation(Boom()))
    }
}
