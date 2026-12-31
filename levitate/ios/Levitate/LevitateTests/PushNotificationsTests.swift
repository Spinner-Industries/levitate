import AuthKit
import XCTest
import UserNotifications
@testable import Levitate

/// Push: permission asked once after a social action, the token
/// uploaded while signed in and removed on sign-out, a tapped payload turned
/// into a route, and the preferences' wire format.
@MainActor
final class PushNotificationsTests: XCTestCase {

    private final class FakeCenter: PushNotificationCenter {
        var status: UNAuthorizationStatus = .notDetermined
        var grants = true
        var authorizationRequests = 0

        func authorizationStatus() async -> UNAuthorizationStatus { status }
        func requestAuthorization(options: UNAuthorizationOptions) async throws -> Bool {
            authorizationRequests += 1
            status = grants ? .authorized : .denied
            return grants
        }
    }

    private final class FakeDevices: PushDeviceSource {
        var registered: [(token: String, environment: String, bundleID: String?)] = []
        var unregistered: [String] = []

        func register(token: String, environment: String, bundleID: String?) async throws {
            registered.append((token, environment, bundleID))
        }
        func unregister(token: String) async throws {
            unregistered.append(token)
        }
    }

    private final class FakePrefs: NotificationPrefsSource {
        var prefs = NotificationPrefs.allOn
        var fails = false

        func fetch() async throws -> NotificationPrefs { prefs }
        func set(_ group: NotificationPrefs.Group, _ on: Bool) async throws -> NotificationPrefs {
            if fails { throw URLError(.notConnectedToInternet) }
            prefs[group] = on
            return prefs
        }
    }

    private let center = FakeCenter()
    private let devices = FakeDevices()
    private var remoteRegistrations = 0
    private var signedIn = true
    /// Fresh per test, so "asked once" starts unasked.
    private lazy var defaults = UserDefaults(suiteName: "PushNotificationsTests-\(UUID().uuidString)")!

    private func makePush() -> PushNotifications {
        PushNotifications(center: center, devices: devices,
                          registerForRemote: { [unowned self] in remoteRegistrations += 1 },
                          isSignedIn: { [unowned self] in signedIn },
                          defaults: defaults)
    }

    // MARK: - Permission

    func testTheFirstSocialActionAsksOnceAndRegisters() async {
        let push = makePush()
        await push.askAfterSocialAction()
        await push.askAfterSocialAction()

        XCTAssertEqual(center.authorizationRequests, 1)
        XCTAssertEqual(remoteRegistrations, 1)
    }

    func testARefusalIsNotAskedAgainAndDoesNotRegister() async {
        center.grants = false
        await makePush().askAfterSocialAction()
        await makePush().askAfterSocialAction()

        XCTAssertEqual(center.authorizationRequests, 1, "asked once, even across launches")
        XCTAssertEqual(remoteRegistrations, 0)
    }

    func testAlreadyAuthorizedRegistersWithoutAsking() async {
        center.status = .authorized
        await makePush().askAfterSocialAction()

        XCTAssertEqual(center.authorizationRequests, 0)
        XCTAssertEqual(remoteRegistrations, 1)
    }

    func testRegisterIfAuthorizedOnlyRegistersWithPermission() async {
        let push = makePush()
        await push.registerIfAuthorized()
        XCTAssertEqual(remoteRegistrations, 0)

        center.status = .authorized
        await push.registerIfAuthorized()
        XCTAssertEqual(remoteRegistrations, 1)
        XCTAssertEqual(center.authorizationRequests, 0)
    }

    func testDisabledDoesNothing() async {
        let push = PushNotifications(center: nil, devices: devices, registerForRemote: { [unowned self] in remoteRegistrations += 1 },
                                     isSignedIn: { true }, defaults: defaults)
        await push.askAfterSocialAction()
        await push.registerIfAuthorized()

        XCTAssertEqual(center.authorizationRequests, 0)
        XCTAssertEqual(remoteRegistrations, 0)
    }

    // MARK: - Token

