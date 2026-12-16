import XCTest
import Foundation
import AuthKit
@testable import Levitate

/// Archived workouts: they leave the library (even one a refresh still
/// reports archived), archiving is never a delete so a workout's history
/// stays reachable, restore brings it back, and a blocked archive lists
/// what holds the workout.
final class WorkoutArchiveTests: XCTestCase {

    private func workout(_ id: String, root: String? = nil, archivedAt: String? = nil, type: String = "personalized") -> Workout {
        let archived = archivedAt.map { "\"\($0)\"" } ?? "null"
        let json = """
        {"id": "\(id)", "name": "Workout \(id)", "workout_type": "\(type)", "default_session_mode": "youLead",
         "default_rest_duration": 60, "setup_duration": 0, "edit_permission": "full", "exercise_count": 3,
         "root_id": "\(root ?? id)", "version": 1, "created_at": "2026-12-01T10:00:00Z",
         "updated_at": "2026-12-01T10:00:00Z", "archived_at": \(archived)}
        """
        return try! JSONDecoder().decode(Workout.self, from: Data(json.utf8))
    }

    // MARK: - The library

    func testAnArchivedWorkoutLeavesTheLibraryOnRefresh() {
        let before = MyWorkoutsLibrary.make(mine: [workout("a"), workout("b")], professional: [])
        XCTAssertEqual(before.personalized.map(\.id), ["a", "b"])

        // Archived elsewhere: the refresh leaves it out, and one still reported archived is dropped too.
        let refreshed = MyWorkoutsLibrary.make(mine: [workout("a")], professional: [])
        XCTAssertEqual(refreshed.personalized.map(\.id), ["a"])
        let stillReported = MyWorkoutsLibrary.make(mine: [workout("a"), workout("b", archivedAt: "2026-12-15T10:00:00Z")], professional: [])
        XCTAssertEqual(stillReported.personalized.map(\.id), ["a"])
    }

    func testArchivingAndRestoringMoveTheWholeLineage() {
        var library = MyWorkoutsLibrary.make(mine: [workout("a"), workout("b2", root: "b")], professional: [workout("p", type: "professional")])
        library = library.archiving(rootId: "b")
        XCTAssertEqual(library.personalized.map(\.id), ["a"])
        XCTAssertEqual(library.professional.map(\.id), ["p"], "only the user's own workouts archive")

        library = library.restoring(workout("b2", root: "b"))
        XCTAssertEqual(library.personalized.map(\.id), ["b2", "a"])
        library = library.restoring(workout("b2", root: "b"))
        XCTAssertEqual(library.personalized.map(\.id), ["b2", "a"], "restoring twice lists it once")
    }

    func testAnArchivedWorkoutDecodesItsArchiveTime() {
        XCTAssertEqual(workout("a", archivedAt: "2026-12-15T10:00:00Z").archivedAt, "2026-12-15T10:00:00Z")
        XCTAssertNil(workout("a").archivedAt)
    }

    // MARK: - Requests

    func testArchiveIsNotADeleteAndTheHistoryStaysReachable() async throws {
        defer { ArchiveURLProtocolMock.requestHandler = nil }
        var seen: [String] = []
        ArchiveURLProtocolMock.requestHandler = { request in
            let path = request.url!.path + (request.url!.query.map { "?\($0)" } ?? "")
            seen.append("\(request.httpMethod ?? "") \(path)")
            if path.hasSuffix("/history") { return Self.response(for: request, body: "[]") }
            return Self.response(for: request, body: Self.workoutJSON(archivedAt: "\"2026-12-15T10:00:00Z\""))
        }
        let archived = try await Self.client().archiveWorkout(id: "w1")
        XCTAssertNotNil(archived.archivedAt)
        _ = try await Self.client().fetchWorkoutHistory(workoutId: "w1")
        XCTAssertEqual(seen, ["POST /my-workouts/w1/archive", "GET /my-workouts/w1/history"])
        XCTAssertFalse(seen.contains { $0.hasPrefix("DELETE") }, "archiving never deletes the workout or its logs")
    }

