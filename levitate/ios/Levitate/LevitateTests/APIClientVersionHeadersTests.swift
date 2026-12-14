import XCTest
import Foundation
import AuthKit

final class APIClientVersionHeadersTests: XCTestCase {
    func testUnauthenticatedRequestIncludesAppVersionAndBuildHeaders() async throws {
        defer { VersionHeadersURLProtocolMock.requestHandler = nil }

        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [VersionHeadersURLProtocolMock.self]
        let client = APIClient(
            baseURL: "https://example.test",
            session: URLSession(configuration: configuration),
            appVersion: "1.2.3",
            appBuild: "456"
        )

        VersionHeadersURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.value(forHTTPHeaderField: "X-App-Version"), "1.2.3")
            XCTAssertEqual(request.value(forHTTPHeaderField: "X-App-Build"), "456")
            XCTAssertEqual(request.value(forHTTPHeaderField: "X-Local-Date"), APIClient.localDate(Date(), timeZone: .current))
            XCTAssertNotNil(UUID(uuidString: request.value(forHTTPHeaderField: "X-Request-Id") ?? ""))
            let response = HTTPURLResponse(
                url: request.url!,
                statusCode: 200,
                httpVersion: nil,
                headerFields: ["Content-Type": "application/json"]
            )!
            return (response, Data(#"{"token":"test-token"}"#.utf8))
        }

        _ = try await client.exchangeAppleToken("identity", authorizationCode: "code")
    }

    func testEachRequestGetsAFreshRequestID() async {
        let client = APIClient(baseURL: "https://example.test", session: .shared, appVersion: "1.2.3", appBuild: "456")
        let url = URL(string: "https://example.test/levitate/health")!

        let first = await client.makeRequest(url: url).value(forHTTPHeaderField: "X-Request-Id")
        let second = await client.makeRequest(url: url).value(forHTTPHeaderField: "X-Request-Id")

        XCTAssertNotNil(UUID(uuidString: first ?? ""))
        XCTAssertNotNil(UUID(uuidString: second ?? ""))
        XCTAssertNotEqual(first, second)
    }

    /// ADR 065: Levitate configures AuthKit to ask for v2 poses on every request.
    func testConfiguredHeadersGoOnEveryRequest() async {
        let client = APIClient(baseURL: "https://example.test", session: .shared, appVersion: "1.2.3", appBuild: "456",
                               additionalHeaders: ["X-Pose-Version": "2"])
        let request = await client.makeRequest(url: URL(string: "https://example.test/levitate/v1/movements")!)
        XCTAssertEqual(request.value(forHTTPHeaderField: "X-Pose-Version"), "2")
        XCTAssertEqual(request.value(forHTTPHeaderField: "X-App-Version"), "1.2.3")

        let plain = await APIClient(baseURL: "https://example.test", session: .shared).makeRequest(url: URL(string: "https://example.test")!)
        XCTAssertNil(plain.value(forHTTPHeaderField: "X-Pose-Version"))
    }

    func testTheAppConfiguresThePoseVersionHeader() throws {
        let app = try String(contentsOf: URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent()
            .appendingPathComponent("Levitate/LevitateApp.swift"), encoding: .utf8)
        XCTAssertTrue(app.contains("AuthKit.configure(apiBaseURL: apiBaseURL, keychainKey: keychainKey, additionalHeaders: Pose.requestHeaders)"))
    }
}

private final class VersionHeadersURLProtocolMock: URLProtocol {
    static var requestHandler: ((URLRequest) throws -> (HTTPURLResponse, Data))?

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let handler = Self.requestHandler else {
            XCTFail("VersionHeadersURLProtocolMock.requestHandler was not set")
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
