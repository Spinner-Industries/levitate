import XCTest
@testable import Levitate

final class MovementContentTests: XCTestCase {
    private func decode(_ extra: String) throws -> Movement {
        let json = """
        {"id": "m1", "name": "Squat (Front Loaded)", "category": "Legs", "muscle_targeted": [],
         "icon": "figure.strengthtraining.traditional", "is_custom": false, "catalog_status": "approved",
         "created_at": "2026-09-29T00:00:00Z", "has_photo": false\(extra)}
        """
        return try JSONDecoder().decode(Movement.self, from: Data(json.utf8))
    }

    func testDecodesCuesAndMistakes() throws {
        let movement = try decode("""
        , "cues": "Elbows up; stay tall", "common_mistakes": "Heels lifting"
        """)
        XCTAssertEqual(movement.cues, "Elbows up; stay tall")
        XCTAssertEqual(movement.commonMistakes, "Heels lifting")
    }

    func testMissingFieldsDecodeAsNil() throws {
        let movement = try decode("")
        XCTAssertNil(movement.cues)
        XCTAssertNil(movement.commonMistakes)
    }

    func testMuscleRegionsDeduplicateAndPrimaryWins() throws {
        let movement = try decode("""
        , "muscle_links": [
          {"name": "Gluteus Maximus", "is_primary": true, "body_region": "gluteal"},
          {"name": "Biceps Femoris", "is_primary": true, "body_region": "hamstring"},
          {"name": "Semitendinosus", "is_primary": true, "body_region": "hamstring"},
          {"name": "Semimembranosus", "is_primary": true, "body_region": "hamstring"},
          {"name": "Erector Spinae", "is_primary": false, "body_region": "lowerBack"},
          {"name": "Multifidus", "is_primary": false, "body_region": "lowerBack"},
          {"name": "Gluteus Medius", "is_primary": false, "body_region": "gluteal"},
          {"name": "Adductor Magnus", "is_primary": false, "body_region": "adductors"},
          {"name": "Legacy Muscle", "is_primary": false}
        ]
        """)
        let regions = movement.muscleRegions
        XCTAssertEqual(regions.primary, ["gluteal", "hamstring"])
        XCTAssertEqual(regions.secondary, ["lowerBack", "adductors"])
    }

    func testMuscleRegionsEmptyWithoutLinks() throws {
        let regions = try decode("").muscleRegions
        XCTAssertEqual(regions.primary, [])
        XCTAssertEqual(regions.secondary, [])
    }

    func testListItemsSplitsTrimsAndCapitalizes() {
        XCTAssertEqual(Movement.listItems("elbows up;  stay tall ;"), ["Elbows up", "Stay tall"])
        XCTAssertEqual(Movement.listItems(nil), [])
        XCTAssertEqual(Movement.listItems(" ; "), [])
    }
}
