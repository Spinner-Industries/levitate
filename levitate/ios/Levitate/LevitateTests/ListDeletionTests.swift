import XCTest
@testable import Levitate

/// ADR 057 (#2369): a list row goes only once the API has deleted it, and the
/// first failure is reported.
final class ListDeletionTests: XCTestCase {

    private struct Item: Identifiable, Equatable { let id: String }
    private struct Boom: Error {}

    func testEveryDeleteSucceeding() async {
        let result = await ListDeletion.run([Item(id: "a"), Item(id: "b")]) { _ in }
        XCTAssertEqual(result.deleted, ["a", "b"])
        XCTAssertNil(result.error)
    }

    func testAFailedDeleteKeepsThatRowAndReportsTheError() async {
        let result = await ListDeletion.run([Item(id: "a"), Item(id: "b"), Item(id: "c")]) { item in
            if item.id == "b" { throw Boom() }
        }
        XCTAssertEqual(result.deleted, ["a", "c"])
        XCTAssertTrue(result.error is Boom)
    }

    func testEveryDeleteFailing() async {
        let result = await ListDeletion.run([Item(id: "a")]) { _ in throw URLError(.notConnectedToInternet) }
        XCTAssertTrue(result.deleted.isEmpty)
        XCTAssertEqual((result.error as? URLError)?.code, .notConnectedToInternet)
    }

    func testRemovingOnlyWhatWasDeleted() async {
        var rows = [Item(id: "a"), Item(id: "b")]
        let result = await ListDeletion.run(rows) { item in
            if item.id == "a" { throw Boom() }
        }
        rows.removeAll { result.deleted.contains($0.id) }
        XCTAssertEqual(rows, [Item(id: "a")])
    }

    func testNothingToDelete() async {
        let result = await ListDeletion.run([Item]()) { _ in XCTFail("no call expected") }
        XCTAssertTrue(result.deleted.isEmpty)
        XCTAssertNil(result.error)
    }
}
