import XCTest
@testable import Levitate

final class GymInventoryDecodingTests: XCTestCase {
    func testNullKindsDecodeAsEmpty() throws {
        let json = #"{"machine_types":null,"band_types":null,"equipment":null}"#
        let inventory = try JSONDecoder().decode(GymInventory.self, from: Data(json.utf8))
        XCTAssertTrue(inventory.machineTypes.isEmpty)
        XCTAssertTrue(inventory.bandTypes.isEmpty)
        XCTAssertTrue(inventory.equipment.isEmpty)
        XCTAssertFalse(inventory.hasRecordedInventory)
    }

    func testPopulatedKindsDecode() throws {
        let json = #"{"machine_types":[{"id":"1","kind":"machine_type","item_id":"m1","name":"Cable Tower","status":"approved"}],"band_types":[],"equipment":[]}"#
        let inventory = try JSONDecoder().decode(GymInventory.self, from: Data(json.utf8))
        XCTAssertEqual(inventory.approvedMachineTypeIds, ["m1"])
    }
}
