import XCTest
@testable import Levitate

final class GymCatalogTests: XCTestCase {
    func testDecodesCatalogAndLegacyGymWithoutUserID() throws {
        let catalog = try JSONDecoder().decode(GymCatalogEntry.self, from: Data(#"{"id":"g1","name":"Harbor","address":null,"city":"Boston","region":"MA","country":"US","catalog_status":"approved","member_count":4,"is_member":false}"#.utf8))
        XCTAssertEqual(catalog.city, "Boston")
        XCTAssertEqual(catalog.memberCount, 4)
        XCTAssertFalse(catalog.isMember)

        let gym = try JSONDecoder().decode(Gym.self, from: Data(#"{"id":"g1","name":"Harbor","address":null,"notes":null,"catalog_status":"approved","created_at":"now","updated_at":"now"}"#.utf8))
        XCTAssertNil(gym.userID)
        XCTAssertEqual(gym.catalogStatus, "approved")
    }

    func testLeaveMessageSaysPrivateGymIsDeleted() throws {
        for status in ["private", "rejected"] {
            let gym = try JSONDecoder().decode(Gym.self, from: Data(#"{"id":"g1","name":"Home","address":null,"notes":null,"catalog_status":"\#(status)","created_at":"now","updated_at":"now"}"#.utf8))
            XCTAssertTrue(GymLeave.message(for: gym).contains("deletes it"), status)
        }
    }

    func testLeaveMessageSaysSharedGymIsOnlyRemovedFromList() throws {
        for status in ["approved", "pending"] {
            let gym = try JSONDecoder().decode(Gym.self, from: Data(#"{"id":"g1","name":"Harbor","address":null,"notes":null,"catalog_status":"\#(status)","created_at":"now","updated_at":"now"}"#.utf8))
            XCTAssertTrue(GymLeave.message(for: gym).contains("removed from My Gyms"), status)
            XCTAssertFalse(GymLeave.message(for: gym).contains("deletes it"), status)
        }
    }

    func testLeaveTitleNamesTheGym() throws {
        let gym = try JSONDecoder().decode(Gym.self, from: Data(#"{"id":"g1","name":"QA 1 Leave Gym","address":null,"notes":null,"catalog_status":"approved","created_at":"now","updated_at":"now"}"#.utf8))
        XCTAssertEqual(GymLeave.title(for: gym), #"Leave "QA 1 Leave Gym"?"#)
    }

    func testPickerJoinsNonMemberBeforeSelecting() async throws {
        let entry = GymCatalogEntry(id: "g1", name: "Harbor", address: nil, city: nil, region: nil, country: nil, catalogStatus: "approved", memberCount: 2, isMember: false)
        var joined: [String] = []
        let selected = try await GymPickerSelection.select(entry) { id in joined.append(id) }
        XCTAssertEqual(selected, "g1")
        XCTAssertEqual(joined, ["g1"])
    }

    func testPickerDoesNotJoinExistingMember() async throws {
        let entry = GymCatalogEntry(id: "g1", name: "Harbor", address: nil, city: nil, region: nil, country: nil, catalogStatus: "approved", memberCount: 2, isMember: true)
        var joined = false
        _ = try await GymPickerSelection.select(entry) { _ in joined = true }
        XCTAssertFalse(joined)
    }

    func testInventoryDecodingAndAvailability() throws {
        let inventory = try JSONDecoder().decode(GymInventory.self, from: Data(#"{"machine_types":[{"id":"i1","kind":"machine_type","item_id":"m1","name":"Leg press","status":"approved"}],"band_types":[{"id":"i2","kind":"band_type","item_id":"b1","name":"Red heavy","status":"approved"}],"equipment":[{"id":"i3","kind":"equipment","item_id":"e1","name":"Rings","status":"approved"}]}"#.utf8))
        XCTAssertTrue(inventory.hasRecordedInventory)
        XCTAssertTrue(inventory.isAvailable(machineTypeId: "m1", bandTypeId: nil, equipmentId: nil))
        XCTAssertFalse(inventory.isAvailable(machineTypeId: "m2", bandTypeId: nil, equipmentId: nil))
		XCTAssertTrue(inventory.isAvailable(machineTypeId: nil, bandTypeId: "b1", equipmentId: "e1"))
		XCTAssertFalse(inventory.isAvailable(machineTypeId: nil, bandTypeId: "b2", equipmentId: nil))
		XCTAssertFalse(inventory.isAvailable(machineTypeId: nil, bandTypeId: nil, equipmentId: "e2"))
        XCTAssertTrue(inventory.isAvailable(machineTypeId: nil, bandTypeId: nil, equipmentId: nil))
    }

    func testEmptyInventoryMeansAvailabilityIsUnknown() {
        let inventory = GymInventory.empty
        XCTAssertFalse(inventory.hasRecordedInventory)
        XCTAssertTrue(inventory.isAvailable(machineTypeId: "missing", bandTypeId: nil, equipmentId: nil))
    }

    func testPendingSuggestionsDoNotCountAsApprovedInventory() {
        let pending = GymInventoryItem(id: "i1", kind: "equipment", itemId: "e1", name: "Rings", status: "pending")
        let inventory = GymInventory(machineTypes: [], bandTypes: [], equipment: [pending])
        XCTAssertFalse(inventory.hasRecordedInventory)
        XCTAssertTrue(inventory.isAvailable(machineTypeId: nil, bandTypeId: nil, equipmentId: "other"))
    }
}
