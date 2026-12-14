import XCTest
@testable import Levitate

final class ExerciseMuscleDiagramTests: XCTestCase {
    private func exercise(movementId: String?, movementName: String = "Hip Hinge (Romanian)") throws -> Exercise {
        let movementJSON = movementId.map { #""\#($0)""# } ?? "null"
        return try JSONDecoder().decode(Exercise.self, from: Data(#"""
        {"id": "ex-1", "name": "Romanian Deadlift", "movement_id": \#(movementJSON), "movement_name": "\#(movementName)",
         "exercise_type": "set", "resistance_type": "weight", "weight_type": "barbell", "is_bilateral": true,
         "is_custom": false, "catalog_status": "approved", "created_at": "2026-10-16T00:00:00Z"}
        """#.utf8))
    }

    private func hinge() throws -> Movement {
        try JSONDecoder().decode(Movement.self, from: Data(#"""
        {"id": "hinge-rdl", "name": "Hip Hinge (Romanian)", "category": "Legs", "muscle_targeted": [],
         "muscle_links": [
           {"name": "Biceps Femoris", "is_primary": true, "body_region": "hamstring"},
           {"name": "Gluteus Maximus", "is_primary": true, "body_region": "gluteal"},
           {"name": "Erector Spinae", "is_primary": false, "body_region": "lowerBack"}
         ],
         "icon": "figure.strengthtraining.traditional", "is_custom": false, "catalog_status": "approved",
         "created_at": "2026-10-16T00:00:00Z", "has_photo": false}
        """#.utf8))
    }

    /// The Hip Hinge pattern from `seed_movement_patterns` (ADR 041).
    private func hingePattern() throws -> Movement {
        try JSONDecoder().decode(Movement.self, from: Data(#"""
        {"id": "hinge", "name": "Hip Hinge", "category": "Legs", "muscle_targeted": [],
         "muscle_links": [
           {"name": "Gluteus Maximus", "is_primary": true, "body_region": "gluteal"},
           {"name": "Biceps Femoris", "is_primary": true, "body_region": "hamstring"},
           {"name": "Erector Spinae", "is_primary": false, "body_region": "lowerBack"},
           {"name": "Adductor Magnus", "is_primary": false, "body_region": "adductors"}
         ],
         "icon": "figure.strengthtraining.functional", "is_custom": false, "catalog_status": "approved",
         "created_at": "2026-10-16T00:00:00Z", "has_photo": false}
        """#.utf8))
    }

    func testExerciseWithoutMovementHasNoDiagramInput() throws {
        XCTAssertNil(try exercise(movementId: nil).movement(in: [try hinge()]))
    }

    func testExerciseUsesItsMovementsRegions() throws {
        let movement = try XCTUnwrap(try exercise(movementId: "hinge-rdl").movement(in: [try hinge()]))
        XCTAssertEqual(movement.muscleRegions.primary, ["hamstring", "gluteal"])
        XCTAssertEqual(movement.muscleRegions.secondary, ["lowerBack"])
    }

    // ADR 041 relinks the catalog Romanian Deadlift onto the Hip Hinge pattern,
    // while the legacy Hip Hinge (Romanian) movement can still be in the
    // catalog. The diagram follows the linked movement, not the closest name.
    func testRelinkedExerciseUsesThePatternsRegions() throws {
        let rdl = try exercise(movementId: "hinge", movementName: "Hip Hinge")
        let movement = try XCTUnwrap(rdl.movement(in: [try hinge(), try hingePattern()]))
        XCTAssertEqual(movement.name, "Hip Hinge")
        XCTAssertEqual(movement.muscleRegions.primary, ["gluteal", "hamstring"])
        XCTAssertEqual(movement.muscleRegions.secondary, ["lowerBack", "adductors"])
        XCTAssertEqual(movement.muscleDiagramLabel,
                       "Muscle diagram. Primary: Gluteus Maximus, Biceps Femoris. Secondary: Erector Spinae, Adductor Magnus")
    }

    func testUnknownMovementHasNoDiagramInput() throws {
        XCTAssertNil(try exercise(movementId: "deleted").movement(in: [try hinge()]))
    }

    func testDiagramLabelNamesTheMuscles() throws {
        XCTAssertEqual(try hinge().muscleDiagramLabel,
                       "Muscle diagram. Primary: Biceps Femoris, Gluteus Maximus. Secondary: Erector Spinae")
    }
}
