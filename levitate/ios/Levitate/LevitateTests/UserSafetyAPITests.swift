import XCTest
import Foundation
import AuthKit
@testable import Levitate

final class UserSafetyAPITests: XCTestCase {
    func testBlockUserRequest() async throws {
        defer { UserSafetyURLProtocolMock.requestHandler = nil }
        let client = makeClient()

        UserSafetyURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/user-blocks")
            XCTAssertEqual(request.httpMethod, "POST")
            let body = try Self.jsonBody(from: request)
            XCTAssertEqual(body["blocked_user_id"] as? String, "blocked-user")
            return Self.response(for: request, status: 204, body: "")
        }

        try await client.blockUser(blockedUserId: "blocked-user")
    }

    func testFetchBlockedUsersRequest() async throws {
        defer { UserSafetyURLProtocolMock.requestHandler = nil }
        let client = makeClient()

        UserSafetyURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/user-blocks")
            XCTAssertEqual(request.httpMethod, "GET")
            let json = #"[{"created_at":"2026-12-10T00:00:00Z","user":{"id":"00000000-0000-0000-0000-000000000002","handle":"persona_basic","display_name":"Bea Basic","bio":null,"follow_approval":true,"avatar_updated_at":null,"follower_count":0,"following_count":0,"follow_status":null}}]"#
            return Self.response(for: request, status: 200, body: json)
        }

        let blocked = try await client.fetchBlockedUsers()
        XCTAssertEqual(blocked.map(\.user.handle), ["persona_basic"])
    }

    func testUnblockUserRequest() async throws {
        defer { UserSafetyURLProtocolMock.requestHandler = nil }
        let client = makeClient()

        UserSafetyURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/user-blocks/blocked-user")
            XCTAssertEqual(request.httpMethod, "DELETE")
            return Self.response(for: request, status: 204, body: "")
        }

        try await client.unblockUser(blockedUserId: "blocked-user")
    }

    func testReportUserRequestIncludesRelationshipAndReason() async throws {
        defer { UserSafetyURLProtocolMock.requestHandler = nil }
        let client = makeClient()

        UserSafetyURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/user-reports")
            XCTAssertEqual(request.httpMethod, "POST")
            let body = try Self.jsonBody(from: request)
            XCTAssertEqual(body["reported_user_id"] as? String, "reported-user")
            XCTAssertEqual(body["coach_client_relationship_id"] as? String, "relationship-id")
            XCTAssertEqual(body["reason"] as? String, "Harassment")
            return Self.response(for: request, status: 201, body: "{}")
        }

        try await client.reportUser(
            reportedUserId: "reported-user",
            relationshipId: "relationship-id",
            reason: "Harassment"
        )
    }

    func testReportUserRequestIncludesContentTarget() async throws {
        defer { UserSafetyURLProtocolMock.requestHandler = nil }
        let client = makeClient()

        UserSafetyURLProtocolMock.requestHandler = { request in
            let body = try Self.jsonBody(from: request)
            XCTAssertEqual(body["content_type"] as? String, "workout")
            XCTAssertEqual(body["content_id"] as? String, "workout-id")
            return Self.response(for: request, status: 201, body: "{}")
        }

        try await client.reportUser(
            reportedUserId: "reported-user",
            relationshipId: "relationship-id",
            reason: "Harassment",
            contentType: "workout",
            contentId: "workout-id"
        )
    }

    func testReportUserRequestIncludesSurface() async throws {
        defer { UserSafetyURLProtocolMock.requestHandler = nil }
        let client = makeClient()

        UserSafetyURLProtocolMock.requestHandler = { request in
            let body = try Self.jsonBody(from: request)
            XCTAssertEqual(body["surface"] as? String, "photo")
            return Self.response(for: request, status: 201, body: "{}")
        }

        try await client.reportUser(
            reportedUserId: "reported-user",
            relationshipId: "",
            reason: "Explicit photo",
            surface: ReportSurface.photo.rawValue
        )
    }

    func testBlockUserPropagatesNonSuccessResponse() async {
        defer { UserSafetyURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        UserSafetyURLProtocolMock.requestHandler = { request in
            Self.response(for: request, status: 500, body: "block failed")
        }

        do {
            try await client.blockUser(blockedUserId: "blocked-user")
            XCTFail("expected blockUser to throw")
        } catch APIError.httpError(let status, _) {
            XCTAssertEqual(status, 500)
        } catch {
            XCTFail("unexpected error: \(error)")
        }
    }

    func testReportUserPropagatesNonSuccessResponse() async {
        defer { UserSafetyURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        UserSafetyURLProtocolMock.requestHandler = { request in
            Self.response(for: request, status: 422, body: "invalid report")
        }

        do {
            try await client.reportUser(
                reportedUserId: "reported-user",
                relationshipId: "relationship-id",
                reason: "Harassment"
            )
            XCTFail("expected reportUser to throw")
        } catch APIError.httpError(let status, _) {
            XCTAssertEqual(status, 422)
        } catch {
            XCTFail("unexpected error: \(error)")
        }
    }

    func testScheduleWeekUsesTheUsersOwnEnrollmentPathAndBody() async throws {
        defer { UserSafetyURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        UserSafetyURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/progression-enrollments/enrollment-id/schedule-week")
            XCTAssertEqual(request.httpMethod, "POST")
            let body = try Self.jsonBody(from: request)
            XCTAssertEqual(body["week_number"] as? Int, 2)
            let assignments = try XCTUnwrap(body["assignments"] as? [[String: Any]])
            XCTAssertEqual(assignments.first?["workout_root_id"] as? String, "root")
            XCTAssertEqual(assignments.first?["date"] as? String, "2026-11-20")
            let json = #"{"scheduled_workouts":[],"enrollment":{"id":"enrollment-id","progression_id":"p","assigned_by_user_id":"coach-id","start_date":"2026-11-16T00:00:00Z","status":"active","last_scheduled_week":2,"created_at":"2026-11-13T00:00:00Z","updated_at":"2026-11-13T00:00:00Z"}}"#
            return Self.response(for: request, status: 201, body: json)
        }

        let result = try await client.scheduleWeek(
            enrollmentId: "enrollment-id",
            weekNumber: 2,
            assignments: [(workoutRootId: "root", version: 1, dayInWeek: 1, date: "2026-11-20")]
        )
        XCTAssertEqual(result.enrollment.lastScheduledWeek, 2)
    }

    /// A retried Save must carry the same id as the attempt that timed out, so
    /// the server can return that log instead of storing a second one (#3102).
    func testCreateWorkoutLogSendsClientLogID() async throws {
        defer { UserSafetyURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        UserSafetyURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/workout-logs")
            XCTAssertEqual(request.httpMethod, "POST")
            let body = try Self.jsonBody(from: request)
            XCTAssertEqual(body["client_log_id"] as? String, "6F1C2A4E-8B3D-4C5E-9F70-112233445566")
            let json = #"{"id":"log-id","workout_id":null,"scheduled_workout_id":null,"gym_id":null,"date":"2026-12-01T12:00:00Z","duration_seconds":900,"session_mode":"youLead","notes":null,"created_at":"2026-12-01T12:00:00Z","badges_earned":[]}"#
            return Self.response(for: request, status: 200, body: json)
        }

        let log = try await client.createWorkoutLog(
            workoutID: nil,
            durationSeconds: 900,
            sessionMode: "youLead",
            notes: nil,
            sets: [],
            clientLogID: "6F1C2A4E-8B3D-4C5E-9F70-112233445566"
        )
        XCTAssertEqual(log.id, "log-id")
    }

    private func makeClient() -> APIClient {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [UserSafetyURLProtocolMock.self]
        return APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))
    }

    private static func jsonBody(from request: URLRequest) throws -> [String: Any] {
        let data: Data
        if let httpBody = request.httpBody {
            data = httpBody
        } else {
            let stream = try XCTUnwrap(request.httpBodyStream)
            stream.open()
            defer { stream.close() }
            var streamedBody = Data()
            var buffer = [UInt8](repeating: 0, count: 1024)
            while stream.hasBytesAvailable {
                let count = stream.read(&buffer, maxLength: buffer.count)
                if count < 0 { throw stream.streamError ?? URLError(.cannotDecodeContentData) }
                if count == 0 { break }
                streamedBody.append(contentsOf: buffer.prefix(count))
            }
            data = streamedBody
        }
        return try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }

    private static func response(for request: URLRequest, status: Int, body: String) -> (HTTPURLResponse, Data) {
        let response = HTTPURLResponse(
            url: request.url!,
            statusCode: status,
            httpVersion: nil,
            headerFields: ["Content-Type": "application/json"]
        )!
        return (response, Data(body.utf8))
    }
}

private final class UserSafetyURLProtocolMock: URLProtocol {
    static var requestHandler: ((URLRequest) throws -> (HTTPURLResponse, Data))?

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let handler = Self.requestHandler else {
            XCTFail("UserSafetyURLProtocolMock.requestHandler was not set")
            return
        }
        do {
            let (response, data) = try handler(request)
            client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
            client?.urlProtocol(self, didLoad: data)
            client?.urlProtocolDidFinishLoading(self)
        } catch {
            client?.urlProtocol(self, didFailWithError: error)
        }
    }

    override func stopLoading() {}
}
