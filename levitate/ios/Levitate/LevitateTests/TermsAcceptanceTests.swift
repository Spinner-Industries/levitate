import XCTest
import Foundation
import AuthKit
@testable import Levitate

@MainActor
final class TermsAcceptanceTests: XCTestCase {
    func testInitialStateIsLoading() {
        let model = ProfileGateModel()

        guard case .loading = model.state else {
            return XCTFail("expected loading state")
        }
        XCTAssertFalse(model.canEnterMain)
        XCTAssertFalse(model.requiresTerms)
    }

    func testLoadedAcceptedProfileCanEnterMain() async {
        let model = ProfileGateModel()

        await model.load { Self.profile(termsAcceptedAt: "2026-08-22T12:00:00Z") }

        XCTAssertTrue(model.canEnterMain)
        XCTAssertFalse(model.requiresTerms)
    }

    func testLoadedUnacceptedProfileRequiresTerms() async {
        let model = ProfileGateModel()

        await model.load { Self.profile(termsAcceptedAt: nil) }

        XCTAssertFalse(model.canEnterMain)
        XCTAssertTrue(model.requiresTerms)
    }

    func testFailureCanRetrySuccessfully() async {
        let model = ProfileGateModel()
        var attempts = 0
        let load: () async throws -> UserProfile = {
            attempts += 1
            if attempts == 1 { throw TestError.failed }
            return Self.profile(termsAcceptedAt: "2026-08-22T12:00:00Z")
        }

        await model.load(load)
        guard case .failed = model.state else {
            return XCTFail("expected failed state")
        }

        await model.load(load)

        XCTAssertEqual(attempts, 2)
        XCTAssertTrue(model.canEnterMain)
    }

    func testRevalidationKeepsLoadedProfileWhileRequestIsInFlight() async {
        let model = ProfileGateModel()
        await model.load { Self.profile(termsAcceptedAt: "2026-08-22T12:00:00Z") }

        let started = expectation(description: "revalidation started")
        let finish = expectation(description: "allow revalidation to finish")
        let task = Task {
            await model.load {
                started.fulfill()
                await fulfillment(of: [finish])
                return Self.profile(termsAcceptedAt: "2026-08-22T12:00:00Z")
            }
        }

        await fulfillment(of: [started])
        XCTAssertTrue(model.canEnterMain)
        finish.fulfill()
        await task.value
    }

    func testFailureCanSignOut() async {
        let model = ProfileGateModel()
        var didSignOut = false

        await model.load { throw TestError.failed }
        await model.signOut { didSignOut = true }

        XCTAssertTrue(didSignOut)
        guard case .loading = model.state else {
            return XCTFail("expected loading state after sign out")
        }
    }

    func testAcceptTermsPostsWithoutCallerBodyAndDecodesProfile() async throws {
        defer { TermsURLProtocolMock.requestHandler = nil }
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [TermsURLProtocolMock.self]
        let client = APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))

        TermsURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/user-profile/accept-terms")
            XCTAssertEqual(request.httpMethod, "POST")
            XCTAssertNil(request.httpBody)
            let response = HTTPURLResponse(
                url: try XCTUnwrap(request.url),
                statusCode: 200,
                httpVersion: nil,
                headerFields: ["Content-Type": "application/json"]
            )!
            let body = #"{"id":"00000000-0000-0000-0000-000000000001","name":"Test","email":"test@example.com","role":"user","created_at":"2026-08-22T00:00:00Z","terms_accepted_at":"2026-08-22T12:00:00Z"}"#
            return (response, Data(body.utf8))
        }

        let profile = try await client.acceptTerms()

        XCTAssertEqual(profile.termsAcceptedAt, "2026-08-22T12:00:00Z")
    }

    private static func profile(termsAcceptedAt: String?) -> UserProfile {
        UserProfile(
            id: UUID(uuidString: "00000000-0000-0000-0000-000000000001")!,
            name: "Test",
            email: "test@example.com",
            role: .user,
            createdAt: "2026-08-22T00:00:00Z",
            termsAcceptedAt: termsAcceptedAt,
            suspendedAt: nil,
            suspensionReason: nil
        )
    }

    private enum TestError: Error {
        case failed
    }
}

private final class TermsURLProtocolMock: URLProtocol {
    static var requestHandler: ((URLRequest) throws -> (HTTPURLResponse, Data))?

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let handler = Self.requestHandler else {
            XCTFail("TermsURLProtocolMock.requestHandler was not set")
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
