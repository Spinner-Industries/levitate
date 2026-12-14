import XCTest
import Foundation
import AuthKit
@testable import Levitate

@MainActor
final class DiagnosticsLogTests: XCTestCase {
    private var clock = Date(timeIntervalSince1970: 1_800_000_000)
    private let directory = FileManager.default.temporaryDirectory
        .appendingPathComponent("diagnostics-\(UUID().uuidString)")

    private func makeLog() -> DiagnosticsLog {
        addTeardownBlock { [directory] in try? FileManager.default.removeItem(at: directory) }
        return DiagnosticsLog(fileURL: directory.appendingPathComponent("log.json"), now: { [unowned self] in self.clock })
    }

    private func failure(
        _ url: String,
        method: String = "GET",
        requestID: String? = "req-1",
        reason: APIRequestFailure.Reason = .http(status: 500)
    ) -> APIRequestFailure {
        APIRequestFailure(method: method, url: URL(string: url)!, requestID: requestID, duration: 0.25, reason: reason)
    }

    // MARK: - Redaction

    func testRedactedPathTemplatesIDsAndDropsQuery() {
        let id = "3F2504E0-4F89-11D3-9A0C-0305E82C3301"
        XCTAssertEqual(
            DiagnosticsLog.redactedPath(URL(string: "https://api.test/levitate/v1/workouts/\(id)/sets/42?token=secret&q=bench#frag")!),
            "/levitate/v1/workouts/:id/sets/:id"
        )
        XCTAssertEqual(
            DiagnosticsLog.redactedPath(URL(string: "https://api.test/levitate/v1/workouts/\(id.lowercased())")!),
            "/levitate/v1/workouts/:id"
        )
    }

    func testRedactedPathKeepsRouteWordsAndTemplatesEverythingElse() {
        XCTAssertEqual(DiagnosticsLog.redactedPath(URL(string: "https://api.test/levitate/v1/e1rm/history")!),
                       "/levitate/v1/e1rm/history")
        // Percent-encoded text, mixed case, emails and long hex all go.
        XCTAssertEqual(DiagnosticsLog.redactedPath(URL(string: "https://api.test/users/Jane%20Doe/coach@example.com/0123456789abcdef0123")!),
                       "/users/:id/:id/:id")
    }

    func testDescribeKeepsCodesNotMessages() {
        XCTAssertEqual(DiagnosticsLog.describe(APIError.httpError(500, "user wrote: my secret note")), "http_500")
        XCTAssertEqual(DiagnosticsLog.describe(APIError.conflict("Name \"Jane's workout\" exists")), "http_409")
        XCTAssertEqual(DiagnosticsLog.describe(URLError(.notConnectedToInternet)), "url_error_-1009")
        let decoding = DecodingError.dataCorrupted(.init(codingPath: [], debugDescription: "Invalid value 'secret'"))
        XCTAssertEqual(DiagnosticsLog.describe(decoding), "decoding_data_corrupted")
    }

    func testRequestFailureEntryHoldsOnlyRedactedFields() throws {
        let log = makeLog()
        log.record(failure("https://api.test/levitate/v1/workout-logs/99?gym=home", method: "POST"))

        let entry = try XCTUnwrap(log.entries.first)
        XCTAssertEqual(entry.kind, .request)
        XCTAssertEqual(entry.method, "POST")
        XCTAssertEqual(entry.path, "/levitate/v1/workout-logs/:id")
        XCTAssertEqual(entry.status, 500)
        XCTAssertEqual(entry.requestID, "req-1")
        XCTAssertEqual(entry.durationMs, 250)

        let json = try XCTUnwrap(String(data: log.encodedLog(), encoding: .utf8))
        XCTAssertTrue(json.contains("\"request_id\":\"req-1\""), json)
        XCTAssertTrue(json.contains("\"duration_ms\":250"), json)
        XCTAssertFalse(json.contains("gym"), json)
        XCTAssertFalse(json.contains("api.test"), json)
    }

