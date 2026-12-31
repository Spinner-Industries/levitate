import AuthKit
import XCTest
@testable import Levitate

/// A detail screen closes only once the API has deleted its item; a failure
/// is returned for the alert.
@MainActor
final class ItemDeletionTests: XCTestCase {

    func testSuccessCallsTheCompletionOnce() async {
        var events: [String] = []
        let error = await ItemDeletion.run { events.append("delete") } onDeleted: { events.append("deleted") }
        XCTAssertNil(error)
        XCTAssertEqual(events, ["delete", "deleted"])
    }

    func testFailureCallsNothingAndReturnsTheError() async {
        var completions = 0
        let error = await ItemDeletion.run { throw URLError(.notConnectedToInternet) } onDeleted: { completions += 1 }
        XCTAssertEqual((error as? URLError)?.code, .notConnectedToInternet)
        XCTAssertEqual(completions, 0)
    }

    func testAServerErrorIsAFailure() async {
        var completions = 0
        let error = await ItemDeletion.run { throw APIError.httpError(500, "") } onDeleted: { completions += 1 }
        XCTAssertNotNil(error)
        XCTAssertEqual(completions, 0)
    }
}
