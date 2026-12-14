import XCTest
import Foundation
import AuthKit
@testable import Levitate

@MainActor
final class AccountDeletionTests: XCTestCase {
    func testTransientFailurePreservesLocalStateAndAllowsRetry() async {
        var attempts = 0
        var teardownCount = 0
        let model = AccountDeletionModel(
            deleteAccount: {
                attempts += 1
                if attempts == 1 { throw APIError.httpError(503, "retry later") }
            },
            teardown: { teardownCount += 1 }
        )

        await model.delete()

        XCTAssertEqual(attempts, 1)
        XCTAssertEqual(teardownCount, 0)
        XCTAssertNotNil(model.errorMessage)

        await model.delete()

        XCTAssertEqual(attempts, 2)
        XCTAssertEqual(teardownCount, 1)
        XCTAssertNil(model.errorMessage)
    }

    func testMissingAppleCredentialRequestsReauthenticationThenRetries() async {
        var attempts = 0
        var teardownCount = 0
        let model = AccountDeletionModel(
            deleteAccount: {
                attempts += 1
                if attempts == 1 {
                    throw APIError.conflict("reauthenticate with Apple before retrying account deletion")
                }
            },
            teardown: { teardownCount += 1 }
        )

        await model.delete()

        XCTAssertTrue(model.needsAppleReauthentication)
        XCTAssertEqual(teardownCount, 0)

        await model.retryAfterAppleReauthentication()

        XCTAssertEqual(attempts, 2)
        XCTAssertFalse(model.needsAppleReauthentication)
        XCTAssertEqual(teardownCount, 1)
    }

    func testTeardownOnlyRunsAfterConfirmedDeletion() async {
        var deleted = false
        var teardownObservedDeletion = false
        let model = AccountDeletionModel(
            deleteAccount: { deleted = true },
            teardown: { teardownObservedDeletion = deleted }
        )

        await model.delete()

        XCTAssertTrue(teardownObservedDeletion)
    }

    func testSignOutClearsPersistedProfileEntitlementsAndAuthState() async {
        let defaults = UserDefaults.standard
        defaults.set(Data("profile".utf8), forKey: "userProfile_v3")
        let session = UserSession()
        let authManager = AuthManager.shared
        authManager.storeJWT("test-jwt")

        await session.signOut(authManager: authManager)

        XCTAssertNil(defaults.object(forKey: "userProfile_v3"))
        XCTAssertNil(session.profile)
        XCTAssertFalse(authManager.isSignedIn)
    }

    func testSessionSignOutPreservesPendingAppleNameForResume() async {
        let defaults = UserDefaults.standard
        let appleNameKey = AuthKit.config.keychainKey + ".appleProvidedName"
        defaults.set("First Sign-In Name", forKey: appleNameKey)
        defer { AuthManager.shared.clearAppleProvidedName() }

        let session = UserSession()
        await session.signOut(authManager: AuthManager.shared)

        XCTAssertEqual(AuthManager.shared.appleProvidedName, "First Sign-In Name")
    }
}

final class AppleAuthorizationCodeRequestTests: XCTestCase {
    override func setUp() {
        super.setUp()
        URLProtocolMock.requestHandler = nil
    }

    func testAppleSignInIncludesAuthorizationCode() async throws {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [URLProtocolMock.self]
        let session = URLSession(configuration: configuration)
        let client = APIClient(baseURL: "https://example.test", session: session)

        URLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/auth/apple")
            XCTAssertEqual(request.httpMethod, "POST")
            let body: Data
            if let httpBody = request.httpBody {
                body = httpBody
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
                body = streamedBody
            }
            let json = try XCTUnwrap(JSONSerialization.jsonObject(with: body) as? [String: String])
            XCTAssertEqual(json["identity_token"], "identity-token")
            XCTAssertEqual(json["authorization_code"], "one-time-code")
            let response = HTTPURLResponse(
                url: try XCTUnwrap(request.url),
                statusCode: 200,
                httpVersion: nil,
                headerFields: ["Content-Type": "application/json"]
            )!
            return (response, Data(#"{"token":"app-jwt"}"#.utf8))
        }

        let token = try await client.exchangeAppleToken(
            "identity-token",
            authorizationCode: "one-time-code"
        )

        XCTAssertEqual(token, "app-jwt")
    }
}

private final class URLProtocolMock: URLProtocol {
    static var requestHandler: ((URLRequest) throws -> (HTTPURLResponse, Data))?

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let handler = Self.requestHandler else {
            XCTFail("URLProtocolMock.requestHandler was not set")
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
