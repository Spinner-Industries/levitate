import AuthKit
import XCTest
@testable import Levitate

/// The catalog exercise forms load their six lists as one unit: a list that
/// failed to load must not read as a catalog with nothing in it.
@MainActor
final class EquipmentListsTests: XCTestCase {
    private static let bodies = [
        "/resistance-types": #"[{"id": "r1", "name": "weight", "label": "Weight", "sort_order": 1, "is_active": true}]"#,
        "/weight-types": #"[{"id": "w1", "name": "barbell", "label": "Barbell", "sort_order": 1, "is_active": true}]"#,
        "/band-types": "[\(bandJSON(id: "band-catalog", isCustom: false))]",
        "/my-band-types": "[\(bandJSON(id: "band-mine", isCustom: true))]",
        "/machine-types": "[\(machineJSON(id: "machine-catalog", isCustom: false))]",
        "/my-machine-types": "[\(machineJSON(id: "machine-mine", isCustom: true))]",
    ]

    override func tearDown() {
        EquipmentListsURLProtocolMock.bodies = [:]
        super.tearDown()
    }

    func testAllSixListsLoadWithTheCatalogBeforeYourOwn() async throws {
        let state = await load(Self.bodies)
        let lists = try XCTUnwrap(state.value)
        XCTAssertEqual(lists.resistanceTypes.map(\.name), ["weight"])
        XCTAssertEqual(lists.weightTypes.map(\.name), ["barbell"])
        XCTAssertEqual(lists.bandTypes.map(\.id), ["band-catalog", "band-mine"])
        XCTAssertEqual(lists.machineTypes.map(\.id), ["machine-catalog", "machine-mine"])
    }

    func testAnyOneListFailingFailsTheLoad() async {
        for path in Self.bodies.keys.sorted() {
            var bodies = Self.bodies
            bodies[path] = nil
            let state = await load(bodies)
            guard case .failed = state else {
                XCTFail("\(path) failed, but the load ended as \(state)")
                continue
            }
        }
    }

    func testListsThatLoadedEmptyAreNotAFailure() async throws {
        let state = await load(Self.bodies.mapValues { _ in "[]" })
        let lists = try XCTUnwrap(state.value)
        XCTAssertTrue(lists.bandTypes.isEmpty)
        XCTAssertTrue(lists.machineTypes.isEmpty)
    }

    /// Loads as the forms do. A path without a body answers 500.
    private func load(_ bodies: [String: String]) async -> LoadState<EquipmentLists> {
        EquipmentListsURLProtocolMock.bodies = bodies
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [EquipmentListsURLProtocolMock.self]
        let client = APIClient(baseURL: "https://example.test", session: URLSession(configuration: configuration))
        var state = LoadState<EquipmentLists>()
        do {
            state.finish(.success(try await EquipmentLists.fetch(from: client)), isEmpty: { _ in false })
        } catch {
            state.finish(.failure(error), isEmpty: { _ in false })
        }
        return state
    }

    private static func bandJSON(id: String, isCustom: Bool) -> String {
        #"""
        {"id": "\#(id)", "company": "Rogue", "color": "Red", "resistance_level": "Medium", "is_custom": \#(isCustom),
         "catalog_status": "approved", "created_at": "2026-12-01T00:00:00Z", "updated_at": "2026-12-01T00:00:00Z"}
        """#
    }

    private static func machineJSON(id: String, isCustom: Bool) -> String {
        #"""
        {"id": "\#(id)", "name": "Leg Press", "is_custom": \#(isCustom), "catalog_status": "approved",
         "created_at": "2026-12-01T00:00:00Z", "updated_at": "2026-12-01T00:00:00Z"}
        """#
    }
}

private final class EquipmentListsURLProtocolMock: URLProtocol {
    static var bodies: [String: String] = [:]

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        let body = Self.bodies[request.url!.path]
        let response = HTTPURLResponse(url: request.url!, statusCode: body == nil ? 500 : 200, httpVersion: nil,
                                       headerFields: ["Content-Type": "application/json"])!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data((body ?? "database error").utf8))
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}
}