    func testTransportAndDecodeFailures() throws {
        let log = makeLog()
        log.record(failure("https://api.test/home", reason: .transport(code: URLError.timedOut.rawValue)))
        log.record(failure("https://api.test/home", reason: .decoding(
            .init(kind: "keyNotFound", type: "HomeResponse", codingPath: ["cards", "0", "title"]))))

        let entries = log.entries
        XCTAssertEqual(entries.count, 2)
        XCTAssertEqual(entries[0].kind, .request)
        XCTAssertNil(entries[0].status)
        XCTAssertEqual(entries[0].error, "url_error_-1001")
        XCTAssertEqual(entries[1].kind, .decode)
        XCTAssertEqual(entries[1].error, "keyNotFound HomeResponse at cards.0.title")
    }

    func testSyncErrorKeepsOperationAndCodeOnly() throws {
        let log = makeLog()
        log.recordSyncError("workout_log.save", error: APIError.httpError(503, "Session notes: felt dizzy"))

        let entry = try XCTUnwrap(log.entries.first)
        XCTAssertEqual(entry.kind, .sync)
        XCTAssertEqual(entry.operation, "workout_log.save")
        XCTAssertEqual(entry.error, "http_503")
        XCTAssertFalse(String(data: log.encodedLog(), encoding: .utf8)!.contains("dizzy"))
    }

    func testScreenBreadcrumbsTrackCurrentScreen() {
        let log = makeLog()
        XCTAssertNil(log.currentScreen)
        log.recordScreen("Home")
        log.recordScreen("WorkoutMode")
        XCTAssertEqual(log.currentScreen, "WorkoutMode")
        XCTAssertEqual(log.entries.map(\.screen), ["Home", "WorkoutMode"])
    }

    // MARK: - Limits

    func testKeepsNewestEntriesUpToTheCountLimit() {
        let log = makeLog()
        for i in 0..<(DiagnosticsLog.maxEntries + 50) {
            log.record(failure("https://api.test/workouts", requestID: "req-\(i)"))
        }
        let entries = log.entries
        XCTAssertEqual(entries.count, DiagnosticsLog.maxEntries)
        XCTAssertEqual(entries.first?.requestID, "req-50")
        XCTAssertEqual(entries.last?.requestID, "req-249")
    }

    func testDropsEntriesOlderThanThirtyMinutes() {
        let log = makeLog()
        log.recordScreen("Home")
        clock.addTimeInterval(20 * 60)
        log.recordScreen("Profile")
        clock.addTimeInterval(11 * 60)

        XCTAssertEqual(log.entries.map(\.screen), ["Profile"])
        // The breadcrumb still names the screen the user is on.
        XCTAssertEqual(log.currentScreen, "Profile")
    }

    func testStaysUnderTheByteLimit() {
        let log = makeLog()
        let longPath = "https://api.test/" + Array(repeating: "segment", count: 40).joined(separator: "/")
        for i in 0..<DiagnosticsLog.maxEntries {
            log.record(failure(longPath, requestID: String(repeating: "r", count: 120) + "\(i)"))
        }
        XCTAssertLessThanOrEqual(log.encodedLog().count, DiagnosticsLog.maxBytes)
        XCTAssertLessThan(log.entries.count, DiagnosticsLog.maxEntries)
        XCTAssertEqual(log.entries.last?.requestID, String(repeating: "r", count: 120) + "199")
    }

    func testCapsLongFields() throws {
        let log = makeLog()
        let longPath = "https://api.test/" + Array(repeating: "segment", count: 60).joined(separator: "/")
        log.record(failure(longPath, requestID: String(repeating: "r", count: 500)))
        let entry = try XCTUnwrap(log.entries.first)
        XCTAssertEqual(entry.path?.count, DiagnosticsLog.maxFieldLength)
        XCTAssertEqual(entry.requestID?.count, DiagnosticsLog.maxFieldLength)
    }

