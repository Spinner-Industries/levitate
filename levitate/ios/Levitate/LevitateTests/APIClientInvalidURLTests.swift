import XCTest
import Foundation
import AuthKit
@testable import Levitate

/// #3109: AuthKit's HTTP helpers throw `APIError.invalidURL` for a URL they
/// can't build, rather than trapping on a force-unwrap.
final class APIClientInvalidURLTests: XCTestCase {
    private struct Empty: Codable {}

    // `URL(string: "")` is nil on every OS version, so an empty base URL and
    // path is a URL no helper can build.
    private let client = APIClient(baseURL: "", session: .shared)

    private func assertInvalidURL(_ call: () async throws -> Void, file: StaticString = #filePath, line: UInt = #line) async {
        do {
            try await call()
            XCTFail("expected APIError.invalidURL", file: file, line: line)
        } catch APIError.invalidURL {
        } catch {
            XCTFail("expected APIError.invalidURL, got \(error)", file: file, line: line)
        }
    }

    func testGetThrowsInvalidURL() async {
        await assertInvalidURL { let _: Empty = try await self.client.get("") }
    }

    func testPostThrowsInvalidURL() async {
        await assertInvalidURL { let _: Empty = try await self.client.post("", body: Empty()) }
        await assertInvalidURL { try await self.client.post("", body: Empty()) }
        await assertInvalidURL { let _: Empty = try await self.client.post("") }
    }

    func testPutThrowsInvalidURL() async {
        await assertInvalidURL { let _: Empty = try await self.client.put("", body: Empty()) }
        await assertInvalidURL { let _: Empty = try await self.client.put("", json: Data("{}".utf8)) }
    }

    func testDeleteThrowsInvalidURL() async {
        await assertInvalidURL { try await self.client.delete("") }
    }

    func testInvalidURLNamesTheURL() {
        XCTAssertEqual(APIError.invalidURL("x y").errorDescription, "Invalid URL: x y")
    }

    func testMarketplaceCategoryIsPercentEncoded() async throws {
        defer { InvalidURLTestsURLProtocolMock.requestedURL = nil }
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [InvalidURLTestsURLProtocolMock.self]
        let client = APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))

        _ = try await client.fetchMarketplaceProgressions(category: "upper body")

        XCTAssertEqual(InvalidURLTestsURLProtocolMock.requestedURL?.absoluteString,
                       "https://example.test/progressions?category=upper%20body")
    }
}

private final class InvalidURLTestsURLProtocolMock: URLProtocol {
    static var requestedURL: URL?

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        Self.requestedURL = request.url
        let response = HTTPURLResponse(url: request.url!, statusCode: 200, httpVersion: nil,
                                       headerFields: ["Content-Type": "application/json"])!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data("[]".utf8))
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}
}
