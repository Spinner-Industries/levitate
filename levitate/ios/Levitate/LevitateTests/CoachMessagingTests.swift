import XCTest
import Foundation
import AuthKit
@testable import Levitate

final class CoachMessagingTests: XCTestCase {
    func testDecodesMessagePageAndOrdersForConversationDisplay() throws {
        let data = Data(#"""
        {
          "messages": [
            {"id":"new","relationship_id":"rel","sender_id":"coach","body":"New","created_at":"2026-09-18T12:01:00Z","read_at":null},
            {"id":"old","relationship_id":"rel","sender_id":"client","body":"Old","created_at":"2026-09-18T12:00:00Z","read_at":"2026-09-18T12:02:00Z"}
          ],
          "unread_count": 1,
          "limit": 50,
          "offset": 0
        }
        """#.utf8)

        let page = try JSONDecoder().decode(CoachMessagePage.self, from: data)

        XCTAssertEqual(page.unreadCount, 1)
        XCTAssertEqual(CoachConversationDisplay.ascending(page.messages).map(\.id), ["old", "new"])
    }

    func testMessagingAPIPaths() async throws {
        defer { CoachMessagingURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        var requests: [(String, String)] = []
        CoachMessagingURLProtocolMock.requestHandler = { request in
            requests.append((request.httpMethod ?? "", request.url?.absoluteString ?? ""))
            if request.httpMethod == "GET" {
                return Self.response(for: request, body: #"{"messages":[],"unread_count":2,"limit":20,"offset":40}"#)
            }
            if request.url?.path.hasSuffix("/read") == true {
                return Self.response(for: request, body: #"{"marked_read":2,"unread_count":0}"#)
            }
            return Self.response(for: request, status: 201, body: #"{"id":"message","relationship_id":"rel","sender_id":"user","body":"Hello","created_at":"2026-09-18T12:00:00Z","read_at":null}"#)
        }

        let page = try await client.fetchCoachMessages(relationshipId: "rel", limit: 20, offset: 40)
        let sent = try await client.sendCoachMessage(relationshipId: "rel", body: "Hello")
        let read = try await client.markCoachMessagesRead(relationshipId: "rel")

        XCTAssertEqual(page.unreadCount, 2)
        XCTAssertEqual(sent.body, "Hello")
        XCTAssertEqual(read.markedRead, 2)
        XCTAssertTrue(requests[0].1.hasSuffix("/coach-client-relationships/rel/messages?limit=20&offset=40"))
        XCTAssertEqual(requests[1].0, "POST")
        XCTAssertEqual(requests[2].0, "PUT")
        XCTAssertTrue(requests[2].1.hasSuffix("/coach-client-relationships/rel/messages/read"))
    }

    private func makeClient() -> APIClient {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [CoachMessagingURLProtocolMock.self]
        return APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))
    }

    private static func response(for request: URLRequest, status: Int = 200, body: String) -> (HTTPURLResponse, Data) {
        let response = HTTPURLResponse(
            url: request.url!, statusCode: status, httpVersion: nil,
            headerFields: ["Content-Type": "application/json"]
        )!
        return (response, Data(body.utf8))
    }
}

private final class CoachMessagingURLProtocolMock: URLProtocol {
    static var requestHandler: ((URLRequest) throws -> (HTTPURLResponse, Data))?

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let handler = Self.requestHandler else {
            XCTFail("CoachMessagingURLProtocolMock.requestHandler was not set")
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