    // MARK: - File mirror

    func testSurvivesARelaunch() {
        let log = makeLog()
        log.recordScreen("WorkoutMode")
        log.record(failure("https://api.test/workout-logs"))

        let relaunched = makeLog()
        XCTAssertEqual(relaunched.entries.map(\.kind), [.screen, .request])
        XCTAssertEqual(relaunched.currentScreen, "WorkoutMode")
    }

    func testRelaunchDropsStaleEntries() {
        makeLog().recordScreen("Home")
        clock.addTimeInterval(31 * 60)
        XCTAssertTrue(makeLog().entries.isEmpty)
    }

    func testEncodedLogIsAJSONArray() throws {
        let log = makeLog()
        XCTAssertEqual(String(data: log.encodedLog(), encoding: .utf8), "[]")
        log.recordScreen("Home")
        let decoded = try JSONSerialization.jsonObject(with: log.encodedLog()) as? [[String: Any]]
        XCTAssertEqual(decoded?.first?["kind"] as? String, "screen")
        XCTAssertEqual(decoded?.first?["screen"] as? String, "Home")
    }
}

/// The AuthKit hook that feeds the log: `APIClient` reports failed requests
/// and decode failures, with the request ID, and nothing for a success.
final class APIRequestFailureObserverTests: XCTestCase {
    private final class Box: @unchecked Sendable {
        private let lock = NSLock()
        private var stored: [APIRequestFailure] = []
        func append(_ failure: APIRequestFailure) { lock.withLock { stored.append(failure) } }
        var failures: [APIRequestFailure] { lock.withLock { stored } }
    }

    private struct Item: Decodable { let name: String }

    private func client(status: Int, body: String) -> APIClient {
        FailureURLProtocolMock.status = status
        FailureURLProtocolMock.body = Data(body.utf8)
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [FailureURLProtocolMock.self]
        return APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration),
                         appVersion: "1.1.0", appBuild: "700")
    }

    private func observe() -> Box {
        let box = Box()
        AuthKit.requestFailureObserver = { box.append($0) }
        addTeardownBlock { AuthKit.requestFailureObserver = nil }
        return box
    }

    func testReportsHTTPFailureWithEchoedRequestID() async {
        let box = observe()
        let api = client(status: 500, body: #"{"error":"boom"}"#)
        let _: Item? = try? await api.get("/workouts/abc?q=1")

        XCTAssertEqual(box.failures.count, 1)
        let failure = box.failures.first
        XCTAssertEqual(failure?.method, "GET")
        XCTAssertEqual(failure?.reason, .http(status: 500))
        XCTAssertEqual(failure?.requestID, "echoed-id")
        XCTAssertNotNil(failure?.duration)
    }

    func testReportsDecodeFailureByKeyNotValue() async {
        let box = observe()
        let api = client(status: 200, body: #"{"title":"private text"}"#)
        let _: Item? = try? await api.get("/items/1")

        guard case .decoding(let decoding)? = box.failures.first?.reason else {
            return XCTFail("want a decoding failure, got \(box.failures)")
        }
        XCTAssertEqual(decoding.kind, "keyNotFound")
        XCTAssertEqual(decoding.codingPath, ["name"])
        XCTAssertFalse("\(decoding)".contains("private text"))
    }

    func testSuccessIsNotReported() async throws {
        let box = observe()
        let api = client(status: 200, body: #"{"name":"ok"}"#)
        let item: Item = try await api.get("/items/1")
        XCTAssertEqual(item.name, "ok")
        XCTAssertTrue(box.failures.isEmpty)
    }
}

private final class FailureURLProtocolMock: URLProtocol {
    static var status = 200
    static var body = Data()

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        let response = HTTPURLResponse(
            url: request.url!, statusCode: Self.status, httpVersion: nil,
            headerFields: ["Content-Type": "application/json", "X-Request-Id": "echoed-id"]
        )!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Self.body)
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}
}