    func testUnscheduleRestoreAndTheArchivedList() async throws {
        defer { ArchiveURLProtocolMock.requestHandler = nil }
        var seen: [String] = []
        ArchiveURLProtocolMock.requestHandler = { request in
            let path = request.url!.path + (request.url!.query.map { "?\($0)" } ?? "")
            seen.append("\(request.httpMethod ?? "") \(path)")
            if request.url!.query == "archived=only" { return Self.response(for: request, body: "[\(Self.workoutJSON(archivedAt: "\"2026-12-15T10:00:00Z\""))]") }
            return Self.response(for: request, body: Self.workoutJSON(archivedAt: "null"))
        }
        _ = try await Self.client().archiveWorkout(id: "w1", unschedule: true)
        let restored = try await Self.client().unarchiveWorkout(id: "w1")
        let archived = try await Self.client().fetchArchivedWorkouts()
        XCTAssertNil(restored.archivedAt)
        XCTAssertEqual(archived.map(\.id), ["w1"])
        XCTAssertEqual(seen, [
            "POST /my-workouts/w1/archive?unschedule=true",
            "POST /my-workouts/w1/unarchive",
            "GET /my-workouts?archived=only",
        ])
    }

    // MARK: - A blocked archive

    private static let blockedBody = """
    {"error": "This workout is still planned.", "blockers": [
      {"kind": "scheduled", "id": "s1", "date": "2026-12-22"},
      {"kind": "queued", "id": "q1", "week_start": "2026-12-20"},
      {"kind": "recurring", "id": "r1"}]}
    """

    func testABlockedArchiveListsWhatHoldsIt() throws {
        let blocked = try XCTUnwrap(ArchiveBlocked.from(APIError.conflict(Self.blockedBody)))
        XCTAssertEqual(blocked.message, "This workout is still planned.")
        XCTAssertEqual(blocked.blockers.map(\.label), [
            "Scheduled on Tue 22 Dec",
            "In This Week for the week of 20 Dec",
            "Repeats every week",
        ])
        XCTAssertNil(ArchiveBlocked.from(APIError.conflict("This workout has changed since you opened it.")))
        XCTAssertNil(ArchiveBlocked.from(APIError.httpError(404, "not found")))
    }

    func testABlockedArchiveThroughTheClient() async throws {
        defer { ArchiveURLProtocolMock.requestHandler = nil }
        ArchiveURLProtocolMock.requestHandler = { request in
            Self.response(for: request, status: 409, body: Self.blockedBody)
        }
        do {
            _ = try await Self.client().archiveWorkout(id: "w1")
            XCTFail("a 409 must throw")
        } catch {
            XCTAssertEqual(ArchiveBlocked.from(error)?.blockers.count, 3)
        }
    }

    // MARK: - Helpers

    private static func workoutJSON(archivedAt: String) -> String {
        """
        {"id": "w1", "name": "Old Push", "workout_type": "personalized", "default_session_mode": "youLead",
         "default_rest_duration": 60, "setup_duration": 0, "edit_permission": "full", "exercise_count": 3,
         "root_id": "w1", "version": 1, "created_at": "2026-12-01T10:00:00Z",
         "updated_at": "2026-12-01T10:00:00Z", "archived_at": \(archivedAt)}
        """
    }

    private static func client() -> APIClient {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [ArchiveURLProtocolMock.self]
        return APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))
    }

    private static func response(for request: URLRequest, status: Int = 200, body: String) -> (HTTPURLResponse, Data) {
        let response = HTTPURLResponse(url: request.url!, statusCode: status, httpVersion: nil, headerFields: ["Content-Type": "application/json"])!
        return (response, Data(body.utf8))
    }
}

private final class ArchiveURLProtocolMock: URLProtocol {
    static var requestHandler: ((URLRequest) throws -> (HTTPURLResponse, Data))?

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        do {
            let (response, data) = try XCTUnwrap(Self.requestHandler)(request)
            client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
            client?.urlProtocol(self, didLoad: data)
            client?.urlProtocolDidFinishLoading(self)
        } catch {
            client?.urlProtocol(self, didFailWithError: error)
        }
    }

    override func stopLoading() {}
}
