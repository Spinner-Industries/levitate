import XCTest
import Foundation
import AuthKit
@testable import Levitate

final class UserReportReviewTests: XCTestCase {
    func testReportDateFormatterPreservesUnknownValues() {
        XCTAssertEqual(formattedReportDate("unknown date"), "unknown date")
    }

    func testFetchAdminUserReportsDecodesContext() async throws {
        defer { UserReportURLProtocolMock.requestHandler = nil }
        let client = makeClient()

        UserReportURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/admin/user-reports")
            XCTAssertEqual(request.httpMethod, "GET")
            let response = Self.response(for: request)
            let json = #"[{"id":"report-id","reporter_user_id":"reporter-id","reported_user_id":"reported-id","coach_client_relationship_id":"relationship-id","content_type":"workout","content_id":"workout-id","reason":"Harassment","status":"open","resolution_action":null,"created_at":"2026-08-22T12:00:00Z","resolved_at":null}]"#
            return (response, Data(json.utf8))
        }

        let reports = try await client.fetchAdminUserReports()

        XCTAssertEqual(reports.count, 1)
        XCTAssertEqual(reports[0].reporterUserId, "reporter-id")
        XCTAssertEqual(reports[0].reportedUserId, "reported-id")
        XCTAssertEqual(reports[0].coachClientRelationshipId, "relationship-id")
        XCTAssertEqual(reports[0].contentType, "workout")
        XCTAssertEqual(reports[0].contentId, "workout-id")
        XCTAssertEqual(reports[0].reason, "Harassment")
        XCTAssertEqual(reports[0].createdAt, "2026-08-22T12:00:00Z")
    }

    func testReportWaitingTextCountsMinutesHoursAndDays() {
        let created = "2026-12-10T12:00:00Z"
        let start = ISO8601DateFormatter().date(from: created)!
        XCTAssertEqual(reportWaitingText(created, now: start.addingTimeInterval(45 * 60)), "Waiting 45m")
        XCTAssertEqual(reportWaitingText(created, now: start.addingTimeInterval(5 * 3600 + 59 * 60)), "Waiting 5h")
        XCTAssertEqual(reportWaitingText(created, now: start.addingTimeInterval(51 * 3600)), "Waiting 2d 3h")
        XCTAssertEqual(reportWaitingText("2026-12-10T12:00:00.123456Z", now: start.addingTimeInterval(150)), "Waiting 2m")
        XCTAssertEqual(reportWaitingText(created, now: start.addingTimeInterval(-60)), "Waiting 0m", "clock skew is not negative")
        XCTAssertNil(reportWaitingText("unknown date"))
    }

    func testReportIsOverduePastTwentyFourHours() {
        let created = "2026-12-10T12:00:00Z"
        let start = ISO8601DateFormatter().date(from: created)!
        XCTAssertFalse(reportIsOverdue(created, now: start.addingTimeInterval(24 * 3600)))
        XCTAssertTrue(reportIsOverdue(created, now: start.addingTimeInterval(24 * 3600 + 60)))
        XCTAssertFalse(reportIsOverdue("unknown date"))
    }

    func testBlockCountText() {
        XCTAssertEqual(blockCountText(1), "Blocked by 1 person")
        XCTAssertEqual(blockCountText(3), "Blocked by 3 people")
    }

    func testFetchAdminUserReportsDecodesBlockCount() async throws {
        defer { UserReportURLProtocolMock.requestHandler = nil }
        let client = makeClient()

        UserReportURLProtocolMock.requestHandler = { request in
            let response = Self.response(for: request)
            let json = #"[{"id":"report-id","reporter_user_id":"reporter-id","reported_user_id":"reported-id","coach_client_relationship_id":null,"content_type":null,"content_id":null,"content_text":null,"reason":"Harassment","status":"open","resolution_action":null,"created_at":"2026-12-10T12:00:00Z","resolved_at":null,"reported_user_block_count":2}]"#
            return (response, Data(json.utf8))
        }

        let reports = try await client.fetchAdminUserReports()

        XCTAssertEqual(reports.first?.reportedUserBlockCount, 2)
    }

    func testFetchAdminBlockedAccountsDecodesBlocks() async throws {
        defer { UserReportURLProtocolMock.requestHandler = nil }
        let client = makeClient()

        UserReportURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/admin/user-blocks")
            XCTAssertEqual(request.httpMethod, "GET")
            let response = Self.response(for: request)
            let json = #"[{"user_id":"blocked-id","block_count":2,"blocks":[{"blocker_user_id":"b2","created_at":"2026-12-10T12:00:00.5+00:00"},{"blocker_user_id":"b1","created_at":"2026-12-09T12:00:00+00:00"}]}]"#
            return (response, Data(json.utf8))
        }

        let accounts = try await client.fetchAdminBlockedAccounts()

        XCTAssertEqual(accounts.count, 1)
        XCTAssertEqual(accounts[0].userId, "blocked-id")
        XCTAssertEqual(accounts[0].blockCount, 2)
        XCTAssertEqual(accounts[0].blocks.map(\.blockerUserId), ["b2", "b1"])
    }

    func testFetchAdminUserReportsDecodesCommentText() async throws {
        defer { UserReportURLProtocolMock.requestHandler = nil }
        let client = makeClient()

        UserReportURLProtocolMock.requestHandler = { request in
            let response = Self.response(for: request)
            let json = #"[{"id":"report-id","reporter_user_id":"reporter-id","reported_user_id":"reported-id","coach_client_relationship_id":null,"content_type":"comment","content_id":"comment-id","content_text":"Mean words","reason":"Harassment","status":"open","resolution_action":null,"created_at":"2026-11-15T12:00:00Z","resolved_at":null}]"#
            return (response, Data(json.utf8))
        }

        let reports = try await client.fetchAdminUserReports()

        XCTAssertEqual(reports.first?.contentType, "comment")
        XCTAssertEqual(reports.first?.contentText, "Mean words")
        XCTAssertNil(reports.first?.coachClientRelationshipId)
    }

    func testReportSurfaceTitles() {
        XCTAssertEqual(reportSurfaceTitle("photo"), "Profile Photo")
        XCTAssertEqual(reportSurfaceTitle("post"), "Post")
        XCTAssertEqual(reportSurfaceTitle("coaching"), "Coaching")
    }

    func testFetchAdminUserReportsDecodesPostSurfaceAndProfile() async throws {
        defer { UserReportURLProtocolMock.requestHandler = nil }
        let client = makeClient()

        UserReportURLProtocolMock.requestHandler = { request in
            let response = Self.response(for: request)
            let json = #"[{"id":"report-id","reporter_user_id":"reporter-id","reported_user_id":"reported-id","coach_client_relationship_id":null,"surface":"post","content_type":"post","content_id":"post-id","content_text":"Bad caption","reported_bio":"Rude bio","reported_avatar_updated_at":"2026-12-01T12:00:00Z","reason":"Offensive","status":"open","resolution_action":null,"created_at":"2026-12-10T12:00:00Z","resolved_at":null}]"#
            return (response, Data(json.utf8))
        }

        let reports = try await client.fetchAdminUserReports()

        XCTAssertEqual(reports.first?.surface, "post")
        XCTAssertEqual(reports.first?.contentType, "post")
        XCTAssertEqual(reports.first?.contentId, "post-id")
        XCTAssertEqual(reports.first?.contentText, "Bad caption")
        XCTAssertEqual(reports.first?.reportedBio, "Rude bio")
        XCTAssertEqual(reports.first?.reportedAvatarUpdatedAt, "2026-12-01T12:00:00Z")
    }

    func testResolveAdminUserReportSendsProfileActions() async throws {
        defer { UserReportURLProtocolMock.requestHandler = nil }
        let client = makeClient()

        for action in ["remove_photo", "clear_bio"] {
            UserReportURLProtocolMock.requestHandler = { request in
                let body = try Self.jsonBody(from: request)
                XCTAssertEqual(body["action"] as? String, action)
                let response = Self.response(for: request)
                let json = #"{"id":"report-id","reporter_user_id":"reporter-id","reported_user_id":"reported-id","coach_client_relationship_id":null,"surface":"profile","reported_bio":null,"reported_avatar_updated_at":null,"reason":"Harassment","status":"resolved","resolution_action":"\#(action)","created_at":"2026-12-10T12:00:00Z","resolved_at":"2026-12-10T13:00:00Z"}"#
                return (response, Data(json.utf8))
            }

            let report = try await client.resolveAdminUserReport(id: "report-id", action: action)
            XCTAssertEqual(report.resolutionAction, action)
            XCTAssertNil(report.reportedBio)
            XCTAssertNil(report.reportedAvatarUpdatedAt)
        }
    }

    func testResolveAdminUserReportSendsRemoveContentAction() async throws {
        defer { UserReportURLProtocolMock.requestHandler = nil }
        let client = makeClient()

        UserReportURLProtocolMock.requestHandler = { request in
            let body = try Self.jsonBody(from: request)
            XCTAssertEqual(body["action"] as? String, "remove_content")
            let response = Self.response(for: request)
            let json = #"{"id":"report-id","reporter_user_id":"reporter-id","reported_user_id":"reported-id","coach_client_relationship_id":"relationship-id","content_type":"workout","content_id":"workout-id","reason":"Harassment","status":"resolved","resolution_action":"remove_content","created_at":"2026-08-22T12:00:00Z","resolved_at":"2026-08-22T13:00:00Z"}"#
            return (response, Data(json.utf8))
        }

        let report = try await client.resolveAdminUserReport(id: "report-id", action: "remove_content")
        XCTAssertEqual(report.resolutionAction, "remove_content")
        XCTAssertEqual(report.contentId, "workout-id")
    }

    func testResolveAdminUserReportSendsSupportedAction() async throws {
        defer { UserReportURLProtocolMock.requestHandler = nil }
        let client = makeClient()

        UserReportURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/admin/user-reports/report-id")
            XCTAssertEqual(request.httpMethod, "PUT")
            let body = try Self.jsonBody(from: request)
            XCTAssertEqual(body["action"] as? String, "block")
            let response = Self.response(for: request)
            let json = #"{"id":"report-id","reporter_user_id":"reporter-id","reported_user_id":"reported-id","coach_client_relationship_id":null,"reason":"Harassment","status":"resolved","resolution_action":"block","created_at":"2026-08-22T12:00:00Z","resolved_at":"2026-08-22T13:00:00Z"}"#
            return (response, Data(json.utf8))
        }

        let report = try await client.resolveAdminUserReport(id: "report-id", action: "block")

        XCTAssertEqual(report.status, "resolved")
        XCTAssertEqual(report.resolutionAction, "block")
        XCTAssertEqual(report.resolvedAt, "2026-08-22T13:00:00Z")
    }

    func testResolveAdminUserReportSendsSuspendUserAction() async throws {
        defer { UserReportURLProtocolMock.requestHandler = nil }
        let client = makeClient()

        UserReportURLProtocolMock.requestHandler = { request in
            let body = try Self.jsonBody(from: request)
            XCTAssertEqual(body["action"] as? String, "suspend_user")
            let response = Self.response(for: request)
            let json = #"{"id":"report-id","reporter_user_id":"reporter-id","reported_user_id":"reported-id","coach_client_relationship_id":null,"reason":"Harassment","status":"resolved","resolution_action":"suspend_user","created_at":"2026-08-22T12:00:00Z","resolved_at":"2026-08-22T13:00:00Z"}"#
            return (response, Data(json.utf8))
        }

        let report = try await client.resolveAdminUserReport(id: "report-id", action: "suspend_user")
        XCTAssertEqual(report.resolutionAction, "suspend_user")
    }

    func testResolveAdminUserReportPropagatesNonSuccessResponse() async {
        defer { UserReportURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        UserReportURLProtocolMock.requestHandler = { request in
            let response = HTTPURLResponse(
                url: request.url!,
                statusCode: 500,
                httpVersion: nil,
                headerFields: ["Content-Type": "application/json"]
            )!
            return (response, Data("resolve failed".utf8))
        }

        do {
            _ = try await client.resolveAdminUserReport(id: "report-id", action: "block")
            XCTFail("expected resolveAdminUserReport to throw")
        } catch APIError.httpError(let status, _) {
            XCTAssertEqual(status, 500)
        } catch {
            XCTFail("unexpected error: \(error)")
        }
    }

    private func makeClient() -> APIClient {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [UserReportURLProtocolMock.self]
        return APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))
    }

    private static func response(for request: URLRequest) -> HTTPURLResponse {
        HTTPURLResponse(
            url: request.url!,
            statusCode: 200,
            httpVersion: nil,
            headerFields: ["Content-Type": "application/json"]
        )!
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
}

private final class UserReportURLProtocolMock: URLProtocol {
    static var requestHandler: ((URLRequest) throws -> (HTTPURLResponse, Data))?

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let handler = Self.requestHandler else {
            XCTFail("UserReportURLProtocolMock.requestHandler was not set")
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