    func testTheTokenUploadsAsHexWhileSignedIn() async {
        let push = makePush()
        await push.didRegister(deviceToken: Data([0x0a, 0xff, 0x00, 0x42]))

        XCTAssertEqual(devices.registered.count, 1)
        XCTAssertEqual(devices.registered.first?.token, "0aff0042")
        XCTAssertEqual(devices.registered.first?.environment, PushTokens.environment)
        XCTAssertNotNil(Bundle.main.bundleIdentifier)
        XCTAssertEqual(devices.registered.first?.bundleID, Bundle.main.bundleIdentifier)
    }

    func testTheRegistrationRequestCarriesTheBundleIdentifier() async throws {
        let body = try await registrationBody(bundleID: "com.example.fork")
        XCTAssertEqual(body, ["environment": "sandbox", "bundle_id": "com.example.fork"])
    }

    func testARegistrationWithoutABundleIdentifierSendsNone() async throws {
        let body = try await registrationBody(bundleID: nil)
        XCTAssertEqual(body, ["environment": "sandbox"])
    }

    /// The body `registerDevice` sends.
    private func registrationBody(bundleID: String?) async throws -> [String: String] {
        var body: [String: String] = [:]
        defer { PushNotificationsURLProtocolMock.requestHandler = nil }
        PushNotificationsURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.httpMethod, "PUT")
            XCTAssertEqual(request.url?.path, "/devices/0aff")
            body = try Self.jsonBody(from: request)
            let response = HTTPURLResponse(url: request.url!, statusCode: 200, httpVersion: nil,
                                           headerFields: ["Content-Type": "application/json"])!
            return (response, Data(#"{"token": "0aff", "environment": "sandbox"}"#.utf8))
        }
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [PushNotificationsURLProtocolMock.self]
        let client = APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))
        try await client.registerDevice(token: "0aff", environment: "sandbox", bundleID: bundleID)
        return body
    }

    private static func jsonBody(from request: URLRequest) throws -> [String: String] {
        var data = request.httpBody ?? Data()
        if data.isEmpty, let stream = request.httpBodyStream {
            stream.open()
            defer { stream.close() }
            var buffer = [UInt8](repeating: 0, count: 4096)
            while stream.hasBytesAvailable {
                let n = stream.read(&buffer, maxLength: buffer.count)
                if n <= 0 { break }
                data.append(buffer, count: n)
            }
        }
        return try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: String])
    }

    func testTheTokenWaitsWhileSignedOut() async {
        signedIn = false
        let push = makePush()
        await push.didRegister(deviceToken: Data([0x01]))

        XCTAssertTrue(devices.registered.isEmpty)
        XCTAssertEqual(push.token, "01", "kept for the next sign-in")
    }

    func testSignOutRemovesTheToken() async {
        let push = makePush()
        await push.unregister()
        XCTAssertTrue(devices.unregistered.isEmpty, "no token yet, nothing to remove")

        await push.didRegister(deviceToken: Data([0xab, 0xcd]))
        await push.unregister()
        XCTAssertEqual(devices.unregistered, ["abcd"])
    }

    func testDebugBuildsUseTheSandbox() {
        #if DEBUG
        XCTAssertEqual(PushTokens.environment, "sandbox")
        #else
        XCTAssertEqual(PushTokens.environment, "production")
        #endif
    }

    // MARK: - Routes

    private let postID = UUID(uuidString: "00000000-0000-0000-0000-0000000000f1")!
    private let actorID = UUID(uuidString: "00000000-0000-0000-0000-000000000003")!

    func testEachKindRoutesToItsScreen() {
        let post = postID.uuidString.lowercased(), actor = actorID.uuidString.lowercased()
        let cases: [([String: String], NotificationRoute?)] = [
            (["kind": "fist_bump", "post_id": post, "actor_id": actor], .post(postID)),
            (["kind": "comment", "post_id": post, "comment_id": "c1", "actor_id": actor], .post(postID)),
            (["kind": "follow_request", "follow_id": "f1", "actor_id": actor], .followRequests),
            (["kind": "new_follower", "follow_id": "f1", "actor_id": actor], .profile(actorID)),
            (["kind": "follow_accepted", "follow_id": "f1", "actor_id": actor], .profile(actorID)),
            (["kind": "workout_share", "share_id": "s1", "actor_id": actor], .shareInbox),
            (["kind": "coach_message", "relationship_id": "r1", "message_id": "m1", "actor_id": actor], .coachConversation("r1")),
            (["kind": "user_report", "report_id": "r1", "report_type": "comment", "actor_id": actor], .userReports),
            (["kind": "user_blocked", "blocked_user_id": "u1", "block_count": "2", "actor_id": actor], .userReports),
            (["kind": "comment", "actor_id": actor], nil),
            (["kind": "new_follower", "actor_id": "not-a-uuid"], nil),
            (["kind": "coach_message"], nil),
            (["kind": "something_new"], nil),
            ([:], nil),
        ]
        for (payload, expected) in cases {
            XCTAssertEqual(NotificationRoute(payload: payload), expected, "\(payload)")
        }
    }

    func testHandlingAPayloadSetsThePendingRoute() {
        let push = makePush()
        push.handle(payload: ["kind": "rest-over"])
        XCTAssertNil(push.pendingRoute, "a local notification is not a route")

        push.handle(payload: ["kind": "workout_share", "share_id": "s1"])
        XCTAssertEqual(push.pendingRoute, .shareInbox)
    }

    func testStringPayloadKeepsOnlyStrings() {
        let userInfo: [AnyHashable: Any] = ["kind": "comment", "post_id": "p", "aps": ["alert": ["body": "x"]], 7: "seven"]
        XCTAssertEqual(PushNotifications.stringPayload(userInfo), ["kind": "comment", "post_id": "p"])
    }

    func testTheLaunchArgumentPayloadRoutes() {
        let post = postID.uuidString.lowercased()
        let argument = PushNotifications.payloadArgumentPrefix + #"{"kind":"comment","post_id":"\#(post)"}"#
        XCTAssertEqual(PushNotifications.launchPayload(arguments: ["--ui-testing", argument]), ["kind": "comment", "post_id": post])
        XCTAssertNil(PushNotifications.launchPayload(arguments: ["--ui-testing"]))
        XCTAssertNil(PushNotifications.launchPayload(arguments: [PushNotifications.payloadArgumentPrefix + "not json"]))
    }

    // MARK: - Preferences

    func testPrefsDecodeAndEncodeTheAPIsKeys() throws {
        let json = #"{"follows":true,"fist_bumps":false,"comments":true,"shares":false,"coach_messages":true}"#
        let prefs = try JSONDecoder().decode(NotificationPrefs.self, from: Data(json.utf8))
        XCTAssertEqual(prefs, NotificationPrefs(follows: true, fistBumps: false, comments: true, shares: false, coachMessages: true))

        let change = NotificationPrefs.Group.fistBumps.change(true)
        let encoded = try JSONSerialization.jsonObject(with: JSONEncoder().encode(change)) as? [String: Bool]
        XCTAssertEqual(encoded, ["fist_bumps": true])
    }

    func testPrefsGroupsReadAndWrite() {
        var prefs = NotificationPrefs.allOn
        prefs[.comments] = false
        XCTAssertFalse(prefs.comments)
        XCTAssertFalse(prefs[.comments])
        XCTAssertTrue(prefs[.follows])
    }

    /// Every push group shows for everyone, coach messages included.
    func testEveryGroupIsOffered() {
        XCTAssertEqual(NotificationPrefs.Group.allCases, [.follows, .fistBumps, .comments, .shares, .coachMessages])
    }

    func testThePrefsModelSavesAToggleAndRevertsAFailure() async {
        let source = FakePrefs()
        let model = NotificationPrefsModel(source: source)
        await model.load()
        XCTAssertEqual(model.prefs, .allOn)

        await model.set(.shares, false)
        XCTAssertEqual(model.prefs?.shares, false)
        XCTAssertFalse(source.prefs.shares)

        source.fails = true
        await model.set(.follows, false)
        XCTAssertEqual(model.prefs?.follows, true, "put back after a failure")
        XCTAssertNotNil(model.errorMessage)
    }
}

private final class PushNotificationsURLProtocolMock: URLProtocol {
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
