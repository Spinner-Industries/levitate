import XCTest
import UIKit
import AuthKit
@testable import Levitate

@MainActor
final class BugReportTests: XCTestCase {
    private let jpeg = Data([0xFF, 0xD8, 0xFF, 0xE0, 0x01, 0x02])
    private let openedAt = Date(timeIntervalSince1970: 1_800_000_000)

    private func report(screenshot: Data? = nil, log: [DiagnosticsEntry] = []) -> BugReport {
        BugReport.make(description: "  The rest timer froze.  ", screenshot: screenshot,
                       log: log, screen: "WorkoutMode", now: openedAt)
    }

    // MARK: - Description

    func testDescriptionMustBeTenToFourThousandCharactersTrimmed() {
        XCTAssertFalse(BugReport.isValidDescription(""))
        XCTAssertFalse(BugReport.isValidDescription("   123456789   "))
        XCTAssertTrue(BugReport.isValidDescription("  1234567890  "))
        XCTAssertTrue(BugReport.isValidDescription(String(repeating: "a", count: 4000)))
        XCTAssertFalse(BugReport.isValidDescription(String(repeating: "a", count: 4001)))
    }

    func testDescriptionLengthCountsCodePointsLikeTheAPI() {
        // A flag is one character but two code points; a family emoji is five
        // code points joined into one character.
        XCTAssertEqual(BugReport.descriptionLength("🇺🇸"), 2)
        XCTAssertEqual(BugReport.descriptionLength("👨‍👩‍👧"), 5)
        XCTAssertTrue(BugReport.isValidDescription(String(repeating: "🇺🇸", count: 2000)))
        XCTAssertFalse(BugReport.isValidDescription(String(repeating: "🇺🇸", count: 2001)))
        XCTAssertFalse(BugReport.isValidDescription(String(repeating: "👨‍👩‍👧", count: 801)))
    }

    func testTruncatedDescriptionKeepsWholeCharactersWithinTheLimit() {
        let cut = BugReport.truncatedDescription("a" + String(repeating: "🇺🇸", count: 2000))
        XCTAssertEqual(BugReport.descriptionLength(cut), 3999)
        XCTAssertEqual(cut.last, "🇺🇸")
        XCTAssertTrue(BugReport.isValidDescription(cut))
    }

    func testMakeTrimsAndFillsDeviceFields() {
        let made = report()
        XCTAssertEqual(made.description, "The rest timer froze.")
        XCTAssertEqual(made.screen, "WorkoutMode")
        XCTAssertEqual(made.createdAt, openedAt)
        XCTAssertFalse(made.osVersion.isEmpty)
        XCTAssertFalse(made.deviceModel.isEmpty)
        XCTAssertTrue(["staging", "production"].contains(made.environment))
        XCTAssertNotEqual(made.id, report().id, "every report gets its own id")
    }

    // MARK: - Encoding

    func testEncodesTheAPIBody() throws {
        let entry = DiagnosticsEntry(at: openedAt, kind: .request, method: "GET", path: "/workouts/:id",
                                     status: 500, requestID: "req-1", durationMs: 120)
        let made = report(screenshot: jpeg, log: [entry])
        let body = try XCTUnwrap(JSONSerialization.jsonObject(with: BugReport.encoder.encode(made)) as? [String: Any])

        XCTAssertEqual(body["description"] as? String, "The rest timer froze.")
        XCTAssertEqual(body["screen"] as? String, "WorkoutMode")
        XCTAssertNotNil(body["app_version"] as? String)
        XCTAssertNotNil(body["os_version"] as? String)
        XCTAssertNotNil(body["device_model"] as? String)
        XCTAssertEqual(body["screenshot"] as? String, jpeg.base64EncodedString())
        let log = try XCTUnwrap(body["log"] as? [[String: Any]])
        XCTAssertEqual(log.first?["request_id"] as? String, "req-1")
        XCTAssertEqual(log.first?["at"] as? String, "2027-01-15T08:00:00Z")
    }

    func testOmitsARemovedScreenshot() throws {
        let body = try XCTUnwrap(JSONSerialization.jsonObject(with: BugReport.encoder.encode(report())) as? [String: Any])
        XCTAssertNil(body["screenshot"])
    }

    func testRoundTripsThroughTheQueueFile() throws {
        let made = report(screenshot: jpeg, log: [DiagnosticsEntry(at: openedAt, kind: .screen, screen: "Home")])
        let decoded = try BugReport.decoder.decode(BugReport.self, from: BugReport.encoder.encode(made))
        XCTAssertEqual(decoded, made)
    }

    // MARK: - What's included

    func testIncludedItemsListEverythingSent() {
        let items = report(screenshot: jpeg, log: [DiagnosticsEntry(at: openedAt, kind: .screen, screen: "Home")]).includedItems
        XCTAssertEqual(items.map { $0.label }, ["App version", "iOS version", "Device", "Environment", "Screen", "Time",
                                            "Screenshot", "Diagnostics log"])
        XCTAssertEqual(items.first { $0.label == "Screen" }?.value, "WorkoutMode")
        XCTAssertEqual(items.first { $0.label == "Screenshot" }?.value, "Included")
        XCTAssertEqual(items.first { $0.label == "Diagnostics log" }?.value, "1 entry")
        XCTAssertEqual(report().includedItems.first { $0.label == "Screenshot" }?.value, "Not included")
    }

