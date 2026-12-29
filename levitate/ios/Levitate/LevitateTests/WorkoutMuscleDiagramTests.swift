import XCTest
@testable import Levitate

final class WorkoutMuscleDiagramTests: XCTestCase {
    private func movement(id: String, links: [(name: String, primary: Bool, region: String)]) throws -> Movement {
        let linkJSON = links.map {
            #"{"name": "\#($0.name)", "is_primary": \#($0.primary), "body_region": "\#($0.region)"}"#
        }.joined(separator: ",")
        return try JSONDecoder().decode(Movement.self, from: Data(#"""
        {"id": "\#(id)", "name": "\#(id)", "category": "Legs", "muscle_targeted": [], "muscle_links": [\#(linkJSON)],
         "icon": "figure.strengthtraining.traditional", "is_custom": false, "catalog_status": "approved",
         "created_at": "2026-10-16T00:00:00Z", "has_photo": false}
        """#.utf8))
    }

    private func squat() throws -> Movement {
        try movement(id: "squat", links: [("Rectus Femoris", true, "quadriceps"), ("Gluteus Maximus", false, "gluteal"),
                                          ("Erector Spinae", false, "lowerBack")])
    }

    private func hinge() throws -> Movement {
        try movement(id: "hinge", links: [("Biceps Femoris", true, "hamstring"), ("Gluteus Maximus", true, "gluteal"),
                                          ("Erector Spinae", false, "lowerBack")])
    }

    private func row() throws -> Movement {
        try movement(id: "row", links: [("Latissimus Dorsi", true, "upperBack"), ("Biceps Brachii", false, "biceps")])
    }

    private func workoutExercise(id: String, movementId: String?) throws -> WorkoutExercise {
        let movementJSON = movementId.map { #""\#($0)""# } ?? "null"
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(#"""
        {"id": "\#(id)", "workout_id": "w", "movement_id": \#(movementJSON), "movement_name": "", "exercise_name": "\#(id)",
         "exercise_type": "set", "section": "main", "section_id": null, "sort_order": 0, "is_bilateral": true,
         "has_photo": false}
        """#.utf8))
    }

    func testUnionTakesEveryPrimaryAndOnlySecondariesNoMovementMakesPrimary() throws {
        let links = Movement.combinedMuscleLinks([try squat(), try hinge(), try row()])
        let regions = Movement.muscleRegions(links)
        // Gluteus Maximus is secondary on the squat but primary on the hinge, so it is primary.
        XCTAssertEqual(regions.primary, ["quadriceps", "hamstring", "gluteal", "upperBack"])
        XCTAssertEqual(regions.secondary, ["lowerBack", "biceps"])
    }

    func testUnionNamesEachMuscleOnce() throws {
        let links = Movement.combinedMuscleLinks([try squat(), try hinge(), try hinge()])
        XCTAssertEqual(Movement.muscleDiagramLabel(links),
                       "Muscle diagram. Primary: Rectus Femoris, Biceps Femoris, Gluteus Maximus. Secondary: Erector Spinae")
    }

    func testUnionOfOneMovementIsThatMovement() throws {
        let hinge = try hinge()
        let links = Movement.combinedMuscleLinks([hinge])
        XCTAssertEqual(Movement.muscleRegions(links).primary, hinge.muscleRegions.primary)
        XCTAssertEqual(Movement.muscleRegions(links).secondary, hinge.muscleRegions.secondary)
        XCTAssertEqual(Movement.muscleDiagramLabel(links), hinge.muscleDiagramLabel)
    }

    func testOnlyTheWorkoutsDiagramHasAHeader() throws {
        XCTAssertEqual(MuscleDiagramSection(movements: [try squat(), try row()]).title, "Muscles Worked")
        XCTAssertNil(MuscleDiagramSection(movement: try squat()).title)
    }

    func testNoMovementsDrawNothing() {
        let regions = Movement.muscleRegions(Movement.combinedMuscleLinks([]))
        XCTAssertTrue(MuscleMapView(primary: regions.primary, secondary: regions.secondary).isHidden)
    }

    func testWorkoutMovementIDsAreInWorkoutOrderOnceEachSkippingExercisesWithoutAMovement() throws {
        let exercises = [try workoutExercise(id: "a", movementId: "row"), try workoutExercise(id: "b", movementId: nil),
                         try workoutExercise(id: "c", movementId: "squat"), try workoutExercise(id: "d", movementId: "row")]
        XCTAssertEqual(Movement.workoutMovementIDs(exercises), ["row", "squat"])
    }

    func testWorkoutMovementsFollowTheWorkoutsOrder() throws {
        let ordered = Movement.ordered([try squat(), try row(), try hinge()], by: ["hinge", "squat", "row"])
        XCTAssertEqual(ordered.map(\.id), ["hinge", "squat", "row"])
    }
}
