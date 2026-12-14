import XCTest
import Foundation
import AuthKit
@testable import Levitate

final class ExerciseFlaggingTests: XCTestCase {
    // MARK: Submit-enabled rule

    func testCategorySheetNeedsACategory() {
        XCTAssertFalse(FlagCatalogItemSheet.canSubmit(categories: CatalogFlagCategory.allCases, category: nil, note: ""))
        XCTAssertFalse(FlagCatalogItemSheet.canSubmit(categories: CatalogFlagCategory.allCases, category: nil, note: "bad video"))
    }

    func testCategoryOtherThanSomethingElseNeedsNoNote() {
        for category in CatalogFlagCategory.allCases where category != .other {
            XCTAssertTrue(FlagCatalogItemSheet.canSubmit(categories: CatalogFlagCategory.allCases, category: category, note: ""), category.rawValue)
        }
    }

    func testSomethingElseNeedsANote() {
        XCTAssertFalse(FlagCatalogItemSheet.canSubmit(categories: CatalogFlagCategory.allCases, category: .other, note: ""))
        XCTAssertFalse(FlagCatalogItemSheet.canSubmit(categories: CatalogFlagCategory.allCases, category: .other, note: "   \n"))
        XCTAssertTrue(FlagCatalogItemSheet.canSubmit(categories: CatalogFlagCategory.allCases, category: .other, note: "Shows a different lift"))
    }

    func testReasonOnlySheetStillNeedsAReason() {
        XCTAssertFalse(FlagCatalogItemSheet.canSubmit(categories: [], category: nil, note: " "))
        XCTAssertTrue(FlagCatalogItemSheet.canSubmit(categories: [], category: nil, note: "incorrect muscles"))
    }

    func testCategoryLabelsAndRawValues() {
        XCTAssertEqual(CatalogFlagCategory.allCases.map(\.rawValue),
                       ["wrong_video", "wrong_muscles", "wrong_name", "wrong_equipment", "duplicate", "other"])
        XCTAssertEqual(CatalogFlagCategory.allCases.map(\.label),
                       ["Wrong video", "Wrong muscles", "Wrong name", "Wrong equipment", "Duplicate", "Something else"])
    }

    // MARK: Flag action visibility

    func testFlagActionHiddenForCustomExercise() throws {
        XCTAssertTrue(ExerciseFlagging.canFlag(try exercise(isCustom: false)))
        XCTAssertFalse(ExerciseFlagging.canFlag(try exercise(isCustom: true)))
    }

    // MARK: flagExercise request

    func testFlagExerciseRequestBody() async throws {
        defer { ExerciseFlagURLProtocolMock.requestHandler = nil }
        let client = makeClient()

        ExerciseFlagURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.url?.path, "/exercises/ex-1/flag")
            XCTAssertEqual(request.httpMethod, "POST")
            let body = try Self.jsonBody(from: request)
            XCTAssertEqual(body["category"] as? String, "wrong_video")
            XCTAssertEqual(body["reason"] as? String, "")
            return Self.response(for: request, status: 201, body: Self.flagJSON)
        }

        let flag = try await client.flagExercise(id: "ex-1", category: .wrongVideo, reason: "")
        XCTAssertEqual(flag.itemType, "exercise")
    }

    func testFlagExerciseConflictThrowsConflict() async {
        defer { ExerciseFlagURLProtocolMock.requestHandler = nil }
        let client = makeClient()
        ExerciseFlagURLProtocolMock.requestHandler = { request in
            Self.response(for: request, status: 409, body: "")
        }

        do {
            try await client.flagExercise(id: "ex-1", category: .other, reason: "Shows a different lift")
            XCTFail("expected flagExercise to throw")
        } catch APIError.conflict {
        } catch {
            XCTFail("unexpected error: \(error)")
        }
    }

    // MARK: Helpers

    private static let flagJSON = #"""
    {"id": "flag-1", "item_type": "exercise", "item_id": "ex-1", "flagged_by": "user-1", "category": "wrong_video",
     "reason": "", "status": "open", "created_at": "2026-10-23T00:00:00Z", "updated_at": "2026-10-23T00:00:00Z"}
    """#

    private func exercise(isCustom: Bool) throws -> Exercise {
        try JSONDecoder().decode(Exercise.self, from: Data(#"""
        {"id": "ex-1", "name": "Row", "movement_id": "mv-1", "movement_name": "Row",
         "exercise_type": "set", "resistance_type": "weight", "weight_type": "dumbbell", "is_bilateral": true,
         "is_custom": \#(isCustom), "catalog_status": "approved", "created_at": "2026-10-23T00:00:00Z"}
        """#.utf8))
    }

    private func makeClient() -> APIClient {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [ExerciseFlagURLProtocolMock.self]
        return APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))
    }

    private static func jsonBody(from request: URLRequest) throws -> [String: Any] {
        let data: Data
        if let httpBody = request.httpBody {
            data = httpBody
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
            data = streamedBody
        }
        return try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }

    private static func response(for request: URLRequest, status: Int, body: String) -> (HTTPURLResponse, Data) {
        let response = HTTPURLResponse(
            url: request.url!,
            statusCode: status,
            httpVersion: nil,
            headerFields: ["Content-Type": "application/json"]
        )!
        return (response, Data(body.utf8))
    }
}

private final class ExerciseFlagURLProtocolMock: URLProtocol {
    static var requestHandler: ((URLRequest) throws -> (HTTPURLResponse, Data))?

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let handler = Self.requestHandler else {
            XCTFail("ExerciseFlagURLProtocolMock.requestHandler was not set")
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
