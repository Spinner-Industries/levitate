import XCTest
@testable import Levitate

final class MachineProductLinkTests: XCTestCase {
    private func decode(_ extra: String) throws -> MachineType {
        let json = """
        {"id": "m1", "name": "Seated Row", "brand": "Life Fitness", "is_custom": false,
         "catalog_status": "approved", "created_at": "2026-09-30T00:00:00Z",
         "updated_at": "2026-09-30T00:00:00Z"\(extra)}
        """
        return try JSONDecoder().decode(MachineType.self, from: Data(json.utf8))
    }

    func testDecodesProductURL() throws {
        let machine = try decode(#", "product_url": "https://www.lifefitness.com/en-us/catalog/strength-training/selectorized/insignia-series-row""#)
        XCTAssertEqual(machine.productPageURL?.absoluteString, "https://www.lifefitness.com/en-us/catalog/strength-training/selectorized/insignia-series-row")
        XCTAssertEqual(machine.productPageHost, "lifefitness.com")
    }

    func testMissingOrNullProductURLDecodes() throws {
        XCTAssertNil(try decode("").productPageURL)
        XCTAssertNil(try decode(#", "product_url": null"#).productPageURL)
    }

    func testOnlyHTTPSLinksAreShown() throws {
        XCTAssertNil(try decode(#", "product_url": "http://example.com/machine""#).productPageURL)
        XCTAssertNil(try decode(#", "product_url": "javascript:alert(1)""#).productPageURL)
        XCTAssertNil(try decode(#", "product_url": "not a url""#).productPageURL)
    }

    func testPercentEncodedPathSurvives() throws {
        let machine = try decode(#", "product_url": "https://www.lifefitness.com/en-us/catalog/cardio/bikes-indoor-cycles/integrity-series-lifecycle%c2%ae-upright-exercise-bike""#)
        XCTAssertNotNil(machine.productPageURL)
        XCTAssertEqual(machine.productPageHost, "lifefitness.com")
    }
}
