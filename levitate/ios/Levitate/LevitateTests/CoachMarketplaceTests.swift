import XCTest
import Foundation
import AuthKit
@testable import Levitate

final class CoachMarketplaceTests: XCTestCase {
    func testDecodesCoachProfileFields() throws {
        let data = Data(#"""
        {
          "id": "coach-id",
          "name": "Alex Morgan",
          "bio": "Strength and mobility coach.",
          "specialties": ["Strength", "Mobility"],
          "photo_url": "https://example.com/alex.jpg",
          "is_listed": true,
          "approved_at": "2026-09-18T12:00:00Z",
          "approved_by": "admin-id",
          "created_at": "2026-09-17T12:00:00Z",
          "updated_at": "2026-09-18T12:00:00Z"
        }
        """#.utf8)

        let coach = try JSONDecoder().decode(CoachProfile.self, from: data)

        XCTAssertEqual(coach.id, "coach-id")
        XCTAssertEqual(coach.name, "Alex Morgan")
        XCTAssertEqual(coach.bio, "Strength and mobility coach.")
        XCTAssertEqual(coach.specialties, ["Strength", "Mobility"])
        XCTAssertEqual(coach.photoURL, URL(string: "https://example.com/alex.jpg"))
        XCTAssertEqual(coach.isListed, true)
        XCTAssertNotNil(coach.approvedAt)
    }

    func testFetchMarketplaceCoachesUsesMarketplacePath() async throws {
        defer { CoachMarketplaceURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        CoachMarketplaceURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/marketplace/coaches")
            return Self.response(for: request, body: "[]")
        }

        let coaches = try await client.fetchMarketplaceCoaches()

        XCTAssertTrue(coaches.isEmpty)
    }

    func testFetchMarketplaceCoachUsesDetailPath() async throws {
        defer { CoachMarketplaceURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        CoachMarketplaceURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/marketplace/coaches/coach-id")
            let json = #"{"id":"coach-id","name":"Alex","bio":"Coach","specialties":[],"photo_url":null}"#
            return Self.response(for: request, body: json)
        }

        let coach = try await client.fetchMarketplaceCoach(id: "coach-id")

        XCTAssertEqual(coach.id, "coach-id")
    }

    func testRequestCoachConnectionUsesConnectPath() async throws {
        defer { CoachMarketplaceURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        CoachMarketplaceURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/marketplace/coaches/coach-id/connect")
            XCTAssertEqual(request.httpMethod, "POST")
            let json = #"{"id":"relationship-id","coach_user_id":"coach-id","client_user_id":"client-id","initiated_by":"client-id","status":"pending","invited_at":"2026-09-18T12:00:00Z","accepted_at":null,"updated_at":"2026-09-18T12:00:00Z","coach_name":"Alex","coach_email":"coach@example.com","client_name":"Client","client_email":"client@example.com"}"#
            return Self.response(for: request, body: json)
        }

        let relationship = try await client.requestCoachConnection(coachId: "coach-id")

        XCTAssertTrue(relationship.isPending)
        XCTAssertTrue(relationship.isClientInitiated)
    }

    func testFetchAdminCoachProfilesIncludesPendingListings() async throws {
        defer { CoachMarketplaceURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        CoachMarketplaceURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/admin/coach-profiles")
            XCTAssertEqual(request.httpMethod, "GET")
            let json = #"[{"id":"coach-id","name":"Alex","bio":"Coach","specialties":[],"photo_url":null,"is_listed":true,"approved_at":null}]"#
            return Self.response(for: request, body: json)
        }

        let coaches = try await client.fetchAdminCoachProfiles()

        XCTAssertEqual(coaches.map(\.id), ["coach-id"])
        XCTAssertNil(coaches[0].approvedAt)
    }

    func testUpdateAdminCoachProfileSendsApprovalFields() async throws {
        defer { CoachMarketplaceURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        CoachMarketplaceURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/admin/coach-profiles/coach-id")
            XCTAssertEqual(request.httpMethod, "PUT")
            let json = try Self.jsonBody(from: request)
            XCTAssertEqual(json["approved"] as? Bool, true)
            XCTAssertEqual(json["is_listed"] as? Bool, true)
            let response = #"{"id":"coach-id","name":"Alex","bio":"Coach","specialties":[],"photo_url":null,"is_listed":true,"approved_at":"2026-09-18T12:00:00Z"}"#
            return Self.response(for: request, body: response)
        }

        let profile = CoachProfile(
            id: "coach-id",
            name: "Alex",
            bio: "Coach",
            specialties: [],
            photoURL: nil,
            isListed: true,
            approvedAt: nil
        )
        let updated = try await client.updateAdminCoachProfile(profile, approved: true)

        XCTAssertNotNil(updated.approvedAt)
    }

    func testConnectionStateReflectsPendingAndActiveRelationship() {
        XCTAssertEqual(CoachConnectionState.relationshipStatus(nil), .available)
        XCTAssertEqual(CoachConnectionState.relationshipStatus("pending"), .pending)
        XCTAssertEqual(CoachConnectionState.relationshipStatus("active"), .active)
        XCTAssertEqual(CoachConnectionState.relationshipStatus("declined"), .available)
    }

    /// #3448: a coach on their own listing sees their clients' requests in
    /// the relationship list; those are not the viewer's connection.
    func testViewerConnectionIgnoresOtherClientsOfTheCoach() throws {
        let me = UUID()
        let client = UUID()
        let coachId = me.uuidString.lowercased()
        let clientsRequest = try relationship("a", coach: coachId, client: client, status: "pending")

        XCTAssertNil(CoachClientRelationship.viewerConnection(toCoach: coachId, in: [clientsRequest], userId: me))
    }

    func testViewerConnectionFindsMyOpenRequestToTheCoach() throws {
        let me = UUID()
        let coachId = UUID().uuidString.lowercased()
        let relationships = [
            try relationship("a", coach: coachId, client: UUID(), status: "active"),
            try relationship("b", coach: coachId, client: me, status: "declined"),
            try relationship("c", coach: coachId, client: me, status: "pending"),
        ]

        XCTAssertEqual(CoachClientRelationship.viewerConnection(toCoach: coachId, in: relationships, userId: me)?.id, "c")
        XCTAssertNil(CoachClientRelationship.viewerConnection(toCoach: coachId, in: relationships, userId: nil))
        XCTAssertNil(CoachClientRelationship.viewerConnection(toCoach: "other-coach", in: relationships, userId: me))
    }

    private func relationship(_ id: String, coach: String, client: UUID, status: String) throws -> CoachClientRelationship {
        let json = """
        {"id": "\(id)", "coach_user_id": "\(coach)", "client_user_id": "\(client.uuidString.lowercased())",
         "initiated_by": "\(client.uuidString.lowercased())", "status": "\(status)",
         "invited_at": "2026-12-01T00:00:00Z", "updated_at": "2026-12-01T00:00:00Z",
         "coach_name": "Coach", "coach_email": "", "client_name": "", "client_email": ""}
        """
        return try JSONDecoder().decode(CoachClientRelationship.self, from: Data(json.utf8))
    }

    private func makeClient() -> APIClient {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [CoachMarketplaceURLProtocolMock.self]
        return APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))
    }

    private static func response(for request: URLRequest, body: String) -> (HTTPURLResponse, Data) {
        let response = HTTPURLResponse(
            url: request.url!,
            statusCode: 200,
            httpVersion: nil,
            headerFields: ["Content-Type": "application/json"]
        )!
        return (response, Data(body.utf8))
    }

    private static func jsonBody(from request: URLRequest) throws -> [String: Any] {
        let data: Data
        if let body = request.httpBody {
            data = body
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

private final class CoachMarketplaceURLProtocolMock: URLProtocol {
    static var requestHandler: ((URLRequest) throws -> (HTTPURLResponse, Data))?

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let handler = Self.requestHandler else {
            XCTFail("CoachMarketplaceURLProtocolMock.requestHandler was not set")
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
