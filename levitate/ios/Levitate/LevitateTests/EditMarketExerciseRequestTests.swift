import AuthKit
import XCTest
@testable import Levitate

/// The API writes a catalog exercise's equipment as sent, so an edit has to
/// send the equipment the exercise already has.
@MainActor
final class EditMarketExerciseRequestTests: XCTestCase {
    func testAnEditKeepsTheExercisesEquipment() async throws {
        let body = try await savedBody(equipmentId: "equipment-trx")
        XCTAssertEqual(body["equipment_id"] as? String, "equipment-trx")
        XCTAssertEqual(body["name"] as? String, "TRX Row")
        XCTAssertEqual(body["resistance_type"] as? String, "bodyweight")
    }

    func testAnExerciseWithoutEquipmentSendsNone() async throws {
        let body = try await savedBody(equipmentId: nil)
        XCTAssertNil(body["equipment_id"])
    }

    /// The body sent when the edit form for this exercise is saved as opened.
    private func savedBody(equipmentId: String?) async throws -> [String: Any] {
        let json = Self.exerciseJSON(equipmentId: equipmentId)
        let exercise = try JSONDecoder().decode(Exercise.self, from: Data(json.utf8))
        var body: [String: Any] = [:]
        defer { EditMarketExerciseURLProtocolMock.requestHandler = nil }
        EditMarketExerciseURLProtocolMock.requestHandler = { request in
            XCTAssertEqual(request.httpMethod, "PUT")
            XCTAssertEqual(request.url?.path, "/admin/exercises/exercise-1")
            body = try Self.jsonBody(from: request)
            let response = HTTPURLResponse(url: request.url!, statusCode: 200, httpVersion: nil,
                                           headerFields: ["Content-Type": "application/json"])!
            return (response, Data(json.utf8))
        }
        _ = try await EditMarketExerciseView(exercise: exercise, onSaved: { _ in }).save(with: Self.client())
        return body
    }

    private static func client() -> APIClient {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [EditMarketExerciseURLProtocolMock.self]
        return APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))
    }

    private static func exerciseJSON(equipmentId: String?) -> String {
        #"""
        {"id": "exercise-1", "name": "TRX Row", "movement_id": "movement-1", "movement_name": "Horizontal Pull",
         "exercise_type": "set", "suggested_sets": 3, "suggested_reps": 10, "resistance_type": "bodyweight",
         "equipment_id": \#(equipmentId.map { "\"\($0)\"" } ?? "null"), "laterality": "bilateral", "is_bilateral": true,
         "is_custom": false, "catalog_status": "approved", "created_at": "2026-12-01T00:00:00Z"}
        """#
    }

    private static func jsonBody(from request: URLRequest) throws -> [String: Any] {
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
        return try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }
}

private final class EditMarketExerciseURLProtocolMock: URLProtocol {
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