    func testLogEntrySummaries() {
        XCTAssertEqual(DiagnosticsEntry(at: openedAt, kind: .screen, screen: "Home").summary, "Opened Home")
        XCTAssertEqual(
            DiagnosticsEntry(at: openedAt, kind: .request, method: "GET", path: "/workouts/:id",
                             status: 500, requestID: "req-1", durationMs: 120).summary,
            "GET /workouts/:id → 500 · 120 ms · req-1")
        XCTAssertEqual(
            DiagnosticsEntry(at: openedAt, kind: .request, method: "POST", path: "/workout-logs",
                             error: "url_error_-1009").summary,
            "POST /workout-logs → url_error_-1009")
        XCTAssertEqual(
            DiagnosticsEntry(at: openedAt, kind: .decode, method: "GET", path: "/home",
                             error: "keyNotFound HomeResponse at cards").summary,
            "Couldn't read GET /home: keyNotFound HomeResponse at cards")
        XCTAssertEqual(
            DiagnosticsEntry(at: openedAt, kind: .sync, error: "http_503", operation: "workout_log.save").summary,
            "workout_log.save failed: http_503")
        XCTAssertEqual(
            DiagnosticsEntry(at: openedAt, kind: .audio, error: "NSOSStatusErrorDomain_561017449",
                             operation: "workout_sound.start").summary,
            "Couldn't play workout_sound.start: NSOSStatusErrorDomain_561017449")
    }

    // MARK: - Screenshot

    func testScreenshotIsAJPEGWithTheLongEdgeCapped() throws {
        let image = UIGraphicsImageRenderer(size: CGSize(width: 1000, height: 2000),
                                            format: { let f = UIGraphicsImageRendererFormat(); f.scale = 1; return f }())
            .image { context in
                UIColor.systemBlue.setFill()
                context.fill(CGRect(x: 0, y: 0, width: 1000, height: 2000))
            }
        let data = try XCTUnwrap(BugReportScreenshot.encode(image))
        XCTAssertEqual(Array(data.prefix(3)), [0xFF, 0xD8, 0xFF])
        XCTAssertLessThanOrEqual(data.count, BugReportScreenshot.maxBytes)
        let decoded = try XCTUnwrap(UIImage(data: data))
        XCTAssertEqual(decoded.size.height * decoded.scale, 1280)
        XCTAssertEqual(decoded.size.width * decoded.scale, 640)
    }

    func testScreenshotOverTheByteLimitIsDropped() {
        let image = UIGraphicsImageRenderer(size: CGSize(width: 200, height: 200)).image { context in
            UIColor.red.setFill()
            context.fill(CGRect(x: 0, y: 0, width: 200, height: 200))
        }
        XCTAssertNil(BugReportScreenshot.encode(image, maxBytes: 10))
    }

    // MARK: - Sheet

    func testSheetPhaseAfterEachOutcome() {
        XCTAssertEqual(BugReportSheetPhase.after(.sent), .thanks(queued: false))
        XCTAssertEqual(BugReportSheetPhase.after(.queued), .thanks(queued: true))
        XCTAssertEqual(BugReportSheetPhase.after(.limitReached), .editing(notice: BugReportSheetPhase.limitNotice))
        XCTAssertEqual(BugReportSheetPhase.after(.rejected), .editing(notice: BugReportSheetPhase.rejectedNotice))
        XCTAssertTrue(BugReportSheetPhase.limitNotice.contains("tomorrow"))
        // The sheet's footer says what the privacy policy says.
        XCTAssertTrue(BugReportSheetPhase.privacyNote.contains("linked to your account"))
        XCTAssertTrue(BugReportSheetPhase.privacyNote.contains("Anthropic"))
        XCTAssertTrue(BugReportSheetPhase.privacyNote.contains("90 days"))
    }

    // MARK: - API

    func testSubmitPutsTheReportUnderItsID() async throws {
        defer { BugReportURLProtocolMock.requestHandler = nil }
        let made = report(screenshot: jpeg)
        let json = try BugReport.encoder.encode(made)
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [BugReportURLProtocolMock.self]
        let client = APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))

        let id = made.id.uuidString.lowercased()
        BugReportURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.httpMethod, "PUT")
            XCTAssertEqual(request.url?.path, "/bug-reports/\(id)")
            XCTAssertEqual(request.value(forHTTPHeaderField: "Content-Type"), "application/json")
            return (201, #"{"id":"\#(id)","created_at":"2027-01-15T08:00:00Z"}"#)
        }
        try await client.submitBugReport(id: made.id, json: json)
    }

    func testSubmitSurfacesTheDailyLimit() async throws {
        defer { BugReportURLProtocolMock.requestHandler = nil }
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [BugReportURLProtocolMock.self]
        let client = APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))
        BugReportURLProtocolMock.requestHandler = { _ in (429, "bug report limit reached; try again tomorrow") }

        do {
            try await client.submitBugReport(id: UUID(), json: Data("{}".utf8))
            XCTFail("expected a 429")
        } catch APIError.httpError(let status, _) {
            XCTAssertEqual(status, 429)
            XCTAssertEqual(BugReportQueue.outcome(forStatus: status), .limitReached)
        }
    }
}

private final class BugReportURLProtocolMock: URLProtocol {
    static var requestHandler: ((URLRequest) throws -> (Int, String))?

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let handler = Self.requestHandler else {
            XCTFail("BugReportURLProtocolMock.requestHandler was not set")
            return
        }
        do {
            let (status, body) = try handler(request)
            let response = HTTPURLResponse(url: request.url!, statusCode: status, httpVersion: nil,
                                           headerFields: ["Content-Type": "application/json"])!
            client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
            client?.urlProtocol(self, didLoad: Data(body.utf8))
            client?.urlProtocolDidFinishLoading(self)
        } catch {
            client?.urlProtocol(self, didFailWithError: error)
        }
    }

    override func stopLoading() {}
}
