import XCTest
import Foundation
import AuthKit
@testable import Levitate

@MainActor
final class AppUpdateGateTests: XCTestCase {
    func testOlderPatchVersionRequiresUpdate() {
        XCTAssertTrue(AppVersion.is("1.0.0", below: "1.0.1"))
    }

    func testNewerMinorVersionDoesNotRequireUpdate() {
        XCTAssertFalse(AppVersion.is("1.1", below: "1.0.9"))
    }

    func testDoubleDigitMinorVersionComparesNumerically() {
        XCTAssertFalse(AppVersion.is("1.10.0", below: "1.9.0"))
    }

    func testMalformedVersionFailsOpen() {
        XCTAssertFalse(AppVersion.is("not-a-version", below: "2.0.0"))
        XCTAssertFalse(AppVersion.is("1.0.0", below: "later"))
    }

    func testConfigRequestIsPublicAndDecodesResponse() async throws {
        defer { AppConfigURLProtocolMock.requestHandler = nil }
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [AppConfigURLProtocolMock.self]
        let client = APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))

        AppConfigURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/app-config")
            XCTAssertEqual(request.httpMethod, "GET")
            let response = HTTPURLResponse(url: try XCTUnwrap(request.url), statusCode: 200, httpVersion: nil, headerFields: nil)!
            let body = #"{"min_supported_version":"1.0.1","latest_version":"1.2.0","app_store_url":"https://apps.apple.com/app/id1234567890","flags":{}}"#
            return (response, Data(body.utf8))
        }

        let config = try await client.fetchAppConfig()

        XCTAssertEqual(config.minSupportedVersion, "1.0.1")
        XCTAssertEqual(config.latestVersion, "1.2.0")
    }
}

private final class AppConfigURLProtocolMock: URLProtocol {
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
