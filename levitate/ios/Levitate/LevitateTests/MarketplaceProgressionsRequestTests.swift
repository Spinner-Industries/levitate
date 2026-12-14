import XCTest
import Foundation
import AuthKit
@testable import Levitate

@MainActor
final class MarketplaceProgressionsRequestTests: XCTestCase {
    func testSearchAndCategoryEachReachTheServerAsOneValue() async throws {
        defer { ProgressionsURLProtocolMock.requestHandler = nil }
        ProgressionsURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.httpMethod, "GET")
            XCTAssertEqual(request.url?.path, "/progressions")
            XCTAssertEqual(request.url?.query, "search=push%20%26%20pull%3Da%2Bb&category=x%26y")
            let items = URLComponents(url: try XCTUnwrap(request.url), resolvingAgainstBaseURL: false)?.queryItems ?? []
            XCTAssertEqual(Dictionary(uniqueKeysWithValues: items.map { ($0.name, $0.value ?? "") }),
                           ["search": "push & pull=a+b", "category": "x&y"])
            return Self.response(for: request, body: "[]")
        }
        let progressions = try await Self.client().fetchMarketplaceProgressions(search: "push & pull=a+b", category: "x&y")
        XCTAssertTrue(progressions.isEmpty)
    }

    func testPlusInSearchIsNotReadAsASpace() async throws {
        defer { ProgressionsURLProtocolMock.requestHandler = nil }
        ProgressionsURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.query, "search=a%2Bb")
            return Self.response(for: request, body: "[]")
        }
        _ = try await Self.client().fetchMarketplaceProgressions(search: "a+b")
    }

    func testNoFiltersHasNoQuery() async throws {
        defer { ProgressionsURLProtocolMock.requestHandler = nil }
        ProgressionsURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/progressions")
            XCTAssertNil(request.url?.query)
            return Self.response(for: request, body: "[]")
        }
        _ = try await Self.client().fetchMarketplaceProgressions(search: "", category: nil)
    }

    private static func client() -> APIClient {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [ProgressionsURLProtocolMock.self]
        return APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))
    }

    private static func response(for request: URLRequest, status: Int = 200, body: String) -> (HTTPURLResponse, Data) {
        let response = HTTPURLResponse(url: request.url!, statusCode: status, httpVersion: nil, headerFields: ["Content-Type": "application/json"])!
        return (response, Data(body.utf8))
    }
}

private final class ProgressionsURLProtocolMock: URLProtocol {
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
